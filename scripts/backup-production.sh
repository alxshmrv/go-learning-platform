#!/usr/bin/env bash
# shellcheck disable=SC2016
set -euo pipefail

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
# shellcheck source=production-common.sh
source "${script_dir}/production-common.sh"

load_production_env
require_commands age docker jq tar
require_variables \
  POSTGRES_BOOTSTRAP_PASSWORD MINIO_ROOT_USER MINIO_ROOT_PASSWORD S3_BUCKET \
  BACKUP_AGE_RECIPIENT BACKUP_OUTPUT_DIR

backup_id=${BACKUP_ID:-$(date -u +%Y%m%dT%H%M%SZ)}
output_dir=${BACKUP_OUTPUT_DIR}
mkdir -p "${output_dir}"
output_dir=$(CDPATH='' cd -- "${output_dir}" && pwd)
artifact="${output_dir}/platform-${backup_id}.tar.age"
artifact_checksum="${artifact}.sha256"

if [[ -e "${artifact}" || -e "${artifact_checksum}" ]]; then
  echo "backup artifact already exists: ${artifact}" >&2
  exit 1
fi

work_dir=$(mktemp -d "${TMPDIR:-/tmp}/platform-backup.XXXXXX")
plain_bundle="${work_dir}/platform-${backup_id}.tar"
services_quiesced=false

resume_services() {
  if [[ "${services_quiesced}" == true ]]; then
    production_compose up -d --wait
    services_quiesced=false
  fi
}

cleanup() {
  status=$?
  trap - EXIT INT TERM
  rm -rf "${work_dir}"
  if ! resume_services; then
    echo "backup finished but production services did not recover" >&2
    status=1
  fi
  exit "${status}"
}
trap cleanup EXIT INT TERM

production_compose ps --status running platform-postgres platform-minio >/dev/null
production_compose stop platform-proxy platform-frontend platform-api platform-keycloak
services_quiesced=true

production_compose exec -T \
  -e "PGPASSWORD=${POSTGRES_BOOTSTRAP_PASSWORD}" \
  platform-postgres \
  pg_dump --host 127.0.0.1 --username platform_bootstrap --format custom \
    platform > "${work_dir}/platform.dump"

production_compose exec -T \
  -e "PGPASSWORD=${POSTGRES_BOOTSTRAP_PASSWORD}" \
  platform-postgres \
  pg_dump --host 127.0.0.1 --username platform_bootstrap --format custom \
    keycloak > "${work_dir}/keycloak.dump"

for dump_file in platform.dump keycloak.dump; do
  if [[ ! -s "${work_dir}/${dump_file}" ]]; then
    echo "database dump is empty: ${dump_file}" >&2
    exit 1
  fi
  production_compose exec -T platform-postgres \
    pg_restore --list < "${work_dir}/${dump_file}" >/dev/null
done

mkdir -p "${work_dir}/objects"
production_compose run --rm --no-deps \
  --entrypoint /bin/sh \
  --volume "${work_dir}/objects:/backup" \
  platform-minio-bootstrap -ec '
    mc alias set source http://platform-minio:9000 "${MINIO_ROOT_USER}" "${MINIO_ROOT_PASSWORD}" >/dev/null
    mc mirror --overwrite --preserve "source/${S3_BUCKET}" /backup
  '

object_count=$(find "${work_dir}/objects" -type f | wc -l | tr -d ' ')
object_bytes=$(find "${work_dir}/objects" -type f -exec wc -c {} \; | \
  awk '{total += $1} END {print total + 0}')
schema_version=$(production_compose exec -T \
  -e "PGPASSWORD=${POSTGRES_BOOTSTRAP_PASSWORD}" \
  platform-postgres \
  psql --host 127.0.0.1 --username platform_bootstrap --dbname platform \
    --tuples-only --no-align --command 'SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied')
schema_version=$(tr -d '[:space:]' <<<"${schema_version}")

jq -n \
  --arg backupId "${backup_id}" \
  --arg createdAt "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  --arg bucket "${S3_BUCKET}" \
  --argjson schemaVersion "${schema_version}" \
  --argjson objectCount "${object_count}" \
  --argjson objectBytes "${object_bytes}" \
  '{
    formatVersion: 1,
    backupId: $backupId,
    createdAt: $createdAt,
    databases: ["platform", "keycloak"],
    schemaVersion: $schemaVersion,
    objectStorage: {
      provider: "MinIO",
      bucket: $bucket,
      objectCount: $objectCount,
      objectBytes: $objectBytes
    }
  }' > "${work_dir}/manifest.json"

write_tree_checksums "${work_dir}" "${work_dir}/SHA256SUMS"
tar -C "${work_dir}" -cf "${plain_bundle}" \
  manifest.json SHA256SUMS platform.dump keycloak.dump objects
age --recipient "${BACKUP_AGE_RECIPIENT}" --output "${artifact}" "${plain_bundle}"
printf '%s  %s\n' "$(sha256_file "${artifact}")" "$(basename "${artifact}")" > "${artifact_checksum}"
chmod 600 "${artifact}" "${artifact_checksum}"

echo "backup created: ${artifact}"
echo "copy both artifact and checksum outside the VPS"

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
  BACKUP_ARTIFACT BACKUP_AGE_IDENTITY_FILE RESTORE_CONFIRM

if [[ "${RESTORE_CONFIRM}" != "restore-production-data" ]]; then
  echo "set RESTORE_CONFIRM=restore-production-data to authorize destructive restore" >&2
  exit 1
fi
if [[ ! -r "${BACKUP_ARTIFACT}" || ! -r "${BACKUP_AGE_IDENTITY_FILE}" ]]; then
  echo "backup artifact or age identity is not readable" >&2
  exit 1
fi

checksum_file="${BACKUP_ARTIFACT}.sha256"
if [[ ! -r "${checksum_file}" ]]; then
  echo "backup artifact checksum is missing: ${checksum_file}" >&2
  exit 1
fi
expected_artifact_hash=$(awk 'NR == 1 {print $1}' "${checksum_file}")
actual_artifact_hash=$(sha256_file "${BACKUP_ARTIFACT}")
if [[ "${actual_artifact_hash}" != "${expected_artifact_hash}" ]]; then
  echo "backup artifact checksum mismatch" >&2
  exit 1
fi

work_dir=$(mktemp -d "${TMPDIR:-/tmp}/platform-restore.XXXXXX")
plain_bundle="${work_dir}/backup.tar"
extract_dir="${work_dir}/extract"
mkdir -p "${extract_dir}"

cleanup() {
  status=$?
  trap - EXIT INT TERM
  rm -rf "${work_dir}"
  exit "${status}"
}
trap cleanup EXIT INT TERM

age --decrypt --identity "${BACKUP_AGE_IDENTITY_FILE}" \
  --output "${plain_bundle}" "${BACKUP_ARTIFACT}"

while IFS= read -r entry; do
  case "${entry}" in
    /*|../*|*/../*|*/..)
      echo "unsafe path in backup archive: ${entry}" >&2
      exit 1
      ;;
  esac
done < <(tar -tf "${plain_bundle}")
if LC_ALL=C tar -tvf "${plain_bundle}" | awk '
  substr($1, 1, 1) != "-" && substr($1, 1, 1) != "d" { unsafe = 1 }
  END { exit unsafe ? 0 : 1 }
'; then
  echo "backup archive contains links or special files" >&2
  exit 1
fi
tar -C "${extract_dir}" -xf "${plain_bundle}"

jq -e '
  .formatVersion == 1 and
  .objectStorage.provider == "MinIO" and
  (.databases | sort == ["keycloak", "platform"])
' "${extract_dir}/manifest.json" >/dev/null
if [[ "$(jq -r '.objectStorage.bucket' "${extract_dir}/manifest.json")" != "${S3_BUCKET}" ]]; then
  echo "backup bucket does not match configured S3_BUCKET" >&2
  exit 1
fi
verify_tree_checksums "${extract_dir}" "${extract_dir}/SHA256SUMS"

production_compose stop platform-proxy platform-frontend platform-api platform-keycloak

existing_objects=$(production_compose run --rm --no-deps \
  --entrypoint /bin/sh \
  platform-minio-bootstrap -ec '
    mc alias set target http://platform-minio:9000 "${MINIO_ROOT_USER}" "${MINIO_ROOT_PASSWORD}" >/dev/null
    mc ls --recursive --json "target/${S3_BUCKET}" | wc -l
  ' | tr -d '[:space:]')
if [[ "${existing_objects}" != "0" && "${RESTORE_ALLOW_NONEMPTY:-false}" != "true" ]]; then
  echo "target MinIO bucket is not empty; restore refused" >&2
  echo "use a fresh stack/bucket or set RESTORE_ALLOW_NONEMPTY=true" >&2
  exit 1
fi
if [[ "${existing_objects}" != "0" ]]; then
  production_compose run --rm --no-deps \
    --entrypoint /bin/sh \
    platform-minio-bootstrap -ec '
      mc alias set target http://platform-minio:9000 "${MINIO_ROOT_USER}" "${MINIO_ROOT_PASSWORD}" >/dev/null
      mc rm --recursive --force "target/${S3_BUCKET}"
    '
fi

production_compose exec -T \
  -e "PGPASSWORD=${POSTGRES_BOOTSTRAP_PASSWORD}" \
  platform-postgres \
  psql --host 127.0.0.1 --username platform_bootstrap --dbname postgres \
    --set ON_ERROR_STOP=1 \
    --command "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname IN ('platform', 'keycloak') AND pid <> pg_backend_pid();"

production_compose exec -T \
  -e "PGPASSWORD=${POSTGRES_BOOTSTRAP_PASSWORD}" \
  platform-postgres \
  pg_restore --host 127.0.0.1 --username platform_bootstrap --dbname platform \
    --clean --if-exists --exit-on-error < "${extract_dir}/platform.dump"

production_compose exec -T \
  -e "PGPASSWORD=${POSTGRES_BOOTSTRAP_PASSWORD}" \
  platform-postgres \
  pg_restore --host 127.0.0.1 --username platform_bootstrap --dbname keycloak \
    --clean --if-exists --exit-on-error < "${extract_dir}/keycloak.dump"

production_compose run --rm --no-deps \
  --entrypoint /bin/sh \
  --volume "${extract_dir}/objects:/restore:ro" \
  platform-minio-bootstrap -ec '
    mc alias set target http://platform-minio:9000 "${MINIO_ROOT_USER}" "${MINIO_ROOT_PASSWORD}" >/dev/null
    mc mirror --overwrite --preserve /restore "target/${S3_BUCKET}"
  '

production_compose run --rm platform-migrator /usr/local/bin/migrate up
production_compose up -d --wait

echo "restore completed: $(jq -r .backupId "${extract_dir}/manifest.json")"

#!/usr/bin/env bash
# shellcheck disable=SC2016
set -euo pipefail

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
repo_root=$(CDPATH='' cd -- "${script_dir}/.." && pwd)

for command_name in age age-keygen curl docker jq; do
  if ! command -v "${command_name}" >/dev/null 2>&1; then
    echo "required command is missing: ${command_name}" >&2
    exit 1
  fi
done

work_dir=$(mktemp -d "${TMPDIR:-/tmp}/platform-rehearsal.XXXXXX")
env_file="${work_dir}/rehearsal.env"
identity_file="${work_dir}/backup-identity.txt"
ca_file="${work_dir}/caddy-root.crt"
project_name="go-learning-platform-rehearsal"

age-keygen --output "${identity_file}" >/dev/null 2>&1
recipient=$(age-keygen -y "${identity_file}")

cat > "${env_file}" <<EOF
PLATFORM_DOMAIN=platform.localhost:14443
KEYCLOAK_DOMAIN=auth.platform.localhost:14443
ACME_EMAIL=rehearsal@example.invalid
PLATFORM_NETWORK_SUBNET=172.31.250.0/24
PLATFORM_PROXY_IP=172.31.250.10
POSTGRES_BOOTSTRAP_PASSWORD=rehearsal-postgres-bootstrap
POSTGRES_MIGRATOR_PASSWORD=rehearsal-postgres-migrator
POSTGRES_APP_PASSWORD=rehearsal-postgres-app
KEYCLOAK_DB_PASSWORD=rehearsal-keycloak-db
KEYCLOAK_ADMIN_USERNAME=rehearsal-admin
KEYCLOAK_ADMIN_PASSWORD=rehearsal-keycloak-admin-password
TELEGRAM_OIDC_CLIENT_ID=123456789
TELEGRAM_OIDC_CLIENT_SECRET=rehearsal-telegram-oidc-secret
POSTGRES_LEGACY_PASSWORD=
MINIO_ROOT_USER=rehearsal-minio-root
MINIO_ROOT_PASSWORD=rehearsal-minio-root-password
S3_ACCESS_KEY=rehearsal-minio-app
S3_SECRET_KEY=rehearsal-minio-app-password
S3_BUCKET=platform-private
JUDGE0_POSTGRES_PASSWORD=rehearsal-judge0-postgres
JUDGE0_REDIS_PASSWORD=rehearsal-judge0-redis
JUDGE0_AUTH_TOKEN=rehearsal-judge0-auth-token
JUDGE0_SECRET_KEY_BASE=rehearsal-judge0-secret-key-base
BACKUP_AGE_RECIPIENT=${recipient}
BACKUP_OUTPUT_DIR=${work_dir}/backups
EOF

export PRODUCTION_ENV_FILE="${env_file}"
export COMPOSE_PROJECT_NAME="${project_name}"
export PRODUCTION_COMPOSE_EXTRA_FILE="${repo_root}/docker-compose.rehearsal.yml"
export COMPOSE_ANSI=never
export COMPOSE_PROGRESS=plain

# shellcheck source=production-common.sh
source "${script_dir}/production-common.sh"

cleanup() {
  status=$?
  trap - EXIT INT TERM
  production_compose logs --no-color > "${repo_root}/rehearsal-compose.log" 2>&1 || true
  production_compose down --volumes --remove-orphans >/dev/null 2>&1 || true
  if [[ "${KEEP_REHEARSAL_ARTIFACTS:-false}" != "true" ]]; then
    rm -rf "${work_dir}"
  else
    echo "rehearsal artifacts kept at ${work_dir}"
  fi
  exit "${status}"
}
trap cleanup EXIT INT TERM

production_compose down --volumes --remove-orphans >/dev/null 2>&1 || true
"${script_dir}/validate-production-config.sh"
production_compose up --build -d --wait
production_compose cp \
  platform-proxy:/data/caddy/pki/authorities/local/root.crt "${ca_file}" >/dev/null
export PRODUCTION_CA_CERT="${ca_file}"
export PRODUCTION_CURL_RESOLVE=127.0.0.1
"${script_dir}/smoke-production.sh"

production_compose exec -T \
  -e PGPASSWORD=rehearsal-postgres-bootstrap \
  platform-postgres \
  psql --host 127.0.0.1 --username platform_bootstrap --dbname platform \
    --set ON_ERROR_STOP=1 \
    --command "INSERT INTO platform_users (subject) VALUES ('stage6-restore-probe'); INSERT INTO user_profiles (subject, display_name) VALUES ('stage6-restore-probe', 'Stage 6 restore probe');" >/dev/null

production_compose run --rm --no-deps \
  --entrypoint /bin/sh \
  platform-minio-bootstrap -ec '
    mc alias set app http://platform-minio:9000 "${S3_ACCESS_KEY}" "${S3_SECRET_KEY}" >/dev/null
    printf immutable-stage6-restore-probe | mc pipe "app/${S3_BUCKET}/rehearsal/restore-probe.txt" >/dev/null
  '

export BACKUP_ID=stage6-rehearsal
"${script_dir}/backup-production.sh"
backup_artifact="${work_dir}/backups/platform-stage6-rehearsal.tar.age"

production_compose down --volumes --remove-orphans
production_compose up -d --wait
production_compose cp \
  platform-proxy:/data/caddy/pki/authorities/local/root.crt "${ca_file}" >/dev/null
export PRODUCTION_CA_CERT="${ca_file}"
export BACKUP_ARTIFACT="${backup_artifact}"
export BACKUP_AGE_IDENTITY_FILE="${identity_file}"
export RESTORE_CONFIRM=restore-production-data
"${script_dir}/restore-production.sh"

restored_name=$(production_compose exec -T \
  -e PGPASSWORD=rehearsal-postgres-bootstrap \
  platform-postgres \
  psql --host 127.0.0.1 --username platform_bootstrap --dbname platform \
    --tuples-only --no-align \
    --command "SELECT display_name FROM user_profiles WHERE subject = 'stage6-restore-probe';")
if [[ "${restored_name//$'\r'/}" != "Stage 6 restore probe" ]]; then
  echo "PostgreSQL restore probe failed: ${restored_name}" >&2
  exit 1
fi

restored_object=$(production_compose run --rm --no-deps \
  --entrypoint /bin/sh \
  platform-minio-bootstrap -ec '
    mc alias set app http://platform-minio:9000 "${S3_ACCESS_KEY}" "${S3_SECRET_KEY}" >/dev/null
    mc cat "app/${S3_BUCKET}/rehearsal/restore-probe.txt"
  ')
if [[ "${restored_object}" != "immutable-stage6-restore-probe" ]]; then
  echo "MinIO restore probe failed" >&2
  exit 1
fi

expected_migrations=$(find "${repo_root}/backend/db/migrations" -maxdepth 1 \
  -type f -name '[0-9]*.sql' | wc -l | tr -d '[:space:]')
applied_migrations=$(production_compose exec -T \
  -e PGPASSWORD=rehearsal-postgres-bootstrap \
  platform-postgres \
  psql --host 127.0.0.1 --username platform_bootstrap --dbname platform \
    --tuples-only --no-align \
    --command 'SELECT count(*) FROM goose_db_version WHERE is_applied AND version_id > 0;')
if [[ "${applied_migrations//[[:space:]]/}" != "${expected_migrations}" ]]; then
  echo "migration rehearsal expected ${expected_migrations} applied migrations, got ${applied_migrations}" >&2
  exit 1
fi

"${script_dir}/smoke-production.sh"
rm -f "${repo_root}/rehearsal-compose.log"
echo "production-like release rehearsal passed"

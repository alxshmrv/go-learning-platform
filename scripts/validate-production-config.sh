#!/usr/bin/env bash
set -euo pipefail

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
# shellcheck source=production-common.sh
source "${script_dir}/production-common.sh"

load_production_env
unset PRODUCTION_COMPOSE_EXTRA_FILE
require_commands docker jq
require_variables \
  PLATFORM_DOMAIN KEYCLOAK_DOMAIN ACME_EMAIL PLATFORM_PROXY_IP \
  TELEGRAM_OIDC_CLIENT_ID TELEGRAM_OIDC_CLIENT_SECRET \
  MINIO_ROOT_USER MINIO_ROOT_PASSWORD S3_ACCESS_KEY S3_SECRET_KEY S3_BUCKET \
  BACKUP_AGE_RECIPIENT BACKUP_OUTPUT_DIR

"${repo_root}/scripts/test-keycloak-session-policy.sh"
"${repo_root}/scripts/test-keycloak-telegram-config.sh"

if [[ ! "${TELEGRAM_OIDC_CLIENT_ID}" =~ ^[0-9]+$ ]]; then
  echo "TELEGRAM_OIDC_CLIENT_ID must be numeric" >&2
  exit 1
fi

config_file=$(mktemp "${TMPDIR:-/tmp}/platform-production-config.XXXXXX")
cleanup() {
  rm -f "${config_file}"
}
trap cleanup EXIT INT TERM

production_compose config --quiet
production_compose config --format json > "${config_file}"

jq -e \
  --arg proxyIp "${PLATFORM_PROXY_IP}" \
  --arg platformDomain "${PLATFORM_DOMAIN}" \
  --arg keycloakDomain "${KEYCLOAK_DOMAIN}" \
  --arg telegramClientId "${TELEGRAM_OIDC_CLIENT_ID}" '
  ([.services | to_entries[] | select(.value.ports != null) | .key] == ["platform-proxy"]) and
  ([.services["platform-proxy"].ports[].published] | sort == ["443", "80"]) and
  (.services["platform-api"].ports == null) and
  (.services["platform-frontend"].ports == null) and
  (.services["platform-keycloak"].ports == null) and
  (.services["platform-minio"].ports == null) and
  (.services["platform-judge0-server"].ports == null) and
  (.services["platform-api"].environment.S3_ENDPOINT == "http://platform-minio:9000") and
  (.services["platform-api"].environment.S3_REGION == "us-east-1") and
  (.services["platform-keycloak"].environment.KC_PROXY_HEADERS == "xforwarded") and
  (.services["platform-keycloak"].environment.KC_PROXY_TRUSTED_ADDRESSES == $proxyIp) and
  (.services["platform-proxy"].networks.default.ipv4_address == $proxyIp) and
  (.services["platform-proxy"].networks.default.aliases | index($platformDomain) != null) and
  (.services["platform-proxy"].networks.default.aliases | index($keycloakDomain) != null) and
  (.services["platform-api"].depends_on["platform-content-seed"].condition == "service_completed_successfully") and
  (.services["platform-api"].depends_on["platform-keycloak-bootstrap"].condition == "service_completed_successfully") and
  (.services["platform-api"].depends_on["platform-keycloak-production-config"].condition == "service_completed_successfully") and
  (.services["platform-api"].depends_on["platform-keycloak-telegram-config"].condition == "service_completed_successfully") and
  (.services["platform-keycloak-telegram-config"].depends_on["platform-keycloak-production-config"].condition == "service_completed_successfully") and
  (.services["platform-keycloak-telegram-config"].environment.TELEGRAM_OIDC_REQUIRED == "true") and
  (.services["platform-keycloak-telegram-config"].environment.TELEGRAM_OIDC_CLIENT_ID == $telegramClientId) and
  (.services["platform-api"].depends_on["platform-minio-bootstrap"].condition == "service_completed_successfully")
' "${config_file}" >/dev/null

if [[ "${MINIO_ROOT_USER}" == "${S3_ACCESS_KEY}" ]]; then
  echo "production API must not use MinIO root credentials" >&2
  exit 1
fi
if [[ "${MINIO_ROOT_PASSWORD}" == "${S3_SECRET_KEY}" ]]; then
  echo "production API must not reuse the MinIO root password" >&2
  exit 1
fi

docker run --rm \
  --env "ACME_EMAIL=${ACME_EMAIL}" \
  --env "PLATFORM_DOMAIN=${PLATFORM_DOMAIN}" \
  --env "KEYCLOAK_DOMAIN=${KEYCLOAK_DOMAIN}" \
  --volume "${repo_root}/infrastructure/caddy/Caddyfile:/etc/caddy/Caddyfile:ro" \
  caddy:2.11.4-alpine@sha256:5f5c8640aae01df9654968d946d8f1a56c497f1dd5c5cda4cf95ab7c14d58648 \
  caddy validate --config /etc/caddy/Caddyfile >/dev/null

docker run --rm \
  --volume "${repo_root}/infrastructure/caddy/Caddyfile.rehearsal:/etc/caddy/Caddyfile:ro" \
  caddy:2.11.4-alpine@sha256:5f5c8640aae01df9654968d946d8f1a56c497f1dd5c5cda4cf95ab7c14d58648 \
  caddy validate --config /etc/caddy/Caddyfile >/dev/null

bash -n \
  "${repo_root}/scripts/production-common.sh" \
  "${repo_root}/scripts/backup-production.sh" \
  "${repo_root}/scripts/restore-production.sh" \
  "${repo_root}/scripts/smoke-production.sh" \
  "${repo_root}/scripts/validate-production-config.sh" \
  "${repo_root}/scripts/release-rehearsal.sh" \
  "${repo_root}/scripts/prepare-ci-docker-host.sh" \
  "${repo_root}/scripts/test-prepare-ci-docker-host.sh" \
  "${repo_root}/scripts/test-keycloak-session-policy.sh" \
  "${repo_root}/scripts/test-keycloak-telegram-config.sh" \
  "${repo_root}/infrastructure/keycloak/bootstrap.sh" \
  "${repo_root}/infrastructure/keycloak/session-policy.sh" \
  "${repo_root}/infrastructure/keycloak/configure-production.sh" \
  "${repo_root}/infrastructure/keycloak/configure-telegram.sh"

jq -e '
  ([.attributes[] | select(.name == "email")][0].required == null) and
  ([.attributes[] | select(.name == "firstName")][0].required == null) and
  ([.attributes[] | select(.name == "lastName")][0].required == null)
' "${repo_root}/infrastructure/keycloak/telegram-user-profile.json" >/dev/null
sh -n "${repo_root}/infrastructure/minio/bootstrap-production.sh"
sh -n \
  "${repo_root}/scripts/e2e-stack.sh" \
  "${repo_root}/scripts/test-e2e-stack.sh"

echo "production configuration contract passed"

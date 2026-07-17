#!/usr/bin/env bash
# shellcheck disable=SC2016
set -euo pipefail

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
# shellcheck source=production-common.sh
source "${script_dir}/production-common.sh"

load_production_env
require_commands curl docker jq
require_variables PLATFORM_DOMAIN KEYCLOAK_DOMAIN S3_ACCESS_KEY S3_SECRET_KEY S3_BUCKET

curl_args=(--fail --silent --show-error)
if [[ -n "${PRODUCTION_CA_CERT:-}" ]]; then
  curl_args+=(--cacert "${PRODUCTION_CA_CERT}")
fi
if [[ -n "${PRODUCTION_CURL_RESOLVE:-}" ]]; then
  for domain in "${PLATFORM_DOMAIN}" "${KEYCLOAK_DOMAIN}"; do
    host=${domain%%:*}
    if [[ "${domain}" == *:* ]]; then
      port=${domain##*:}
    else
      port=443
    fi
    curl_args+=(--resolve "${host}:${port}:${PRODUCTION_CURL_RESOLVE}")
  done
fi
status_args=(--silent --show-error)
status_args+=("${curl_args[@]:3}")

platform_url="https://${PLATFORM_DOMAIN}"
keycloak_url="https://${KEYCLOAK_DOMAIN}"
login_page=$(mktemp "${TMPDIR:-/tmp}/platform-login.XXXXXX")
cleanup() {
  rm -f "${login_page}"
}
trap cleanup EXIT INT TERM

live=$(curl "${curl_args[@]}" "${platform_url}/health/live")
ready=$(curl "${curl_args[@]}" "${platform_url}/health/ready")
[[ "${live}" == *'"status":"live"'* ]]
[[ "${ready}" == *'"status":"ready"'* ]]

issuer=$(curl "${curl_args[@]}" \
  "${keycloak_url}/realms/platform/.well-known/openid-configuration" | jq -r .issuer)
if [[ "${issuer}" != "${keycloak_url}/realms/platform" ]]; then
  echo "unexpected Keycloak issuer: ${issuer}" >&2
  exit 1
fi

valid_status=$(curl "${curl_args[@]}" --output "${login_page}" --write-out '%{http_code}' --get \
  --data-urlencode client_id=platform-web \
  --data-urlencode "redirect_uri=${platform_url}/" \
  --data-urlencode response_type=code \
  --data-urlencode scope=openid \
  --data-urlencode code_challenge=0123456789012345678901234567890123456789012 \
  --data-urlencode code_challenge_method=S256 \
  "${keycloak_url}/realms/platform/protocol/openid-connect/auth")
if [[ "${valid_status}" != "200" ]]; then
  echo "production redirect URI was rejected with ${valid_status}" >&2
  exit 1
fi
if ! grep -Fq '/realms/platform/broker/telegram/login' "${login_page}"; then
  echo "Telegram identity-provider button is missing from the production login page" >&2
  exit 1
fi
if ! grep -Fq 'Войти через Telegram' "${login_page}"; then
  echo "Telegram identity-provider label is missing from the production login page" >&2
  exit 1
fi

local_status=$(curl "${status_args[@]}" --output /dev/null --write-out '%{http_code}' --get \
  --data-urlencode client_id=platform-web \
  --data-urlencode redirect_uri=http://localhost:3100/ \
  --data-urlencode response_type=code \
  --data-urlencode scope=openid \
  --data-urlencode code_challenge=0123456789012345678901234567890123456789012 \
  --data-urlencode code_challenge_method=S256 \
  "${keycloak_url}/realms/platform/protocol/openid-connect/auth" || true)
if [[ "${local_status}" == "200" || "${local_status}" == "302" ]]; then
  echo "local redirect URI is still accepted in production" >&2
  exit 1
fi

admin_status=$(curl "${status_args[@]}" --output /dev/null --write-out '%{http_code}' \
  "${keycloak_url}/admin/" || true)
if [[ "${admin_status}" != "404" ]]; then
  echo "public Keycloak admin route returned ${admin_status}, want 404" >&2
  exit 1
fi

smoke_key="stage6-smoke/$(date -u +%Y%m%dT%H%M%SZ)-$$.txt"
production_compose run --rm --no-deps \
  --entrypoint /bin/sh \
  -e "SMOKE_KEY=${smoke_key}" \
  platform-minio-bootstrap -ec '
    mc alias set app http://platform-minio:9000 "${S3_ACCESS_KEY}" "${S3_SECRET_KEY}" >/dev/null
    printf stage6-minio-contract | mc pipe "app/${S3_BUCKET}/${SMOKE_KEY}" >/dev/null
    test "$(mc cat "app/${S3_BUCKET}/${SMOKE_KEY}")" = stage6-minio-contract
    mc stat "app/${S3_BUCKET}/${SMOKE_KEY}" >/dev/null
    if mc admin info app >/dev/null 2>&1; then
      echo "application credentials unexpectedly have MinIO admin access" >&2
      exit 1
    fi
    mc rm "app/${S3_BUCKET}/${SMOKE_KEY}" >/dev/null
    if mc stat "app/${S3_BUCKET}/${SMOKE_KEY}" >/dev/null 2>&1; then
      echo "deleted smoke object is still readable" >&2
      exit 1
    fi
  '

echo "production smoke passed: TLS, health, Telegram login, Keycloak origin and MinIO contract"

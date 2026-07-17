#!/usr/bin/env bash
set -euo pipefail

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
repo_root=$(CDPATH='' cd -- "${script_dir}/.." && pwd)
provisioner="${repo_root}/infrastructure/keycloak/configure-telegram.sh"
profile="${repo_root}/infrastructure/keycloak/telegram-user-profile.json"
fixture_dir=$(mktemp -d "${TMPDIR:-/tmp}/keycloak-telegram-config.XXXXXX")
fake_kcadm="${fixture_dir}/kcadm.sh"
log_file="${fixture_dir}/kcadm.log"
state_file="${fixture_dir}/kcadm.state"

cleanup() {
  rm -rf "${fixture_dir}"
}
trap cleanup EXIT INT TERM

cat > "${fake_kcadm}" <<'FAKE_KCADM'
#!/usr/bin/env bash
set -euo pipefail

printf '%s\n' "$*" >> "${FAKE_KCADM_LOG}"

if [[ "${1:-}" == "get" && "${2:-}" == "identity-provider/instances/telegram" ]]; then
  [[ "${FAKE_PROVIDER_EXISTS:-false}" == "true" ]]
  exit
fi

if [[ "${1:-}" == "get" && "${2:-}" == "identity-provider/instances/telegram/mappers" ]]; then
  if [[ -n "${FAKE_MAPPER_ID:-}" ]]; then
    printf '%s,%s\n' "${FAKE_MAPPER_ID}" "${FAKE_MAPPER_NAME:-telegram-student-role}"
  fi
  if [[ -s "${FAKE_KCADM_STATE}" ]]; then
    cat "${FAKE_KCADM_STATE}"
  fi
  exit
fi

if [[ "${1:-}" == "create" && "${2:-}" == "identity-provider/instances/telegram/mappers" ]]; then
  printf '%s,%s\n' created-mapper telegram-student-role > "${FAKE_KCADM_STATE}"
  exit
fi

if [[ "${1:-}" == "get" && "${2:-}" == identity-provider/instances/telegram/mappers/* ]]; then
  printf '{"identityProviderMapper":"%s","config":{"role":"%s"}}\n' \
    "${FAKE_MAPPER_TYPE:-oidc-hardcoded-role-idp-mapper}" \
    "${FAKE_MAPPER_ROLE:-student}"
  exit
fi
FAKE_KCADM
chmod +x "${fake_kcadm}"

run_provisioner() {
  FAKE_KCADM_LOG="${log_file}" \
  FAKE_KCADM_STATE="${state_file}" \
  KCADM_PATH="${fake_kcadm}" \
  TELEGRAM_USER_PROFILE_PATH="${profile}" \
  KC_BOOTSTRAP_ADMIN_USERNAME=test-admin \
  KC_BOOTSTRAP_ADMIN_PASSWORD=test-password \
  "$@" "${provisioner}"
}

: > "${log_file}"
: > "${state_file}"
run_provisioner env \
  TELEGRAM_OIDC_REQUIRED=false \
  TELEGRAM_OIDC_CLIENT_ID= \
  TELEGRAM_OIDC_CLIENT_SECRET= >/dev/null
if [[ -s "${log_file}" ]]; then
  echo "optional unconfigured provider called Keycloak" >&2
  exit 1
fi

if run_provisioner env \
  TELEGRAM_OIDC_REQUIRED=true \
  TELEGRAM_OIDC_CLIENT_ID= \
  TELEGRAM_OIDC_CLIENT_SECRET= >/dev/null 2>&1; then
  echo "required credentials were accepted while missing" >&2
  exit 1
fi
if run_provisioner env TELEGRAM_OIDC_CLIENT_ID=12345 TELEGRAM_OIDC_CLIENT_SECRET= >/dev/null 2>&1; then
  echo "partial credentials were accepted" >&2
  exit 1
fi
if run_provisioner env TELEGRAM_OIDC_CLIENT_ID=not-numeric TELEGRAM_OIDC_CLIENT_SECRET=test-secret >/dev/null 2>&1; then
  echo "non-numeric Telegram client ID was accepted" >&2
  exit 1
fi

: > "${log_file}"
: > "${state_file}"
run_provisioner env \
  TELEGRAM_OIDC_CLIENT_ID=12345 \
  TELEGRAM_OIDC_CLIENT_SECRET=test-secret \
  FAKE_PROVIDER_EXISTS=false >/dev/null
grep -Fq 'update users/profile -r platform' "${log_file}"
grep -Fq 'create identity-provider/instances -r platform' "${log_file}"
grep -Fq 'config.defaultScope=openid profile' "${log_file}"
grep -Fq 'config.syncMode=IMPORT' "${log_file}"
grep -Fq 'config.disableUserInfo=true' "${log_file}"
grep -Fq 'config.pkceMethod=S256' "${log_file}"
grep -Fq 'create identity-provider/instances/telegram/mappers -r platform' "${log_file}"
grep -Fq 'identityProviderMapper=oidc-hardcoded-role-idp-mapper' "${log_file}"
grep -Fq 'config.role=student' "${log_file}"
grep -Fq 'update identity-provider/instances/telegram -r platform -s enabled=true' "${log_file}"

: > "${log_file}"
: > "${state_file}"
run_provisioner env \
  TELEGRAM_OIDC_CLIENT_ID=12345 \
  TELEGRAM_OIDC_CLIENT_SECRET=test-secret \
  FAKE_PROVIDER_EXISTS=true \
  FAKE_MAPPER_ID=mapper-1 >/dev/null
grep -Fq 'update identity-provider/instances/telegram -r platform' "${log_file}"
grep -Fq 'update identity-provider/instances/telegram/mappers/mapper-1 -r platform' "${log_file}"

: > "${log_file}"
: > "${state_file}"
if run_provisioner env \
  TELEGRAM_OIDC_CLIENT_ID=12345 \
  TELEGRAM_OIDC_CLIENT_SECRET=test-secret \
  FAKE_PROVIDER_EXISTS=true \
  FAKE_MAPPER_ID=admin-mapper \
  FAKE_MAPPER_NAME=telegram-admin-role >/dev/null 2>&1; then
  echo "unexpected Telegram mapper was accepted" >&2
  exit 1
fi
if grep -Fq 'update identity-provider/instances/telegram -r platform -s enabled=true' "${log_file}"; then
  echo "Telegram provider was enabled with an unexpected mapper" >&2
  exit 1
fi

: > "${log_file}"
: > "${state_file}"
if run_provisioner env \
  TELEGRAM_OIDC_CLIENT_ID=12345 \
  TELEGRAM_OIDC_CLIENT_SECRET=test-secret \
  FAKE_PROVIDER_EXISTS=true \
  FAKE_MAPPER_ID=mapper-1 \
  FAKE_MAPPER_ROLE=admin >/dev/null 2>&1; then
  echo "Telegram mapper with an effective admin role was accepted" >&2
  exit 1
fi
if grep -Fq 'update identity-provider/instances/telegram -r platform -s enabled=true' "${log_file}"; then
  echo "Telegram provider was enabled after mapper postcondition failure" >&2
  exit 1
fi

jq -e '
  ([.attributes[] | select(.name == "username")][0].required == null) and
  ([.attributes[] | select(.name == "email")][0].required == null) and
  ([.attributes[] | select(.name == "firstName")][0].required == null) and
  ([.attributes[] | select(.name == "lastName")][0].required == null)
' "${profile}" >/dev/null

echo "Keycloak Telegram provisioning contract passed"

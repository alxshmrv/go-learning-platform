#!/usr/bin/env bash
set -euo pipefail

kcadm="${KCADM_PATH:-/opt/keycloak/bin/kcadm.sh}"
server="${KEYCLOAK_INTERNAL_URL:-http://platform-keycloak:18081}"
profile_file="${TELEGRAM_USER_PROFILE_PATH:-/opt/keycloak/bootstrap/telegram-user-profile.json}"
client_id="${TELEGRAM_OIDC_CLIENT_ID:-}"
client_secret="${TELEGRAM_OIDC_CLIENT_SECRET:-}"
required="${TELEGRAM_OIDC_REQUIRED:-false}"
provider_alias=telegram
role_mapper_name=telegram-student-role

case "${required}" in
  true|false) ;;
  *)
    echo "TELEGRAM_OIDC_REQUIRED must be true or false" >&2
    exit 1
    ;;
esac

if [[ -z "${client_id}" && -z "${client_secret}" ]]; then
  if [[ "${required}" == "true" ]]; then
    echo "Telegram OIDC credentials are required" >&2
    exit 1
  fi
  echo "Telegram OIDC credentials are not configured; skipping provider provisioning"
  exit 0
fi

if [[ -z "${client_id}" || -z "${client_secret}" ]]; then
  echo "TELEGRAM_OIDC_CLIENT_ID and TELEGRAM_OIDC_CLIENT_SECRET must be set together" >&2
  exit 1
fi
if [[ ! "${client_id}" =~ ^[0-9]+$ ]]; then
  echo "TELEGRAM_OIDC_CLIENT_ID must be the numeric client ID issued by BotFather" >&2
  exit 1
fi
if [[ ! -r "${profile_file}" ]]; then
  echo "Telegram user-profile configuration is not readable: ${profile_file}" >&2
  exit 1
fi

"${kcadm}" config credentials \
  --server "${server}" \
  --realm master \
  --user "${KC_BOOTSTRAP_ADMIN_USERNAME}" \
  --password "${KC_BOOTSTRAP_ADMIN_PASSWORD}"

# Password-based self-registration stays disabled. Brokered Telegram users are
# created by Keycloak's first-broker-login flow and do not need email or phone.
"${kcadm}" update realms/platform \
  -s registrationAllowed=false \
  -s resetPasswordAllowed=false \
  -s verifyEmail=false \
  -s internationalizationEnabled=true \
  -s 'supportedLocales=["ru"]' \
  -s defaultLocale=ru

"${kcadm}" update users/profile -r platform -f "${profile_file}"

provider_args=(
  -s "alias=${provider_alias}"
  -s 'displayName=Войти через Telegram'
  -s providerId=oidc
  -s enabled=false
  -s trustEmail=false
  -s storeToken=false
  -s addReadTokenRoleOnCreate=false
  -s linkOnly=false
  -s hideOnLogin=false
  -s config.syncMode=IMPORT
  -s config.authorizationUrl=https://oauth.telegram.org/auth
  -s config.tokenUrl=https://oauth.telegram.org/token
  -s config.jwksUrl=https://oauth.telegram.org/.well-known/jwks.json
  -s config.issuer=https://oauth.telegram.org
  -s config.useJwksUrl=true
  -s config.validateSignature=true
  -s config.disableUserInfo=true
  -s "config.clientId=${client_id}"
  -s "config.clientSecret=${client_secret}"
  -s config.clientAuthMethod=client_secret_basic
  -s 'config.defaultScope=openid profile'
  -s config.pkceEnabled=true
  -s config.pkceMethod=S256
)

if "${kcadm}" get "identity-provider/instances/${provider_alias}" -r platform >/dev/null 2>&1; then
  "${kcadm}" update "identity-provider/instances/${provider_alias}" -r platform "${provider_args[@]}"
else
  "${kcadm}" create identity-provider/instances -r platform "${provider_args[@]}"
fi

mapper_id=
while IFS=, read -r candidate_id candidate_name; do
  if [[ -z "${candidate_id}" && -z "${candidate_name}" ]]; then
    continue
  fi
  if [[ -z "${candidate_id}" || "${candidate_name}" != "${role_mapper_name}" ]]; then
    echo "Telegram OIDC provider has an unexpected identity mapper; refusing to enable it" >&2
    exit 1
  fi
  if [[ -n "${mapper_id}" ]]; then
    echo "Telegram OIDC provider has duplicate student role mappers; refusing to enable it" >&2
    exit 1
  fi
  mapper_id="${candidate_id}"
done < <("${kcadm}" get "identity-provider/instances/${provider_alias}/mappers" -r platform \
  --fields id,name --format csv --noquotes)

mapper_args=(
  -s "name=${role_mapper_name}"
  -s "identityProviderAlias=${provider_alias}"
  -s identityProviderMapper=oidc-hardcoded-role-idp-mapper
  -s config.role=student
)

if [[ -n "${mapper_id}" ]]; then
  "${kcadm}" update "identity-provider/instances/${provider_alias}/mappers/${mapper_id}" \
    -r platform "${mapper_args[@]}"
else
  "${kcadm}" create "identity-provider/instances/${provider_alias}/mappers" \
    -r platform "${mapper_args[@]}"
fi

# Verify the exact mapper set and effective mapper representation. This is a
# fail-closed postcondition: an old role/group mapper must never survive realm
# drift and silently grant more than the approved student role.
verified_mapper_id=
verified_mapper_count=0
while IFS=, read -r candidate_id candidate_name; do
  if [[ -z "${candidate_id}" && -z "${candidate_name}" ]]; then
    continue
  fi
  verified_mapper_count=$((verified_mapper_count + 1))
  if [[ -z "${candidate_id}" || "${candidate_name}" != "${role_mapper_name}" ]]; then
    echo "Telegram OIDC mapper postcondition failed: unexpected mapper" >&2
    exit 1
  fi
  verified_mapper_id="${candidate_id}"
done < <("${kcadm}" get "identity-provider/instances/${provider_alias}/mappers" -r platform \
  --fields id,name --format csv --noquotes)

if [[ "${verified_mapper_count}" -ne 1 || -z "${verified_mapper_id}" ]]; then
  echo "Telegram OIDC mapper postcondition failed: expected exactly one student mapper" >&2
  exit 1
fi

mapper_representation=$("${kcadm}" get \
  "identity-provider/instances/${provider_alias}/mappers/${verified_mapper_id}" -r platform)
mapper_type_pattern='"identityProviderMapper"[[:space:]]*:[[:space:]]*"oidc-hardcoded-role-idp-mapper"'
mapper_role_pattern='"role"[[:space:]]*:[[:space:]]*"student"'
if [[ ! "${mapper_representation}" =~ ${mapper_type_pattern} ]] || \
   [[ ! "${mapper_representation}" =~ ${mapper_role_pattern} ]]; then
  echo "Telegram OIDC mapper postcondition failed: mapper must grant only the student role" >&2
  exit 1
fi

# Publish the login button only after the role mapper exists, so a concurrent
# first broker login can never create an unclassified platform user.
"${kcadm}" update "identity-provider/instances/${provider_alias}" -r platform -s enabled=true

echo "Telegram OIDC provider configured"

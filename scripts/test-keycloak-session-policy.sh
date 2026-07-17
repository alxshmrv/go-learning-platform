#!/usr/bin/env bash
set -euo pipefail

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
repo_root=$(CDPATH='' cd -- "${script_dir}/.." && pwd)

# shellcheck source=../infrastructure/keycloak/session-policy.sh
source "${repo_root}/infrastructure/keycloak/session-policy.sh"

if [[ "${PLATFORM_ACCESS_TOKEN_LIFESPAN_SECONDS}" != "300" ]]; then
  echo "access token lifespan must remain five minutes" >&2
  exit 1
fi
if [[ "${PLATFORM_SESSION_LIFESPAN_SECONDS}" != "2592000" ]]; then
  echo "renewable browser session lifespan must remain thirty days" >&2
  exit 1
fi

jq -e \
  --argjson accessTokenLifespan "${PLATFORM_ACCESS_TOKEN_LIFESPAN_SECONDS}" \
  --argjson sessionLifespan "${PLATFORM_SESSION_LIFESPAN_SECONDS}" '
  .rememberMe == true and
  .accessTokenLifespan == $accessTokenLifespan and
  .ssoSessionIdleTimeout == $sessionLifespan and
  .ssoSessionMaxLifespan == $sessionLifespan and
  .ssoSessionIdleTimeoutRememberMe == $sessionLifespan and
  .ssoSessionMaxLifespanRememberMe == $sessionLifespan and
  .clientSessionIdleTimeout == 0 and
  .clientSessionMaxLifespan == 0 and
  .revokeRefreshToken == true and
  .refreshTokenMaxReuse == 0
' "${repo_root}/infrastructure/keycloak/realm-platform.json" >/dev/null

for provisioner in bootstrap.sh configure-production.sh; do
  if ! grep -Fq 'source /opt/keycloak/bootstrap/session-policy.sh' \
    "${repo_root}/infrastructure/keycloak/${provisioner}"; then
    echo "${provisioner} does not reconcile the shared session policy" >&2
    exit 1
  fi
  if ! grep -Fq 'apply_platform_session_policy "${kcadm}"' \
    "${repo_root}/infrastructure/keycloak/${provisioner}"; then
    echo "${provisioner} does not apply the shared session policy" >&2
    exit 1
  fi
done

echo "Keycloak session policy contract passed"

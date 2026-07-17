#!/usr/bin/env bash
set -euo pipefail

kcadm=/opt/keycloak/bin/kcadm.sh
server="${KEYCLOAK_INTERNAL_URL:-http://platform-keycloak:18081}"
# shellcheck source=session-policy.sh
source /opt/keycloak/bootstrap/session-policy.sh

"${kcadm}" config credentials \
  --server "${server}" \
  --realm master \
  --user "${KC_BOOTSTRAP_ADMIN_USERNAME}" \
  --password "${KC_BOOTSTRAP_ADMIN_PASSWORD}"

apply_platform_session_policy "${kcadm}"

ensure_user() {
  local username="$1"
  local password="$2"
  local role="$3"
  local first_name="$4"

  if ! "${kcadm}" get users -r platform -q exact=true -q username="${username}" \
    --fields username --format csv --noquotes | grep -Fxq "${username}"; then
    "${kcadm}" create users -r platform \
      -s username="${username}" \
      -s enabled=true \
      -s emailVerified=true
  fi

  local user_id
  user_id=$("${kcadm}" get users -r platform -q exact=true -q username="${username}" \
    --fields id --format csv --noquotes | tail -n 1)
  "${kcadm}" update "users/${user_id}" -r platform \
    -s firstName="${first_name}" \
    -s lastName=User \
    -s email="${username}@example.invalid" \
    -s emailVerified=true \
    -s 'requiredActions=[]'

  "${kcadm}" set-password -r platform \
    --username "${username}" \
    --new-password "${password}"
  "${kcadm}" add-roles -r platform \
    --uusername "${username}" \
    --rolename "${role}"
}

ensure_user "${DEV_STUDENT_USERNAME}" "${DEV_STUDENT_PASSWORD}" student Student
ensure_user "${DEV_ADMIN_USERNAME}" "${DEV_ADMIN_PASSWORD}" admin Admin

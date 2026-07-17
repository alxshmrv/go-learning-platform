#!/usr/bin/env bash
set -euo pipefail

kcadm=/opt/keycloak/bin/kcadm.sh
server="${KEYCLOAK_INTERNAL_URL:-http://platform-keycloak:18081}"
origin="${PLATFORM_PUBLIC_URL%/}"
# shellcheck source=session-policy.sh
source /opt/keycloak/bootstrap/session-policy.sh

if [[ ! "${origin}" =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?$ ]]; then
  echo "PLATFORM_PUBLIC_URL must be an HTTPS origin without path, query or fragment" >&2
  exit 1
fi

"${kcadm}" config credentials \
  --server "${server}" \
  --realm master \
  --user "${KC_BOOTSTRAP_ADMIN_USERNAME}" \
  --password "${KC_BOOTSTRAP_ADMIN_PASSWORD}"

apply_platform_session_policy "${kcadm}"

client_id=$("${kcadm}" get clients -r platform -q clientId=platform-web \
  --fields id --format csv --noquotes | tail -n 1)
if [[ -z "${client_id}" ]]; then
  echo "platform-web client does not exist" >&2
  exit 1
fi

"${kcadm}" update "clients/${client_id}" -r platform \
  -s "redirectUris=[\"${origin}/*\"]" \
  -s "webOrigins=[\"${origin}\"]" \
  -s "attributes.\"post.logout.redirect.uris\"=\"${origin}/*\""

configured=$("${kcadm}" get "clients/${client_id}" -r platform \
  --fields redirectUris,webOrigins,attributes)
grep -Fq "\"${origin}/*\"" <<<"${configured}"
grep -Fq "\"${origin}\"" <<<"${configured}"

if grep -Eq 'https?://(localhost|127\.0\.0\.1)' <<<"${configured}"; then
  echo "local redirect URI survived production provisioning" >&2
  exit 1
fi

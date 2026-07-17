#!/usr/bin/env bash

readonly PLATFORM_ACCESS_TOKEN_LIFESPAN_SECONDS=300
readonly PLATFORM_SESSION_LIFESPAN_SECONDS=2592000

apply_platform_session_policy() {
  local kcadm="${1:?kcadm path is required}"

  "${kcadm}" update realms/platform \
    -s rememberMe=true \
    -s accessTokenLifespan="${PLATFORM_ACCESS_TOKEN_LIFESPAN_SECONDS}" \
    -s ssoSessionIdleTimeout="${PLATFORM_SESSION_LIFESPAN_SECONDS}" \
    -s ssoSessionMaxLifespan="${PLATFORM_SESSION_LIFESPAN_SECONDS}" \
    -s ssoSessionIdleTimeoutRememberMe="${PLATFORM_SESSION_LIFESPAN_SECONDS}" \
    -s ssoSessionMaxLifespanRememberMe="${PLATFORM_SESSION_LIFESPAN_SECONDS}" \
    -s clientSessionIdleTimeout=0 \
    -s clientSessionMaxLifespan=0 \
    -s revokeRefreshToken=true \
    -s refreshTokenMaxReuse=0
}

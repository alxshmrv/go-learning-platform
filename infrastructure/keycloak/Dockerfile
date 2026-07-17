FROM quay.io/keycloak/keycloak:26.7.0@sha256:2eb3cd316835c990e69e26ade292ffa78f6fb0db7d5fc6377463c162e1979ac0 AS builder

ENV KC_DB=postgres \
    KC_HEALTH_ENABLED=true

RUN /opt/keycloak/bin/kc.sh build

FROM quay.io/keycloak/keycloak:26.7.0@sha256:2eb3cd316835c990e69e26ade292ffa78f6fb0db7d5fc6377463c162e1979ac0

COPY --from=builder /opt/keycloak/ /opt/keycloak/
COPY realm-platform.json /opt/keycloak/data/import/realm-platform.json
COPY --chmod=0755 bootstrap.sh /opt/keycloak/bootstrap/bootstrap.sh
COPY --chmod=0755 configure-production.sh /opt/keycloak/bootstrap/configure-production.sh
COPY --chmod=0755 configure-telegram.sh /opt/keycloak/bootstrap/configure-telegram.sh
COPY --chmod=0644 session-policy.sh /opt/keycloak/bootstrap/session-policy.sh
COPY --chmod=0644 telegram-user-profile.json /opt/keycloak/bootstrap/telegram-user-profile.json

USER 1000
ENTRYPOINT ["/opt/keycloak/bin/kc.sh"]

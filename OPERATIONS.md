# Production operations

Этот runbook описывает первую production-инсталляцию на одном Linux VPS. Source of truth по архитектуре —
[`ARCHITECTURE.md`](./ARCHITECTURE.md), по обязательным проверкам — [`TESTABILITY.md`](./TESTABILITY.md).

## Topology

- Caddy — единственная публичная точка входа на `80/443`; он получает и обновляет TLS certificates.
- Frontend, API, Keycloak, PostgreSQL, MinIO и Judge0 доступны только внутри Compose network.
- Keycloak доверяет `X-Forwarded-*` только статическому IP Caddy и публикует exact HTTPS issuer.
- Public hostnames внутри Compose являются aliases Caddy, поэтому API читает OIDC discovery/JWKS через тот же
  HTTPS issuer без hairpin-зависимости от публичного IP VPS.
- Production object storage — self-hosted MinIO на том же VPS. API использует отдельного least-privilege user,
  а не MinIO root credentials.
- PostgreSQL хранит platform и Keycloak в отдельных databases. Judge0 PostgreSQL/Redis — disposable execution
  infrastructure и не входят в application backup.

Это экономичная single-node topology, но не high availability: отказ или потеря VPS одновременно затрагивает
PostgreSQL, MinIO и приложение. Зашифрованный backup становится disaster-recovery копией только после переноса
вне этого VPS.

## Prerequisites

- Linux VPS с Docker Engine и Docker Compose plugin;
- DNS A/AAAA records для frontend и Keycloak domains, направленные на VPS;
- открытые входящие TCP `80/443`; остальные service ports не публикуются;
- `age`, `curl`, `jq` и `tar` на host;
- Telegram bot с включённым Web Login OIDC в `@BotFather`;
- свободное место минимум для текущих PostgreSQL data + MinIO data + одного временного backup bundle;
- age identity создана и сохранена вне VPS; на VPS хранится только public recipient.

Регулярно контролируй свободное место Docker volumes и `BACKUP_OUTPUT_DIR`. Сам факт небольшого текущего объёма
не отменяет алерт до заполнения диска.

## Telegram OIDC setup

Telegram используется как [standard OIDC provider](https://core.telegram.org/bots/telegram-login), отдельный auth
service или Keycloak plugin не нужен. В `@BotFather` открой `Bot Settings → Web Login`, создай OIDC client и зафиксируй:

- allowed callback `https://<KEYCLOAK_DOMAIN>/realms/platform/broker/telegram/endpoint`;
- frontend origin `https://<PLATFORM_DOMAIN>` в списке разрешённых URLs;
- signing algorithm `RS256`;
- выданные numeric client ID и client secret.

Запиши credentials в `.env.production` как `TELEGRAM_OIDC_CLIENT_ID` и `TELEGRAM_OIDC_CLIENT_SECRET`. Платформа
запрашивает только `openid profile`: scopes `email`, `phone` и `telegram:bot_access` намеренно не используются.
Production config требует оба значения и не запускает API, если Telegram provider не настроен. После rotation
secret повторно запусти one-shot job и smoke:

```bash
docker compose --env-file .env.production \
  -f docker-compose.yml -f docker-compose.production.yml \
  up --no-deps --force-recreate platform-keycloak-telegram-config
PRODUCTION_ENV_FILE=.env.production make production-smoke
```

Первый Telegram login создаёт в Keycloak только роль `student`. Первый валидный API request создаёт отдельную
`platform_users` row в application PostgreSQL; Keycloak database не используется как бизнес-таблица пользователей.
После первого production start пройди один manual acceptance в приватном окне: нажми `Войти через Telegram`,
подтверди вход, убедись в возврате в SPA без запроса email/phone и в отсутствии admin navigation. Затем проверь,
что новый `sub` появился в `platform_users`; автоматический smoke намеренно не использует реальный Telegram account.

## First start and update

```bash
cp .env.production.example .env.production
# Fill all placeholders with independent secrets and real domains.
PRODUCTION_ENV_FILE=.env.production make production-config
docker compose --env-file .env.production \
  -f docker-compose.yml -f docker-compose.production.yml \
  up --build -d --wait
PRODUCTION_ENV_FILE=.env.production make production-smoke
```

`production-config` проверяет topology, required secrets, internal-only services, MinIO credential separation,
Caddy config, shell syntax, Keycloak token/session policy и Telegram OIDC contract. Production one-shot jobs применяют 5-минутный access
token, 30-дневные SSO/client limits и strict refresh-token rotation даже к уже существующему realm, затем заменяет
local Keycloak origins точным frontend HTTPS origin; wildcard или localhost не остаются. Уже истёкшую сессию
продлить невозможно: после обновления такой пользователь входит заново один раз.

Перед каждым release:

```bash
make release-check
```

Команда выполняет unit/integration/fuzz/race/security/frontend/E2E/container gates и production-like rehearsal.
В GitHub тот же тяжёлый remote boundary запускается вручную workflow `Release readiness`; обычный push/PR выполняет
bounded CI без cold Judge0 build и destructive rehearsal. Успешный push/PR CI не заменяет release gate.
`make release-rehearsal` отдельно поднимает TLS topology, создаёт данные, делает backup, удаляет volumes,
восстанавливает обе databases и MinIO, накатывает migrations и повторяет внешний smoke.

## Backup

```bash
PRODUCTION_ENV_FILE=.env.production make backup
```

Backup на короткое время останавливает публичный proxy, frontend, API и Keycloak, затем:

1. создаёт и проверяет custom-format dumps `platform` и `keycloak`;
2. зеркалирует private MinIO bucket;
3. записывает manifest и SHA-256 каждого payload file;
4. шифрует bundle для `BACKUP_AGE_RECIPIENT`;
5. создаёт checksum encrypted artifact и возвращает stack в healthy state.

Скопируй `.tar.age` и `.sha256` в защищённое off-host хранилище. Не храни age identity рядом с backup или на
том же VPS. Периодический успешный backup без проверенного restore не считается достаточным доказательством.

## Restore

Restore destructive. Сначала разверни чистый stack с теми же `S3_BUCKET` и roles, затем явно укажи artifact:

```bash
BACKUP_ARTIFACT=/secure/path/platform-YYYYMMDDTHHMMSSZ.tar.age \
BACKUP_AGE_IDENTITY_FILE=/secure/path/age-identity.txt \
RESTORE_CONFIRM=restore-production-data \
PRODUCTION_ENV_FILE=.env.production \
make restore

PRODUCTION_ENV_FILE=.env.production make production-smoke
```

Restore проверяет checksum encrypted artifact, целостность age ciphertext при расшифровании, archive paths/types,
inner checksums и bucket identity. По умолчанию он отказывается писать в непустой MinIO bucket. `RESTORE_ALLOW_NONEMPTY=true` разрешён
только для осознанной полной замены bucket после отдельной копии текущих данных.

Внешний checksum защищает от случайного повреждения, но не является подписью отправителя. Восстанавливай только
artifact из контролируемого off-host backup repository с ограниченным write access.

## External monitoring and recovery

Внешний monitor должен проверять `https://<frontend-domain>/health/live` и `/health/ready` с другой машины.
После DNS/TLS, Keycloak, Telegram, storage или release изменений запускай `make production-smoke`: он проверяет TLS,
readiness, issuer, exact redirect origin, Telegram broker button, закрытый Keycloak admin route и MinIO put/read/delete/least privilege.

При инциденте сначала сохраняй logs и текущее состояние:

```bash
docker compose --env-file .env.production \
  -f docker-compose.yml -f docker-compose.production.yml \
  ps -a
docker compose --env-file .env.production \
  -f docker-compose.yml -f docker-compose.production.yml \
  logs --no-color --tail=500
```

Live deploy не автоматизирован и выполняется только по прямому решению владельца. Этот runbook и rehearsal
доказывают release contract, но не утверждают, что конкретный production VPS уже развёрнут.

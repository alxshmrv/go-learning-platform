# Go Learning Platform — Implementation Status

> Срез на 16 июля 2026 года. Этот документ фиксирует фактически реализованное состояние. Целевой продукт описывает `PRODUCT.md`, техническую цель — `ARCHITECTURE.md`, обязательный scope и критерии готовности — `MVP.md`.

## Текущий этап

**Stage 2A complete: Content spine.** MVP ещё не готов; следующая продуктовая граница — ограниченный Judge0 stdout risk spike, после него — Stage 2B Content completion.

Платформа теперь имеет один реальный сквозной опубликованный урок: admin редактирует working copy, проверяет preview и создаёт immutable numbered version, а student видит только последнюю публикацию. Demo lesson остаётся заменяемой технической fixture, а не наполнением курса; Runner, progress, community, Project Library и production deployment ещё не готовы.

## Прогресс по этапам MVP

| Этап | Статус | Фактический результат |
| --- | --- | --- |
| 0. Foundation | Complete | Go/Vue scaffold, feature boundaries, PostgreSQL, goose/sqlc/migrator, Keycloak, MinIO, Makefile, full dependency-aware Compose и CI gates работают. |
| 1. Identity и shell | Complete | Authorization Code + PKCE, login/logout, JWT issuer/audience/signature validation, student/admin guards, persisted UserProfile, private avatar и wide console shell проверены end-to-end. |
| 2A. Content spine | Complete | Versioned content schema, immutable published versions, четыре базовых block types, отдельная demo fixture, student course/lesson и минимальный admin Draft → Preview → Published flow проверены end-to-end. |
| 2B. Content completion | Not started | Tree operations, image/video/остальные blocks и полноценный authoring UX отложены до короткого Judge0 spike. |
| 3. Practice | UI prototype only | Monaco находится на отдельном lazy prototype route и освобождает editor/model при unmount. Autosave, Format, Runner, hidden tests, result persistence и Judge0 отсутствуют. |
| 4. Progress | Not started | Dashboard читает реальное количество published lessons, но progress/activity readouts остаются нулевыми. Расчёта completion, active time, streak и achievements нет. |
| 5. Community и projects | Not started | Comments и Project Library представлены навигацией и empty states. Импорт, snapshots, annotations и moderation отсутствуют. |
| 6. Production readiness | Partial foundation | Есть pinned multi-stage images, full-service production override, required production secrets, healthchecks, security headers и CI smoke. Не выполнены deploy, TLS/reverse proxy, backups, external probes и Runner isolation. |

## Реализованный срез

### Frontend

- Vue 3 + TypeScript + Vite + Tailwind CSS SPA; server state хранится в TanStack Query.
- Весь application UI открывается только после Keycloak login; public landing отсутствует.
- `keycloak-js` использует Authorization Code Flow + PKCE S256, обновляет access token и выполняет logout через IdP.
- Router создаётся после обработки OIDC callback, поэтому authorization code не остаётся в URL.
- Student не видит admin navigation и перенаправляется с `/admin`; admin route дополнительно подтверждает роль через API.
- Реальный профиль читает и сохраняет display name и C# preference, загружает/показывает/удаляет private avatar. Несохранённый form draft не перезаписывается Query refetch или avatar mutation, а shell берёт display name из UserProfile с token claim только как начальным fallback.
- Routes: dashboard, реальная published course map, реальный published lesson, отдельный practice prototype, projects, profile, admin и not-found.
- Student course tree и lesson page читают только published content. Markdown/callout/C# blocks получают server-rendered safe HTML, code выводится как text, а C# comparison раскрывается по profile preference.
- Admin surface содержит минимальный редактор working copy для title, summary и четырёх block types; save, preview и publish имеют явные pending/error/dirty состояния и optimistic revision contract. При 409 локальная редакция сохраняется, повторная запись блокируется, а явное действие загружает актуальную server revision; пользовательские ошибки content flow отображаются по стабильным Problem Details codes на русском языке.
- Единый PC Web shell по `DESIGN.md`: ширина viewport минус 64px, минимальная shell width 880px, mobile layout отсутствует.
- Языковой brand layer использует официальный Aqua Go wordmark с отдельным `BACKEND` descriptor; старый самодельный `G>` mark удалён.
- Восемь оптимизированных page-specific gopher poses встроены в masthead, dashboard, course, practice, projects, profile, admin и 404; изображения занимают около 554 KB вместо 2.16 MB, остаются декоративными, а footer содержит Renee French / CC BY 4.0 attribution и explicit unofficial-project notice.
- CSS разделён на tokens, base, shell, primitives и page-level modules без изменения визуальной системы; common styles shared components принадлежат `primitives.css`/scoped component style, а page modules — composition и уникальным surfaces.
- Повторяемый console chrome вынесен в typed `shared/ui` primitives: единые SVG `ForwardCue`/`ChromeIcon`, title plates, signal links, status lights и utility notices. Unicode/font glyphs и дублированная разметка этих контрактов удалены из pages/layout.
- Frontend dependency ownership закреплён ESLint для alias и relative paths: `shared` не зависит от верхних слоёв, features не зависят от pages/layouts, route compositions получают данные через feature APIs и не импортируют transport напрямую; typed named-route catalog остаётся единственным источником внутренних paths/navigation metadata.
- Lazy Monaco Go editor остаётся безопасной UI-поверхностью: Run не исполняет код, Format disabled; библиотека вынесена в отдельный стабильный `monaco-editor` vendor chunk.
- Admin status surface показывает только реально проверяемые session policy и aggregate API dependencies; Judge0 честно обозначен как not connected.
- 64 Vitest tests проверяют auth refresh/failure, route policy, API error/cancellation contracts, профиль/avatar, course/lesson/admin loading/error/empty states, conflict recovery, admin content flow, shell и shared chrome; 8 изолированных Playwright scenarios дополнительно проверяют реальный publish → student read journey, C# preference, axe и visual baselines lesson/admin.

### Backend и data

- Go module `platform/backend`: `go 1.26.0`, toolchain `go1.26.5`, `net/http` и `log/slog`.
- `cmd/api` вручную собирает config, `pgxpool`, OIDC verifier, S3 adapter, feature service и HTTP boundary.
- `cmd/migrate` применяет embedded SQL migrations через goose; `sqlc` генерирует `internal/dbsql` из reviewable SQL.
- PostgreSQL хранит `user_profiles` и content spine `course → section → module → lesson → lesson_version → lesson_block`; singleton index закрепляет продуктовый инвариант одного курса. Keycloak использует отдельную database на том же PostgreSQL service. Bootstrap, migrations, API runtime и Keycloak используют разные роли; `platform_app` не является superuser, не имеет schema DDL и не может подключиться к identity database.
- Student course/lesson, profile/avatar и admin session/content endpoints защищены bearer JWT; admin content дополнительно требует роль `admin`.
- `learning` service валидирует working-copy transitions и block payloads. PostgreSQL adapter заменяет draft blocks и публикует новую версию в явных transactions с row lock и optimistic revision check.
- Database triggers запрещают update/delete published lesson metadata и insert/update/delete принадлежащих published version blocks. Публикация v2 сохраняет v1 без изменений.
- Markdown рендерится Goldmark без raw HTML и проходит server-side allowlist sanitizer; unsafe link schemes отклоняются.
- OIDC boundary фиксирует issuer, audience и RS256; controlled issuer/JWKS contracts проверяют claims mapping, wrong issuer/audience, expiry, missing subject и discovery cancellation. API независимо проверяет realm roles `student`/`admin`.
- Avatar ограничен 2 MiB, допускает PNG/JPEG/WebP, проверяет фактический media type и хранится в private S3-compatible bucket. Metadata меняется атомарным swap/clear в PostgreSQL, а идемпотентный post-commit object cleanup ограничен отдельным deadline и логирует неуспех без ложного rollback уже сохранённого профиля.
- `GET /api/v1/profile` после provisioning остаётся чистым чтением и не создаёт новую PostgreSQL row version.
- Public `GET /health/live`; readiness проверяет PostgreSQL и object storage параллельно под единым deadline.
- Problem Details, stable content error codes, body limits, strict JSON, request ID, panic recovery, timeouts и graceful shutdown. Optimistic revision проходит через HTTP/service/PostgreSQL как `int32`, поэтому JSON-значение вне диапазона PostgreSQL `INTEGER` отклоняется на decode boundary и не может обернуться при narrowing conversion. Lifecycle tests доказывают drain активного request до отмены base context и forced cancellation после deadline. Единый HTTP boundary пишет один structured record со status/response bytes; 5xx дополнительно содержит route, request ID и исходную cause.

### Containers и DX

- Base Compose graph: `platform-postgres` → role/database bootstrap → migrator → local content seed, параллельно Keycloak/MinIO bootstrap, затем API → frontend.
- Realm, clients, roles и audience mapper хранятся в Git без credentials; local student/admin создаются идемпотентным env-driven bootstrap.
- PostgreSQL 18.4, Keycloak 26.7.0 и MinIO/mc images закреплены tag + multi-arch digest.
- Production override требует явные secrets/public issuer, отключает local demo-user и demo-content bootstrap, запускает optimized Keycloak и не публикует API host port.
- Root Makefile содержит реальные targets для build/test/lint, integration/E2E, sqlc generation, migrations и повторяемой local demo seed.
- `docker-compose.e2e.yml` и `scripts/e2e-stack.sh` поднимают отдельный project на портах `13100/15200/18082`, создают одноразовые PostgreSQL/MinIO volumes, сбрасывают content fixture перед каждым Playwright test и удаляют весь graph после suite; developer stack и его data не переиспользуются.
- Integration tests через Testcontainers проверяют clean/upgrade migration path, singleton курса, profile/avatar persistence, S3 adapter, atomic content transactions, все направления mutation published blocks, v1 immutability after v2 и rollback при ошибке block replacement.

## Честные ограничения

- Реального наполнения курса пока нет: существует только одна заменяемая demo fixture. Поддерживаются лишь Markdown, code, callout и C# comparison; tree editing, images, video, practice blocks и богатый authoring UX отложены до Stage 2B.
- Judge0 ещё не входит в Compose: Run/Format, hidden tests, autosave и submission state отсутствуют.
- Нет progress, achievements, comments, project import/viewer и content moderation.
- Production deploy, TLS, backup/restore и внешний uptime probe не выполнялись.
- Realm export разрешает только local SPA origins; перед production deploy нужно явно provision exact HTTPS redirect URI/web origin выбранного домена.
- Pinned MinIO community image годится для local prototype; выбор поддерживаемого S3-compatible production provider остаётся обязательным production-решением.

## Фактические host ports

| Service | Host |
| --- | --- |
| Frontend | `http://localhost:3100` |
| API health/debug | `http://127.0.0.1:5200/health/ready` |
| Keycloak / realm issuer | `http://keycloak.localhost:18081/realms/platform` |
| PostgreSQL | internal only: `platform-postgres:5432` |
| MinIO API | internal only: `platform-minio:9000` |

Эти host ports являются фиксированным local contract. Неподдерживаемые `FRONTEND_PORT`/`KEYCLOAK_PORT` overrides удалены, чтобы issuer и Keycloak realm redirect URI не расходились с реально слушающими портами.

Playwright не использует эти developer ports: disposable E2E project публикует frontend `13100`, API `15200` и Keycloak `18082`, после чего удаляет свои containers, network и volumes.

## Проверенный baseline

```text
go tool sqlc generate + clean generated diff
go test -coverprofile=coverage.out ./...
go test -tags=integration ./...
go test -race ./...
go vet ./...
go tool staticcheck ./...
go tool govulncheck ./...
npm run typecheck
npm run lint
npm test
npm run test:coverage
npm run build
npm run test:e2e
npm audit
docker compose config
docker compose -f docker-compose.yml -f docker-compose.e2e.yml config
docker compose -f docker-compose.yml -f docker-compose.production.yml config
docker compose up --build -d --wait
```

Desktop visual baselines находятся в `frontend/e2e/__screenshots__/desktop-chromium/`. Текущий developer Compose graph после smoke остаётся поднятым и healthy; one-shot bootstrap/migrator/content-seed containers завершаются с code 0. E2E graph после штатного Playwright завершения отсутствует вместе со своими volumes.

## Следующая граница реализации

Ограниченный Judge0 stdout risk spike:

1. Создать узкий consumer-owned `coderunner` contract и concrete Judge0 HTTP adapter.
2. Подключить Judge0 только во внутреннюю Compose network и не давать browser прямого доступа.
3. Провести одну небольшую stdout-программу через backend boundary с bounded polling/cancellation и контролируемым contract server в tests.
4. Добавить один full-stack smoke без progress, hidden tests, autosave, solution flow и полноценного task editor.

После spike следующая продуктовая граница — Stage 2B Content completion. Полный Practice по-прежнему остаётся Stage 3.

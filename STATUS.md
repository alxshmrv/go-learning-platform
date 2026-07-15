# Go Learning Platform — Implementation Status

> Срез на 15 июля 2026 года. Этот документ фиксирует фактически реализованное состояние. Целевой продукт описывает `PRODUCT.md`, техническую цель — `ARCHITECTURE.md`, обязательный scope и критерии готовности — `MVP.md`.

## Текущий этап

**Stage 1 complete: Foundation + Identity и shell.** MVP ещё не готов; следующая продуктовая граница — Stage 2 Content platform.

Платформа остаётся каркасным PC Web prototype без учебного наполнения. Завершённый Stage 1 означает, что инфраструктура, защищённая сессия и профиль работают end-to-end; это не означает готовность контента, Runner, progress, community или production deployment.

## Прогресс по этапам MVP

| Этап | Статус | Фактический результат |
| --- | --- | --- |
| 0. Foundation | Complete | Go/Vue scaffold, feature boundaries, PostgreSQL, goose/sqlc/migrator, Keycloak, MinIO, Makefile, full dependency-aware Compose и CI gates работают. |
| 1. Identity и shell | Complete | Authorization Code + PKCE, login/logout, JWT issuer/audience/signature validation, student/admin guards, persisted UserProfile, private avatar и wide console shell проверены end-to-end. |
| 2. Content platform | Not started | Course, lesson и admin modules остаются placeholder surfaces. Versioned content schema, Draft/Preview/Published и реальные lesson queries отсутствуют. |
| 3. Practice | UI prototype only | Monaco загружается вместе с lazy lesson route и освобождает editor/model при unmount. Autosave, Format, Runner, hidden tests, result persistence и Judge0 отсутствуют. |
| 4. Progress | Not started | Dashboard показывает статические readouts. Расчёта completion, active time, streak и achievements нет. |
| 5. Community и projects | Not started | Comments и Project Library представлены навигацией и empty states. Импорт, snapshots, annotations и moderation отсутствуют. |
| 6. Production readiness | Partial foundation | Есть pinned multi-stage images, full-service production override, required production secrets, healthchecks, security headers и CI smoke. Не выполнены deploy, TLS/reverse proxy, backups, external probes и Runner isolation. |

## Реализованный срез

### Frontend

- Vue 3 + TypeScript + Vite + Tailwind CSS SPA; server state хранится в TanStack Query.
- Весь application UI открывается только после Keycloak login; public landing отсутствует.
- `keycloak-js` использует Authorization Code Flow + PKCE S256, обновляет access token и выполняет logout через IdP.
- Router создаётся после обработки OIDC callback, поэтому authorization code не остаётся в URL.
- Student не видит admin navigation и перенаправляется с `/admin`; admin route дополнительно подтверждает роль через API.
- Реальный профиль читает и сохраняет display name и C# preference, загружает/показывает/удаляет private avatar.
- Routes: dashboard, course, lesson/practice prototype, projects, profile, admin и not-found.
- Единый PC Web shell по `DESIGN.md`: ширина viewport минус 64px, минимальная shell width 880px, mobile layout отсутствует.
- Языковой brand layer использует официальный Aqua Go wordmark с отдельным `BACKEND` descriptor; старый самодельный `G>` mark удалён.
- Восемь page-specific gopher poses встроены в masthead, dashboard, course, practice, projects, profile, admin и 404; изображения декоративны, а footer содержит Renee French / CC BY 4.0 attribution и explicit unofficial-project notice.
- Lazy Monaco Go editor остаётся безопасной UI-поверхностью: Run не исполняет код, Format disabled.
- Vitest и 6 Playwright scenarios проверяют PKCE login, роли, профиль/avatar, wide layout, navigation и visual baselines.

### Backend и data

- Go module `platform/backend`: `go 1.26.0`, toolchain `go1.26.5`, `net/http` и `log/slog`.
- `cmd/api` вручную собирает config, `pgxpool`, OIDC verifier, S3 adapter, feature service и HTTP boundary.
- `cmd/migrate` применяет embedded SQL migrations через goose; `sqlc` генерирует `internal/dbsql` из reviewable SQL.
- PostgreSQL хранит `user_profiles`, привязанные к immutable Keycloak `sub`; Keycloak использует отдельную database на том же PostgreSQL service.
- `GET/PUT /api/v1/profile`, `GET/PUT/DELETE /api/v1/profile/avatar` и `GET /api/v1/admin/session` защищены bearer JWT.
- OIDC boundary фиксирует issuer, audience и RS256; API независимо проверяет realm roles `student`/`admin`.
- Avatar ограничен 2 MiB, допускает PNG/JPEG/WebP, проверяет фактический media type и хранится в private S3-compatible bucket.
- Public `GET /health/live`; readiness проверяет PostgreSQL и object storage.
- Problem Details, body limits, strict JSON, request ID, access log, panic recovery, timeouts и graceful shutdown.

### Containers и DX

- Base Compose graph: `platform-postgres` → migrator/Keycloak, `platform-minio` → bucket bootstrap, Keycloak → local-user bootstrap, затем API → frontend.
- Realm, clients, roles и audience mapper хранятся в Git без credentials; local student/admin создаются идемпотентным env-driven bootstrap.
- PostgreSQL 18.4, Keycloak 26.7.0 и MinIO/mc images закреплены tag + multi-arch digest.
- Production override требует явные secrets/public issuer, отключает local demo-user bootstrap, запускает optimized Keycloak и не публикует API host port.
- Root Makefile содержит реальные targets для build/test/lint, integration/E2E, sqlc generation и migrations.
- Integration tests через Testcontainers проверяют migration up/down на PostgreSQL и S3 put/get/delete на MinIO.

## Честные ограничения

- Реального учебного контента и demo fixtures пока нет; course/lesson/admin screens не подключены к PostgreSQL.
- Judge0 ещё не входит в Compose: Run/Format, hidden tests, autosave и submission state отсутствуют.
- Нет progress, achievements, comments, project import/viewer и content moderation.
- Production deploy, TLS, backup/restore и внешний uptime probe не выполнялись.
- Realm export разрешает только local SPA origins; перед production deploy нужно явно provision exact HTTPS redirect URI/web origin выбранного домена.
- Pinned MinIO community image годится для local prototype; выбор поддерживаемого S3-compatible production provider остаётся обязательным production-решением.
- Репозиторий инициализирован, но первый commit ещё не создан.

## Фактические host ports

| Service | Host |
| --- | --- |
| Frontend | `http://localhost:3100` |
| API health/debug | `http://127.0.0.1:5200/health/ready` |
| Keycloak / realm issuer | `http://keycloak.localhost:18081/realms/platform` |
| PostgreSQL | internal only: `platform-postgres:5432` |
| MinIO API | internal only: `platform-minio:9000` |

## Проверенный baseline

```text
go tool sqlc generate + clean generated diff
go test ./...
go test -tags=integration ./...
go test -race ./...
go vet ./...
go tool staticcheck ./...
go tool govulncheck ./...
npm run typecheck
npm run lint
npm test
npm run build
npm run test:e2e
npm audit
docker compose config
docker compose -f docker-compose.yml -f docker-compose.production.yml config
docker compose up --build -d --wait
```

Desktop visual baselines находятся в `frontend/e2e/__screenshots__/desktop-chromium/`. Текущий full Compose graph после smoke остаётся поднятым и healthy; one-shot bootstrap/migrator containers завершаются с code 0.

## Следующая граница реализации

Stage 2 Content platform:

1. Добавить versioned course/section/module/lesson/block schema и `learning` queries.
2. Реализовать Draft → Preview → Published и immutable published versions.
3. Подключить admin content editor и student lesson page к API без наполнения реальным курсом.
4. Добавить минимальные заменяемые demo fixtures из `MVP.md` только для acceptance/E2E.
5. Применить сохранённую C# preference к optional comparison blocks.

Judge0 и реальное исполнение короткого Go-кода остаются Stage 3 и подключаются только через внутренний `coderunner` adapter.

# Go Learning Platform

[English](README.md) · **Русский**

Закрытый PC Web прототип платформы для изучения Go и backend-разработки. Рабочее название продукта пока не выбрано.

Поддерживается только PC Web: широкий desktop chassis занимает ширину окна минус 64px, минимальная shell width составляет 880px, рекомендуемое окно — от 1024px. Mobile/narrow layout намеренно не реализован.

## Текущий статус

**Stage 6 Production readiness завершён.** Engineering scope MVP реализован: content/practice/progress/community/
Project Library и Telegram OIDC registration работают, production topology использует Caddy/TLS, Keycloak exact origins и self-hosted MinIO,
а encrypted backup/restore проверен с полным уничтожением volumes. Live deploy и реальное наполнение курса не
выполнялись. Подробная матрица находится в [`STATUS.md`](./STATUS.md), runbook — в
[`OPERATIONS.md`](./OPERATIONS.md).

## Быстрый запуск

Нужны Docker и Docker Compose:

```bash
cp .env.example .env
make up
```

После healthchecks интерфейс доступен на <http://localhost:3100>. Неавторизованный browser автоматически перейдёт в Keycloak.
Для Telegram-входа сначала создай OIDC client в `@BotFather` (`Bot Settings → Web Login`) и добавь Redirect URI
`http://keycloak.localhost:18081/realms/platform/broker/telegram/endpoint` точно вместе с портом. Затем заполни
`TELEGRAM_OIDC_CLIENT_ID` и `TELEGRAM_OIDC_CLIENT_SECRET` в `.env`: на странице входа появится `Войти через Telegram`,
а новый пользователь получит только роль `student`. Без этих значений local stack использует demo accounts.

Локальные demo accounts из `.env.example`:

| Роль | Login | Password |
| --- | --- | --- |
| student | `student` | `local-student-password` |
| admin | `admin` | `local-admin-password` |

API readiness: <http://127.0.0.1:5200/health/ready>. Local realm: <http://keycloak.localhost:18081/realms/platform>.

Остановка:

```bash
make down
```

## Что уже есть

- Vue 3 + TypeScript + Vite + Tailwind CSS;
- Nintendo.com 2001 console-chrome shell по `DESIGN.md`;
- Keycloak Authorization Code + PKCE, Telegram OIDC без email/phone, login/logout и независимые API role policies;
- отдельный `platform_users` registry в business PostgreSQL, создаваемый на первом authenticated API request;
- реальный persisted UserProfile: display name, C# preference и private avatar;
- course/lesson authoring и immutable publication, inline practice через изолированный Judge0;
- progress, active time, streak/calendar/achievements, discussions/moderation и Project Library;
- lazy-loaded Monaco с освобождением editor/model при уходе со страницы;
- Go 1.26 API с pgx/sqlc, goose migrator, S3 adapter, structured logging, timeouts и graceful shutdown;
- PostgreSQL 18, Keycloak 26.7, MinIO private bucket и dependency-aware Compose;
- Caddy/TLS production override, exact Keycloak origins и self-hosted private MinIO с least-privilege app user;
- encrypted PostgreSQL + MinIO backup/restore и destructive production-like release rehearsal;
- Testcontainers integration, native fuzzing, Vitest и Playwright PKCE/E2E/axe/visual checks;
- desktop visual baselines для dashboard и широкой Monaco practice surface.

## Что остаётся вне engineering MVP

Demo lesson и две demo-задачи — fixtures, а не готовый курс. Live production deploy, real BotFather credentials,
high availability, email/password registration, платежи, notifications, mobile shell и полный observability stack не входят в эту поставку.
Production MinIO сознательно работает на том же single VPS; поэтому зашифрованную DR-копию обязательно выносить
с host. Полный scope зафиксирован в [`MVP.md`](./MVP.md).

## Локальные проверки

```bash
make test
make test-integration
make test-fuzz
make test-race
make test-e2e
make lint
make audit
make build
make generate
make migration-status
make compose-config
make release-rehearsal
```

Полная release-проверка: `make release-check`. Production setup, smoke, backup и restore описаны в
[`OPERATIONS.md`](./OPERATIONS.md).

Frontend отдельно:

```bash
cd frontend
npm ci
npm run typecheck
npm run lint
npm test
npm run build
```

Backend отдельно:

```bash
cd backend
go test ./...
go test -race ./...
go vet ./...
go tool staticcheck ./...
go tool govulncheck ./...
```

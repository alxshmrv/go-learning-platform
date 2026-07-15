# Go Learning Platform

Закрытый PC Web прототип платформы для изучения Go и backend-разработки. Рабочее название продукта пока не выбрано.

Поддерживается только PC Web: широкий desktop chassis занимает ширину окна минус 64px, минимальная shell width составляет 880px, рекомендуемое окно — от 1024px. Mobile/narrow layout намеренно не реализован.

## Текущий статус

**Stage 1 Foundation + Identity и shell завершён.** PostgreSQL, migrations/sqlc, Keycloak PKCE, persisted profile, private avatar, MinIO и полный Compose graph работают; MVP ещё не готов, потому что content, Runner, progress, community и projects не реализованы. Подробная матрица находится в [`STATUS.md`](./STATUS.md).

## Быстрый запуск

Нужны Docker и Docker Compose:

```bash
cp .env.example .env
make up
```

После healthchecks интерфейс доступен на <http://localhost:3100>. Неавторизованный browser автоматически перейдёт в Keycloak.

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
- Keycloak Authorization Code + PKCE, login/logout и независимые API role policies;
- реальный persisted UserProfile: display name, C# preference и private avatar;
- страницы-каркасы главной, курса, урока/практики, проектов и admin;
- lazy-loaded Monaco с освобождением editor/model при уходе со страницы;
- Go 1.26 API с pgx/sqlc, goose migrator, S3 adapter, structured logging, timeouts и graceful shutdown;
- PostgreSQL 18, Keycloak 26.7, MinIO private bucket и dependency-aware Compose;
- production override, Testcontainers integration, Vitest и Playwright PKCE/E2E/visual checks;
- desktop visual baselines для dashboard и широкой Monaco practice surface.

## Чего намеренно нет

Учебный контент, publishing workflow, Judge0, autosave/submissions, progress, comments и project import пока не подключены. Run/Format не исполняют код и не показывают фиктивный успех. Полный scope и последовательность реализации зафиксированы в `MVP.md`.

## Локальные проверки

```bash
make test
make test-integration
make test-e2e
make lint
make build
make generate
make migration-status
```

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

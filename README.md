# Go Learning Platform

**English** · [Русский](README.ru.md)

[![CI](https://github.com/alxshmrv/go-learning-platform/actions/workflows/ci.yml/badge.svg)](https://github.com/alxshmrv/go-learning-platform/actions/workflows/ci.yml)
![Go 1.26](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![PostgreSQL 18](https://img.shields.io/badge/PostgreSQL-18-4169E1?logo=postgresql&logoColor=white)
![Keycloak 26](https://img.shields.io/badge/Keycloak-26-4D4D4D?logo=keycloak&logoColor=white)
![Vue 3](https://img.shields.io/badge/Vue-3-4FC08D?logo=vuedotjs&logoColor=white)

A self-hosted web platform for learning Go and backend development: published
courses and lessons, in-browser coding practice graded in an isolated sandbox,
progress tracking, discussions with moderation, and a library of reference
projects.

The backend is a Go API on the standard library `net/http`, PostgreSQL (pgx +
sqlc), OIDC through Keycloak, and S3-compatible object storage. The whole stack
— API, database, identity provider, object storage, code runner, reverse proxy
— starts with one `make up`.

> **Status:** the engineering MVP is complete and passes a destructive
> production-like release rehearsal (backup → wipe all volumes → restore). It
> has not been deployed publicly yet, and the course content is demo fixtures.

## Architecture

```mermaid
flowchart LR
    browser["Browser<br/>Vue 3 · Monaco"] -->|HTTPS| caddy["Caddy<br/>TLS"]
    caddy --> api["Go API<br/>net/http · slog"]
    caddy --> kc["Keycloak<br/>OIDC + PKCE"]
    kc -.->|Telegram OIDC| tg["Telegram"]
    api -->|JWT verify| kc
    api -->|pgx · sqlc| pg[("PostgreSQL 18")]
    api -->|S3 API| minio[("MinIO<br/>private bucket")]
    api -->|submissions| judge0["Judge0<br/>isolated runner"]
```

## Backend highlights

- **Go 1.26, standard library first** — `http.ServeMux` routing, `log/slog`
  structured logging, server timeouts, and graceful shutdown on
  `signal.NotifyContext`.
- **Typed SQL** — queries in [`backend/db/queries`](backend/db/queries) compiled
  to Go with [sqlc](https://sqlc.dev) on top of `pgx/v5`; schema managed by
  [goose](https://github.com/pressly/goose) migrations run by a dedicated
  `migrate` binary with a separate least-privilege database role.
- **Auth** — Keycloak Authorization Code + PKCE, Telegram OIDC sign-in with no
  email or phone collected, and per-endpoint role policies (`student`,
  `admin`) enforced by the API independently of the frontend.
- **Practice runner** — code submissions are executed by a self-hosted Judge0
  behind an internal adapter; the browser never talks to the runner.
- **Untrusted input** — project ZIP uploads and embedded video URLs are parsed
  defensively and covered by native Go fuzz tests.
- **Rate limiting** — in-process token-bucket limiter keyed by user and by IP
  in front of code submissions.
- **Object storage** — avatars and project archives in a private MinIO bucket
  via `aws-sdk-go-v2`, accessed with a least-privilege app user.

## Testing

| Layer | Tooling |
| --- | --- |
| Unit | `go test ./...` across domain packages (learning, practice, progress, community, profile…) |
| Integration | [Testcontainers](https://golang.testcontainers.org) with a real PostgreSQL (`-tags=integration`) |
| Fuzzing | `FuzzParseZIPNeverReturnsUnsafeManifest`, `FuzzNormalizeVideoURLNeverProducesAnUnsafeEmbed` |
| Concurrency | `go test -race ./...` |
| Static analysis | `go vet`, `staticcheck`, `govulncheck`, `gofmt`, sqlc drift check |
| Frontend | Vitest unit tests, Playwright E2E with PKCE login, axe accessibility and visual baselines |

All of the above runs in [CI](.github/workflows/ci.yml) on every push.

## Quick start

Requires Docker and Docker Compose.

```bash
cp .env.example .env
make up
```

After the health checks pass, open <http://localhost:3100>. You will be
redirected to Keycloak; sign in with a local demo account from `.env.example`:

| Role | Login | Password |
| --- | --- | --- |
| student | `student` | `local-student-password` |
| admin | `admin` | `local-admin-password` |

API readiness probe: <http://127.0.0.1:5200/health/ready>. Stop everything
with `make down`.

To enable Telegram sign-in, create an OIDC client in `@BotFather`
(`Bot Settings → Web Login`), add the redirect URI
`http://keycloak.localhost:18081/realms/platform/broker/telegram/endpoint`,
and set `TELEGRAM_OIDC_CLIENT_ID` / `TELEGRAM_OIDC_CLIENT_SECRET` in `.env`.

## Development

```bash
make test               # backend + frontend unit tests
make test-integration   # Testcontainers suite
make test-fuzz          # native fuzzing
make test-race          # race detector
make test-e2e           # Playwright
make lint               # go vet, staticcheck, govulncheck, eslint
make audit              # npm audit
make generate           # sqlc
make release-rehearsal  # production-like backup/restore drill
```

Backend only:

```bash
cd backend
go test ./...
go test -race ./...
go vet ./...
go tool staticcheck ./...
go tool govulncheck ./...
```

## Repository layout

| Path | Contents |
| --- | --- |
| [`backend/cmd`](backend/cmd) | `api` server and `migrate` binaries |
| [`backend/internal`](backend/internal) | Domain packages: `learning`, `practice`, `progress`, `community`, `projectlib`, `profile`, `identity`, `auth`, `coderunner`, `blobstore`, `ratelimit`, `httpapi` |
| [`backend/db`](backend/db) | goose migrations, sqlc queries, demo fixtures |
| [`frontend`](frontend) | Vue 3 + TypeScript + Vite + Tailwind CSS, lazy-loaded Monaco editor |
| [`infrastructure`](infrastructure) | Caddy, Keycloak realm, MinIO, PostgreSQL bootstrap, Judge0 config |
| [`ARCHITECTURE.md`](ARCHITECTURE.md) · [`TESTABILITY.md`](TESTABILITY.md) · [`OPERATIONS.md`](OPERATIONS.md) | Design decisions, test strategy, production runbook (in Russian) |

## Production topology

`docker-compose.production.yml` adds Caddy with automatic TLS, exact Keycloak
origins, and a self-hosted MinIO with a least-privilege application user.
Encrypted PostgreSQL + MinIO backups are restored and verified as part of
`make release-rehearsal`. See [`OPERATIONS.md`](OPERATIONS.md).

Out of scope for the MVP: high availability, email/password registration,
payments, notifications, a mobile layout, and a full observability stack.

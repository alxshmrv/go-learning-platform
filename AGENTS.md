# AGENTS.md — Go Learning Platform

## Project

Закрытая русскоязычная браузерная платформа для изучения Go и backend-разработки. Пользователь проходит один последовательный курс, читает блочные уроки, выполняет inline-практику в Monaco, запускает короткий Go-код через изолированный Runner, обсуждает материалы и изучает read-only библиотеку эталонных проектов.

Рабочего названия пока нет. Не вводи название продукта в namespaces, domains или branding без отдельного решения.

## Source of truth

Перед значимой работой прочитай относящиеся к задаче документы:

- [`PRODUCT.md`](./PRODUCT.md) — пользователи, поведение, инварианты и явные non-goals.
- [`DESIGN.md`](./DESIGN.md) — единственный source of truth по визуальной системе Nintendo.com 2001.
- [`ARCHITECTURE.md`](./ARCHITECTURE.md) — стек, модули, security boundaries, Docker, data и testing.
- [`TESTABILITY.md`](./TESTABILITY.md) — обязательная стратегия тестируемости, уровни тестов, test doubles, fixtures, coverage, CI и risk-based verification.
- [`MVP.md`](./MVP.md) — обязательный scope, этапы и acceptance scenarios первой версии.
- [`STATUS.md`](./STATUS.md) — фактически реализованный срез, текущий этап, честные ограничения и следующая граница работы.
- [`OPERATIONS.md`](./OPERATIONS.md) — production topology, release, backup/restore и incident runbook.

Если реализация меняет принятое решение, обнови соответствующий документ в той же итерации. Не оставляй новые продуктовые правила только в коде или разговоре.

## Current state

Текущий этап — **Stage 6 complete: Production readiness**. Engineering scope MVP реализован и проверен;
реальный production deploy и наполнение курса выполняются отдельно только по прямому запросу. Актуальная матрица
находится в [`STATUS.md`](./STATUS.md), operational procedure — в [`OPERATIONS.md`](./OPERATIONS.md).

В репозитории реализован следующий срез:

- `frontend/` — защищённая Vue SPA с Keycloak PKCE, role guard, real profile/avatar/course/lesson/progress/community/project queries, recoverable tree/lesson/practice editor, inline multi-file Monaco practice, discussions/moderation, searchable Project Library с read-only Monaco viewer и admin import/annotation console, shell-owned active-time heartbeat, real dashboard/course map, wide PC shell, Vitest coverage и Playwright/axe;
- `backend/` — Go API с OIDC/JWT boundary, обязательным `platform_users` provisioning на первом authenticated request, profile/content/admin/practice/progress/activity/community/project endpoints, pgx/sqlc persistence, atomic course-tree editing, immutable lesson/task publication и project snapshots, serialized comment moderation/restrictions, bounded GitHub/ZIP import, server-capped daily activity aggregation, safe Markdown renderers, private S3 objects, hardened Judge0 adapter, readiness и отдельным `cmd/migrate`;
- `docker-compose.yml` — PostgreSQL, migrator, отдельный local content seed, Keycloak + local bootstrap + optional Telegram OIDC provisioning, MinIO + bucket bootstrap, internal-only Judge0 PostgreSQL/Redis/API/worker, platform API и frontend с health/dependency graph;
- `docker-compose.production.yml` — Caddy/TLS edge, exact production Keycloak origins, required BotFather OIDC credentials, self-hosted private MinIO с отдельным application user, disabled demo bootstrap и service hardening;
- `docker-compose.rehearsal.yml` + production scripts — disposable local TLS, encrypted backup/restore, external smoke и destructive production-like release rehearsal;
- `docker-compose.e2e.yml` + `scripts/e2e-stack.sh` — disposable Playwright project с отдельными ports/volumes и deterministic content/project-object reset, без reuse developer database;
- `.github/workflows/ci.yml` — bounded push/PR backend/frontend/config gates; `.github/workflows/release-readiness.yml` — ручной isolated PKCE/Judge0 E2E и full production-like rehearsal перед release;
- Judge0 обслуживает student Run/Test через backend-only adapter с Go 1.26.5, fixed runtime/compiler budgets, network off, user/direct-peer rate limits, cancellation и disposable resource/security matrix. Hidden checks и unrevealed solutions не возвращаются в browser; imported projects никогда не проходят через Runner.

Identity/profile, shell, Content platform, Practice, Progress, Community, Project Library и Production readiness
завершены. Demo lesson и две demo-задачи не являются реальным наполнением курса; live deploy не выполнялся.

Исходные и инженерные референсы остаются read-only:

- `go-theory/` — существующие заметки, практические идеи и прототип тренажёра.
- `C#-ref/` — педагогический референс .NET/backend-курса.
- `/Users/alxshmrv/Trenero/app` — read-only инженерный референс для структуры, DX, Compose, Keycloak, MinIO, CI и production дисциплины.

Не изменяй `go-theory/`, `C#-ref/` или Trenero при реализации платформы, если пользователь отдельно не попросил изменить контент или reference project.

## Product invariants

- Весь application content доступен только после авторизации; публичного landing в MVP нет.
- Email/password self-registration выключена; Telegram OIDC first login без email/phone создаёт только `student`, а admin остаётся password-managed.
- Каждый verified Keycloak `sub` обязан иметь `platform_users` row в business PostgreSQL до выполнения product handler; user-owned tables ссылаются на неё FK.
- Язык UI и контента — русский.
- Курс один; порядок рекомендуемый, но все published lessons доступны всегда.
- C# comparisons — сворачиваемые optional blocks; profile preference может раскрывать их автоматически.
- Практика находится внутри урока сразу после соответствующей теории.
- Published tasks обязательны; optional/bonus tasks не создавать.
- Solution доступно сразу; просмотр не блокирует completion, но сохраняется `solutionViewed`.
- Храни только последний код/ответ, последний result и attempts aggregate; не создавай историю каждого source snapshot.
- После completion пользователь может менять и запускать код без потери статуса.
- Lesson update не сбрасывает progress; progress привязан к пройденной version.
- Comments доступны под lessons, tasks и projects; есть replies, admin moderation, нет reactions и notifications.
- Favorites, personal notes и user notifications не добавлять.
- Project Library отдельна от курса; GitHub/ZIP projects read-only и никогда не исполняются.
- Визуальная система только одна: Nintendo.com 2001 console chrome из `DESIGN.md`; альтернативной dark/light theme нет.

## Code exercise boundary

- Поддерживай только короткие programs: один или несколько небольших author-defined files.
- В MVP student не создаёт и не удаляет files.
- Нет shell terminal, Docker, database, background server, long-running process или больших многослойных projects.
- External packages разрешены только task configuration/allowlist; arbitrary network и `go get` запрещены.
- Frontend никогда не общается с Judge0 напрямую.
- Hidden tests и unrevealed solution никогда не отправляй в browser payload.
- Никогда не запускай user code в API container, host process или обычной application job.

## Planned architecture

- Backend language is fixed: Go. Не возвращай проект на .NET и не меняй язык без прямого решения пользователя и обновления `ARCHITECTURE.md`.
- Backend: Go 1.26.x, стандартные `net/http` и `log/slog`, модульный монолит.
- При scaffold зафиксируй в `go.mod` `go 1.26.0` и `toolchain go1.26.5`; patch toolchain обновляй отдельно вместе с CI/container verification.
- Frontend: Vue 3 + TypeScript + Vite + Tailwind CSS.
- Admin: protected routes в той же Vue SPA, не отдельное приложение.
- Data: PostgreSQL через `pgx/v5`; type-safe SQL генерирует `sqlc`; миграции — SQL через `goose`.
- Auth: Keycloak OIDC/JWT с roles `student` и `admin`; password registration disabled, Telegram broker registration enabled.
- Auth adapter: `coreos/go-oidc/v3`; browser использует Authorization Code + PKCE, API валидирует JWT.
- Storage: self-hosted MinIO local и на первой production-инсталляции через AWS SDK for Go v2.
- Editor: Monaco.
- Runner: self-hosted Judge0 за внутренним `coderunner` adapter.
- Local/initial production: Docker Compose.

Не добавляй microservices, RabbitMQ, application Redis, Outbox/Inbox, Quartz, PWA/offline, mobile shell или полный Grafana stack без отдельного архитектурного решения и обновления `ARCHITECTURE.md`.

## Backend rules

- Пиши backend идиоматично для Go, а не как дословный перенос .NET/Clean Architecture.
- Сохраняй package boundaries: `auth`, `profile`, `learning`, `practice`, `progress`, `community`, `projectlib`, `admin`.
- Единственный composition root — `backend/cmd/api`; миграции запускает отдельная команда `backend/cmd/migrate`.
- Группируй код по возможностям продукта. Не создавай `domain/application/infrastructure` деревья и package на каждый handler/use case.
- Используй стандартную библиотеку по умолчанию. Новая dependency должна решать конкретную проблему и быть зафиксирована в `go.mod`.
- По умолчанию принимай и возвращай concrete types. Интерфейс объявляет потребитель рядом с местом использования, только если реально нужны несколько реализаций или test seam.
- Не создавай generic repository, `IRepository`, service locator, глобальный mutable singleton, catch-all `utils/helpers` или абстракцию над `pgx/sqlc` без доказанной пользы.
- Dependency injection выполняй явно конструкторами и ручной сборкой в `cmd/api`; DI-container не добавлять.
- HTTP handler отвечает только за transport: decode, boundary validation, вызов use case, mapping результата. Бизнес-правила не должны жить в router/middleware.
- Для I/O первым аргументом передавай `context.Context`; не храни context в struct и не создавай `context.Background()` внутри request path.
- Ошибки оборачивай через `%w`, проверяй `errors.Is/As`, а в Problem Details преобразуй один раз на HTTP boundary. Не сравнивай error text.
- Любая goroutine имеет владельца, условие остановки и обработку ошибки. Запрещены unbounded goroutines/channels и фоновые циклы без cancellation.
- SQL остаётся явным и reviewable: queries хранятся в `.sql`, `sqlc` генерирует типы, транзакции обозначают use-case boundary. ORM не добавлять.
- Keycloak credentials/identity lifecycle не дублируй в business database; связь profile через immutable `sub`.
- Все user endpoints требуют JWT; admin endpoints дополнительно требуют role/policy.
- Используй Problem Details для API errors.
- Все timestamps храни в UTC.
- Новая `goose` migration должна применяться с чистой database, обновлять существующую схему и иметь проверенный rollback, если он безопасен.
- Не читай таблицы Keycloak напрямую.

## Frontend and UI rules

- Перед любой UI-задачей полностью прочитай `DESIGN.md`; он имеет приоритет над Trenero design references и общими UI skills.
- Если автоматически применяется `bold-ui`, используй из него только общие accessibility-проверки. Не переноси его olive/terracotta palette, Zone System, neo-brutalist cards или dark-theme tokens.
- Используй точные Nintendo 2001 tokens: periwinkle chrome chassis, chrome-indigo bevels, carbon command slabs, nav-gold labels, amber utility и signal-orange forward actions.
- Каждый основной регион строится как beveled plate с hard highlight/shadow seams. Не используй soft blurred Material shadows.
- Сохраняй dense modular composition, dual navigation hierarchy, sharp/chamfered geometry и rationed roundness.
- Structural labels — uppercase Arial Bold; body — компактный Arial; display wordmarks — outlined/shadowed Arial Black или зафиксированный substitute.
- Не используй Nintendo/Mario/ESRB trademarks или исходные branded assets; замени их собственным product branding при сохранении visual roles.
- Prominent Go language labels используют неизменённый официальный Aqua Go wordmark; `BACKEND` и другие descriptors остаются отдельным outlined/shadowed text. Не перерисовывай и не объединяй их в один логотип.
- Go gopher выполняет character role в шапке и page-specific surfaces. Держи mascot decorative для accessibility, используй hard zero-blur shadow, сохраняй footer attribution Renee French / CC BY 4.0 и не создавай впечатление официального сервиса Go.
- UI copy — короткий естественный русский; technical identifiers остаются English.
- PC Web с wide console-like chassis — единственный поддерживаемый режим. На viewport от 960px shell занимает ширину окна минус 64px, сохраняя 32px outer gutter с каждой стороны; рабочие колонки растут, а line length текста остаётся ограниченной. На более узком viewport сохраняй минимальную shell width 880px и обычный горизонтальный scroll, не создавай stacked rail, nav disclosure или mobile layout.
- Keyboard navigation, visible focus, semantic states, visual regression и WCAG 2.2 AA обязательны.
- Monaco загружай lazy и освобождай models/workers после ухода со страницы.
- Monaco оборачивай в project chrome/inset shell; syntax colors могут быть отдельными только ради читаемости.
- Server state держи в TanStack Query. Pinia сейчас не установлен; не добавляй его без отдельного реального shared client-state contract и обновления `ARCHITECTURE.md`, никогда не используй как второй server cache.
- Соблюдай frontend ownership: `main.ts` собирает приложение; `app` владеет auth/router/navigation policy; `pages/layouts` только композируют; `features` владеют product API/state/components; `shared` не знает о верхних слоях.
- Endpoint paths, DTO, query keys и cache policy держи в `features/<feature>/api.ts`; production pages/layouts не обращаются к `shared/api/client` напрямую. Новую устойчивую dependency boundary по возможности закрепляй ESLint/test/CI, а не только текстом.
- Внутреннюю навигацию строй через typed named-route catalog из `app`, не размножай literal paths по components.
- Перед новым console chrome element проверь `shared/ui`, `styles/primitives.css` и `styles/tokens.css`. При втором реальном использовании одной семантики расширь существующий typed primitive или вынеси новый; не копируй DOM/CSS по страницам.
- `shared/ui` primitive владеет typed variants, DOM/SVG, semantic/ARIA behavior и common styles в `primitives.css` либо scoped style; consumer владеет данными, composition и placement. Не переопределяй внутренности primitive из page CSS — расширь его публичный contract.
- Обнаружив один локальный дубль общего элемента, выполни repo-wide `rg` audit semantic/visual equivalents, переведи все актуальные consumers и удали старые markup/styles в той же итерации.
- Стрелки, статусные индикаторы и chrome icons выводи общими SVG-компонентами, а не Unicode/font glyphs. Повторяющемуся raw color сначала назначь semantic token.
- Не оборачивай уникальные page compositions и native controls в generic components без общего behavior/accessibility contract: визуальное сходство само по себе не является причиной для абстракции.

## Content rules

- Canonical published content хранится в PostgreSQL как versioned blocks.
- Markdown import — входной инструмент, не долгосрочный runtime source of truth.
- Raw HTML в Markdown запрещён по умолчанию; output sanitize.
- Video embeds только из allowlist provider URLs; не храни arbitrary iframe HTML.
- Workflow content: Draft → Preview → Published.
- Новая публикация создаёт immutable version.

## Project import security

- GitHub import всегда фиксирует commit SHA.
- ZIP валидируй против path traversal, absolute paths, symlinks, decompression bombs и size/file-count limits.
- Binary/oversized files не рендери как text.
- Refresh создаёт новый snapshot и запускается только admin.
- Imported source никогда не компилируй и не исполняй.

## Repository and DX

Текущая структура и план её расширения описаны в `ARCHITECTURE.md`, а готовность — в `STATUS.md`.

- Root Makefile уже является основным entrypoint; расширяй его вместе с появлением реальных подсистем.
- Фактические команды и порты держи синхронизированными в Makefile, Compose, `ARCHITECTURE.md`, `STATUS.md` и здесь.
- Сохраняй local Compose и production override согласованными по существующим сервисам.
- Production backup обязан включать обе application/Keycloak databases и private MinIO bucket; зашифрованную
  DR-копию выноси с VPS, потому что backup на том же single-node host не защищает от потери host.
- realm export, migrations, Dockerfiles, CI и `.env.example` храни в Git без secrets;
- не копируй Trenero compose целиком — бери только сервисы, нужные этому продукту.
- generated code от `sqlc` не редактируй вручную; меняй SQL/schema и перегенерируй.

Не документируй команду как рабочую до появления соответствующего target/script.

### Фактические команды

Из корня репозитория:

```text
make up       # build + start full Foundation/Identity graph and wait for health
make down
make restart
make status
make logs
make build
make test
make test-integration
make test-fuzz
make test-race
make test-e2e
make lint
make audit
make format
make generate
make migrate
make seed
make migration-status
make compose-config
make production-config
make backup
make restore
make production-smoke
make release-rehearsal
make release-check
```

Host ports: frontend `3100`, API debug/health `127.0.0.1:5200`, Keycloak/issuer `127.0.0.1:18081`. PostgreSQL и MinIO доступны только внутри Compose network. Local demo credentials находятся только в `.env.example`; production override отключает их создание.
Local Telegram OIDC включается только при заполненной паре `TELEGRAM_OIDC_CLIENT_ID/TELEGRAM_OIDC_CLIENT_SECRET`; production требует её и не стартует API при ошибке provisioning.
В production только Caddy публикует `80/443`; frontend, API, Keycloak, PostgreSQL, MinIO и Judge0 остаются internal-only.

## Testing and verification

Любая работа с тестами, testability, regression coverage, fixtures, test doubles, coverage или CI test gates всегда выполняется с skill `$test-go-vue` из `/Users/alxshmrv/.codex/skills/test-go-vue/SKILL.md`. Перед такой работой полностью прочитай [`TESTABILITY.md`](./TESTABILITY.md) и относящиеся к фиче acceptance/security rules. Если skill недоступен, явно сообщи об этом и используй `TESTABILITY.md` как обязательный fallback.

`TESTABILITY.md` — единственный подробный source of truth по выбору уровня теста, Go/Vue/Playwright patterns, изоляции, security matrix, coverage и stage-specific test obligations. Не дублируй новую тестовую политику только в коде, CI или разговоре.

После появления scaffold любое изменение кода перед завершением должно пройти relevant build, lint/format, targeted tests и `git diff --check`. Infrastructure change дополнительно требует Compose health smoke.

Минимальные backend gates после scaffold запускаются из `backend/`:

```text
go fmt ./...
go test ./...
go test -tags=integration ./...
go test -race ./...
go vet ./...
go tool staticcheck ./...
go tool govulncheck ./...
```

Frontend gates запускаются из `frontend/`:

```text
npm run typecheck
npm run lint
npm run test:coverage
npm run build
npm run test:e2e
```

После `go fmt ./...` рабочее дерево не должно меняться. `-race` допускается выполнять отдельным CI job, но он обязателен перед релизом. Не объявляй backend готовым при расхождении `sqlc` generated code или неприменимых migrations.

Критические acceptance scenarios находятся в `MVP.md`; не объявляй MVP-фичу завершённой без соответствующей проверки.

## Scope discipline

- Не наполняй курс реальной теорией и задачами без отдельного запроса; для разработки используй только минимальные demo fixtures из `MVP.md`.
- Не добавляй email/password registration, другие social providers, payments, public pages, AI mentor, final exam, certificates, notifications или mobile app как «подготовку на будущее».
- Не публикуй source code платформы в Project Library.
- Сохраняй unrelated user changes и не расширяй задачу на Trenero или учебные материалы.
- Production deploy выполняй только по прямому запросу пользователя.

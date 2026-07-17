# Go Learning Platform — Architecture

> Документ фиксирует архитектуру первой версии. Stage 0–6, включая Production readiness, реализованы и проверены
> production-like rehearsal. Фактический срез и честные ограничения отслеживаются в [`STATUS.md`](./STATUS.md),
> эксплуатация — в [`OPERATIONS.md`](./OPERATIONS.md).
> Рабочее имя продукта пока не выбрано, поэтому окончательный module path и публичные package prefixes
> определяются до первого production deploy.

## 1. Архитектурные цели

1. Быстро получить надёжную закрытую платформу для первых пользователей.
2. Не связывать учебный контент с исходным кодом frontend/backend.
3. Изолировать исполнение недоверенного Go-кода от бизнес-приложения.
4. Поддержать самостоятельный Telegram-вход и сохранить возможность монетизации позднее.
5. Повторить сильные инженерные практики Trenero без переноса его текущей сложности.

### Операционные принципы

- У каждого устойчивого контракта один владелец: product behavior, route metadata, endpoint/DTO/query policy, shared UI primitive, design token, SQL query и external adapter не дублируются по consumers.
- Переиспользование определяется общей семантикой, состояниями и accessibility contract. Визуальное сходство без общего поведения не является основанием для abstraction; второй реальный consumer одинакового контракта является сигналом расширить или извлечь общий owner.
- Фактическая и целевая архитектура разделяются явно. Текущие деревья описывают существующий код, будущие modules/directories создаются только вместе с реализацией и не имитируют готовность stage.
- Архитектурная граница по возможности имеет executable fitness check: compiler/import rule, ESLint, focused contract test, generated clean-diff, integration check или CI gate. Prose-only правило допустимо, когда автоматическая проверка дала бы больше ложных ограничений, чем пользы.
- Извлечение общего контракта завершается repository-wide поиском и миграцией всех актуальных equivalents. Старую локальную разметку, стили и aliases удаляют в той же итерации; параллельные способы не оставляют «для совместимости» без реального контракта.

## 2. Принятый стек

| Область                  | Решение                                                             |
| ------------------------ | ------------------------------------------------------------------- |
| Backend                  | Go 1.26.x; patch toolchain фиксируется в `go.mod`                   |
| HTTP и logging           | Стандартные `net/http` и `log/slog`                                 |
| Архитектура backend      | Идиоматичный модульный монолит с feature packages                   |
| API                      | REST JSON, версия `/api/v1`, RFC 9457 Problem Details               |
| Persistence              | PostgreSQL, `pgx/v5`, `sqlc`                                        |
| Миграции                 | Версионируемые SQL migrations через `goose`                         |
| Frontend                 | Vue 3 + TypeScript + Vite                                           |
| Серверный state frontend | TanStack Vue Query                                                  |
| Локальный UI state       | Vue reactive/local state и app-level injection; Pinia пока не нужен |
| UI                       | Tailwind v4 tooling, project CSS tokens и typed `shared/ui`          |
| Code editor              | Monaco Editor                                                       |
| Auth                     | Keycloak + `coreos/go-oidc/v3`, OIDC/JWT, Authorization Code + PKCE |
| Object storage           | Self-hosted MinIO local/production через AWS SDK for Go v2          |
| Code execution           | Self-hosted Judge0 через внутренний `coderunner` adapter            |
| Containers               | Docker Compose локально и на первой production-инсталляции          |
| Backend tests            | `testing`, `httptest`, Testcontainers for Go, fuzzing               |
| Frontend/E2E tests       | Vitest, Vue Test Utils, Playwright, axe, coverage-v8                |

### Почему основной backend — Go

Платформа создаётся не только как учебный продукт, но и как реальный production-grade проект, на котором автор изучает Go. Поэтому Go — осознанное архитектурное ограничение, а не кандидат среди взаимозаменяемых backend-языков.

Решение зафиксировано: основной API и migrator пишутся на Go. Смена backend-языка возможна только по прямому решению владельца продукта и с отдельным обновлением этого документа; обычный рефакторинг не может вернуть .NET runtime.

При первом scaffold `go.mod` фиксирует language version `go 1.26.0` и актуальную patch toolchain `go1.26.5`. Patch version обновляется осознанно при security/bugfix releases вместе с CI и container image; target вида `1.26.x` в документах означает поддерживаемую release line, а не плавающий непроверенный build.

Цена решения — на старте часть инфраструктуры придётся собрать заново вместо прямого переноса готовых .NET-компонентов Trenero. Это приемлемо: область MVP ограничена, приложение остаётся модульным монолитом, а PostgreSQL, Keycloak, MinIO и Judge0 имеют зрелые Go-интеграции. Критически важно не переводить существующую Clean Architecture на Go буквально: структура, интерфейсы, ошибки, конкурентность и работа с SQL должны следовать идиомам Go.

### Почему Vue SPA, а не SSR

Весь пользовательский контент закрыт авторизацией, публичного SEO-каталога нет. SPA на Vue/Vite проще, а SSR-фреймворк не приносит достаточной пользы для первой версии.

## 3. Контекстная схема

```mermaid
flowchart LR
    User[Browser] --> Frontend[Vue SPA]
    Telegram[Telegram OIDC] --> Keycloak[Keycloak]
    Frontend -->|OIDC PKCE| Keycloak[Keycloak]
    Frontend -->|JWT + REST| Api[Go API]
    Api --> Postgres[(PostgreSQL)]
    Api --> Storage[(Self-hosted MinIO)]
    Api --> Runner[Judge0]
    Api --> GitHub[GitHub API]
    Frontend --> Video[Allowed video providers]
```

### Trust boundaries

- Browser считается недоверенным.
- API проверяет JWT, роли, ownership и все входные данные.
- Judge0 недоступен браузеру напрямую.
- Недоверенный Go-код никогда не запускается в API-контейнере или на хосте приложения.
- Hidden tests и эталонные решения никогда не отправляются в frontend до явного запроса на показ решения.
- Object storage не является источником прав доступа; разрешение всегда выдаёт API.

## 4. Backend

### Стиль

Backend — один Go module, один процесс API и отдельная короткоживущая команда миграций. Код группируется по возможностям продукта, а не по механическим слоям. `internal` запрещает внешнее использование implementation packages; `cmd` содержит только entrypoints и сборку зависимостей.

Фактическая структура после Stage 6:

```text
backend/
├── go.mod
├── go.sum
├── sqlc.yaml
├── cmd/
│   ├── api/main.go              # composition root и HTTP process
│   └── migrate/main.go          # единственная точка применения migrations
├── internal/
│   ├── auth/                    # JWT identity и authorization rules
│   ├── profile/
│   ├── learning/                # content model, validation, rendering и publish use case
│   ├── practice/
│   ├── progress/
│   ├── community/
│   ├── projectlib/
│   ├── admin/
│   ├── httpapi/                 # router, middleware, transport mapping
│   ├── config/                  # typed process configuration
│   ├── postgres/                # concrete pgx/sqlc feature adapters
│   ├── dbsql/                   # generated sqlc code; руками не изменяется
│   ├── blobstore/               # S3-compatible concrete adapter
│   ├── coderunner/              # concrete internal Judge0 adapter с fixed sandbox limits
│   ├── githubsource/             # controlled public GitHub exact-revision adapter
│   └── identity/                # Keycloak/OIDC adapter
├── db/
│   ├── queries/                 # reviewable sqlc input queries
│   ├── migrations/              # goose SQL migrations
│   └── fixtures/                # заменяемые local/test data; не schema и не production bootstrap
```

`internal/practice` владеет task/state use cases и consumer-owned Runner/Store contracts; `internal/coderunner` реализует hardened Judge0 Run/Test/Format adapter, а `internal/postgres` — sqlc-backed persistence. Hidden checks пересекают только backend boundary между practice store и runner; HTTP DTO их не содержит.

Tests располагаются рядом с кодом как `_test.go`; общие integration fixtures допускаются в `internal/testsupport`, только если реально переиспользуются. Не создавать отдельное зеркальное дерево test projects.

### Модули

| Модуль       | Ответственность                                                    |
| ------------ | ------------------------------------------------------------------ |
| `auth`       | Request identity, проверка ролей и обязательный PlatformUser boundary |
| `profile`    | Локальный профиль, аватар, настройка C#; связь с `platform_users`  |
| `learning`   | Курс, разделы, модули, уроки, блоки, версии, публикация            |
| `practice`   | Задания, starter files, проверки, решения, submissions             |
| `progress`   | Version-safe completion, course read model, activity, streak, dashboard |
| `community`  | Комментарии, ответы, модерация, write restrictions                 |
| `projectlib` | GitHub/ZIP импорт, snapshots, file tree, annotations, filters      |
| `admin`      | Административные use cases поверх публичных возможностей платформы |

Feature packages взаимодействуют прямыми вызовами внутри процесса. Циклические imports запрещены; общую бизнес-модель не выносить заранее в `shared`. Если двум пакетам действительно нужен устойчивый контракт, его объявляет потребитель в наиболее узком месте. RabbitMQ, integration events и Outbox не добавляются без реальной потребности во внешней доставке.

Основное направление зависимостей: `cmd/api → httpapi/adapters → feature packages`. Feature packages не импортируют `httpapi`, Judge0, Keycloak, S3 SDK или generated `sqlc` package. Concrete adapters импортируют нужный feature package, реализуют его узкий consumer-owned contract, а composition root связывает их без container framework.

### Идиоматичные правила Go

- Стандартная библиотека — первый выбор; router строится на современном `net/http` `ServeMux`.
- Concrete types используются по умолчанию. Интерфейсы маленькие, объявляются потребителем и появляются только при реальной сменяемости или test seam.
- Не вводятся `IRepository`, generic repository, base service, service locator, DI-container, глобальный mutable state и catch-all packages `utils`, `helpers`, `common`.
- Dependencies передаются явно конструкторами; `cmd/api` вручную собирает object graph и lifecycle.
- HTTP handlers выполняют decode, boundary validation, вызов feature API и response mapping. Транзакции и бизнес-инварианты принадлежат use case, а не transport layer.
- `context.Context` — первый аргумент I/O функций; context не хранится в struct и не заменяется на `context.Background()` внутри request path.
- Ошибки получают контекст через `fmt.Errorf("...: %w", err)`. Stable semantics выражаются sentinel или typed errors и проверяются через `errors.Is/As`; HTTP mapping выполняется один раз на transport boundary.
- Expected request/data failures возвращаются как errors; `panic` не используется как обычный control flow. Startup завершается с ясной ошибкой, если обязательная config/dependency невалидна.
- Goroutine запускается только с понятным владельцем, cancellation, bounded workload и обработкой ошибки. Background loops подключаются к lifecycle API и корректно завершаются при shutdown.
- Конкурентность добавляется для измеримой задачи, а не ради использования goroutines. Shared state минимизируется; race detector обязателен.
- Generated `sqlc` code не редактируется вручную и не протекает в HTTP DTO без осознанного mapping.
- Экспортируется минимальная API surface; package names короткие, lowercase, без повторения имени родителя.

### Persistence

- Одна PostgreSQL database для бизнес-приложения.
- Local/initial Compose использует один PostgreSQL server, но отдельные databases и роли: `platform_bootstrap` только для cluster bootstrap, `platform_migrator` как владелец business schema, ограниченный `platform_app` для API runtime и `keycloak` для identity data. Runtime-роль имеет только schema usage и DML на application tables, не имеет schema DDL, `SUPERUSER`/`CREATEDB`/`CREATEROLE` и права подключения к Keycloak database. Keycloak не подключается к business database.
- One-shot `platform-postgres-bootstrap` идемпотентно создаёт/обновляет roles и databases до migrator и Keycloak. На существующем local volume прежний PostgreSQL bootstrap superuser `platform` не может быть демотирован средствами PostgreSQL, поэтому upgrade переводит его в `NOLOGIN` с удалённым password; новый volume эту legacy role не создаёт.
- `pgxpool` управляет пулом соединений; доступ к данным идёт через явный SQL и generated `sqlc` types.
- ORM и универсальный repository layer не используются. Сложный dashboard/search остаётся обычным измеряемым SQL query.
- SQL migrations хранятся в `backend/db/migrations` и применяются командой `cmd/migrate` как одноразовым init-container до старта API.
- Решение о transaction boundary принадлежит use case, а begin/commit/rollback реализует PostgreSQL adapter через узкий consumer-owned contract. Внутри adapter используется `sqlc.WithTx` или эквивалентный explicit wrapper; бизнес-код не импортирует `pgx`/`sqlcgen` и не прячет случайные транзакции в repository magic.
- Каждая migration проверяется на пустой базе и на обновлении предыдущей schema version. Down migration пишется только там, где rollback безопасен и честен; destructive rollback не имитируется.
- `platform_users` — обязательный business identity registry. Authentication middleware делает idempotent
  `INSERT ... ON CONFLICT DO NOTHING` после issuer/audience/signature/role validation и до product handler;
  ошибка PostgreSQL останавливает запрос. Migration backfill собирает прежние `subject/user_sub` до добавления FK.
- Profile provisioning выполняет `INSERT ... ON CONFLICT DO NOTHING` только после подтверждённого not found; обычный `GET` не выполняет write и не создаёт лишнюю row version.

### Основные сущности

```text
PlatformUser
UserProfile
Course
Section
Module
Lesson
LessonVersion
LessonBlock
PracticeTask
PracticeTaskVersion
TaskFileTemplate
TaskSubmissionState
LessonProgress
LearningActivity
Achievement
Comment
Project
ProjectSnapshot
ProjectFileManifest
ProjectAnnotation
```

Контент и задания версионируются. Progress ссылается на опубликованную версию, но новая публикация не сбрасывает завершённость старой.

### Stage 2 content contract

`Course`, `Section`, `Module` и `Lesson` задают стабильную identity и ordering дерева. Содержимое урока живёт в `LessonVersion` и упорядоченных `LessonBlock`.

- Для каждого lesson существует ровно одна working version со статусом `draft` или `preview`; она mutable и не видна student.
- Editing обновляет working metadata/blocks с optimistic revision check и переводит `preview` обратно в `draft`.
- Preview использует тот же renderer и DTO shape, что published lesson, но доступен только admin.
- Publish требует актуальный `preview`, блокирует working row и одной PostgreSQL transaction копирует metadata и blocks в новую numbered `published` version.
- Published version и принадлежащие ей blocks защищены от update/delete на database boundary. Публикация v2 не меняет строки v1.
- После publish working copy сохраняется как основа следующей редакции и возвращается в `draft`; student queries выбирают только latest `published` version.
- Дерево имеет собственную optimistic `revision`; одна PostgreSQL transaction меняет title/order/placement и создаёт sections/modules/lessons. Existing identity и lesson slug стабильны, а запрос, который теряет существующий node, отклоняется: destructive delete не вводится без отдельного product contract.
- Stage 2 поддерживает `markdown`, `code`, `callout`, `csharp_comparison`, `table`, `image` и `video`; Stage 3 добавляет `practice` block со stable task identity и точной published task version.
- Raw HTML не рендерится; Markdown/table проходят один server-side allowlist sanitizer, а code остаётся text.
- Content images — private PNG/JPEG/WebP до 5 MiB с opaque object key и PostgreSQL metadata. Browser читает их только через authenticated API proxy; published block ссылается на неизменяемую asset identity.
- Video input принимает только нормализуемые HTTPS YouTube URLs. PostgreSQL хранит provider/id, API строит canonical watch/embed URL, browser использует `youtube-nocookie.com`, sandboxed iframe и allowlisted CSP `frame-src`; arbitrary iframe HTML не хранится.

Stage 2 API:

```text
GET  /api/v1/course
GET  /api/v1/lessons/{lessonSlug}
GET  /api/v1/admin/course
PUT  /api/v1/admin/course/tree
POST /api/v1/admin/content/markdown/preview
POST /api/v1/admin/content/images
GET  /api/v1/content/images/{assetId}
GET  /api/v1/admin/lessons/{lessonId}/draft
PUT  /api/v1/admin/lessons/{lessonId}/draft
POST /api/v1/admin/lessons/{lessonId}/preview
POST /api/v1/admin/lessons/{lessonId}/publish
```

Demo lesson загружается отдельным local seed/test fixture после migrations. Schema migration создаёт только schema/constraints и не публикует учебный контент.

### Stage 3B practice contract

`PracticeTask` задаёт стабильную identity внутри lesson, а одна working `PracticeTaskVersion` содержит kind, title, instructions, упорядоченные author-defined starter/solution files и hidden checks. Practice block working lesson ссылается на stable task id. Admin изменяет task configuration только внутри команды сохранения lesson working copy, поэтому один optimistic lesson revision и одна PostgreSQL transaction атомарно заменяют blocks и task working versions; отдельного второго admin cache или частично сохранённой task form нет.

Публикация lesson из актуального Preview в той же transaction создаёт immutable numbered task versions для всех practice blocks и связывает published block с точным task version. Student API выбирает task version только через latest published lesson version; orphaned working task и historical task version нельзя открыть по прямому id. Hidden checks и solution files читаются отдельными internal queries и никогда не входят в обычный student lesson/task DTO.

`TaskSubmissionState` — одна mutable row на `(user_sub, task_id)`: только последний набор файлов, последняя task version, последний sanitized Run/Test result, агрегированный `attempts`, `solutionViewed`, sticky completion и first/last successful timestamps. Source snapshot history не создаётся. При новой task version API переносит только содержимое совпадающих author-defined paths, добавляет новые starter files и не возвращает удалённые paths; следующий autosave атомарно заменяет единственный last-code snapshot.

Autosave и Run/Test/Format всегда передают exact file set текущей published task version. `Run` и `Format` сначала сохраняют code, но не меняют attempts/completion. `Test` сохраняет code, после terminal result одной transaction заменяет last result, увеличивает attempts и при успехе устанавливает completion; неуспешная последующая проверка completion не снимает. Solution выдаётся отдельной командой, которая атомарно устанавливает необратимый `solutionViewed` и возвращает только solution текущей published task version.

Stage 3 practice API:

```text
GET  /api/v1/practice/tasks/{taskId}
PUT  /api/v1/practice/tasks/{taskId}/draft
POST /api/v1/practice/tasks/{taskId}/run
POST /api/v1/practice/tasks/{taskId}/test
POST /api/v1/practice/tasks/{taskId}/format
POST /api/v1/practice/tasks/{taskId}/solution
```

### Stage 4A progress contract

`LessonProgress` — append-only row на `(user_sub, lesson_id)` с exact `completed_lesson_version_id` и UTC completion time. Отдельный mutable status не хранится: lesson/module/section/course statuses и проценты выводятся из immutable completion facts, current published tree и latest task states. Runtime role имеет для таблицы только `SELECT, INSERT`; trigger запрещает update/delete, а unsafe Down migration отказывается удалять пользовательские completion rows.

Student завершает lesson отдельной командой с exact current `lessonVersionId`. PostgreSQL adapter блокирует stable lesson row, общую с publication transaction, затем проверяет latest published version и completion всех stable task identities из этой версии. Если publication выиграла race, stale completion получает `409`; если completion выиграл race, он фиксирует предыдущую version, после чего новая publication не сбрасывает факт. Повторные и concurrent completion commands идемпотентно возвращают актуальный overview.

Один ordered sqlc query строит read model для dashboard и course map: current published lesson metadata, task totals, exact completed version и первый незавершённый lesson как recommendation. Все published lessons остаются открыты. `features/progress` владеет DTO/endpoints/query keys; practice operations и admin publication инвалидируют projection, а completion response атомарно заменяет cached overview.

Stage 4A progress API:

```text
GET  /api/v1/progress
POST /api/v1/progress/lessons/{lessonId}/complete
```

### Stage 4B activity contract

`LearningActivityState` хранит один server-side heartbeat anchor на `user_sub`, а
`LearningActivityDay` — одну агрегированную row на `(user_sub, local_date)` с `active_seconds` и UTC
`last_activity_at`. Source/event log каждого heartbeat не создаётся. Runtime role получает только
`SELECT/INSERT/UPDATE`; application path удаления activity отсутствует, а Down migration отказывается терять
существующую историю.

Authenticated shell отправляет heartbeat только для видимой страницы с interaction не старше 90 секунд.
Команда содержит `activeSeconds` в диапазоне `0..60` и browser `timezoneOffsetMinutes` в диапазоне
`-840..840`. Первый heartbeat и запрос после server gap более 90 секунд только устанавливают anchor и отмечают
локальную дату. Иначе PostgreSQL transaction блокирует единственную state row и добавляет минимум из
заявленного delta, server elapsed и 60 секунд. Одновременные heartbeat поэтому credit-ят один временной
интервал не более одного раза. Client offset влияет только на local-date projection; authoritative event time
всегда берётся из injected server clock и хранится в UTC.

Progress overview читает ordered course projection, lifetime completion counts и activity days отдельными
явными sqlc queries. Доменный `progress` service с injected clock строит 42-дневный calendar без пропусков,
current streak до today/yesterday, longest streak и четыре монотонных achievements: `first_task`,
`first_lesson`, `three_day_streak`, `active_hour`. Отдельная materialized dashboard table не вводится.

`features/progress` владеет timezone-aware query keys, heartbeat lifecycle и formatters. Shell запускает один
heartbeat owner, снимает browser listeners/timer при unmount и заменяет overview cache authoritative response
после отмены более старого in-flight read.

Stage 4B progress API:

```text
GET  /api/v1/progress?timezoneOffsetMinutes={offset}
POST /api/v1/progress/activity/heartbeat
POST /api/v1/progress/lessons/{lessonId}/complete?timezoneOffsetMinutes={offset}
```

### API conventions

- Base path: `/api/v1`.
- Ошибки: RFC 9457 Problem Details.
- JSON decoder ограничивает body size, отклоняет неизвестные поля для командных DTO и проверяет trailing data.
- Валидация выполняется на HTTP boundary и повторяется бизнес-инвариантами там, где это необходимо.
- Все user-facing endpoints требуют JWT, кроме health endpoints и OIDC redirect flow.
- Admin endpoints требуют роль `admin` и отдельные policy checks.
- Pagination обязательна для комментариев, пользователей, submissions и библиотеки проектов.
- Все даты хранятся в UTC; UI отображает локальное время пользователя.
- Для mutating requests используется optimistic concurrency там, где администратор редактирует версии контента.
- Request cancellation и deadlines передаются до PostgreSQL, object storage, Keycloak и Judge0.
- API server имеет явные read-header/read/write/idle timeouts и graceful shutdown.
- Signal lifecycle отделён от request base context: `SIGTERM` сначала запускает bounded `Shutdown`, а активные request contexts отменяются только после graceful drain или истечения shutdown deadline.
- Один HTTP boundary владеет request ID, status/response-byte capture, panic recovery и access log. Expected 4xx не получают error-level noise; каждый 5xx логируется ровно один раз с request ID, route, status и wrapped cause.

## 5. Frontend

### Структура

```text
frontend/src/
├── main.ts              # composition root: auth, API, router, QueryClient
├── App.vue              # session boundary и root shell selection
├── app/                 # auth policy, typed route catalog и router
├── assets/brand/        # project-owned brand/mascot assets
├── layouts/             # application shell composition
├── pages/               # route-level compositions
├── features/
│   ├── admin/           # admin API/query policy
│   ├── learning/        # course tree, lesson/media blocks и full Stage 2 authoring
│   ├── practice/        # inline multi-file Monaco, autosave и Run/Test/Format/Solution
│   ├── profile/         # profile/avatar API/query policy
│   ├── progress/        # completion, dashboard/course projection и cache policy
│   ├── community/       # lesson/task/project discussions и admin moderation
│   └── projects/        # catalog, import, immutable snapshot viewer и annotations
├── shared/
│   ├── api/             # authenticated transport boundary
│   └── ui/              # typed reusable UI contracts
├── styles/
│   ├── tokens.css
│   ├── base.css
│   ├── shell.css
│   ├── primitives.css
│   └── pages/
└── test/                # shared Vitest setup
```

Course/lesson content contracts принадлежат `features/learning`, progress projection — `features/progress`,
discussion contracts — `features/community`, Project Library — `features/projects`; фактический срез и
оставшиеся limitations находятся в [`STATUS.md`](./STATUS.md).

### Dependency ownership

- `main.ts` является единственным composition root frontend: создаёт auth adapter, API client, router и отдельный `QueryClient`, затем предоставляет их приложению.
- `App.vue` и `app/router.ts` выполняют только root/session/route composition. `app/auth.ts` и `app/navigation.ts` владеют cross-application auth и navigation contracts, но не feature data access.
- `pages` и `layouts` собирают UI из app contracts, feature APIs/components и `shared/ui`; они не владеют endpoint paths, query keys или transport mapping.
- `features/<feature>` владеет feature DTO, endpoint paths, query keys, cache/mutation policy и feature-specific components. Feature layer не импортирует `pages` или `layouts`.
- `shared` — нижний слой: generic transport, UI и utilities без product-feature knowledge. Он не импортирует `app`, `features`, `layouts` или `pages`.

ESLint автоматически запрещает верхнеуровневые imports из `shared`, зависимости `features` от `pages/layouts` и прямой доступ production `pages/layouts` к `shared/api/client`, включая relative-import обходы. Typed navigation tests связывают route catalog с router records. Новая стабильная dependency boundary получает lint/test guard, если его можно выразить без запрета допустимого composition wiring.

### UI ownership и переиспользование

- Feature-specific component остаётся в `features/<feature>`. В `shared/ui` попадает только generic contract с минимум двумя реальными consumers либо фундаментальный design-system primitive.
- `shared/ui` владеет typed props/slots/emits, общей DOM/SVG-разметкой, semantic/ARIA behavior, states и common styles. Consumer владеет данными, page composition и размещением; новый повторяемый state оформляется typed variant, а не копией markup/CSS или переопределением внутренних selectors со страницы.
- Common primitive styles живут в `styles/primitives.css` либо scoped style самого компонента. `styles/pages/*` содержит layout и действительно уникальную page composition, но не базовую реализацию shared component.
- `shared/ui` содержит типизированные контракты, которые уже повторяются: beveled panels, panel headers, title plates, signal actions, status lights и vector chrome cues/icons.
- При втором реальном использовании одинаковой семантики существующий primitive расширяется или создаётся новый. Внешне похожие, но разные по поведению controls не объединяются, а уникальная page composition остаётся локальной до появления общего контракта.
- Unicode/font glyphs не используются как application chrome icons: набор chrome icons и forward cues задаётся общими SVG-компонентами. Page-level CSS использует semantic project tokens; новые повторяющиеся raw colors сначала получают роль в `tokens.css`.
- При обнаружении локального дубля выполняется repo-wide поиск semantic и visual equivalents, все актуальные consumers переводятся на общий owner, а прежние markup/styles удаляются. Focused primitive test защищает semantic/variant contract; representative screenshot защищает композицию, но не заменяет behavior/accessibility assertions.

### Executable architecture checks

| Контракт | Проверка |
| --- | --- |
| `shared` не знает о верхних слоях | ESLint `no-restricted-imports` |
| Feature code не зависит от pages/layouts | ESLint `no-restricted-imports` для alias и relative paths |
| Pages/layouts не владеют transport paths | ESLint запрещает прямой import `shared/api/client` |
| Route names/paths/navigation не расходятся | `navigation.test.ts` и `router.test.ts` |
| Shared primitive сохраняет semantic/variant contract | focused Vitest component test |
| Console chrome не расходится визуально и по accessibility | Playwright baselines, axe и keyboard journey |
| Новый общий contract не оставил локальные копии | обязательный repo-wide `rg` audit и review diff |

### Routing

Текущие route contracts:

```text
/
/course
/course/lessons/:lessonSlug
/practice/prototype
/projects
/projects/:projectId
/projects/:projectId/snapshots/:snapshotId
/profile
/admin
/admin/projects
/admin/comments
```

Планируемые admin routes добавляются в тот же catalog только вместе с реализацией:

```text
/admin/course
/admin/tasks
/admin/users
```

Все маршруты требуют авторизации. Admin routes дополнительно требуют роль `admin`.

Имена, paths, titles и navigation metadata объявляются в одном typed route catalog внутри `app`. Router records и внутренние ссылки используют named routes; literal path допустим только на самой границе route catalog или для внешнего URL.

### State

- TanStack Query — серверные данные, кеширование и invalidation.
- Auth lifecycle предоставляется app-level adapter через injection. Pinia не добавляется без отдельного реального shared client-state контракта и не дублирует Query cache.
- Черновик задания сохраняется debounce-запросом, перед Run и при уходе со страницы.
- Не отправлять запрос на каждый введённый символ.

### Monaco

- Monaco загружается лениво только на страницах с редактором или просмотром исходников.
- Для каждого файла создаётся model с устойчивым URI.
- После ухода со страницы models и workers освобождаются.
- MVP требует подсветку, вкладки, diagnostics после compile/test и `gofmt`.
- Интеграция с `gopls` через LSP bridge рассматривается после MVP; Monaco сам по себе не равен полноценному Go language server.
- Редактор и viewer поддерживаются только в PC Web layout; mobile/narrow режим не реализуется.

### Design system implementation

- [`DESIGN.md`](./DESIGN.md) — единственный source of truth для palette, typography, bevels, component geometry, density и desktop viewport behavior.
- Frontend переносит YAML tokens из `DESIGN.md` в CSS custom properties/Tailwind theme без изменения значений и семантических ролей.
- Реализуется одна Nintendo 2001 chrome theme; theme switch и параллельная dark palette не создаются.
- Общий shell использует wide console-like desktop chassis, carbon primary bar, pale-sky secondary strip и beveled periwinkle modules.
- На viewport от 960px shell занимает ширину окна минус 64px и оставляет 32px outer gutter с каждой стороны. Рабочие колонки растут, служебные rails ограничиваются через `clamp`, а body copy сохраняет заданный max-width.
- Более узкий viewport сохраняет минимальную shell width 880px и получает горизонтальный scroll без reflow, navigation disclosure или stacked rail.
- Monaco получает отдельную согласованную chrome/inset оболочку; цвета syntax theme могут отличаться ради контраста, но outer controls и states используют project tokens.
- Monaco остаётся route-lazy и собирается в отдельный стабильный vendor chunk; это изолирует большой редко меняющийся payload от application chunks, но не отменяет необходимости lazy loading.
- Global CSS entrypoint только задаёт порядок imports; tokens, base, shell, reusable primitives и page-level styles живут в отдельных файлах без параллельной theme system.
- Shared UI ownership следует правилам раздела 5: common component CSS находится в `primitives.css`/scoped style, page CSS отвечает только за composition; повторяемый visual state добавляется typed variant, а не consumer override.
- Извлечение компонента определяется общей семантикой, состояниями и accessibility contract, а не только визуальным сходством. Одноразовые секции страницы и native controls не оборачиваются в generic component без доказанного повторного использования.
- Nintendo/Mario/ESRB assets и wordmarks не копируются в продукт. Они являются референсными примерами ролей и заменяются собственными assets.
- UI implementation проверяется visual regression screenshots для поддерживаемого desktop target.

## 6. Code execution

### Adapter

Пакет `practice` объявляет минимальный интерфейс, который он реально потребляет; реализация в `coderunner` знает о Judge0:

```go
type Runner interface {
    Run(ctx context.Context, req RunRequest) (RunResult, error)
    Test(ctx context.Context, req TestRequest) (RunResult, error)
    Format(ctx context.Context, req FormatRequest) ([]File, error)
}
```

Concrete Judge0 client передаётся в `practice` через этот consumer-owned interface. Он создаёт base64 submission и bounded root-only ZIP для author-defined files, запускает server-only hidden checks, использует fixed runtime limits `2 CPU s / 5 wall s / 256000 KiB / 64 processes / 64 KiB per file`, выключенную сеть, bounded polling и bounded response/output decoding; token/topology/hidden source не выходят в browser. `Format` выполняется локально через стандартный `go/format` и не запускает student code. Caller cancellation немедленно останавливает platform polling и in-flight HTTP request, но уже принятую Judge0 submission не удаляет: Judge0 CE не отменяет queued/running job, поэтому её завершает жёсткий sandbox wall limit.

### Submission flow

```mermaid
sequenceDiagram
    participant UI as Browser
    participant API as Platform API
    participant DB as PostgreSQL
    participant Runner as Judge0

    UI->>API: POST task Test(version, files)
    API->>DB: verify latest published task + save last files
    API->>DB: load server-only hidden checks
    API->>API: validate limits and assemble sandbox package
    API->>Runner: submit and bounded-poll internal execution
    Runner-->>API: terminal result
    API->>API: discard hidden diagnostics, sanitize public result
    API->>DB: replace last result, increment attempt, preserve/set completion
    API-->>UI: sanitized task state/result
```

Platform API выполняет bounded polling Judge0 синхронно в рамках короткого request deadline; browser не получает Judge0 token или topology. WebSocket, background queue и интерактивный терминал для MVP не нужны.

Диагностический `POST /api/v1/practice/spike/run` остаётся узким неперсистентным infrastructure smoke. Student task endpoints выполняют описанный persistence flow и не зависят от spike DTO.

### Ограничения безопасности

- Runner доступен только во внутренней Docker network.
- Жёсткие runtime-лимиты CPU, wall time, memory, process count, output size и source size задаёт platform adapter, а Judge0 запрещает запросить значения выше.
- Ограничение количества и размера файлов.
- Network access выключен.
- Запуск не от root.
- Запрещены host mounts, Docker socket и platform secrets.
- Внешние пакеты только по allowlist/lock конкретной версии задания.
- Infinite loops завершаются timeout.
- stdout/stderr очищаются от управляющих последовательностей перед отображением.
- Bounded process-local token buckets действуют одновременно на verified JWT `sub` и direct TCP peer; `X-Forwarded-For` намеренно не является trust boundary. В единственной Compose API replica peer bucket также служит aggregate ingress guard за frontend proxy; при горизонтальном масштабировании понадобится shared/global admission layer.
- Hidden tests собираются только на backend.

Go compiler работает в отдельном host-controlled sandbox с конечным бюджетом `30 CPU s / 60 wall s / 1 GiB / 128 processes / 32 MiB per file`; эти значения не принимаются из platform request и не повышают student runtime limits. Образ содержит checksum-verified Go `1.26.5` и immutable seed build cache стандартной библиотеки; каждый submission копирует seed в собственный sandbox `/tmp`, поэтому между пользователями нет общего изменяемого compiler cache. Spike API не возвращает Judge0 `memory` telemetry: в CE 1.13.1 compile и run используют один cgroup, поэтому peak загрязнён compile stage; hard memory enforcement доказывается terminal OOM behavior, а не этой метрикой.

Judge0 может иметь собственные PostgreSQL/Redis как внутреннюю реализацию. Бизнес-приложение не использует их и не строит на них свои модули.

## 7. Auth и Keycloak

### Realm

- Keycloak разворачивается в составе проекта.
- Realm export хранится в Git без секретов.
- Роли: `student`, `admin`.
- Публичная email/password registration form выключена; самостоятельный первый вход идёт через Telegram identity broker.
- SPA client использует Authorization Code Flow + PKCE S256.
- API валидирует issuer, audience и подпись JWT.
- Первый broker login создаёт Keycloak user только с hardcoded ролью `student`; `admin` через Telegram не выдаётся.
- Первый валидный authenticated API request идемпотентно создаёт `platform_users`, а локальный профиль создаётся отдельно при первом чтении профиля.

Реализованный realm называется `platform`. Public SPA client `platform-web` требует PKCE S256 и добавляет access-token audience `platform-api`; bearer-only client `platform-api` задаёт ожидаемую аудиторию API. Local issuer — `http://keycloak.localhost:18081/realms/platform`: это имя одинаково разрешается браузером в loopback и контейнерами через network alias, поэтому issuer не расходится между browser и API validation.

Access token живёт 5 минут. Связанные SSO/client sessions имеют idle и absolute max по 30 дней; browser получает
новый access token через refresh flow, а после 30 дней требуется новый вход. Refresh token rotation обязательна:
использованный token немедленно отзывается (`max reuse = 0`). `keycloak-js` держит access/refresh tokens только в
памяти, запрашивает свежий access token перед API call и не пишет tokens в Web Storage. Его refresh/logout/expiry
callbacks регистрируются до `init()`, чтобы adapter действительно поставил expiry timer; временная network error
не очищает ещё валидную сессию, а следующий authenticated request повторяет refresh. Invalid refresh grant очищает
adapter state и возвращает пользователя в Keycloak. `Remember me` создаёт persistent IdP cookie для browser restart;
без него server-side 30-дневный лимит не отменяет session-cookie lifecycle самого браузера.

Realm export не содержит пользователей или credentials. Local-only one-shot bootstrap идемпотентно применяет
общую token/session policy и создаёт `student`/`admin` из env после readiness Keycloak; production one-shot применяет
ту же policy перед настройкой exact HTTPS origin. Это нужно не только fresh install: `--import-realm` не обновляет
уже существующий realm в PostgreSQL. Browser router создаётся только после обработки OIDC callback, чтобы Vue
history не возвращал удалённый authorization code в URL.

Telegram подключён как standard OIDC identity provider `https://oauth.telegram.org`, без custom Keycloak plugin
или отдельного auth service. Provisioning включает Authorization Code + PKCE S256, JWKS signature validation,
выключенный UserInfo request и scopes только `openid profile`; `email`, `phone` и `telegram:bot_access` не
запрашиваются. BotFather client ID/secret передаются только через environment, а production startup fail-closed
проверяет их наличие. Login page показывает `Войти через Telegram`; generic password form остаётся для admin.

### Разделение данных

- Keycloak хранит credentials и identity lifecycle.
- Platform database хранит обязательную `platform_users` row, отображаемое имя, avatar key, настройку C# и учебные данные.
- Ключ связи — неизменяемый Keycloak `sub`, а не email; profile/practice/progress/activity/community rows защищены FK на `platform_users`.
- API не читает Keycloak database: business user создаётся после проверки JWT на первом API request.

## 8. Content security

### Markdown

- Markdown рендерится с sanitization.
- Raw HTML по умолчанию запрещён.
- Ссылки получают безопасные `rel` attributes.
- Code blocks никогда не исполняются как frontend JavaScript.

### Video embeds

- Принимаются только URL поддерживаемых провайдеров.
- URL нормализуется до provider ID + video ID.
- В базе не хранится произвольный iframe HTML.
- CSP разрешает frame-src только для allowlisted providers.

### GitHub и ZIP

- GitHub import фиксирует точный commit SHA.
- ZIP проверяется на path traversal, absolute paths, symlinks и decompression bombs.
- Есть лимиты архива, файлов, общей распакованной величины и глубины дерева.
- Бинарные и слишком большие файлы не показываются как текст.
- Импортированные файлы никогда не исполняются.
- Refresh создаёт новый immutable snapshot и выполняется только администратором.

### Stage 5B Project Library contract

`projectlib` владеет import policy, snapshot/manifest model, catalog filters, annotations и consumer-owned
`Repository`, `ObjectStore` и `GitHubSource` contracts. Concrete `postgres`, existing S3 adapter и отдельный
standard-library GitHub HTTP client подключаются в `cmd/api`; `projectlib` не импортирует pgx/sqlc, AWS SDK,
router или Judge0. Import/refresh выполняются синхронно под request context: external archive загружается до
PostgreSQL transaction, полностью проверяется bounded parser, затем source ZIP и immutable file blobs получают
opaque snapshot keys. Одна короткая database transaction создаёт project/snapshot/manifest/annotations metadata
и переключает `current_snapshot_id`. При metadata failure service best-effort удаляет только объекты нового
snapshot под bounded cleanup context; существующий current snapshot не меняется.

GitHub adapter принимает только canonical HTTPS github.com repository identity, нормализует optional terminal
`.git` suffix, вызывает GitHub REST API для default branch и exact commit SHA, затем скачивает ZIP exact revision. User URL никогда не становится
произвольным outbound destination. Redirect допускается только между заранее разрешёнными HTTPS GitHub API/
codeload hosts, response body ограничен 10 MiB, requests используют caller cancellation и общий long-lived
HTTP client. Normal CI проверяет adapter через controlled local server и не обращается к публичному GitHub.

ZIP normalizer работает только в памяти в пределах 32 MiB expanded budget и не извлекает entries на host
filesystem. Он принимает directory/regular entries, удаляет один общий wrapper directory, NFC-нормализует и
проверяет каждый relative slash path, отклоняет duplicate paths и special file modes, ограничивает compressed/
expanded/per-file bytes, compression ratio, count, depth и path length. Manifest хранит path, byte size,
SHA-256, media/language hint, line count, viewable flag и opaque object key. Binary/invalid UTF-8/over-512-KiB
content не возвращается file endpoint. Project source никогда не проходит через `practice.Runner`.

PostgreSQL хранит stable project metadata, immutable snapshots, immutable file manifests и annotations.
`current_snapshot_id` переключается только на snapshot того же project; snapshot rows, source identity, commit,
manifest и file identity защищены trigger от update/delete. Runtime role получает append/read для immutable
tables и только необходимый update stable project current pointer и annotation CRUD. Destructive Down
migration после появления project/comment data честно отказывается. Catalog query использует opaque keyset
pagination и parameterized case-insensitive search/filter over title/description/tag arrays.

Stage 5B API:

```text
GET    /api/v1/projects
GET    /api/v1/projects/{projectId}
GET    /api/v1/projects/{projectId}/snapshots/{snapshotId}
GET    /api/v1/projects/{projectId}/snapshots/{snapshotId}/file?path={normalizedPath}
POST   /api/v1/admin/projects/import/github
POST   /api/v1/admin/projects/import/zip
POST   /api/v1/admin/projects/{projectId}/refresh
POST   /api/v1/admin/projects/{projectId}/annotations
DELETE /api/v1/admin/projects/{projectId}/annotations/{annotationId}
```

Frontend `features/projects` владеет DTO, paths, filters, query keys, mutations и project-specific catalog/
viewer/admin components. `/projects` — searchable catalog, `/projects/:projectId` может выбрать current or exact
snapshot, `/admin/projects` — protected import/refresh/annotation console. Read-only code viewer загружается lazy,
освобождает Monaco resources и не переиспользует editable practice state. Project comments используют
`features/community` с новым `project` target; server-side target validation остаётся security boundary.

## 9. Object storage

В object storage хранятся:

- аватары;
- исходные ZIP-архивы;
- нормализованные project snapshots/file blobs;
- изображения учебного контента, если они загружаются автором.

Metadata и permissions хранятся в PostgreSQL. И local, и первая production-инсталляция используют self-hosted
MinIO через один concrete S3 adapter; interface появляется у потребляющего feature package, а не как
универсальная storage abstraction. Production API получает отдельного bucket-scoped user, не root credentials.

На Stage 1 adapter обслуживает private avatars: API принимает только фактически распознанные PNG/JPEG/WebP до 2 MiB, сохраняет opaque object key, а browser получает файл только через authenticated API proxy. Bucket не публикуется и не является authorization boundary.

Avatar metadata меняется одной PostgreSQL swap/clear operation, которая блокирует строку профиля и возвращает предыдущий object key. Новый object удаляется при неуспешном metadata swap; после commit предыдущий object удаляется идемпотентно под отдельным bounded context. Post-commit cleanup failure наблюдаем через structured warning и не превращает уже сохранённое состояние в ложный HTTP 500. Durable Outbox для этого Stage 1 lifecycle не вводится.

Stage 2 content images используют тот же private adapter, но append-only lifecycle: API проверяет declared и фактический media type, сохраняет object, затем metadata; при неуспешной metadata write новый object удаляется под bounded cleanup context. Runtime role имеет только `SELECT, INSERT` на `content_assets`, application path обновления/удаления metadata отсутствует, а authenticated proxy выставляет private cache policy и `nosniff`.

## 10. Comments

- Комментарий привязан ровно к одному target: lesson, task или project.
- Ответ хранит `parentCommentId`.
- Глубину UI следует ограничить небольшой веткой; data model не должен требовать рекурсивной загрузки всей дискуссии.
- Все комментарии доступны авторизованным пользователям.
- Модерация поддерживает hide, delete и запрет новых комментариев для профиля.
- Реакций и notification delivery нет.

### Stage 5A community contract

Stage 5A реализует `lesson` и `task` targets; `project` добавляется миграцией Stage 5B вместе с реальной
`Project` identity и foreign key. `community_comments` хранит stable id, target kind/id, nullable direct
`parent_comment_id`, author `sub`, plain-text body, UTC creation time и hide/delete audit fields. Root и reply
identity immutable. Delete является soft-delete: body очищается, row остаётся tombstone и физический `DELETE`
runtime role не получает. `community_member_states` хранит один serialized write-restriction flag на `sub`.

Create transaction блокирует member-state row, проверяет restriction, существование current published target
и, для reply, root/same-target/visible/not-deleted contract. Admin restriction использует ту же row, поэтому
порядок concurrent create/restrict определяется lock order без окна после подтверждённого запрета. Ordinary
read DTO скрывает author subject и body hidden/deleted comments; admin DTO сохраняет subject и hidden body,
но deleted body не восстанавливается.

Thread pagination — opaque keyset cursor по `(root.created_at, root.id)` в прямой хронологии; `limit` считает
roots, а их direct replies возвращаются сгруппированно. Admin moderation использует отдельный обратный keyset
cursor по всем comments. Default page size — 20, maximum — 50. Comment text после trim содержит 1..2000
Unicode code points; Markdown/HTML rendering и edit operation отсутствуют.

Stage 5A API:

```text
GET    /api/v1/comments?targetType={lesson|task}&targetId={id}&cursor={cursor}&limit={limit}
POST   /api/v1/comments
DELETE /api/v1/comments/{commentId}
GET    /api/v1/admin/comments?cursor={cursor}&limit={limit}
PUT    /api/v1/admin/comments/{commentId}/visibility
DELETE /api/v1/admin/comments/{commentId}
PUT    /api/v1/admin/comment-restrictions
```

## 11. Progress и аналитика

- Progress вычисляется из опубликованных content/task versions и пользовательского состояния.
- Просмотр solution не блокирует completion, но сохраняется как аналитический признак.
- Хранится последний код, а не каждая редакция.
- Attempts — счётчик и последний результат, не журнал всех source snapshots.
- Active time засчитывается heartbeat-запросами только при видимой странице и недавней активности.
- Streak строится по локальной календарной дате пользователя.
- Dashboard read model может быть денормализован только после появления реальной проблемы производительности.

## 12. Docker и локальный DX

### Текущее состояние после Stage 6

Foundation, Identity/shell, Content platform, Practice, Progress, Community, Project Library и Production
readiness завершены; полная матрица находится в [`STATUS.md`](./STATUS.md). По умолчанию `docker compose up` строит
dependency-aware graph:

```text
platform-postgres → platform-postgres-bootstrap → platform-migrator → platform-content-seed (local only)
platform-postgres-bootstrap → platform-keycloak → platform-keycloak-bootstrap (local only)
platform-keycloak + optional local credentials → platform-keycloak-telegram-config
platform-minio → platform-minio-bootstrap
platform-judge0-postgres + platform-judge0-redis → platform-judge0-server → platform-judge0-workers
completed one-shots + healthy Judge0 worker → platform-api → platform-frontend
```

Фактические services:

```text
platform-frontend
platform-api
platform-postgres-bootstrap
platform-migrator
platform-content-seed
platform-postgres
platform-keycloak
platform-keycloak-bootstrap
platform-keycloak-telegram-config
platform-minio
platform-minio-bootstrap
platform-judge0-postgres
platform-judge0-redis
platform-judge0-server
platform-judge0-workers
```

Product endpoints текущего среза — profile/avatar, published course/lesson/media, admin session/tree/
lesson+practice authoring/preview/publish, persisted student practice Run/Test/Format/Solution, progress overview/
lesson completion/activity heartbeat, lesson/task/project comments, admin moderation и Project Library catalog/
immutable snapshots/files/annotations/import/refresh.

### Host ports

Порты выбраны так, чтобы локальный проект мог работать одновременно с Trenero:

| Service       |       Host port |
| ------------- | --------------: |
| Frontend      |            3100 |
| API           |  127.0.0.1:5200 |
| PostgreSQL    |   internal only |
| Keycloak      | 127.0.0.1:18081 |
| MinIO API     |   internal only |
| MinIO Console |   internal only |
| Judge0        |   internal only |

После создания конфигурации эта таблица, Compose, API config, Keycloak issuer/realm redirect URI и Vite config должны оставаться синхронизированы. Эти local host ports фиксированы; env overrides не являются поддерживаемым контрактом.

Playwright использует отдельный disposable Compose project: frontend `127.0.0.1:13100`, API `127.0.0.1:15200`, Keycloak `127.0.0.1:18082`. Эти порты не являются вторым runtime profile: override существует только для E2E, всегда использует собственные volumes и удаляется после suite.

### Compose

- `docker-compose.yml` описывает полный текущий application/Runner graph с healthchecks и `service_completed_successfully` для one-shot migration/bootstrap/seed jobs.
- PostgreSQL хранит business и Keycloak в отдельных databases/roles; bootstrap, migration owner и API runtime разделены, а runtime не может подключиться к identity database. MinIO bucket private и создаётся one-shot job.
- API стартует только после migrator, local content seed, local identity bootstrap, Telegram OIDC provisioning job, bucket bootstrap и зарегистрированного Judge0 worker; readiness повторно проверяет PostgreSQL, object storage и code runner. Judge0 health endpoint остаётся read-only: он исключает только регистрации с просроченным Resque heartbeat и не запускает worker PID pruning из отдельного server container.
- `docker-compose.production.yml` требует явные secrets/domains, добавляет Caddy как единственную public edge на
  `80/443`, оставляет frontend/API/Keycloak/PostgreSQL/MinIO/Judge0 internal-only, отключает demo bootstrap,
  использует optimized Keycloak, требует BotFather OIDC credentials, fail-closed настраивает Telegram provider и добавляет hardening/resource limits.
- Public frontend/Keycloak hostnames являются network aliases Caddy внутри production Compose. Поэтому API
  получает discovery/JWKS через тот же HTTPS issuer без зависимости от VPS hairpin NAT или внешнего DNS route.
- `docker-compose.e2e.yml` меняет test-facing ports/issuer, content seed на deterministic reset и только для emulated ARM-host E2E повышает host-controlled compiler allowance до `60 CPU s / 90 wall s`; student runtime и base/production compiler limits не меняются. `scripts/e2e-stack.sh` владеет lifecycle отдельного project; в ручном `Release readiness` он сначала отдельно строит images с полным diagnostic log, после чего Playwright поднимает только уже собранный graph через `--no-build`. Playwright запрещает reuse существующего server, сбрасывает PostgreSQL content и MinIO lesson-image/project-snapshot prefixes перед каждым test и удаляет containers/network/volumes через graceful shutdown.
- Frontend Docker build формирует `connect-src` CSP из того же `VITE_OIDC_URL`, что использует `keycloak-js`, поэтому смена E2E/production issuer не оставляет token endpoint заблокированным старым origin.
- Realm export намеренно содержит только local redirect URIs. Production one-shot provisioning устанавливает
  exact HTTPS redirect URI/web origin выбранного frontend domain и проверяет отсутствие localhost; wildcard для
  неизвестного домена в Git не добавляется.
- Judge0 API остаётся internal-only и аутентифицированным; только worker получает необходимый privileged/cgroup access, platform/browser не получают Judge0 topology или token.
- Runner image pins Judge0 1.13.1, checksum-verified isolate 2.2.1 и официальный checksum-verified Go 1.26.5; старый bundled Go 1.13.5 удалён. Overlay разделяет compiler/runtime budgets, предварительно собирает immutable `std` cache и требует реально зарегистрированную execution queue.
- Production secrets приходят из env/secret storage, а не из Git.
- Production provider — закреплённый self-hosted MinIO на том же single VPS. API использует отдельного user с
  get/list/put/delete только private bucket. Это сознательный cost/complexity trade-off без HA; disk monitoring и
  off-host encrypted backup обязательны.
- `docker-compose.rehearsal.yml` даёт disposable local TLS и CA trust только тестовому stack. Release rehearsal
  проверяет production topology, destructive backup/restore и migration upgrade без подмены production code path.
- Pinned Judge0 image занимает около 15 GiB. Docker jobs на одноразовом GitHub-hosted runner перед build удаляют
  только неиспользуемые Android/.NET/Haskell/Boost SDK из runner image, проверяют минимум 25 GiB свободного места
  и после E2E build удаляют intermediate BuildKit cache. Guard запрещает этот cleanup вне явно помеченного
  ephemeral GitHub Actions runner; production host и developer machine этим путём не затрагиваются.
- Playwright visual baselines разделены по browser host platform (`darwin`/`linux`). Screenshot stylesheet скрывает
  volatile data и glyph layers Monaco, чья растеризация зависит от host fonts; наш editor chrome, layout и остальные
  pixels сравниваются строго, а Monaco source/edit/Run/Test проверяются functional assertions.

### Makefile

Текущий корневой Makefile предоставляет:

```text
make up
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

`make up` строит graph и ждёт healthchecks; `make migrate` и `make migration-status` запускают реальный embedded
goose command в одноразовом API image; `make seed` повторяемо применяет local demo fixture после migrations;
`make generate` запускает закреплённый sqlc tool. Production targets используют `.env.production` и процедуры из
[`OPERATIONS.md`](./OPERATIONS.md); `release-check` объединяет release-wide gates.

## 13. Production

Первая production-инсталляция рассчитана на один Linux VPS:

- Caddy reverse proxy и automatic TLS;
- Docker Compose;
- PostgreSQL volume;
- Keycloak на PostgreSQL;
- self-hosted private MinIO на том же VPS;
- закрытый Judge0 network;
- регулярные encrypted backup обеих databases и MinIO data с обязательной off-host копией;
- healthchecks и внешний uptime probe.

Обязательный минимум наблюдаемости:

- `/health/live`;
- `/health/ready`;
- structured JSON logs;
- correlation/request ID;
- runner latency и failure counters;
- импорт project failure logs.

Prometheus/Grafana/Loki/Tempo не являются зависимостями MVP. Код не должен мешать позднему подключению OpenTelemetry.

Single VPS — один failure domain, а не HA topology. Потеря host одновременно затрагивает PostgreSQL и MinIO;
локальный backup на том же диске не считается disaster recovery. Backup останавливает public write path,
проверяет custom PostgreSQL dumps, зеркалирует bucket, шифрует bundle через age и после этого обязан быть вынесен
с VPS. Restore отвергает повреждённый checksum, небезопасные archive paths/types, другой bucket и по умолчанию
непустой target, затем восстанавливает обе databases/object data, применяет current migrations и ждёт health.
Полный операторский контракт находится в [`OPERATIONS.md`](./OPERATIONS.md).

## 14. Testing и CI

Подробная обязательная стратегия выбора тестов, изоляции, test doubles, coverage, security regressions и stage-specific verification находится в [`TESTABILITY.md`](./TESTABILITY.md). Этот раздел фиксирует архитектурный состав suites и фактические CI gates; новые детальные правила не должны расходиться с `TESTABILITY.md`.

### Backend

- Table-driven unit tests стандартного `testing` — completion, versioning, `solutionViewed`, moderation и error semantics.
- HTTP tests через `httptest` — routing, JSON contracts, Problem Details, auth/ownership и основные user flows.
- Integration tests через Testcontainers for Go — PostgreSQL, migrations, `sqlc` queries и object storage adapter.
- Contract tests — Judge0 adapter, exact fixed limits, cancellation, readiness/toolchain identity и sanitized result mapping.
- Security regression tests — ZIP traversal, unauthorized access, hidden test leakage.
- Native fuzz tests — ZIP paths, Markdown/video URL normalization и другие parser boundaries, где произвольный input повышает риск.
- Tests, которым нужна база или внешний container, имеют build/test categorization и не превращают быстрый `go test ./...` в недетерминированный suite.

### Frontend

- Vitest + Vue Test Utils — components, composables, auth/route policy и API client contracts.
- Controlled `fetch` doubles — узкие API client scenarios; MSW добавляется, когда feature-level network workflows перестанут помещаться в этот seam.
- Playwright — PKCE/profile/admin/desktop journeys, реальный Judge0 stdout smoke, sandbox/rate-limit matrix,
  content publication, persisted stdout/hidden Go test/solution/completion, Stage 4 activity/achievement, Stage
  5A two-context community moderation и Stage 5B ZIP import/catalog/viewer/annotation/project-comment flows.
- `@axe-core/playwright`, keyboard journey и visual baselines — accessibility и console chrome regression ключевых страниц.
- `@vitest/coverage-v8` — диагностическое coverage handwritten frontend code без процентного threshold до решения после Stage 2.

### Текущие CI gates

На каждый push/PR выполняются bounded gates:

- `gofmt -l` без незаписанных форматированием Go files;
- `sqlc generate` без незакоммиченного diff;
- `go test -coverprofile=coverage.out ./...` с диагностическим artifact handwritten backend coverage;
- `go test -tags=integration ./...` с PostgreSQL clean/upgrade migration, content publication/immutability и MinIO adapter tests;
- bounded native fuzz run для ZIP parser security properties;
- `go test -race ./...` отдельным обязательным job;
- `go vet ./...`;
- `go tool staticcheck ./...`;
- `go tool govulncheck ./...`;
- frontend install, lint, Vitest с diagnostic coverage, type-check/build и `npm audit --audit-level=high`;
- E2E lifecycle, CI disk guard и base/E2E/production/rehearsal Compose/config contracts без image build;
- backend/frontend coverage artifacts;
- GitHub Actions с read-only `contents` permission.

Ручной workflow `Release readiness`, обязательный перед release и после Runner/production topology changes, выполняет:

- guarded ephemeral-runner disk capacity check и observable E2E Docker build;
- Playwright PKCE/profile/role/content/desktop/axe/visual/real Judge0 checks без автоматических retries;
- production-like TLS/Keycloak/MinIO smoke, encrypted backup, volume destruction, restore и migration rehearsal;
- browser reports, trace, screenshot diffs и failure logs как artifacts.

Локальный `make release-check` сохраняет полный release-wide contract.

Live deploy остаётся ручным operator action и не выполняется CI; rehearsal доказывает тот же Compose/script path
на disposable local TLS stack.

## 15. Что заимствуем из Trenero

Trenero в `/Users/alxshmrv/Trenero/app` — read-only инженерный референс.

Конкретные source-of-truth references:

| Reference                                                           | Что переиспользовать как подход                                   |
| ------------------------------------------------------------------- | ----------------------------------------------------------------- |
| `/Users/alxshmrv/Trenero/app/PRODUCT.md`                            | Ясная product purpose, anti-references, accessibility             |
| `/Users/alxshmrv/Trenero/app/AGENTS.md`                             | Компактная карта репозитория, DX, порты, verification rules       |
| `/Users/alxshmrv/Trenero/app/.claude/rules/backend-architecture.md` | Общие принципы composition root, migrator и уровней тестирования  |
| `/Users/alxshmrv/Trenero/app/.claude/rules/frontend-conventions.md` | Vue feature structure, Query/Pinia responsibilities, Docker build |
| `/Users/alxshmrv/Trenero/app/src/docker-compose.yml`                | Healthchecks, dependency conditions, Keycloak realm import, MinIO |
| `/Users/alxshmrv/Trenero/app/src/docker-compose.production.yml`     | Base + production override и external storage                     |

Заимствуем:

- source of truth в Git;
- разделение frontend/backend/infrastructure;
- отдельный migrator как init-container;
- Keycloak realm import;
- self-hosted MinIO local/production через S3 adapter;
- Makefile как единый DX entrypoint;
- base + production Compose;
- healthchecks, CI, backup discipline;
- feature-based frontend;
- дисциплину доступности и проверку реальных пользовательских сценариев, но не визуальную систему.

Не переносим без отдельного ADR:

- RabbitMQ/MassTransit;
- application Redis;
- Outbox/Inbox;
- Quartz jobs;
- шесть bounded contexts с отдельными четырьмя слоями каждый;
- отдельную admin SPA;
- PWA/offline/mobile;
- полный observability stack.

## 16. Architecture decision process

- `PRODUCT.md` — продуктовые инварианты.
- `DESIGN.md` — точная визуальная система и component language.
- `ARCHITECTURE.md` — технические решения.
- `TESTABILITY.md` — подробная testability и verification strategy.
- `MVP.md` — граница первой поставки.
- `AGENTS.md` — короткие операционные правила для работы с репозиторием.
- `OPERATIONS.md` — production release, backup/restore и recovery runbook.

Изменение продуктового поведения сначала отражается в `PRODUCT.md`. Изменение технологии или границы сервисов отражается в `ARCHITECTURE.md`. Значимые альтернативы следует фиксировать отдельным ADR в будущем каталоге `docs/adr/`.

## 17. External technical references

- Monaco Editor: <https://github.com/microsoft/monaco-editor>
- Official Go language server `gopls`: <https://go.dev/gopls/>
- Judge0 source: <https://github.com/judge0/judge0>
- Judge0 multi-file API: <https://ce.judge0.com/docs>
- Official Go Playground source, fallback reference for small snippets: <https://go.googlesource.com/playground>
- Official Go module layout: <https://go.dev/doc/modules/layout>
- Official Go release history: <https://go.dev/doc/devel/release>
- Go HTTP routing patterns: <https://go.dev/blog/routing-enhancements>
- Go race detector: <https://go.dev/doc/articles/race_detector>
- `pgx/v5`: <https://github.com/jackc/pgx>
- `sqlc`: <https://docs.sqlc.dev/>
- `goose`: <https://github.com/pressly/goose>
- `coreos/go-oidc`: <https://github.com/coreos/go-oidc>
- Staticcheck: <https://staticcheck.dev/docs/>
- Go vulnerability management: <https://go.dev/doc/security/vuln/>
- GitHub repository archive API: <https://docs.github.com/en/rest/repos/contents#download-a-repository-archive-tar>
- YouTube IFrame API: <https://developers.google.com/youtube/iframe_api_reference>

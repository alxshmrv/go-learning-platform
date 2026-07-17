# Go Learning Platform — Implementation Status

> Срез на 17 июля 2026 года. Этот документ фиксирует фактически реализованное состояние. Целевой продукт описывает `PRODUCT.md`, техническую цель — `ARCHITECTURE.md`, обязательный scope и критерии готовности — `MVP.md`.

## Текущий этап

**Stage 6 complete: Production readiness; Telegram registration extension implemented.** Engineering scope MVP
реализован. Telegram OIDC provisioning, Keycloak broker button, `student` mapper и business `platform_users`
boundary проверены локально; полный внешний authorization требует реальных BotFather credentials. Live production
deploy и реальное наполнение курса остаются отдельными действиями.

Платформа имеет редактируемую иерархию курса, полный набор content/practice blocks и сквозную immutable
publication lesson + task versions. Student выполняет короткие multi-file programs через Judge0, явно завершает
exact lesson version и видит progress/activity projection. Под lesson и каждой current published task работает
plain-text обсуждение; ordinary DTO не раскрывает Keycloak subject и hidden/deleted body, а admin управляет
visibility, tombstone deletion и serialized author restriction. Отдельная библиотека хранит безопасно
нормализованные immutable snapshots GitHub/ZIP проектов и показывает README/tree/read-only source/annotations.
Demo lesson и две demo-задачи остаются заменяемыми fixtures; live deployment не выполнялся.

## Прогресс по этапам MVP

| Этап | Статус | Фактический результат |
| --- | --- | --- |
| 0. Foundation | Complete | Go/Vue scaffold, feature boundaries, PostgreSQL, goose/sqlc/migrator, Keycloak, MinIO, Makefile, full dependency-aware Compose и CI gates работают. |
| 1. Identity и shell | Complete | Authorization Code + PKCE, login/logout, JWT issuer/audience/signature validation, student/admin guards, persisted UserProfile, private avatar и wide console shell проверены end-to-end. |
| Telegram registration | Repository complete | Official Telegram OIDC настраивается one-shot job без email/phone/UserInfo, first broker login выдаёт только `student`, а первый API request создаёт `platform_users`; реальный Telegram consent ожидает BotFather credentials/live domain. |
| 2A. Content spine | Complete | Versioned content schema, immutable published versions, четыре базовых block types, отдельная demo fixture, student course/lesson и минимальный admin Draft → Preview → Published flow проверены end-to-end. |
| Judge0 stdout risk spike | Complete | Consumer-owned adapter, internal-only authenticated topology, bounded execution/result contract и один реальный isolated PKCE E2E stdout run проверены. |
| 2B. Content completion | Complete | Atomic optimistic tree operations, full Stage 2 block model, Markdown/table preview, private image и allowlisted YouTube authoring/publication проверены end-to-end. |
| 3. Practice | Complete | Immutable versioned tasks/files/checks, admin write-only secrets, latest-code autosave, Run/Test/Format/Solution, stdout + hidden Go tests, aggregate attempts/last result, `solutionViewed` и sticky completion проверены unit/integration/component/real Judge0 E2E. |
| 4. Progress | Complete | Append-only completion хранит exact lesson version; dashboard/course map показывают реальные aggregates и recommendation. Server-capped heartbeat, local streak, 42-day calendar и четыре derived achievements проверены end-to-end. |
| 5A. Community | Complete | Lesson/task comments, direct replies, tombstones, opaque keyset pages, admin hide/delete и reversible per-sub restriction проверены unit/HTTP/PostgreSQL/Vue/PKCE E2E. |
| 5B. Project Library | Complete | Controlled GitHub exact-SHA import, bounded ZIP import, immutable snapshots, catalog/search/filter, README/tree/read-only Monaco viewer, annotations и project comments проверены unit/HTTP/PostgreSQL/MinIO/fuzz/Vue/PKCE E2E. |
| 6. Production readiness | Complete | Caddy/TLS edge, exact Keycloak origins, self-hosted production MinIO с least-privilege app user, external smoke и encrypted PostgreSQL + MinIO backup/restore доказаны destructive production-like rehearsal и release-wide gates. |

## Реализованный срез

### Frontend

- Vue 3 + TypeScript + Vite + Tailwind CSS SPA; server state хранится в TanStack Query.
- Весь application UI открывается только после Keycloak login; public landing отсутствует.
- `keycloak-js` использует Authorization Code Flow + PKCE S256, хранит tokens только в памяти, заранее обновляет
  5-минутный access token внутри 30-дневной session, принимает rotated refresh token и выполняет logout через IdP.
- Keycloak login page показывает Telegram OIDC broker; email/phone не запрашиваются, парольная форма остаётся для admin.
- Каждый verified `student/admin` до product handler идемпотентно регистрируется в business `platform_users`;
  profile/practice/progress/activity/community rows имеют FK на этот registry.
- Router создаётся после обработки OIDC callback, поэтому authorization code не остаётся в URL.
- Student не видит admin navigation и перенаправляется с `/admin`; admin route дополнительно подтверждает роль через API.
- Реальный профиль читает и сохраняет display name и C# preference, загружает/показывает/удаляет private avatar. Несохранённый form draft не перезаписывается Query refetch или avatar mutation, а shell берёт display name из UserProfile с token claim только как начальным fallback.
- Routes: dashboard, реальная published course map, реальный published lesson, отдельный practice prototype, projects, profile, admin и not-found.
- Student course tree и lesson page читают только published content. Markdown/callout/C#/table blocks получают server-rendered safe HTML, code выводится как text, private image загружается через authenticated API, sandboxed YouTube iframe получает только canonical `youtube-nocookie.com` URL, а C# comparison раскрывается по profile preference.
- Admin surface содержит optimistic course-tree editor: создание sections/modules/lessons, rename курса/sections/modules, reorder и move всех уровней выполняются одной командой; destructive delete намеренно отсутствует без product contract. При 409 локальное дерево сохраняется до явной reload.
- Lesson editor поддерживает title/summary, reorder и восемь block types: Markdown, code, callout, C# comparison, table, image, YouTube и practice. Practice authoring задаёт stdout/hidden Go test kind, starter/solution files и hidden checks; прочитанные secrets остаются write-only и сохраняются через явные sealed flags. Save/preview/publish имеют pending/error/dirty states и optimistic revision recovery.
- Inline practice lazy-загружает отдельную Monaco model на task/path, поддерживает author-defined file tabs, 700 ms serialized autosave с flush перед operation/navigation, stdin для Run, Test, `go/format` и отдельный Solution panel. Run не увеличивает attempts, Test увеличивает aggregate и completion остаётся sticky после последующей ошибки.
- `features/progress` владеет DTO, endpoints, timezone-aware query keys, cache policy и единственным shell-owned heartbeat lifecycle. Dashboard и course map читают единый authenticated projection со статусами lesson/module/section/course, task totals, recommendation, active time, local streak, 42-day calendar и achievements; hidden/idle page не накапливает время, а failed request сохраняет bounded unsent sample.
- Practice Run/Test/Format/Solution и admin publication согласованно инвалидируют progress cache; completion response целиком заменяет overview cache, поэтому dashboard, course map и lesson не расходятся после mutation.
- `features/community` владеет target/admin DTO, endpoint paths, isolated infinite-query keys и mutation
  invalidation. Lesson и каждая interactive task встраивают semantic discussion с loading/empty/error/pending,
  reply и owner-delete states; отдельный `/admin/comments` route даёт hide/restore, delete и reversible author
  restriction без второго client cache.
- `features/projects` владеет catalog/import/detail/file DTO, isolated query keys и mutation invalidation.
  `/projects` даёт authenticated search/filter catalog, current/historical viewer показывает safe README,
  deterministic tree, binary/oversized states, lazy read-only Monaco tabs и exact-snapshot annotations;
  `/admin/projects` импортирует GitHub/ZIP, вручную refresh-ит GitHub и управляет пояснениями.
- Project discussions переиспользуют `features/community` только на stable project identity; student не получает
  import/refresh/annotation actions, а viewer не содержит Run/Test/Format.
- Единый PC Web shell по `DESIGN.md`: ширина viewport минус 64px, минимальная shell width 880px, mobile layout отсутствует.
- Языковой brand layer использует официальный Aqua Go wordmark с отдельным `BACKEND` descriptor; старый самодельный `G>` mark удалён.
- Восемь оптимизированных page-specific gopher poses встроены в masthead, dashboard, course, practice, projects, profile, admin и 404; изображения занимают около 554 KB вместо 2.16 MB, остаются декоративными, а footer содержит Renee French / CC BY 4.0 attribution и explicit unofficial-project notice.
- CSS разделён на tokens, base, shell, primitives и page-level modules без изменения визуальной системы; common styles shared components принадлежат `primitives.css`/scoped component style, а page modules — composition и уникальным surfaces.
- Повторяемый console chrome вынесен в typed `shared/ui` primitives: единые SVG `ForwardCue`/`ChromeIcon`, title plates, signal links, status lights и utility notices. Unicode/font glyphs и дублированная разметка этих контрактов удалены из pages/layout.
- Frontend dependency ownership закреплён ESLint для alias и relative paths: `shared` не зависит от верхних слоёв, features не зависят от pages/layouts, route compositions получают данные через feature APIs и не импортируют transport напрямую; typed named-route catalog остаётся единственным источником внутренних paths/navigation metadata.
- Отдельный stdout prototype остаётся infrastructure diagnostic surface; production lesson flow использует persisted practice feature API. Editable practice и read-only project viewer используют общий platform setup, но разные feature state/models; Monaco вынесен в стабильный `monaco-editor` vendor chunk и освобождает models/workers при teardown.
- Admin status surface показывает реально проверяемые session policy, aggregate API dependencies и Judge0 readiness.
- 96 Vitest tests проверяют auth/route/API contracts, profile/avatar, course tree, lesson+practice authoring,
  autosave/operation semantics, Monaco resource disposal, progress cache/heartbeat lifecycle, community/project
  caches/forms/viewer/admin flows, dashboard activity/achievements, media, shell и shared chrome; 12 изолированных
  Playwright scenarios дополнительно проверяют two-context community moderation и admin ZIP import → catalog →
  README/tree/code/annotation/project-comment journey, axe и reviewed visual baselines вместе с существующими
  Judge0/content/progress/role/keyboard journeys.

### Backend и data

- Go module `platform/backend`: `go 1.26.0`, toolchain `go1.26.5`, `net/http` и `log/slog`.
- `cmd/api` вручную собирает config, `pgxpool`, OIDC verifier, S3 adapter, feature service и HTTP boundary.
- `cmd/migrate` применяет embedded SQL migrations через goose; `sqlc` генерирует `internal/dbsql` из reviewable SQL.
- PostgreSQL хранит `user_profiles`, content assets, дерево `course → section → module → lesson → lesson_version → lesson_block`, versioned practice tasks/files/checks, одну latest `practice_task_states` row на user/task, append-only `lesson_progress` на user/lesson и агрегированную activity row на user/local-date с отдельным heartbeat anchor. Singleton index закрепляет продуктовый инвариант одного курса. Course tree имеет optimistic revision, published lesson/task versions и lesson completion immutable; runtime не имеет DELETE для progress/activity. Keycloak использует отдельную database на том же PostgreSQL service. Bootstrap, migrations, API runtime и Keycloak используют разные роли; `platform_app` не является superuser, не имеет schema DDL и не может подключиться к identity database.
- Student course/lesson, profile/avatar, practice, progress, community и project endpoints защищены bearer JWT;
  admin content/community/project mutations дополнительно требуют роль `admin`.
- `learning` service валидирует working-copy transitions, tree identity/order, typed blocks, media и practice task drafts. PostgreSQL adapter атомарно обновляет tree, заменяет draft blocks/tasks и публикует точные lesson/task versions в явных transactions с row lock и optimistic revision check.
- Database triggers запрещают mutation published lesson/task metadata, files, checks и принадлежащих published version blocks. Публикация v2 сохраняет v1 без изменений; отложенное constraint не допускает committed publishing task version без полного набора files/checks.
- Markdown/table рендерятся Goldmark без raw HTML и проходят server-side allowlist sanitizer; unsafe link schemes отклоняются. Video хранится как allowlisted provider/id, а canonical watch/embed URLs строятся сервером.
- Content images ограничены 5 MiB, допускают только фактически распознанные PNG/JPEG/WebP, сохраняются под opaque S3 key и читаются через authenticated proxy. Неуспешная metadata write запускает bounded object cleanup.
- `practice` service и sqlc repository реализуют current published task lookup, version/file-set validation, one-snapshot Save, hidden-check Test, sanitized result persistence, sticky completion и explicit solution reveal. Student DTO никогда не содержит solution/hidden checks; admin GET возвращает только `solutionConfigured`/`hiddenCheckCount` и sealed preservation flags.
- `progress` service строит ordered course read model и derived statuses без mutable status/achievement columns. Completion transaction блокирует ту же stable lesson row, что и publication, проверяет latest published `lessonVersionId` и все current required tasks, затем один раз добавляет immutable completion. Activity transaction сериализуется на user anchor, credit-ит минимум client delta/server elapsed/60 секунд, а service с injected clock строит calendar, streaks и achievements из lifetime facts.
- `community` service валидирует lesson/task target, Unicode body и opaque cursors. PostgreSQL хранит roots/direct
  replies и member restriction state; create/restrict сериализуются на одной member row, reply блокирует visible
  root, identity защищена trigger, runtime не имеет physical DELETE. Author/admin deletion очищает body, ordinary
  DTO маскирует subject и moderated text, а admin DTO сохраняет hidden body для review.
- `projectlib` владеет metadata/import policy, immutable manifest, catalog cursor/filter и annotations. Bounded ZIP
  parser не пишет на filesystem, NFC-нормализует paths и отклоняет traversal/absolute/backslash/duplicate/special
  modes, decompression bombs и size/count/depth/path limit violations. Viewable files дополнительно проверяются по
  stored SHA-256 при чтении; binary/invalid UTF-8/oversized content не возвращается browser как text.
- Controlled `githubsource` принимает только canonical public `https://github.com/{owner}/{repo}`, разрешает
  default branch до exact commit SHA и скачивает только allowed HTTPS API/codeload redirects под caller context и
  10 MiB limit. PostgreSQL переключает current snapshot атомарно, immutable rows защищены trigger, historical
  snapshot/annotations сохраняются; post-commit repository read failure не маскируется ложным object cleanup.
- Concrete `coderunner` собирает bounded root-only multi-file ZIP, добавляет hidden Go checks только внутри API, сравнивает stdout expected output внутри adapter и форматирует через `go/format`. Polling/in-flight HTTP cancellable, dependency checks имеют deadline, redirect запрещён, output очищается; runtime всегда `2 CPU s / 5 wall s / 256000 KiB / 64 processes / 64 KiB file`, один run и network off.
- Practice admission использует bounded process-local token buckets одновременно для verified JWT `sub` и direct TCP peer, игнорирует spoofable forwarded headers, fail-closed при полном registry и возвращает `429` с `Retry-After`. В текущей single-replica Compose topology peer bucket за frontend proxy является также aggregate ingress guard; shared limiter потребуется только при горизонтальном масштабировании API.
- OIDC boundary фиксирует issuer, audience и RS256; controlled issuer/JWKS contracts проверяют claims mapping, wrong issuer/audience, expiry, missing subject и discovery cancellation. API независимо проверяет realm roles `student`/`admin`.
- Avatar ограничен 2 MiB, допускает PNG/JPEG/WebP, проверяет фактический media type и хранится в private S3-compatible bucket. Metadata меняется атомарным swap/clear в PostgreSQL, а идемпотентный post-commit object cleanup ограничен отдельным deadline и логирует неуспех без ложного rollback уже сохранённого профиля.
- `GET /api/v1/profile` после provisioning остаётся чистым чтением и не создаёт новую PostgreSQL row version.
- Public `GET /health/live`; readiness проверяет PostgreSQL, object storage и зарегистрированный Judge0 worker параллельно под единым deadline. Judge0 health endpoint read-only фильтрует регистрации только по просроченному Resque heartbeat и не пытается сверять PID worker с process table отдельного server container.
- Problem Details, stable content error codes, body limits, strict JSON, request ID, panic recovery, timeouts и graceful shutdown. Optimistic revision проходит через HTTP/service/PostgreSQL как `int32`, поэтому JSON-значение вне диапазона PostgreSQL `INTEGER` отклоняется на decode boundary и не может обернуться при narrowing conversion. Lifecycle tests доказывают drain активного request до отмены base context и forced cancellation после deadline. Единый HTTP boundary пишет один structured record со status/response bytes; 5xx дополнительно содержит route, request ID и исходную cause.

### Containers и DX

- Base Compose graph: business PostgreSQL → role/database bootstrap → migrator → local content seed, параллельно Keycloak/local bootstrap/optional Telegram OIDC provisioning, MinIO bootstrap и Judge0 PostgreSQL+Redis → API server → cgroup-v2 worker, затем platform API → frontend.
- Realm, clients, roles и audience mapper хранятся в Git без credentials; local student/admin создаются идемпотентным env-driven bootstrap.
- PostgreSQL 18.4, Keycloak 26.7.0 и MinIO/mc images закреплены tag + multi-arch digest. Runner image закрепляет upstream Judge0 1.13.1, checksum-verified isolate 2.2.1 и официальный checksum-verified Go 1.26.5; Go 1.13.5 удалён. Compiler использует отдельный finite budget и private copy immutable prebuilt `std` cache; privileged требуется только execution worker.
- Production override публикует только Caddy `80/443`, оставляет остальные services internal-only, требует явные
  secrets/domains, запускает optimized Keycloak с trusted-proxy boundary и exact HTTPS client origins, отключает
  local demo bootstrap и создаёт отдельного MinIO application user с bucket-scoped S3 policy.
- Root Makefile содержит реальные targets для build/test/lint, integration/fuzz/race/E2E, sqlc/migrations,
  production config/smoke, backup/restore и full release rehearsal/check.
- `docker-compose.e2e.yml` и `scripts/e2e-stack.sh` поднимают отдельный project на портах `13100/15200/18082`, создают одноразовые business/Judge0 PostgreSQL и MinIO volumes, сбрасывают content/task/project state и lesson-image/project-snapshot prefixes перед каждым Playwright test и удаляют весь graph после suite; bounded push/PR CI не строит 15-ГБ Judge0 image, а ручной `Release readiness` отделяет observable cold build от Playwright readiness, запускает browser suite без retries на prebuilt graph и затем переиспользует runner для production-like rehearsal.
- Integration tests через Testcontainers проверяют upgrade Stage 2A → current schema, singleton курса, profile/avatar persistence, S3 adapter, tree operations/conflicts, atomic content+task publication, media copy, published immutability, practice/progress/activity/community semantics и реальный PostgreSQL+MinIO project import/exact blob/historical snapshot/annotation/comment path, user isolation, version safety, least privilege и честный rollback refusal.
- Production-like rehearsal поднимает local TLS topology, проверяет health/issuer/origins/закрытый Keycloak admin и
  production MinIO contract, создаёт encrypted backup обеих databases и bucket, удаляет все volumes,
  восстанавливает data, повторно применяет migrations и повторяет smoke.

## Честные ограничения

- Реального наполнения курса пока нет: существует только одна заменяемая demo lesson fixture с двумя минимальными practice tasks.
- Content image metadata/object lifecycle на Stage 2 append-only: неиспользованный admin upload не удаляется автоматически. Перед массовым production authoring нужен отдельный retention/GC contract, который никогда не удаляет assets опубликованных versions.
- Caller cancellation прекращает ожидание platform API, но уже принятую Judge0 submission завершает sandbox wall limit, поскольку Judge0 CE не удаляет queued/running job. Диагностический stdout spike пока сохранён рядом с product task endpoints.
- Текущие practice tasks используют только standard library: arbitrary network и `go get` выключены; configurable external-package allowlist ещё не введён.
- Judge0 CE 1.13.1 использует общий cgroup для compile и run, поэтому его `memory` peak включает compiler stage и не публикуется в spike API; hard runtime memory limit доказан отдельным OOM behavior test.
- Normal CI/E2E не обращается к публичному GitHub: protocol/SSRF/redirect/exact-SHA behavior доказан controlled
  adapter tests, а full browser journey использует admin ZIP import.
- Live production deploy и внешний постоянно работающий uptime monitor не выполнялись; repository rehearsal и
  smoke доказывают release contract, а не состояние конкретного VPS.
- Внешний Telegram consent/token exchange не выполнен без реальных BotFather credentials и публичного callback;
  repository evidence покрывает Keycloak provider/mapper/login page и fail-closed production configuration.
- Realm export намеренно остаётся local; production one-shot provisioning заменяет client redirect URI/web origin
  exact HTTPS frontend origin и проверяет отсутствие localhost.
- Production provider выбран: pinned self-hosted MinIO на том же single VPS. Это экономично для ожидаемого объёма,
  но не даёт HA и имеет общий failure domain с PostgreSQL; зашифрованная DR-копия обязана храниться off-host.
- Capacity monitoring и запас места обязательны: backup временно требует место для двух database dumps, полного
  bucket mirror и encrypted artifact.

## Фактические host ports

| Service | Host |
| --- | --- |
| Frontend | `http://localhost:3100` |
| API health/debug | `http://127.0.0.1:5200/health/ready` |
| Keycloak / realm issuer | `http://keycloak.localhost:18081/realms/platform` |
| PostgreSQL | internal only: `platform-postgres:5432` |
| MinIO API | internal only: `platform-minio:9000` |
| Judge0 API | internal only: `platform-judge0-server:2358` |

Эти host ports являются фиксированным local contract. Неподдерживаемые `FRONTEND_PORT`/`KEYCLOAK_PORT` overrides удалены, чтобы issuer и Keycloak realm redirect URI не расходились с реально слушающими портами.

Playwright не использует эти developer ports: disposable E2E project публикует frontend `13100`, API `15200` и Keycloak `18082`, после чего удаляет свои containers, network и volumes.

## Проверенный baseline

```text
go tool sqlc generate + clean generated diff
go test -coverprofile=coverage.out ./...
go test -tags=integration ./...
make test-fuzz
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
npm audit --audit-level=high
docker compose config
docker compose -f docker-compose.yml -f docker-compose.e2e.yml config
docker compose -f docker-compose.yml -f docker-compose.production.yml config
PRODUCTION_ENV_FILE=.env.production.example ./scripts/validate-production-config.sh
make release-rehearsal
docker compose up --build -d --wait
```

Desktop visual baselines находятся в `frontend/e2e/__screenshots__/{darwin,linux}/desktop-chromium/`. Monaco glyph layers исключены только из screenshot comparison; editor behavior и Run/Test остаются частью acceptance journey. Disposable E2E graph после штатного Playwright завершения удаляется вместе со своими volumes; one-shot bootstrap/migrator/content-seed containers должны завершаться с code 0.

## Следующая граница

Engineering MVP завершён. Дальше — решение владельца: наполнить курс реальными материалами и выполнить live
deploy по [`OPERATIONS.md`](./OPERATIONS.md), либо отдельно определить post-MVP scope. Ни одно из этих действий не
выполняется автоматически.

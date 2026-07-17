# Go Learning Platform — MVP

> **Engineering scope MVP и Stage 6 Production readiness завершены.** Production-like release, TLS topology,
> exact Keycloak origins и encrypted PostgreSQL + MinIO backup/restore проверены. Live deploy и наполнение курса
> остаются отдельными операционными действиями. Детальная матрица находится в [`STATUS.md`](./STATUS.md).

## 1. Цель MVP

Доказать полный учебный цикл для небольшой закрытой группы:

```text
администратор публикует урок и задание
→ новый пользователь входит через Telegram
→ изучает урок
→ пишет и запускает небольшой Go-код
→ проходит проверку
→ завершает урок
→ видит прогресс
→ обсуждает урок
→ изучает эталонный проект
```

MVP создаёт платформу и инструменты наполнения. Полный Go-курс, полноценный набор задач и финальное испытание не входят в эту поставку.

## 2. Обязательный scope

### 2.1 Auth и профили

- Keycloak поднимается вместе с проектом.
- Регистрация по email/password выключена; самостоятельный первый вход выполняется через Telegram OIDC без email/phone.
- Первый Telegram login создаёт только Keycloak `student`, а первый валидный API-запрос — отдельного `PlatformUser` в business PostgreSQL.
- Парольные local/admin accounts сохраняются для разработки и администрирования.
- Роли `student` и `admin`.
- Все application routes закрыты авторизацией.
- Пользователь редактирует отображаемое имя, аватар и настройку C#-блоков.
- Admin видит список пользователей, их прогресс и последнее решение.

### 2.2 Курс и уроки

- Один курс.
- Иерархия course/section/module/lesson.
- Свободное открытие любого опубликованного урока.
- Рекомендуемый следующий урок.
- Блоки Markdown, code, callout, table, image, video, C# comparison и practice.
- Inline practice между блоками теории.
- Статусы Draft, Preview, Published.
- Публикация versioned lesson.
- Progress не сбрасывается после новой версии.

### 2.3 Admin content editor

- Дерево курса.
- Создание, редактирование и перемещение разделов, модулей и уроков; публикация versioned lesson content.
- Markdown editor с preview.
- Создание типизированных блоков.
- Создание задания, starter files, проверки и готового решения.
- Прикрепление безопасной YouTube-ссылки.
- Preview до публикации.

Сложный WYSIWYG не нужен.

### 2.4 Практика и Runner

MVP обязан поддерживать минимум:

- небольшую Go-программу с проверкой stdout;
- функцию со скрытыми тестами;
- выбор ответа или предсказание результата;
- показ готового решения;
- Monaco Editor;
- один или несколько заранее заданных файлов;
- Run, Test и Format;
- stdin, stdout, stderr и compile errors;
- timeout и resource limits;
- debounce autosave;
- сохранение последнего кода;
- счётчик попыток;
- `solutionViewed`;
- повторный запуск после completion.

Все published tasks урока обязательны. Просмотр решения не мешает completion.

### 2.5 Progress

- Lesson/task statuses.
- Completion action после обязательных задач.
- Общий процент курса.
- Прогресс разделов и модулей.
- Завершённые уроки и задания.
- Самостоятельно / после просмотра решения.
- Attempts.
- Active learning time.
- Streak.
- Last activity.
- Activity calendar.
- Небольшой набор milestone achievements.
- Recommended next lesson.

### 2.6 Comments

- Комментарии под lesson, task и project.
- Ответы на комментарии.
- Видимость всем авторизованным пользователям.
- Admin hide/delete.
- Admin comment write restriction для профиля.
- Pagination.

Нет реакций и уведомлений.

### 2.7 Project Library

- Отдельный каталог.
- Импорт публичного GitHub repository.
- Загрузка ZIP.
- Immutable snapshot.
- Manual refresh GitHub snapshot.
- README.
- File tree.
- Read-only code tabs с syntax highlighting.
- Project/file/line annotations.
- Search and filters.
- Source URL и commit SHA.

Проекты не исполняются.

### 2.8 Search

- Поиск по урокам.
- Поиск по проектам.
- Фильтры проектов по сложности, теме, технологии и практике.

### 2.9 Visual system

- Точные tokens, typography, geometry и component treatments из [`DESIGN.md`](./DESIGN.md).
- Periwinkle metallic canvas, chrome-indigo bevels и carbon command layer.
- Nav-gold, amber и signal-orange используются только в их зафиксированных ролях wayfinding/action.
- Sharp/chamfered plates, hard highlights и hard bottom shadows вместо blurred elevation.
- Dense modular desktop canvas и dual navigation hierarchy.
- Product-specific wordmarks/assets вместо Nintendo/Mario/ESRB trademarks.
- Monaco визуально интегрирован как inset/command module.
- PC Web с wide console chassis — единственный поддерживаемый layout; на viewport от 960px shell занимает ширину окна минус 64px, а рабочая область использует свободную ширину.
- Минимальная shell width — 880px, рекомендуемое окно — от 1024px.
- На более узком viewport композиция не перестраивается: используется горизонтальный scroll, без mobile navigation disclosure и stacked rail.
- Один theme без dark/light switch.
- Keyboard navigation, visible focus, semantic states и базовое WCAG 2.2 AA на поддерживаемом PC viewport.

### 2.10 Infrastructure

- Docker Compose поднимает frontend, API, migrator, PostgreSQL, Keycloak, MinIO и Judge0.
- API и migrator написаны на Go 1.26.x; в runtime нет .NET-компонентов.
- PostgreSQL доступ идёт через `pgx/v5` и generated `sqlc` queries; schema изменяется SQL-миграциями `goose`.
- Production override для VPS.
- Healthchecks.
- Keycloak realm export.
- `.env.example` без секретов.
- Structured logs.
- Database migrations.
- Database backup procedure.
- CI gates из `ARCHITECTURE.md`.

## 3. Не входит в MVP

- Наполнение полного курса.
- Миграция всех текущих Go/C# материалов.
- Регистрация по email/password и recovery UI платформы.
- Восстановление пароля силами platform UI сверх Keycloak flow.
- Платежи, тарифы и paywall.
- Публичный landing и SEO pages.
- Альтернативная theme и theme switch.
- Favorites и личные заметки.
- Notifications любого вида.
- Likes/reactions.
- AI mentor.
- Certificates.
- Final exam/final project.
- Optional/bonus tasks.
- User-created files в editor.
- Shell terminal.
- Arbitrary `go get` и internet access.
- Docker/database/background server внутри задания.
- Большие многофайловые приложения.
- Запуск imported projects.
- Shared/collaborative editor.
- Mobile application, PWA и offline-first.
- `gopls` LSP integration.
- RabbitMQ, business Redis, Outbox/Inbox.
- Prometheus/Grafana/Loki/Tempo как обязательные сервисы.

## 4. Технические demo fixtures

Для проверки MVP допускается создать только минимальный демонстрационный контент:

- один раздел;
- один модуль;
- один урок из нескольких блоков;
- одно stdout-задание;
- одно hidden-tests задание;
- один комментарий с ответом;
- один небольшой импортированный проект.

Fixture не считается реальным наполнением курса и должен легко заменяться через admin UI.
Demo content загружается отдельным local seed/test fixture после migrations и не является частью schema migration или production bootstrap.

## 5. Этапы реализации

### Этап 0. Foundation

- Git repository и monorepo layout.
- Go module и backend scaffold с `cmd/api`, `cmd/migrate` и feature packages в `internal`.
- Vue/TypeScript frontend scaffold.
- Root Makefile.
- Local Compose.
- PostgreSQL, Keycloak, MinIO.
- SQL schema, `sqlc` generation и `goose` migrator.
- CI skeleton.
- Health endpoints.

**Статус: Complete.** Реализованы Git/monorepo layout, Go/Vue scaffold, feature package boundaries, root Makefile, PostgreSQL, embedded goose migrator, generated sqlc layer, Keycloak realm/clients/roles, MinIO private bucket, dependency-aware Compose graph, production override, CI gates и dependency-backed healthchecks.

### Этап 1. Identity и shell

- Realm, clients, roles.
- Login/logout.
- Auth guards.
- UserProfile.
- Student/admin layouts.
- Nintendo 2001 chrome design tokens и базовые beveled components.

**Статус: Complete.** Browser выполняет Authorization Code + PKCE S256, держит tokens только в памяти, обновляет
5-минутный access token внутри 30-дневной rotating refresh session; API независимо валидирует JWT и роли.
Login/logout/refresh, student/admin guards, persisted UserProfile, private avatar, wide PC shell, tokens и beveled
components проверены unit/integration/E2E tests.

### Этап 2A. Content spine

- Контракт mutable working copy и immutable published versions.
- Course → section → module → lesson → lesson version → lesson block schema.
- Блоки Markdown, code, callout и C# comparison.
- Один заменяемый demo lesson из отдельного seed/test fixture.
- Student course API и реальная страница последней опубликованной версии урока.
- Минимальный admin flow: edit draft → preview → publish.
- Доказательства, что v2 не изменяет v1, а student не видит draft/preview.

В Stage 2A не входят drag-and-drop, сложное перемещение дерева, полноценный Markdown authoring UX, изображения, YouTube, practice blocks и визуально богатый admin editor.

**Статус: Complete.** Schema/migration/sqlc, Go service/repository/HTTP boundary, отдельная idempotent demo fixture, real student course/lesson и minimal admin editor реализованы. Unit/HTTP/PostgreSQL/component/Playwright tests доказывают transition contract, optimistic conflict, atomic replacement, v1 immutability after v2, draft invisibility, C# preference, accessibility и visual baselines.

### Judge0 risk spike после Stage 2A

После закрытия Stage 2A выполняется ограниченный технический spike: одна stdout-задача проходит через backend `coderunner` adapter к internal-only Judge0. Spike не сохраняет progress, не вводит hidden tests, autosave, solution flow или полноценный task editor и не означает завершение Stage 3.

**Статус: Complete.** Consumer-owned `practice.Runner`, concrete Judge0 adapter, bounded polling/cancellation/output mapping, internal-only Compose topology и один реальный PKCE → API → isolated Judge0 stdout smoke проверены. Следующий Stage 3A отдельно заменил bundled toolchain и доказал security/resource boundary.

### Этап 2B. Content platform completion

- Course hierarchy.
- Block model.
- Draft/Preview/Published.
- Lesson versions.
- Полный admin editor и операции дерева.
- YouTube block.
- Image и остальные MVP block types.
- Markdown authoring UX.

**Статус: Complete.** Atomic optimistic tree command создаёт sections/modules/lessons, переименовывает course/sections/modules и переставляет/перемещает все уровни без неоговорённого destructive delete; lesson metadata редактируется в working copy. Lesson editor поддерживает reorder и типы Markdown, code, callout, C# comparison, table, private image и allowlisted YouTube; server preview, immutable publication, authenticated image proxy и CSP проверены unit/HTTP/PostgreSQL/component/Playwright tests. Practice block остаётся Stage 3.

### Этап 3. Practice

- Practice model and versions.
- Monaco integration.
- Judge0 adapter.
- Run/Test/Format.
- Hidden tests.
- Autosave and last result.
- Solution display.
- Security limits and rate limiting.

**Stage 3A — Runner hardening: Complete.** Официальный Go `1.26.5` закреплён checksum и проверяется readiness/runtime test. Platform adapter фиксирует CPU/wall/memory/process/file/source/output limits и network off; compiler имеет отдельный host-controlled budget. Bounded user/direct-peer rate limits, cancellation propagation, safe errors и disposable Compose matrix проверяют toolchain, network/secret/host isolation, CPU, wall, memory, process, file, output, source и `429 Retry-After`.

**Stage 3B — Practice model: Complete.** Practice task и его files/checks публикуются immutable versions вместе с lesson; student получает только starter/latest files и безопасное состояние. Autosave хранит один последний snapshot, Run не увеличивает attempts, Test использует server-only stdout/Go hidden checks, увеличивает aggregate attempts и делает completion sticky. Format использует `go/format`, solution открывается явно и сохраняет `solutionViewed`; unrevealed solution и hidden source отсутствуют в browser payload. Unit/HTTP/PostgreSQL/component/disposable Playwright evidence проверяет version conflict, file-set boundary, hidden-data non-leakage, reload persistence и реальный Judge0 flow.

**Статус Stage 3: Complete.** Stage 4 также завершён: exact lesson-version completion, lesson/course aggregation, dashboard/course map, active time, local streak, 42-day calendar и milestone achievements работают.

### Этап 4. Progress

- Task and lesson completion.
- Version-safe progress.
- Active time and streak.
- Dashboard metrics.
- Achievements.
- Recommended next lesson.

**Статус: Complete.** Task/lesson completion, version-safe append-only progress, dashboard/course map, recommended next lesson, server-capped active time, local streak, 42-day activity calendar и четыре milestone achievements закрыты unit/HTTP/PostgreSQL/Vue/Playwright evidence.

### Этап 5. Community и projects

- Comments/replies/moderation.
- GitHub/ZIP import.
- Snapshot viewer.
- Annotations.
- Search and filters.

**Stage 5A scope:** lesson/task comments, one-level replies, author soft-delete, root/admin keyset pagination,
admin hide/delete и reversible per-user write restriction. Project comments были отнесены к Stage 5B и включены
только после появления валидируемой project identity. Реакции, notifications, edit и private discussions не
добавляются.

**Stage 5A status: Complete.** Domain/HTTP/PostgreSQL/Vue evidence и disposable two-context Playwright journey
закрывают comments/replies, privacy, ownership, tombstones, moderation, restriction и visual/axe acceptance.

**Stage 5B status: Complete.** Controlled GitHub protocol tests, ZIP regression corpus/native fuzzing,
HTTP/PostgreSQL/MinIO integration, Vue/TanStack tests и disposable PKCE Playwright ZIP import → catalog →
README/tree/code/annotation/project-comment journey закрывают Project Library scope. Public GitHub не вызывается
normal E2E; exact SHA/redirect/download contract проверяется controlled adapter suite.

### Этап 6. Production readiness

- Production Compose override.
- Reverse proxy/TLS documentation.
- Backups.
- External health probe.
- Full CI and E2E smoke.
- Security regression tests.
- Resource-limit verification for Runner.

**Статус: Complete.** Production override публикует только Caddy `80/443`, автоматически обслуживает TLS,
оставляет frontend/API/Keycloak/PostgreSQL/MinIO/Judge0 internal-only и доверяет proxy headers только Caddy.
One-shot provisioning заменяет local Keycloak origins точным HTTPS origin. Production использует self-hosted
private MinIO на том же VPS с отдельным least-privilege application user. External smoke проверяет health/TLS,
issuer/origins, закрытый Keycloak admin и MinIO contract; encrypted backup/restore обеих databases и bucket
проходит после полного удаления volumes и повторного migration upgrade. Full race/security/E2E/visual/rehearsal
gates включены в release contract. Live deploy не является частью этого репозиторного доказательства.

## 6. Acceptance scenarios

MVP готов, когда подтверждены все сценарии:

1. Новый пользователь входит через Telegram, получает только `student`, создаётся в `platform_users` при первом API-запросе и не видит admin routes.
2. Неавторизованный запрос к application route получает redirect/401 и не видит контент.
3. Admin создаёт draft lesson, preview, публикует его и видит новую version.
4. Student открывает любой published lesson независимо от предыдущего progress.
5. C# block свёрнут или раскрыт согласно profile preference.
6. Student вводит Go-код, перезагружает страницу и видит последний autosaved вариант.
7. Run возвращает stdout/stderr/compile error, а infinite loop завершается timeout.
8. Hidden tests не присутствуют в browser network payload.
9. Student открывает solution, выполняет task, а dashboard отмечает completion after solution.
10. После completion код можно изменить и снова запустить без потери статуса.
11. Lesson становится Completed только после обязательных tasks и явного completion action.
12. Новая lesson version не сбрасывает ранее сохранённый progress.
13. Видимая используемая страница увеличивает active time; hidden/idle page не увеличивает его, а dashboard
    показывает локальный 42-дневный calendar, current streak и milestone achievements.
14. Пользователь пишет комментарий и ответ; другой пользователь их видит.
15. Admin скрывает комментарий и запрещает пользователю новые комментарии.
16. Admin импортирует GitHub project и ZIP; project viewer показывает дерево, README и annotations.
17. Refresh GitHub project создаёт новый snapshot и не меняет старый задним числом.
18. Imported project невозможно запустить.
19. `docker compose up` поднимает healthy stack с чистого окружения по документированной инструкции.
20. CI выполняет build, lint/format и тесты backend/frontend.
21. Основные shell, lesson, practice, dashboard и admin screens проходят visual regression против `DESIGN.md` на поддерживаемом desktop viewport.
22. Backend проходит `gofmt`, unit/HTTP/integration tests, race tests, `go vet`, `staticcheck` и `govulncheck`; generated `sqlc` code соответствует SQL sources.

## 7. Definition of Done для каждой фичи

Фича считается завершённой, когда:

- выполнены acceptance criteria;
- есть тесты пропорционально риску;
- авторизация и ownership проверены;
- ошибки имеют понятное пользовательское состояние;
- UI проверен на поддерживаемом PC Web viewport;
- нет утечки hidden data или secrets;
- обновлены `PRODUCT.md`, `ARCHITECTURE.md`, `MVP.md` или `AGENTS.md`, если решение изменилось;
- Docker/health smoke выполнен для инфраструктурных изменений.

## 8. Решения после MVP

Отдельного решения потребуют:

- email/password registration lifecycle и дополнительные identity providers;
- монетизация;
- формат контрольных точек;
- финал курса;
- `gopls`;
- дополнительные video providers;
- расширение allowlist внешних Go packages;
- выделение Runner на отдельный host;
- публичные страницы.

Они не должны незаметно попадать в MVP под видом технического рефакторинга.

# Go Learning Platform — Testability Contract

> Этот документ — подробный source of truth по тестируемости, автоматизированным проверкам и доказательствам корректности. Продуктовые инварианты задаёт [`PRODUCT.md`](./PRODUCT.md), технические границы — [`ARCHITECTURE.md`](./ARCHITECTURE.md), обязательные сквозные сценарии — [`MVP.md`](./MVP.md), фактическую готовность — [`STATUS.md`](./STATUS.md).

## 1. Обязательный порядок работы

Любая задача, которая создаёт, изменяет, ревьюит, отлаживает или удаляет тесты, test fixtures, test doubles, coverage, test infrastructure либо CI test gates, выполняется с глобальным skill `$test-go-vue` из `/Users/alxshmrv/.codex/skills/test-go-vue/SKILL.md`.

Перед изменением тестов:

1. Полностью прочитать этот документ и относящиеся к фиче product/architecture/MVP rules.
2. Проверить фактический этап и уже реализованный срез по `STATUS.md`.
3. Проследить реальный production path от входа до observable result.
4. Зафиксировать риск, контракт и самый дешёвый надёжный уровень проверки.
5. Для исправления бага сначала получить regression test или другой воспроизводимый guard, который падает из-за исходного механизма.
6. После изменения начать с targeted checks и расширить проверки пропорционально blast radius.
7. Сообщить, что именно доказано, какие проверки запущены и что осталось непроверенным.

Если `$test-go-vue` недоступен, это нужно явно отметить; данный документ остаётся обязательным fallback и не может быть пропущен.

## 2. Цели тестирования

Тестовая система должна:

- защищать продуктовые инварианты и security boundaries;
- быстро сообщать разработчику точную причину регрессии;
- доказывать HTTP, persistence, browser и external-adapter contracts;
- позволять безопасно рефакторить реализацию без переписывания тестов, если поведение не изменилось;
- воспроизводить баги детерминированно;
- проверять failure paths, cancellation и cleanup, а не только happy path;
- служить исполняемой документацией значимых контрактов;
- оставаться достаточно быстрой и изолированной для локальной работы и CI.

Тестовая система не должна:

- оптимизироваться ради произвольного процента coverage;
- повторять реализацию внутри моков;
- проверять внутренности сторонних библиотек и сервисов;
- скрывать flakiness retries, sleeps или ослабленными assertions;
- подменять PostgreSQL несовместимой in-memory database;
- превращать каждый unit test в full-stack E2E;
- создавать product behavior, которого ещё нет в текущем stage.

## 3. Базовый принцип выбора теста

Проверять observable contract на самом низком уровне, который надёжно ловит соответствующий класс ошибок.

| Контракт или риск | Основной уровень | Дополнительная проверка |
| --- | --- | --- |
| Чистое преобразование или доменное правило | focused unit test | table cases для общей формы входов |
| Несколько входов с одним поведением | table-driven unit test | named subtests |
| HTTP decode, routing, middleware, status, headers, JSON | `httptest` с реальным mux | running `httptest.Server` для transport behavior |
| JWT roles, ownership, policy | HTTP/authorization contract test | E2E только для критического browser flow |
| SQL, constraints, transactions, migrations | PostgreSQL integration test | concurrency/upgrade scenario по риску |
| S3 behavior | MinIO integration test | failure mapping через narrow fake/client server |
| OIDC/JWKS или Judge0 HTTP protocol | local contract server | небольшой full-stack smoke |
| Parser, archive, URL normalizer, sanitizer | boundary unit tests + native fuzzing | security regression corpus |
| Goroutines, timers, cancellation, shutdown | deterministic lifecycle test | `-race`, при необходимости `testing/synctest` |
| Vue component/composable behavior | Vitest + Vue Test Utils | MSW для network scenarios |
| Server-state cache/invalidation | composable/component integration | один E2E journey для критической мутации |
| Критический пользовательский маршрут | Playwright | API/domain tests под каждым инвариантом |
| Геометрия и визуальная система | Playwright screenshot | ручная desktop-проверка против `DESIGN.md` |
| Accessibility | semantic component assertions + axe | ручная keyboard/screen-reader проверка |
| Производительность | benchmark/profile | статистическое сравнение, не unit timeout |

Количество уровней определяется риском. Простая pure-функция не требует E2E. Публикация versioned lesson, Runner и ZIP import требуют нескольких независимых доказательств.

### Подход к разработке тестов

- Для новой рискованной фичи использовать outside-in: сначала зафиксировать acceptance/HTTP contract, затем вывести из него domain, adapter и component tests.
- Для бага использовать regression-first: воспроизвести исходный механизм самым узким устойчивым тестом, затем исправить причину и расширить suite только при обнаружении второй независимой дыры.
- Перед рефакторингом с недостаточным покрытием добавить characterization tests текущего обязательного поведения; не закреплять случайные implementation details как контракт.
- TDD не является ритуальным требованием для каждой строки. Тест до реализации обязателен там, где он уточняет контракт, снижает риск или воспроизводит дефект; простое wiring допустимо проверить сразу после реализации.
- Один acceptance scenario не заменяет нижележащие failure/security cases, а множество unit tests не доказывает правильную сборку full-stack flow.
- Тест не должен молча принимать продуктовое решение. Если transitions, visibility, error semantics или backward compatibility не определены, сначала явно зафиксировать решение в соответствующем source-of-truth документе, затем кодировать его в permanent test.

## 4. Классы риска

### Critical

К critical относятся:

- authentication, roles, ownership и закрытость application content;
- утечка hidden tests, unrevealed solution, secrets или private objects;
- запуск недоверенного кода, Runner limits и network isolation;
- ZIP/GitHub import, path traversal и decompression limits;
- migrations, способные потерять или необратимо исказить данные;
- immutable published versions и version-safe progress;
- completion после просмотра solution и сохранение completion после повторного запуска;
- admin moderation и write restrictions.

Минимум: focused/domain tests, boundary/HTTP tests, real integration там, где участвуют данные или external adapter, негативные security cases и соответствующий acceptance/E2E scenario.

### High

К high относятся persistence обычных пользовательских данных, avatar lifecycle, autosave, attempts aggregation, Query cache invalidation, cancellation, retries, resource cleanup и graceful shutdown.

Минимум: focused test соответствующего контракта плюс integration либо component test на реальной границе зависимости. Сквозной тест добавляется, если сбой делает основной flow неработоспособным.

### Medium

К medium относятся обычные формы, validation, navigation, empty/loading/error states, read models и non-destructive admin actions.

Минимум: unit/component/HTTP contract test. E2E добавляется только для representative journey.

### Low

К low относятся статическая copy, простые presentation wrappers и очевидное декларативное связывание без ветвлений.

Достаточны type-check/build, существующая visual regression или отсутствие отдельного теста с явным обоснованием.

## 5. Что означает testable production code

### Backend

- Передавать зависимости явно конструкторами; не использовать service locator и mutable globals.
- Объявлять маленький интерфейс у потребителя только при реальной сменяемости или test seam.
- Принимать `context.Context` первым аргументом I/O operations и уважать cancellation.
- Отделять HTTP decoding/mapping от бизнес-правил.
- Хранить SQL в reviewable `.sql`; не прятать transaction boundary внутри generic repository.
- Возвращать типизированные или sentinel errors, совместимые с `errors.Is/As`.
- Инъецировать clock, ID source или scheduler только там, где nondeterminism мешает значимому тесту; не абстрагировать стандартную библиотеку заранее.
- Давать каждой goroutine владельца, условие остановки и наблюдаемую обработку ошибки.
- Изолировать OIDC, S3 и Judge0 в concrete adapters за узким продуктовым контрактом.

### Frontend

- Отделять API client и DTO mapping от Vue components.
- Хранить server state только в TanStack Query и создавать `QueryClient` через явную composition boundary.
- Не читать Keycloak, browser globals или singleton cache напрямую из глубины feature components, если можно передать adapter/composable.
- Делать loading, empty, error, disabled и success states наблюдаемыми в DOM.
- Сохранять draft/dirty state отдельно от refetched server state, чтобы background refresh не затирал пользовательский ввод.
- Выносить сложные pure transformations из component methods в обычные TypeScript functions.
- Оборачивать Monaco lifecycle в узкий adapter/component boundary; освобождение editor, models и workers должно быть наблюдаемым.
- Использовать semantic HTML и accessible names: это одновременно улучшает продукт и создаёт устойчивый test contract.
- Поддерживать dependency ownership из `ARCHITECTURE.md`: ESLint запрещает imports верхних слоёв из `shared`, зависимости features от pages/layouts и прямой доступ production pages/layouts к низкоуровневому API client; route catalog и shared primitive contracts защищаются focused tests.
- Общие chrome primitives должны иметь typed props/variants и focused component test на semantic output; страницы проверяют использование контракта, а не копируют его реализацию в каждом suite.

## 6. Правила Go tests

### 6.1 Базовый toolkit

- По умолчанию использовать стандартный пакет `testing`.
- Не добавлять Testify или другой assertion framework только ради сокращения нескольких строк.
- Использовать Testcontainers for Go для PostgreSQL/MinIO и других faithful disposable dependencies.
- Располагать тесты рядом с кодом в `*_test.go`; не создавать зеркальное дерево test projects.
- Общие helpers помещать в `internal/testsupport` только после реального повторного использования несколькими packages.

### 6.2 Naming и структура

- Называть тест по контракту и исходу: `TestServicePublishCreatesImmutableVersion`, а не `TestPublishMethod`.
- Использовать короткие stable subtest names, описывающие случай: `missing_role`, `oversized_body`, `already_completed`.
- Разделять setup, action и assertions визуально, но не вводить обязательный ceremony-комментарий Arrange/Act/Assert.
- В failure message показывать вход, фактический результат и ожидание.
- Вызывать `t.Helper()` внутри assertions/builders.
- Владение ресурсом оформлять через `t.Cleanup()`.
- Использовать `t.TempDir()`, `t.Setenv()` и `t.Context()` вместо общих временных путей, process-wide mutation и независимого background context.

### 6.3 Table-driven tests

Использовать таблицу, только когда cases имеют одинаковые setup/action/assertion shape. Не превращать отдельный regression scenario в таблицу из одной строки и не строить универсальную структуру с десятками optional callbacks.

Для каждого case явно фиксировать только значимые различия. Не копировать production algorithm в expected-value generator.

### 6.4 Errors

- Проверять semantic category через `errors.Is/As`.
- Сравнивать точный текст только когда он является документированным пользовательским или protocol contract.
- Проверять сохранение cause после `%w`.
- На HTTP boundary отдельно проверять mapping domain/adaptor errors в Problem Details.
- Не разрешать test doubles возвращать ошибки, невозможные для реального контракта, если это не robustness test.

### 6.5 Test doubles

- Dummy использовать для обязательного, но не участвующего параметра.
- Stub использовать для управляемого результата зависимости.
- Fake использовать для простой stateful dependency, когда не важны реальные transaction/driver semantics.
- Spy/mock использовать, только если сам вызов или отсутствие вызова является контрактом: например, hidden tests не отправлены в response или object delete не выполняется до успешной замены metadata.
- Не проверять полный порядок внутренних вызовов, если пользовательский результат от него не зависит.
- Не мокать generated `sqlc` queries для доказательства корректности SQL.
- Не считать in-memory repository заменой PostgreSQL integration test.

### 6.6 HTTP contracts

Router tests должны по возможности собирать настоящий `http.ServeMux` и production middleware chain с управляемыми feature dependencies.

Для каждого изменённого endpoint оценивать:

- success status, `Content-Type`, schema и required headers;
- malformed JSON;
- unknown fields и trailing JSON при strict decoding;
- empty и oversized body;
- missing, malformed, expired и неверно подписанный bearer token;
- недостаточную role и чужой resource ownership;
- validation, not found, conflict и internal errors;
- RFC 9457 Problem Details fields;
- request ID propagation;
- cancellation/deadline, если downstream выполняет I/O;
- отсутствие sensitive/internal details в response.

`httptest.NewRequest`/`NewRecorder` достаточно для handler/middleware contract. `httptest.Server` использовать для redirects, TLS, client behavior, streaming или реального transport round trip.

### 6.7 Identity contract

OIDC/JWT tests не должны зависеть от публичного Keycloak или внешней сети. Локальный issuer/JWKS server должен позволять проверить:

- exact issuer и audience;
- только разрешённый signing algorithm;
- expiry/not-before;
- отсутствие требуемой role;
- malformed claims;
- key rotation/cache refresh;
- cancellation и unavailable issuer;
- неизменяемый `sub` как identity key.

Telegram OIDC не вызывается из normal CI/E2E. Контракт проверяется на трёх границах:

- provisioning script: credentials pair/required mode, OIDC endpoints/scopes, disabled UserInfo, PKCE S256 и hardcoded `student` mapper;
- real local Keycloak: provider representation, email-free user profile и broker button на login page;
- PostgreSQL/HTTP: первый authenticated request создаёт `platform_users`, повторный не дублирует row, а failure останавливает handler.

Полный внешний Telegram authorization требует реальных BotFather credentials и выполняется вручную как release
acceptance в целевом окружении; секреты и публичный Telegram endpoint не используются в repository tests.

Полный PKCE flow остаётся в Playwright/Compose, поскольку browser redirects и realm configuration являются отдельным сквозным контрактом.

### 6.8 PostgreSQL, sqlc и migrations

- Использовать настоящий PostgreSQL той же supported major line, что local/production environment.
- Применять реальные embedded goose migrations.
- Изолировать test data уникальными IDs/namespaces, rollback transaction или fresh database; выбранный способ должен поддерживать parallel execution.
- Проверять database constraints и concurrent behavior, а не только happy-path repository call.
- Проверять UTC и round-trip типов, nullable values, ordering и pagination boundaries.
- Проверять transaction atomicity: partial failure не оставляет половину use case.
- После появления второй migration проверять both clean install и upgrade с предыдущей schema version.
- Down migration проверять только когда rollback объявлен безопасным; destructive rollback может быть осознанно запрещён и документирован.
- После изменения schema/query выполнять `go tool sqlc generate` и проверять clean diff generated code.
- Никогда не редактировать `internal/dbsql` вручную.

### 6.9 S3/MinIO

Integration tests должны покрывать put/get/delete, not found, content type, size metadata, opaque keys и private access assumptions. Use case tests отдельно проверяют согласованность PostgreSQL metadata и object lifecycle при частичных отказах.

MinIO integration test доказывает общий adapter contract. Выбранный production MinIO дополнительно проходит
production-credential smoke; при будущей смене provider его особенности потребуют отдельного contract smoke.

### 6.10 Concurrency, timers и lifecycle

- Не использовать `time.Sleep` как синхронизацию.
- Наблюдать конкретное событие через channel, state transition, bounded polling или fake clock.
- Для совместимого concurrent code в Go 1.26 использовать `testing/synctest`, если bubble не взаимодействует с network/external process.
- Проверять cancellation, blocked producer/consumer, first-error propagation, repeated start/stop и cleanup.
- `t.Parallel()` включать только после доказанной изоляции env, ports, globals, filesystem и database rows.
- `go test -race ./...` обязателен, но не заменяет assertions: race detector видит только исполненные paths.
- Goroutine leak checker добавлять только пакетам, реально владеющим долгоживущими goroutines, с учётом известных runtime/library goroutines.

### 6.11 Fuzzing

Fuzz target строится вокруг устойчивого свойства:

- не паниковать на произвольном входе;
- parse/format/parse стабилен;
- encode/decode сохраняет значение;
- rejected archive path никогда не выходит из root;
- archive/file/output limits никогда не превышаются;
- sanitizer не возвращает запрещённые control sequences или hidden data;
- валидные seed cases остаются валидными.

Target должен быть быстрым, deterministic, bounded по памяти/времени и не обращаться в network. Значимые boundary seeds добавляются явно. Найденный reproducer сохраняется в corpus и сопровождается понятным regression assertion.

Не fuzz-тестировать обычный CRUD, если для него нет meaningful property.

### 6.12 Benchmarks

- Создавать benchmark только для сформулированного performance question.
- Не использовать wall-clock assertion в unit test.
- Убирать setup из измеряемого участка.
- Измерять allocations там, где они важны.
- Сравнивать повторные результаты статистически через `benchstat` или эквивалент.
- Оптимизировать только после benchmark/profile evidence.

Вероятные будущие targets: content rendering/normalization, dashboard query, ZIP tree construction и Runner result sanitization. Сейчас обязательных benchmark gates нет.

## 7. Правила frontend tests

### 7.1 Базовый toolkit

- Vitest — unit, component и composable tests.
- Vue Test Utils — mount и управление Vue component boundary.
- MSW — предпочтительная network boundary для API scenarios после добавления harness.
- TanStack Vue Query — отдельный `QueryClient` на каждый test.
- Playwright — критические full-stack journeys, visual regression и browser-level accessibility.
- `@axe-core/playwright` — автоматизированная accessibility-проверка ключевых Stage 1 страниц; она дополняет, а не заменяет ручную проверку.

Не добавлять Jest, Cypress или Selenium параллельно существующему stack без отдельного архитектурного решения.

### 7.2 Pure unit tests

Проверять отдельно:

- validation и normalization;
- DTO/domain/view-model mapping;
- query-key builders;
- route/role policy;
- formatting и deterministic calculations;
- API Problem Details parsing;
- security-sensitive URL/content transformations.

Не монтировать Vue component ради функции, которую можно вызвать напрямую.

### 7.3 Component tests

Проверять inputs и outputs, видимые пользователю:

- props и incoming server data;
- typing, clicks, keyboard actions и form submit;
- rendered text/controls/states;
- emitted events и meaningful side effects;
- loading, empty, error, disabled, retry и success states;
- focus и accessible name критических controls;
- dirty-state behavior при background refetch;
- unmount cleanup.

Не обращаться к внутренним refs/methods через `wrapper.vm`, если они не являются осознанным white-box contract. Не привязываться к Tailwind classes или DOM nesting. Предпочитать semantic elements, labels, roles и visible text; `data-testid` использовать как явный стабильный контракт, когда семантического locator недостаточно.

По умолчанию использовать `mount`. `shallowMount` допустим, когда дочерние компоненты являются дорогой и уже независимо проверенной границей, а их поведение не нужно текущему контракту.

Для нового или расширенного `shared/ui` primitive focused test фиксирует доступную семантику, props/variants и observable states. Не проверять одну и ту же SVG path или внутреннюю DOM-вложенность во всех consumers. Изменение общего chrome primitive дополнительно требует просмотра затронутых representative visual baselines; screenshot обновляется только после проверки diff.

### 7.4 Async behavior

- Ожидать Vue update через `await`/`nextTick` и promises через `flushPromises` или наблюдаемое состояние.
- Не использовать реальные задержки.
- Fake timers включать только для debounce/retry/timer contract и всегда возвращать real timers после теста.
- Не смешивать необслуженные promises с assertion завершения.
- Очищать mocks/spies/handlers после каждого теста.

### 7.5 TanStack Query

Каждый test создаёт новый `QueryClient` и устанавливает его через Vue Query plugin. Для tests отключать retries, если retry не является предметом проверки, и не переиспользовать production singleton cache.

Проверять:

- stable query keys;
- initial loading и cached data;
- error mapping;
- mutation success/failure;
- точную invalidation/update policy;
- optimistic update и rollback, если они реально используются;
- request cancellation при unmount/navigation;
- отсутствие затирания local draft фоновым refetch.

Не утверждать внутреннее число observer notifications или точную последовательность private cache operations.

### 7.6 Network scenarios и MSW

Предпочитать interception реального `fetch` request через MSW прямому mock всего API module, когда проверяется component/composable integration.

Обязательные reusable scenarios:

- normal JSON success;
- RFC 9457 validation error;
- 401 и 403;
- 404 и 409;
- 500 без утечки internals;
- delayed response и cancellation;
- malformed/unexpected payload, если client обязан его обрабатывать;
- blob upload/download и content type для avatar/content assets.

Handler override должен быть локален конкретному тесту; global handlers возвращаются в baseline после теста. Unexpected request должен падать, а не тихо уходить в реальную сеть.

### 7.7 Router и auth

- Создавать новый memory-history router на test.
- Дождаться `router.isReady()` перед assertions.
- Проверять navigation через observable route/DOM, а не private guard calls, кроме focused policy unit test.
- Keycloak adapter подменять на границе приложения; не эмулировать весь IdP в jsdom.
- Полный PKCE, redirects, token refresh и logout проверять Playwright against local Keycloak.
- Отдельно проверять, что скрытая navigation не заменяет server-side authorization.

### 7.8 Forms

Для каждой значимой формы проверять:

- initial server values;
- trimming/validation и disabled submit;
- keyboard submit;
- pending state и защита от duplicate submit;
- server validation/conflict/internal error;
- success state и cache update;
- сохранение unsaved input при unrelated refetch/mutation;
- reset/discard behavior;
- focus на ошибке, если это часть UX.

### 7.9 Monaco

Component test с лёгким Monaco fake должен проверять:

- lazy initialization;
- starter files/models;
- controlled buffer updates;
- switch между author-defined files;
- debounce autosave contract;
- flush перед Run/navigation;
- disposal editor/models/workers на unmount;
- отсутствие настоящего исполнения кода во frontend.

Один representative Playwright flow проверяет настоящий browser editor. Не пытаться полностью воспроизвести Monaco internals в jsdom.

### 7.10 Snapshots

- Не использовать большие serialized DOM snapshots как основную component assertion.
- Допускать маленькие deterministic snapshots для stable protocol/text output, когда diff действительно удобен для review.
- Visual screenshot baselines хранить только для стабильных поддерживаемых desktop surfaces.
- Обновлять baseline только явной командой после просмотра diff; не принимать bulk update вслепую.

## 8. Playwright и full-stack E2E

### 8.1 Что заслуживает E2E

E2E проверяет только critical cross-boundary journey, который невозможно достаточно доказать одним lower-level test:

- PKCE login/logout и role separation;
- profile/avatar persistence;
- admin Draft → Preview → Published → student lesson;
- C# preference в опубликованном lesson;
- autosave → reload → Run/Test/Format → last result;
- hidden tests отсутствуют в browser payload;
- solutionViewed/completion/version-safe progress;
- comments/replies/moderation;
- GitHub/ZIP snapshot import и невозможность исполнения;
- production-like Compose health smoke.

Не переносить в E2E все validation permutations: они должны жить в component/HTTP tests.

### 8.2 Изоляция

- Каждый test должен выполняться независимо и в любом порядке.
- Не наследовать mutable database state от предыдущего test.
- Использовать уникальные users/entities или deterministic reset fixture.
- Authentication storage state можно переиспользовать только как immutable setup; бизнес-данные не разделять.
- Test обязан сам создать или запросить нужную fixture и очистить её либо использовать одноразовый environment.
- Не полагаться на local developer data.

### 8.3 Browser interaction

- Предпочитать `getByRole`, `getByLabel`, visible text и explicit test IDs.
- Не использовать XPath и brittle CSS chains.
- Использовать web-first assertions с auto-wait.
- Не использовать `waitForTimeout` как синхронизацию.
- Дожидаться observable UI/network state.
- Не тестировать сторонний YouTube/GitHub UI; перехватывать внешнюю network boundary или проверять только созданный нами embed/link contract.

### 8.4 Flake diagnostics

- Browser acceptance suite не делает автоматические retries: первый failure остаётся видимым доказательством.
- На failure сохранять trace, screenshot diff, browser report и Compose logs; ручной rerun не заменяет разбор причины.
- После flaky failure локализовать shared state, race, readiness или неверное ожидание; не увеличивать timeout без доказательства.
- Quarantine допускается только временно с issue/owner и не может скрывать critical acceptance scenario.

### 8.5 Browser matrix

Обязательный MVP gate сейчас — `desktop-chromium` на фиксированном viewport `1440x1000`, что соответствует фактическому Playwright config. Firefox/WebKit добавляются после явного решения о поддерживаемой browser matrix; отсутствие такого gate нельзя трактовать как доказанную совместимость.

## 9. Visual regression и accessibility

### Visual

- Сравнивать поддерживаемый PC Web viewport с `DESIGN.md`.
- Генерировать и проверять baselines в одинаковых OS/browser/font conditions.
- Стабилизировать time, animation и dynamic data; masking применять только к действительно недетерминированным данным.
- По возможности снимать component/region вместо всей страницы, но shell и крупная композиция требуют full-page/viewport baseline.
- Проверять geometry, overflow, horizontal scroll ниже supported width, focus ring и interaction states.

### Accessibility

- Автоматизированный axe scan ловит только часть WCAG issues.
- Component tests проверяют labels, roles, accessible names, disabled/expanded/selected states и focus movement.
- Playwright проверяет keyboard-only critical journey, visible focus и отсутствие keyboard trap.
- Для значимого нового UI вручную проверять reading order, zoom/overflow, contrast и понятность error states.
- Decorative gopher/images должны оставаться скрытыми от accessibility tree; meaningful images получают осмысленный alt.

## 10. Security regression matrix

### Auth и authorization

- Anonymous request не видит application data.
- Student не получает admin operation даже при ручном API request.
- User не читает и не меняет чужой profile/progress/submission/object.
- Missing/malformed/expired/wrong-issuer/wrong-audience token отклоняется.
- UI navigation guards не считаются security boundary.

### Content

- Raw HTML и unsafe Markdown sanitize/reject policy проверены.
- Video URL нормализуется только для allowlisted provider.
- Arbitrary iframe/script URL не сохраняется и не рендерится.
- Draft/unpublished content не доступен student.
- Published version immutable.

### Runner

- Browser не получает hidden tests или unrevealed solution.
- API не исполняет source в собственном process/container.
- Source/file/stdin/output limits enforced до и после adapter call.
- Timeout, cancellation, compile error и oversized output mapped безопасно.
- Network/host mounts/secrets недоступны sandbox.
- Rate limit проверяется для user и IP contract.

### Project import

- Reject `..`, absolute paths, Windows drive paths, symlinks и path normalization tricks.
- Enforce compressed/uncompressed size, file count, per-file size и depth limits.
- Не рендерить binary/oversized file как text.
- GitHub snapshot всегда фиксирует commit SHA.
- Refresh создаёт новый immutable snapshot.
- Imported source нельзя отправить в Runner.

## 11. Test data и fixtures

- Использовать только минимальные заменяемые demo fixtures из `MVP.md`.
- Не наполнять тестами настоящий курс и не превращать fixture в скрытый runtime source of truth.
- Builders должны задавать безопасный valid default и явно выделять изменяемые поля.
- Не создавать универсальный DSL раньше повторения в нескольких features.
- IDs, timestamps и names делать deterministic или уникальными по test scope.
- Секреты и реальные credentials не хранить в fixtures, snapshots и traces.
- Local demo credentials брать только из предназначенного local environment, не копировать в assertions/documentation.

## 12. Coverage policy

Coverage — диагностический сигнал, а не доказательство качества.

Текущая политика:

- собирать и анализировать coverage для handwritten backend/frontend code;
- не устанавливать произвольный global percentage gate до завершения Stage 2 и появления репрезентативного feature slice;
- не компенсировать важную непроверенную ветку тестами trivial code;
- отдельно просматривать authorization, ownership, transaction rollback, cancellation, retry и error mapping branches;
- не оценивать generated `sqlc`, declarative entrypoint wiring и vendored/generated assets как обычную бизнес-логику;
- при исправлении бага требовать покрытие конкретного механизма независимо от общего процента;
- после Stage 2 принять отдельное решение о non-regression threshold для handwritten packages/files.

Backend coverage собирается `go test -coverprofile=coverage.out ./...`, frontend coverage — командой `npm run test:coverage` через `@vitest/coverage-v8` для handwritten `src` files. CI сохраняет backend profile и frontend text/HTML/JSON summary как диагностические evidence; percentage threshold до решения после Stage 2 отсутствует.

## 13. CI и локальная cadence

### Во время разработки

Запускать самый узкий релевантный test:

```text
cd backend && go test ./internal/<feature> -run '<TestName>'
cd frontend && npx vitest run <path-to-test>
cd frontend && npx playwright test <path-or-grep>
```

Не запускать дорогой full E2E после каждого локального изменения, если lower-level contract полностью покрывает риск.

### Перед завершением code change

- targeted tests;
- relevant build/typecheck;
- relevant lint/format;
- `git diff --check`;
- integration test при SQL/storage/external-adapter change;
- visual check/screenshot при UI change;
- Compose health smoke при infrastructure change.

### Фактические repository gates

Из корня:

```text
make test
make test-integration
make test-e2e
make lint
make build
make compose-config
```

Полный backend набор из `backend/`:

```text
go fmt ./...
go test -coverprofile=coverage.out ./...
go test -tags=integration ./...
go test -race ./...
go vet ./...
go tool staticcheck ./...
go tool govulncheck ./...
```

Frontend:

```text
npm run typecheck
npm run lint
npm test
npm run test:coverage
npm run build
npm run test:e2e
```

После `go fmt ./...` и `go tool sqlc generate` repository diff должен содержать только осознанные изменения. Integration и E2E tests обязаны ждать readiness condition, а не фиксированное время. Обычный push/PR запускает bounded backend/frontend проверки и Compose/config contracts; он не строит 15-ГБ Judge0 image и не выполняет destructive rehearsal. Полный browser/Runner/production-like gate находится в ручном GitHub Actions workflow `Release readiness` и обязателен перед release либо после изменений E2E, Judge0 или production topology.

Playwright запускает отдельный disposable Compose project, не переиспользует developer server/database, сбрасывает content fixture перед каждым test и удаляет test volumes после suite. В `Release readiness` cold image build выполняется отдельным шагом с полным BuildKit log, а Playwright запускает prebuilt graph через `--no-build`, чтобы provisioning failure не маскировался под browser readiness failure. Pixel-perfect baselines разделены по browser host platform (`darwin`/`linux`); screenshot stylesheet скрывает только volatile data и платформенно-зависимые Monaco glyph layers, тогда как editor chrome/layout остаётся строгим, а source/edit/Run/Test проверяются functional assertions. Автоматических Playwright retries нет. Ephemeral GitHub-hosted runner сначала освобождает неиспользуемые preinstalled SDK и проверяет достаточный disk budget; cleanup защищён явным CI guard. Release workflow сохраняет browser report/test-results, trace и Compose/rehearsal logs при failure.

## 14. Stage-specific обязательства

### Stage 1 — Foundation + Identity

Сохранять и расширять:

- config unit tests;
- profile/domain validation;
- profile PostgreSQL repository integration;
- avatar S3 lifecycle и partial-failure behavior;
- OIDC/JWKS contract;
- Telegram identity-provider provisioning, email-free first broker login и только `student` role mapping;
- idempotent `platform_users` provisioning, legacy-subject backfill и FK на user-owned data;
- HTTP auth/role/Problem Details;
- auth-adapter tests фиксируют callback registration до `init()` и сохранение session при transient refresh failure;
- PKCE Playwright contract фиксирует 5-минутный access token, 30-дневную refresh session, независимые browser tabs,
  rotation и replay rejection;
- PKCE/profile/admin Playwright journeys;
- shell visual/accessibility regression;
- graceful shutdown/cancellation.

### Stage 2A — Content spine

Обязательства Stage 2A, закрытые текущим baseline:

- unit tests transitions `draft → preview`, edit-after-preview и publish preconditions;
- PostgreSQL integration clean/upgrade migrations, atomic draft replacement, immutable v1 после v2 и transaction rollback;
- HTTP tests admin role, optimistic conflict, preview visibility и published-only student access;
- Markdown boundary tests, включая raw HTML и unsafe link rejection;
- component tests course/lesson states, admin dirty/error/pending flow и C# preference;
- Playwright journey `admin edits draft → preview → publish → student reads`;
- visual/accessibility baselines student lesson и minimal admin editor.

### Judge0 risk spike

Spike после Stage 2A требует controlled Judge0 contract server и одного full-stack stdout smoke. Он не заменяет Stage 3 hidden-data, limits, persistence и resource-isolation evidence.

**Текущий evidence:** adapter contract server проверяет auth, fixed limits, bounded polling/output, cancellation, redirect rejection и worker readiness; disposable Compose E2E выполняет один реальный isolated stdout run через PKCE/browser/API. Это закрыло первоначальный spike; Stage 3A отдельно закрепил текущий toolchain и resource/security matrix.

### Stage 2B — Content platform completion

Обязательства Stage 2B, закрытые текущим baseline:

- unit tests status transitions, ordering и immutable versions;
- PostgreSQL integration ordering и расширенных content operations;
- HTTP tests admin policy, preview visibility, published-only student access и safe video URLs;
- Markdown/video normalization boundary и fuzz tests;
- component tests admin editor, preview, C# preference и error/dirty states;
- Playwright journey `admin draft → preview → publish → student reads`;
- visual/accessibility baselines lesson и admin editor.

**Текущий evidence:** Stage 2B obligations закрыты unit/HTTP/PostgreSQL/component tests и disposable Playwright journey с atomic tree create, Markdown/table preview, private image, sandboxed YouTube, immutable publish и student read. E2E reset очищает и PostgreSQL metadata, и MinIO lesson-image prefix.

### Stage 3 — Practice

**Stage 3A Runner hardening evidence закрыт:** exact adapter contract проверяет toolchain identity, fixed CPU/wall/memory/process/file/network request, bounded output, caller cancellation во время polling и in-flight request, dependency timeout и stale worker/language readiness. HTTP/unit tests проверяют verified-sub/direct-peer rate policy, `Retry-After`, bounded fail-closed registry, input/output sanitizer и отсутствие upstream detail. Disposable Compose E2E выполняет официальный Go 1.26.5 и доказывает network/secret/host isolation, CPU, wall, memory, process, file, output/source limits и rate limiting через реальный PKCE/API/Judge0 flow.

**Stage 3B Practice evidence закрыт:** domain tests проверяют exact published version/file set, carry-forward совпадающих paths, Run без attempt, Test с aggregate attempts, sticky completion, `solutionViewed` и sanitization hidden diagnostics. HTTP contracts фиксируют `409` stale version и отсутствие solution/hidden checks в student/admin read payload; PostgreSQL integration проверяет immutable task publication, rollback и один mutable latest state. Judge0 contracts покрывают multi-file ZIP, internal stdout comparison, injected Go tests и `go/format`. Vue component tests проверяют serialized debounce/flush, reload state, operation semantics и Monaco model disposal. Disposable Playwright journey выполняет stdout и hidden Go test tasks через real Judge0, подтверждает reload persistence, Format/Run/Test/Solution, sticky completion и отсутствие hidden path/source во всех перехваченных browser payloads.

На ARM developer hosts E2E override даёт только emulated amd64 compiler `60 CPU s / 90 wall s`; base/production compiler остаётся `30/60`, а student runtime во всех profiles — `2/5`. Это test-environment allowance, не ослабление исполняемого student sandbox.

### Stage 4 — Progress

**Stage 4A Completion/read model evidence закрыт:** table/domain tests проверяют exact completed version, derived statuses, taskless completion, aggregates и recommendation. HTTP contracts фиксируют auth subject, strict command DTO, `404/409` semantics и отсутствие internal leakage. PostgreSQL integration доказывает required-task gate, append-only trigger/least privilege, concurrent idempotency, user isolation, publication race/version conflict и сохранение v1 completion после v2 с новым task. Vue tests проверяют dashboard/course/lesson projection, exact completion cache replacement и invalidation после practice/publication. Disposable Playwright journey проходит Solution → Test → explicit lesson completion → dashboard, публикует v2 и подтверждает current v2 вместе с сохранённым completed v1.

**Stage 4B Activity/streak/achievements evidence закрыт:** deterministic clock tables проверяют offset boundary,
42-day calendar, today/yesterday/stale current streak, longest streak и achievement thresholds. HTTP contracts
фиксируют strict heartbeat DTO, offset/range validation, authenticated subject и safe activity DTO. PostgreSQL
integration доказывает first/continued/long-gap heartbeat, server-elapsed cap, concurrent exactly-once credit,
user/date isolation, runtime privileges и non-destructive migration rollback. TanStack/Vue tests проверяют
timezone-aware cache, stale-read cancellation, один shell-owned timer, bounded buffer после network failure,
visible-tail flush, hidden/idle pause, cleanup и dashboard semantics/error state. Disposable Playwright path
доказывает authenticated heartbeat → dashboard, lesson/task milestones, axe и deterministic visual baseline;
browser timer не заменяет server clock и PostgreSQL concurrency evidence.

### Stage 5 — Community и projects

**Stage 5A Community evidence закрыт:**

- domain tables для body Unicode boundary, target/reply invariants, opaque cursor validation, author delete,
  tombstone projection и moderation states;
- HTTP contracts для authenticated read/create, strict DTO/query pagination, no-subject regular payload,
  owner/foreign delete, admin role, restriction и safe Problem Details;
- PostgreSQL integration для published lesson/task target validation, root/reply ordering, keyset pages,
  profile display-name join, same-target/one-level reply, concurrent restrict/create serialization,
  hide/delete tombstones, least privilege и non-destructive migration rollback;
- TanStack/Vue tests для isolated infinite caches, create/reply/delete invalidation, loading/empty/error/pending,
  restriction feedback, semantic thread/reply forms и admin moderation actions;
- disposable Playwright journey `student root → second authenticated user replies → admin hides + restricts →
  blocked create → unrestrict → author delete`, axe и reviewed admin-comments visual baseline.

**Stage 5B Project Library evidence закрыт:**

- table/boundary tests закрывают exact metadata, GitHub URL/redirect/response-limit contract и controlled GitHub protocol;
- ZIP security regression corpus закрывает traversal, absolute/drive/backslash, normalization duplicates, special
  modes, compressed/expanded/count/per-file/ratio/depth/path limits плюс deterministic native fuzz properties;
- service failure-path tests закрывают object cleanup и сохранение прежнего current snapshot при failed refresh;
  PostgreSQL/MinIO integration — atomic import/rollback, immutable historical snapshot, current-pointer constraint,
  exact source/file blobs, annotations и project target validation/comments;
- HTTP contracts закрывают admin role, strict JSON/multipart/query DTO, bounded upload, catalog pagination/filter,
  historical snapshot, non-viewable file denial и safe Problem Details;
- Vue/TanStack tests закрывают filters, isolated project keys, import/refresh invalidation, viewer tabs/tree/README,
  binary/oversized states, annotations, project comments и Monaco read-only disposal;
- disposable Playwright admin ZIP import → catalog → README/tree/code/annotation/comment journey, axe, keyboard
  path и reviewed project/admin visual baselines закрыты. Публичный GitHub не вызывается normal E2E: exact provider
  protocol доказывает controlled adapter suite.

### Stage 6 — Production readiness

**Stage 6 evidence закрыт:**

- production config contract доказывает, что только Caddy публикует `80/443`, а API, frontend, Keycloak,
  PostgreSQL, MinIO и Judge0 остаются internal-only; public hostnames резолвятся в Caddy внутри network, обе
  Caddy configs проходят native validation;
- disposable rehearsal проверяет real TLS transport, live/ready, exact Keycloak issuer/redirect origin, отказ
  localhost origin и закрытый public admin route;
- выбранный production provider — тот же pinned self-hosted MinIO: real app credentials проходят
  put/read/stat/delete, anonymous read запрещён, а application user не имеет admin access;
- backup валидирует custom dumps `platform`/`keycloak`, зеркалирует private bucket, checksums payload и шифрует
  age; rehearsal удаляет все volumes и проверяет PostgreSQL row + exact MinIO object после restore;
- restore проверяет artifact/inner checksums, archive path/type, bucket identity и non-empty refusal, затем применяет
  current migrations; applied schema сверяется с фактическим количеством migration files;
- Stage 3 disposable Runner security/resource matrix остаётся release gate; CI и `make release-check` дополнительно
  выполняют race, static/security, native fuzz, npm audit, full PKCE E2E, axe и visual baselines.

## 15. Anti-patterns

Запрещены или требуют явного обоснования:

- sleep-based tests;
- зависимость test order;
- shared mutable fixtures;
- test-only branches в production code;
- mocks, повторяющие implementation graph;
- assertions только на `mock.called`, когда важен observable result;
- exact internal call ordering без contract reason;
- SQLite вместо PostgreSQL;
- запросы к реальным публичным IdP/GitHub/YouTube/Judge0 в обычном CI;
- network access из fuzz target;
- snapshots, которые обновляются без review;
- retries как «исправление» flakiness;
- hard coverage percentage без анализа исключений и риска;
- E2E на каждую validation branch;
- проверка CSS utility classes вместо пользовательского поведения;
- тест, который проходит до реализации проверяемой фичи за счёт placeholder UI.

## 16. Definition of Done для тестов

Тестовое изменение завершено, когда:

- защищает сформулированный контракт или исходный bug mechanism;
- падает по понятной причине при нарушении контракта;
- не зависит от порядка, времени выполнения и локальных данных;
- использует faithful dependency на нужной границе;
- не проверяет лишние implementation details;
- включает negative/failure path пропорционально риску;
- корректно очищает resources, mocks, handlers, timers и browser state;
- проходит targeted checks и требуемые repository gates;
- не оставляет незаписанный formatting/generated diff;
- не раскрывает secrets/hidden data в fixtures, logs, snapshots или failures;
- обновляет этот документ, `ARCHITECTURE.md`, `MVP.md` или `STATUS.md`, если тестовая стратегия, acceptance contract или фактическая готовность изменились.

## 17. Checklist для review

Перед одобрением тестов ответить:

1. Какой observable contract защищён?
2. Может ли тест пройти при реальной поломке этого контракта?
3. Может ли тест упасть после безопасного refactor без изменения поведения?
4. Выбран ли самый дешёвый надёжный уровень?
5. Нужна ли настоящая PostgreSQL/MinIO/browser boundary вместо fake?
6. Покрыты ли auth, ownership, error и cancellation paths по риску?
7. Изолированы ли time, env, ports, database rows, Query cache и browser storage?
8. Нет ли sleep, order dependency, uncontrolled network или leaked goroutine?
9. Проверяется ли failure mechanism, а не только happy path?
10. Соответствует ли тест текущему stage и реальному product behavior?
11. Запущены ли релевантные команды, и приведены ли их реальные результаты?
12. Не выдано ли отсутствие теста за доказательство отсутствия риска?

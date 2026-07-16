BEGIN;

INSERT INTO courses (id, slug, title, position)
VALUES ('course-go-backend', 'go-backend', 'Go Backend', 0)
ON CONFLICT (id) DO NOTHING;

INSERT INTO course_sections (id, course_id, title, position)
VALUES ('section-demo', 'course-go-backend', 'Стартовая секция', 0)
ON CONFLICT (id) DO NOTHING;

INSERT INTO course_modules (id, section_id, title, position)
VALUES ('module-demo', 'section-demo', 'Демонстрационный модуль', 0)
ON CONFLICT (id) DO NOTHING;

INSERT INTO lessons (id, module_id, slug, position)
VALUES ('lesson-demo', 'module-demo', 'first-go-file', 0)
ON CONFLICT (id) DO NOTHING;

WITH inserted_working AS (
    INSERT INTO lesson_versions (
        id,
        lesson_id,
        status,
        is_working,
        title,
        summary
    ) VALUES (
        'lesson-demo-working',
        'lesson-demo',
        'draft',
        TRUE,
        'Первый Go-файл',
        'Минимальный заменяемый урок для проверки content workflow.'
    )
    ON CONFLICT (id) DO NOTHING
    RETURNING id
)
INSERT INTO lesson_blocks (id, lesson_version_id, position, kind, title, body, language, callout_tone)
SELECT block.id, inserted_working.id, block.position, block.kind, block.title, block.body, block.language, block.callout_tone
FROM inserted_working
CROSS JOIN (
    VALUES
        ('lesson-demo-working-markdown', 0, 'markdown', NULL, E'## Что проверяет этот урок\n\nЭто заменяемый demo fixture: он подтверждает чтение опубликованного контента и не является частью курса.', NULL, NULL),
        ('lesson-demo-working-code', 1, 'code', 'main.go', E'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("hello, Go")\n}', 'go', NULL),
        ('lesson-demo-working-callout', 2, 'callout', 'Граница Stage 2A', 'Код показан как учебный пример и пока не исполняется.', NULL, 'important'),
        ('lesson-demo-working-csharp', 3, 'csharp_comparison', 'Если вы пришли из C#', 'Точка входа записывается функцией `main` в пакете `main`; отдельного класса `Program` не требуется.', NULL, NULL)
) AS block(id, position, kind, title, body, language, callout_tone);

WITH inserted_publishing AS (
    INSERT INTO lesson_versions (
        id,
        lesson_id,
        status,
        is_working,
        version_number,
        title,
        summary,
        source_revision
    ) VALUES (
        'lesson-demo-v1',
        'lesson-demo',
        'publishing',
        FALSE,
        1,
        'Первый Go-файл',
        'Минимальный заменяемый урок для проверки content workflow.',
        1
    )
    ON CONFLICT (id) DO NOTHING
    RETURNING id
)
INSERT INTO lesson_blocks (id, lesson_version_id, position, kind, title, body, language, callout_tone)
SELECT block.id, inserted_publishing.id, block.position, block.kind, block.title, block.body, block.language, block.callout_tone
FROM inserted_publishing
CROSS JOIN (
    VALUES
        ('lesson-demo-v1-markdown', 0, 'markdown', NULL, E'## Что проверяет этот урок\n\nЭто заменяемый demo fixture: он подтверждает чтение опубликованного контента и не является частью курса.', NULL, NULL),
        ('lesson-demo-v1-code', 1, 'code', 'main.go', E'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("hello, Go")\n}', 'go', NULL),
        ('lesson-demo-v1-callout', 2, 'callout', 'Граница Stage 2A', 'Код показан как учебный пример и пока не исполняется.', NULL, 'important'),
        ('lesson-demo-v1-csharp', 3, 'csharp_comparison', 'Если вы пришли из C#', 'Точка входа записывается функцией `main` в пакете `main`; отдельного класса `Program` не требуется.', NULL, NULL)
) AS block(id, position, kind, title, body, language, callout_tone);

UPDATE lesson_versions
SET
    status = 'published',
    published_at = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP
WHERE id = 'lesson-demo-v1' AND status = 'publishing';

COMMIT;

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

INSERT INTO practice_tasks (id, lesson_id)
VALUES
    ('practice-demo-stdout', 'lesson-demo'),
    ('practice-demo-go-test', 'lesson-demo')
ON CONFLICT (id) DO NOTHING;

INSERT INTO practice_task_versions (
    id, task_id, status, is_working, kind, title, instructions
) VALUES
    (
        'practice-demo-stdout-working', 'practice-demo-stdout', 'draft', TRUE, 'stdout',
        'Напечатайте приветствие', 'Программа должна вывести строку `hello, Go` и перевод строки.'
    ),
    (
        'practice-demo-go-test-working', 'practice-demo-go-test', 'draft', TRUE, 'go_test',
        'Реализуйте сложение', 'Реализуйте функцию Add. Сигнатуру функции не меняйте.'
    )
ON CONFLICT (id) DO NOTHING;

INSERT INTO practice_task_files (id, task_version_id, position, path, starter, solution)
VALUES
    (
        'practice-demo-stdout-working-main', 'practice-demo-stdout-working', 0, 'main.go',
        E'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("TODO")\n}\n',
        E'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("hello, Go")\n}\n'
    ),
    (
        'practice-demo-go-test-working-main', 'practice-demo-go-test-working', 0, 'main.go',
        E'package task\n\nfunc Add(left, right int) int {\n\treturn 0\n}\n',
        E'package task\n\nfunc Add(left, right int) int {\n\treturn left + right\n}\n'
    )
ON CONFLICT (id) DO NOTHING;

INSERT INTO practice_task_checks (
    id, task_version_id, position, kind, stdin, expected_output, file_path, source
) VALUES
    (
        'practice-demo-stdout-working-check', 'practice-demo-stdout-working', 0, 'stdout',
        '', E'hello, Go\n', NULL, NULL
    ),
    (
        'practice-demo-go-test-working-check', 'practice-demo-go-test-working', 0, 'go_test',
        NULL, NULL, 'add_hidden_test.go',
        E'package task\n\nimport "testing"\n\nfunc TestAdd(t *testing.T) {\n\tif got := Add(20, 22); got != 42 {\n\t\tt.Fatalf("Add(20, 22) = %d, want 42", got)\n\t}\n}\n'
    )
ON CONFLICT (id) DO NOTHING;

INSERT INTO practice_task_versions (
    id, task_id, status, is_working, version_number, kind, title, instructions, source_revision
) VALUES
    (
        'practice-demo-stdout-v1', 'practice-demo-stdout', 'publishing', FALSE, 1, 'stdout',
        'Напечатайте приветствие', 'Программа должна вывести строку `hello, Go` и перевод строки.', 1
    ),
    (
        'practice-demo-go-test-v1', 'practice-demo-go-test', 'publishing', FALSE, 1, 'go_test',
        'Реализуйте сложение', 'Реализуйте функцию Add. Сигнатуру функции не меняйте.', 1
    )
ON CONFLICT (id) DO NOTHING;

INSERT INTO practice_task_files (id, task_version_id, position, path, starter, solution)
SELECT item.*
FROM (VALUES
    (
        'practice-demo-stdout-v1-main', 'practice-demo-stdout-v1', 0, 'main.go',
        E'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("TODO")\n}\n',
        E'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("hello, Go")\n}\n'
    ),
    (
        'practice-demo-go-test-v1-main', 'practice-demo-go-test-v1', 0, 'main.go',
        E'package task\n\nfunc Add(left, right int) int {\n\treturn 0\n}\n',
        E'package task\n\nfunc Add(left, right int) int {\n\treturn left + right\n}\n'
    )
) AS item(id, task_version_id, position, path, starter, solution)
WHERE EXISTS (
    SELECT 1 FROM practice_task_versions version
    WHERE version.id = item.task_version_id AND version.status = 'publishing'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO practice_task_checks (
    id, task_version_id, position, kind, stdin, expected_output, file_path, source
) SELECT item.*
FROM (VALUES
    (
        'practice-demo-stdout-v1-check', 'practice-demo-stdout-v1', 0, 'stdout',
        '', E'hello, Go\n', NULL, NULL
    ),
    (
        'practice-demo-go-test-v1-check', 'practice-demo-go-test-v1', 0, 'go_test',
        NULL, NULL, 'add_hidden_test.go',
        E'package task\n\nimport "testing"\n\nfunc TestAdd(t *testing.T) {\n\tif got := Add(20, 22); got != 42 {\n\t\tt.Fatalf("Add(20, 22) = %d, want 42", got)\n\t}\n}\n'
    )
) AS item(id, task_version_id, position, kind, stdin, expected_output, file_path, source)
WHERE EXISTS (
    SELECT 1 FROM practice_task_versions version
    WHERE version.id = item.task_version_id AND version.status = 'publishing'
)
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
INSERT INTO lesson_blocks (id, lesson_version_id, position, kind, title, body, language, callout_tone, task_id, task_version_id)
SELECT block.id, inserted_working.id, block.position, block.kind, block.title, block.body, block.language, block.callout_tone, block.task_id, block.task_version_id
FROM inserted_working
CROSS JOIN (
    VALUES
        ('lesson-demo-working-markdown', 0, 'markdown', NULL, E'## Что проверяет этот урок\n\nЭто заменяемый demo fixture: он подтверждает чтение опубликованного контента и не является частью курса.', NULL, NULL, NULL, NULL),
        ('lesson-demo-working-code', 1, 'code', 'main.go', E'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("hello, Go")\n}', 'go', NULL, NULL, NULL),
        ('lesson-demo-working-callout', 2, 'callout', 'Граница Stage 3B', 'Ниже доступны две минимальные проверки модели практики.', NULL, 'important', NULL, NULL),
        ('lesson-demo-working-csharp', 3, 'csharp_comparison', 'Если вы пришли из C#', 'Точка входа записывается функцией `main` в пакете `main`; отдельного класса `Program` не требуется.', NULL, NULL, NULL, NULL),
        ('lesson-demo-working-practice-stdout', 4, 'practice', NULL, '', NULL, NULL, 'practice-demo-stdout', NULL),
        ('lesson-demo-working-practice-go-test', 5, 'practice', NULL, '', NULL, NULL, 'practice-demo-go-test', NULL)
) AS block(id, position, kind, title, body, language, callout_tone, task_id, task_version_id);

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
INSERT INTO lesson_blocks (id, lesson_version_id, position, kind, title, body, language, callout_tone, task_id, task_version_id)
SELECT block.id, inserted_publishing.id, block.position, block.kind, block.title, block.body, block.language, block.callout_tone, block.task_id, block.task_version_id
FROM inserted_publishing
CROSS JOIN (
    VALUES
        ('lesson-demo-v1-markdown', 0, 'markdown', NULL, E'## Что проверяет этот урок\n\nЭто заменяемый demo fixture: он подтверждает чтение опубликованного контента и не является частью курса.', NULL, NULL, NULL, NULL),
        ('lesson-demo-v1-code', 1, 'code', 'main.go', E'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("hello, Go")\n}', 'go', NULL, NULL, NULL),
        ('lesson-demo-v1-callout', 2, 'callout', 'Граница Stage 3B', 'Ниже доступны две минимальные проверки модели практики.', NULL, 'important', NULL, NULL),
        ('lesson-demo-v1-csharp', 3, 'csharp_comparison', 'Если вы пришли из C#', 'Точка входа записывается функцией `main` в пакете `main`; отдельного класса `Program` не требуется.', NULL, NULL, NULL, NULL),
        ('lesson-demo-v1-practice-stdout', 4, 'practice', NULL, '', NULL, NULL, 'practice-demo-stdout', 'practice-demo-stdout-v1'),
        ('lesson-demo-v1-practice-go-test', 5, 'practice', NULL, '', NULL, NULL, 'practice-demo-go-test', 'practice-demo-go-test-v1')
) AS block(id, position, kind, title, body, language, callout_tone, task_id, task_version_id);

UPDATE practice_task_versions
SET status = 'published', published_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
WHERE id IN ('practice-demo-stdout-v1', 'practice-demo-go-test-v1') AND status = 'publishing';

UPDATE lesson_versions
SET
    status = 'published',
    published_at = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP
WHERE id = 'lesson-demo-v1' AND status = 'publishing';

COMMIT;

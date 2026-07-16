BEGIN;

INSERT INTO courses (id, slug, title, position)
VALUES ('course-go-backend', 'go-backend', 'Go Backend', 0);

INSERT INTO course_sections (id, course_id, title, position)
VALUES ('section-demo', 'course-go-backend', 'Стартовая секция', 0);

INSERT INTO course_modules (id, section_id, title, position)
VALUES ('module-demo', 'section-demo', 'Демонстрационный модуль', 0);

INSERT INTO lessons (id, module_id, slug, position)
VALUES ('lesson-demo', 'module-demo', 'first-go-file', 0);

INSERT INTO lesson_versions (id, lesson_id, status, is_working, title, summary)
VALUES (
    'lesson-demo-working', 'lesson-demo', 'draft', TRUE,
    'Первый Go-файл', 'Stage 2A upgrade fixture.'
);

INSERT INTO lesson_blocks (id, lesson_version_id, position, kind, body)
VALUES ('lesson-demo-working-markdown', 'lesson-demo-working', 0, 'markdown', 'Stage 2A working content.');

INSERT INTO lesson_versions (
    id, lesson_id, status, is_working, version_number, title, summary, source_revision
) VALUES (
    'lesson-demo-v1', 'lesson-demo', 'publishing', FALSE, 1,
    'Первый Go-файл', 'Stage 2A upgrade fixture.', 1
);

INSERT INTO lesson_blocks (id, lesson_version_id, position, kind, body)
VALUES ('lesson-demo-v1-markdown', 'lesson-demo-v1', 0, 'markdown', 'Stage 2A published content.');

UPDATE lesson_versions
SET status = 'published', published_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
WHERE id = 'lesson-demo-v1';

COMMIT;

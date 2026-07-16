-- name: ListPublishedCourseRows :many
SELECT
    c.id AS course_id,
    c.slug AS course_slug,
    c.title AS course_title,
    c.revision AS course_revision,
    s.id AS section_id,
    s.title AS section_title,
    s.position AS section_position,
    m.id AS module_id,
    m.title AS module_title,
    m.position AS module_position,
    l.id AS lesson_id,
    l.slug AS lesson_slug,
    l.position AS lesson_position,
    published.id AS lesson_version_id,
    published.version_number,
    published.title AS lesson_title,
    published.summary AS lesson_summary
FROM courses c
JOIN course_sections s ON s.course_id = c.id
JOIN course_modules m ON m.section_id = s.id
JOIN lessons l ON l.module_id = m.id
JOIN LATERAL (
    SELECT id, version_number, title, summary
    FROM lesson_versions
    WHERE lesson_id = l.id AND status = 'published'
    ORDER BY version_number DESC
    LIMIT 1
) published ON TRUE
ORDER BY c.position, s.position, m.position, l.position;

-- name: ListAdminCourseRows :many
SELECT
    c.id AS course_id,
    c.slug AS course_slug,
    c.title AS course_title,
    c.revision AS course_revision,
    s.id AS section_id,
    s.title AS section_title,
    s.position AS section_position,
    m.id AS module_id,
    m.title AS module_title,
    m.position AS module_position,
    l.id AS lesson_id,
    l.slug AS lesson_slug,
    l.position AS lesson_position,
    working.id AS working_version_id,
    working.status AS working_status,
    working.revision AS working_revision,
    working.title AS working_title,
    working.summary AS working_summary,
    published.version_number AS published_version_number
FROM courses c
LEFT JOIN course_sections s ON s.course_id = c.id
LEFT JOIN course_modules m ON m.section_id = s.id
LEFT JOIN lessons l ON l.module_id = m.id
LEFT JOIN lesson_versions working ON working.lesson_id = l.id AND working.is_working
LEFT JOIN LATERAL (
    SELECT version_number
    FROM lesson_versions
    WHERE lesson_id = l.id AND status = 'published'
    ORDER BY version_number DESC
    LIMIT 1
) published ON l.id IS NOT NULL
ORDER BY c.position, s.position NULLS LAST, m.position NULLS LAST, l.position NULLS LAST;

-- name: GetPublishedLessonBySlug :one
SELECT
    l.id AS lesson_id,
    l.slug AS lesson_slug,
    v.id AS lesson_version_id,
    v.version_number,
    v.title,
    v.summary,
    v.published_at
FROM lessons l
JOIN LATERAL (
    SELECT id, version_number, title, summary, published_at
    FROM lesson_versions
    WHERE lesson_id = l.id AND status = 'published'
    ORDER BY version_number DESC
    LIMIT 1
) v ON TRUE
WHERE l.slug = $1;

-- name: GetPublishedLessonVersion :one
SELECT
    l.id AS lesson_id,
    l.slug AS lesson_slug,
    v.id AS lesson_version_id,
    v.version_number,
    v.title,
    v.summary,
    v.published_at
FROM lessons l
JOIN lesson_versions v ON v.lesson_id = l.id
WHERE l.id = $1 AND v.version_number = $2 AND v.status = 'published';

-- name: ListLessonBlocks :many
SELECT
    id,
    lesson_version_id,
    position,
    kind,
    title,
    body,
    language,
    callout_tone,
    asset_id,
    image_alt,
    video_provider,
    video_id,
    task_id,
    task_version_id,
    created_at
FROM lesson_blocks
WHERE lesson_version_id = $1
ORDER BY position;

-- name: GetWorkingLesson :one
SELECT
    l.id AS lesson_id,
    l.slug AS lesson_slug,
    v.id AS lesson_version_id,
    v.status,
    v.revision,
    v.title,
    v.summary,
    published.version_number AS published_version_number
FROM lessons l
JOIN lesson_versions v ON v.lesson_id = l.id AND v.is_working
LEFT JOIN LATERAL (
    SELECT version_number
    FROM lesson_versions
    WHERE lesson_id = l.id AND status = 'published'
    ORDER BY version_number DESC
    LIMIT 1
) published ON TRUE
WHERE l.id = $1;

-- name: GetWorkingLessonForUpdate :one
SELECT
    l.id AS lesson_id,
    l.slug AS lesson_slug,
    v.id AS lesson_version_id,
    v.status,
    v.revision,
    v.title,
    v.summary
FROM lessons l
JOIN lesson_versions v ON v.lesson_id = l.id AND v.is_working
WHERE l.id = $1 AND v.revision = $2
FOR UPDATE OF v;

-- name: UpdateWorkingLesson :one
UPDATE lesson_versions
SET
    status = 'draft',
    title = $3,
    summary = $4,
    revision = revision + 1,
    updated_at = CURRENT_TIMESTAMP
WHERE lesson_id = $1 AND is_working AND revision = $2
RETURNING id, revision;

-- name: MarkWorkingLessonPreview :one
UPDATE lesson_versions
SET
    status = 'preview',
    revision = revision + 1,
    updated_at = CURRENT_TIMESTAMP
WHERE lesson_id = $1 AND is_working AND revision = $2 AND status = 'draft'
RETURNING id, revision;

-- name: DeleteLessonBlocks :exec
DELETE FROM lesson_blocks
WHERE lesson_version_id = $1;

-- name: CreateLessonBlock :exec
INSERT INTO lesson_blocks (
    id,
    lesson_version_id,
    position,
    kind,
    title,
    body,
    language,
    callout_tone,
    asset_id,
    image_alt,
    video_provider,
    video_id,
    task_id,
    task_version_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: UpdateCourseTreeRevision :one
UPDATE courses
SET
    title = $2,
    revision = revision + 1,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND revision = $3
RETURNING revision;

-- name: ShiftCourseSectionPositions :exec
UPDATE course_sections
SET position = position + 1000000
WHERE course_id = $1;

-- name: ShiftCourseModulePositions :exec
UPDATE course_modules
SET position = position + 1000000
WHERE section_id IN (SELECT id FROM course_sections WHERE course_id = $1);

-- name: ShiftLessonPositions :exec
UPDATE lessons
SET position = position + 1000000
WHERE module_id IN (
    SELECT m.id
    FROM course_modules m
    JOIN course_sections s ON s.id = m.section_id
    WHERE s.course_id = $1
);

-- name: CreateCourseSection :exec
INSERT INTO course_sections (id, course_id, title, position)
VALUES ($1, $2, $3, $4);

-- name: UpdateCourseSection :one
UPDATE course_sections
SET title = $2, position = $3, updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING id;

-- name: CreateCourseModule :exec
INSERT INTO course_modules (id, section_id, title, position)
VALUES ($1, $2, $3, $4);

-- name: UpdateCourseModule :one
UPDATE course_modules
SET section_id = $2, title = $3, position = $4, updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING id;

-- name: CreateLesson :exec
INSERT INTO lessons (id, module_id, slug, position)
VALUES ($1, $2, $3, $4);

-- name: UpdateLessonPlacement :one
UPDATE lessons
SET module_id = $2, position = $3, updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND slug = $4
RETURNING id;

-- name: CreateWorkingLessonVersion :exec
INSERT INTO lesson_versions (id, lesson_id, status, is_working, title, summary)
VALUES ($1, $2, 'draft', TRUE, $3, $4);

-- name: CreateContentAsset :exec
INSERT INTO content_assets (id, object_key, content_type, byte_size)
VALUES ($1, $2, $3, $4);

-- name: GetContentAsset :one
SELECT id, object_key, content_type, byte_size
FROM content_assets
WHERE id = $1;

-- name: LockLesson :one
SELECT id
FROM lessons
WHERE id = $1
FOR UPDATE;

-- name: NextPublishedLessonVersion :one
SELECT COALESCE(MAX(version_number), 0)::INTEGER + 1 AS next_version
FROM lesson_versions
WHERE lesson_id = $1 AND version_number IS NOT NULL;

-- name: CreatePublishingLessonVersion :exec
INSERT INTO lesson_versions (
    id,
    lesson_id,
    status,
    is_working,
    version_number,
    title,
    summary,
    source_revision
) VALUES ($1, $2, 'publishing', FALSE, $3, $4, $5, $6);

-- name: FinishPublishingLessonVersion :one
UPDATE lesson_versions
SET
    status = 'published',
    published_at = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND status = 'publishing'
RETURNING published_at;

-- name: ResetWorkingLessonAfterPublish :one
UPDATE lesson_versions
SET
    status = 'draft',
    revision = revision + 1,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND is_working AND status = 'preview'
RETURNING revision;

-- name: ListPublishedCourseRows :many
SELECT
    c.id AS course_id,
    c.slug AS course_slug,
    c.title AS course_title,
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
JOIN course_sections s ON s.course_id = c.id
JOIN course_modules m ON m.section_id = s.id
JOIN lessons l ON l.module_id = m.id
JOIN lesson_versions working ON working.lesson_id = l.id AND working.is_working
LEFT JOIN LATERAL (
    SELECT version_number
    FROM lesson_versions
    WHERE lesson_id = l.id AND status = 'published'
    ORDER BY version_number DESC
    LIMIT 1
) published ON TRUE
ORDER BY c.position, s.position, m.position, l.position;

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
    callout_tone
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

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

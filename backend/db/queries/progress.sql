-- name: ListProgressLessonRows :many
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
    published.summary AS lesson_summary,
    completion.completed_lesson_version_id,
    completed_version.version_number AS completed_version_number,
    completion.completed_at,
    COALESCE(tasks.required_tasks, 0)::integer AS required_tasks,
    COALESCE(tasks.completed_tasks, 0)::integer AS completed_tasks,
    COALESCE(tasks.active_tasks, 0)::integer AS active_tasks,
    COALESCE(tasks.attempts, 0)::integer AS attempts,
    COALESCE(tasks.completed_after_solution, 0)::integer AS completed_after_solution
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
LEFT JOIN lesson_progress completion
    ON completion.user_sub = sqlc.arg(user_sub) AND completion.lesson_id = l.id
LEFT JOIN lesson_versions completed_version
    ON completed_version.id = completion.completed_lesson_version_id
LEFT JOIN LATERAL (
    SELECT
        count(DISTINCT blocks.task_id) AS required_tasks,
        count(DISTINCT blocks.task_id) FILTER (WHERE state.completed) AS completed_tasks,
        count(DISTINCT blocks.task_id) FILTER (WHERE state.task_id IS NOT NULL) AS active_tasks,
        COALESCE(sum(state.attempts), 0) AS attempts,
        count(DISTINCT blocks.task_id) FILTER (
            WHERE state.completed AND state.solution_viewed
        ) AS completed_after_solution
    FROM (
        SELECT DISTINCT task_id
        FROM lesson_blocks
        WHERE lesson_version_id = published.id AND kind = 'practice'
    ) blocks
    LEFT JOIN practice_task_states state
        ON state.user_sub = sqlc.arg(user_sub) AND state.task_id = blocks.task_id
) tasks ON TRUE
ORDER BY c.position, s.position, m.position, l.position;

-- name: LockProgressLesson :one
SELECT id
FROM lessons
WHERE id = $1
FOR UPDATE;

-- name: GetLessonCompletion :one
SELECT completed_lesson_version_id, completed_at
FROM lesson_progress
WHERE user_sub = $1 AND lesson_id = $2;

-- name: GetLatestPublishedLessonForProgress :one
SELECT id, version_number
FROM lesson_versions
WHERE lesson_id = $1 AND status = 'published'
ORDER BY version_number DESC
LIMIT 1;

-- name: GetLessonTaskCompletionCounts :one
SELECT
    count(DISTINCT blocks.task_id)::integer AS required_tasks,
    count(DISTINCT blocks.task_id) FILTER (WHERE state.completed)::integer AS completed_tasks
FROM lesson_blocks blocks
LEFT JOIN practice_task_states state
    ON state.user_sub = sqlc.arg(user_sub) AND state.task_id = blocks.task_id
WHERE blocks.lesson_version_id = sqlc.arg(lesson_version_id) AND blocks.kind = 'practice';

-- name: CreateLessonCompletion :one
INSERT INTO lesson_progress (user_sub, lesson_id, completed_lesson_version_id)
VALUES ($1, $2, $3)
ON CONFLICT (user_sub, lesson_id) DO NOTHING
RETURNING completed_lesson_version_id, completed_at;

-- name: LockActivityState :one
INSERT INTO learning_activity_state (user_sub, last_heartbeat_at)
VALUES (sqlc.arg(user_sub), sqlc.arg(heartbeat_at))
ON CONFLICT (user_sub) DO UPDATE
SET last_heartbeat_at = learning_activity_state.last_heartbeat_at
RETURNING last_heartbeat_at;

-- name: AdvanceActivityState :one
UPDATE learning_activity_state
SET last_heartbeat_at = GREATEST(last_heartbeat_at, sqlc.arg(heartbeat_at))
WHERE user_sub = sqlc.arg(user_sub)
RETURNING last_heartbeat_at;

-- name: UpsertActivityDay :one
INSERT INTO learning_activity_days (
    user_sub,
    activity_date,
    active_seconds,
    last_activity_at
)
VALUES (
    sqlc.arg(user_sub),
    sqlc.arg(activity_date),
    sqlc.arg(active_seconds),
    sqlc.arg(activity_at)
)
ON CONFLICT (user_sub, activity_date) DO UPDATE
SET active_seconds = learning_activity_days.active_seconds + EXCLUDED.active_seconds,
    last_activity_at = GREATEST(learning_activity_days.last_activity_at, EXCLUDED.last_activity_at)
RETURNING active_seconds, last_activity_at;

-- name: ListActivityDays :many
SELECT activity_date, active_seconds, last_activity_at
FROM learning_activity_days
WHERE user_sub = $1
ORDER BY activity_date;

-- name: GetLifetimeProgressCounts :one
SELECT
    (
        SELECT count(*)
        FROM practice_task_states state
        WHERE state.user_sub = sqlc.arg(user_sub) AND state.completed
    )::integer AS completed_tasks,
    (
        SELECT count(*)
        FROM lesson_progress completion
        WHERE completion.user_sub = sqlc.arg(user_sub)
    )::integer AS completed_lessons;

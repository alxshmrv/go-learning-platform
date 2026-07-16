-- name: GetPublishedPracticeTask :one
SELECT
    task.id AS task_id,
    version.id AS task_version_id,
    version.version_number,
    version.kind,
    version.title,
    version.instructions,
    state.task_version_id AS saved_version_id,
    state.files AS saved_files,
    state.last_result,
    COALESCE(state.attempts, 0)::INTEGER AS attempts,
    COALESCE(state.solution_viewed, FALSE) AS solution_viewed,
    COALESCE(state.completed, FALSE) AS completed,
    state.first_succeeded_at,
    state.last_succeeded_at
FROM practice_tasks task
JOIN practice_task_versions version ON version.task_id = task.id AND version.status = 'published'
JOIN lesson_blocks block ON block.task_id = task.id AND block.task_version_id = version.id
JOIN lesson_versions lesson_version ON lesson_version.id = block.lesson_version_id AND lesson_version.status = 'published'
LEFT JOIN practice_task_states state ON state.task_id = task.id AND state.user_sub = $2
WHERE task.id = $1
  AND lesson_version.version_number = (
      SELECT MAX(latest.version_number)
      FROM lesson_versions latest
      WHERE latest.lesson_id = task.lesson_id AND latest.status = 'published'
  );

-- name: ListPracticeTaskFiles :many
SELECT id, task_version_id, position, path, starter, solution
FROM practice_task_files
WHERE task_version_id = $1
ORDER BY position;

-- name: ListPracticeTaskChecks :many
SELECT id, task_version_id, position, kind, stdin, expected_output, file_path, source
FROM practice_task_checks
WHERE task_version_id = $1
ORDER BY position;

-- name: SavePracticeTaskFiles :one
INSERT INTO practice_task_states (
    user_sub,
    task_id,
    task_version_id,
    files
) VALUES ($1, $2, $3, $4)
ON CONFLICT (user_sub, task_id) DO UPDATE SET
    last_result = CASE
        WHEN practice_task_states.task_version_id = EXCLUDED.task_version_id THEN practice_task_states.last_result
        ELSE NULL
    END,
    task_version_id = EXCLUDED.task_version_id,
    files = EXCLUDED.files,
    updated_at = CURRENT_TIMESTAMP
RETURNING attempts, solution_viewed, completed, first_succeeded_at, last_succeeded_at, last_result;

-- name: SavePracticeTaskResult :one
INSERT INTO practice_task_states (
    user_sub,
    task_id,
    task_version_id,
    files,
    last_result,
    attempts,
    completed,
    completed_task_version_id,
    first_succeeded_at,
    last_succeeded_at
) VALUES (
    $1,
    $2,
    $3,
    '[]'::JSONB,
    $4,
    CASE WHEN sqlc.arg(count_attempt)::BOOLEAN THEN 1 ELSE 0 END,
    sqlc.arg(passed)::BOOLEAN,
    CASE WHEN sqlc.arg(passed)::BOOLEAN THEN $3 ELSE NULL END,
    CASE WHEN sqlc.arg(passed)::BOOLEAN THEN CURRENT_TIMESTAMP ELSE NULL END,
    CASE WHEN sqlc.arg(passed)::BOOLEAN THEN CURRENT_TIMESTAMP ELSE NULL END
)
ON CONFLICT (user_sub, task_id) DO UPDATE SET
    task_version_id = EXCLUDED.task_version_id,
    last_result = EXCLUDED.last_result,
    attempts = practice_task_states.attempts + CASE WHEN sqlc.arg(count_attempt)::BOOLEAN THEN 1 ELSE 0 END,
    completed = practice_task_states.completed OR sqlc.arg(passed)::BOOLEAN,
    completed_task_version_id = CASE
        WHEN practice_task_states.completed THEN practice_task_states.completed_task_version_id
        WHEN sqlc.arg(passed)::BOOLEAN THEN EXCLUDED.task_version_id
        ELSE NULL
    END,
    first_succeeded_at = CASE
        WHEN practice_task_states.completed THEN practice_task_states.first_succeeded_at
        WHEN sqlc.arg(passed)::BOOLEAN THEN CURRENT_TIMESTAMP
        ELSE NULL
    END,
    last_succeeded_at = CASE
        WHEN sqlc.arg(passed)::BOOLEAN THEN CURRENT_TIMESTAMP
        ELSE practice_task_states.last_succeeded_at
    END,
    updated_at = CURRENT_TIMESTAMP
RETURNING attempts, solution_viewed, completed, first_succeeded_at, last_succeeded_at, last_result;

-- name: RevealPracticeTaskSolution :one
INSERT INTO practice_task_states (
    user_sub,
    task_id,
    task_version_id,
    files,
    solution_viewed
) VALUES ($1, $2, $3, '[]'::JSONB, TRUE)
ON CONFLICT (user_sub, task_id) DO UPDATE SET
    task_version_id = EXCLUDED.task_version_id,
    solution_viewed = TRUE,
    updated_at = CURRENT_TIMESTAMP
RETURNING attempts, solution_viewed, completed, first_succeeded_at, last_succeeded_at, last_result;

-- name: GetWorkingPracticeTask :one
SELECT
    task.id AS task_id,
    task.lesson_id,
    version.id AS task_version_id,
    version.kind,
    version.title,
    version.instructions,
    version.revision
FROM practice_tasks task
JOIN practice_task_versions version ON version.task_id = task.id AND version.is_working
WHERE task.id = $1;

-- name: CreatePracticeTask :exec
INSERT INTO practice_tasks (id, lesson_id)
VALUES ($1, $2);

-- name: CreateWorkingPracticeTaskVersion :exec
INSERT INTO practice_task_versions (
    id,
    task_id,
    status,
    is_working,
    kind,
    title,
    instructions
) VALUES ($1, $2, 'draft', TRUE, $3, $4, $5);

-- name: UpdateWorkingPracticeTaskVersion :one
UPDATE practice_task_versions
SET
    kind = $2,
    title = $3,
    instructions = $4,
    revision = revision + 1,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND is_working
RETURNING revision;

-- name: DeletePracticeTaskFiles :exec
DELETE FROM practice_task_files
WHERE task_version_id = $1;

-- name: DeletePracticeTaskChecks :exec
DELETE FROM practice_task_checks
WHERE task_version_id = $1;

-- name: CreatePracticeTaskFile :exec
INSERT INTO practice_task_files (
    id,
    task_version_id,
    position,
    path,
    starter,
    solution
) VALUES ($1, $2, $3, $4, $5, $6);

-- name: CreatePracticeTaskCheck :exec
INSERT INTO practice_task_checks (
    id,
    task_version_id,
    position,
    kind,
    stdin,
    expected_output,
    file_path,
    source
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: NextPublishedPracticeTaskVersion :one
SELECT COALESCE(MAX(version_number), 0)::INTEGER + 1 AS next_version
FROM practice_task_versions
WHERE task_id = $1 AND version_number IS NOT NULL;

-- name: CreatePublishingPracticeTaskVersion :exec
INSERT INTO practice_task_versions (
    id,
    task_id,
    status,
    is_working,
    version_number,
    kind,
    title,
    instructions,
    source_revision
) VALUES ($1, $2, 'publishing', FALSE, $3, $4, $5, $6, $7);

-- name: FinishPublishingPracticeTaskVersion :one
UPDATE practice_task_versions
SET
    status = 'published',
    published_at = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND status = 'publishing'
RETURNING published_at;

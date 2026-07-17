-- name: LockCommunityMemberState :one
INSERT INTO community_member_states (user_sub)
VALUES (sqlc.arg(user_sub))
ON CONFLICT (user_sub) DO UPDATE
SET user_sub = EXCLUDED.user_sub
RETURNING comments_restricted;

-- name: CommunityTargetExists :one
SELECT CASE sqlc.arg(target_kind)::text
    WHEN 'lesson' THEN EXISTS (
        SELECT 1
        FROM lessons lesson
        WHERE lesson.id = sqlc.arg(target_id)
          AND EXISTS (
              SELECT 1
              FROM lesson_versions version
              WHERE version.lesson_id = lesson.id AND version.status = 'published'
          )
    )
    WHEN 'task' THEN EXISTS (
        SELECT 1
        FROM practice_tasks task
        JOIN LATERAL (
            SELECT version.id
            FROM lesson_versions version
            WHERE version.lesson_id = task.lesson_id AND version.status = 'published'
            ORDER BY version.version_number DESC
            LIMIT 1
        ) published_lesson ON TRUE
        JOIN lesson_blocks block
          ON block.lesson_version_id = published_lesson.id
         AND block.kind = 'practice'
         AND block.task_id = task.id
        WHERE task.id = sqlc.arg(target_id)
    )
    WHEN 'project' THEN EXISTS (
        SELECT 1
        FROM project_library_projects project
        WHERE project.id = sqlc.arg(target_id)
    )
    ELSE FALSE
END::boolean;

-- name: GetCommunityReplyRootForUpdate :one
SELECT target_kind, target_id, parent_comment_id, hidden_at, deleted_at
FROM community_comments
WHERE id = $1
FOR UPDATE;

-- name: InsertCommunityComment :one
INSERT INTO community_comments (
    id,
    target_kind,
    target_id,
    parent_comment_id,
    author_sub,
    body
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(target_kind),
    sqlc.arg(target_id),
    sqlc.narg(parent_comment_id),
    sqlc.arg(author_sub),
    sqlc.arg(body)
)
RETURNING id;

-- name: GetCommunityComment :one
SELECT
    comment.id,
    comment.target_kind,
    comment.target_id,
    comment.parent_comment_id,
    comment.author_sub,
    COALESCE(profile.display_name, 'Ученик') AS author_name,
    comment.body,
    comment.hidden_at,
    comment.deleted_at,
    comment.created_at,
    COALESCE(member.comments_restricted, FALSE) AS author_restricted
FROM community_comments comment
LEFT JOIN user_profiles profile ON profile.subject = comment.author_sub
LEFT JOIN community_member_states member ON member.user_sub = comment.author_sub
WHERE comment.id = $1;

-- name: ListCommunityThreadRows :many
WITH page_roots AS (
    SELECT root.id, root.created_at
    FROM community_comments root
    WHERE root.target_kind = sqlc.arg(target_kind)
      AND root.target_id = sqlc.arg(target_id)
      AND root.parent_comment_id IS NULL
      AND (
          NOT sqlc.arg(has_cursor)::boolean
          OR (root.created_at, root.id) > (
              sqlc.arg(cursor_created_at)::timestamptz,
              sqlc.arg(cursor_id)::text
          )
      )
    ORDER BY root.created_at, root.id
    LIMIT sqlc.arg(page_limit)
)
SELECT
    root.id AS root_id,
    comment.id,
    comment.target_kind,
    comment.target_id,
    comment.parent_comment_id,
    comment.author_sub,
    COALESCE(profile.display_name, 'Ученик') AS author_name,
    comment.body,
    comment.hidden_at,
    comment.deleted_at,
    comment.created_at,
    COALESCE(member.comments_restricted, FALSE) AS author_restricted
FROM page_roots root
JOIN community_comments comment
  ON comment.id = root.id OR comment.parent_comment_id = root.id
LEFT JOIN user_profiles profile ON profile.subject = comment.author_sub
LEFT JOIN community_member_states member ON member.user_sub = comment.author_sub
ORDER BY
    root.created_at,
    root.id,
    (comment.parent_comment_id IS NOT NULL),
    comment.created_at,
    comment.id;

-- name: GetCommunityCommentForUpdate :one
SELECT author_sub, hidden_at, deleted_at
FROM community_comments
WHERE id = $1
FOR UPDATE;

-- name: SoftDeleteCommunityComment :one
UPDATE community_comments
SET body = NULL,
    deleted_at = CURRENT_TIMESTAMP,
    deleted_by_sub = sqlc.arg(deleted_by_sub)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING id;

-- name: SetCommunityCommentHidden :one
UPDATE community_comments
SET hidden_at = CASE WHEN sqlc.arg(hidden)::boolean THEN CURRENT_TIMESTAMP ELSE NULL END,
    hidden_by_sub = CASE WHEN sqlc.arg(hidden)::boolean THEN sqlc.arg(hidden_by_sub) ELSE NULL END
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING id;

-- name: ListCommunityModerationRows :many
SELECT
    comment.id,
    comment.target_kind,
    comment.target_id,
    comment.parent_comment_id,
    comment.author_sub,
    COALESCE(profile.display_name, 'Ученик') AS author_name,
    comment.body,
    comment.hidden_at,
    comment.deleted_at,
    comment.created_at,
    COALESCE(member.comments_restricted, FALSE) AS author_restricted
FROM community_comments comment
LEFT JOIN user_profiles profile ON profile.subject = comment.author_sub
LEFT JOIN community_member_states member ON member.user_sub = comment.author_sub
WHERE NOT sqlc.arg(has_cursor)::boolean
   OR (comment.created_at, comment.id) < (
       sqlc.arg(cursor_created_at)::timestamptz,
       sqlc.arg(cursor_id)::text
   )
ORDER BY comment.created_at DESC, comment.id DESC
LIMIT sqlc.arg(page_limit);

-- name: SetCommunityCommentRestriction :one
INSERT INTO community_member_states (
    user_sub,
    comments_restricted,
    restricted_at,
    restricted_by_sub
)
VALUES (
    sqlc.arg(user_sub),
    sqlc.arg(restricted),
    CASE WHEN sqlc.arg(restricted)::boolean THEN CURRENT_TIMESTAMP ELSE NULL END,
    CASE
        WHEN sqlc.arg(restricted)::boolean THEN sqlc.arg(restricted_by_sub)::text
        ELSE NULL::text
    END
)
ON CONFLICT (user_sub) DO UPDATE
SET comments_restricted = EXCLUDED.comments_restricted,
    restricted_at = EXCLUDED.restricted_at,
    restricted_by_sub = EXCLUDED.restricted_by_sub
RETURNING comments_restricted;

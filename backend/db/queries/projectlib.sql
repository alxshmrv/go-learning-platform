-- name: InsertProjectLibraryProject :one
INSERT INTO project_library_projects (
    id, source_kind, source_url, title, description, difficulty,
    topics, technologies, practices, current_snapshot_id
)
VALUES (
    sqlc.arg(id), sqlc.arg(source_kind), sqlc.narg(source_url), sqlc.arg(title), sqlc.arg(description),
    sqlc.arg(difficulty), sqlc.arg(topics), sqlc.arg(technologies), sqlc.arg(practices),
    sqlc.arg(current_snapshot_id)
)
RETURNING id;

-- name: InsertProjectLibrarySnapshot :one
INSERT INTO project_library_snapshots (
    id, project_id, ordinal, commit_sha, source_object_key
)
VALUES (
    sqlc.arg(id), sqlc.arg(project_id), sqlc.arg(ordinal), sqlc.narg(commit_sha), sqlc.arg(source_object_key)
)
RETURNING id;

-- name: InsertProjectLibraryFile :one
INSERT INTO project_library_files (
    snapshot_id, path, object_key, size_bytes, content_sha256,
    language, line_count, viewable, is_readme
)
VALUES (
    sqlc.arg(snapshot_id), sqlc.arg(path), sqlc.arg(object_key), sqlc.arg(size_bytes), sqlc.arg(content_sha256),
    sqlc.arg(language), sqlc.arg(line_count), sqlc.arg(viewable), sqlc.arg(is_readme)
)
RETURNING path;

-- name: LockProjectLibraryProject :one
SELECT source_kind, source_url
FROM project_library_projects
WHERE id = $1
FOR UPDATE;

-- name: NextProjectLibrarySnapshotOrdinal :one
SELECT COALESCE(MAX(ordinal), 0)::integer + 1
FROM project_library_snapshots
WHERE project_id = $1;

-- name: SetProjectLibraryCurrentSnapshot :one
UPDATE project_library_projects
SET current_snapshot_id = sqlc.arg(snapshot_id),
    updated_at = CURRENT_TIMESTAMP
WHERE id = sqlc.arg(project_id)
RETURNING id;

-- name: GetProjectLibrarySource :one
SELECT source_kind, source_url
FROM project_library_projects
WHERE id = $1;

-- name: ListProjectLibraryProjects :many
SELECT
    project.id,
    project.source_kind,
    project.source_url,
    project.title,
    project.description,
    project.difficulty,
    project.topics,
    project.technologies,
    project.practices,
    project.current_snapshot_id,
    project.created_at,
    snapshot.id AS snapshot_id,
    snapshot.ordinal,
    snapshot.commit_sha,
    snapshot.source_object_key,
    snapshot.created_at AS snapshot_created_at
FROM project_library_projects project
JOIN project_library_snapshots snapshot ON snapshot.id = project.current_snapshot_id
WHERE (
        sqlc.arg(search_query)::text = ''
        OR position(
            sqlc.arg(search_query)::text IN lower(concat_ws(
                ' ', project.title, project.description,
                array_to_string(project.topics, ' '),
                array_to_string(project.technologies, ' '),
                array_to_string(project.practices, ' ')
            ))
        ) > 0
    )
  AND (
        cardinality(sqlc.arg(difficulties)::text[]) = 0
        OR project.difficulty = ANY(sqlc.arg(difficulties)::text[])
    )
  AND (
        cardinality(sqlc.arg(topics)::text[]) = 0
        OR EXISTS (
            SELECT 1 FROM unnest(project.topics) value
            WHERE lower(value) = ANY(sqlc.arg(topics)::text[])
        )
    )
  AND (
        cardinality(sqlc.arg(technologies)::text[]) = 0
        OR EXISTS (
            SELECT 1 FROM unnest(project.technologies) value
            WHERE lower(value) = ANY(sqlc.arg(technologies)::text[])
        )
    )
  AND (
        cardinality(sqlc.arg(practices)::text[]) = 0
        OR EXISTS (
            SELECT 1 FROM unnest(project.practices) value
            WHERE lower(value) = ANY(sqlc.arg(practices)::text[])
        )
    )
  AND (
        NOT sqlc.arg(has_cursor)::boolean
        OR (project.created_at, project.id) < (
            sqlc.arg(cursor_created_at)::timestamptz,
            sqlc.arg(cursor_id)::text
        )
    )
ORDER BY project.created_at DESC, project.id DESC
LIMIT sqlc.arg(page_limit);

-- name: GetProjectLibraryProject :one
SELECT
    project.id,
    project.source_kind,
    project.source_url,
    project.title,
    project.description,
    project.difficulty,
    project.topics,
    project.technologies,
    project.practices,
    project.current_snapshot_id,
    project.created_at,
    snapshot.id AS snapshot_id,
    snapshot.ordinal,
    snapshot.commit_sha,
    snapshot.source_object_key,
    snapshot.created_at AS snapshot_created_at
FROM project_library_projects project
JOIN project_library_snapshots snapshot
  ON snapshot.project_id = project.id
 AND snapshot.id = CASE
        WHEN sqlc.arg(snapshot_id)::text = '' THEN project.current_snapshot_id
        ELSE sqlc.arg(snapshot_id)::text
    END
WHERE project.id = sqlc.arg(project_id);

-- name: ListProjectLibrarySnapshots :many
SELECT id, project_id, ordinal, commit_sha, source_object_key, created_at
FROM project_library_snapshots
WHERE project_id = $1
ORDER BY ordinal DESC;

-- name: ListProjectLibraryFiles :many
SELECT snapshot_id, path, object_key, size_bytes, content_sha256, language, line_count, viewable, is_readme
FROM project_library_files
WHERE snapshot_id = $1
ORDER BY path;

-- name: GetProjectLibraryFile :one
SELECT
    file.snapshot_id,
    file.path,
    file.object_key,
    file.size_bytes,
    file.content_sha256,
    file.language,
    file.line_count,
    file.viewable,
    file.is_readme
FROM project_library_projects project
JOIN project_library_snapshots snapshot ON snapshot.project_id = project.id
JOIN project_library_files file ON file.snapshot_id = snapshot.id
WHERE project.id = sqlc.arg(project_id)
  AND snapshot.id = sqlc.arg(snapshot_id)
  AND file.path = sqlc.arg(path);

-- name: ListProjectLibraryAnnotations :many
SELECT id, project_id, target_kind, snapshot_id, file_path, line_start, line_end, body, created_at
FROM project_library_annotations
WHERE project_id = sqlc.arg(project_id)
  AND (
      target_kind = 'project'
      OR snapshot_id = sqlc.arg(snapshot_id)
  )
ORDER BY created_at, id;

-- name: InsertProjectLibraryAnnotation :one
INSERT INTO project_library_annotations (
    id, project_id, target_kind, snapshot_id, file_path, line_start, line_end, body
)
VALUES (
    sqlc.arg(id), sqlc.arg(project_id), sqlc.arg(target_kind), sqlc.narg(snapshot_id),
    sqlc.narg(file_path), sqlc.narg(line_start), sqlc.narg(line_end), sqlc.arg(body)
)
RETURNING id, project_id, target_kind, snapshot_id, file_path, line_start, line_end, body, created_at;

-- name: DeleteProjectLibraryAnnotation :one
DELETE FROM project_library_annotations
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
RETURNING id;

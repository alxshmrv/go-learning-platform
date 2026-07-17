-- +goose Up
CREATE TABLE project_library_projects (
    id TEXT PRIMARY KEY,
    source_kind TEXT NOT NULL,
    source_url TEXT,
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    difficulty TEXT NOT NULL,
    topics TEXT[] NOT NULL,
    technologies TEXT[] NOT NULL DEFAULT '{}',
    practices TEXT[] NOT NULL DEFAULT '{}',
    current_snapshot_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT project_library_projects_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT project_library_projects_source CHECK (
        (source_kind = 'github' AND source_url ~ '^https://github[.]com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$')
        OR (source_kind = 'zip' AND source_url IS NULL)
    ),
    CONSTRAINT project_library_projects_title CHECK (char_length(btrim(title)) BETWEEN 1 AND 120),
    CONSTRAINT project_library_projects_description CHECK (char_length(btrim(description)) BETWEEN 1 AND 2000),
    CONSTRAINT project_library_projects_difficulty CHECK (difficulty IN ('beginner', 'intermediate', 'advanced')),
    CONSTRAINT project_library_projects_topics CHECK (cardinality(topics) BETWEEN 1 AND 12),
    CONSTRAINT project_library_projects_technologies CHECK (cardinality(technologies) BETWEEN 0 AND 12),
    CONSTRAINT project_library_projects_practices CHECK (cardinality(practices) BETWEEN 0 AND 12)
);

CREATE TABLE project_library_snapshots (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES project_library_projects(id) ON DELETE RESTRICT,
    ordinal INTEGER NOT NULL,
    commit_sha TEXT,
    source_object_key TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT project_library_snapshots_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT project_library_snapshots_ordinal CHECK (ordinal > 0),
    CONSTRAINT project_library_snapshots_commit CHECK (commit_sha IS NULL OR commit_sha ~ '^[0-9a-f]{40}$'),
    CONSTRAINT project_library_snapshots_source_key CHECK (btrim(source_object_key) <> ''),
    CONSTRAINT project_library_snapshots_project_ordinal UNIQUE (project_id, ordinal),
    CONSTRAINT project_library_snapshots_project_id_id UNIQUE (project_id, id)
);

ALTER TABLE project_library_projects
    ADD CONSTRAINT project_library_projects_current_snapshot
    FOREIGN KEY (id, current_snapshot_id)
    REFERENCES project_library_snapshots(project_id, id)
    ON DELETE RESTRICT
    DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE project_library_files (
    snapshot_id TEXT NOT NULL REFERENCES project_library_snapshots(id) ON DELETE RESTRICT,
    path TEXT NOT NULL,
    object_key TEXT NOT NULL UNIQUE,
    size_bytes BIGINT NOT NULL,
    content_sha256 TEXT NOT NULL,
    language TEXT NOT NULL,
    line_count INTEGER NOT NULL,
    viewable BOOLEAN NOT NULL,
    is_readme BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (snapshot_id, path),
    CONSTRAINT project_library_files_path CHECK (
        char_length(path) BETWEEN 1 AND 240
        AND path !~ '(^/|\\|(^|/)[.][.]?(/|$)|^[A-Za-z]:)'
    ),
    CONSTRAINT project_library_files_size CHECK (size_bytes BETWEEN 0 AND 5242880),
    CONSTRAINT project_library_files_sha CHECK (content_sha256 ~ '^[0-9a-f]{64}$'),
    CONSTRAINT project_library_files_language CHECK (btrim(language) <> ''),
    CONSTRAINT project_library_files_lines CHECK (line_count >= 1)
);

CREATE UNIQUE INDEX project_library_files_one_readme
    ON project_library_files (snapshot_id)
    WHERE is_readme;

CREATE TABLE project_library_annotations (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES project_library_projects(id) ON DELETE RESTRICT,
    target_kind TEXT NOT NULL,
    snapshot_id TEXT,
    file_path TEXT,
    line_start INTEGER,
    line_end INTEGER,
    body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT project_library_annotations_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT project_library_annotations_body CHECK (char_length(btrim(body)) BETWEEN 1 AND 4000),
    CONSTRAINT project_library_annotations_target CHECK (
        (target_kind = 'project' AND snapshot_id IS NULL AND file_path IS NULL AND line_start IS NULL AND line_end IS NULL)
        OR (target_kind = 'file' AND snapshot_id IS NOT NULL AND file_path IS NOT NULL AND line_start IS NULL AND line_end IS NULL)
        OR (target_kind = 'line' AND snapshot_id IS NOT NULL AND file_path IS NOT NULL AND line_start >= 1 AND line_end >= line_start)
    ),
    FOREIGN KEY (project_id, snapshot_id)
        REFERENCES project_library_snapshots(project_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (snapshot_id, file_path)
        REFERENCES project_library_files(snapshot_id, path) ON DELETE RESTRICT
);

CREATE INDEX project_library_projects_catalog
    ON project_library_projects (created_at DESC, id DESC);

CREATE INDEX project_library_annotations_project
    ON project_library_annotations (project_id, created_at, id);

-- +goose StatementBegin
CREATE FUNCTION protect_project_library_immutable_rows()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_TABLE_NAME IN ('project_library_snapshots', 'project_library_files') THEN
        RAISE EXCEPTION 'project snapshot rows are immutable';
    END IF;

    IF TG_TABLE_NAME = 'project_library_projects' THEN
        IF TG_OP = 'DELETE' THEN
            RAISE EXCEPTION 'project identity cannot be deleted';
        END IF;
        IF NEW.id IS DISTINCT FROM OLD.id
            OR NEW.source_kind IS DISTINCT FROM OLD.source_kind
            OR NEW.source_url IS DISTINCT FROM OLD.source_url
            OR NEW.title IS DISTINCT FROM OLD.title
            OR NEW.description IS DISTINCT FROM OLD.description
            OR NEW.difficulty IS DISTINCT FROM OLD.difficulty
            OR NEW.topics IS DISTINCT FROM OLD.topics
            OR NEW.technologies IS DISTINCT FROM OLD.technologies
            OR NEW.practices IS DISTINCT FROM OLD.practices
            OR NEW.created_at IS DISTINCT FROM OLD.created_at
        THEN
            RAISE EXCEPTION 'project identity and metadata are immutable';
        END IF;
    END IF;

    IF TG_TABLE_NAME = 'project_library_annotations' AND TG_OP = 'UPDATE' THEN
        RAISE EXCEPTION 'project annotations are replace-only';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER project_library_projects_immutable
BEFORE UPDATE OR DELETE ON project_library_projects
FOR EACH ROW EXECUTE FUNCTION protect_project_library_immutable_rows();

CREATE TRIGGER project_library_snapshots_immutable
BEFORE UPDATE OR DELETE ON project_library_snapshots
FOR EACH ROW EXECUTE FUNCTION protect_project_library_immutable_rows();

CREATE TRIGGER project_library_files_immutable
BEFORE UPDATE OR DELETE ON project_library_files
FOR EACH ROW EXECUTE FUNCTION protect_project_library_immutable_rows();

CREATE TRIGGER project_library_annotations_no_update
BEFORE UPDATE ON project_library_annotations
FOR EACH ROW EXECUTE FUNCTION protect_project_library_immutable_rows();

ALTER TABLE community_comments
    DROP CONSTRAINT community_comments_target_kind,
    ADD CONSTRAINT community_comments_target_kind CHECK (target_kind IN ('lesson', 'task', 'project')),
    ADD COLUMN project_target_id TEXT GENERATED ALWAYS AS (
        CASE WHEN target_kind = 'project' THEN target_id ELSE NULL END
    ) STORED,
    ADD CONSTRAINT community_comments_project_target
        FOREIGN KEY (project_target_id) REFERENCES project_library_projects(id) ON DELETE RESTRICT;

GRANT SELECT, INSERT, UPDATE ON TABLE project_library_projects TO platform_app;
GRANT SELECT, INSERT ON TABLE project_library_snapshots, project_library_files TO platform_app;
GRANT SELECT, INSERT, DELETE ON TABLE project_library_annotations TO platform_app;

-- +goose Down
-- Project snapshots, annotations and project comments are durable data. Refuse destructive rollback after use.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM project_library_projects)
        OR EXISTS (SELECT 1 FROM community_comments WHERE target_kind = 'project')
    THEN
        RAISE EXCEPTION 'cannot safely downgrade project library with data';
    END IF;
END;
$$;
-- +goose StatementEnd

ALTER TABLE community_comments
    DROP CONSTRAINT community_comments_project_target,
    DROP COLUMN project_target_id,
    DROP CONSTRAINT community_comments_target_kind,
    ADD CONSTRAINT community_comments_target_kind CHECK (target_kind IN ('lesson', 'task'));

DROP TRIGGER project_library_annotations_no_update ON project_library_annotations;
DROP TRIGGER project_library_files_immutable ON project_library_files;
DROP TRIGGER project_library_snapshots_immutable ON project_library_snapshots;
DROP TRIGGER project_library_projects_immutable ON project_library_projects;
DROP FUNCTION protect_project_library_immutable_rows();
DROP TABLE project_library_annotations;
DROP TABLE project_library_files;
ALTER TABLE project_library_projects DROP CONSTRAINT project_library_projects_current_snapshot;
DROP TABLE project_library_snapshots;
DROP TABLE project_library_projects;

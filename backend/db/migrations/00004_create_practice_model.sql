-- +goose Up
CREATE TABLE practice_tasks (
    id TEXT PRIMARY KEY,
    lesson_id TEXT NOT NULL REFERENCES lessons(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT practice_tasks_id_not_blank CHECK (btrim(id) <> '')
);

CREATE TABLE practice_task_versions (
    id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES practice_tasks(id) ON DELETE RESTRICT,
    status TEXT NOT NULL,
    is_working BOOLEAN NOT NULL,
    version_number INTEGER,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    instructions TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1,
    source_revision INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    published_at TIMESTAMPTZ,
    CONSTRAINT practice_task_versions_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT practice_task_versions_status CHECK (status IN ('draft', 'publishing', 'published')),
    CONSTRAINT practice_task_versions_kind CHECK (kind IN ('stdout', 'go_test')),
    CONSTRAINT practice_task_versions_title_length CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT practice_task_versions_instructions_length CHECK (
        octet_length(instructions) BETWEEN 1 AND 16384
    ),
    CONSTRAINT practice_task_versions_revision_positive CHECK (revision > 0),
    CONSTRAINT practice_task_versions_source_revision_positive CHECK (
        source_revision IS NULL OR source_revision > 0
    ),
    CONSTRAINT practice_task_versions_shape CHECK (
        (
            is_working
            AND status = 'draft'
            AND version_number IS NULL
            AND source_revision IS NULL
            AND published_at IS NULL
        )
        OR (
            NOT is_working
            AND status = 'publishing'
            AND version_number > 0
            AND source_revision > 0
            AND published_at IS NULL
        )
        OR (
            NOT is_working
            AND status = 'published'
            AND version_number > 0
            AND source_revision > 0
            AND published_at IS NOT NULL
        )
    ),
    CONSTRAINT practice_task_versions_id_task_unique UNIQUE (id, task_id)
);

CREATE UNIQUE INDEX practice_task_versions_one_working
    ON practice_task_versions (task_id)
    WHERE is_working;

CREATE UNIQUE INDEX practice_task_versions_number_unique
    ON practice_task_versions (task_id, version_number)
    WHERE version_number IS NOT NULL;

CREATE INDEX practice_task_versions_latest_published
    ON practice_task_versions (task_id, version_number DESC)
    WHERE status = 'published';

CREATE TABLE practice_task_files (
    id TEXT PRIMARY KEY,
    task_version_id TEXT NOT NULL REFERENCES practice_task_versions(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    path TEXT NOT NULL,
    starter TEXT NOT NULL,
    solution TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT practice_task_files_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT practice_task_files_position_non_negative CHECK (position >= 0),
    CONSTRAINT practice_task_files_path_length CHECK (char_length(path) BETWEEN 1 AND 128),
    CONSTRAINT practice_task_files_starter_size CHECK (octet_length(starter) <= 32768),
    CONSTRAINT practice_task_files_solution_size CHECK (octet_length(solution) <= 32768),
    CONSTRAINT practice_task_files_position_unique UNIQUE (task_version_id, position),
    CONSTRAINT practice_task_files_path_unique UNIQUE (task_version_id, path)
);

CREATE TABLE practice_task_checks (
    id TEXT PRIMARY KEY,
    task_version_id TEXT NOT NULL REFERENCES practice_task_versions(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    kind TEXT NOT NULL,
    stdin TEXT,
    expected_output TEXT,
    file_path TEXT,
    source TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT practice_task_checks_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT practice_task_checks_position_non_negative CHECK (position >= 0),
    CONSTRAINT practice_task_checks_kind CHECK (kind IN ('stdout', 'go_test')),
    CONSTRAINT practice_task_checks_stdin_size CHECK (stdin IS NULL OR octet_length(stdin) <= 8192),
    CONSTRAINT practice_task_checks_expected_size CHECK (
        expected_output IS NULL OR octet_length(expected_output) <= 65536
    ),
    CONSTRAINT practice_task_checks_path_length CHECK (
        file_path IS NULL OR char_length(file_path) BETWEEN 1 AND 128
    ),
    CONSTRAINT practice_task_checks_source_size CHECK (source IS NULL OR octet_length(source) <= 65536),
    CONSTRAINT practice_task_checks_shape CHECK (
        (
            kind = 'stdout'
            AND stdin IS NOT NULL AND expected_output IS NOT NULL
            AND file_path IS NULL AND source IS NULL
        )
        OR (
            kind = 'go_test'
            AND stdin IS NULL AND expected_output IS NULL
            AND file_path IS NOT NULL AND source IS NOT NULL
        )
    ),
    CONSTRAINT practice_task_checks_position_unique UNIQUE (task_version_id, position)
);

CREATE UNIQUE INDEX practice_task_checks_file_unique
    ON practice_task_checks (task_version_id, file_path)
    WHERE file_path IS NOT NULL;

ALTER TABLE lesson_blocks
    DROP CONSTRAINT lesson_blocks_kind,
    DROP CONSTRAINT lesson_blocks_body_shape,
    DROP CONSTRAINT lesson_blocks_shape,
    ADD COLUMN task_id TEXT REFERENCES practice_tasks(id) ON DELETE RESTRICT,
    ADD COLUMN task_version_id TEXT,
    ADD CONSTRAINT lesson_blocks_task_version_fk FOREIGN KEY (task_version_id, task_id)
        REFERENCES practice_task_versions(id, task_id) ON DELETE RESTRICT,
    ADD CONSTRAINT lesson_blocks_kind CHECK (
        kind IN ('markdown', 'code', 'callout', 'csharp_comparison', 'table', 'image', 'video', 'practice')
    ),
    ADD CONSTRAINT lesson_blocks_body_shape CHECK (
        (kind IN ('markdown', 'code', 'callout', 'csharp_comparison', 'table') AND btrim(body) <> '')
        OR (kind IN ('image', 'video', 'practice') AND body = '')
    ),
    ADD CONSTRAINT lesson_blocks_shape CHECK (
        (
            kind = 'code'
            AND language IS NOT NULL AND btrim(language) <> ''
            AND callout_tone IS NULL AND asset_id IS NULL AND image_alt IS NULL
            AND video_provider IS NULL AND video_id IS NULL
            AND task_id IS NULL AND task_version_id IS NULL
        )
        OR (
            kind = 'callout'
            AND language IS NULL AND callout_tone IN ('info', 'warning', 'important')
            AND asset_id IS NULL AND image_alt IS NULL
            AND video_provider IS NULL AND video_id IS NULL
            AND task_id IS NULL AND task_version_id IS NULL
        )
        OR (
            kind IN ('markdown', 'csharp_comparison', 'table')
            AND language IS NULL AND callout_tone IS NULL
            AND asset_id IS NULL AND image_alt IS NULL
            AND video_provider IS NULL AND video_id IS NULL
            AND task_id IS NULL AND task_version_id IS NULL
        )
        OR (
            kind = 'image'
            AND language IS NULL AND callout_tone IS NULL
            AND asset_id IS NOT NULL AND image_alt IS NOT NULL
            AND video_provider IS NULL AND video_id IS NULL
            AND task_id IS NULL AND task_version_id IS NULL
        )
        OR (
            kind = 'video'
            AND language IS NULL AND callout_tone IS NULL
            AND asset_id IS NULL AND image_alt IS NULL
            AND video_provider = 'youtube' AND video_id IS NOT NULL
            AND task_id IS NULL AND task_version_id IS NULL
        )
        OR (
            kind = 'practice'
            AND title IS NULL AND language IS NULL AND callout_tone IS NULL
            AND asset_id IS NULL AND image_alt IS NULL
            AND video_provider IS NULL AND video_id IS NULL
            AND task_id IS NOT NULL
        )
    );

-- +goose StatementBegin
CREATE FUNCTION validate_practice_lesson_block()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    parent_lesson_id TEXT;
    parent_status TEXT;
    parent_is_working BOOLEAN;
    owner_lesson_id TEXT;
    task_version_status TEXT;
BEGIN
    IF NEW.kind <> 'practice' THEN
        RETURN NEW;
    END IF;

    SELECT lv.lesson_id, lv.status, lv.is_working
    INTO parent_lesson_id, parent_status, parent_is_working
    FROM lesson_versions lv
    WHERE lv.id = NEW.lesson_version_id;

    SELECT lesson_id INTO owner_lesson_id
    FROM practice_tasks
    WHERE id = NEW.task_id;

    IF owner_lesson_id IS NULL OR owner_lesson_id <> parent_lesson_id THEN
        RAISE EXCEPTION 'practice task % does not belong to lesson %', NEW.task_id, parent_lesson_id
            USING ERRCODE = '23514';
    END IF;

    IF parent_is_working AND NEW.task_version_id IS NOT NULL THEN
        RAISE EXCEPTION 'working lesson block cannot reference a published task version'
            USING ERRCODE = '23514';
    END IF;

    IF NOT parent_is_working THEN
        IF NEW.task_version_id IS NULL THEN
            RAISE EXCEPTION 'published lesson block requires a task version'
                USING ERRCODE = '23514';
        END IF;

        SELECT status INTO task_version_status
        FROM practice_task_versions
        WHERE id = NEW.task_version_id AND task_id = NEW.task_id;

        IF task_version_status IS NULL
            OR (parent_status = 'published' AND task_version_status <> 'published')
            OR (parent_status = 'publishing' AND task_version_status NOT IN ('publishing', 'published'))
        THEN
            RAISE EXCEPTION 'task version % is not publishable with lesson version %', NEW.task_version_id, NEW.lesson_version_id
                USING ERRCODE = '23514';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER lesson_blocks_practice_shape
BEFORE INSERT OR UPDATE ON lesson_blocks
FOR EACH ROW
EXECUTE FUNCTION validate_practice_lesson_block();

-- +goose StatementBegin
CREATE FUNCTION reject_published_practice_task_version_change()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.status = 'published' THEN
        RAISE EXCEPTION 'published practice task version % is immutable', OLD.id
            USING ERRCODE = '55000';
    END IF;
    RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER practice_task_versions_immutable
BEFORE UPDATE OR DELETE ON practice_task_versions
FOR EACH ROW
EXECUTE FUNCTION reject_published_practice_task_version_change();

-- +goose StatementBegin
CREATE FUNCTION reject_published_practice_task_child_change()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    source_version_id TEXT;
    target_version_id TEXT;
    source_status TEXT;
    target_status TEXT;
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') THEN
        source_version_id := OLD.task_version_id;
        SELECT status INTO source_status FROM practice_task_versions WHERE id = source_version_id;
    END IF;

    IF TG_OP IN ('INSERT', 'UPDATE') THEN
        target_version_id := NEW.task_version_id;
        SELECT status INTO target_status FROM practice_task_versions WHERE id = target_version_id;
    END IF;

    IF source_status = 'published' OR target_status = 'published' THEN
        RAISE EXCEPTION 'children of published practice task version % are immutable', COALESCE(source_version_id, target_version_id)
            USING ERRCODE = '55000';
    END IF;
    RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER practice_task_files_immutable
BEFORE INSERT OR UPDATE OR DELETE ON practice_task_files
FOR EACH ROW
EXECUTE FUNCTION reject_published_practice_task_child_change();

CREATE TRIGGER practice_task_checks_immutable
BEFORE INSERT OR UPDATE OR DELETE ON practice_task_checks
FOR EACH ROW
EXECUTE FUNCTION reject_published_practice_task_child_change();

-- +goose StatementBegin
CREATE FUNCTION reject_committed_publishing_practice_task_version()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM practice_task_versions WHERE id = NEW.id AND status = 'publishing'
    ) THEN
        RAISE EXCEPTION 'practice task version % cannot remain in publishing state at commit', NEW.id
            USING ERRCODE = '23514';
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER practice_task_versions_no_committed_publishing
AFTER INSERT OR UPDATE ON practice_task_versions
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW
EXECUTE FUNCTION reject_committed_publishing_practice_task_version();

CREATE TABLE practice_task_states (
    user_sub TEXT NOT NULL,
    task_id TEXT NOT NULL REFERENCES practice_tasks(id) ON DELETE RESTRICT,
    task_version_id TEXT NOT NULL,
    files JSONB NOT NULL,
    last_result JSONB,
    attempts INTEGER NOT NULL DEFAULT 0,
    solution_viewed BOOLEAN NOT NULL DEFAULT FALSE,
    completed BOOLEAN NOT NULL DEFAULT FALSE,
    completed_task_version_id TEXT,
    first_succeeded_at TIMESTAMPTZ,
    last_succeeded_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_sub, task_id),
    CONSTRAINT practice_task_states_user_sub_not_blank CHECK (btrim(user_sub) <> ''),
    CONSTRAINT practice_task_states_version_fk FOREIGN KEY (task_version_id, task_id)
        REFERENCES practice_task_versions(id, task_id) ON DELETE RESTRICT,
    CONSTRAINT practice_task_states_completed_version_fk FOREIGN KEY (completed_task_version_id, task_id)
        REFERENCES practice_task_versions(id, task_id) ON DELETE RESTRICT,
    CONSTRAINT practice_task_states_files_array CHECK (jsonb_typeof(files) = 'array'),
    CONSTRAINT practice_task_states_result_object CHECK (
        last_result IS NULL OR jsonb_typeof(last_result) = 'object'
    ),
    CONSTRAINT practice_task_states_attempts_non_negative CHECK (attempts >= 0),
    CONSTRAINT practice_task_states_completion_shape CHECK (
        (
            completed
            AND completed_task_version_id IS NOT NULL
            AND first_succeeded_at IS NOT NULL
            AND last_succeeded_at IS NOT NULL
        )
        OR (
            NOT completed
            AND completed_task_version_id IS NULL
            AND first_succeeded_at IS NULL
            AND last_succeeded_at IS NULL
        )
    )
);

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE
    practice_tasks,
    practice_task_versions,
    practice_task_files,
    practice_task_checks,
    practice_task_states
TO platform_app;

-- +goose Down
-- Stage 3B stores user code/progress and immutable published task versions.
-- Downgrade is safe only while no practice data exists.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM lesson_blocks WHERE kind = 'practice')
        OR EXISTS (SELECT 1 FROM practice_task_states)
        OR EXISTS (SELECT 1 FROM practice_task_versions)
        OR EXISTS (SELECT 1 FROM practice_tasks)
    THEN
        RAISE EXCEPTION 'cannot safely downgrade practice model with task or user data';
    END IF;
END;
$$;
-- +goose StatementEnd

DROP TABLE practice_task_states;

DROP TRIGGER lesson_blocks_practice_shape ON lesson_blocks;
DROP FUNCTION validate_practice_lesson_block();

ALTER TABLE lesson_blocks
    DROP CONSTRAINT lesson_blocks_kind,
    DROP CONSTRAINT lesson_blocks_body_shape,
    DROP CONSTRAINT lesson_blocks_shape,
    DROP CONSTRAINT lesson_blocks_task_version_fk,
    DROP COLUMN task_version_id,
    DROP COLUMN task_id,
    ADD CONSTRAINT lesson_blocks_kind CHECK (
        kind IN ('markdown', 'code', 'callout', 'csharp_comparison', 'table', 'image', 'video')
    ),
    ADD CONSTRAINT lesson_blocks_body_shape CHECK (
        (kind IN ('markdown', 'code', 'callout', 'csharp_comparison', 'table') AND btrim(body) <> '')
        OR (kind IN ('image', 'video') AND body = '')
    ),
    ADD CONSTRAINT lesson_blocks_shape CHECK (
        (
            kind = 'code'
            AND language IS NOT NULL AND btrim(language) <> ''
            AND callout_tone IS NULL AND asset_id IS NULL AND image_alt IS NULL
            AND video_provider IS NULL AND video_id IS NULL
        )
        OR (
            kind = 'callout'
            AND language IS NULL AND callout_tone IN ('info', 'warning', 'important')
            AND asset_id IS NULL AND image_alt IS NULL
            AND video_provider IS NULL AND video_id IS NULL
        )
        OR (
            kind IN ('markdown', 'csharp_comparison', 'table')
            AND language IS NULL AND callout_tone IS NULL
            AND asset_id IS NULL AND image_alt IS NULL
            AND video_provider IS NULL AND video_id IS NULL
        )
        OR (
            kind = 'image'
            AND language IS NULL AND callout_tone IS NULL
            AND asset_id IS NOT NULL AND image_alt IS NOT NULL
            AND video_provider IS NULL AND video_id IS NULL
        )
        OR (
            kind = 'video'
            AND language IS NULL AND callout_tone IS NULL
            AND asset_id IS NULL AND image_alt IS NULL
            AND video_provider = 'youtube' AND video_id IS NOT NULL
        )
    );

DROP TABLE practice_task_checks;
DROP TABLE practice_task_files;
DROP TABLE practice_task_versions;
DROP TABLE practice_tasks;
DROP FUNCTION reject_committed_publishing_practice_task_version();
DROP FUNCTION reject_published_practice_task_child_change();
DROP FUNCTION reject_published_practice_task_version_change();

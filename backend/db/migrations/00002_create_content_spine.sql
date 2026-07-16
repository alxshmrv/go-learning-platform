-- +goose Up
CREATE TABLE courses (
    id TEXT PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    position INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT courses_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT courses_slug_not_blank CHECK (btrim(slug) <> ''),
    CONSTRAINT courses_title_length CHECK (char_length(btrim(title)) BETWEEN 1 AND 160),
    CONSTRAINT courses_position_non_negative CHECK (position >= 0)
);

CREATE UNIQUE INDEX courses_singleton ON courses ((TRUE));

CREATE TABLE course_sections (
    id TEXT PRIMARY KEY,
    course_id TEXT NOT NULL REFERENCES courses(id) ON DELETE RESTRICT,
    title TEXT NOT NULL,
    position INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT course_sections_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT course_sections_title_length CHECK (char_length(btrim(title)) BETWEEN 1 AND 160),
    CONSTRAINT course_sections_position_non_negative CHECK (position >= 0),
    CONSTRAINT course_sections_position_unique UNIQUE (course_id, position)
);

CREATE TABLE course_modules (
    id TEXT PRIMARY KEY,
    section_id TEXT NOT NULL REFERENCES course_sections(id) ON DELETE RESTRICT,
    title TEXT NOT NULL,
    position INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT course_modules_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT course_modules_title_length CHECK (char_length(btrim(title)) BETWEEN 1 AND 160),
    CONSTRAINT course_modules_position_non_negative CHECK (position >= 0),
    CONSTRAINT course_modules_position_unique UNIQUE (section_id, position)
);

CREATE TABLE lessons (
    id TEXT PRIMARY KEY,
    module_id TEXT NOT NULL REFERENCES course_modules(id) ON DELETE RESTRICT,
    slug TEXT NOT NULL UNIQUE,
    position INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT lessons_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT lessons_slug_not_blank CHECK (btrim(slug) <> ''),
    CONSTRAINT lessons_position_non_negative CHECK (position >= 0),
    CONSTRAINT lessons_position_unique UNIQUE (module_id, position)
);

CREATE TABLE lesson_versions (
    id TEXT PRIMARY KEY,
    lesson_id TEXT NOT NULL REFERENCES lessons(id) ON DELETE RESTRICT,
    status TEXT NOT NULL,
    is_working BOOLEAN NOT NULL,
    version_number INTEGER,
    title TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    revision INTEGER NOT NULL DEFAULT 1,
    source_revision INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    published_at TIMESTAMPTZ,
    CONSTRAINT lesson_versions_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT lesson_versions_status CHECK (status IN ('draft', 'preview', 'publishing', 'published')),
    CONSTRAINT lesson_versions_title_length CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT lesson_versions_summary_length CHECK (char_length(summary) <= 500),
    CONSTRAINT lesson_versions_revision_positive CHECK (revision > 0),
    CONSTRAINT lesson_versions_source_revision_positive CHECK (source_revision IS NULL OR source_revision > 0),
    CONSTRAINT lesson_versions_shape CHECK (
        (
            is_working
            AND status IN ('draft', 'preview')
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
    )
);

CREATE UNIQUE INDEX lesson_versions_one_working
    ON lesson_versions (lesson_id)
    WHERE is_working;

CREATE UNIQUE INDEX lesson_versions_number_unique
    ON lesson_versions (lesson_id, version_number)
    WHERE version_number IS NOT NULL;

CREATE INDEX lesson_versions_latest_published
    ON lesson_versions (lesson_id, version_number DESC)
    WHERE status = 'published';

CREATE TABLE lesson_blocks (
    id TEXT PRIMARY KEY,
    lesson_version_id TEXT NOT NULL REFERENCES lesson_versions(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    kind TEXT NOT NULL,
    title TEXT,
    body TEXT NOT NULL,
    language TEXT,
    callout_tone TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT lesson_blocks_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT lesson_blocks_position_non_negative CHECK (position >= 0),
    CONSTRAINT lesson_blocks_kind CHECK (kind IN ('markdown', 'code', 'callout', 'csharp_comparison')),
    CONSTRAINT lesson_blocks_title_length CHECK (title IS NULL OR char_length(btrim(title)) BETWEEN 1 AND 160),
    CONSTRAINT lesson_blocks_body_not_blank CHECK (btrim(body) <> ''),
    CONSTRAINT lesson_blocks_shape CHECK (
        (kind = 'code' AND language IS NOT NULL AND btrim(language) <> '' AND callout_tone IS NULL)
        OR (kind = 'callout' AND language IS NULL AND callout_tone IN ('info', 'warning', 'important'))
        OR (kind IN ('markdown', 'csharp_comparison') AND language IS NULL AND callout_tone IS NULL)
    ),
    CONSTRAINT lesson_blocks_position_unique UNIQUE (lesson_version_id, position)
);

-- +goose StatementBegin
CREATE FUNCTION reject_published_lesson_version_change()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.status = 'published' THEN
        RAISE EXCEPTION 'published lesson version % is immutable', OLD.id
            USING ERRCODE = '55000';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER lesson_versions_immutable
BEFORE UPDATE OR DELETE ON lesson_versions
FOR EACH ROW
EXECUTE FUNCTION reject_published_lesson_version_change();

-- +goose StatementBegin
CREATE FUNCTION reject_published_lesson_block_change()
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
        source_version_id := OLD.lesson_version_id;
        SELECT status INTO source_status
        FROM lesson_versions
        WHERE id = source_version_id;
    END IF;

    IF TG_OP IN ('INSERT', 'UPDATE') THEN
        target_version_id := NEW.lesson_version_id;
        SELECT status INTO target_status
        FROM lesson_versions
        WHERE id = target_version_id;
    END IF;

    IF source_status = 'published' OR target_status = 'published' THEN
        RAISE EXCEPTION 'blocks of published lesson version % are immutable', COALESCE(source_version_id, target_version_id)
            USING ERRCODE = '55000';
    END IF;
    RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER lesson_blocks_immutable
BEFORE INSERT OR UPDATE OR DELETE ON lesson_blocks
FOR EACH ROW
EXECUTE FUNCTION reject_published_lesson_block_change();

-- +goose StatementBegin
CREATE FUNCTION reject_committed_publishing_version()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM lesson_versions
        WHERE id = NEW.id AND status = 'publishing'
    ) THEN
        RAISE EXCEPTION 'lesson version % cannot remain in publishing state at commit', NEW.id
            USING ERRCODE = '23514';
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER lesson_versions_no_committed_publishing
AFTER INSERT OR UPDATE ON lesson_versions
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW
EXECUTE FUNCTION reject_committed_publishing_version();

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE
    courses,
    course_sections,
    course_modules,
    lessons,
    lesson_versions,
    lesson_blocks
TO platform_app;

-- +goose Down
DROP TABLE lesson_blocks;
DROP TABLE lesson_versions;
DROP TABLE lessons;
DROP TABLE course_modules;
DROP TABLE course_sections;
DROP TABLE courses;
DROP FUNCTION reject_committed_publishing_version();
DROP FUNCTION reject_published_lesson_block_change();
DROP FUNCTION reject_published_lesson_version_change();

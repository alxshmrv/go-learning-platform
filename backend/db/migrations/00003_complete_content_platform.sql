-- +goose Up
ALTER TABLE courses
    ADD COLUMN revision INTEGER NOT NULL DEFAULT 1,
    ADD CONSTRAINT courses_revision_positive CHECK (revision > 0);

CREATE TABLE content_assets (
    id TEXT PRIMARY KEY,
    object_key TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL,
    byte_size BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT content_assets_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT content_assets_object_key_not_blank CHECK (btrim(object_key) <> ''),
    CONSTRAINT content_assets_content_type CHECK (content_type IN ('image/png', 'image/jpeg', 'image/webp')),
    CONSTRAINT content_assets_byte_size_positive CHECK (byte_size > 0 AND byte_size <= 5242880)
);

ALTER TABLE lesson_blocks
    DROP CONSTRAINT lesson_blocks_kind,
    DROP CONSTRAINT lesson_blocks_body_not_blank,
    DROP CONSTRAINT lesson_blocks_shape,
    ADD COLUMN asset_id TEXT REFERENCES content_assets(id) ON DELETE RESTRICT,
    ADD COLUMN image_alt TEXT,
    ADD COLUMN video_provider TEXT,
    ADD COLUMN video_id TEXT,
    ADD CONSTRAINT lesson_blocks_kind CHECK (
        kind IN ('markdown', 'code', 'callout', 'csharp_comparison', 'table', 'image', 'video')
    ),
    ADD CONSTRAINT lesson_blocks_body_shape CHECK (
        (kind IN ('markdown', 'code', 'callout', 'csharp_comparison', 'table') AND btrim(body) <> '')
        OR (kind IN ('image', 'video') AND body = '')
    ),
    ADD CONSTRAINT lesson_blocks_image_alt_length CHECK (
        image_alt IS NULL OR char_length(btrim(image_alt)) BETWEEN 1 AND 300
    ),
    ADD CONSTRAINT lesson_blocks_video_id_shape CHECK (
        video_id IS NULL OR video_id ~ '^[A-Za-z0-9_-]{11}$'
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

GRANT SELECT, INSERT ON TABLE content_assets TO platform_app;

-- +goose Down
-- Downgrade is safe only before Stage 2B assets or blocks are in use. Refuse to
-- pretend that object metadata or typed blocks can be restored after dropping.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM lesson_blocks WHERE kind IN ('table', 'image', 'video'))
        OR EXISTS (SELECT 1 FROM content_assets)
    THEN
        RAISE EXCEPTION 'cannot safely downgrade content platform with Stage 2B content';
    END IF;
END;
$$;
-- +goose StatementEnd

ALTER TABLE lesson_blocks
    DROP CONSTRAINT lesson_blocks_kind,
    DROP CONSTRAINT lesson_blocks_body_shape,
    DROP CONSTRAINT lesson_blocks_image_alt_length,
    DROP CONSTRAINT lesson_blocks_video_id_shape,
    DROP CONSTRAINT lesson_blocks_shape,
    DROP COLUMN asset_id,
    DROP COLUMN image_alt,
    DROP COLUMN video_provider,
    DROP COLUMN video_id,
    ADD CONSTRAINT lesson_blocks_kind CHECK (kind IN ('markdown', 'code', 'callout', 'csharp_comparison')),
    ADD CONSTRAINT lesson_blocks_body_not_blank CHECK (btrim(body) <> ''),
    ADD CONSTRAINT lesson_blocks_shape CHECK (
        (kind = 'code' AND language IS NOT NULL AND btrim(language) <> '' AND callout_tone IS NULL)
        OR (kind = 'callout' AND language IS NULL AND callout_tone IN ('info', 'warning', 'important'))
        OR (kind IN ('markdown', 'csharp_comparison') AND language IS NULL AND callout_tone IS NULL)
    );

DROP TABLE content_assets;

ALTER TABLE courses
    DROP CONSTRAINT courses_revision_positive,
    DROP COLUMN revision;

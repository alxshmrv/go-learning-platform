-- +goose Up
CREATE TABLE community_member_states (
    user_sub TEXT PRIMARY KEY,
    comments_restricted BOOLEAN NOT NULL DEFAULT FALSE,
    restricted_at TIMESTAMPTZ,
    restricted_by_sub TEXT,
    CONSTRAINT community_member_states_user_sub_not_blank CHECK (btrim(user_sub) <> ''),
    CONSTRAINT community_member_states_restriction_pair CHECK (
        (
            comments_restricted
            AND restricted_at IS NOT NULL
            AND restricted_by_sub IS NOT NULL
            AND btrim(restricted_by_sub) <> ''
        )
        OR (
            NOT comments_restricted
            AND restricted_at IS NULL
            AND restricted_by_sub IS NULL
        )
    )
);

CREATE TABLE community_comments (
    id TEXT PRIMARY KEY,
    target_kind TEXT NOT NULL,
    target_id TEXT NOT NULL,
    parent_comment_id TEXT REFERENCES community_comments(id) ON DELETE RESTRICT,
    author_sub TEXT NOT NULL,
    body TEXT,
    hidden_at TIMESTAMPTZ,
    hidden_by_sub TEXT,
    deleted_at TIMESTAMPTZ,
    deleted_by_sub TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT community_comments_id_not_blank CHECK (btrim(id) <> ''),
    CONSTRAINT community_comments_target_kind CHECK (target_kind IN ('lesson', 'task')),
    CONSTRAINT community_comments_target_id_not_blank CHECK (btrim(target_id) <> ''),
    CONSTRAINT community_comments_author_sub_not_blank CHECK (btrim(author_sub) <> ''),
    CONSTRAINT community_comments_parent_not_self CHECK (parent_comment_id IS NULL OR parent_comment_id <> id),
    CONSTRAINT community_comments_body_shape CHECK (
        (
            deleted_at IS NULL
            AND body IS NOT NULL
            AND char_length(btrim(body)) BETWEEN 1 AND 2000
        )
        OR (
            deleted_at IS NOT NULL
            AND body IS NULL
        )
    ),
    CONSTRAINT community_comments_hidden_pair CHECK (
        (hidden_at IS NULL AND hidden_by_sub IS NULL)
        OR (hidden_at IS NOT NULL AND hidden_by_sub IS NOT NULL AND btrim(hidden_by_sub) <> '')
    ),
    CONSTRAINT community_comments_deleted_pair CHECK (
        (deleted_at IS NULL AND deleted_by_sub IS NULL)
        OR (deleted_at IS NOT NULL AND deleted_by_sub IS NOT NULL AND btrim(deleted_by_sub) <> '')
    )
);

CREATE INDEX community_comments_roots_page
    ON community_comments (target_kind, target_id, created_at, id)
    WHERE parent_comment_id IS NULL;

CREATE INDEX community_comments_replies
    ON community_comments (parent_comment_id, created_at, id)
    WHERE parent_comment_id IS NOT NULL;

CREATE INDEX community_comments_admin_page
    ON community_comments (created_at DESC, id DESC);

CREATE INDEX community_comments_author
    ON community_comments (author_sub, created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION validate_community_comment_identity()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    parent_target_kind TEXT;
    parent_target_id TEXT;
    parent_parent_id TEXT;
	parent_hidden_at TIMESTAMPTZ;
	parent_deleted_at TIMESTAMPTZ;
BEGIN
    IF TG_OP = 'UPDATE' AND (
        NEW.id IS DISTINCT FROM OLD.id
        OR NEW.target_kind IS DISTINCT FROM OLD.target_kind
        OR NEW.target_id IS DISTINCT FROM OLD.target_id
        OR NEW.parent_comment_id IS DISTINCT FROM OLD.parent_comment_id
        OR NEW.author_sub IS DISTINCT FROM OLD.author_sub
        OR NEW.created_at IS DISTINCT FROM OLD.created_at
    ) THEN
        RAISE EXCEPTION 'community comment identity is immutable';
    END IF;

	IF TG_OP = 'UPDATE'
		AND NEW.body IS DISTINCT FROM OLD.body
		AND NOT (
			OLD.deleted_at IS NULL
			AND NEW.deleted_at IS NOT NULL
			AND NEW.body IS NULL
		)
	THEN
		RAISE EXCEPTION 'community comment body is immutable except for deletion';
	END IF;

    IF TG_OP = 'INSERT' AND NEW.parent_comment_id IS NOT NULL THEN
		SELECT target_kind, target_id, parent_comment_id, hidden_at, deleted_at
		INTO parent_target_kind, parent_target_id, parent_parent_id, parent_hidden_at, parent_deleted_at
        FROM community_comments
        WHERE id = NEW.parent_comment_id;

        IF NOT FOUND
            OR parent_parent_id IS NOT NULL
			OR parent_hidden_at IS NOT NULL
			OR parent_deleted_at IS NOT NULL
            OR parent_target_kind <> NEW.target_kind
            OR parent_target_id <> NEW.target_id
        THEN
            RAISE EXCEPTION 'community reply must reference a root on the same target';
        END IF;
    END IF;

    IF TG_OP = 'UPDATE' AND OLD.deleted_at IS NOT NULL AND NEW IS DISTINCT FROM OLD THEN
        RAISE EXCEPTION 'deleted community comment is immutable';
    END IF;

    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER community_comments_identity_guard
BEFORE INSERT OR UPDATE ON community_comments
FOR EACH ROW
EXECUTE FUNCTION validate_community_comment_identity();

GRANT SELECT, INSERT, UPDATE ON TABLE
    community_member_states,
    community_comments
TO platform_app;

-- +goose Down
-- Comments and restrictions are user data. Refuse a destructive rollback after use.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM community_comments)
        OR EXISTS (SELECT 1 FROM community_member_states)
    THEN
        RAISE EXCEPTION 'cannot safely downgrade community with user data';
    END IF;
END;
$$;
-- +goose StatementEnd

DROP TRIGGER community_comments_identity_guard ON community_comments;
DROP FUNCTION validate_community_comment_identity();
DROP TABLE community_comments;
DROP TABLE community_member_states;

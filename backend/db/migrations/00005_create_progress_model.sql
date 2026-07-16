-- +goose Up
ALTER TABLE lesson_versions
    ADD CONSTRAINT lesson_versions_id_lesson_unique UNIQUE (id, lesson_id);

CREATE TABLE lesson_progress (
    user_sub TEXT NOT NULL,
    lesson_id TEXT NOT NULL REFERENCES lessons(id) ON DELETE RESTRICT,
    completed_lesson_version_id TEXT NOT NULL,
    completed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_sub, lesson_id),
    CONSTRAINT lesson_progress_user_sub_not_blank CHECK (btrim(user_sub) <> ''),
    CONSTRAINT lesson_progress_completed_version_fk
        FOREIGN KEY (completed_lesson_version_id, lesson_id)
        REFERENCES lesson_versions(id, lesson_id) ON DELETE RESTRICT
);

-- Completion is an irreversible learning fact. New lesson publications may
-- change the current read model, but they must never rewrite the version that
-- the student explicitly completed.
-- +goose StatementBegin
CREATE FUNCTION reject_lesson_progress_change()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'lesson completion for user % and lesson % is immutable', OLD.user_sub, OLD.lesson_id
        USING ERRCODE = '55000';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER lesson_progress_immutable
BEFORE UPDATE OR DELETE ON lesson_progress
FOR EACH ROW
EXECUTE FUNCTION reject_lesson_progress_change();

GRANT SELECT, INSERT ON TABLE lesson_progress TO platform_app;

-- +goose Down
-- Completion rows are user learning records and cannot be reconstructed after
-- dropping the model. Refuse a destructive downgrade while any row exists.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM lesson_progress) THEN
        RAISE EXCEPTION 'cannot safely downgrade progress model with lesson completion data';
    END IF;
END;
$$;
-- +goose StatementEnd

DROP TRIGGER lesson_progress_immutable ON lesson_progress;
DROP FUNCTION reject_lesson_progress_change();
DROP TABLE lesson_progress;

ALTER TABLE lesson_versions
    DROP CONSTRAINT lesson_versions_id_lesson_unique;

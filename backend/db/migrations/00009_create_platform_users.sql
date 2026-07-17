-- +goose Up
CREATE TABLE platform_users (
    subject TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT platform_users_subject_not_blank CHECK (btrim(subject) <> '')
);

INSERT INTO platform_users (subject)
SELECT subject FROM user_profiles
UNION
SELECT user_sub FROM practice_task_states
UNION
SELECT user_sub FROM lesson_progress
UNION
SELECT user_sub FROM learning_activity_state
UNION
SELECT user_sub FROM learning_activity_days
UNION
SELECT user_sub FROM community_member_states
UNION
SELECT restricted_by_sub FROM community_member_states WHERE restricted_by_sub IS NOT NULL
UNION
SELECT author_sub FROM community_comments
UNION
SELECT hidden_by_sub FROM community_comments WHERE hidden_by_sub IS NOT NULL
UNION
SELECT deleted_by_sub FROM community_comments WHERE deleted_by_sub IS NOT NULL;

ALTER TABLE user_profiles
    ADD CONSTRAINT user_profiles_platform_user_fk
    FOREIGN KEY (subject) REFERENCES platform_users(subject) ON DELETE RESTRICT;

ALTER TABLE practice_task_states
    ADD CONSTRAINT practice_task_states_platform_user_fk
    FOREIGN KEY (user_sub) REFERENCES platform_users(subject) ON DELETE RESTRICT;

ALTER TABLE lesson_progress
    ADD CONSTRAINT lesson_progress_platform_user_fk
    FOREIGN KEY (user_sub) REFERENCES platform_users(subject) ON DELETE RESTRICT;

ALTER TABLE learning_activity_state
    ADD CONSTRAINT learning_activity_state_platform_user_fk
    FOREIGN KEY (user_sub) REFERENCES platform_users(subject) ON DELETE RESTRICT;

ALTER TABLE learning_activity_days
    ADD CONSTRAINT learning_activity_days_platform_user_fk
    FOREIGN KEY (user_sub) REFERENCES platform_users(subject) ON DELETE RESTRICT;

ALTER TABLE community_member_states
    ADD CONSTRAINT community_member_states_platform_user_fk
    FOREIGN KEY (user_sub) REFERENCES platform_users(subject) ON DELETE RESTRICT,
    ADD CONSTRAINT community_member_states_restricted_by_user_fk
    FOREIGN KEY (restricted_by_sub) REFERENCES platform_users(subject) ON DELETE RESTRICT;

ALTER TABLE community_comments
    ADD CONSTRAINT community_comments_author_user_fk
    FOREIGN KEY (author_sub) REFERENCES platform_users(subject) ON DELETE RESTRICT,
    ADD CONSTRAINT community_comments_hidden_by_user_fk
    FOREIGN KEY (hidden_by_sub) REFERENCES platform_users(subject) ON DELETE RESTRICT,
    ADD CONSTRAINT community_comments_deleted_by_user_fk
    FOREIGN KEY (deleted_by_sub) REFERENCES platform_users(subject) ON DELETE RESTRICT;

GRANT SELECT, INSERT ON TABLE platform_users TO platform_app;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM platform_users) THEN
        RAISE EXCEPTION 'refusing to drop platform_users while business users exist'
            USING ERRCODE = '55000';
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE community_comments
    DROP CONSTRAINT community_comments_deleted_by_user_fk,
    DROP CONSTRAINT community_comments_hidden_by_user_fk,
    DROP CONSTRAINT community_comments_author_user_fk;

ALTER TABLE community_member_states
    DROP CONSTRAINT community_member_states_restricted_by_user_fk,
    DROP CONSTRAINT community_member_states_platform_user_fk;

ALTER TABLE learning_activity_days
    DROP CONSTRAINT learning_activity_days_platform_user_fk;

ALTER TABLE learning_activity_state
    DROP CONSTRAINT learning_activity_state_platform_user_fk;

ALTER TABLE lesson_progress
    DROP CONSTRAINT lesson_progress_platform_user_fk;

ALTER TABLE practice_task_states
    DROP CONSTRAINT practice_task_states_platform_user_fk;

ALTER TABLE user_profiles
    DROP CONSTRAINT user_profiles_platform_user_fk;

DROP TABLE platform_users;

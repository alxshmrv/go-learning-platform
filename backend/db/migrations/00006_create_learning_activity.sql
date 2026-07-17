-- +goose Up
CREATE TABLE learning_activity_state (
    user_sub TEXT PRIMARY KEY,
    last_heartbeat_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT learning_activity_state_user_sub_not_blank CHECK (btrim(user_sub) <> '')
);

CREATE TABLE learning_activity_days (
    user_sub TEXT NOT NULL,
    activity_date DATE NOT NULL,
    active_seconds INTEGER NOT NULL DEFAULT 0,
    last_activity_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_sub, activity_date),
    CONSTRAINT learning_activity_days_user_sub_not_blank CHECK (btrim(user_sub) <> ''),
    CONSTRAINT learning_activity_days_seconds_non_negative CHECK (active_seconds >= 0)
);

GRANT SELECT, INSERT, UPDATE ON TABLE
    learning_activity_state,
    learning_activity_days
TO platform_app;

-- +goose Down
-- Daily activity is user learning history. Refuse to discard either the
-- aggregate or its current heartbeat anchor after the feature has been used.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM learning_activity_days)
        OR EXISTS (SELECT 1 FROM learning_activity_state)
    THEN
        RAISE EXCEPTION 'cannot safely downgrade learning activity with user data';
    END IF;
END;
$$;
-- +goose StatementEnd

DROP TABLE learning_activity_days;
DROP TABLE learning_activity_state;

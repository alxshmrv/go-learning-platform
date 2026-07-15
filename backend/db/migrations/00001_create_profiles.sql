-- +goose Up
CREATE TABLE user_profiles (
    subject TEXT PRIMARY KEY,
    display_name TEXT NOT NULL,
    auto_expand_csharp BOOLEAN NOT NULL DEFAULT FALSE,
    avatar_object_key TEXT,
    avatar_content_type TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT user_profiles_subject_not_blank CHECK (btrim(subject) <> ''),
    CONSTRAINT user_profiles_display_name_length CHECK (
        char_length(display_name) BETWEEN 1 AND 80
    ),
    CONSTRAINT user_profiles_avatar_pair CHECK (
        (avatar_object_key IS NULL AND avatar_content_type IS NULL)
        OR (avatar_object_key IS NOT NULL AND avatar_content_type IS NOT NULL)
    )
);

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE user_profiles TO platform_app;

-- +goose Down
DROP TABLE user_profiles;

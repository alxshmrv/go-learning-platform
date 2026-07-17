-- name: GetProfile :one
SELECT
    subject,
    display_name,
    auto_expand_csharp,
    avatar_object_key,
    avatar_content_type,
    created_at,
    updated_at
FROM user_profiles
WHERE subject = $1;

-- name: CreateProfile :exec
WITH ensured_user AS (
    INSERT INTO platform_users (subject)
    VALUES ($1)
    ON CONFLICT (subject) DO NOTHING
)
INSERT INTO user_profiles (subject, display_name)
VALUES ($1, $2)
ON CONFLICT (subject) DO NOTHING;

-- name: UpdateProfile :one
UPDATE user_profiles
SET
    display_name = $2,
    auto_expand_csharp = $3,
    updated_at = CURRENT_TIMESTAMP
WHERE subject = $1
RETURNING
    subject,
    display_name,
    auto_expand_csharp,
    avatar_object_key,
    avatar_content_type,
    created_at,
    updated_at;

-- name: SwapProfileAvatar :one
WITH previous AS MATERIALIZED (
    SELECT avatar_object_key
    FROM user_profiles
    WHERE user_profiles.subject = $1
    FOR UPDATE
),
updated AS (
    UPDATE user_profiles
    SET
        avatar_object_key = $2,
        avatar_content_type = $3,
        updated_at = CURRENT_TIMESTAMP
    FROM previous
    WHERE user_profiles.subject = $1
    RETURNING
        user_profiles.subject,
        user_profiles.display_name,
        user_profiles.auto_expand_csharp,
        user_profiles.avatar_object_key,
        user_profiles.avatar_content_type,
        user_profiles.created_at,
        user_profiles.updated_at
)
SELECT
    updated.subject,
    updated.display_name,
    updated.auto_expand_csharp,
    updated.avatar_object_key,
    updated.avatar_content_type,
    updated.created_at,
    updated.updated_at,
    previous.avatar_object_key AS previous_avatar_object_key
FROM updated
CROSS JOIN previous;

-- name: ClearProfileAvatar :one
WITH previous AS MATERIALIZED (
    SELECT avatar_object_key
    FROM user_profiles
    WHERE user_profiles.subject = $1
    FOR UPDATE
),
updated AS (
    UPDATE user_profiles
    SET
        avatar_object_key = NULL,
        avatar_content_type = NULL,
        updated_at = CURRENT_TIMESTAMP
    FROM previous
    WHERE user_profiles.subject = $1
    RETURNING
        user_profiles.subject,
        user_profiles.display_name,
        user_profiles.auto_expand_csharp,
        user_profiles.avatar_object_key,
        user_profiles.avatar_content_type,
        user_profiles.created_at,
        user_profiles.updated_at
)
SELECT
    updated.subject,
    updated.display_name,
    updated.auto_expand_csharp,
    updated.avatar_object_key,
    updated.avatar_content_type,
    updated.created_at,
    updated.updated_at,
    previous.avatar_object_key AS previous_avatar_object_key
FROM updated
CROSS JOIN previous;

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

-- name: EnsureProfile :one
INSERT INTO user_profiles (subject, display_name)
VALUES ($1, $2)
ON CONFLICT (subject) DO UPDATE
SET subject = EXCLUDED.subject
RETURNING
    subject,
    display_name,
    auto_expand_csharp,
    avatar_object_key,
    avatar_content_type,
    created_at,
    updated_at;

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

-- name: SetProfileAvatar :one
UPDATE user_profiles
SET
    avatar_object_key = $2,
    avatar_content_type = $3,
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

-- name: ClearProfileAvatar :one
UPDATE user_profiles
SET
    avatar_object_key = NULL,
    avatar_content_type = NULL,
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

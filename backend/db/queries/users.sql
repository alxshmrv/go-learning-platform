-- name: EnsurePlatformUser :exec
INSERT INTO platform_users (subject)
VALUES ($1)
ON CONFLICT (subject) DO NOTHING;

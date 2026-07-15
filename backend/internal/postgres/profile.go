// Package postgres provides concrete PostgreSQL adapters for feature-owned contracts.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"platform/backend/internal/dbsql"
	"platform/backend/internal/profile"
)

type ProfileRepository struct {
	queries *dbsql.Queries
}

func NewProfileRepository(queries *dbsql.Queries) *ProfileRepository {
	return &ProfileRepository{queries: queries}
}

func (repository *ProfileRepository) Get(ctx context.Context, subject string) (profile.Profile, error) {
	row, err := repository.queries.GetProfile(ctx, subject)
	return mapProfile(row, err)
}

func (repository *ProfileRepository) Ensure(ctx context.Context, subject, displayName string) (profile.Profile, error) {
	if err := repository.queries.CreateProfile(ctx, dbsql.CreateProfileParams{
		Subject: subject, DisplayName: displayName,
	}); err != nil {
		return profile.Profile{}, fmt.Errorf("create profile: %w", err)
	}
	return repository.Get(ctx, subject)
}

func (repository *ProfileRepository) Update(ctx context.Context, subject, displayName string, autoExpand bool) (profile.Profile, error) {
	row, err := repository.queries.UpdateProfile(ctx, dbsql.UpdateProfileParams{
		Subject: subject, DisplayName: displayName, AutoExpandCsharp: autoExpand,
	})
	return mapProfile(row, err)
}

func (repository *ProfileRepository) SwapAvatar(ctx context.Context, subject, key, contentType string) (profile.Profile, string, error) {
	row, err := repository.queries.SwapProfileAvatar(ctx, dbsql.SwapProfileAvatarParams{
		Subject:           subject,
		AvatarObjectKey:   pgtype.Text{String: key, Valid: true},
		AvatarContentType: pgtype.Text{String: contentType, Valid: true},
	})
	value, err := mapProfile(dbsql.UserProfile{
		Subject:           row.Subject,
		DisplayName:       row.DisplayName,
		AutoExpandCsharp:  row.AutoExpandCsharp,
		AvatarObjectKey:   row.AvatarObjectKey,
		AvatarContentType: row.AvatarContentType,
	}, err)
	return value, row.PreviousAvatarObjectKey.String, err
}

func (repository *ProfileRepository) ClearAvatar(ctx context.Context, subject string) (profile.Profile, string, error) {
	row, err := repository.queries.ClearProfileAvatar(ctx, subject)
	value, err := mapProfile(dbsql.UserProfile{
		Subject:           row.Subject,
		DisplayName:       row.DisplayName,
		AutoExpandCsharp:  row.AutoExpandCsharp,
		AvatarObjectKey:   row.AvatarObjectKey,
		AvatarContentType: row.AvatarContentType,
	}, err)
	return value, row.PreviousAvatarObjectKey.String, err
}

func mapProfile(row dbsql.UserProfile, err error) (profile.Profile, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return profile.Profile{}, profile.ErrNotFound
	}
	if err != nil {
		return profile.Profile{}, fmt.Errorf("query profile: %w", err)
	}
	return profile.Profile{
		Subject:           row.Subject,
		DisplayName:       row.DisplayName,
		AutoExpandCSharp:  row.AutoExpandCsharp,
		AvatarObjectKey:   row.AvatarObjectKey.String,
		AvatarContentType: row.AvatarContentType.String,
	}, nil
}

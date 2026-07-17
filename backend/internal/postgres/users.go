package postgres

import (
	"context"
	"fmt"

	"platform/backend/internal/dbsql"
)

// UserRepository persists the platform-owned user record independently of Keycloak.
type UserRepository struct {
	queries *dbsql.Queries
}

func NewUserRepository(queries *dbsql.Queries) *UserRepository {
	return &UserRepository{queries: queries}
}

func (repository *UserRepository) Ensure(ctx context.Context, subject string) error {
	if err := repository.queries.EnsurePlatformUser(ctx, subject); err != nil {
		return fmt.Errorf("ensure platform user: %w", err)
	}
	return nil
}

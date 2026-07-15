//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	postgrescontainer "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"platform/backend/db/migrations"
	"platform/backend/internal/dbsql"
	postgresadapter "platform/backend/internal/postgres"
)

func TestProfileRepositoryReadsWithoutWritingAndSwapsAvatarAtomically(t *testing.T) {
	ctx := t.Context()
	container, err := postgrescontainer.Run(ctx,
		"postgres:18.4-alpine3.23",
		postgrescontainer.WithDatabase("platform"),
		postgrescontainer.WithUsername("platform_migrator"),
		postgrescontainer.WithPassword("migrator-test"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)),
	)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	connectionString, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	database, err := sql.Open("pgx", connectionString)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if _, err := database.ExecContext(ctx, "CREATE ROLE platform_app"); err != nil {
		t.Fatalf("create runtime role: %v", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, database, migrations.Files)
	if err != nil {
		t.Fatalf("create migration provider: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	pool, err := pgxpool.New(ctx, connectionString)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	repository := postgresadapter.NewProfileRepository(dbsql.New(pool))

	if _, err := repository.Ensure(ctx, "subject-1", "Student User"); err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	var versionBefore string
	if err := pool.QueryRow(ctx, "SELECT xmin::text FROM user_profiles WHERE subject = $1", "subject-1").Scan(&versionBefore); err != nil {
		t.Fatalf("read row version before Get(): %v", err)
	}
	if _, err := repository.Get(ctx, "subject-1"); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	var versionAfter string
	if err := pool.QueryRow(ctx, "SELECT xmin::text FROM user_profiles WHERE subject = $1", "subject-1").Scan(&versionAfter); err != nil {
		t.Fatalf("read row version after Get(): %v", err)
	}
	if versionAfter != versionBefore {
		t.Fatalf("row version after Get() = %s, want unchanged %s", versionAfter, versionBefore)
	}

	first, previousKey, err := repository.SwapAvatar(ctx, "subject-1", "avatar-1", "image/png")
	if err != nil || previousKey != "" || first.AvatarObjectKey != "avatar-1" {
		t.Fatalf("first SwapAvatar() = %+v, previous %q, error %v", first, previousKey, err)
	}
	second, previousKey, err := repository.SwapAvatar(ctx, "subject-1", "avatar-2", "image/webp")
	if err != nil || previousKey != "avatar-1" || second.AvatarObjectKey != "avatar-2" {
		t.Fatalf("second SwapAvatar() = %+v, previous %q, error %v", second, previousKey, err)
	}
	cleared, previousKey, err := repository.ClearAvatar(ctx, "subject-1")
	if err != nil || previousKey != "avatar-2" || cleared.AvatarObjectKey != "" {
		t.Fatalf("ClearAvatar() = %+v, previous %q, error %v", cleared, previousKey, err)
	}
}

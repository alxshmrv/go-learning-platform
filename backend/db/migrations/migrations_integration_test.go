//go:build integration

package migrations_test

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"platform/backend/db/migrations"
)

func TestMigrationsUpgradeFromProfilesAndRollbackOnPostgres(t *testing.T) {
	ctx := context.Background()
	container, err := postgres.Run(ctx,
		"postgres:18.4-alpine3.23",
		postgres.WithDatabase("platform"),
		postgres.WithUsername("platform"),
		postgres.WithPassword("platform-test"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)),
	)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	connectionString, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	database, err := sql.Open("pgx", connectionString)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if _, err := database.ExecContext(ctx, "CREATE ROLE platform_app"); err != nil {
		t.Fatalf("create runtime role: %v", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, database, migrations.Files)
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 1); err != nil {
		t.Fatalf("migrate profiles up: %v", err)
	}

	var tableName sql.NullString
	if err := database.QueryRowContext(ctx, "SELECT to_regclass('public.user_profiles')").Scan(&tableName); err != nil {
		t.Fatalf("query migrated table: %v", err)
	}
	if !tableName.Valid || tableName.String != "user_profiles" {
		t.Fatalf("profile table after first migration = %+v", tableName)
	}

	if err := database.QueryRowContext(ctx, "SELECT to_regclass('public.lesson_versions')").Scan(&tableName); err != nil {
		t.Fatalf("query content table before upgrade: %v", err)
	}
	if tableName.Valid {
		t.Fatalf("content table before upgrade = %+v", tableName)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("upgrade content schema: %v", err)
	}
	for _, table := range []string{"courses", "course_sections", "course_modules", "lessons", "lesson_versions", "lesson_blocks"} {
		if err := database.QueryRowContext(ctx, "SELECT to_regclass($1)", "public."+table).Scan(&tableName); err != nil {
			t.Fatalf("query upgraded table %s: %v", table, err)
		}
		if !tableName.Valid {
			t.Fatalf("table %s missing after upgrade", table)
		}
	}

	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("migrate all down: %v", err)
	}
	if err := database.QueryRowContext(ctx, "SELECT to_regclass('public.user_profiles')").Scan(&tableName); err != nil {
		t.Fatalf("query rolled back table: %v", err)
	}
	if tableName.Valid {
		t.Fatalf("table after down = %+v", tableName)
	}
}

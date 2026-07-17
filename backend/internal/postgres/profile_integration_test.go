//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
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

	assertPlatformUserRuntimeRole(t, ctx, pool)
	if _, err := pool.Exec(ctx, `
		INSERT INTO user_profiles (subject, display_name) VALUES ('missing-platform-user', 'Missing')
	`); err == nil {
		t.Fatal("profile without platform user was accepted")
	}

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

func assertPlatformUserRuntimeRole(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	connection, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire runtime-role connection: %v", err)
	}
	defer connection.Release()
	if _, err := connection.Exec(ctx, "SET ROLE platform_app"); err != nil {
		t.Fatalf("set runtime role: %v", err)
	}
	defer func() {
		if _, err := connection.Exec(context.Background(), "RESET ROLE"); err != nil {
			t.Errorf("reset runtime role: %v", err)
		}
	}()

	var currentRole string
	if err := connection.QueryRow(ctx, "SELECT current_user").Scan(&currentRole); err != nil {
		t.Fatalf("read current runtime role: %v", err)
	}
	if currentRole != "platform_app" {
		t.Fatalf("current runtime role = %q, want platform_app", currentRole)
	}

	users := postgresadapter.NewUserRepository(dbsql.New(connection))
	if err := users.Ensure(ctx, "business-user-sub"); err != nil {
		t.Fatalf("first runtime user Ensure() error = %v", err)
	}
	if err := users.Ensure(ctx, "business-user-sub"); err != nil {
		t.Fatalf("idempotent runtime user Ensure() error = %v", err)
	}

	var userRows int
	if err := connection.QueryRow(ctx, `
		SELECT count(*) FROM platform_users WHERE subject = 'business-user-sub'
	`).Scan(&userRows); err != nil || userRows != 1 {
		t.Fatalf("runtime platform user rows = %d, error = %v", userRows, err)
	}

	_, err = connection.Exec(ctx, `
		UPDATE platform_users SET created_at = created_at WHERE subject = 'business-user-sub'
	`)
	requireInsufficientPrivilege(t, "update platform user", err)
	_, err = connection.Exec(ctx, `
		DELETE FROM platform_users WHERE subject = 'business-user-sub'
	`)
	requireInsufficientPrivilege(t, "delete platform user", err)
}

func requireInsufficientPrivilege(t *testing.T, operation string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s succeeded for platform_app", operation)
	}
	var postgresError *pgconn.PgError
	if !errors.As(err, &postgresError) || postgresError.Code != "42501" {
		t.Fatalf("%s error = %v, want PostgreSQL insufficient_privilege", operation, err)
	}
}

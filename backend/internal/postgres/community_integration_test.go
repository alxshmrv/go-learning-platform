//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	postgrescontainer "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"platform/backend/db/migrations"
	"platform/backend/internal/community"
	postgresadapter "platform/backend/internal/postgres"
)

func TestCommunityRepositoryThreadsModerationAndRestrictions(t *testing.T) {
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
	fixture, err := os.ReadFile("../../db/fixtures/demo_content.sql")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if _, err := database.ExecContext(ctx, string(fixture)); err != nil {
		t.Fatalf("apply fixture: %v", err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO platform_users (subject) VALUES
		('student-1'), ('student-2'), ('admin')
		ON CONFLICT (subject) DO NOTHING;
		INSERT INTO user_profiles (subject, display_name) VALUES
		('student-1', 'Первый студент'), ('student-2', 'Второй студент')
		ON CONFLICT (subject) DO UPDATE SET display_name = EXCLUDED.display_name
	`); err != nil {
		t.Fatalf("seed profiles: %v", err)
	}
	pool, err := pgxpool.New(ctx, connectionString)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	service := community.NewService(postgresadapter.NewCommunityRepository(pool))

	root, err := service.Create(ctx, community.CreateInput{Subject: "student-1", Target: community.Target{Kind: community.TargetLesson, ID: "lesson-demo"}, Body: "Корневой комментарий"})
	if err != nil {
		t.Fatalf("create root: %v", err)
	}
	reply, err := service.Create(ctx, community.CreateInput{Subject: "student-2", Target: root.Target, ParentID: root.ID, Body: "Прямой ответ"})
	if err != nil {
		t.Fatalf("create reply: %v", err)
	}
	if _, err := service.Create(ctx, community.CreateInput{Subject: "student-1", Target: root.Target, ParentID: reply.ID, Body: "Вложенный ответ"}); !errors.Is(err, community.ErrReplyUnavailable) {
		t.Fatalf("nested reply error = %v", err)
	}
	if _, err := service.Create(ctx, community.CreateInput{Subject: "student-1", Target: community.Target{Kind: community.TargetLesson, ID: "missing"}, Body: "missing"}); !errors.Is(err, community.ErrNotFound) {
		t.Fatalf("missing target error = %v", err)
	}

	page, err := service.List(ctx, root.Target, "", 20)
	if err != nil {
		t.Fatalf("list threads: %v", err)
	}
	if len(page.Threads) != 1 || len(page.Threads[0].Replies) != 1 || page.Threads[0].Root.AuthorName != "Первый студент" || page.Threads[0].Replies[0].AuthorName != "Второй студент" {
		t.Fatalf("threads = %+v", page.Threads)
	}
	if err := service.SetHidden(ctx, "admin", root.ID, true); err != nil {
		t.Fatalf("hide root: %v", err)
	}
	if _, err := service.Create(ctx, community.CreateInput{Subject: "student-2", Target: root.Target, ParentID: root.ID, Body: "late"}); !errors.Is(err, community.ErrReplyUnavailable) {
		t.Fatalf("reply to hidden root error = %v", err)
	}
	if err := service.SetHidden(ctx, "admin", root.ID, false); err != nil {
		t.Fatalf("restore root: %v", err)
	}
	if err := service.Delete(ctx, "student-2", root.ID); !errors.Is(err, community.ErrForbidden) {
		t.Fatalf("foreign delete error = %v", err)
	}

	if err := service.SetRestriction(ctx, "admin", "student-2", true); err != nil {
		t.Fatalf("restrict author: %v", err)
	}
	if _, err := service.Create(ctx, community.CreateInput{Subject: "student-2", Target: root.Target, Body: "blocked"}); !errors.Is(err, community.ErrWriteRestricted) {
		t.Fatalf("restricted create error = %v", err)
	}
	if err := service.SetRestriction(ctx, "admin", "student-2", false); err != nil {
		t.Fatalf("unrestrict author: %v", err)
	}
	second, err := service.Create(ctx, community.CreateInput{Subject: "student-2", Target: root.Target, Body: "Второй корень"})
	if err != nil {
		t.Fatalf("create after unrestrict: %v", err)
	}
	firstPage, err := service.List(ctx, root.Target, "", 1)
	if err != nil || len(firstPage.Threads) != 1 || firstPage.NextCursor == "" {
		t.Fatalf("first page = %+v, %v", firstPage, err)
	}
	secondPage, err := service.List(ctx, root.Target, firstPage.NextCursor, 1)
	if err != nil || len(secondPage.Threads) != 1 || secondPage.Threads[0].Root.ID != second.ID {
		t.Fatalf("second page = %+v, %v", secondPage, err)
	}

	if err := service.Delete(ctx, "student-1", root.ID); err != nil {
		t.Fatalf("delete root: %v", err)
	}
	page, err = service.List(ctx, root.Target, "", 20)
	if err != nil || !page.Threads[0].Root.Deleted || page.Threads[0].Root.Body != "" || len(page.Threads[0].Replies) != 1 {
		t.Fatalf("tombstone threads = %+v, %v", page.Threads, err)
	}
	moderation, err := service.ListModeration(ctx, "", 20)
	if err != nil || len(moderation.Comments) != 3 || moderation.Comments[0].ID != second.ID {
		t.Fatalf("moderation = %+v, %v", moderation, err)
	}
}

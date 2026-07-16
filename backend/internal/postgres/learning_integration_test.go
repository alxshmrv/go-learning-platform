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
	"platform/backend/internal/learning"
	postgresadapter "platform/backend/internal/postgres"
)

func TestLearningRepositoryPublishesImmutableVersionsAndRollsBackDraftReplacement(t *testing.T) {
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
		t.Fatalf("read demo fixture: %v", err)
	}
	if _, err := database.ExecContext(ctx, string(fixture)); err != nil {
		t.Fatalf("apply demo fixture: %v", err)
	}
	if _, err := database.ExecContext(ctx, string(fixture)); err != nil {
		t.Fatalf("reapply idempotent demo fixture: %v", err)
	}

	pool, err := pgxpool.New(ctx, connectionString)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	repository := postgresadapter.NewLearningRepository(pool)
	if _, err := pool.Exec(ctx, `INSERT INTO courses (id, slug, title, position) VALUES ('course-second', 'second', 'Second', 1)`); err == nil {
		t.Fatal("database allowed a second course")
	}

	v1, err := repository.PublishedLessonVersion(ctx, "lesson-demo", 1)
	if err != nil {
		t.Fatalf("PublishedLessonVersion(v1) error = %v", err)
	}
	if v1.Title != "Первый Go-файл" || len(v1.Blocks) != 4 {
		t.Fatalf("v1 = %+v", v1)
	}

	updated, err := repository.UpdateWorkingLesson(ctx, "lesson-demo", 1, "Первый Go-файл — редакция 2", "Новая редакция", []learning.Block{
		{Position: 0, Kind: learning.BlockMarkdown, Body: "Новый текст версии 2"},
		{Position: 1, Kind: learning.BlockCode, Title: "main.go", Body: "package main", Language: "go"},
	})
	if err != nil {
		t.Fatalf("UpdateWorkingLesson() error = %v", err)
	}
	if updated.Revision != 2 || updated.Status != learning.StatusDraft {
		t.Fatalf("updated working copy = %+v", updated)
	}
	if _, err := repository.UpdateWorkingLesson(ctx, "lesson-demo", 1, "stale", "", updated.Blocks); !errors.Is(err, learning.ErrConflict) {
		t.Fatalf("stale UpdateWorkingLesson() error = %v", err)
	}

	preview, err := repository.MarkPreview(ctx, "lesson-demo", 2)
	if err != nil {
		t.Fatalf("MarkPreview() error = %v", err)
	}
	if preview.Status != learning.StatusPreview || preview.Revision != 3 {
		t.Fatalf("preview = %+v", preview)
	}
	published, working, err := repository.Publish(ctx, "lesson-demo", 3)
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if published.VersionNumber != 2 || published.Title != "Первый Go-файл — редакция 2" {
		t.Fatalf("published v2 = %+v", published)
	}
	if working.Status != learning.StatusDraft || working.Revision != 4 {
		t.Fatalf("working after publish = %+v", working)
	}

	v1After, err := repository.PublishedLessonVersion(ctx, "lesson-demo", 1)
	if err != nil {
		t.Fatalf("PublishedLessonVersion(v1 after v2) error = %v", err)
	}
	if v1After.Title != v1.Title || v1After.Blocks[0].Body != v1.Blocks[0].Body {
		t.Fatalf("v1 changed after v2: before=%+v after=%+v", v1, v1After)
	}
	latest, err := repository.PublishedLesson(ctx, "first-go-file")
	if err != nil || latest.VersionNumber != 2 {
		t.Fatalf("PublishedLesson() = %+v, %v", latest, err)
	}

	if _, err := pool.Exec(ctx, "UPDATE lesson_versions SET title = 'mutated' WHERE id = $1", v1.VersionID); err == nil {
		t.Fatal("database allowed published version metadata update")
	}
	if _, err := pool.Exec(ctx, "UPDATE lesson_blocks SET body = 'mutated' WHERE lesson_version_id = $1", v1.VersionID); err == nil {
		t.Fatal("database allowed published block update")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM lesson_versions WHERE id = $1", v1.VersionID); err == nil {
		t.Fatal("database allowed published version deletion")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM lesson_blocks WHERE lesson_version_id = $1", v1.VersionID); err == nil {
		t.Fatal("database allowed published block deletion")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO lesson_blocks (id, lesson_version_id, position, kind, body)
		VALUES ('published-insert-probe', $1, 99, 'markdown', 'mutated')
	`, v1.VersionID); err == nil {
		t.Fatal("database allowed inserting a block into a published version")
	}
	if _, err := pool.Exec(ctx, `
		UPDATE lesson_blocks
		SET lesson_version_id = (SELECT id FROM lesson_versions WHERE lesson_id = 'lesson-demo' AND is_working)
		WHERE lesson_version_id = $1
	`, v1.VersionID); err == nil {
		t.Fatal("database allowed moving blocks out of a published version")
	}
	if _, err := pool.Exec(ctx, `
		UPDATE lesson_blocks
		SET lesson_version_id = $1
		WHERE lesson_version_id = (SELECT id FROM lesson_versions WHERE lesson_id = 'lesson-demo' AND is_working)
		  AND position = 0
	`, v1.VersionID); err == nil {
		t.Fatal("database allowed moving a working block into a published version")
	}

	_, err = repository.UpdateWorkingLesson(ctx, "lesson-demo", 4, "Should roll back", "", []learning.Block{
		{Position: 0, Kind: learning.BlockMarkdown, Body: "first"},
		{Position: 0, Kind: learning.BlockMarkdown, Body: "duplicate position"},
	})
	if err == nil {
		t.Fatal("UpdateWorkingLesson() with duplicate positions error = nil")
	}
	afterRollback, err := repository.WorkingLesson(ctx, "lesson-demo")
	if err != nil {
		t.Fatalf("WorkingLesson() after rollback error = %v", err)
	}
	if afterRollback.Revision != 4 || afterRollback.Title != working.Title || len(afterRollback.Blocks) != len(working.Blocks) {
		t.Fatalf("working copy after rollback = %+v, want %+v", afterRollback, working)
	}
}

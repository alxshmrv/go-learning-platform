//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	postgrescontainer "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"platform/backend/db/migrations"
	"platform/backend/internal/learning"
	postgresadapter "platform/backend/internal/postgres"
	"platform/backend/internal/practice"
	"platform/backend/internal/progress"
)

func TestProgressRepositoryCompletionIsVersionSafeIdempotentAndUserScoped(t *testing.T) {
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
	if _, err := database.ExecContext(ctx, `
		INSERT INTO platform_users (subject) VALUES
		('student-1'), ('student-2'), ('student-3'), ('student-isolated')
	`); err != nil {
		t.Fatalf("seed platform users: %v", err)
	}

	pool, err := pgxpool.New(ctx, connectionString)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	repository := postgresadapter.NewProgressRepository(pool)
	currentTime := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	service := progress.NewService(repository, func() time.Time { return currentTime })

	initial, err := service.Overview(ctx, "student-1", 0)
	if err != nil {
		t.Fatalf("initial Overview() error = %v", err)
	}
	lesson := initial.Sections[0].Modules[0].Lessons[0]
	if lesson.Status != progress.NotStarted || lesson.RequiredTasks != 2 || lesson.CompletedTasks != 0 || lesson.CompletionAvailable {
		t.Fatalf("initial lesson = %+v", lesson)
	}
	if _, err := service.CompleteLesson(ctx, "student-1", "lesson-demo", "lesson-demo-v1", 0); !errors.Is(err, progress.ErrCompletionNotReady) {
		t.Fatalf("incomplete CompleteLesson() error = %v", err)
	}

	completeDemoTasks(t, pool, "student-1", true)
	ready, err := service.Overview(ctx, "student-1", 0)
	if err != nil {
		t.Fatalf("ready Overview() error = %v", err)
	}
	lesson = ready.Sections[0].Modules[0].Lessons[0]
	if lesson.Status != progress.InProgress || !lesson.CompletionAvailable || ready.Tasks.CompletedIndependently != 1 || ready.Tasks.CompletedAfterSolution != 1 {
		t.Fatalf("ready overview = %+v", ready)
	}

	completed, err := service.CompleteLesson(ctx, "student-1", "lesson-demo", "lesson-demo-v1", 0)
	if err != nil {
		t.Fatalf("CompleteLesson() error = %v", err)
	}
	lesson = completed.Sections[0].Modules[0].Lessons[0]
	if lesson.Status != progress.Completed || lesson.CompletedLessonVersionID != "lesson-demo-v1" || lesson.CompletedVersionNumber != 1 || completed.Aggregate.ProgressPercent != 100 || completed.Recommended != nil {
		t.Fatalf("completed overview = %+v", completed)
	}
	if _, err := service.CompleteLesson(ctx, "student-1", "lesson-demo", "stale-version", 0); err != nil {
		t.Fatalf("idempotent CompleteLesson(stale after completion) error = %v", err)
	}

	completeDemoTasks(t, pool, "student-2", false)
	var wait sync.WaitGroup
	errorsByCall := make([]error, 2)
	for index := range errorsByCall {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errorsByCall[index] = service.CompleteLesson(context.Background(), "student-2", "lesson-demo", "lesson-demo-v1", 0)
		}()
	}
	wait.Wait()
	for index, completionErr := range errorsByCall {
		if completionErr != nil {
			t.Fatalf("concurrent CompleteLesson[%d] error = %v", index, completionErr)
		}
	}
	var completionRows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM lesson_progress WHERE user_sub = 'student-2' AND lesson_id = 'lesson-demo'").Scan(&completionRows); err != nil || completionRows != 1 {
		t.Fatalf("concurrent completion rows=%d error=%v", completionRows, err)
	}

	other, err := service.Overview(ctx, "student-3", 0)
	if err != nil {
		t.Fatalf("other user Overview() error = %v", err)
	}
	if other.Aggregate.Status != progress.NotStarted || other.Aggregate.CompletedLessons != 0 {
		t.Fatalf("other user overview = %+v", other)
	}

	publishLessonVersionWithNewTask(t, ctx, pool)
	afterPublication, err := service.Overview(ctx, "student-1", 0)
	if err != nil {
		t.Fatalf("Overview(after publication) error = %v", err)
	}
	lesson = afterPublication.Sections[0].Modules[0].Lessons[0]
	if lesson.Status != progress.Completed || lesson.VersionNumber != 2 || lesson.CompletedVersionNumber != 1 || lesson.RequiredTasks != 1 || lesson.CompletedTasks != 0 || afterPublication.Aggregate.ProgressPercent != 100 {
		t.Fatalf("version-safe overview after publication = %+v", afterPublication)
	}
	if _, err := service.CompleteLesson(ctx, "student-3", "lesson-demo", "lesson-demo-v1", 0); !errors.Is(err, progress.ErrVersionConflict) {
		t.Fatalf("stale current version error = %v", err)
	}
	if _, err := service.CompleteLesson(ctx, "student-3", "lesson-demo", lesson.VersionID, 0); !errors.Is(err, progress.ErrCompletionNotReady) {
		t.Fatalf("new required task error = %v", err)
	}

	if _, err := pool.Exec(ctx, "UPDATE lesson_progress SET completed_lesson_version_id = $1 WHERE user_sub = $2 AND lesson_id = $3", lesson.VersionID, "student-1", "lesson-demo"); err == nil {
		t.Fatal("database allowed completed lesson version mutation")
	}

	if _, err := service.RecordActivity(ctx, "student-1", 0, 0); err != nil {
		t.Fatalf("initial RecordActivity() error = %v", err)
	}
	currentTime = currentTime.Add(30 * time.Second)
	activity, err := service.RecordActivity(ctx, "student-1", 30, 0)
	if err != nil || activity.Activity.TotalActiveSeconds != 30 || activity.Activity.CurrentStreakDays != 1 {
		t.Fatalf("continued activity = %+v, %v", activity.Activity, err)
	}
	currentTime = currentTime.Add(5 * time.Second)
	activity, err = service.RecordActivity(ctx, "student-1", 60, 0)
	if err != nil || activity.Activity.TotalActiveSeconds != 35 {
		t.Fatalf("server-capped activity = %+v, %v", activity.Activity, err)
	}
	currentTime = currentTime.Add(progress.MaxHeartbeatGap + time.Second)
	activity, err = service.RecordActivity(ctx, "student-1", 60, 0)
	if err != nil || activity.Activity.TotalActiveSeconds != 35 {
		t.Fatalf("long-gap activity = %+v, %v", activity.Activity, err)
	}

	currentTime = currentTime.Add(30 * time.Second)
	activityErrors := make([]error, 2)
	activityTotals := make([]int64, 2)
	wait = sync.WaitGroup{}
	for index := range activityErrors {
		wait.Add(1)
		go func() {
			defer wait.Done()
			result, recordErr := service.RecordActivity(context.Background(), "student-1", 30, 0)
			activityErrors[index] = recordErr
			activityTotals[index] = result.Activity.TotalActiveSeconds
		}()
	}
	wait.Wait()
	for index, recordErr := range activityErrors {
		if recordErr != nil || activityTotals[index] != 65 {
			t.Fatalf("concurrent RecordActivity[%d] total=%d error=%v", index, activityTotals[index], recordErr)
		}
	}
	isolated, err := service.RecordActivity(ctx, "student-isolated", 60, 120)
	if err != nil || isolated.Activity.TotalActiveSeconds != 0 || isolated.Activity.CurrentStreakDays != 1 {
		t.Fatalf("isolated initial activity = %+v, %v", isolated.Activity, err)
	}
	if got := isolated.Activity.Calendar[len(isolated.Activity.Calendar)-1].Date; got != "2026-07-16" {
		t.Fatalf("isolated local date = %s", got)
	}
}

func completeDemoTasks(t *testing.T, pool *pgxpool.Pool, subject string, oneAfterSolution bool) {
	t.Helper()
	_, err := pool.Exec(t.Context(), `
		INSERT INTO practice_task_states (
			user_sub, task_id, task_version_id, files, attempts, solution_viewed,
			completed, completed_task_version_id, first_succeeded_at, last_succeeded_at
		)
		SELECT $1, task_id, version_id, '[]'::jsonb, 1,
		       CASE WHEN $2 AND task_id = 'practice-demo-go-test' THEN TRUE ELSE FALSE END,
		       TRUE, version_id, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
		FROM (VALUES
			('practice-demo-stdout', 'practice-demo-stdout-v1'),
			('practice-demo-go-test', 'practice-demo-go-test-v1')
		) AS tasks(task_id, version_id)
	`, subject, oneAfterSolution)
	if err != nil {
		t.Fatalf("complete demo tasks for %s: %v", subject, err)
	}
}

func publishLessonVersionWithNewTask(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	repository := postgresadapter.NewLearningRepository(pool)
	updated, err := repository.UpdateWorkingLesson(ctx, "lesson-demo", 1, "Первый Go-файл — версия 2", "Новый обязательный шаг", []learning.Block{
		{Position: 0, Kind: learning.BlockMarkdown, Body: "Новая версия урока."},
		{Position: 1, Kind: learning.BlockPractice, Task: &practice.TaskDraft{
			Kind: practice.TaskStdout, Title: "Новая обязательная задача", Instructions: "Напечатайте ready.",
			Files:        []practice.FileTemplate{{Path: "main.go", Starter: "package main\n", Solution: "package main\nimport \"fmt\"\nfunc main(){fmt.Print(\"ready\")}"}},
			HiddenChecks: []practice.HiddenCheck{{Kind: practice.CheckStdout, ExpectedOutput: "ready"}},
		}},
	})
	if err != nil {
		t.Fatalf("update working lesson for v2: %v", err)
	}
	preview, err := repository.MarkPreview(ctx, "lesson-demo", updated.Revision)
	if err != nil {
		t.Fatalf("preview lesson v2: %v", err)
	}
	if _, _, err := repository.Publish(ctx, "lesson-demo", preview.Revision); err != nil {
		t.Fatalf("publish lesson v2: %v", err)
	}
}

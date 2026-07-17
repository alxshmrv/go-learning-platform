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
	"platform/backend/internal/practice"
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
	if _, err := database.ExecContext(ctx, `
		INSERT INTO platform_users (subject) VALUES ('student-integration')
	`); err != nil {
		t.Fatalf("seed platform user: %v", err)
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

	adminCourse, err := repository.AdminCourse(ctx)
	if err != nil {
		t.Fatalf("AdminCourse() error = %v", err)
	}
	if adminCourse.Revision != 1 || len(adminCourse.Sections) != 1 {
		t.Fatalf("initial admin course = %+v", adminCourse)
	}
	updatedTree, err := repository.UpdateCourseTree(ctx, 1, learning.Course{
		Title: "Go Backend — Stage 2B",
		Sections: []learning.Section{
			{ID: "section-demo", Title: "Пустая стартовая секция", Position: 0},
			{Title: "Расширение", Position: 1, Modules: []learning.Module{
				{Title: "Новый модуль", Position: 0, Lessons: []learning.LessonSummary{{Slug: "stage-2b-draft", Title: "Новый урок", Summary: "Черновик", Position: 0}}},
				{ID: "module-demo", Title: "Перемещённый модуль", Position: 1, Lessons: []learning.LessonSummary{{ID: "lesson-demo", Slug: "first-go-file", Position: 0}}},
			}},
		},
	})
	if err != nil {
		t.Fatalf("UpdateCourseTree() error = %v", err)
	}
	if updatedTree.Revision != 2 || len(updatedTree.Sections) != 2 || len(updatedTree.Sections[0].Modules) != 0 || len(updatedTree.Sections[1].Modules) != 2 {
		t.Fatalf("updated course tree = %+v", updatedTree)
	}
	createdLesson := updatedTree.Sections[1].Modules[0].Lessons[0]
	createdWorking, err := repository.WorkingLesson(ctx, createdLesson.ID)
	if err != nil || createdWorking.Status != learning.StatusDraft || createdWorking.Revision != 1 {
		t.Fatalf("created lesson working copy = %+v, %v", createdWorking, err)
	}
	if _, err := repository.UpdateCourseTree(ctx, 1, updatedTree); !errors.Is(err, learning.ErrTreeConflict) {
		t.Fatalf("stale UpdateCourseTree() error = %v", err)
	}
	invalidTree := updatedTree
	invalidTree.Sections = append([]learning.Section(nil), updatedTree.Sections...)
	invalidTree.Sections[1].Modules = updatedTree.Sections[1].Modules[1:]
	if _, err := repository.UpdateCourseTree(ctx, 2, invalidTree); !errors.Is(err, learning.ErrInvalidTree) {
		t.Fatalf("destructive UpdateCourseTree() error = %v", err)
	}
	afterInvalidTree, err := repository.AdminCourse(ctx)
	if err != nil || afterInvalidTree.Revision != 2 || len(afterInvalidTree.Sections[1].Modules) != 2 {
		t.Fatalf("course tree after rollback = %+v, %v", afterInvalidTree, err)
	}

	v1, err := repository.PublishedLessonVersion(ctx, "lesson-demo", 1)
	if err != nil {
		t.Fatalf("PublishedLessonVersion(v1) error = %v", err)
	}
	if v1.Title != "Первый Go-файл" || len(v1.Blocks) != 6 || v1.Blocks[4].TaskID != "practice-demo-stdout" || v1.Blocks[4].TaskVersionID != "practice-demo-stdout-v1" || v1.Blocks[4].Task != nil {
		t.Fatalf("v1 = %+v", v1)
	}
	workingWithPractice, err := repository.WorkingLesson(ctx, "lesson-demo")
	if err != nil || len(workingWithPractice.Blocks) != 6 || workingWithPractice.Blocks[4].Task == nil || len(workingWithPractice.Blocks[4].Task.HiddenChecks) != 1 {
		t.Fatalf("working practice draft = %+v, %v", workingWithPractice, err)
	}

	practiceRepository := postgresadapter.NewPracticeRepository(pool)
	studentTask, err := practiceRepository.Task(ctx, "student-integration", "practice-demo-stdout")
	if err != nil || studentTask.VersionNumber != 1 || len(studentTask.StarterFiles) != 1 || len(studentTask.SavedFiles) != 0 || studentTask.State.Status != practice.TaskNotStarted {
		t.Fatalf("initial student task = %+v, %v", studentTask, err)
	}
	solvedFiles := []practice.File{{Path: "main.go", Content: "package main\nfunc main() {}\n"}}
	state, err := practiceRepository.SaveFiles(ctx, "student-integration", studentTask.ID, studentTask.VersionID, solvedFiles)
	if err != nil || state.Status != practice.TaskInProgress || state.Attempts != 0 {
		t.Fatalf("SaveFiles() state = %+v, %v", state, err)
	}
	state, err = practiceRepository.SaveResult(ctx, "student-integration", studentTask.ID, studentTask.VersionID, practice.Result{
		Operation: practice.OperationTest, Status: practice.RunWrongAnswer, Description: "Есть непройденные проверки.",
	}, true)
	if err != nil || state.Attempts != 1 || state.Completed {
		t.Fatalf("failed SaveResult() state = %+v, %v", state, err)
	}
	state, err = practiceRepository.SaveResult(ctx, "student-integration", studentTask.ID, studentTask.VersionID, practice.Result{
		Operation: practice.OperationTest, Status: practice.RunAccepted, Passed: true, Description: "Проверки пройдены.",
	}, true)
	if err != nil || state.Attempts != 2 || !state.Completed || state.FirstSucceededAt.IsZero() {
		t.Fatalf("successful SaveResult() state = %+v, %v", state, err)
	}
	state, err = practiceRepository.SaveResult(ctx, "student-integration", studentTask.ID, studentTask.VersionID, practice.Result{
		Operation: practice.OperationTest, Status: practice.RunWrongAnswer, Description: "Есть непройденные проверки.",
	}, true)
	if err != nil || state.Attempts != 3 || !state.Completed {
		t.Fatalf("sticky completion state = %+v, %v", state, err)
	}
	solution, err := practiceRepository.RevealSolution(ctx, "student-integration", studentTask.ID, studentTask.VersionID)
	if err != nil || len(solution.Files) != 1 || !solution.State.SolutionViewed || !solution.State.Completed {
		t.Fatalf("RevealSolution() = %+v, %v", solution, err)
	}
	var stateRows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM practice_task_states WHERE user_sub = 'student-integration' AND task_id = 'practice-demo-stdout'").Scan(&stateRows); err != nil || stateRows != 1 {
		t.Fatalf("practice state rows = %d, %v", stateRows, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE practice_task_versions SET title = 'mutated' WHERE id = 'practice-demo-stdout-v1'"); err == nil {
		t.Fatal("database allowed published task version mutation")
	}
	if _, err := pool.Exec(ctx, "UPDATE practice_task_files SET starter = 'mutated' WHERE task_version_id = 'practice-demo-stdout-v1'"); err == nil {
		t.Fatal("database allowed published task file mutation")
	}

	asset := learning.ContentAsset{ID: "asset-stage-2b", ObjectKey: "lesson-images/stage-2b", ContentType: "image/png", ByteSize: 16}
	if err := repository.CreateContentAsset(ctx, asset); err != nil {
		t.Fatalf("CreateContentAsset() error = %v", err)
	}
	storedAsset, err := repository.ContentAsset(ctx, asset.ID)
	if err != nil || storedAsset != asset {
		t.Fatalf("ContentAsset() = %+v, %v", storedAsset, err)
	}

	updated, err := repository.UpdateWorkingLesson(ctx, "lesson-demo", 1, "Первый Go-файл — редакция 2", "Новая редакция", []learning.Block{
		{Position: 0, Kind: learning.BlockTable, Body: "| Go | C# |\n| --- | --- |\n| goroutine | Task |"},
		{Position: 1, Kind: learning.BlockImage, Title: "Схема", AssetID: asset.ID, ImageAlt: "Поток данных"},
		{Position: 2, Kind: learning.BlockVideo, Title: "Разбор", VideoProvider: "youtube", VideoID: "dQw4w9WgXcQ"},
		{Position: 3, Kind: learning.BlockCode, Title: "main.go", Body: "package main", Language: "go"},
		{Position: 4, Kind: learning.BlockPractice, TaskID: "practice-demo-stdout", Task: &practice.TaskDraft{
			ID: "practice-demo-stdout", Kind: practice.TaskStdout, Title: "Напечатайте приветствие — версия 2",
			Instructions: "Выведите hello, Go без дополнительных строк.",
			Files:        []practice.FileTemplate{{Path: "main.go", Starter: "package main\nfunc main() {}\n", Solution: "package main\nfunc main() {}\n"}},
			HiddenChecks: []practice.HiddenCheck{{Kind: practice.CheckStdout, ExpectedOutput: "hello, Go\n"}},
		}},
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
	if len(published.Blocks) != 5 || published.Blocks[0].Kind != learning.BlockTable || published.Blocks[1].AssetID != asset.ID || published.Blocks[2].VideoProvider != "youtube" || published.Blocks[2].VideoID != "dQw4w9WgXcQ" || published.Blocks[4].TaskVersionID == "practice-demo-stdout-v1" {
		t.Fatalf("published Stage 2B blocks = %+v", published.Blocks)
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
	studentTaskV2, err := practiceRepository.Task(ctx, "student-integration", "practice-demo-stdout")
	if err != nil || studentTaskV2.VersionNumber != 2 || len(studentTaskV2.SavedFiles) != 1 || studentTaskV2.SavedFiles[0].Content != solvedFiles[0].Content || !studentTaskV2.State.Completed || studentTaskV2.State.LastResult != nil {
		t.Fatalf("student task after version change = %+v, %v", studentTaskV2, err)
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

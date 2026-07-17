//go:build integration

package migrations_test

import (
	"context"
	"database/sql"
	"os"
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
	if _, err := database.ExecContext(ctx, `
		INSERT INTO user_profiles (subject, display_name)
		VALUES ('legacy-profile-sub', 'Legacy profile')
	`); err != nil {
		t.Fatalf("seed legacy profile: %v", err)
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

	if _, err := provider.UpTo(ctx, 2); err != nil {
		t.Fatalf("upgrade Stage 2A content schema: %v", err)
	}
	fixture, err := os.ReadFile("../fixtures/stage2a_upgrade_content.sql")
	if err != nil {
		t.Fatalf("read Stage 2A fixture: %v", err)
	}
	if _, err := database.ExecContext(ctx, string(fixture)); err != nil {
		t.Fatalf("seed Stage 2A content before upgrade: %v", err)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("upgrade content schema: %v", err)
	}
	var migratedUsers int
	if err := database.QueryRowContext(ctx, `
		SELECT count(*) FROM platform_users WHERE subject = 'legacy-profile-sub'
	`).Scan(&migratedUsers); err != nil || migratedUsers != 1 {
		t.Fatalf("backfilled platform users=%d error=%v", migratedUsers, err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO platform_users (subject) VALUES ('migration-student'), ('admin')
	`); err != nil {
		t.Fatalf("seed migration platform users: %v", err)
	}
	projectTx, err := database.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin project downgrade probe: %v", err)
	}
	if _, err := projectTx.ExecContext(ctx, `
		INSERT INTO project_library_projects (
			id, source_kind, title, description, difficulty, topics, current_snapshot_id
		) VALUES (
			'migration-project', 'zip', 'Migration project', 'Rollback guard',
			'beginner', ARRAY['Go'], 'migration-project-v1'
		)
	`); err != nil {
		_ = projectTx.Rollback()
		t.Fatalf("insert project downgrade probe: %v", err)
	}
	if _, err := projectTx.ExecContext(ctx, `
		INSERT INTO project_library_snapshots (
			id, project_id, ordinal, source_object_key
		) VALUES (
			'migration-project-v1', 'migration-project', 1, 'project-snapshots/migration-project-v1/source.zip'
		)
	`); err != nil {
		_ = projectTx.Rollback()
		t.Fatalf("insert project snapshot downgrade probe: %v", err)
	}
	if err := projectTx.Commit(); err != nil {
		t.Fatalf("commit project downgrade probe: %v", err)
	}
	if _, err := provider.DownTo(ctx, 8); err == nil {
		t.Fatal("platform users downgrade with business users error = nil")
	}
	var preservedUsers int
	if err := database.QueryRowContext(ctx, `
		SELECT count(*) FROM platform_users
		WHERE subject IN ('legacy-profile-sub', 'migration-student', 'admin')
	`).Scan(&preservedUsers); err != nil || preservedUsers != 3 {
		t.Fatalf("platform users after refused downgrade = %d, error = %v", preservedUsers, err)
	}
	if _, err := database.ExecContext(ctx, `
		DELETE FROM user_profiles WHERE subject = 'legacy-profile-sub';
		DELETE FROM platform_users;
	`); err != nil {
		t.Fatalf("remove business users before safe downgrade: %v", err)
	}
	if _, err := provider.DownTo(ctx, 8); err != nil {
		t.Fatalf("downgrade empty platform users registry: %v", err)
	}
	if _, err := provider.DownTo(ctx, 7); err == nil {
		t.Fatal("project library downgrade with snapshot data error = nil")
	}
	if _, err := database.ExecContext(ctx, `
		TRUNCATE TABLE
			project_library_annotations,
			project_library_files,
			project_library_snapshots,
			project_library_projects
		CASCADE
	`); err != nil {
		t.Fatalf("remove project downgrade probe: %v", err)
	}
	if _, err := provider.DownTo(ctx, 7); err != nil {
		t.Fatalf("downgrade empty project library: %v", err)
	}
	if _, err := provider.UpTo(ctx, 8); err != nil {
		t.Fatalf("reapply project library migration: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("reapply current user migration: %v", err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO platform_users (subject) VALUES ('migration-student'), ('admin')
		ON CONFLICT (subject) DO NOTHING
	`); err != nil {
		t.Fatalf("seed platform users for downstream migration checks: %v", err)
	}
	for _, table := range []string{
		"platform_users",
		"courses", "course_sections", "course_modules", "lessons", "lesson_versions", "lesson_blocks",
		"content_assets", "lesson_progress", "learning_activity_state", "learning_activity_days",
		"community_comments", "community_member_states", "project_library_projects",
		"project_library_snapshots", "project_library_files", "project_library_annotations",
	} {
		if err := database.QueryRowContext(ctx, "SELECT to_regclass($1)", "public."+table).Scan(&tableName); err != nil {
			t.Fatalf("query upgraded table %s: %v", table, err)
		}
		if !tableName.Valid {
			t.Fatalf("table %s missing after upgrade", table)
		}
	}
	for _, table := range []string{"community_comments", "community_member_states"} {
		var canSelect, canInsert, canUpdate, canDelete bool
		if err := database.QueryRowContext(ctx, `
			SELECT has_table_privilege('platform_app', $1, 'SELECT'),
			       has_table_privilege('platform_app', $1, 'INSERT'),
			       has_table_privilege('platform_app', $1, 'UPDATE'),
			       has_table_privilege('platform_app', $1, 'DELETE')
		`, table).Scan(&canSelect, &canInsert, &canUpdate, &canDelete); err != nil {
			t.Fatalf("read community privileges for %s: %v", table, err)
		}
		if !canSelect || !canInsert || !canUpdate || canDelete {
			t.Fatalf("runtime community privileges for %s select=%t insert=%t update=%t delete=%t", table, canSelect, canInsert, canUpdate, canDelete)
		}
	}
	for table, expected := range map[string][4]bool{
		"project_library_projects":    {true, true, true, false},
		"project_library_snapshots":   {true, true, false, false},
		"project_library_files":       {true, true, false, false},
		"project_library_annotations": {true, true, false, true},
	} {
		var canSelect, canInsert, canUpdate, canDelete bool
		if err := database.QueryRowContext(ctx, `
			SELECT has_table_privilege('platform_app', $1, 'SELECT'),
			       has_table_privilege('platform_app', $1, 'INSERT'),
			       has_table_privilege('platform_app', $1, 'UPDATE'),
			       has_table_privilege('platform_app', $1, 'DELETE')
		`, table).Scan(&canSelect, &canInsert, &canUpdate, &canDelete); err != nil {
			t.Fatalf("read project privileges for %s: %v", table, err)
		}
		actual := [4]bool{canSelect, canInsert, canUpdate, canDelete}
		if actual != expected {
			t.Fatalf("runtime project privileges for %s = %v, want %v", table, actual, expected)
		}
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO community_comments (id, target_kind, target_id, author_sub, body)
		VALUES ('invalid-project-comment', 'project', 'missing-project', 'migration-student', 'probe')
	`); err == nil {
		t.Fatal("project comment accepted a missing project target")
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO community_member_states (user_sub, comments_restricted, restricted_at)
		VALUES ('invalid-restriction-audit', TRUE, CURRENT_TIMESTAMP)
	`); err == nil {
		t.Fatal("community restriction audit accepted a missing actor")
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO community_comments (
			id, target_kind, target_id, author_sub, body, hidden_at
		) VALUES (
			'invalid-comment-audit', 'lesson', 'lesson-demo', 'migration-student', 'probe', CURRENT_TIMESTAMP
		)
	`); err == nil {
		t.Fatal("community visibility audit accepted a missing actor")
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO community_comments (
			id, target_kind, target_id, author_sub, body, deleted_at
		) VALUES (
			'invalid-comment-delete-audit', 'lesson', 'lesson-demo', 'migration-student', NULL, CURRENT_TIMESTAMP
		)
	`); err == nil {
		t.Fatal("community deletion audit accepted a missing actor")
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO community_comments (id, target_kind, target_id, author_sub, body)
		VALUES ('immutable-comment-body', 'lesson', 'lesson-demo', 'migration-student', 'original')
	`); err != nil {
		t.Fatalf("insert immutable body probe: %v", err)
	}
	if _, err := database.ExecContext(ctx, `
		UPDATE community_comments SET body = 'edited' WHERE id = 'immutable-comment-body'
	`); err == nil {
		t.Fatal("community trigger allowed comment body edit")
	}
	if _, err := database.ExecContext(ctx, `
		DELETE FROM community_comments WHERE id = 'immutable-comment-body'
	`); err != nil {
		t.Fatalf("remove immutable body probe: %v", err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO community_member_states (user_sub) VALUES ('migration-student');
		INSERT INTO community_comments (id, target_kind, target_id, author_sub, body)
		VALUES ('migration-comment', 'lesson', 'lesson-demo', 'migration-student', 'probe');
	`); err != nil {
		t.Fatalf("insert community downgrade probe: %v", err)
	}
	if _, err := provider.DownTo(ctx, 6); err == nil {
		t.Fatal("community downgrade with user data error = nil")
	}
	if _, err := database.ExecContext(ctx, `
		DELETE FROM community_comments WHERE id = 'migration-comment';
		DELETE FROM community_member_states WHERE user_sub = 'migration-student';
	`); err != nil {
		t.Fatalf("remove community downgrade probe: %v", err)
	}
	var revision int
	var blockCount int
	if err := database.QueryRowContext(ctx, "SELECT revision FROM courses WHERE id = 'course-go-backend'").Scan(&revision); err != nil {
		t.Fatalf("read upgraded course revision: %v", err)
	}
	if err := database.QueryRowContext(ctx, "SELECT count(*) FROM lesson_blocks WHERE lesson_version_id = 'lesson-demo-v1'").Scan(&blockCount); err != nil {
		t.Fatalf("read upgraded published blocks: %v", err)
	}
	if revision != 1 || blockCount != 1 {
		t.Fatalf("upgraded Stage 2A data revision=%d blocks=%d", revision, blockCount)
	}
	var canUpdateAssets, canDeleteAssets bool
	if err := database.QueryRowContext(ctx, `
		SELECT has_table_privilege('platform_app', 'content_assets', 'UPDATE'),
		       has_table_privilege('platform_app', 'content_assets', 'DELETE')
	`).Scan(&canUpdateAssets, &canDeleteAssets); err != nil {
		t.Fatalf("read content asset privileges: %v", err)
	}
	if canUpdateAssets || canDeleteAssets {
		t.Fatalf("runtime content asset mutation privileges update=%t delete=%t", canUpdateAssets, canDeleteAssets)
	}
	var canSelectProgress, canInsertProgress, canUpdateProgress, canDeleteProgress bool
	if err := database.QueryRowContext(ctx, `
		SELECT has_table_privilege('platform_app', 'lesson_progress', 'SELECT'),
		       has_table_privilege('platform_app', 'lesson_progress', 'INSERT'),
		       has_table_privilege('platform_app', 'lesson_progress', 'UPDATE'),
		       has_table_privilege('platform_app', 'lesson_progress', 'DELETE')
	`).Scan(&canSelectProgress, &canInsertProgress, &canUpdateProgress, &canDeleteProgress); err != nil {
		t.Fatalf("read progress privileges: %v", err)
	}
	if !canSelectProgress || !canInsertProgress || canUpdateProgress || canDeleteProgress {
		t.Fatalf("runtime progress privileges select=%t insert=%t update=%t delete=%t", canSelectProgress, canInsertProgress, canUpdateProgress, canDeleteProgress)
	}
	var canSelectActivity, canInsertActivity, canUpdateActivity, canDeleteActivity bool
	for _, table := range []string{"learning_activity_state", "learning_activity_days"} {
		if err := database.QueryRowContext(ctx, `
			SELECT has_table_privilege('platform_app', $1, 'SELECT'),
			       has_table_privilege('platform_app', $1, 'INSERT'),
			       has_table_privilege('platform_app', $1, 'UPDATE'),
			       has_table_privilege('platform_app', $1, 'DELETE')
		`, table).Scan(&canSelectActivity, &canInsertActivity, &canUpdateActivity, &canDeleteActivity); err != nil {
			t.Fatalf("read activity privileges for %s: %v", table, err)
		}
		if !canSelectActivity || !canInsertActivity || !canUpdateActivity || canDeleteActivity {
			t.Fatalf("runtime activity privileges for %s select=%t insert=%t update=%t delete=%t", table, canSelectActivity, canInsertActivity, canUpdateActivity, canDeleteActivity)
		}
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO learning_activity_state (user_sub, last_heartbeat_at)
		VALUES ('migration-student', CURRENT_TIMESTAMP);
		INSERT INTO learning_activity_days (user_sub, activity_date, active_seconds, last_activity_at)
		VALUES ('migration-student', CURRENT_DATE, 30, CURRENT_TIMESTAMP);
	`); err != nil {
		t.Fatalf("insert activity downgrade probe: %v", err)
	}
	if _, err := provider.DownTo(ctx, 5); err == nil {
		t.Fatal("activity downgrade with user data error = nil")
	}
	if _, err := database.ExecContext(ctx, `
		DELETE FROM learning_activity_days WHERE user_sub = 'migration-student';
		DELETE FROM learning_activity_state WHERE user_sub = 'migration-student';
	`); err != nil {
		t.Fatalf("remove activity downgrade probe: %v", err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO lesson_progress (user_sub, lesson_id, completed_lesson_version_id)
		VALUES ('migration-student', 'lesson-demo', 'lesson-demo-v1')
	`); err != nil {
		t.Fatalf("insert progress downgrade probe: %v", err)
	}
	if _, err := provider.DownTo(ctx, 4); err == nil {
		t.Fatal("progress downgrade with completion data error = nil")
	}
	if _, err := database.ExecContext(ctx, `
		ALTER TABLE lesson_progress DISABLE TRIGGER lesson_progress_immutable;
		DELETE FROM lesson_progress WHERE user_sub = 'migration-student';
		ALTER TABLE lesson_progress ENABLE TRIGGER lesson_progress_immutable;
	`); err != nil {
		t.Fatalf("remove progress downgrade probe: %v", err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO practice_tasks (id, lesson_id) VALUES ('stdout-multi-check-task', 'lesson-demo');
		INSERT INTO practice_task_versions (
			id, task_id, status, is_working, kind, title, instructions
		) VALUES (
			'stdout-multi-check-working', 'stdout-multi-check-task', 'draft', TRUE,
			'stdout', 'Multiple checks', 'Verify that stdout tasks accept several checks.'
		);
		INSERT INTO practice_task_checks (
			id, task_version_id, position, kind, stdin, expected_output
		) VALUES
			('stdout-check-1', 'stdout-multi-check-working', 0, 'stdout', '', 'one'),
			('stdout-check-2', 'stdout-multi-check-working', 1, 'stdout', 'two', 'two');
	`); err != nil {
		t.Fatalf("insert multiple stdout checks: %v", err)
	}
	if _, err := database.ExecContext(ctx, `
		DELETE FROM practice_task_versions WHERE id = 'stdout-multi-check-working';
		DELETE FROM practice_tasks WHERE id = 'stdout-multi-check-task';
	`); err != nil {
		t.Fatalf("remove multiple stdout checks probe: %v", err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO lesson_blocks (id, lesson_version_id, position, kind, body)
		VALUES ('stage-2b-table-probe', 'lesson-demo-working', 99, 'table', '| A | B |')
	`); err != nil {
		t.Fatalf("insert Stage 2B downgrade probe: %v", err)
	}
	if _, err := provider.DownTo(ctx, 2); err == nil {
		t.Fatal("Stage 2B downgrade with typed content error = nil")
	}
	if _, err := database.ExecContext(ctx, "DELETE FROM lesson_blocks WHERE id = 'stage-2b-table-probe'"); err != nil {
		t.Fatalf("remove Stage 2B downgrade probe: %v", err)
	}
	if _, err := database.ExecContext(ctx, "DELETE FROM platform_users"); err != nil {
		t.Fatalf("remove business users before full safe rollback: %v", err)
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

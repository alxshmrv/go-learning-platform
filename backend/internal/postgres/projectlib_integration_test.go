//go:build integration

package postgres_test

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	postgrescontainer "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"platform/backend/db/migrations"
	"platform/backend/internal/blobstore"
	"platform/backend/internal/community"
	"platform/backend/internal/config"
	"platform/backend/internal/learning"
	postgresadapter "platform/backend/internal/postgres"
	"platform/backend/internal/projectlib"
)

func TestProjectLibraryRepositoryKeepsSnapshotsImmutableAndValidatesProjectComments(t *testing.T) {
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
		INSERT INTO platform_users (subject) VALUES ('student')
	`); err != nil {
		t.Fatalf("seed platform user: %v", err)
	}
	pool, err := pgxpool.New(ctx, connectionString)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	repository := postgresadapter.NewProjectLibraryRepository(pool)
	store := startProjectMinIO(t, ctx)
	service := projectlib.NewService(repository, store, nil, learning.RenderMarkdown, nil)
	archive := projectArchive(t, map[string]string{
		"reference/README.md":   "# HTTP reference\n\nSafe README.",
		"reference/cmd/main.go": "package main\n\nfunc main() {}\n",
	})
	imported, err := service.ImportZIP(ctx, projectlib.Metadata{
		Title: "Imported reference", Description: "MinIO and PostgreSQL", Difficulty: projectlib.DifficultyBeginner,
		Topics: []string{"Go"}, Technologies: []string{"net/http"}, Practices: []string{"Testing"},
	}, archive)
	if err != nil {
		t.Fatalf("import project through PostgreSQL and MinIO: %v", err)
	}
	if imported.Project.CurrentSnapshotID != imported.Snapshot.ID || len(imported.Files) != 2 || !strings.Contains(imported.READMEHTML, "HTTP reference") {
		t.Fatalf("imported detail = %+v", imported)
	}
	sourceBody, err := store.Get(ctx, imported.Snapshot.SourceObjectKey)
	if err != nil {
		t.Fatalf("get stored source archive: %v", err)
	}
	storedArchive, readErr := io.ReadAll(sourceBody)
	closeErr := sourceBody.Close()
	if readErr != nil || closeErr != nil || !bytes.Equal(storedArchive, archive) {
		t.Fatalf("stored source archive = %d bytes, read=%v close=%v", len(storedArchive), readErr, closeErr)
	}
	storedDetail, err := service.Project(ctx, imported.Project.ID, imported.Snapshot.ID)
	if err != nil || !strings.Contains(storedDetail.READMEHTML, "Safe README") {
		t.Fatalf("read imported project = %+v, %v", storedDetail, err)
	}
	storedFile, err := service.File(ctx, imported.Project.ID, imported.Snapshot.ID, "cmd/main.go")
	if err != nil || storedFile.Content != "package main\n\nfunc main() {}\n" {
		t.Fatalf("read exact imported file = %+v, %v", storedFile, err)
	}

	metadata := projectlib.Metadata{
		Title: "HTTP reference", Description: "Эталонный API", Difficulty: projectlib.DifficultyIntermediate,
		Topics: []string{"HTTP"}, Technologies: []string{"PostgreSQL"}, Practices: []string{"Testing"},
	}
	atomicProject := projectlib.Project{
		ID: "project-atomic-failure", SourceKind: projectlib.SourceZIP,
		Metadata: metadata, CurrentSnapshotID: "snapshot-atomic-failure",
	}
	atomicSnapshot := projectlib.Snapshot{
		ID: "snapshot-atomic-failure", ProjectID: atomicProject.ID,
		SourceObjectKey: "project-snapshots/snapshot-atomic-failure/source.zip",
	}
	duplicateFile := projectlib.File{
		SnapshotID: atomicSnapshot.ID, Path: "main.go", ObjectKey: "duplicate", Size: 1,
		SHA256: strings.Repeat("f", 64), Language: "go", LineCount: 1, Viewable: true,
	}
	if _, err := repository.Create(ctx, atomicProject, atomicSnapshot, []projectlib.File{duplicateFile, duplicateFile}); !errors.Is(err, projectlib.ErrConflict) {
		t.Fatalf("duplicate manifest error = %v", err)
	}
	var atomicProjects, atomicSnapshots int
	if err := database.QueryRowContext(ctx, "SELECT count(*) FROM project_library_projects WHERE id = $1", atomicProject.ID).Scan(&atomicProjects); err != nil {
		t.Fatalf("count rolled-back project: %v", err)
	}
	if err := database.QueryRowContext(ctx, "SELECT count(*) FROM project_library_snapshots WHERE id = $1", atomicSnapshot.ID).Scan(&atomicSnapshots); err != nil {
		t.Fatalf("count rolled-back snapshot: %v", err)
	}
	if atomicProjects != 0 || atomicSnapshots != 0 {
		t.Fatalf("failed import left project=%d snapshots=%d", atomicProjects, atomicSnapshots)
	}
	project := projectlib.Project{
		ID: "project-reference", SourceKind: projectlib.SourceGitHub,
		SourceURL: "https://github.com/acme/reference", Metadata: metadata, CurrentSnapshotID: "snapshot-v1",
	}
	snapshotV1 := projectlib.Snapshot{
		ID: "snapshot-v1", ProjectID: project.ID, Ordinal: 1,
		CommitSHA: strings.Repeat("a", 40), SourceObjectKey: "project-snapshots/snapshot-v1/source.zip",
	}
	filesV1 := []projectlib.File{
		{SnapshotID: snapshotV1.ID, Path: "README.md", ObjectKey: "project-snapshots/snapshot-v1/readme", Size: 8, SHA256: strings.Repeat("b", 64), Language: "markdown", LineCount: 1, Viewable: true, README: true},
		{SnapshotID: snapshotV1.ID, Path: "main.go", ObjectKey: "project-snapshots/snapshot-v1/main", Size: 12, SHA256: strings.Repeat("c", 64), Language: "go", LineCount: 2, Viewable: true},
	}
	detailV1, err := repository.Create(ctx, project, snapshotV1, filesV1)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if detailV1.Project.CurrentSnapshotID != snapshotV1.ID || len(detailV1.Files) != 2 || len(detailV1.Snapshots) != 1 {
		t.Fatalf("detail v1 = %+v", detailV1)
	}

	projectService := projectlib.NewService(repository, nil, nil, nil, nil)
	annotation, err := projectService.CreateAnnotation(ctx, projectlib.AnnotationInput{
		ProjectID: project.ID, Kind: projectlib.AnnotationLine, SnapshotID: snapshotV1.ID,
		Path: "main.go", LineStart: 1, LineEnd: 2, Body: "Точка входа",
	})
	if err != nil {
		t.Fatalf("create line annotation: %v", err)
	}
	if annotation.SnapshotID != snapshotV1.ID || annotation.LineEnd != 2 {
		t.Fatalf("annotation = %+v", annotation)
	}

	page, err := projectService.Catalog(ctx, projectlib.CatalogFilter{
		Query: "api", Difficulties: []projectlib.Difficulty{projectlib.DifficultyIntermediate},
		Topics: []string{"http"}, Technologies: []string{"postgresql"}, Practices: []string{"testing"},
	}, "", 20)
	if err != nil || len(page.Projects) != 1 || page.Projects[0].Project.ID != project.ID {
		t.Fatalf("catalog = %+v, %v", page, err)
	}

	comments := community.NewService(postgresadapter.NewCommunityRepository(pool))
	comment, err := comments.Create(ctx, community.CreateInput{
		Subject: "student", Target: community.Target{Kind: community.TargetProject, ID: project.ID}, Body: "Полезный проект",
	})
	if err != nil || comment.Target.ID != project.ID {
		t.Fatalf("project comment = %+v, %v", comment, err)
	}
	if _, err := comments.Create(ctx, community.CreateInput{
		Subject: "student", Target: community.Target{Kind: community.TargetProject, ID: "missing"}, Body: "missing",
	}); !errors.Is(err, community.ErrNotFound) {
		t.Fatalf("missing project comment error = %v", err)
	}

	snapshotV2 := projectlib.Snapshot{
		ID: "snapshot-v2", ProjectID: project.ID, CommitSHA: strings.Repeat("d", 40),
		SourceObjectKey: "project-snapshots/snapshot-v2/source.zip",
	}
	filesV2 := []projectlib.File{{
		SnapshotID: snapshotV2.ID, Path: "main.go", ObjectKey: "project-snapshots/snapshot-v2/main",
		Size: 18, SHA256: strings.Repeat("e", 64), Language: "go", LineCount: 3, Viewable: true,
	}}
	detailV2, err := repository.Refresh(ctx, project.ID, snapshotV2, filesV2)
	if err != nil {
		t.Fatalf("refresh project: %v", err)
	}
	if detailV2.Project.CurrentSnapshotID != snapshotV2.ID || detailV2.Snapshot.Ordinal != 2 || len(detailV2.Snapshots) != 2 || len(detailV2.Annotations) != 0 {
		t.Fatalf("detail v2 = %+v", detailV2)
	}
	historical, err := repository.Get(ctx, project.ID, snapshotV1.ID)
	if err != nil {
		t.Fatalf("read historical snapshot: %v", err)
	}
	if historical.Snapshot.CommitSHA != snapshotV1.CommitSHA || len(historical.Files) != 2 || len(historical.Annotations) != 1 {
		t.Fatalf("historical snapshot = %+v", historical)
	}

	if _, err := database.ExecContext(ctx, "UPDATE project_library_snapshots SET commit_sha = $1 WHERE id = $2", strings.Repeat("f", 40), snapshotV1.ID); err == nil {
		t.Fatal("snapshot update bypassed immutability trigger")
	}
	if _, err := database.ExecContext(ctx, "DELETE FROM project_library_files WHERE snapshot_id = $1 AND path = 'main.go'", snapshotV1.ID); err == nil {
		t.Fatal("file delete bypassed immutability trigger")
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO project_library_projects (
			id, source_kind, title, description, difficulty, topics, current_snapshot_id
		) VALUES ('foreign-project', 'zip', 'Foreign', 'Foreign snapshot', 'beginner', ARRAY['Go'], 'snapshot-v1')
	`); err == nil {
		t.Fatal("project accepted current snapshot from another project")
	}

	for table, expected := range map[string][4]bool{
		"project_library_projects":    {true, true, true, false},
		"project_library_snapshots":   {true, true, false, false},
		"project_library_files":       {true, true, false, false},
		"project_library_annotations": {true, true, false, true},
	} {
		var selectAllowed, insertAllowed, updateAllowed, deleteAllowed bool
		if err := database.QueryRowContext(ctx, `
			SELECT has_table_privilege('platform_app', $1, 'SELECT'),
			       has_table_privilege('platform_app', $1, 'INSERT'),
			       has_table_privilege('platform_app', $1, 'UPDATE'),
			       has_table_privilege('platform_app', $1, 'DELETE')
		`, table).Scan(&selectAllowed, &insertAllowed, &updateAllowed, &deleteAllowed); err != nil {
			t.Fatalf("read privileges for %s: %v", table, err)
		}
		actual := [4]bool{selectAllowed, insertAllowed, updateAllowed, deleteAllowed}
		if actual != expected {
			t.Fatalf("privileges for %s = %v, want %v", table, actual, expected)
		}
	}
}

func startProjectMinIO(t *testing.T, ctx context.Context) *blobstore.S3 {
	t.Helper()
	container, err := testcontainers.Run(ctx,
		"quay.io/minio/minio:RELEASE.2025-06-13T11-33-47Z",
		testcontainers.WithExposedPorts("9000/tcp"),
		testcontainers.WithEnv(map[string]string{
			"MINIO_ROOT_USER": "project-test", "MINIO_ROOT_PASSWORD": "project-test-password",
		}),
		testcontainers.WithCmd("server", "/data"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/minio/health/live").WithPort("9000/tcp")),
	)
	if err != nil {
		t.Fatalf("start project MinIO: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	endpoint, err := container.Endpoint(ctx, "http")
	if err != nil {
		t.Fatalf("project MinIO endpoint: %v", err)
	}
	const bucket = "platform-private"
	awsConfig, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion("us-east-1"),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("project-test", "project-test-password", "")),
		awsconfig.WithBaseEndpoint(endpoint),
	)
	if err != nil {
		t.Fatalf("load project S3 config: %v", err)
	}
	client := s3.NewFromConfig(awsConfig, func(options *s3.Options) { options.UsePathStyle = true })
	if _, err := client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)}); err != nil {
		t.Fatalf("create project bucket: %v", err)
	}
	store, err := blobstore.NewS3(ctx, config.ObjectStore{
		Endpoint: endpoint, Region: "us-east-1", AccessKey: "project-test",
		SecretKey: "project-test-password", Bucket: bucket,
	})
	if err != nil {
		t.Fatalf("create project S3 adapter: %v", err)
	}
	return store
}

func projectArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, content := range entries {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatalf("create ZIP entry %s: %v", name, err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatalf("write ZIP entry %s: %v", name, err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatalf("close project ZIP: %v", err)
	}
	return buffer.Bytes()
}

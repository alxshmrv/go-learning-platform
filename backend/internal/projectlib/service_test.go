package projectlib

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type fakeProjectRepository struct {
	detail       Detail
	file         File
	sourceURL    string
	createErr    error
	refreshErr   error
	annotation   Annotation
	deleted      string
	createdFiles []File
}

func (repository *fakeProjectRepository) Create(_ context.Context, project Project, snapshot Snapshot, files []File) (Detail, error) {
	if repository.createErr != nil {
		return Detail{}, repository.createErr
	}
	now := time.Date(2026, 7, 17, 9, 0, 0, 0, time.UTC)
	project.CreatedAt = now
	snapshot.CreatedAt = now
	repository.createdFiles = files
	repository.detail = Detail{Project: project, Snapshot: snapshot, Snapshots: []Snapshot{snapshot}, Files: files}
	return repository.detail, nil
}
func (repository *fakeProjectRepository) Refresh(_ context.Context, projectID string, snapshot Snapshot, files []File) (Detail, error) {
	if repository.refreshErr != nil {
		return Detail{}, repository.refreshErr
	}
	snapshot.ProjectID = projectID
	snapshot.Ordinal = 2
	repository.detail.Snapshot = snapshot
	repository.detail.Project.CurrentSnapshotID = snapshot.ID
	repository.detail.Files = files
	return repository.detail, nil
}
func (repository *fakeProjectRepository) List(context.Context, CatalogFilter, Cursor, int) ([]Summary, error) {
	return []Summary{{Project: repository.detail.Project, Snapshot: repository.detail.Snapshot}}, nil
}
func (repository *fakeProjectRepository) Get(context.Context, string, string) (Detail, error) {
	if repository.detail.Project.ID == "" {
		return Detail{}, ErrNotFound
	}
	return repository.detail, nil
}
func (repository *fakeProjectRepository) GetFile(context.Context, string, string, string) (File, error) {
	if repository.file.Path == "" {
		return File{}, ErrNotFound
	}
	return repository.file, nil
}
func (repository *fakeProjectRepository) GitHubSourceURL(context.Context, string) (string, error) {
	if repository.sourceURL == "" {
		return "", ErrConflict
	}
	return repository.sourceURL, nil
}
func (repository *fakeProjectRepository) CreateAnnotation(_ context.Context, annotation Annotation) (Annotation, error) {
	annotation.CreatedAt = time.Date(2026, 7, 17, 10, 0, 0, 0, time.UTC)
	repository.annotation = annotation
	return annotation, nil
}
func (repository *fakeProjectRepository) DeleteAnnotation(_ context.Context, _, annotationID string) error {
	repository.deleted = annotationID
	return nil
}

type fakeProjectObjects struct {
	values     map[string][]byte
	deleted    []string
	getCalls   int
	putFailure error
	deleteErr  error
}

func (objects *fakeProjectObjects) Put(_ context.Context, key, _ string, body io.Reader, _ int64) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	if objects.values == nil {
		objects.values = map[string][]byte{}
	}
	objects.values[key] = data
	return objects.putFailure
}
func (objects *fakeProjectObjects) Get(_ context.Context, key string) (io.ReadCloser, error) {
	objects.getCalls++
	value, exists := objects.values[key]
	if !exists {
		return nil, ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(value)), nil
}
func (objects *fakeProjectObjects) Delete(_ context.Context, key string) error {
	objects.deleted = append(objects.deleted, key)
	delete(objects.values, key)
	return objects.deleteErr
}

type fakeGitHubSource struct {
	archive GitHubArchive
	err     error
}

func (source fakeGitHubSource) Fetch(context.Context, string) (GitHubArchive, error) {
	return source.archive, source.err
}

func TestImportZIPPersistsBoundedObjectsAndRendersREADME(t *testing.T) {
	t.Parallel()
	repository := &fakeProjectRepository{}
	objects := &fakeProjectObjects{}
	renderedSource := ""
	service := NewService(repository, objects, fakeGitHubSource{}, func(source string) (string, error) {
		renderedSource = source
		return "<h1>Safe</h1>", nil
	}, nil)
	archive := buildZIP(t,
		zipEntry{name: "sample/README.md", data: []byte("# Read me")},
		zipEntry{name: "sample/main.go", data: []byte("package main\n")},
	)
	detail, err := service.ImportZIP(t.Context(), validMetadata(), archive)
	if err != nil {
		t.Fatalf("ImportZIP() error = %v", err)
	}
	if detail.Project.SourceKind != SourceZIP || detail.Project.CurrentSnapshotID != detail.Snapshot.ID || detail.Snapshot.Ordinal != 1 {
		t.Fatalf("detail = %+v", detail)
	}
	if renderedSource != "# Read me" || detail.READMEHTML != "<h1>Safe</h1>" {
		t.Fatalf("README source = %q, HTML = %q", renderedSource, detail.READMEHTML)
	}
	if len(objects.values) != 3 || len(repository.createdFiles) != 2 {
		t.Fatalf("objects = %d, files = %d", len(objects.values), len(repository.createdFiles))
	}
	for _, file := range repository.createdFiles {
		if file.ObjectKey == "" || len(file.Data) != 0 || file.SnapshotID != detail.Snapshot.ID {
			t.Fatalf("persisted file = %+v", file)
		}
	}
}

func TestImportFailureCleansOnlyNewSnapshotObjects(t *testing.T) {
	t.Parallel()
	repository := &fakeProjectRepository{createErr: errors.New("database unavailable")}
	objects := &fakeProjectObjects{}
	service := NewService(repository, objects, fakeGitHubSource{}, func(string) (string, error) { return "", nil }, nil)
	_, err := service.ImportZIP(t.Context(), validMetadata(), buildZIP(t, zipEntry{name: "main.go", data: []byte("package main")}))
	if err == nil || !strings.Contains(err.Error(), "database unavailable") {
		t.Fatalf("ImportZIP() error = %v", err)
	}
	if len(objects.values) != 0 || len(objects.deleted) != 2 {
		t.Fatalf("remaining objects = %d, deleted = %v", len(objects.values), objects.deleted)
	}
}

func TestRefreshFailureDoesNotReturnAReplacementAndCleansObjects(t *testing.T) {
	t.Parallel()
	archive := buildZIP(t, zipEntry{name: "repo/main.go", data: []byte("package main")})
	repository := &fakeProjectRepository{
		sourceURL: "https://github.com/acme/course", refreshErr: errors.New("commit failed"),
		detail: Detail{Project: Project{ID: "project", CurrentSnapshotID: "old"}, Snapshot: Snapshot{ID: "old"}},
	}
	objects := &fakeProjectObjects{}
	service := NewService(repository, objects, fakeGitHubSource{archive: GitHubArchive{
		CanonicalURL: repository.sourceURL, CommitSHA: strings.Repeat("a", 40), ZIP: archive,
	}}, func(string) (string, error) { return "", nil }, nil)
	if _, err := service.Refresh(t.Context(), "project"); err == nil || !strings.Contains(err.Error(), "commit failed") {
		t.Fatalf("Refresh() error = %v", err)
	}
	if repository.detail.Project.CurrentSnapshotID != "old" || len(objects.values) != 0 || len(objects.deleted) != 2 {
		t.Fatalf("detail = %+v, objects = %d, deleted = %v", repository.detail, len(objects.values), objects.deleted)
	}
}

func TestFileAndAnnotationsEnforceViewableExactSnapshotBoundary(t *testing.T) {
	t.Parallel()
	content := []byte("line one\nline two")
	digest := sha256.Sum256(content)
	objects := &fakeProjectObjects{values: map[string][]byte{"file-key": content}}
	repository := &fakeProjectRepository{
		detail: Detail{Project: Project{ID: "project"}},
		file: File{
			SnapshotID: "snapshot", Path: "main.go", ObjectKey: "file-key", Size: 17,
			SHA256: hex.EncodeToString(digest[:]), Language: "go", LineCount: 2, Viewable: true,
		},
	}
	service := NewService(repository, objects, fakeGitHubSource{}, func(string) (string, error) { return "", nil }, nil)
	file, err := service.File(t.Context(), "project", "snapshot", "main.go")
	if err != nil || file.Content != "line one\nline two" {
		t.Fatalf("File() = %+v, %v", file, err)
	}
	annotation, err := service.CreateAnnotation(t.Context(), AnnotationInput{
		ProjectID: "project", Kind: AnnotationLine, SnapshotID: "snapshot", Path: "main.go",
		LineStart: 1, LineEnd: 2, Body: "  Важная строка  ",
	})
	if err != nil || annotation.Body != "Важная строка" || repository.annotation.Path != "main.go" {
		t.Fatalf("CreateAnnotation() = %+v, %v", annotation, err)
	}
	if _, err := service.CreateAnnotation(t.Context(), AnnotationInput{
		ProjectID: "project", Kind: AnnotationLine, SnapshotID: "snapshot", Path: "main.go",
		LineStart: 3, LineEnd: 3, Body: "out of range",
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("out-of-range annotation error = %v", err)
	}
	objects.values["file-key"] = []byte("line one\nline six")
	if _, err := service.File(t.Context(), "project", "snapshot", "main.go"); !errors.Is(err, ErrSourceFailure) {
		t.Fatalf("corrupt file error = %v", err)
	}
	objects.values["file-key"] = []byte("short")
	if _, err := service.File(t.Context(), "project", "snapshot", "main.go"); !errors.Is(err, ErrSourceFailure) {
		t.Fatalf("truncated file error = %v", err)
	}
	repository.file.Viewable = false
	getCalls := objects.getCalls
	if _, err := service.File(t.Context(), "project", "snapshot", "main.go"); !errors.Is(err, ErrFileNotViewable) {
		t.Fatalf("binary File() error = %v", err)
	}
	if objects.getCalls != getCalls {
		t.Fatal("non-viewable file reached object storage")
	}
}

func TestMetadataAndCatalogCursorValidation(t *testing.T) {
	t.Parallel()
	repository := &fakeProjectRepository{detail: Detail{
		Project: Project{ID: "project", CreatedAt: time.Now()}, Snapshot: Snapshot{ID: "snapshot"},
	}}
	service := NewService(repository, &fakeProjectObjects{}, fakeGitHubSource{}, func(string) (string, error) { return "", nil }, nil)
	if _, err := service.ImportZIP(t.Context(), Metadata{Title: "x"}, []byte("bad")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid metadata error = %v", err)
	}
	if _, err := service.Catalog(t.Context(), CatalogFilter{Difficulties: []Difficulty{"unknown"}}, "", 20); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid filter error = %v", err)
	}
	if _, err := service.Catalog(t.Context(), CatalogFilter{}, "not-base64", 20); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid cursor error = %v", err)
	}
}

func validMetadata() Metadata {
	return Metadata{
		Title: "Reference API", Description: "Небольшой эталонный сервис.", Difficulty: DifficultyIntermediate,
		Topics: []string{"HTTP"}, Technologies: []string{"PostgreSQL"}, Practices: []string{"Testing"},
	}
}

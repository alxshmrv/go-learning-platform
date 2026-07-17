package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"platform/backend/internal/projectlib"
)

type testProjects struct {
	page         projectlib.Page
	detail       projectlib.Detail
	file         projectlib.ViewedFile
	filter       projectlib.CatalogFilter
	cursor       string
	limit        int
	projectID    string
	snapshotID   string
	filePath     string
	metadata     projectlib.Metadata
	sourceURL    string
	archive      []byte
	annotation   projectlib.AnnotationInput
	annotationID string
	err          error
}

func (service *testProjects) Catalog(_ context.Context, filter projectlib.CatalogFilter, cursor string, limit int) (projectlib.Page, error) {
	service.filter, service.cursor, service.limit = filter, cursor, limit
	return service.page, service.err
}
func (service *testProjects) Project(_ context.Context, projectID, snapshotID string) (projectlib.Detail, error) {
	service.projectID, service.snapshotID = projectID, snapshotID
	return service.detail, service.err
}
func (service *testProjects) File(_ context.Context, projectID, snapshotID, path string) (projectlib.ViewedFile, error) {
	service.projectID, service.snapshotID, service.filePath = projectID, snapshotID, path
	return service.file, service.err
}
func (service *testProjects) ImportGitHub(_ context.Context, metadata projectlib.Metadata, sourceURL string) (projectlib.Detail, error) {
	service.metadata, service.sourceURL = metadata, sourceURL
	return service.detail, service.err
}
func (service *testProjects) ImportZIP(_ context.Context, metadata projectlib.Metadata, archive []byte) (projectlib.Detail, error) {
	service.metadata, service.archive = metadata, archive
	return service.detail, service.err
}
func (service *testProjects) Refresh(_ context.Context, projectID string) (projectlib.Detail, error) {
	service.projectID = projectID
	return service.detail, service.err
}
func (service *testProjects) CreateAnnotation(_ context.Context, input projectlib.AnnotationInput) (projectlib.Annotation, error) {
	service.annotation = input
	return projectlib.Annotation{ID: "annotation", ProjectID: input.ProjectID, Kind: input.Kind, Body: input.Body}, service.err
}
func (service *testProjects) DeleteAnnotation(_ context.Context, projectID, annotationID string) error {
	service.projectID, service.annotationID = projectID, annotationID
	return service.err
}

func projectHandler(service ProjectLibraryService) http.Handler {
	return NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: &testProfiles{}, Projects: service,
		Readiness: func(context.Context) error { return nil },
	})
}

func TestProjectCatalogSnapshotAndFileHTTPContracts(t *testing.T) {
	now := time.Date(2026, 7, 17, 9, 0, 0, 0, time.UTC)
	service := &testProjects{
		page: projectlib.Page{Projects: []projectlib.Summary{{
			Project: projectlib.Project{ID: "project", SourceKind: projectlib.SourceGitHub, SourceURL: "https://github.com/acme/course", Metadata: projectlib.Metadata{
				Title: "Course API", Description: "Reference", Difficulty: projectlib.DifficultyIntermediate,
				Topics: []string{"HTTP"}, Technologies: []string{"PostgreSQL"}, Practices: []string{"Testing"},
			}, CurrentSnapshotID: "snapshot", CreatedAt: now},
			Snapshot: projectlib.Snapshot{ID: "snapshot", ProjectID: "project", Ordinal: 1, CommitSHA: strings.Repeat("a", 40), SourceObjectKey: "secret-object", CreatedAt: now},
		}}},
		file: projectlib.ViewedFile{Path: "cmd/app/main.go", Language: "go", Content: "package main", LineCount: 1},
	}
	handler := projectHandler(service)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/projects?query=api&difficulty=intermediate&topic=HTTP&technology=PostgreSQL&practice=Testing&cursor=opaque&limit=10", "student-token", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("catalog status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if service.filter.Query != "api" || len(service.filter.Topics) != 1 || service.cursor != "opaque" || service.limit != 10 {
		t.Fatalf("catalog input = %+v, %q, %d", service.filter, service.cursor, service.limit)
	}
	if strings.Contains(recorder.Body.String(), "secret-object") {
		t.Fatalf("catalog leaked object key: %s", recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/projects/project/snapshots/snapshot/file?path=cmd%2Fapp%2Fmain.go", "student-token", nil))
	if recorder.Code != http.StatusOK || service.projectID != "project" || service.snapshotID != "snapshot" || service.filePath != "cmd/app/main.go" {
		t.Fatalf("file response = %d %s, input = %q/%q/%q", recorder.Code, recorder.Body.String(), service.projectID, service.snapshotID, service.filePath)
	}
	var file projectViewedFileDTO
	if err := json.NewDecoder(recorder.Body).Decode(&file); err != nil || file.Content != "package main" {
		t.Fatalf("file = %+v, %v", file, err)
	}

	service.detail = projectlib.Detail{Project: service.page.Projects[0].Project, Snapshot: service.page.Projects[0].Snapshot}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/projects/project/snapshots/historical", "student-token", nil))
	if recorder.Code != http.StatusOK || service.snapshotID != "historical" {
		t.Fatalf("historical response = %d %s, snapshot = %q", recorder.Code, recorder.Body.String(), service.snapshotID)
	}
}

func TestProjectAdminImportsAreRoleProtectedAndStrict(t *testing.T) {
	service := &testProjects{detail: projectlib.Detail{Project: projectlib.Project{ID: "project"}, Snapshot: projectlib.Snapshot{ID: "snapshot"}}}
	handler := projectHandler(service)

	student := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPost, "/api/v1/admin/projects/import/github", "student-token", strings.NewReader(`{"title":"T"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(student, request)
	if student.Code != http.StatusForbidden {
		t.Fatalf("student import status = %d", student.Code)
	}

	invalid := httptest.NewRecorder()
	request = authenticatedRequest(http.MethodPost, "/api/v1/admin/projects/import/github", "admin-token", strings.NewReader(`{"title":"T","description":"D","difficulty":"beginner","topics":["Go"],"technologies":[],"practices":[],"sourceUrl":"https://github.com/acme/course","admin":true}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(invalid, request)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("strict GitHub status = %d, body = %s", invalid.Code, invalid.Body.String())
	}

	valid := httptest.NewRecorder()
	request = authenticatedRequest(http.MethodPost, "/api/v1/admin/projects/import/github", "admin-token", strings.NewReader(`{"title":"T","description":"D","difficulty":"beginner","topics":["Go"],"technologies":[],"practices":[],"sourceUrl":"https://github.com/acme/course"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(valid, request)
	if valid.Code != http.StatusCreated || service.sourceURL != "https://github.com/acme/course" || service.metadata.Title != "T" {
		t.Fatalf("GitHub response = %d %s, metadata = %+v, URL = %q", valid.Code, valid.Body.String(), service.metadata, service.sourceURL)
	}

	body, contentType := projectMultipart(t, false)
	zipImport := httptest.NewRecorder()
	request = authenticatedRequest(http.MethodPost, "/api/v1/admin/projects/import/zip", "admin-token", body)
	request.Header.Set("Content-Type", contentType)
	handler.ServeHTTP(zipImport, request)
	if zipImport.Code != http.StatusCreated || string(service.archive) != "bounded zip" || service.metadata.Topics[0] != "Go" {
		t.Fatalf("ZIP response = %d %s, archive = %q, metadata = %+v", zipImport.Code, zipImport.Body.String(), service.archive, service.metadata)
	}

	body, contentType = projectMultipart(t, true)
	unknown := httptest.NewRecorder()
	request = authenticatedRequest(http.MethodPost, "/api/v1/admin/projects/import/zip", "admin-token", body)
	request.Header.Set("Content-Type", contentType)
	handler.ServeHTTP(unknown, request)
	if unknown.Code != http.StatusBadRequest {
		t.Fatalf("unknown multipart status = %d, body = %s", unknown.Code, unknown.Body.String())
	}

	query := httptest.NewRecorder()
	handler.ServeHTTP(query, authenticatedRequest(http.MethodGet, "/api/v1/projects/project?unexpected=true", "student-token", nil))
	if query.Code != http.StatusBadRequest {
		t.Fatalf("unknown detail query status = %d, body = %s", query.Code, query.Body.String())
	}

	refreshBody := httptest.NewRecorder()
	handler.ServeHTTP(refreshBody, authenticatedRequest(http.MethodPost, "/api/v1/admin/projects/project/refresh", "admin-token", strings.NewReader(`{}`)))
	if refreshBody.Code != http.StatusBadRequest {
		t.Fatalf("refresh body status = %d, body = %s", refreshBody.Code, refreshBody.Body.String())
	}
}

func TestProjectErrorsAndAnnotationBoundaryDoNotLeakInternals(t *testing.T) {
	service := &testProjects{err: projectlib.ErrFileNotViewable}
	handler := projectHandler(service)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/projects/project/snapshots/snapshot/file?path=large.bin", "student-token", nil))
	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), "project_file_not_viewable") {
		t.Fatalf("non-viewable response = %d %s", recorder.Code, recorder.Body.String())
	}

	service.err = fmtError("provider token and internal topology", projectlib.ErrSourceFailure)
	recorder = httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPost, "/api/v1/admin/projects/import/github", "admin-token", strings.NewReader(`{"title":"T","description":"D","difficulty":"beginner","topics":["Go"],"technologies":[],"practices":[],"sourceUrl":"https://github.com/acme/course"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadGateway || strings.Contains(recorder.Body.String(), "provider token") {
		t.Fatalf("source response = %d %s", recorder.Code, recorder.Body.String())
	}

	service.err = nil
	recorder = httptest.NewRecorder()
	request = authenticatedRequest(http.MethodPost, "/api/v1/admin/projects/project/annotations", "admin-token", strings.NewReader(`{"kind":"line","snapshotId":"snapshot","path":"main.go","lineStart":2,"lineEnd":3,"body":"Explain"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated || service.annotation.ProjectID != "project" || service.annotation.LineEnd != 3 {
		t.Fatalf("annotation response = %d %s, input = %+v", recorder.Code, recorder.Body.String(), service.annotation)
	}
}

func projectMultipart(t *testing.T, unknown bool) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	fields := map[string]string{
		"title": "ZIP project", "description": "Reference", "difficulty": "beginner",
		"topics": `["Go"]`, "technologies": `[]`, "practices": `[]`,
	}
	if unknown {
		fields["admin"] = "true"
	}
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	file, err := writer.CreateFormFile("archive", "project.zip")
	if err != nil {
		t.Fatalf("create archive field: %v", err)
	}
	if _, err := file.Write([]byte("bounded zip")); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return body, writer.FormDataContentType()
}

func fmtError(detail string, cause error) error {
	return errors.Join(errors.New(detail), cause)
}

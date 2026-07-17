package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"platform/backend/internal/learning"
	"platform/backend/internal/practice"
)

type testLearning struct {
	working      learning.LessonDocument
	published    learning.LessonDocument
	updateErr    error
	previewErr   error
	publishErr   error
	treeErr      error
	markdownErr  error
	uploadErr    error
	openErr      error
	lastRevision int32
	updateCalls  int
	previewCalls int
	publishCalls int
	treeCalls    int
	uploadCalls  int
}

func (service *testLearning) PublishedCourse(context.Context) (learning.Course, error) {
	return learning.Course{
		ID: "course", Slug: "go-backend", Title: "Go Backend",
		Sections: []learning.Section{{
			ID: "section", Title: "Раздел", Modules: []learning.Module{{
				ID: "module", Title: "Модуль", Lessons: []learning.LessonSummary{{
					ID: "lesson", Slug: "published", Title: "Опубликовано", PublishedVersionNumber: 1,
				}},
			}},
		}},
	}, nil
}
func (service *testLearning) AdminCourse(ctx context.Context) (learning.Course, error) {
	return service.PublishedCourse(ctx)
}
func (service *testLearning) PublishedLesson(context.Context, string) (learning.LessonDocument, error) {
	return service.published, nil
}
func (service *testLearning) WorkingLesson(context.Context, string) (learning.LessonDocument, error) {
	return service.working, nil
}
func (service *testLearning) UpdateWorkingLesson(_ context.Context, _ string, revision int32, title, summary string, blocks []learning.Block) (learning.LessonDocument, error) {
	service.updateCalls++
	service.lastRevision = revision
	if service.updateErr != nil {
		return learning.LessonDocument{}, service.updateErr
	}
	service.working.Title = title
	service.working.Summary = summary
	service.working.Blocks = blocks
	service.working.Status = learning.StatusDraft
	service.working.Revision++
	return service.working, nil
}
func (service *testLearning) Preview(_ context.Context, _ string, revision int32) (learning.LessonDocument, error) {
	service.previewCalls++
	service.lastRevision = revision
	if service.previewErr != nil {
		return learning.LessonDocument{}, service.previewErr
	}
	service.working.Status = learning.StatusPreview
	service.working.Revision++
	return service.working, nil
}
func (service *testLearning) Publish(_ context.Context, _ string, revision int32) (learning.LessonDocument, learning.LessonDocument, error) {
	service.publishCalls++
	service.lastRevision = revision
	if service.publishErr != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, service.publishErr
	}
	service.published = service.working
	service.published.Status = learning.StatusPublished
	service.published.VersionNumber = 2
	service.working.Status = learning.StatusDraft
	service.working.Revision++
	return service.published, service.working, nil
}

func (service *testLearning) UpdateCourseTree(_ context.Context, _ int32, course learning.Course) (learning.Course, error) {
	service.treeCalls++
	if service.treeErr != nil {
		return learning.Course{}, service.treeErr
	}
	return course, nil
}
func (service *testLearning) PreviewMarkdown(source string) (string, error) {
	if service.markdownErr != nil {
		return "", service.markdownErr
	}
	return "<p>" + source + "</p>", nil
}
func (service *testLearning) UploadContentImage(context.Context, string, []byte) (learning.ContentAsset, error) {
	service.uploadCalls++
	if service.uploadErr != nil {
		return learning.ContentAsset{}, service.uploadErr
	}
	return learning.ContentAsset{ID: "asset-1"}, nil
}
func (service *testLearning) OpenContentImage(context.Context, string) (io.ReadCloser, string, error) {
	if service.openErr != nil {
		return nil, "", service.openErr
	}
	return io.NopCloser(strings.NewReader("image")), "image/png", nil
}

func newLearningTestHandler(service *testLearning) http.Handler {
	return NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: &testProfiles{}, Learning: service,
		Readiness: func(context.Context) error { return nil },
	})
}

func TestStudentContentReturnsPublishedVersionAndNeverDraft(t *testing.T) {
	service := &testLearning{
		published: learning.LessonDocument{
			LessonID: "lesson", Slug: "published", VersionID: "v1", Status: learning.StatusPublished,
			VersionNumber: 1, Title: "Опубликовано", Blocks: []learning.Block{{
				ID: "published-block", Kind: learning.BlockMarkdown, Body: "published body", RenderedHTML: "<p>published body</p>",
			}},
		},
		working: learning.LessonDocument{
			LessonID: "lesson", VersionID: "draft", Status: learning.StatusDraft,
			Revision: 7, Title: "SECRET DRAFT", Blocks: []learning.Block{{Kind: learning.BlockMarkdown, Body: "SECRET DRAFT BODY"}},
		},
	}
	handler := newLearningTestHandler(service)

	studentLesson := httptest.NewRecorder()
	handler.ServeHTTP(studentLesson, authenticatedRequest(http.MethodGet, "/api/v1/lessons/published", "student-token", nil))
	if studentLesson.Code != http.StatusOK {
		t.Fatalf("student lesson response = %d %s", studentLesson.Code, studentLesson.Body.String())
	}
	if strings.Contains(studentLesson.Body.String(), "SECRET DRAFT") || !strings.Contains(studentLesson.Body.String(), "published body") {
		t.Fatalf("student lesson payload = %s", studentLesson.Body.String())
	}

	studentDraft := httptest.NewRecorder()
	handler.ServeHTTP(studentDraft, authenticatedRequest(http.MethodGet, "/api/v1/admin/lessons/lesson/draft", "student-token", nil))
	if studentDraft.Code != http.StatusForbidden {
		t.Fatalf("student draft status = %d", studentDraft.Code)
	}

	adminDraft := httptest.NewRecorder()
	handler.ServeHTTP(adminDraft, authenticatedRequest(http.MethodGet, "/api/v1/admin/lessons/lesson/draft", "admin-token", nil))
	if adminDraft.Code != http.StatusOK || !strings.Contains(adminDraft.Body.String(), "SECRET DRAFT") {
		t.Fatalf("admin draft response = %d %s", adminDraft.Code, adminDraft.Body.String())
	}
}

func TestPublishedLessonReturnsOnlyCanonicalSafeVideoFields(t *testing.T) {
	service := &testLearning{published: learning.LessonDocument{
		LessonID: "lesson", Slug: "published", VersionID: "v1", Status: learning.StatusPublished,
		VersionNumber: 1, Title: "Видео", Blocks: []learning.Block{{
			ID: "video-1", Kind: learning.BlockVideo, VideoProvider: "youtube", VideoID: "dQw4w9WgXcQ",
			VideoURL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
			EmbedURL: "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ",
		}},
	}}
	handler := newLearningTestHandler(service)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/lessons/published", "student-token", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `"videoProvider":"youtube"`) || !strings.Contains(body, `"embedUrl":"https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ"`) {
		t.Fatalf("video response = %s", body)
	}
	if strings.Contains(body, "iframe") || strings.Contains(body, "evil.example") {
		t.Fatalf("video response contains untrusted embed data: %s", body)
	}
}

func TestAdminPracticeDraftRedactsWriteOnlySolutionAndHiddenChecks(t *testing.T) {
	service := &testLearning{working: learning.LessonDocument{
		LessonID: "lesson", VersionID: "working", Status: learning.StatusDraft, Revision: 3, Title: "Практика",
		Blocks: []learning.Block{{
			ID: "practice-block", Kind: learning.BlockPractice, TaskID: "task-1", Task: &practice.TaskDraft{
				ID: "task-1", Kind: practice.TaskGoTest, Title: "Add", Instructions: "Implement Add.",
				Files:        []practice.FileTemplate{{Path: "main.go", Starter: "package task\n", Solution: "SOLUTION-SENTINEL"}},
				HiddenChecks: []practice.HiddenCheck{{Kind: practice.CheckGoTest, Path: "add_test.go", Source: "HIDDEN-SENTINEL"}},
			},
		}},
	}}
	handler := newLearningTestHandler(service)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/admin/lessons/lesson/draft", "admin-token", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if strings.Contains(body, "SOLUTION-SENTINEL") || strings.Contains(body, "HIDDEN-SENTINEL") || strings.Contains(body, "add_test.go") {
		t.Fatalf("admin draft leaked write-only practice data: %s", body)
	}
	if !strings.Contains(body, `"solutionConfigured":true`) || !strings.Contains(body, `"hiddenCheckCount":1`) || !strings.Contains(body, `"preserveSolutions":true`) || !strings.Contains(body, `"preserveHiddenChecks":true`) {
		t.Fatalf("admin draft lacks sealed-field metadata: %s", body)
	}
}

func TestStage2BAdminCommandsRequireAdminAndMapStableErrors(t *testing.T) {
	service := &testLearning{treeErr: learning.ErrTreeConflict, markdownErr: learning.ErrInvalidMarkdown}
	handler := newLearningTestHandler(service)

	studentTree := httptest.NewRecorder()
	studentTreeRequest := authenticatedRequest(http.MethodPut, "/api/v1/admin/course/tree", "student-token", strings.NewReader(`{"expectedRevision":1,"title":"Курс","sections":[]}`))
	studentTreeRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(studentTree, studentTreeRequest)
	if studentTree.Code != http.StatusForbidden || service.treeCalls != 0 {
		t.Fatalf("student tree response=%d calls=%d", studentTree.Code, service.treeCalls)
	}

	adminTree := httptest.NewRecorder()
	adminTreeRequest := authenticatedRequest(http.MethodPut, "/api/v1/admin/course/tree", "admin-token", strings.NewReader(`{"expectedRevision":1,"title":"Курс","sections":[]}`))
	adminTreeRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(adminTree, adminTreeRequest)
	if adminTree.Code != http.StatusConflict || !strings.Contains(adminTree.Body.String(), `"code":"course_revision_conflict"`) {
		t.Fatalf("admin tree response=%d %s", adminTree.Code, adminTree.Body.String())
	}

	studentMarkdown := httptest.NewRecorder()
	studentMarkdownRequest := authenticatedRequest(http.MethodPost, "/api/v1/admin/content/markdown/preview", "student-token", strings.NewReader(`{"source":"# Нет"}`))
	studentMarkdownRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(studentMarkdown, studentMarkdownRequest)
	if studentMarkdown.Code != http.StatusForbidden {
		t.Fatalf("student markdown response=%d", studentMarkdown.Code)
	}

	adminMarkdown := httptest.NewRecorder()
	adminMarkdownRequest := authenticatedRequest(http.MethodPost, "/api/v1/admin/content/markdown/preview", "admin-token", strings.NewReader(`{"source":""}`))
	adminMarkdownRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(adminMarkdown, adminMarkdownRequest)
	if adminMarkdown.Code != http.StatusBadRequest || !strings.Contains(adminMarkdown.Body.String(), `"code":"markdown_invalid"`) {
		t.Fatalf("admin markdown response=%d %s", adminMarkdown.Code, adminMarkdown.Body.String())
	}
}

func TestContentImagesAreAdminUploadedAndAuthenticatedStudentReadable(t *testing.T) {
	service := &testLearning{}
	handler := newLearningTestHandler(service)
	png := string([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})

	studentUpload := httptest.NewRecorder()
	studentUploadRequest := authenticatedRequest(http.MethodPost, "/api/v1/admin/content/images", "student-token", strings.NewReader(png))
	studentUploadRequest.Header.Set("Content-Type", "image/png")
	handler.ServeHTTP(studentUpload, studentUploadRequest)
	if studentUpload.Code != http.StatusForbidden || service.uploadCalls != 0 {
		t.Fatalf("student upload response=%d calls=%d", studentUpload.Code, service.uploadCalls)
	}

	adminUpload := httptest.NewRecorder()
	adminUploadRequest := authenticatedRequest(http.MethodPost, "/api/v1/admin/content/images", "admin-token", strings.NewReader(png))
	adminUploadRequest.Header.Set("Content-Type", "image/png")
	handler.ServeHTTP(adminUpload, adminUploadRequest)
	if adminUpload.Code != http.StatusCreated || !strings.Contains(adminUpload.Body.String(), `"assetId":"asset-1"`) {
		t.Fatalf("admin upload response=%d %s", adminUpload.Code, adminUpload.Body.String())
	}

	studentRead := httptest.NewRecorder()
	handler.ServeHTTP(studentRead, authenticatedRequest(http.MethodGet, "/api/v1/content/images/asset-1", "student-token", nil))
	if studentRead.Code != http.StatusOK || studentRead.Header().Get("Content-Type") != "image/png" || studentRead.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("student image response=%d headers=%v", studentRead.Code, studentRead.Header())
	}

	unauthenticated := httptest.NewRecorder()
	handler.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/api/v1/content/images/asset-1", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated image response=%d", unauthenticated.Code)
	}
}

func TestContentImageUploadRejectsOversizedBodyBeforeService(t *testing.T) {
	service := &testLearning{}
	handler := newLearningTestHandler(service)
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(
		http.MethodPost,
		"/api/v1/admin/content/images",
		"admin-token",
		strings.NewReader(strings.Repeat("x", int(learning.MaxContentImageBytes)+1)),
	)
	request.Header.Set("Content-Type", "image/png")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusRequestEntityTooLarge || service.uploadCalls != 0 || !strings.Contains(recorder.Body.String(), `"code":"content_image_invalid"`) {
		t.Fatalf("oversized image response=%d %s calls=%d", recorder.Code, recorder.Body.String(), service.uploadCalls)
	}
}

func TestAdminLessonFlowRequiresRoleAndStrictRevisionCommands(t *testing.T) {
	service := &testLearning{working: learning.LessonDocument{
		LessonID: "lesson", VersionID: "draft", Status: learning.StatusDraft, Revision: 1, Title: "Черновик",
		Blocks: []learning.Block{{Kind: learning.BlockMarkdown, Body: "Текст"}},
	}}
	handler := newLearningTestHandler(service)

	student := httptest.NewRecorder()
	studentRequest := authenticatedRequest(http.MethodPost, "/api/v1/admin/lessons/lesson/preview", "student-token", strings.NewReader(`{"expectedRevision":1}`))
	studentRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(student, studentRequest)
	if student.Code != http.StatusForbidden || service.previewCalls != 0 {
		t.Fatalf("student preview response = %d, calls = %d", student.Code, service.previewCalls)
	}

	unknownField := httptest.NewRecorder()
	unknownRequest := authenticatedRequest(http.MethodPost, "/api/v1/admin/lessons/lesson/preview", "admin-token", strings.NewReader(`{"expectedRevision":1,"force":true}`))
	unknownRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(unknownField, unknownRequest)
	if unknownField.Code != http.StatusBadRequest || service.previewCalls != 0 {
		t.Fatalf("unknown field response = %d, calls = %d", unknownField.Code, service.previewCalls)
	}

	invalidMediaType := httptest.NewRecorder()
	invalidMediaTypeRequest := authenticatedRequest(http.MethodPost, "/api/v1/admin/lessons/lesson/preview", "admin-token", strings.NewReader(`{"expectedRevision":1}`))
	invalidMediaTypeRequest.Header.Set("Content-Type", "application/jsonx")
	handler.ServeHTTP(invalidMediaType, invalidMediaTypeRequest)
	if invalidMediaType.Code != http.StatusUnsupportedMediaType || service.previewCalls != 0 {
		t.Fatalf("invalid media type response = %d, calls = %d", invalidMediaType.Code, service.previewCalls)
	}

	preview := httptest.NewRecorder()
	previewRequest := authenticatedRequest(http.MethodPost, "/api/v1/admin/lessons/lesson/preview", "admin-token", strings.NewReader(`{"expectedRevision":1}`))
	previewRequest.Header.Set("Content-Type", "application/json; charset=utf-8")
	handler.ServeHTTP(preview, previewRequest)
	if preview.Code != http.StatusOK || service.previewCalls != 1 {
		t.Fatalf("preview response = %d %s, calls = %d", preview.Code, preview.Body.String(), service.previewCalls)
	}

	publish := httptest.NewRecorder()
	publishRequest := authenticatedRequest(http.MethodPost, "/api/v1/admin/lessons/lesson/publish", "admin-token", strings.NewReader(`{"expectedRevision":2}`))
	publishRequest.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(publish, publishRequest)
	if publish.Code != http.StatusCreated || service.publishCalls != 1 {
		t.Fatalf("publish response = %d %s, calls = %d", publish.Code, publish.Body.String(), service.publishCalls)
	}
	var response publishLessonResponse
	if err := json.NewDecoder(publish.Body).Decode(&response); err != nil {
		t.Fatalf("decode publish response: %v", err)
	}
	if response.PublishedLesson.VersionNumber != 2 || response.WorkingDraft.Status != learning.StatusDraft {
		t.Fatalf("publish response = %+v", response)
	}
}

func TestLearningErrorsUseProblemDetailsWithoutInternalLeakage(t *testing.T) {
	service := &testLearning{
		working:    learning.LessonDocument{LessonID: "lesson", Revision: 2},
		previewErr: learning.ErrConflict,
		publishErr: learning.ErrInvalidState,
	}
	handler := newLearningTestHandler(service)

	tests := []struct {
		path string
		code string
	}{
		{path: "preview", code: "lesson_revision_conflict"},
		{path: "publish", code: "lesson_state_conflict"},
	}
	for _, test := range tests {
		recorder := httptest.NewRecorder()
		request := authenticatedRequest(http.MethodPost, "/api/v1/admin/lessons/lesson/"+test.path, "admin-token", strings.NewReader(`{"expectedRevision":2}`))
		request.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusConflict || recorder.Header().Get("Content-Type") != problemContentType {
			t.Fatalf("%s response = %d %s", test.path, recorder.Code, recorder.Body.String())
		}
		var problem struct {
			Code string `json:"code"`
		}
		if err := json.NewDecoder(recorder.Body).Decode(&problem); err != nil {
			t.Fatalf("decode %s problem: %v", test.path, err)
		}
		if problem.Code != test.code {
			t.Fatalf("%s problem code = %q, want %q", test.path, problem.Code, test.code)
		}
	}
}

func TestUpdateLessonDraftRejectsRevisionOutsidePostgreSQLIntegerRange(t *testing.T) {
	service := &testLearning{working: learning.LessonDocument{LessonID: "lesson", Revision: 1}}
	handler := newLearningTestHandler(service)
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPut, "/api/v1/admin/lessons/lesson/draft", "admin-token", strings.NewReader(`{
		"expectedRevision":4294967297,
		"title":"Новый черновик",
		"summary":"",
		"blocks":[{"kind":"markdown","title":"","body":"Текст","language":"","calloutTone":""}]
	}`))
	request.Header.Set("Content-Type", "application/json")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("response = %d %s, want 400", recorder.Code, recorder.Body.String())
	}
	if service.updateCalls != 0 {
		t.Fatalf("UpdateWorkingLesson calls = %d, want 0", service.updateCalls)
	}
}

func TestUpdateLessonDraftMapsOptimisticConflict(t *testing.T) {
	service := &testLearning{
		working:   learning.LessonDocument{LessonID: "lesson", Revision: 7},
		updateErr: learning.ErrConflict,
	}
	handler := newLearningTestHandler(service)
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPut, "/api/v1/admin/lessons/lesson/draft", "admin-token", strings.NewReader(`{
		"expectedRevision":7,
		"title":"Локальная редакция",
		"summary":"",
		"blocks":[{"kind":"markdown","title":"","body":"Текст","language":"","calloutTone":""}]
	}`))
	request.Header.Set("Content-Type", "application/json")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict || recorder.Header().Get("Content-Type") != problemContentType {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}
	if service.lastRevision != 7 {
		t.Fatalf("revision = %d, want 7", service.lastRevision)
	}
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != "lesson_revision_conflict" {
		t.Fatalf("problem code = %q", problem.Code)
	}
}

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"platform/backend/internal/community"
)

type testCommunity struct {
	page       community.Page
	moderation community.ModerationPage
	created    community.CreateInput
	err        error
}

func (service *testCommunity) List(context.Context, community.Target, string, int) (community.Page, error) {
	return service.page, service.err
}
func (service *testCommunity) Create(_ context.Context, input community.CreateInput) (community.Comment, error) {
	service.created = input
	return community.Comment{ID: "comment-1", Target: input.Target, ParentID: input.ParentID, AuthorSub: input.Subject, AuthorName: "Student", Body: input.Body, CreatedAt: time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)}, service.err
}
func (service *testCommunity) Delete(context.Context, string, string) error { return service.err }
func (service *testCommunity) ListModeration(context.Context, string, int) (community.ModerationPage, error) {
	return service.moderation, service.err
}
func (service *testCommunity) SetHidden(context.Context, string, string, bool) error {
	return service.err
}
func (service *testCommunity) DeleteAny(context.Context, string, string) error { return service.err }
func (service *testCommunity) SetRestriction(context.Context, string, string, bool) error {
	return service.err
}

func communityHandler(service CommunityService) http.Handler {
	return NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: &testProfiles{}, Community: service,
		Readiness: func(context.Context) error { return nil },
	})
}

func TestCommunityRegularResponseHidesSubjectsAndModeratedBodies(t *testing.T) {
	service := &testCommunity{page: community.Page{Threads: []community.Thread{{
		Root:    community.Comment{ID: "root", Target: community.Target{Kind: community.TargetLesson, ID: "lesson"}, AuthorSub: "student-sub", AuthorName: "Student", Body: "visible", CreatedAt: time.Now()},
		Replies: []community.Comment{{ID: "reply", Target: community.Target{Kind: community.TargetLesson, ID: "lesson"}, ParentID: "root", AuthorSub: "other-sub", AuthorName: "Other", Body: "secret", Hidden: true, CreatedAt: time.Now()}},
	}}}}
	recorder := httptest.NewRecorder()
	communityHandler(service).ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/comments?targetType=lesson&targetId=lesson", "student-token", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if strings.Contains(body, "student-sub") || strings.Contains(body, "other-sub") || strings.Contains(body, "secret") {
		t.Fatalf("regular response leaks protected data: %s", body)
	}
	var response commentsPageDTO
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if !response.Comments[0].Own || response.Comments[0].Replies[0].State != "hidden" || response.Comments[0].Replies[0].Body != nil {
		t.Fatalf("response = %+v", response)
	}
}

func TestCommunityCreateIsStrictAndUsesAuthenticatedSubject(t *testing.T) {
	service := &testCommunity{}
	handler := communityHandler(service)
	valid := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPost, "/api/v1/comments", "student-token", strings.NewReader(`{"targetType":"task","targetId":"task-1","body":"Привет"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(valid, request)
	if valid.Code != http.StatusCreated || service.created.Subject != "student-sub" || service.created.Body != "Привет" {
		t.Fatalf("response = %d %s, input = %+v", valid.Code, valid.Body.String(), service.created)
	}

	invalid := httptest.NewRecorder()
	request = authenticatedRequest(http.MethodPost, "/api/v1/comments", "student-token", strings.NewReader(`{"targetType":"task","targetId":"task-1","body":"ok","authorSub":"admin-sub"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(invalid, request)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("strict status = %d, body = %s", invalid.Code, invalid.Body.String())
	}

	invalidQuery := httptest.NewRecorder()
	handler.ServeHTTP(invalidQuery, authenticatedRequest(http.MethodGet, "/api/v1/comments?targetType=lesson&targetId=lesson&unexpected=true", "student-token", nil))
	if invalidQuery.Code != http.StatusBadRequest {
		t.Fatalf("query status = %d", invalidQuery.Code)
	}
}

func TestCommunityRoleAndStableErrorMapping(t *testing.T) {
	service := &testCommunity{err: community.ErrWriteRestricted}
	handler := communityHandler(service)
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPost, "/api/v1/comments", "student-token", strings.NewReader(`{"targetType":"lesson","targetId":"lesson","body":"ok"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "comments_write_restricted") {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}

	service.err = nil
	student := httptest.NewRecorder()
	handler.ServeHTTP(student, authenticatedRequest(http.MethodGet, "/api/v1/admin/comments", "student-token", nil))
	if student.Code != http.StatusForbidden {
		t.Fatalf("student admin status = %d", student.Code)
	}

	service.err = errors.New("database unavailable")
	admin := httptest.NewRecorder()
	handler.ServeHTTP(admin, authenticatedRequest(http.MethodGet, "/api/v1/admin/comments", "admin-token", nil))
	if admin.Code != http.StatusInternalServerError || strings.Contains(admin.Body.String(), "database unavailable") {
		t.Fatalf("admin response = %d %s", admin.Code, admin.Body.String())
	}
}

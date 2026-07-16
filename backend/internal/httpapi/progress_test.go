package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"platform/backend/internal/progress"
)

type testProgress struct {
	overview        progress.Overview
	err             error
	subject         string
	lessonID        string
	lessonVersionID string
	completeCalls   int
}

func (service *testProgress) Overview(_ context.Context, subject string) (progress.Overview, error) {
	service.subject = subject
	return service.overview, service.err
}

func (service *testProgress) CompleteLesson(
	_ context.Context,
	subject string,
	lessonID string,
	lessonVersionID string,
) (progress.Overview, error) {
	service.completeCalls++
	service.subject = subject
	service.lessonID = lessonID
	service.lessonVersionID = lessonVersionID
	return service.overview, service.err
}

func newProgressTestHandler(service *testProgress) http.Handler {
	return NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Profiles: &testProfiles{}, Progress: service,
		Readiness: func(context.Context) error { return nil },
	})
}

func TestProgressOverviewUsesAuthenticatedSubjectAndStableReadModel(t *testing.T) {
	completedAt := time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC)
	service := &testProgress{overview: progress.Overview{
		CourseID: "course", CourseSlug: "go-backend", CourseTitle: "Go Backend",
		Aggregate: progress.Aggregate{Status: progress.InProgress, ProgressPercent: 50, CompletedLessons: 1, TotalLessons: 2},
		Tasks:     progress.TaskTotals{Required: 3, Completed: 2, Attempts: 4, CompletedIndependently: 1, CompletedAfterSolution: 1},
		Sections: []progress.Section{{
			ID: "section", Title: "Раздел", Aggregate: progress.Aggregate{Status: progress.InProgress, ProgressPercent: 50, CompletedLessons: 1, TotalLessons: 2},
			Modules: []progress.Module{{
				ID: "module", Title: "Модуль", Aggregate: progress.Aggregate{Status: progress.InProgress, ProgressPercent: 50, CompletedLessons: 1, TotalLessons: 2},
				Lessons: []progress.Lesson{{
					ID: "lesson", Slug: "lesson", Title: "Урок", VersionID: "lesson-v2", VersionNumber: 2,
					Status: progress.Completed, CompletedLessonVersionID: "lesson-v1", CompletedVersionNumber: 1,
					CompletedAt: completedAt, RequiredTasks: 2, CompletedTasks: 2,
				}},
			}},
		}},
		Recommended: &progress.RecommendedLesson{ID: "next", Slug: "next", Title: "Следующий"},
	}}
	handler := newProgressTestHandler(service)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/progress", "student-token", nil))

	if recorder.Code != http.StatusOK || service.subject != "student-sub" {
		t.Fatalf("response=%d %s subject=%q", recorder.Code, recorder.Body.String(), service.subject)
	}
	body := recorder.Body.String()
	for _, fragment := range []string{
		`"progressPercent":50`, `"completedLessonVersionId":"lesson-v1"`,
		`"completedAt":"2026-07-16T12:00:00Z"`, `"recommended":{"id":"next"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("response missing %q: %s", fragment, body)
		}
	}
}

func TestCompleteLessonUsesPathAndExactVersionThenReturnsOverview(t *testing.T) {
	service := &testProgress{overview: progress.Overview{
		CourseID: "course", CourseSlug: "go-backend", CourseTitle: "Go Backend",
		Aggregate: progress.Aggregate{Status: progress.Completed, ProgressPercent: 100, CompletedLessons: 1, TotalLessons: 1},
		Sections:  []progress.Section{},
	}}
	handler := newProgressTestHandler(service)
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(
		http.MethodPost,
		"/api/v1/progress/lessons/lesson-1/complete",
		"student-token",
		strings.NewReader(`{"lessonVersionId":"lesson-1-v2"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK || service.completeCalls != 1 || service.subject != "student-sub" || service.lessonID != "lesson-1" || service.lessonVersionID != "lesson-1-v2" {
		t.Fatalf("response=%d %s service=%+v", recorder.Code, recorder.Body.String(), service)
	}
	if !strings.Contains(recorder.Body.String(), `"progressPercent":100`) {
		t.Fatalf("response = %s", recorder.Body.String())
	}
}

func TestCompleteLessonRejectsUnknownAndTrailingJSONBeforeService(t *testing.T) {
	for _, body := range []string{
		`{"lessonVersionId":"lesson-v1","force":true}`,
		`{"lessonVersionId":"lesson-v1"} {}`,
	} {
		service := &testProgress{}
		handler := newProgressTestHandler(service)
		recorder := httptest.NewRecorder()
		request := authenticatedRequest(http.MethodPost, "/api/v1/progress/lessons/lesson/complete", "student-token", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusBadRequest || service.completeCalls != 0 {
			t.Fatalf("body=%q response=%d %s calls=%d", body, recorder.Code, recorder.Body.String(), service.completeCalls)
		}
	}
}

func TestProgressErrorsMapToCodedProblemsWithoutInternalLeakage(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "invalid", err: progress.ErrInvalid, wantStatus: http.StatusBadRequest, wantCode: "progress_invalid"},
		{name: "missing", err: progress.ErrLessonNotFound, wantStatus: http.StatusNotFound, wantCode: "progress_not_found"},
		{name: "version", err: progress.ErrVersionConflict, wantStatus: http.StatusConflict, wantCode: "progress_version_conflict"},
		{name: "tasks", err: progress.ErrCompletionNotReady, wantStatus: http.StatusConflict, wantCode: "lesson_completion_not_ready"},
		{name: "internal", err: errors.New("database secret"), wantStatus: http.StatusInternalServerError, wantCode: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &testProgress{err: tt.err}
			handler := newProgressTestHandler(service)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/progress", "student-token", nil))
			if recorder.Code != tt.wantStatus || (tt.wantCode != "" && !strings.Contains(recorder.Body.String(), tt.wantCode)) {
				t.Fatalf("response=%d %s", recorder.Code, recorder.Body.String())
			}
			if strings.Contains(recorder.Body.String(), "database secret") {
				t.Fatalf("response leaked internal error: %s", recorder.Body.String())
			}
		})
	}
}

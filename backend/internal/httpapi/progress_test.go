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
	timezoneOffset  int
	activeSeconds   int
	overviewCalls   int
	completeCalls   int
	recordCalls     int
}

func (service *testProgress) Overview(_ context.Context, subject string, timezoneOffset int) (progress.Overview, error) {
	service.overviewCalls++
	service.subject = subject
	service.timezoneOffset = timezoneOffset
	return service.overview, service.err
}

func (service *testProgress) CompleteLesson(
	_ context.Context,
	subject string,
	lessonID string,
	lessonVersionID string,
	timezoneOffset int,
) (progress.Overview, error) {
	service.completeCalls++
	service.subject = subject
	service.lessonID = lessonID
	service.lessonVersionID = lessonVersionID
	service.timezoneOffset = timezoneOffset
	return service.overview, service.err
}

func (service *testProgress) RecordActivity(
	_ context.Context,
	subject string,
	activeSeconds int,
	timezoneOffset int,
) (progress.Overview, error) {
	service.recordCalls++
	service.subject = subject
	service.activeSeconds = activeSeconds
	service.timezoneOffset = timezoneOffset
	return service.overview, service.err
}

func newProgressTestHandler(service *testProgress) http.Handler {
	return NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: &testProfiles{}, Progress: service,
		Readiness: func(context.Context) error { return nil },
	})
}

func TestProgressOverviewUsesAuthenticatedSubjectAndStableReadModel(t *testing.T) {
	completedAt := time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC)
	service := &testProgress{overview: progress.Overview{
		CourseID: "course", CourseSlug: "go-backend", CourseTitle: "Go Backend",
		Aggregate: progress.Aggregate{Status: progress.InProgress, ProgressPercent: 50, CompletedLessons: 1, TotalLessons: 2},
		Tasks:     progress.TaskTotals{Required: 3, Completed: 2, Attempts: 4, CompletedIndependently: 1, CompletedAfterSolution: 1},
		Activity: progress.Activity{
			TotalActiveSeconds: 3720, LastActivityAt: completedAt,
			CurrentStreakDays: 3, LongestStreakDays: 5, TodayActive: true,
			Calendar: []progress.ActivityDay{{Date: "2026-07-16", ActiveSeconds: 120}},
		},
		Achievements: []progress.Achievement{{
			Code: progress.AchievementFirstTask, Unlocked: true, Current: 1, Target: 1,
		}},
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
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/progress?timezoneOffsetMinutes=300", "student-token", nil))

	if recorder.Code != http.StatusOK || service.subject != "student-sub" || service.timezoneOffset != 300 {
		t.Fatalf("response=%d %s subject=%q", recorder.Code, recorder.Body.String(), service.subject)
	}
	body := recorder.Body.String()
	for _, fragment := range []string{
		`"progressPercent":50`, `"completedLessonVersionId":"lesson-v1"`,
		`"completedAt":"2026-07-16T12:00:00Z"`, `"recommended":{"id":"next"`,
		`"totalActiveSeconds":3720`, `"currentStreakDays":3`,
		`"calendar":[{"date":"2026-07-16","activeSeconds":120}]`,
		`"achievements":[{"code":"first_task","unlocked":true,"current":1,"target":1}]`,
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
		"/api/v1/progress/lessons/lesson-1/complete?timezoneOffsetMinutes=-300",
		"student-token",
		strings.NewReader(`{"lessonVersionId":"lesson-1-v2"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK || service.completeCalls != 1 || service.subject != "student-sub" || service.lessonID != "lesson-1" || service.lessonVersionID != "lesson-1-v2" || service.timezoneOffset != -300 {
		t.Fatalf("response=%d %s service=%+v", recorder.Code, recorder.Body.String(), service)
	}
	if !strings.Contains(recorder.Body.String(), `"progressPercent":100`) {
		t.Fatalf("response = %s", recorder.Body.String())
	}
}

func TestProgressActivityHeartbeatUsesStrictBoundedCommandAndAuthenticatedSubject(t *testing.T) {
	service := &testProgress{overview: progress.Overview{
		CourseID: "course", CourseSlug: "go-backend", CourseTitle: "Go Backend",
		Sections: []progress.Section{},
	}}
	handler := newProgressTestHandler(service)
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(
		http.MethodPost,
		"/api/v1/progress/activity/heartbeat",
		"student-token",
		strings.NewReader(`{"activeSeconds":30,"timezoneOffsetMinutes":330}`),
	)
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || service.recordCalls != 1 || service.subject != "student-sub" || service.activeSeconds != 30 || service.timezoneOffset != 330 {
		t.Fatalf("response=%d %s service=%+v", recorder.Code, recorder.Body.String(), service)
	}
}

func TestProgressActivityAndTimezoneRejectInvalidBoundaryBeforeMutation(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "malformed offset", method: http.MethodGet, path: "/api/v1/progress?timezoneOffsetMinutes=local"},
		{name: "duplicate offset", method: http.MethodGet, path: "/api/v1/progress?timezoneOffsetMinutes=0&timezoneOffsetMinutes=60"},
		{name: "offset out of range", method: http.MethodGet, path: "/api/v1/progress?timezoneOffsetMinutes=841"},
		{name: "missing active seconds", method: http.MethodPost, path: "/api/v1/progress/activity/heartbeat", body: `{"timezoneOffsetMinutes":0}`},
		{name: "missing timezone offset", method: http.MethodPost, path: "/api/v1/progress/activity/heartbeat", body: `{"activeSeconds":0}`},
		{name: "null active seconds", method: http.MethodPost, path: "/api/v1/progress/activity/heartbeat", body: `{"activeSeconds":null,"timezoneOffsetMinutes":0}`},
		{name: "active seconds out of range", method: http.MethodPost, path: "/api/v1/progress/activity/heartbeat", body: `{"activeSeconds":61,"timezoneOffsetMinutes":0}`},
		{name: "unknown heartbeat field", method: http.MethodPost, path: "/api/v1/progress/activity/heartbeat", body: `{"activeSeconds":0,"timezoneOffsetMinutes":0,"visible":true}`},
		{name: "trailing heartbeat json", method: http.MethodPost, path: "/api/v1/progress/activity/heartbeat", body: `{"activeSeconds":0,"timezoneOffsetMinutes":0} {}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &testProgress{}
			handler := newProgressTestHandler(service)
			recorder := httptest.NewRecorder()
			request := authenticatedRequest(test.method, test.path, "student-token", strings.NewReader(test.body))
			if test.body != "" {
				request.Header.Set("Content-Type", "application/json")
			}
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusBadRequest || service.overviewCalls != 0 || service.recordCalls != 0 {
				t.Fatalf("response=%d %s service=%+v", recorder.Code, recorder.Body.String(), service)
			}
		})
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

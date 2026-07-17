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

	"platform/backend/internal/practice"
)

type testPractice struct {
	result      practice.RunResult
	err         error
	task        practice.Task
	taskErr     error
	saveErr     error
	calls       int
	source      string
	stdin       string
	taskSubject string
	taskID      string
}

type testPracticeRateLimiter struct {
	allowed    bool
	retryAfter time.Duration
	calls      int
	subject    string
	ip         string
}

func (limiter *testPracticeRateLimiter) Allow(subject, ip string) (bool, time.Duration) {
	limiter.calls++
	limiter.subject = subject
	limiter.ip = ip
	return limiter.allowed, limiter.retryAfter
}

func (service *testPractice) RunSpike(_ context.Context, source, stdin string) (practice.RunResult, error) {
	service.calls++
	service.source = source
	service.stdin = stdin
	return service.result, service.err
}

func (service *testPractice) Task(_ context.Context, subject, taskID string) (practice.Task, error) {
	service.taskSubject = subject
	service.taskID = taskID
	return service.task, service.taskErr
}

func (service *testPractice) Save(context.Context, string, string, string, []practice.File) (practice.TaskState, error) {
	return practice.TaskState{}, service.saveErr
}

func (service *testPractice) RunTask(context.Context, string, string, string, []practice.File, string) (practice.Result, practice.TaskState, error) {
	return practice.Result{}, practice.TaskState{}, practice.ErrTaskNotFound
}

func (service *testPractice) TestTask(context.Context, string, string, string, []practice.File) (practice.Result, practice.TaskState, error) {
	return practice.Result{}, practice.TaskState{}, practice.ErrTaskNotFound
}

func (service *testPractice) FormatTask(context.Context, string, string, string, []practice.File) ([]practice.File, practice.TaskState, error) {
	return nil, practice.TaskState{}, practice.ErrTaskNotFound
}

func (service *testPractice) ViewSolution(context.Context, string, string, string) (practice.Solution, error) {
	return practice.Solution{}, practice.ErrTaskNotFound
}

func newPracticeTestHandler(service *testPractice) http.Handler {
	return NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: &testProfiles{}, Practice: service,
		PracticeRateLimiter: &testPracticeRateLimiter{allowed: true},
		Readiness:           func(context.Context) error { return nil },
	})
}

func TestPracticeSpikeRequiresAuthenticationAndUsesStableContract(t *testing.T) {
	service := &testPractice{result: practice.RunResult{
		Status: practice.RunAccepted, Description: "Accepted", Stdout: "hello\n", Time: "0.01",
	}}
	handler := newPracticeTestHandler(service)

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, "/api/v1/practice/spike/run", strings.NewReader(`{"source":"package main"}`)))
	if unauthorized.Code != http.StatusUnauthorized || service.calls != 0 {
		t.Fatalf("unauthorized response = %d, calls = %d", unauthorized.Code, service.calls)
	}

	recorder := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPost, "/api/v1/practice/spike/run", "student-token", strings.NewReader(`{"source":"package main\nfunc main() {}","stdin":"Alex"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != jsonContentType {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}
	var response practiceRunResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if service.calls != 1 || service.source != "package main\nfunc main() {}" || service.stdin != "Alex" || response.Status != practice.RunAccepted || response.Stdout != "hello\n" {
		t.Fatalf("service = %+v, response = %+v", service, response)
	}
}

func TestPracticeTaskContractContainsOnlyStudentVisibleState(t *testing.T) {
	service := &testPractice{task: practice.Task{
		ID: "task-1", VersionID: "task-version-2", VersionNumber: 2,
		Kind: practice.TaskGoTest, Title: "Сложите числа", Instructions: "Реализуйте Add.",
		Files: []practice.File{{Path: "main.go", Content: "package task\n"}},
		State: practice.TaskState{Status: practice.TaskInProgress, Attempts: 3, SolutionViewed: true},
	}}
	handler := newPracticeTestHandler(service)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/practice/tasks/task-1", "student-token", nil))

	if recorder.Code != http.StatusOK || service.taskSubject != "student-sub" || service.taskID != "task-1" {
		t.Fatalf("response=%d %s service=%+v", recorder.Code, recorder.Body.String(), service)
	}
	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if _, exists := response["solution"]; exists {
		t.Fatalf("ordinary task response contains solution: %s", recorder.Body.String())
	}
	if _, exists := response["hiddenChecks"]; exists {
		t.Fatalf("ordinary task response contains hidden checks: %s", recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "platform_internal_") || strings.Contains(recorder.Body.String(), "hidden assertion sentinel") {
		t.Fatalf("ordinary task response leaked internal content: %s", recorder.Body.String())
	}
}

func TestPracticeSaveMapsStaleVersionToConflict(t *testing.T) {
	service := &testPractice{saveErr: practice.ErrTaskVersionConflict}
	handler := newPracticeTestHandler(service)
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPut, "/api/v1/practice/tasks/task-1/draft", "student-token", strings.NewReader(`{"versionId":"old","files":[{"path":"main.go","content":"package main"}]}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), "practice_version_conflict") {
		t.Fatalf("response=%d %s", recorder.Code, recorder.Body.String())
	}
}

func TestPracticeSpikeRejectsUnknownFieldsBeforeCallingService(t *testing.T) {
	service := &testPractice{}
	handler := newPracticeTestHandler(service)
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPost, "/api/v1/practice/spike/run", "student-token", strings.NewReader(`{"source":"package main","languageId":60}`))
	request.Header.Set("Content-Type", "application/json")

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest || service.calls != 0 {
		t.Fatalf("response = %d %s, calls = %d", recorder.Code, recorder.Body.String(), service.calls)
	}
}

func TestPracticeSpikeMapsDomainAndDependencyErrorsWithoutLeakage(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "invalid", err: practice.ErrInvalidRun, wantStatus: http.StatusBadRequest, wantCode: "practice_run_invalid"},
		{name: "runner unavailable", err: errors.Join(practice.ErrRunnerUnavailable, errors.New("secret upstream failure")), wantStatus: http.StatusServiceUnavailable, wantCode: "runner_unavailable"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &testPractice{err: test.err}
			handler := newPracticeTestHandler(service)
			recorder := httptest.NewRecorder()
			request := authenticatedRequest(http.MethodPost, "/api/v1/practice/spike/run", "student-token", strings.NewReader(`{"source":"package main"}`))
			request.Header.Set("Content-Type", "application/json")

			handler.ServeHTTP(recorder, request)

			if recorder.Code != test.wantStatus || !strings.Contains(recorder.Body.String(), test.wantCode) || strings.Contains(recorder.Body.String(), "secret upstream failure") {
				t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestPracticeSpikeRateLimitUsesVerifiedSubjectAndDirectPeerIP(t *testing.T) {
	service := &testPractice{}
	limiter := &testPracticeRateLimiter{retryAfter: 1500 * time.Millisecond}
	handler := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: &testProfiles{}, Practice: service,
		PracticeRateLimiter: limiter,
		Readiness:           func(context.Context) error { return nil },
	})
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPost, "/api/v1/practice/spike/run", "student-token", strings.NewReader(`{"source":"package main"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Forwarded-For", "198.51.100.200")
	request.RemoteAddr = "[::ffff:203.0.113.9]:4321"

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusTooManyRequests || recorder.Header().Get("Retry-After") != "2" || !strings.Contains(recorder.Body.String(), "practice_rate_limited") {
		t.Fatalf("response = %d, headers = %v, body = %s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
	if limiter.calls != 1 || limiter.subject != "student-sub" || limiter.ip != "203.0.113.9" || service.calls != 0 {
		t.Fatalf("limiter = %+v, service calls = %d", limiter, service.calls)
	}
}

type cancellationPractice struct {
	started chan struct{}
}

func (service *cancellationPractice) Task(context.Context, string, string) (practice.Task, error) {
	return practice.Task{}, practice.ErrTaskNotFound
}

func (service *cancellationPractice) Save(context.Context, string, string, string, []practice.File) (practice.TaskState, error) {
	return practice.TaskState{}, practice.ErrTaskNotFound
}

func (service *cancellationPractice) RunTask(context.Context, string, string, string, []practice.File, string) (practice.Result, practice.TaskState, error) {
	return practice.Result{}, practice.TaskState{}, practice.ErrTaskNotFound
}

func (service *cancellationPractice) TestTask(context.Context, string, string, string, []practice.File) (practice.Result, practice.TaskState, error) {
	return practice.Result{}, practice.TaskState{}, practice.ErrTaskNotFound
}

func (service *cancellationPractice) FormatTask(context.Context, string, string, string, []practice.File) ([]practice.File, practice.TaskState, error) {
	return nil, practice.TaskState{}, practice.ErrTaskNotFound
}

func (service *cancellationPractice) ViewSolution(context.Context, string, string, string) (practice.Solution, error) {
	return practice.Solution{}, practice.ErrTaskNotFound
}

func (service *cancellationPractice) RunSpike(ctx context.Context, _, _ string) (practice.RunResult, error) {
	close(service.started)
	<-ctx.Done()
	return practice.RunResult{}, errors.Join(practice.ErrRunnerUnavailable, ctx.Err())
}

func TestPracticeSpikePropagatesRequestCancellation(t *testing.T) {
	service := &cancellationPractice{started: make(chan struct{})}
	handler := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: &testProfiles{}, Practice: service,
		PracticeRateLimiter: &testPracticeRateLimiter{allowed: true},
		Readiness:           func(context.Context) error { return nil },
	})
	ctx, cancel := context.WithCancel(t.Context())
	request := authenticatedRequest(http.MethodPost, "/api/v1/practice/spike/run", "student-token", strings.NewReader(`{"source":"package main"}`)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(recorder, request)
		close(done)
	}()

	<-service.started
	cancel()
	<-done

	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), "runner_unavailable") {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}
}

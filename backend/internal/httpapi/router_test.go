package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"platform/backend/internal/auth"
	"platform/backend/internal/profile"
)

type testVerifier struct{}

func (testVerifier) Verify(_ context.Context, token string) (auth.Identity, error) {
	switch token {
	case "student-token":
		return auth.Identity{Subject: "student-sub", PreferredUsername: "student", Roles: []string{auth.RoleStudent}}, nil
	case "admin-token":
		return auth.Identity{Subject: "admin-sub", PreferredUsername: "admin", Roles: []string{auth.RoleAdmin}}, nil
	default:
		return auth.Identity{}, errors.New("invalid token")
	}
}

type testUsers struct {
	subjects []string
	err      error
}

func (users *testUsers) Ensure(_ context.Context, subject string) error {
	users.subjects = append(users.subjects, subject)
	return users.err
}

type testProfiles struct {
	value  profile.Profile
	avatar []byte
	getErr error
}

func (service *testProfiles) Get(_ context.Context, identity auth.Identity) (profile.Profile, error) {
	if service.getErr != nil {
		return profile.Profile{}, service.getErr
	}
	if service.value.Subject == "" {
		service.value = profile.Profile{Subject: identity.Subject, DisplayName: identity.PreferredUsername}
	}
	return service.value, nil
}
func (service *testProfiles) Update(_ context.Context, identity auth.Identity, name string, auto bool) (profile.Profile, error) {
	service.value = profile.Profile{Subject: identity.Subject, DisplayName: strings.TrimSpace(name), AutoExpandCSharp: auto}
	return service.value, nil
}
func (service *testProfiles) PutAvatar(_ context.Context, identity auth.Identity, contentType string, data []byte) (profile.Profile, error) {
	service.avatar = append([]byte(nil), data...)
	service.value.Subject = identity.Subject
	service.value.AvatarObjectKey = "avatar"
	service.value.AvatarContentType = contentType
	return service.value, nil
}
func (service *testProfiles) OpenAvatar(_ context.Context, _ auth.Identity) (io.ReadCloser, string, error) {
	if len(service.avatar) == 0 {
		return nil, "", profile.ErrAvatarNotFound
	}
	return io.NopCloser(bytes.NewReader(service.avatar)), "image/png", nil
}
func (service *testProfiles) DeleteAvatar(_ context.Context, _ auth.Identity) (profile.Profile, error) {
	service.avatar = nil
	service.value.AvatarObjectKey = ""
	service.value.AvatarContentType = ""
	return service.value, nil
}

func newTestHandler(profiles *testProfiles) http.Handler {
	return NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: profiles, Readiness: func(context.Context) error { return nil },
	})
}

func authenticatedRequest(method, path, token string, body io.Reader) *http.Request {
	request := httptest.NewRequest(method, path, body)
	request.Header.Set("Authorization", "Bearer "+token)
	return request
}

func TestHealthEndpoints(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(&testProfiles{})

	for _, tt := range []struct{ path, want string }{
		{path: "/health/live", want: "live"},
		{path: "/health/ready", want: "ready"},
	} {
		t.Run(tt.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), tt.want) {
				t.Fatalf("response = %d %q", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestReadinessFailsClosed(t *testing.T) {
	handler := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: &testProfiles{}, Readiness: func(context.Context) error { return errors.New("down") },
	})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestProductAPIRequiresValidBearerToken(t *testing.T) {
	handler := newTestHandler(&testProfiles{})
	for _, token := range []string{"", "bad-token"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/api/v1/profile", nil)
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized || recorder.Header().Get("WWW-Authenticate") == "" {
			t.Fatalf("token %q response = %d", token, recorder.Code)
		}
	}
}

func TestAuthenticatedRequestEnsuresPlatformUser(t *testing.T) {
	users := &testUsers{}
	handler := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: users, Profiles: &testProfiles{},
		Readiness: func(context.Context) error { return nil },
	})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/profile", "student-token", nil))

	if recorder.Code != http.StatusOK || len(users.subjects) != 1 || users.subjects[0] != "student-sub" {
		t.Fatalf("status = %d, ensured subjects = %v", recorder.Code, users.subjects)
	}
}

func TestUserProvisioningFailureStopsAuthenticatedRequest(t *testing.T) {
	profiles := &testProfiles{}
	handler := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{err: errors.New("database unavailable")}, Profiles: profiles,
		Readiness: func(context.Context) error { return nil },
	})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/profile", "student-token", nil))

	if recorder.Code != http.StatusInternalServerError || profiles.value.Subject != "" {
		t.Fatalf("status = %d, profile = %+v", recorder.Code, profiles.value)
	}
}

func TestProfileContract(t *testing.T) {
	handler := newTestHandler(&testProfiles{})
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodPut, "/api/v1/profile", "student-token", strings.NewReader(`{"displayName":"Алексей","autoExpandCSharp":true}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response profileResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if response.DisplayName != "Алексей" || !response.AutoExpandCSharp || response.Subject != "student-sub" {
		t.Fatalf("response = %+v", response)
	}
}

func TestAdminRequiresAdminRole(t *testing.T) {
	handler := newTestHandler(&testProfiles{})

	student := httptest.NewRecorder()
	handler.ServeHTTP(student, authenticatedRequest(http.MethodGet, "/api/v1/admin/session", "student-token", nil))
	if student.Code != http.StatusForbidden {
		t.Fatalf("student status = %d", student.Code)
	}

	admin := httptest.NewRecorder()
	handler.ServeHTTP(admin, authenticatedRequest(http.MethodGet, "/api/v1/admin/session", "admin-token", nil))
	if admin.Code != http.StatusOK {
		t.Fatalf("admin status = %d", admin.Code)
	}
}

func TestUnknownRouteUsesProblemDetailsAfterAuthentication(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestHandler(&testProfiles{}).ServeHTTP(recorder, authenticatedRequest(http.MethodGet, "/api/v1/not-ready", "student-token", nil))

	if recorder.Code != http.StatusNotFound || recorder.Header().Get("Content-Type") != problemContentType {
		t.Fatalf("response = %d %q", recorder.Code, recorder.Header().Get("Content-Type"))
	}
}

func TestRequestIDIsPreserved(t *testing.T) {
	const requestID = "test-request-id"
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	request.Header.Set(requestIDHeader, requestID)
	newTestHandler(&testProfiles{}).ServeHTTP(recorder, request)
	if got := recorder.Header().Get(requestIDHeader); got != requestID {
		t.Fatalf("request id = %q", got)
	}
}

func TestInternalFailureIsLoggedOnceWithRequestOutcome(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	handler := NewHandler(logger, Dependencies{
		Verifier: testVerifier{}, Users: &testUsers{}, Profiles: &testProfiles{getErr: errors.New("database unavailable")},
		Readiness: func(context.Context) error { return nil },
	})
	recorder := httptest.NewRecorder()
	request := authenticatedRequest(http.MethodGet, "/api/v1/profile", "student-token", nil)
	request.Header.Set(requestIDHeader, "request-500")
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", recorder.Code)
	}
	logLine := output.String()
	for _, expected := range []string{
		`"level":"ERROR"`,
		`"request_id":"request-500"`,
		`"route":"GET /api/v1/profile"`,
		`"status":500`,
		`"response_bytes":`,
		`"cause":"database unavailable"`,
	} {
		if !strings.Contains(logLine, expected) {
			t.Fatalf("log = %q, missing %q", logLine, expected)
		}
	}
	if strings.Count(logLine, "http request") != 1 {
		t.Fatalf("log = %q, want one request record", logLine)
	}
}

// Package httpapi owns transport decoding, authentication middleware, and Problem Details mapping.
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"platform/backend/internal/auth"
	"platform/backend/internal/profile"
)

const (
	requestIDHeader    = "X-Request-ID"
	jsonContentType    = "application/json; charset=utf-8"
	problemContentType = "application/problem+json; charset=utf-8"
)

type ProfileService interface {
	Get(context.Context, auth.Identity) (profile.Profile, error)
	Update(context.Context, auth.Identity, string, bool) (profile.Profile, error)
	PutAvatar(context.Context, auth.Identity, string, []byte) (profile.Profile, error)
	OpenAvatar(context.Context, auth.Identity) (body io.ReadCloser, contentType string, err error)
	DeleteAvatar(context.Context, auth.Identity) (profile.Profile, error)
}

type Dependencies struct {
	Verifier  auth.Verifier
	Profiles  ProfileService
	Readiness func(context.Context) error
}

type healthResponse struct {
	Status string `json:"status"`
}

type problemDetails struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// NewHandler builds the public health boundary and the authenticated product API.
func NewHandler(logger *slog.Logger, dependencies Dependencies) http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/v1/profile", getProfile(dependencies.Profiles))
	api.HandleFunc("PUT /api/v1/profile", updateProfile(dependencies.Profiles))
	api.HandleFunc("GET /api/v1/profile/avatar", getAvatar(dependencies.Profiles))
	api.HandleFunc("PUT /api/v1/profile/avatar", putAvatar(dependencies.Profiles))
	api.HandleFunc("DELETE /api/v1/profile/avatar", deleteAvatar(dependencies.Profiles))
	api.Handle("GET /api/v1/admin/session", requireRole(auth.RoleAdmin, http.HandlerFunc(adminSession)))
	api.HandleFunc("/", notFound)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", health("live"))
	mux.HandleFunc("GET /health/ready", ready(dependencies.Readiness))
	mux.Handle("/api/", authenticate(dependencies.Verifier, api))
	mux.HandleFunc("/", notFound)

	return recoverer(logger, accessLog(logger, requestID(mux)))
}

func health(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, healthResponse{Status: kind})
	}
}

func ready(check func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if check == nil || check(request.Context()) != nil {
			writeProblem(w, http.StatusServiceUnavailable, "Service Unavailable", "Dependencies are not ready.")
			return
		}
		writeJSON(w, http.StatusOK, healthResponse{Status: "ready"})
	}
}

func notFound(w http.ResponseWriter, _ *http.Request) {
	writeProblem(w, http.StatusNotFound, "Not Found", "The requested resource does not exist.")
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", jsonContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeProblem(w http.ResponseWriter, status int, title, detail string) {
	w.Header().Set("Content-Type", problemContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problemDetails{
		Type: "about:blank", Title: title, Status: status, Detail: detail,
	})
}

type identityContextKey struct{}

func authenticate(verifier auth.Verifier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		header := request.Header.Get("Authorization")
		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || verifier == nil {
			unauthorized(w)
			return
		}
		identity, err := verifier.Verify(request.Context(), parts[1])
		if err != nil {
			unauthorized(w)
			return
		}
		if !identity.HasRole(auth.RoleStudent) && !identity.HasRole(auth.RoleAdmin) {
			writeProblem(w, http.StatusForbidden, "Forbidden", "Platform role is required.")
			return
		}
		ctx := context.WithValue(request.Context(), identityContextKey{}, identity)
		next.ServeHTTP(w, request.WithContext(ctx))
	})
}

func requireRole(role string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if !identityFrom(request.Context()).HasRole(role) {
			writeProblem(w, http.StatusForbidden, "Forbidden", "Required role is missing.")
			return
		}
		next.ServeHTTP(w, request)
	})
}

func identityFrom(ctx context.Context) auth.Identity {
	identity, _ := ctx.Value(identityContextKey{}).(auth.Identity)
	return identity
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="platform"`)
	writeProblem(w, http.StatusUnauthorized, "Unauthorized", "A valid access token is required.")
}

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		id := request.Header.Get(requestIDHeader)
		if id == "" {
			var random [12]byte
			if _, err := rand.Read(random[:]); err == nil {
				id = hex.EncodeToString(random[:])
			} else {
				id = "unavailable"
			}
		}
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, request)
	})
}

func accessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, request)
		logger.InfoContext(request.Context(), "http request",
			"method", request.Method,
			"path", request.URL.Path,
			"duration_ms", time.Since(started).Milliseconds(),
			"request_id", w.Header().Get(requestIDHeader),
		)
	})
}

func recoverer(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.ErrorContext(request.Context(), "panic recovered",
					"panic", recovered,
					"stack", string(debug.Stack()),
					"request_id", w.Header().Get(requestIDHeader),
				)
				writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "")
			}
		}()
		next.ServeHTTP(w, request)
	})
}

func mapError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, profile.ErrInvalidDisplayName), errors.Is(err, profile.ErrInvalidAvatar):
		writeProblem(w, http.StatusBadRequest, "Invalid Request", err.Error())
	case errors.Is(err, profile.ErrAvatarNotFound), errors.Is(err, profile.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "Not Found", err.Error())
	default:
		writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "")
	}
}

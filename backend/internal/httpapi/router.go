// Package httpapi owns transport decoding, authentication middleware, and Problem Details mapping.
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"platform/backend/internal/auth"
	"platform/backend/internal/community"
	"platform/backend/internal/learning"
	"platform/backend/internal/practice"
	"platform/backend/internal/profile"
	"platform/backend/internal/progress"
	"platform/backend/internal/projectlib"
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

type UserProvisioner interface {
	Ensure(context.Context, string) error
}

type LearningService interface {
	PublishedCourse(context.Context) (learning.Course, error)
	AdminCourse(context.Context) (learning.Course, error)
	PublishedLesson(context.Context, string) (learning.LessonDocument, error)
	WorkingLesson(context.Context, string) (learning.LessonDocument, error)
	UpdateWorkingLesson(context.Context, string, int32, string, string, []learning.Block) (learning.LessonDocument, error)
	Preview(context.Context, string, int32) (learning.LessonDocument, error)
	Publish(context.Context, string, int32) (learning.LessonDocument, learning.LessonDocument, error)
	UpdateCourseTree(context.Context, int32, learning.Course) (learning.Course, error)
	PreviewMarkdown(string) (string, error)
	UploadContentImage(context.Context, string, []byte) (learning.ContentAsset, error)
	OpenContentImage(context.Context, string) (io.ReadCloser, string, error)
}

type PracticeService interface {
	Task(context.Context, string, string) (practice.Task, error)
	Save(context.Context, string, string, string, []practice.File) (practice.TaskState, error)
	RunTask(context.Context, string, string, string, []practice.File, string) (practice.Result, practice.TaskState, error)
	TestTask(context.Context, string, string, string, []practice.File) (practice.Result, practice.TaskState, error)
	FormatTask(context.Context, string, string, string, []practice.File) ([]practice.File, practice.TaskState, error)
	ViewSolution(context.Context, string, string, string) (practice.Solution, error)
	RunSpike(context.Context, string, string) (practice.RunResult, error)
}

type ProgressService interface {
	Overview(context.Context, string, int) (progress.Overview, error)
	CompleteLesson(context.Context, string, string, string, int) (progress.Overview, error)
	RecordActivity(context.Context, string, int, int) (progress.Overview, error)
}

type CommunityService interface {
	List(context.Context, community.Target, string, int) (community.Page, error)
	Create(context.Context, community.CreateInput) (community.Comment, error)
	Delete(context.Context, string, string) error
	ListModeration(context.Context, string, int) (community.ModerationPage, error)
	SetHidden(context.Context, string, string, bool) error
	DeleteAny(context.Context, string, string) error
	SetRestriction(context.Context, string, string, bool) error
}

type ProjectLibraryService interface {
	Catalog(context.Context, projectlib.CatalogFilter, string, int) (projectlib.Page, error)
	Project(context.Context, string, string) (projectlib.Detail, error)
	File(context.Context, string, string, string) (projectlib.ViewedFile, error)
	ImportGitHub(context.Context, projectlib.Metadata, string) (projectlib.Detail, error)
	ImportZIP(context.Context, projectlib.Metadata, []byte) (projectlib.Detail, error)
	Refresh(context.Context, string) (projectlib.Detail, error)
	CreateAnnotation(context.Context, projectlib.AnnotationInput) (projectlib.Annotation, error)
	DeleteAnnotation(context.Context, string, string) error
}

type Dependencies struct {
	Verifier            auth.Verifier
	Users               UserProvisioner
	Profiles            ProfileService
	Learning            LearningService
	Practice            PracticeService
	Progress            ProgressService
	Community           CommunityService
	Projects            ProjectLibraryService
	PracticeRateLimiter PracticeRateLimiter
	Readiness           func(context.Context) error
}

type healthResponse struct {
	Status string `json:"status"`
}

type problemDetails struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
	Code   string `json:"code,omitempty"`
}

// NewHandler builds the public health boundary and the authenticated product API.
func NewHandler(logger *slog.Logger, dependencies Dependencies) http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/v1/profile", getProfile(dependencies.Profiles))
	api.HandleFunc("PUT /api/v1/profile", updateProfile(dependencies.Profiles))
	api.HandleFunc("GET /api/v1/profile/avatar", getAvatar(dependencies.Profiles))
	api.HandleFunc("PUT /api/v1/profile/avatar", putAvatar(dependencies.Profiles))
	api.HandleFunc("DELETE /api/v1/profile/avatar", deleteAvatar(dependencies.Profiles))
	api.HandleFunc("GET /api/v1/course", getPublishedCourse(dependencies.Learning))
	api.HandleFunc("GET /api/v1/lessons/{lessonSlug}", getPublishedLesson(dependencies.Learning))
	api.HandleFunc("GET /api/v1/content/images/{assetId}", getContentImage(dependencies.Learning))
	api.HandleFunc("GET /api/v1/practice/tasks/{taskId}", getPracticeTask(dependencies.Practice))
	api.HandleFunc("PUT /api/v1/practice/tasks/{taskId}/draft", savePracticeDraft(dependencies.Practice))
	api.Handle("POST /api/v1/practice/tasks/{taskId}/run", limitPracticeRuns(dependencies.PracticeRateLimiter, runPracticeTask(dependencies.Practice)))
	api.Handle("POST /api/v1/practice/tasks/{taskId}/test", limitPracticeRuns(dependencies.PracticeRateLimiter, testPracticeTask(dependencies.Practice)))
	api.Handle("POST /api/v1/practice/tasks/{taskId}/format", limitPracticeRuns(dependencies.PracticeRateLimiter, formatPracticeTask(dependencies.Practice)))
	api.HandleFunc("POST /api/v1/practice/tasks/{taskId}/solution", viewPracticeSolution(dependencies.Practice))
	api.Handle("POST /api/v1/practice/spike/run", limitPracticeRuns(dependencies.PracticeRateLimiter, runPracticeSpike(dependencies.Practice)))
	api.HandleFunc("GET /api/v1/progress", getProgress(dependencies.Progress))
	api.HandleFunc("POST /api/v1/progress/lessons/{lessonId}/complete", completeLesson(dependencies.Progress))
	api.HandleFunc("POST /api/v1/progress/activity/heartbeat", recordProgressActivity(dependencies.Progress))
	api.HandleFunc("GET /api/v1/comments", listComments(dependencies.Community))
	api.HandleFunc("POST /api/v1/comments", createComment(dependencies.Community))
	api.HandleFunc("DELETE /api/v1/comments/{commentId}", deleteComment(dependencies.Community))
	api.HandleFunc("GET /api/v1/projects", listProjects(dependencies.Projects))
	api.HandleFunc("GET /api/v1/projects/{projectId}", getProject(dependencies.Projects, false))
	api.HandleFunc("GET /api/v1/projects/{projectId}/snapshots/{snapshotId}", getProject(dependencies.Projects, true))
	api.HandleFunc("GET /api/v1/projects/{projectId}/snapshots/{snapshotId}/file", getProjectFile(dependencies.Projects))
	api.Handle("GET /api/v1/admin/session", requireRole(auth.RoleAdmin, http.HandlerFunc(adminSession)))
	api.Handle("GET /api/v1/admin/course", requireRole(auth.RoleAdmin, getAdminCourse(dependencies.Learning)))
	api.Handle("PUT /api/v1/admin/course/tree", requireRole(auth.RoleAdmin, updateCourseTree(dependencies.Learning)))
	api.Handle("POST /api/v1/admin/content/markdown/preview", requireRole(auth.RoleAdmin, previewMarkdown(dependencies.Learning)))
	api.Handle("POST /api/v1/admin/content/images", requireRole(auth.RoleAdmin, uploadContentImage(dependencies.Learning)))
	api.Handle("GET /api/v1/admin/lessons/{lessonId}/draft", requireRole(auth.RoleAdmin, getLessonDraft(dependencies.Learning)))
	api.Handle("PUT /api/v1/admin/lessons/{lessonId}/draft", requireRole(auth.RoleAdmin, updateLessonDraft(dependencies.Learning)))
	api.Handle("POST /api/v1/admin/lessons/{lessonId}/preview", requireRole(auth.RoleAdmin, previewLesson(dependencies.Learning)))
	api.Handle("POST /api/v1/admin/lessons/{lessonId}/publish", requireRole(auth.RoleAdmin, publishLesson(dependencies.Learning)))
	api.Handle("GET /api/v1/admin/comments", requireRole(auth.RoleAdmin, listModerationComments(dependencies.Community)))
	api.Handle("PUT /api/v1/admin/comments/{commentId}/visibility", requireRole(auth.RoleAdmin, setCommentVisibility(dependencies.Community)))
	api.Handle("DELETE /api/v1/admin/comments/{commentId}", requireRole(auth.RoleAdmin, deleteAnyComment(dependencies.Community)))
	api.Handle("PUT /api/v1/admin/comment-restrictions", requireRole(auth.RoleAdmin, setCommentRestriction(dependencies.Community)))
	api.Handle("POST /api/v1/admin/projects/import/github", requireRole(auth.RoleAdmin, importGitHubProject(dependencies.Projects)))
	api.Handle("POST /api/v1/admin/projects/import/zip", requireRole(auth.RoleAdmin, importZIPProject(dependencies.Projects)))
	api.Handle("POST /api/v1/admin/projects/{projectId}/refresh", requireRole(auth.RoleAdmin, refreshProject(dependencies.Projects)))
	api.Handle("POST /api/v1/admin/projects/{projectId}/annotations", requireRole(auth.RoleAdmin, createProjectAnnotation(dependencies.Projects)))
	api.Handle("DELETE /api/v1/admin/projects/{projectId}/annotations/{annotationId}", requireRole(auth.RoleAdmin, deleteProjectAnnotation(dependencies.Projects)))
	api.HandleFunc("/", notFound)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", health("live"))
	mux.HandleFunc("GET /health/ready", ready(dependencies.Readiness))
	mux.Handle("/api/", authenticate(dependencies.Verifier, dependencies.Users, captureRoute(api)))
	mux.HandleFunc("/", notFound)

	return requestBoundary(logger, mux)
}

func health(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, healthResponse{Status: kind})
	}
}

func ready(check func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if check == nil {
			err := errors.New("readiness check is not configured")
			recordRequestFailure(request.Context(), err)
			writeProblem(w, http.StatusServiceUnavailable, "Service Unavailable", "Dependencies are not ready.")
			return
		}
		if err := check(request.Context()); err != nil {
			recordRequestFailure(request.Context(), err)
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
	writeCodedProblem(w, status, title, detail, "")
}

func writeCodedProblem(w http.ResponseWriter, status int, title, detail, code string) {
	w.Header().Set("Content-Type", problemContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problemDetails{
		Type: "about:blank", Title: title, Status: status, Detail: detail, Code: code,
	})
}

type identityContextKey struct{}

func authenticate(verifier auth.Verifier, users UserProvisioner, next http.Handler) http.Handler {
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
		if users == nil {
			err := errors.New("user provisioner is not configured")
			recordRequestFailure(request.Context(), err)
			writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "The request could not be completed.")
			return
		}
		if err := users.Ensure(request.Context(), identity.Subject); err != nil {
			recordRequestFailure(request.Context(), err)
			writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "The request could not be completed.")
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

type requestMetadataKey struct{}

type requestMetadata struct {
	id    string
	route string
	cause error
	stack string
}

// RequestID returns the correlation identifier assigned at the HTTP boundary.
func RequestID(ctx context.Context) string {
	metadata, _ := ctx.Value(requestMetadataKey{}).(*requestMetadata)
	if metadata == nil {
		return ""
	}
	return metadata.id
}

func recordRequestFailure(ctx context.Context, err error) {
	metadata, _ := ctx.Value(requestMetadataKey{}).(*requestMetadata)
	if metadata != nil && metadata.cause == nil {
		metadata.cause = err
	}
}

func captureRoute(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		defer func() {
			metadata, _ := request.Context().Value(requestMetadataKey{}).(*requestMetadata)
			if metadata != nil && request.Pattern != "" {
				metadata.route = request.Pattern
			}
		}()
		next.ServeHTTP(w, request)
	})
}

type responseCapture struct {
	http.ResponseWriter
	status      int
	bytes       int
	wroteHeader bool
}

func (capture *responseCapture) WriteHeader(status int) {
	if capture.wroteHeader {
		return
	}
	capture.status = status
	capture.wroteHeader = true
	capture.ResponseWriter.WriteHeader(status)
}

func (capture *responseCapture) Write(data []byte) (int, error) {
	if !capture.wroteHeader {
		capture.WriteHeader(http.StatusOK)
	}
	written, err := capture.ResponseWriter.Write(data)
	capture.bytes += written
	return written, err
}

func (capture *responseCapture) Unwrap() http.ResponseWriter {
	return capture.ResponseWriter
}

func requestBoundary(logger *slog.Logger, next http.Handler) http.Handler {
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
		metadata := &requestMetadata{id: id}
		request = request.WithContext(context.WithValue(request.Context(), requestMetadataKey{}, metadata))
		capture := &responseCapture{ResponseWriter: w, status: http.StatusOK}
		capture.Header().Set(requestIDHeader, id)
		started := time.Now()

		defer func() {
			if recovered := recover(); recovered != nil {
				metadata.cause = fmt.Errorf("panic: %v", recovered)
				metadata.stack = string(debug.Stack())
				if !capture.wroteHeader {
					writeProblem(capture, http.StatusInternalServerError, "Internal Server Error", "")
				}
			}

			if capture.status >= http.StatusInternalServerError && metadata.cause == nil {
				metadata.cause = errors.New("server response has no recorded cause")
			}
			route := metadata.route
			if route == "" {
				route = request.Pattern
			}
			if route == "" {
				route = "unmatched"
			}
			attributes := []slog.Attr{
				slog.String("request_id", metadata.id),
				slog.String("method", request.Method),
				slog.String("route", route),
				slog.Int("status", capture.status),
				slog.Int("response_bytes", capture.bytes),
				slog.Int64("duration_ms", time.Since(started).Milliseconds()),
			}
			level := slog.LevelInfo
			if metadata.cause != nil {
				level = slog.LevelError
				attributes = append(attributes, slog.Any("cause", metadata.cause))
				if metadata.stack != "" {
					attributes = append(attributes, slog.String("stack", metadata.stack))
				}
			}
			logger.LogAttrs(request.Context(), level, "http request", attributes...)
		}()
		next.ServeHTTP(capture, request)
	})
}

func mapError(w http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, profile.ErrInvalidDisplayName), errors.Is(err, profile.ErrInvalidAvatar):
		writeProblem(w, http.StatusBadRequest, "Invalid Request", err.Error())
	case errors.Is(err, profile.ErrAvatarNotFound), errors.Is(err, profile.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "Not Found", err.Error())
	case errors.Is(err, learning.ErrInvalidDraft):
		writeCodedProblem(w, http.StatusBadRequest, "Invalid Lesson Draft", err.Error(), "lesson_draft_invalid")
	case errors.Is(err, learning.ErrConflict):
		writeCodedProblem(w, http.StatusConflict, "Content Conflict", err.Error(), "lesson_revision_conflict")
	case errors.Is(err, learning.ErrInvalidState):
		writeCodedProblem(w, http.StatusConflict, "Content Conflict", err.Error(), "lesson_state_conflict")
	case errors.Is(err, learning.ErrNotFound):
		writeCodedProblem(w, http.StatusNotFound, "Not Found", err.Error(), "lesson_not_found")
	case errors.Is(err, learning.ErrInvalidTree):
		writeCodedProblem(w, http.StatusBadRequest, "Invalid Course Tree", err.Error(), "course_tree_invalid")
	case errors.Is(err, learning.ErrTreeConflict):
		writeCodedProblem(w, http.StatusConflict, "Content Conflict", err.Error(), "course_revision_conflict")
	case errors.Is(err, learning.ErrInvalidImage):
		writeCodedProblem(w, http.StatusBadRequest, "Invalid Content Image", err.Error(), "content_image_invalid")
	case errors.Is(err, learning.ErrImageNotFound):
		writeCodedProblem(w, http.StatusNotFound, "Not Found", err.Error(), "content_image_not_found")
	case errors.Is(err, learning.ErrInvalidMarkdown):
		writeCodedProblem(w, http.StatusBadRequest, "Invalid Markdown", err.Error(), "markdown_invalid")
	case errors.Is(err, practice.ErrInvalidRun):
		writeCodedProblem(w, http.StatusBadRequest, "Invalid Program", "The program does not satisfy the stdout spike limits.", "practice_run_invalid")
	case errors.Is(err, practice.ErrInvalidTask), errors.Is(err, practice.ErrInvalidFiles):
		writeCodedProblem(w, http.StatusBadRequest, "Invalid Practice", "The practice request does not match the published task.", "practice_invalid")
	case errors.Is(err, practice.ErrTaskVersionConflict):
		writeCodedProblem(w, http.StatusConflict, "Practice Changed", "The task has a newer published version. Reload it before continuing.", "practice_version_conflict")
	case errors.Is(err, practice.ErrTaskNotFound):
		writeCodedProblem(w, http.StatusNotFound, "Not Found", "The practice task does not exist.", "practice_not_found")
	case errors.Is(err, practice.ErrRunnerUnavailable):
		recordRequestFailure(request.Context(), err)
		writeCodedProblem(w, http.StatusServiceUnavailable, "Runner Unavailable", "Code execution is temporarily unavailable.", "runner_unavailable")
	case errors.Is(err, progress.ErrInvalid):
		writeCodedProblem(w, http.StatusBadRequest, "Invalid Progress Request", "The progress request is invalid.", "progress_invalid")
	case errors.Is(err, progress.ErrLessonNotFound):
		writeCodedProblem(w, http.StatusNotFound, "Not Found", "The published lesson does not exist.", "progress_not_found")
	case errors.Is(err, progress.ErrVersionConflict):
		writeCodedProblem(w, http.StatusConflict, "Lesson Changed", "The lesson has a newer published version. Reload it before completing.", "progress_version_conflict")
	case errors.Is(err, progress.ErrCompletionNotReady):
		writeCodedProblem(w, http.StatusConflict, "Lesson Is Not Complete", "Complete every required task before completing the lesson.", "lesson_completion_not_ready")
	case errors.Is(err, community.ErrInvalid):
		writeCodedProblem(w, http.StatusBadRequest, "Invalid Comment Request", "The comment request is invalid.", "comment_invalid")
	case errors.Is(err, community.ErrNotFound):
		writeCodedProblem(w, http.StatusNotFound, "Not Found", "The comment or target does not exist.", "comment_not_found")
	case errors.Is(err, community.ErrForbidden):
		writeCodedProblem(w, http.StatusForbidden, "Forbidden", "The comment belongs to another user.", "comment_forbidden")
	case errors.Is(err, community.ErrWriteRestricted):
		writeCodedProblem(w, http.StatusForbidden, "Comments Restricted", "Comment creation is restricted for this account.", "comments_write_restricted")
	case errors.Is(err, community.ErrReplyUnavailable):
		writeCodedProblem(w, http.StatusConflict, "Reply Unavailable", "The comment no longer accepts this action.", "comment_reply_unavailable")
	case errors.Is(err, projectlib.ErrInvalid):
		writeCodedProblem(w, http.StatusBadRequest, "Invalid Project Request", "The project library request is invalid.", "project_invalid")
	case errors.Is(err, projectlib.ErrArchiveRejected):
		writeCodedProblem(w, http.StatusUnprocessableEntity, "Project Archive Rejected", "The archive violates the project import policy.", "project_archive_rejected")
	case errors.Is(err, projectlib.ErrNotFound):
		writeCodedProblem(w, http.StatusNotFound, "Not Found", "The project, snapshot, file, or annotation does not exist.", "project_not_found")
	case errors.Is(err, projectlib.ErrConflict):
		writeCodedProblem(w, http.StatusConflict, "Project Conflict", "The project cannot perform this operation in its current state.", "project_conflict")
	case errors.Is(err, projectlib.ErrFileNotViewable):
		writeCodedProblem(w, http.StatusUnprocessableEntity, "File Not Viewable", "This snapshot file is binary or too large for text viewing.", "project_file_not_viewable")
	case errors.Is(err, projectlib.ErrSourceFailure):
		recordRequestFailure(request.Context(), err)
		writeCodedProblem(w, http.StatusBadGateway, "Project Source Unavailable", "The project source or stored snapshot is unavailable.", "project_source_unavailable")
	default:
		recordRequestFailure(request.Context(), err)
		writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "")
	}
}

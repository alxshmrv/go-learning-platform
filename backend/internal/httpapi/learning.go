package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"platform/backend/internal/learning"
)

// JSON escaping can be several times larger than the validated decoded content.
const maxLessonDraftBodyBytes = 8 << 20

type courseResponse struct {
	ID       string            `json:"id"`
	Slug     string            `json:"slug"`
	Title    string            `json:"title"`
	Sections []sectionResponse `json:"sections"`
}

type sectionResponse struct {
	ID       string           `json:"id"`
	Title    string           `json:"title"`
	Position int              `json:"position"`
	Modules  []moduleResponse `json:"modules"`
}

type moduleResponse struct {
	ID       string                  `json:"id"`
	Title    string                  `json:"title"`
	Position int                     `json:"position"`
	Lessons  []lessonSummaryResponse `json:"lessons"`
}

type lessonSummaryResponse struct {
	ID                     string                 `json:"id"`
	Slug                   string                 `json:"slug"`
	Position               int                    `json:"position"`
	Title                  string                 `json:"title"`
	Summary                string                 `json:"summary"`
	PublishedVersionNumber int                    `json:"publishedVersionNumber,omitempty"`
	WorkingStatus          learning.VersionStatus `json:"workingStatus,omitempty"`
	WorkingRevision        int32                  `json:"workingRevision,omitempty"`
}

type lessonResponse struct {
	LessonID               string                 `json:"lessonId"`
	Slug                   string                 `json:"slug"`
	VersionID              string                 `json:"versionId"`
	Status                 learning.VersionStatus `json:"status"`
	VersionNumber          int                    `json:"versionNumber,omitempty"`
	PublishedVersionNumber int                    `json:"publishedVersionNumber,omitempty"`
	Revision               int32                  `json:"revision,omitempty"`
	Title                  string                 `json:"title"`
	Summary                string                 `json:"summary"`
	PublishedAt            *time.Time             `json:"publishedAt,omitempty"`
	Blocks                 []lessonBlockResponse  `json:"blocks"`
}

type lessonBlockResponse struct {
	ID           string               `json:"id"`
	Position     int                  `json:"position"`
	Kind         learning.BlockKind   `json:"kind"`
	Title        string               `json:"title,omitempty"`
	Body         string               `json:"body"`
	Language     string               `json:"language,omitempty"`
	CalloutTone  learning.CalloutTone `json:"calloutTone,omitempty"`
	RenderedHTML string               `json:"renderedHtml,omitempty"`
}

type updateLessonDraftRequest struct {
	ExpectedRevision int32                `json:"expectedRevision"`
	Title            string               `json:"title"`
	Summary          string               `json:"summary"`
	Blocks           []lessonBlockRequest `json:"blocks"`
}

type lessonBlockRequest struct {
	Kind        learning.BlockKind   `json:"kind"`
	Title       string               `json:"title"`
	Body        string               `json:"body"`
	Language    string               `json:"language"`
	CalloutTone learning.CalloutTone `json:"calloutTone"`
}

type expectedRevisionRequest struct {
	ExpectedRevision int32 `json:"expectedRevision"`
}

type publishLessonResponse struct {
	PublishedLesson lessonResponse `json:"publishedLesson"`
	WorkingDraft    lessonResponse `json:"workingDraft"`
}

func getPublishedCourse(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		course, err := service.PublishedCourse(request.Context())
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, courseDTO(course))
	}
}

func getPublishedLesson(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		lesson, err := service.PublishedLesson(request.Context(), request.PathValue("lessonSlug"))
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, lessonDTO(lesson))
	}
}

func getAdminCourse(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		course, err := service.AdminCourse(request.Context())
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, courseDTO(course))
	}
}

func getLessonDraft(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		draft, err := service.WorkingLesson(request.Context(), request.PathValue("lessonId"))
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, lessonDTO(draft))
	}
}

func updateLessonDraft(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input updateLessonDraftRequest
		if !decodeCommand(w, request, &input, maxLessonDraftBodyBytes) {
			return
		}
		if input.ExpectedRevision <= 0 {
			writeProblem(w, http.StatusBadRequest, "Invalid Request", "expectedRevision must be positive.")
			return
		}
		blocks := make([]learning.Block, len(input.Blocks))
		for index, block := range input.Blocks {
			blocks[index] = learning.Block{
				Kind: block.Kind, Title: block.Title, Body: block.Body,
				Language: block.Language, CalloutTone: block.CalloutTone,
			}
		}
		draft, err := service.UpdateWorkingLesson(
			request.Context(), request.PathValue("lessonId"), input.ExpectedRevision,
			input.Title, input.Summary, blocks,
		)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, lessonDTO(draft))
	}
}

func previewLesson(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input expectedRevisionRequest
		if !decodeCommand(w, request, &input, 8<<10) {
			return
		}
		if input.ExpectedRevision <= 0 {
			writeProblem(w, http.StatusBadRequest, "Invalid Request", "expectedRevision must be positive.")
			return
		}
		preview, err := service.Preview(request.Context(), request.PathValue("lessonId"), input.ExpectedRevision)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, lessonDTO(preview))
	}
}

func publishLesson(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input expectedRevisionRequest
		if !decodeCommand(w, request, &input, 8<<10) {
			return
		}
		if input.ExpectedRevision <= 0 {
			writeProblem(w, http.StatusBadRequest, "Invalid Request", "expectedRevision must be positive.")
			return
		}
		published, working, err := service.Publish(request.Context(), request.PathValue("lessonId"), input.ExpectedRevision)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusCreated, publishLessonResponse{
			PublishedLesson: lessonDTO(published), WorkingDraft: lessonDTO(working),
		})
	}
}

func decodeCommand(w http.ResponseWriter, request *http.Request, target any, maxBytes int64) bool {
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeProblem(w, http.StatusUnsupportedMediaType, "Unsupported Media Type", "Expected application/json.")
		return false
	}
	request.Body = http.MaxBytesReader(w, request.Body, maxBytes)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeProblem(w, http.StatusRequestEntityTooLarge, "Content Too Large", "Request body is too large.")
			return false
		}
		writeProblem(w, http.StatusBadRequest, "Invalid Request", "Expected a valid JSON document.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeProblem(w, http.StatusBadRequest, "Invalid Request", "Expected one JSON document.")
		return false
	}
	return true
}

func courseDTO(course learning.Course) courseResponse {
	response := courseResponse{ID: course.ID, Slug: course.Slug, Title: course.Title, Sections: make([]sectionResponse, len(course.Sections))}
	for sectionIndex, section := range course.Sections {
		sectionDTO := sectionResponse{ID: section.ID, Title: section.Title, Position: section.Position, Modules: make([]moduleResponse, len(section.Modules))}
		for moduleIndex, module := range section.Modules {
			moduleDTO := moduleResponse{ID: module.ID, Title: module.Title, Position: module.Position, Lessons: make([]lessonSummaryResponse, len(module.Lessons))}
			for lessonIndex, lesson := range module.Lessons {
				moduleDTO.Lessons[lessonIndex] = lessonSummaryResponse{
					ID: lesson.ID, Slug: lesson.Slug, Position: lesson.Position,
					Title: lesson.Title, Summary: lesson.Summary,
					PublishedVersionNumber: lesson.PublishedVersionNumber,
					WorkingStatus:          lesson.WorkingStatus, WorkingRevision: lesson.WorkingRevision,
				}
			}
			sectionDTO.Modules[moduleIndex] = moduleDTO
		}
		response.Sections[sectionIndex] = sectionDTO
	}
	return response
}

func lessonDTO(lesson learning.LessonDocument) lessonResponse {
	response := lessonResponse{
		LessonID: lesson.LessonID, Slug: lesson.Slug, VersionID: lesson.VersionID,
		Status: lesson.Status, VersionNumber: lesson.VersionNumber,
		PublishedVersionNumber: lesson.PublishedVersionNumber, Revision: lesson.Revision,
		Title: lesson.Title, Summary: lesson.Summary,
		Blocks: make([]lessonBlockResponse, len(lesson.Blocks)),
	}
	if !lesson.PublishedAt.IsZero() {
		publishedAt := lesson.PublishedAt
		response.PublishedAt = &publishedAt
	}
	for index, block := range lesson.Blocks {
		response.Blocks[index] = lessonBlockResponse{
			ID: block.ID, Position: block.Position, Kind: block.Kind, Title: block.Title,
			Body: block.Body, Language: block.Language, CalloutTone: block.CalloutTone,
			RenderedHTML: block.RenderedHTML,
		}
	}
	return response
}

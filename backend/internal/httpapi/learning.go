package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"platform/backend/internal/learning"
	"platform/backend/internal/practice"
)

// JSON escaping can be several times larger than the validated decoded content.
const maxLessonDraftBodyBytes = 8 << 20

type courseResponse struct {
	ID       string            `json:"id"`
	Slug     string            `json:"slug"`
	Title    string            `json:"title"`
	Revision int32             `json:"revision,omitempty"`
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
	ID            string                `json:"id"`
	Position      int                   `json:"position"`
	Kind          learning.BlockKind    `json:"kind"`
	Title         string                `json:"title,omitempty"`
	Body          string                `json:"body"`
	Language      string                `json:"language,omitempty"`
	CalloutTone   learning.CalloutTone  `json:"calloutTone,omitempty"`
	RenderedHTML  string                `json:"renderedHtml,omitempty"`
	AssetID       string                `json:"assetId,omitempty"`
	ImageAlt      string                `json:"imageAlt,omitempty"`
	ImageURL      string                `json:"imageUrl,omitempty"`
	VideoProvider string                `json:"videoProvider,omitempty"`
	VideoID       string                `json:"videoId,omitempty"`
	VideoURL      string                `json:"videoUrl,omitempty"`
	EmbedURL      string                `json:"embedUrl,omitempty"`
	TaskID        string                `json:"taskId,omitempty"`
	TaskVersionID string                `json:"taskVersionId,omitempty"`
	Task          *practiceTaskDraftDTO `json:"task,omitempty"`
}

type practiceTaskDraftDTO struct {
	ID                   string                 `json:"id,omitempty"`
	Kind                 practice.TaskKind      `json:"kind"`
	Title                string                 `json:"title"`
	Instructions         string                 `json:"instructions"`
	Files                []practiceFileDraftDTO `json:"files"`
	HiddenChecks         []practiceCheckDTO     `json:"hiddenChecks,omitempty"`
	HiddenCheckCount     int                    `json:"hiddenCheckCount,omitempty"`
	PreserveSolutions    bool                   `json:"preserveSolutions,omitempty"`
	PreserveHiddenChecks bool                   `json:"preserveHiddenChecks,omitempty"`
}

type practiceFileDraftDTO struct {
	Path               string `json:"path"`
	Starter            string `json:"starter"`
	Solution           string `json:"solution,omitempty"`
	SolutionConfigured bool   `json:"solutionConfigured,omitempty"`
}

type practiceCheckDTO struct {
	Kind           practice.CheckKind `json:"kind"`
	Stdin          string             `json:"stdin"`
	ExpectedOutput string             `json:"expectedOutput"`
	Path           string             `json:"path"`
	Source         string             `json:"source"`
}

type updateLessonDraftRequest struct {
	ExpectedRevision int32                `json:"expectedRevision"`
	Title            string               `json:"title"`
	Summary          string               `json:"summary"`
	Blocks           []lessonBlockRequest `json:"blocks"`
}

type lessonBlockRequest struct {
	Kind        learning.BlockKind    `json:"kind"`
	Title       string                `json:"title"`
	Body        string                `json:"body"`
	Language    string                `json:"language"`
	CalloutTone learning.CalloutTone  `json:"calloutTone"`
	AssetID     string                `json:"assetId"`
	ImageAlt    string                `json:"imageAlt"`
	VideoURL    string                `json:"videoUrl"`
	TaskID      string                `json:"taskId"`
	Task        *practiceTaskDraftDTO `json:"task"`
}

type updateCourseTreeRequest struct {
	ExpectedRevision int32                        `json:"expectedRevision"`
	Title            string                       `json:"title"`
	Sections         []updateCourseSectionRequest `json:"sections"`
}

type updateCourseSectionRequest struct {
	ID      string                      `json:"id"`
	Title   string                      `json:"title"`
	Modules []updateCourseModuleRequest `json:"modules"`
}

type updateCourseModuleRequest struct {
	ID      string                      `json:"id"`
	Title   string                      `json:"title"`
	Lessons []updateCourseLessonRequest `json:"lessons"`
}

type updateCourseLessonRequest struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

type markdownPreviewRequest struct {
	Source string `json:"source"`
}

type markdownPreviewResponse struct {
	RenderedHTML string `json:"renderedHtml"`
}

type contentImageResponse struct {
	AssetID  string `json:"assetId"`
	ImageURL string `json:"imageUrl"`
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

func updateCourseTree(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input updateCourseTreeRequest
		if !decodeCommand(w, request, &input, 2<<20) {
			return
		}
		if input.ExpectedRevision <= 0 {
			writeProblem(w, http.StatusBadRequest, "Invalid Request", "expectedRevision must be positive.")
			return
		}
		course := learning.Course{Title: input.Title, Sections: make([]learning.Section, len(input.Sections))}
		for sectionIndex, sectionInput := range input.Sections {
			section := learning.Section{ID: sectionInput.ID, Title: sectionInput.Title, Modules: make([]learning.Module, len(sectionInput.Modules))}
			for moduleIndex, moduleInput := range sectionInput.Modules {
				module := learning.Module{ID: moduleInput.ID, Title: moduleInput.Title, Lessons: make([]learning.LessonSummary, len(moduleInput.Lessons))}
				for lessonIndex, lessonInput := range moduleInput.Lessons {
					module.Lessons[lessonIndex] = learning.LessonSummary{
						ID: lessonInput.ID, Slug: lessonInput.Slug, Title: lessonInput.Title, Summary: lessonInput.Summary,
					}
				}
				section.Modules[moduleIndex] = module
			}
			course.Sections[sectionIndex] = section
		}
		updated, err := service.UpdateCourseTree(request.Context(), input.ExpectedRevision, course)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, courseDTO(updated))
	}
}

func previewMarkdown(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input markdownPreviewRequest
		if !decodeCommand(w, request, &input, learning.MaxBlockBodyBytes+1024) {
			return
		}
		rendered, err := service.PreviewMarkdown(input.Source)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, markdownPreviewResponse{RenderedHTML: rendered})
	}
}

func uploadContentImage(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		request.Body = http.MaxBytesReader(w, request.Body, learning.MaxContentImageBytes)
		data, err := io.ReadAll(request.Body)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeCodedProblem(w, http.StatusRequestEntityTooLarge, "Content Too Large", learning.ErrInvalidImage.Error(), "content_image_invalid")
				return
			}
			writeCodedProblem(w, http.StatusBadRequest, "Invalid Content Image", learning.ErrInvalidImage.Error(), "content_image_invalid")
			return
		}
		declaredType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil {
			writeCodedProblem(w, http.StatusBadRequest, "Invalid Content Image", learning.ErrInvalidImage.Error(), "content_image_invalid")
			return
		}
		asset, err := service.UploadContentImage(request.Context(), declaredType, data)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusCreated, contentImageResponse{
			AssetID: asset.ID, ImageURL: "/api/v1/content/images/" + asset.ID,
		})
	}
}

func getContentImage(service LearningService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		body, contentType, err := service.OpenContentImage(request.Context(), request.PathValue("assetId"))
		if err != nil {
			mapError(w, request, err)
			return
		}
		defer body.Close()
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = io.Copy(w, body)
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
				AssetID: block.AssetID, ImageAlt: block.ImageAlt, VideoURL: block.VideoURL,
				TaskID: block.TaskID, Task: practiceTaskDraftFromDTO(block.Task),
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
	response := courseResponse{ID: course.ID, Slug: course.Slug, Title: course.Title, Revision: course.Revision, Sections: make([]sectionResponse, len(course.Sections))}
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
			AssetID:      block.AssetID, ImageAlt: block.ImageAlt,
			VideoProvider: block.VideoProvider, VideoID: block.VideoID,
			VideoURL: block.VideoURL, EmbedURL: block.EmbedURL,
			TaskID: block.TaskID, TaskVersionID: block.TaskVersionID,
		}
		if block.Task != nil {
			task := practiceTaskDraftDTOFrom(*block.Task)
			response.Blocks[index].Task = &task
		}
		if block.AssetID != "" {
			response.Blocks[index].ImageURL = "/api/v1/content/images/" + block.AssetID
		}
	}
	return response
}

func practiceTaskDraftFromDTO(input *practiceTaskDraftDTO) *practice.TaskDraft {
	if input == nil {
		return nil
	}
	task := &practice.TaskDraft{
		ID: input.ID, Kind: input.Kind, Title: input.Title, Instructions: input.Instructions,
		Files: make([]practice.FileTemplate, len(input.Files)), HiddenChecks: make([]practice.HiddenCheck, len(input.HiddenChecks)),
		PreserveSolutions: input.PreserveSolutions, PreserveHiddenChecks: input.PreserveHiddenChecks,
	}
	for index, file := range input.Files {
		task.Files[index] = practice.FileTemplate{Path: file.Path, Starter: file.Starter, Solution: file.Solution}
	}
	for index, check := range input.HiddenChecks {
		task.HiddenChecks[index] = practice.HiddenCheck{
			Kind: check.Kind, Stdin: check.Stdin, ExpectedOutput: check.ExpectedOutput,
			Path: check.Path, Source: check.Source,
		}
	}
	return task
}

func practiceTaskDraftDTOFrom(task practice.TaskDraft) practiceTaskDraftDTO {
	result := practiceTaskDraftDTO{
		ID: task.ID, Kind: task.Kind, Title: task.Title, Instructions: task.Instructions,
		Files: make([]practiceFileDraftDTO, len(task.Files)), HiddenCheckCount: len(task.HiddenChecks),
		PreserveSolutions: true, PreserveHiddenChecks: true,
	}
	for index, file := range task.Files {
		result.Files[index] = practiceFileDraftDTO{Path: file.Path, Starter: file.Starter, SolutionConfigured: file.Solution != ""}
	}
	return result
}

package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"platform/backend/internal/projectlib"
)

const maxProjectMultipartBytes = projectlib.MaxArchiveBytes + (1 << 20)

type projectMetadataRequest struct {
	Title        string                `json:"title"`
	Description  string                `json:"description"`
	Difficulty   projectlib.Difficulty `json:"difficulty"`
	Topics       []string              `json:"topics"`
	Technologies []string              `json:"technologies"`
	Practices    []string              `json:"practices"`
}

type githubProjectImportRequest struct {
	projectMetadataRequest
	SourceURL string `json:"sourceUrl"`
}

type projectAnnotationRequest struct {
	Kind       projectlib.AnnotationKind `json:"kind"`
	SnapshotID string                    `json:"snapshotId,omitempty"`
	Path       string                    `json:"path,omitempty"`
	LineStart  int                       `json:"lineStart,omitempty"`
	LineEnd    int                       `json:"lineEnd,omitempty"`
	Body       string                    `json:"body"`
}

type projectDTO struct {
	ID                string                `json:"id"`
	SourceKind        projectlib.SourceKind `json:"sourceKind"`
	SourceURL         string                `json:"sourceUrl,omitempty"`
	Title             string                `json:"title"`
	Description       string                `json:"description"`
	Difficulty        projectlib.Difficulty `json:"difficulty"`
	Topics            []string              `json:"topics"`
	Technologies      []string              `json:"technologies"`
	Practices         []string              `json:"practices"`
	CurrentSnapshotID string                `json:"currentSnapshotId"`
	CreatedAt         time.Time             `json:"createdAt"`
}

type projectSnapshotDTO struct {
	ID        string    `json:"id"`
	Ordinal   int       `json:"ordinal"`
	CommitSHA string    `json:"commitSha,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type projectFileDTO struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Language  string `json:"language"`
	LineCount int    `json:"lineCount"`
	Viewable  bool   `json:"viewable"`
	README    bool   `json:"readme"`
}

type projectAnnotationDTO struct {
	ID         string                    `json:"id"`
	Kind       projectlib.AnnotationKind `json:"kind"`
	SnapshotID string                    `json:"snapshotId,omitempty"`
	Path       string                    `json:"path,omitempty"`
	LineStart  int                       `json:"lineStart,omitempty"`
	LineEnd    int                       `json:"lineEnd,omitempty"`
	Body       string                    `json:"body"`
	CreatedAt  time.Time                 `json:"createdAt"`
}

type projectSummaryDTO struct {
	Project  projectDTO         `json:"project"`
	Snapshot projectSnapshotDTO `json:"snapshot"`
}

type projectsPageDTO struct {
	Projects   []projectSummaryDTO `json:"projects"`
	NextCursor string              `json:"nextCursor,omitempty"`
}

type projectDetailDTO struct {
	Project     projectDTO             `json:"project"`
	Snapshot    projectSnapshotDTO     `json:"snapshot"`
	Snapshots   []projectSnapshotDTO   `json:"snapshots"`
	Files       []projectFileDTO       `json:"files"`
	Annotations []projectAnnotationDTO `json:"annotations"`
	READMEHTML  string                 `json:"readmeHtml"`
}

type projectViewedFileDTO struct {
	Path      string `json:"path"`
	Language  string `json:"language"`
	Content   string `json:"content"`
	LineCount int    `json:"lineCount"`
}

func listProjects(service ProjectLibraryService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if !queryKeysAllowed(request, "query", "difficulty", "topic", "technology", "practice", "cursor", "limit") {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		query, ok := singleQueryValue(request, "query", false)
		if !ok {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		cursor, ok := singleQueryValue(request, "cursor", false)
		if !ok {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		limit, ok := pageLimit(request)
		if !ok {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		difficulties, ok := projectDifficultyFilter(request)
		if !ok {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		topics, ok := projectStringFilter(request, "topic")
		if !ok {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		technologies, ok := projectStringFilter(request, "technology")
		if !ok {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		practices, ok := projectStringFilter(request, "practice")
		if !ok {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		page, err := service.Catalog(request.Context(), projectlib.CatalogFilter{
			Query: query, Difficulties: difficulties, Topics: topics,
			Technologies: technologies, Practices: practices,
		}, cursor, limit)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, projectsPageResponse(page))
	}
}

func getProject(service ProjectLibraryService, exactSnapshot bool) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if request.URL.RawQuery != "" {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		snapshotID := ""
		if exactSnapshot {
			snapshotID = request.PathValue("snapshotId")
		}
		detail, err := service.Project(request.Context(), request.PathValue("projectId"), snapshotID)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, projectDetailResponse(detail))
	}
}

func getProjectFile(service ProjectLibraryService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if !queryKeysAllowed(request, "path") {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		path, ok := singleQueryValue(request, "path", true)
		if !ok {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		file, err := service.File(request.Context(), request.PathValue("projectId"), request.PathValue("snapshotId"), path)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, projectViewedFileDTO(file))
	}
}

func importGitHubProject(service ProjectLibraryService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if request.URL.RawQuery != "" {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		var input githubProjectImportRequest
		if !decodeCommand(w, request, &input, 32<<10) {
			return
		}
		detail, err := service.ImportGitHub(request.Context(), input.metadata(), input.SourceURL)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusCreated, projectDetailResponse(detail))
	}
}

func importZIPProject(service ProjectLibraryService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if request.URL.RawQuery != "" {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" {
			writeProblem(w, http.StatusUnsupportedMediaType, "Unsupported Media Type", "Expected multipart/form-data.")
			return
		}
		request.Body = http.MaxBytesReader(w, request.Body, maxProjectMultipartBytes)
		if err := request.ParseMultipartForm(1 << 20); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeCodedProblem(w, http.StatusRequestEntityTooLarge, "Content Too Large", "Project ZIP is too large.", "project_archive_rejected")
				return
			}
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		if request.MultipartForm != nil {
			defer request.MultipartForm.RemoveAll()
		}
		metadata, archive, err := decodeProjectMultipart(request)
		if err != nil {
			mapError(w, request, err)
			return
		}
		detail, err := service.ImportZIP(request.Context(), metadata, archive)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusCreated, projectDetailResponse(detail))
	}
}

func refreshProject(service ProjectLibraryService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if !decodeEmptyProjectCommand(w, request) {
			return
		}
		detail, err := service.Refresh(request.Context(), request.PathValue("projectId"))
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusCreated, projectDetailResponse(detail))
	}
}

func createProjectAnnotation(service ProjectLibraryService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if request.URL.RawQuery != "" {
			mapError(w, request, projectlib.ErrInvalid)
			return
		}
		var input projectAnnotationRequest
		if !decodeCommand(w, request, &input, 16<<10) {
			return
		}
		annotation, err := service.CreateAnnotation(request.Context(), projectlib.AnnotationInput{
			ProjectID: request.PathValue("projectId"), Kind: input.Kind, SnapshotID: input.SnapshotID,
			Path: input.Path, LineStart: input.LineStart, LineEnd: input.LineEnd, Body: input.Body,
		})
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusCreated, projectAnnotationResponse(annotation))
	}
}

func deleteProjectAnnotation(service ProjectLibraryService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		if !decodeEmptyProjectCommand(w, request) {
			return
		}
		if err := service.DeleteAnnotation(request.Context(), request.PathValue("projectId"), request.PathValue("annotationId")); err != nil {
			mapError(w, request, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func decodeEmptyProjectCommand(w http.ResponseWriter, request *http.Request) bool {
	if request.URL.RawQuery != "" {
		mapError(w, request, projectlib.ErrInvalid)
		return false
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, 1))
	if err != nil || len(body) != 0 {
		mapError(w, request, projectlib.ErrInvalid)
		return false
	}
	return true
}

func decodeProjectMultipart(request *http.Request) (projectlib.Metadata, []byte, error) {
	allowedValues := map[string]bool{
		"title": true, "description": true, "difficulty": true,
		"topics": true, "technologies": true, "practices": true,
	}
	for key := range request.MultipartForm.Value {
		if !allowedValues[key] {
			return projectlib.Metadata{}, nil, projectlib.ErrInvalid
		}
	}
	for key := range request.MultipartForm.File {
		if key != "archive" {
			return projectlib.Metadata{}, nil, projectlib.ErrInvalid
		}
	}
	field := func(name string) (string, bool) {
		values := request.MultipartForm.Value[name]
		returnValue := ""
		if len(values) == 1 {
			returnValue = values[0]
		}
		return returnValue, len(values) == 1
	}
	title, titleOK := field("title")
	description, descriptionOK := field("description")
	difficulty, difficultyOK := field("difficulty")
	topicsJSON, topicsOK := field("topics")
	technologiesJSON, technologiesOK := field("technologies")
	practicesJSON, practicesOK := field("practices")
	if !titleOK || !descriptionOK || !difficultyOK || !topicsOK || !technologiesOK || !practicesOK {
		return projectlib.Metadata{}, nil, projectlib.ErrInvalid
	}
	var topics, technologies, practices []string
	if json.Unmarshal([]byte(topicsJSON), &topics) != nil || json.Unmarshal([]byte(technologiesJSON), &technologies) != nil || json.Unmarshal([]byte(practicesJSON), &practices) != nil {
		return projectlib.Metadata{}, nil, projectlib.ErrInvalid
	}
	archives := request.MultipartForm.File["archive"]
	if len(archives) != 1 {
		return projectlib.Metadata{}, nil, projectlib.ErrInvalid
	}
	archive, err := archives[0].Open()
	if err != nil {
		return projectlib.Metadata{}, nil, projectlib.ErrInvalid
	}
	data, readErr := io.ReadAll(io.LimitReader(archive, projectlib.MaxArchiveBytes+1))
	closeErr := archive.Close()
	if readErr != nil || closeErr != nil {
		return projectlib.Metadata{}, nil, projectlib.ErrInvalid
	}
	if len(data) == 0 || len(data) > projectlib.MaxArchiveBytes {
		return projectlib.Metadata{}, nil, projectlib.ErrArchiveRejected
	}
	return projectlib.Metadata{
		Title: title, Description: description, Difficulty: projectlib.Difficulty(difficulty),
		Topics: topics, Technologies: technologies, Practices: practices,
	}, data, nil
}

func (input projectMetadataRequest) metadata() projectlib.Metadata {
	return projectlib.Metadata{
		Title: input.Title, Description: input.Description, Difficulty: input.Difficulty,
		Topics: input.Topics, Technologies: input.Technologies, Practices: input.Practices,
	}
}

func (input githubProjectImportRequest) metadata() projectlib.Metadata {
	return input.projectMetadataRequest.metadata()
}

func projectDifficultyFilter(request *http.Request) ([]projectlib.Difficulty, bool) {
	values, ok := projectStringFilter(request, "difficulty")
	if !ok {
		return nil, false
	}
	result := make([]projectlib.Difficulty, len(values))
	for index, value := range values {
		result[index] = projectlib.Difficulty(value)
	}
	return result, true
}

func projectStringFilter(request *http.Request, key string) ([]string, bool) {
	value, ok := singleQueryValue(request, key, false)
	if !ok || value == "" {
		return nil, ok
	}
	parts := strings.Split(value, ",")
	if len(parts) > projectlib.MaxTagsPerCategory {
		return nil, false
	}
	for index := range parts {
		parts[index] = strings.TrimSpace(parts[index])
		if parts[index] == "" {
			return nil, false
		}
	}
	return parts, true
}

func projectsPageResponse(page projectlib.Page) projectsPageDTO {
	response := projectsPageDTO{Projects: make([]projectSummaryDTO, len(page.Projects)), NextCursor: page.NextCursor}
	for index, summary := range page.Projects {
		response.Projects[index] = projectSummaryResponse(summary)
	}
	return response
}

func projectDetailResponse(detail projectlib.Detail) projectDetailDTO {
	response := projectDetailDTO{
		Project: projectResponse(detail.Project), Snapshot: projectSnapshotResponse(detail.Snapshot),
		Snapshots: make([]projectSnapshotDTO, len(detail.Snapshots)), Files: make([]projectFileDTO, len(detail.Files)),
		Annotations: make([]projectAnnotationDTO, len(detail.Annotations)), READMEHTML: detail.READMEHTML,
	}
	for index, snapshot := range detail.Snapshots {
		response.Snapshots[index] = projectSnapshotResponse(snapshot)
	}
	for index, file := range detail.Files {
		response.Files[index] = projectFileDTO{
			Path: file.Path, Size: file.Size, SHA256: file.SHA256, Language: file.Language,
			LineCount: file.LineCount, Viewable: file.Viewable, README: file.README,
		}
	}
	for index, annotation := range detail.Annotations {
		response.Annotations[index] = projectAnnotationResponse(annotation)
	}
	return response
}

func projectSummaryResponse(summary projectlib.Summary) projectSummaryDTO {
	return projectSummaryDTO{Project: projectResponse(summary.Project), Snapshot: projectSnapshotResponse(summary.Snapshot)}
}

func projectResponse(project projectlib.Project) projectDTO {
	return projectDTO{
		ID: project.ID, SourceKind: project.SourceKind, SourceURL: project.SourceURL,
		Title: project.Metadata.Title, Description: project.Metadata.Description, Difficulty: project.Metadata.Difficulty,
		Topics: project.Metadata.Topics, Technologies: project.Metadata.Technologies, Practices: project.Metadata.Practices,
		CurrentSnapshotID: project.CurrentSnapshotID, CreatedAt: project.CreatedAt,
	}
}

func projectSnapshotResponse(snapshot projectlib.Snapshot) projectSnapshotDTO {
	return projectSnapshotDTO{ID: snapshot.ID, Ordinal: snapshot.Ordinal, CommitSHA: snapshot.CommitSHA, CreatedAt: snapshot.CreatedAt}
}

func projectAnnotationResponse(annotation projectlib.Annotation) projectAnnotationDTO {
	return projectAnnotationDTO{
		ID: annotation.ID, Kind: annotation.Kind, SnapshotID: annotation.SnapshotID, Path: annotation.Path,
		LineStart: annotation.LineStart, LineEnd: annotation.LineEnd, Body: annotation.Body, CreatedAt: annotation.CreatedAt,
	}
}

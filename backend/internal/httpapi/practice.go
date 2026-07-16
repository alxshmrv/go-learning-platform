package httpapi

import (
	"net/http"
	"time"

	"platform/backend/internal/practice"
)

const (
	maxPracticeSpikeBodyBytes = 64 << 10
	maxPracticeTaskBodyBytes  = 512 << 10
)

type practiceFileDTO struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type practiceResultDTO struct {
	Operation     practice.Operation `json:"operation"`
	Status        practice.RunStatus `json:"status"`
	Passed        bool               `json:"passed"`
	Description   string             `json:"description"`
	Stdout        string             `json:"stdout,omitempty"`
	Stderr        string             `json:"stderr,omitempty"`
	CompileOutput string             `json:"compileOutput,omitempty"`
	Message       string             `json:"message,omitempty"`
	Time          string             `json:"time,omitempty"`
}

type practiceStateDTO struct {
	Status           practice.TaskStatus `json:"status"`
	Attempts         int                 `json:"attempts"`
	SolutionViewed   bool                `json:"solutionViewed"`
	Completed        bool                `json:"completed"`
	FirstSucceededAt *time.Time          `json:"firstSucceededAt,omitempty"`
	LastSucceededAt  *time.Time          `json:"lastSucceededAt,omitempty"`
	LastResult       *practiceResultDTO  `json:"lastResult,omitempty"`
}

type practiceTaskResponse struct {
	ID            string            `json:"id"`
	VersionID     string            `json:"versionId"`
	VersionNumber int               `json:"versionNumber"`
	Kind          practice.TaskKind `json:"kind"`
	Title         string            `json:"title"`
	Instructions  string            `json:"instructions"`
	Files         []practiceFileDTO `json:"files"`
	State         practiceStateDTO  `json:"state"`
}

type practiceFilesRequest struct {
	VersionID string            `json:"versionId"`
	Files     []practiceFileDTO `json:"files"`
}

type practiceRunTaskRequest struct {
	VersionID string            `json:"versionId"`
	Files     []practiceFileDTO `json:"files"`
	Stdin     string            `json:"stdin"`
}

type practiceStateResponse struct {
	State practiceStateDTO `json:"state"`
}

type practiceExecutionResponse struct {
	Result practiceResultDTO `json:"result"`
	State  practiceStateDTO  `json:"state"`
}

type practiceFormatResponse struct {
	Files []practiceFileDTO `json:"files"`
	State practiceStateDTO  `json:"state"`
}

type practiceSolutionResponse struct {
	VersionID string            `json:"versionId"`
	Files     []practiceFileDTO `json:"files"`
	State     practiceStateDTO  `json:"state"`
}

type practiceRunRequest struct {
	Source string `json:"source"`
	Stdin  string `json:"stdin"`
}

type practiceRunResponse struct {
	Status        practice.RunStatus `json:"status"`
	Description   string             `json:"description"`
	Stdout        string             `json:"stdout"`
	Stderr        string             `json:"stderr"`
	CompileOutput string             `json:"compileOutput"`
	Message       string             `json:"message"`
	Time          string             `json:"time"`
}

func getPracticeTask(service PracticeService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		task, err := service.Task(request.Context(), identityFrom(request.Context()).Subject, request.PathValue("taskId"))
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, practiceTaskDTO(task))
	}
}

func savePracticeDraft(service PracticeService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input practiceFilesRequest
		if !decodeCommand(w, request, &input, maxPracticeTaskBodyBytes) {
			return
		}
		state, err := service.Save(request.Context(), identityFrom(request.Context()).Subject, request.PathValue("taskId"), input.VersionID, practiceFiles(input.Files))
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, practiceStateResponse{State: practiceStateDTOFrom(state)})
	}
}

func runPracticeTask(service PracticeService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var input practiceRunTaskRequest
		if !decodeCommand(w, request, &input, maxPracticeTaskBodyBytes) {
			return
		}
		result, state, err := service.RunTask(request.Context(), identityFrom(request.Context()).Subject, request.PathValue("taskId"), input.VersionID, practiceFiles(input.Files), input.Stdin)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, practiceExecutionResponse{Result: practiceResultDTOFrom(result), State: practiceStateDTOFrom(state)})
	})
}

func testPracticeTask(service PracticeService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var input practiceFilesRequest
		if !decodeCommand(w, request, &input, maxPracticeTaskBodyBytes) {
			return
		}
		result, state, err := service.TestTask(request.Context(), identityFrom(request.Context()).Subject, request.PathValue("taskId"), input.VersionID, practiceFiles(input.Files))
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, practiceExecutionResponse{Result: practiceResultDTOFrom(result), State: practiceStateDTOFrom(state)})
	})
}

func formatPracticeTask(service PracticeService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var input practiceFilesRequest
		if !decodeCommand(w, request, &input, maxPracticeTaskBodyBytes) {
			return
		}
		files, state, err := service.FormatTask(request.Context(), identityFrom(request.Context()).Subject, request.PathValue("taskId"), input.VersionID, practiceFiles(input.Files))
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, practiceFormatResponse{Files: practiceFileDTOs(files), State: practiceStateDTOFrom(state)})
	})
}

func viewPracticeSolution(service PracticeService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input struct {
			VersionID string `json:"versionId"`
		}
		if !decodeCommand(w, request, &input, 8<<10) {
			return
		}
		solution, err := service.ViewSolution(request.Context(), identityFrom(request.Context()).Subject, request.PathValue("taskId"), input.VersionID)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, practiceSolutionResponse{
			VersionID: solution.VersionID, Files: practiceFileDTOs(solution.Files), State: practiceStateDTOFrom(solution.State),
		})
	}
}

func runPracticeSpike(service PracticeService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input practiceRunRequest
		if !decodeCommand(w, request, &input, maxPracticeSpikeBodyBytes) {
			return
		}
		result, err := service.RunSpike(request.Context(), input.Source, input.Stdin)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, practiceRunResponse{
			Status: result.Status, Description: result.Description,
			Stdout: result.Stdout, Stderr: result.Stderr, CompileOutput: result.CompileOutput,
			Message: result.Message, Time: result.Time,
		})
	}
}

func practiceTaskDTO(task practice.Task) practiceTaskResponse {
	return practiceTaskResponse{
		ID: task.ID, VersionID: task.VersionID, VersionNumber: task.VersionNumber,
		Kind: task.Kind, Title: task.Title, Instructions: task.Instructions,
		Files: practiceFileDTOs(task.Files), State: practiceStateDTOFrom(task.State),
	}
}

func practiceFiles(files []practiceFileDTO) []practice.File {
	result := make([]practice.File, len(files))
	for index, file := range files {
		result[index] = practice.File{Path: file.Path, Content: file.Content}
	}
	return result
}

func practiceFileDTOs(files []practice.File) []practiceFileDTO {
	result := make([]practiceFileDTO, len(files))
	for index, file := range files {
		result[index] = practiceFileDTO{Path: file.Path, Content: file.Content}
	}
	return result
}

func practiceStateDTOFrom(state practice.TaskState) practiceStateDTO {
	result := practiceStateDTO{
		Status: state.Status, Attempts: state.Attempts,
		SolutionViewed: state.SolutionViewed, Completed: state.Completed,
	}
	if !state.FirstSucceededAt.IsZero() {
		value := state.FirstSucceededAt
		result.FirstSucceededAt = &value
	}
	if !state.LastSucceededAt.IsZero() {
		value := state.LastSucceededAt
		result.LastSucceededAt = &value
	}
	if state.LastResult != nil {
		value := practiceResultDTOFrom(*state.LastResult)
		result.LastResult = &value
	}
	return result
}

func practiceResultDTOFrom(result practice.Result) practiceResultDTO {
	return practiceResultDTO{
		Operation: result.Operation, Status: result.Status, Passed: result.Passed,
		Description: result.Description, Stdout: result.Stdout, Stderr: result.Stderr,
		CompileOutput: result.CompileOutput, Message: result.Message, Time: result.Time,
	}
}

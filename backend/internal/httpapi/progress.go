package httpapi

import (
	"net/http"
	"time"

	"platform/backend/internal/progress"
)

type completeLessonRequest struct {
	LessonVersionID string `json:"lessonVersionId"`
}

type progressAggregateDTO struct {
	Status           progress.Status `json:"status"`
	ProgressPercent  int             `json:"progressPercent"`
	CompletedLessons int             `json:"completedLessons"`
	TotalLessons     int             `json:"totalLessons"`
}

type progressTaskTotalsDTO struct {
	Required               int `json:"required"`
	Completed              int `json:"completed"`
	InProgress             int `json:"inProgress"`
	Attempts               int `json:"attempts"`
	CompletedIndependently int `json:"completedIndependently"`
	CompletedAfterSolution int `json:"completedAfterSolution"`
}

type progressLessonDTO struct {
	ID                       string          `json:"id"`
	Slug                     string          `json:"slug"`
	Title                    string          `json:"title"`
	Summary                  string          `json:"summary"`
	Position                 int             `json:"position"`
	VersionID                string          `json:"versionId"`
	VersionNumber            int             `json:"versionNumber"`
	Status                   progress.Status `json:"status"`
	CompletionAvailable      bool            `json:"completionAvailable"`
	CompletedLessonVersionID string          `json:"completedLessonVersionId,omitempty"`
	CompletedVersionNumber   int             `json:"completedVersionNumber,omitempty"`
	CompletedAt              *time.Time      `json:"completedAt,omitempty"`
	RequiredTasks            int             `json:"requiredTasks"`
	CompletedTasks           int             `json:"completedTasks"`
}

type progressModuleDTO struct {
	ID        string               `json:"id"`
	Title     string               `json:"title"`
	Position  int                  `json:"position"`
	Aggregate progressAggregateDTO `json:"aggregate"`
	Lessons   []progressLessonDTO  `json:"lessons"`
}

type progressSectionDTO struct {
	ID        string               `json:"id"`
	Title     string               `json:"title"`
	Position  int                  `json:"position"`
	Aggregate progressAggregateDTO `json:"aggregate"`
	Modules   []progressModuleDTO  `json:"modules"`
}

type recommendedLessonDTO struct {
	ID    string `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type progressOverviewDTO struct {
	CourseID    string                `json:"courseId"`
	CourseSlug  string                `json:"courseSlug"`
	CourseTitle string                `json:"courseTitle"`
	Aggregate   progressAggregateDTO  `json:"aggregate"`
	Tasks       progressTaskTotalsDTO `json:"tasks"`
	Sections    []progressSectionDTO  `json:"sections"`
	Recommended *recommendedLessonDTO `json:"recommended"`
}

func getProgress(service ProgressService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		overview, err := service.Overview(request.Context(), identityFrom(request.Context()).Subject)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, progressOverviewResponse(overview))
	}
}

func completeLesson(service ProgressService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input completeLessonRequest
		if !decodeCommand(w, request, &input, 8<<10) {
			return
		}
		overview, err := service.CompleteLesson(
			request.Context(), identityFrom(request.Context()).Subject,
			request.PathValue("lessonId"), input.LessonVersionID,
		)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, progressOverviewResponse(overview))
	}
}

func progressOverviewResponse(overview progress.Overview) progressOverviewDTO {
	response := progressOverviewDTO{
		CourseID: overview.CourseID, CourseSlug: overview.CourseSlug, CourseTitle: overview.CourseTitle,
		Aggregate: progressAggregateResponse(overview.Aggregate),
		Tasks: progressTaskTotalsDTO{
			Required: overview.Tasks.Required, Completed: overview.Tasks.Completed,
			InProgress: overview.Tasks.InProgress, Attempts: overview.Tasks.Attempts,
			CompletedIndependently: overview.Tasks.CompletedIndependently,
			CompletedAfterSolution: overview.Tasks.CompletedAfterSolution,
		},
		Sections: make([]progressSectionDTO, len(overview.Sections)),
	}
	if overview.Recommended != nil {
		response.Recommended = &recommendedLessonDTO{
			ID: overview.Recommended.ID, Slug: overview.Recommended.Slug, Title: overview.Recommended.Title,
		}
	}
	for sectionIndex, section := range overview.Sections {
		sectionDTO := progressSectionDTO{
			ID: section.ID, Title: section.Title, Position: section.Position,
			Aggregate: progressAggregateResponse(section.Aggregate),
			Modules:   make([]progressModuleDTO, len(section.Modules)),
		}
		for moduleIndex, module := range section.Modules {
			moduleDTO := progressModuleDTO{
				ID: module.ID, Title: module.Title, Position: module.Position,
				Aggregate: progressAggregateResponse(module.Aggregate),
				Lessons:   make([]progressLessonDTO, len(module.Lessons)),
			}
			for lessonIndex, lesson := range module.Lessons {
				lessonDTO := progressLessonDTO{
					ID: lesson.ID, Slug: lesson.Slug, Title: lesson.Title, Summary: lesson.Summary,
					Position: lesson.Position, VersionID: lesson.VersionID, VersionNumber: lesson.VersionNumber,
					Status: lesson.Status, CompletionAvailable: lesson.CompletionAvailable,
					CompletedLessonVersionID: lesson.CompletedLessonVersionID,
					CompletedVersionNumber:   lesson.CompletedVersionNumber,
					RequiredTasks:            lesson.RequiredTasks, CompletedTasks: lesson.CompletedTasks,
				}
				if !lesson.CompletedAt.IsZero() {
					completedAt := lesson.CompletedAt
					lessonDTO.CompletedAt = &completedAt
				}
				moduleDTO.Lessons[lessonIndex] = lessonDTO
			}
			sectionDTO.Modules[moduleIndex] = moduleDTO
		}
		response.Sections[sectionIndex] = sectionDTO
	}
	return response
}

func progressAggregateResponse(aggregate progress.Aggregate) progressAggregateDTO {
	return progressAggregateDTO{
		Status: aggregate.Status, ProgressPercent: aggregate.ProgressPercent,
		CompletedLessons: aggregate.CompletedLessons, TotalLessons: aggregate.TotalLessons,
	}
}

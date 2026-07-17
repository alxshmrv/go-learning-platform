package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"platform/backend/internal/progress"
)

type completeLessonRequest struct {
	LessonVersionID string `json:"lessonVersionId"`
}

type progressActivityRequest struct {
	ActiveSeconds         *int `json:"activeSeconds"`
	TimezoneOffsetMinutes *int `json:"timezoneOffsetMinutes"`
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

type progressActivityDayDTO struct {
	Date          string `json:"date"`
	ActiveSeconds int    `json:"activeSeconds"`
}

type progressActivityDTO struct {
	TotalActiveSeconds int64                    `json:"totalActiveSeconds"`
	LastActivityAt     *time.Time               `json:"lastActivityAt"`
	CurrentStreakDays  int                      `json:"currentStreakDays"`
	LongestStreakDays  int                      `json:"longestStreakDays"`
	TodayActive        bool                     `json:"todayActive"`
	Calendar           []progressActivityDayDTO `json:"calendar"`
}

type progressAchievementDTO struct {
	Code     progress.AchievementCode `json:"code"`
	Unlocked bool                     `json:"unlocked"`
	Current  int64                    `json:"current"`
	Target   int64                    `json:"target"`
}

type progressOverviewDTO struct {
	CourseID     string                   `json:"courseId"`
	CourseSlug   string                   `json:"courseSlug"`
	CourseTitle  string                   `json:"courseTitle"`
	Aggregate    progressAggregateDTO     `json:"aggregate"`
	Tasks        progressTaskTotalsDTO    `json:"tasks"`
	Activity     progressActivityDTO      `json:"activity"`
	Achievements []progressAchievementDTO `json:"achievements"`
	Sections     []progressSectionDTO     `json:"sections"`
	Recommended  *recommendedLessonDTO    `json:"recommended"`
}

func getProgress(service ProgressService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		timezoneOffsetMinutes, err := progressTimezoneOffset(request)
		if err != nil {
			mapError(w, request, err)
			return
		}
		overview, err := service.Overview(
			request.Context(), identityFrom(request.Context()).Subject, timezoneOffsetMinutes,
		)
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
		timezoneOffsetMinutes, err := progressTimezoneOffset(request)
		if err != nil {
			mapError(w, request, err)
			return
		}
		overview, err := service.CompleteLesson(
			request.Context(), identityFrom(request.Context()).Subject,
			request.PathValue("lessonId"), input.LessonVersionID, timezoneOffsetMinutes,
		)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, progressOverviewResponse(overview))
	}
}

func recordProgressActivity(service ProgressService) http.HandlerFunc {
	return func(w http.ResponseWriter, request *http.Request) {
		var input progressActivityRequest
		if !decodeCommand(w, request, &input, 8<<10) {
			return
		}
		if input.ActiveSeconds == nil || input.TimezoneOffsetMinutes == nil ||
			*input.ActiveSeconds < 0 || *input.ActiveSeconds > progress.MaxHeartbeatSeconds ||
			*input.TimezoneOffsetMinutes < progress.MinTimezoneOffsetMinutes ||
			*input.TimezoneOffsetMinutes > progress.MaxTimezoneOffsetMinutes {
			mapError(w, request, progress.ErrInvalid)
			return
		}
		overview, err := service.RecordActivity(
			request.Context(), identityFrom(request.Context()).Subject,
			*input.ActiveSeconds, *input.TimezoneOffsetMinutes,
		)
		if err != nil {
			mapError(w, request, err)
			return
		}
		writeJSON(w, http.StatusOK, progressOverviewResponse(overview))
	}
}

func progressTimezoneOffset(request *http.Request) (int, error) {
	values, exists := request.URL.Query()["timezoneOffsetMinutes"]
	if !exists {
		return 0, nil
	}
	if len(values) != 1 {
		return 0, progress.ErrInvalid
	}
	offset, err := strconv.Atoi(values[0])
	if err != nil {
		return 0, progress.ErrInvalid
	}
	if offset < progress.MinTimezoneOffsetMinutes || offset > progress.MaxTimezoneOffsetMinutes {
		return 0, progress.ErrInvalid
	}
	return offset, nil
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
		Activity: progressActivityDTO{
			TotalActiveSeconds: overview.Activity.TotalActiveSeconds,
			CurrentStreakDays:  overview.Activity.CurrentStreakDays,
			LongestStreakDays:  overview.Activity.LongestStreakDays,
			TodayActive:        overview.Activity.TodayActive,
			Calendar:           make([]progressActivityDayDTO, len(overview.Activity.Calendar)),
		},
		Achievements: make([]progressAchievementDTO, len(overview.Achievements)),
		Sections:     make([]progressSectionDTO, len(overview.Sections)),
	}
	if !overview.Activity.LastActivityAt.IsZero() {
		lastActivityAt := overview.Activity.LastActivityAt
		response.Activity.LastActivityAt = &lastActivityAt
	}
	for index, day := range overview.Activity.Calendar {
		response.Activity.Calendar[index] = progressActivityDayDTO{
			Date: day.Date, ActiveSeconds: day.ActiveSeconds,
		}
	}
	for index, achievement := range overview.Achievements {
		response.Achievements[index] = progressAchievementDTO{
			Code: achievement.Code, Unlocked: achievement.Unlocked,
			Current: achievement.Current, Target: achievement.Target,
		}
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

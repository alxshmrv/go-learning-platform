package progress

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalid            = errors.New("invalid progress request")
	ErrLessonNotFound     = errors.New("progress lesson not found")
	ErrVersionConflict    = errors.New("progress lesson version conflict")
	ErrCompletionNotReady = errors.New("lesson completion is not ready")
)

type Status string

const (
	NotStarted Status = "not_started"
	InProgress Status = "in_progress"
	Completed  Status = "completed"
)

type LessonRecord struct {
	CourseID                 string
	CourseSlug               string
	CourseTitle              string
	SectionID                string
	SectionTitle             string
	SectionPosition          int
	ModuleID                 string
	ModuleTitle              string
	ModulePosition           int
	LessonID                 string
	LessonSlug               string
	LessonTitle              string
	LessonSummary            string
	LessonVersionID          string
	LessonPosition           int
	LessonVersionNumber      int
	CompletedLessonVersionID string
	CompletedVersionNumber   int
	CompletedAt              time.Time
	RequiredTasks            int
	CompletedTasks           int
	ActiveTasks              int
	Attempts                 int
	CompletedAfterSolution   int
}

type Store interface {
	ListProgressLessonRows(context.Context, string) ([]LessonRecord, error)
	ListActivityDays(context.Context, string) ([]ActivityDayRecord, error)
	GetLifetimeCounts(context.Context, string) (LifetimeCounts, error)
	RecordActivity(context.Context, ActivityHeartbeat) error
	CompleteLesson(context.Context, string, string, string) error
}

type Aggregate struct {
	Status           Status
	ProgressPercent  int
	CompletedLessons int
	TotalLessons     int
}

type TaskTotals struct {
	Required               int
	Completed              int
	InProgress             int
	Attempts               int
	CompletedIndependently int
	CompletedAfterSolution int
}

type Lesson struct {
	ID                       string
	Slug                     string
	Title                    string
	Summary                  string
	Position                 int
	VersionNumber            int
	VersionID                string
	Status                   Status
	CompletionAvailable      bool
	CompletedLessonVersionID string
	CompletedVersionNumber   int
	CompletedAt              time.Time
	RequiredTasks            int
	CompletedTasks           int
}

type Module struct {
	ID        string
	Title     string
	Position  int
	Aggregate Aggregate
	Lessons   []Lesson
}

type Section struct {
	ID        string
	Title     string
	Position  int
	Aggregate Aggregate
	Modules   []Module
}

type RecommendedLesson struct {
	ID    string
	Slug  string
	Title string
}

type Overview struct {
	CourseID     string
	CourseSlug   string
	CourseTitle  string
	Aggregate    Aggregate
	Tasks        TaskTotals
	Activity     Activity
	Achievements []Achievement
	Sections     []Section
	Recommended  *RecommendedLesson
}

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store, now func() time.Time) *Service { return &Service{store: store, now: now} }

func (service *Service) Overview(ctx context.Context, subject string, timezoneOffsetMinutes int) (Overview, error) {
	if strings.TrimSpace(subject) == "" || !validTimezoneOffset(timezoneOffsetMinutes) {
		return Overview{}, ErrInvalid
	}
	rows, err := service.store.ListProgressLessonRows(ctx, subject)
	if err != nil {
		return Overview{}, err
	}
	if len(rows) == 0 {
		return Overview{}, ErrLessonNotFound
	}

	overview := Overview{
		CourseID: rows[0].CourseID, CourseSlug: rows[0].CourseSlug, CourseTitle: rows[0].CourseTitle,
		Sections: make([]Section, 0),
	}
	for _, row := range rows {
		section := ensureSection(&overview, row)
		module := ensureModule(section, row)
		lesson := lessonFrom(row)
		module.Lessons = append(module.Lessons, lesson)
		overview.Tasks.Required += row.RequiredTasks
		overview.Tasks.Completed += row.CompletedTasks
		overview.Tasks.InProgress += row.ActiveTasks - row.CompletedTasks
		overview.Tasks.Attempts += row.Attempts
		overview.Tasks.CompletedAfterSolution += row.CompletedAfterSolution
		overview.Tasks.CompletedIndependently += row.CompletedTasks - row.CompletedAfterSolution
		if overview.Recommended == nil && lesson.Status != Completed {
			overview.Recommended = &RecommendedLesson{ID: lesson.ID, Slug: lesson.Slug, Title: lesson.Title}
		}
	}

	for sectionIndex := range overview.Sections {
		section := &overview.Sections[sectionIndex]
		for moduleIndex := range section.Modules {
			module := &section.Modules[moduleIndex]
			module.Aggregate = aggregateLessons(module.Lessons)
		}
		section.Aggregate = aggregateModules(section.Modules)
	}
	overview.Aggregate = aggregateSections(overview.Sections)
	activityDays, err := service.store.ListActivityDays(ctx, subject)
	if err != nil {
		return Overview{}, err
	}
	lifetime, err := service.store.GetLifetimeCounts(ctx, subject)
	if err != nil {
		return Overview{}, err
	}
	overview.Activity, overview.Achievements = buildActivity(
		service.now().UTC(), timezoneOffsetMinutes, activityDays, lifetime,
	)
	return overview, nil
}

func (service *Service) CompleteLesson(
	ctx context.Context,
	subject string,
	lessonID string,
	lessonVersionID string,
	timezoneOffsetMinutes int,
) (Overview, error) {
	if strings.TrimSpace(subject) == "" || strings.TrimSpace(lessonID) == "" || strings.TrimSpace(lessonVersionID) == "" || !validTimezoneOffset(timezoneOffsetMinutes) {
		return Overview{}, ErrInvalid
	}
	if err := service.store.CompleteLesson(ctx, subject, lessonID, lessonVersionID); err != nil {
		return Overview{}, err
	}
	return service.Overview(ctx, subject, timezoneOffsetMinutes)
}

func (service *Service) RecordActivity(
	ctx context.Context,
	subject string,
	activeSeconds int,
	timezoneOffsetMinutes int,
) (Overview, error) {
	if strings.TrimSpace(subject) == "" || activeSeconds < 0 || activeSeconds > MaxHeartbeatSeconds || !validTimezoneOffset(timezoneOffsetMinutes) {
		return Overview{}, ErrInvalid
	}
	now := service.now().UTC()
	if err := service.store.RecordActivity(ctx, ActivityHeartbeat{
		Subject: subject, ActiveSeconds: activeSeconds, At: now,
		LocalDate: localDate(now, timezoneOffsetMinutes),
	}); err != nil {
		return Overview{}, err
	}
	return service.Overview(ctx, subject, timezoneOffsetMinutes)
}

func lessonFrom(row LessonRecord) Lesson {
	status := NotStarted
	if row.ActiveTasks > 0 {
		status = InProgress
	}
	if row.CompletedLessonVersionID != "" {
		status = Completed
	}
	return Lesson{
		ID: row.LessonID, Slug: row.LessonSlug, Title: row.LessonTitle, Summary: row.LessonSummary,
		Position: row.LessonPosition, VersionID: row.LessonVersionID, VersionNumber: row.LessonVersionNumber,
		Status: status, CompletionAvailable: status != Completed && row.CompletedTasks == row.RequiredTasks,
		CompletedLessonVersionID: row.CompletedLessonVersionID, CompletedVersionNumber: row.CompletedVersionNumber,
		CompletedAt: row.CompletedAt, RequiredTasks: row.RequiredTasks, CompletedTasks: row.CompletedTasks,
	}
}

func ensureSection(overview *Overview, row LessonRecord) *Section {
	if len(overview.Sections) == 0 || overview.Sections[len(overview.Sections)-1].ID != row.SectionID {
		overview.Sections = append(overview.Sections, Section{
			ID: row.SectionID, Title: row.SectionTitle, Position: row.SectionPosition, Modules: make([]Module, 0),
		})
	}
	return &overview.Sections[len(overview.Sections)-1]
}

func ensureModule(section *Section, row LessonRecord) *Module {
	if len(section.Modules) == 0 || section.Modules[len(section.Modules)-1].ID != row.ModuleID {
		section.Modules = append(section.Modules, Module{
			ID: row.ModuleID, Title: row.ModuleTitle, Position: row.ModulePosition, Lessons: make([]Lesson, 0),
		})
	}
	return &section.Modules[len(section.Modules)-1]
}

func aggregateLessons(lessons []Lesson) Aggregate {
	completed, started := 0, false
	for _, lesson := range lessons {
		if lesson.Status == Completed {
			completed++
		}
		if lesson.Status != NotStarted {
			started = true
		}
	}
	return aggregate(len(lessons), completed, started)
}

func aggregateModules(modules []Module) Aggregate {
	total, completed, started := 0, 0, false
	for _, module := range modules {
		total += module.Aggregate.TotalLessons
		completed += module.Aggregate.CompletedLessons
		if module.Aggregate.Status != NotStarted {
			started = true
		}
	}
	return aggregate(total, completed, started)
}

func aggregateSections(sections []Section) Aggregate {
	total, completed, started := 0, 0, false
	for _, section := range sections {
		total += section.Aggregate.TotalLessons
		completed += section.Aggregate.CompletedLessons
		if section.Aggregate.Status != NotStarted {
			started = true
		}
	}
	return aggregate(total, completed, started)
}

func aggregate(total, completed int, started bool) Aggregate {
	status := NotStarted
	if started {
		status = InProgress
	}
	if total > 0 && completed == total {
		status = Completed
	}
	percent := 0
	if total > 0 {
		percent = completed * 100 / total
	}
	return Aggregate{Status: status, ProgressPercent: percent, CompletedLessons: completed, TotalLessons: total}
}

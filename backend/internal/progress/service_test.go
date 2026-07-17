package progress_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"platform/backend/internal/progress"
)

type progressStoreStub struct {
	rows          []progress.LessonRecord
	listErr       error
	activityDays  []progress.ActivityDayRecord
	activityErr   error
	lifetime      progress.LifetimeCounts
	lifetimeErr   error
	recordErr     error
	heartbeat     progress.ActivityHeartbeat
	completeErr   error
	completedWith [3]string
}

func (store *progressStoreStub) ListProgressLessonRows(context.Context, string) ([]progress.LessonRecord, error) {
	return store.rows, store.listErr
}

func (store *progressStoreStub) CompleteLesson(_ context.Context, subject, lessonID, versionID string) error {
	store.completedWith = [3]string{subject, lessonID, versionID}
	return store.completeErr
}

func (store *progressStoreStub) ListActivityDays(context.Context, string) ([]progress.ActivityDayRecord, error) {
	return store.activityDays, store.activityErr
}

func (store *progressStoreStub) GetLifetimeCounts(context.Context, string) (progress.LifetimeCounts, error) {
	return store.lifetime, store.lifetimeErr
}

func (store *progressStoreStub) RecordActivity(_ context.Context, heartbeat progress.ActivityHeartbeat) error {
	store.heartbeat = heartbeat
	return store.recordErr
}

var progressTestNow = time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC)

func newProgressService(store progress.Store) *progress.Service {
	return progress.NewService(store, func() time.Time { return progressTestNow })
}

func TestOverviewBuildsOrderedAggregatesTaskTotalsAndRecommendation(t *testing.T) {
	completedAt := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	store := &progressStoreStub{rows: []progress.LessonRecord{
		progressRow("lesson-1", "one", 0, "module-1", 0, 2, 2, 2, "lesson-1-v1", 1, completedAt),
		progressRow("lesson-2", "two", 1, "module-1", 0, 1, 0, 0, "", 0, time.Time{}),
		progressRow("lesson-3", "three", 0, "module-2", 1, 0, 0, 0, "", 0, time.Time{}),
	}}
	store.rows[0].Attempts = 4
	store.rows[0].CompletedAfterSolution = 1

	overview, err := newProgressService(store).Overview(t.Context(), "student-1", 0)
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}
	if overview.Aggregate.Status != progress.InProgress || overview.Aggregate.ProgressPercent != 33 || overview.Aggregate.CompletedLessons != 1 || overview.Aggregate.TotalLessons != 3 {
		t.Fatalf("course aggregate = %+v", overview.Aggregate)
	}
	if overview.Tasks != (progress.TaskTotals{
		Required: 3, Completed: 2, Attempts: 4,
		CompletedIndependently: 1, CompletedAfterSolution: 1,
	}) {
		t.Fatalf("task totals = %+v", overview.Tasks)
	}
	if overview.Recommended == nil || overview.Recommended.ID != "lesson-2" {
		t.Fatalf("recommended = %+v", overview.Recommended)
	}
	first := overview.Sections[0].Modules[0].Lessons[0]
	if first.Status != progress.Completed || first.CompletionAvailable || first.CompletedVersionNumber != 1 || !first.CompletedAt.Equal(completedAt) {
		t.Fatalf("completed lesson = %+v", first)
	}
	second := overview.Sections[0].Modules[0].Lessons[1]
	if second.Status != progress.NotStarted || second.CompletionAvailable {
		t.Fatalf("not-started lesson = %+v", second)
	}
	third := overview.Sections[0].Modules[1].Lessons[0]
	if third.Status != progress.NotStarted || !third.CompletionAvailable {
		t.Fatalf("taskless lesson = %+v", third)
	}
}

func TestOverviewKeepsOldCompletedVersionCompletedAfterPublication(t *testing.T) {
	row := progressRow("lesson-1", "one", 0, "module-1", 0, 3, 0, 0, "lesson-1-v1", 1, time.Now())
	row.LessonVersionID = "lesson-1-v2"
	row.LessonVersionNumber = 2
	store := &progressStoreStub{rows: []progress.LessonRecord{row}}

	overview, err := newProgressService(store).Overview(t.Context(), "student-1", 0)
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}
	lesson := overview.Sections[0].Modules[0].Lessons[0]
	if lesson.Status != progress.Completed || lesson.CompletedVersionNumber != 1 || lesson.CompletionAvailable {
		t.Fatalf("version-safe lesson = %+v", lesson)
	}
	if overview.Aggregate.Status != progress.Completed || overview.Aggregate.ProgressPercent != 100 || overview.Recommended != nil {
		t.Fatalf("completed overview = %+v", overview)
	}
}

func TestOverviewMarksTaskActivityAsInProgressAndReadyOnlyWhenAllTasksCompleted(t *testing.T) {
	row := progressRow("lesson-1", "one", 0, "module-1", 0, 2, 1, 1, "", 0, time.Time{})
	store := &progressStoreStub{rows: []progress.LessonRecord{row}}

	overview, err := newProgressService(store).Overview(t.Context(), "student-1", 0)
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}
	lesson := overview.Sections[0].Modules[0].Lessons[0]
	if lesson.Status != progress.InProgress || lesson.CompletionAvailable {
		t.Fatalf("partially completed lesson = %+v", lesson)
	}
	if overview.Tasks.InProgress != 0 {
		t.Fatalf("task totals = %+v", overview.Tasks)
	}

	store.rows[0].CompletedTasks = 2
	store.rows[0].ActiveTasks = 2
	overview, err = newProgressService(store).Overview(t.Context(), "student-1", 0)
	if err != nil {
		t.Fatalf("Overview(all tasks) error = %v", err)
	}
	lesson = overview.Sections[0].Modules[0].Lessons[0]
	if lesson.Status != progress.InProgress || !lesson.CompletionAvailable {
		t.Fatalf("ready lesson = %+v", lesson)
	}
}

func TestCompleteLessonValidatesInputDelegatesAndReturnsFreshOverview(t *testing.T) {
	store := &progressStoreStub{rows: []progress.LessonRecord{
		progressRow("lesson-1", "one", 0, "module-1", 0, 0, 0, 0, "lesson-1-v1", 1, time.Now()),
	}}
	service := newProgressService(store)

	if _, err := service.CompleteLesson(t.Context(), "", "lesson-1", "lesson-1-v1", 0); !errors.Is(err, progress.ErrInvalid) {
		t.Fatalf("CompleteLesson(empty subject) error = %v", err)
	}
	overview, err := service.CompleteLesson(t.Context(), "student-1", "lesson-1", "lesson-1-v1", 300)
	if err != nil {
		t.Fatalf("CompleteLesson() error = %v", err)
	}
	if store.completedWith != [3]string{"student-1", "lesson-1", "lesson-1-v1"} {
		t.Fatalf("completed with = %#v", store.completedWith)
	}
	if overview.Aggregate.Status != progress.Completed {
		t.Fatalf("fresh overview = %+v", overview)
	}

	store.completeErr = progress.ErrVersionConflict
	if _, err := service.CompleteLesson(t.Context(), "student-1", "lesson-1", "stale", 0); !errors.Is(err, progress.ErrVersionConflict) {
		t.Fatalf("CompleteLesson(store error) = %v", err)
	}
}

func TestOverviewRejectsMissingIdentityAndEmptyPublishedCourse(t *testing.T) {
	service := newProgressService(&progressStoreStub{})
	if _, err := service.Overview(t.Context(), " ", 0); !errors.Is(err, progress.ErrInvalid) {
		t.Fatalf("Overview(empty subject) error = %v", err)
	}
	if _, err := service.Overview(t.Context(), "student-1", 0); !errors.Is(err, progress.ErrLessonNotFound) {
		t.Fatalf("Overview(empty course) error = %v", err)
	}
	store := &progressStoreStub{rows: []progress.LessonRecord{
		progressRow("lesson-1", "one", 0, "module-1", 0, 0, 0, 0, "", 0, time.Time{}),
	}}
	if _, err := newProgressService(store).Overview(t.Context(), "student-1", 841); !errors.Is(err, progress.ErrInvalid) {
		t.Fatalf("Overview(invalid offset) error = %v", err)
	}
}

func TestOverviewBuildsLocalCalendarStreakAndMonotonicAchievements(t *testing.T) {
	now := time.Date(2026, 7, 16, 22, 30, 0, 0, time.UTC)
	store := &progressStoreStub{
		rows: []progress.LessonRecord{
			progressRow("lesson-1", "one", 0, "module-1", 0, 1, 1, 1, "lesson-1-v1", 1, now),
		},
		activityDays: []progress.ActivityDayRecord{
			{Date: time.Date(2026, 7, 14, 0, 0, 0, 0, time.UTC), ActiveSeconds: 120, LastActivityAt: time.Date(2026, 7, 14, 9, 0, 0, 0, time.UTC)},
			{Date: time.Date(2026, 7, 15, 0, 0, 0, 0, time.UTC), ActiveSeconds: 1800, LastActivityAt: time.Date(2026, 7, 15, 9, 0, 0, 0, time.UTC)},
			{Date: time.Date(2026, 7, 16, 0, 0, 0, 0, time.UTC), ActiveSeconds: 1800, LastActivityAt: time.Date(2026, 7, 16, 9, 0, 0, 0, time.UTC)},
		},
		lifetime: progress.LifetimeCounts{CompletedTasks: 1, CompletedLessons: 1},
	}
	service := progress.NewService(store, func() time.Time { return now })
	overview, err := service.Overview(t.Context(), "student-1", 120)
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}
	activity := overview.Activity
	if activity.TotalActiveSeconds != 3720 || activity.CurrentStreakDays != 3 || activity.LongestStreakDays != 3 || activity.TodayActive {
		t.Fatalf("activity = %+v", activity)
	}
	if !activity.LastActivityAt.Equal(time.Date(2026, 7, 16, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("last activity = %v", activity.LastActivityAt)
	}
	if len(activity.Calendar) != 42 || activity.Calendar[41].Date != "2026-07-17" || activity.Calendar[40].ActiveSeconds != 1800 {
		t.Fatalf("calendar tail = %+v", activity.Calendar[len(activity.Calendar)-2:])
	}
	for _, achievement := range overview.Achievements {
		if !achievement.Unlocked {
			t.Fatalf("achievement not unlocked = %+v", achievement)
		}
	}
}

func TestOverviewCurrentStreakExpiresOnlyAfterFullMissedLocalDay(t *testing.T) {
	today := time.Date(2026, 7, 16, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		last time.Time
		want int
	}{
		{name: "today", last: today, want: 1},
		{name: "yesterday grace", last: today.AddDate(0, 0, -1), want: 1},
		{name: "stale", last: today.AddDate(0, 0, -2), want: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &progressStoreStub{
				rows:         []progress.LessonRecord{progressRow("lesson-1", "one", 0, "module-1", 0, 0, 0, 0, "", 0, time.Time{})},
				activityDays: []progress.ActivityDayRecord{{Date: test.last, LastActivityAt: test.last}},
			}
			overview, err := progress.NewService(store, func() time.Time { return today.Add(12 * time.Hour) }).Overview(t.Context(), "student-1", 0)
			if err != nil {
				t.Fatalf("Overview() error = %v", err)
			}
			if overview.Activity.CurrentStreakDays != test.want {
				t.Fatalf("current streak = %d, want %d", overview.Activity.CurrentStreakDays, test.want)
			}
		})
	}
}

func TestRecordActivityUsesInjectedClockLocalDateAndReturnsFreshOverview(t *testing.T) {
	now := time.Date(2026, 7, 16, 23, 45, 0, 0, time.UTC)
	store := &progressStoreStub{rows: []progress.LessonRecord{
		progressRow("lesson-1", "one", 0, "module-1", 0, 0, 0, 0, "", 0, time.Time{}),
	}}
	service := progress.NewService(store, func() time.Time { return now })
	if _, err := service.RecordActivity(t.Context(), "student-1", 61, 0); !errors.Is(err, progress.ErrInvalid) {
		t.Fatalf("RecordActivity(too many seconds) error = %v", err)
	}
	if _, err := service.RecordActivity(t.Context(), "student-1", 30, -841); !errors.Is(err, progress.ErrInvalid) {
		t.Fatalf("RecordActivity(invalid offset) error = %v", err)
	}
	if _, err := service.RecordActivity(t.Context(), "student-1", 30, 120); err != nil {
		t.Fatalf("RecordActivity() error = %v", err)
	}
	if store.heartbeat.Subject != "student-1" || store.heartbeat.ActiveSeconds != 30 || !store.heartbeat.At.Equal(now) || store.heartbeat.LocalDate.Format(time.DateOnly) != "2026-07-17" {
		t.Fatalf("heartbeat = %+v", store.heartbeat)
	}
	recordFailure := errors.New("activity unavailable")
	store.recordErr = recordFailure
	if _, err := service.RecordActivity(t.Context(), "student-1", 30, 120); !errors.Is(err, recordFailure) {
		t.Fatalf("RecordActivity(store error) = %v", err)
	}
}

func TestOverviewPropagatesActivityAndLifetimeReadFailures(t *testing.T) {
	row := progressRow("lesson-1", "one", 0, "module-1", 0, 0, 0, 0, "", 0, time.Time{})
	activityFailure := errors.New("activity read failed")
	store := &progressStoreStub{rows: []progress.LessonRecord{row}, activityErr: activityFailure}
	if _, err := newProgressService(store).Overview(t.Context(), "student-1", 0); !errors.Is(err, activityFailure) {
		t.Fatalf("Overview(activity error) = %v", err)
	}
	lifetimeFailure := errors.New("lifetime read failed")
	store.activityErr = nil
	store.lifetimeErr = lifetimeFailure
	if _, err := newProgressService(store).Overview(t.Context(), "student-1", 0); !errors.Is(err, lifetimeFailure) {
		t.Fatalf("Overview(lifetime error) = %v", err)
	}
}

func TestCreditedActivitySecondsCapsClientClaimByServerElapsed(t *testing.T) {
	base := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		requested int
		elapsed   time.Duration
		want      int
	}{
		{name: "requested", requested: 20, elapsed: 30 * time.Second, want: 20},
		{name: "server elapsed", requested: 60, elapsed: 5 * time.Second, want: 5},
		{name: "per heartbeat cap", requested: 60, elapsed: 80 * time.Second, want: 60},
		{name: "long gap resets anchor", requested: 60, elapsed: 91 * time.Second, want: 0},
		{name: "same instant", requested: 60, elapsed: 0, want: 0},
		{name: "clock moved backwards", requested: 60, elapsed: -time.Second, want: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := progress.CreditedActivitySeconds(base, base.Add(test.elapsed), test.requested); got != test.want {
				t.Fatalf("CreditedActivitySeconds() = %d, want %d", got, test.want)
			}
		})
	}
}

func progressRow(
	lessonID string,
	slug string,
	lessonPosition int,
	moduleID string,
	modulePosition int,
	required int,
	completed int,
	active int,
	completedVersionID string,
	completedVersionNumber int,
	completedAt time.Time,
) progress.LessonRecord {
	return progress.LessonRecord{
		CourseID: "course", CourseSlug: "go-backend", CourseTitle: "Go Backend",
		SectionID: "section", SectionTitle: "Раздел", SectionPosition: 0,
		ModuleID: moduleID, ModuleTitle: moduleID, ModulePosition: modulePosition,
		LessonID: lessonID, LessonSlug: slug, LessonTitle: lessonID, LessonPosition: lessonPosition,
		LessonVersionID: lessonID + "-v1", LessonVersionNumber: 1,
		CompletedLessonVersionID: completedVersionID, CompletedVersionNumber: completedVersionNumber,
		CompletedAt: completedAt, RequiredTasks: required, CompletedTasks: completed, ActiveTasks: active,
	}
}

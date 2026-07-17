package progress

import (
	"sort"
	"time"
)

const (
	MinTimezoneOffsetMinutes = -14 * 60
	MaxTimezoneOffsetMinutes = 14 * 60
	MaxHeartbeatSeconds      = 60
	MaxHeartbeatGap          = 90 * time.Second
	activityCalendarDays     = 42
)

type ActivityHeartbeat struct {
	Subject       string
	ActiveSeconds int
	At            time.Time
	LocalDate     time.Time
}

type ActivityDayRecord struct {
	Date           time.Time
	ActiveSeconds  int
	LastActivityAt time.Time
}

type LifetimeCounts struct {
	CompletedTasks   int
	CompletedLessons int
}

type ActivityDay struct {
	Date          string
	ActiveSeconds int
}

type Activity struct {
	TotalActiveSeconds int64
	LastActivityAt     time.Time
	CurrentStreakDays  int
	LongestStreakDays  int
	TodayActive        bool
	Calendar           []ActivityDay
}

type AchievementCode string

const (
	AchievementFirstTask      AchievementCode = "first_task"
	AchievementFirstLesson    AchievementCode = "first_lesson"
	AchievementThreeDayStreak AchievementCode = "three_day_streak"
	AchievementActiveHour     AchievementCode = "active_hour"
)

type Achievement struct {
	Code     AchievementCode
	Unlocked bool
	Current  int64
	Target   int64
}

// CreditedActivitySeconds caps a client-reported visible interval by server time.
func CreditedActivitySeconds(previous, current time.Time, requested int) int {
	serverElapsed := current.Sub(previous)
	if requested <= 0 || serverElapsed <= 0 || serverElapsed > MaxHeartbeatGap {
		return 0
	}
	allowed := int(serverElapsed / time.Second)
	if allowed > MaxHeartbeatSeconds {
		allowed = MaxHeartbeatSeconds
	}
	if requested < allowed {
		return requested
	}
	return allowed
}

func validTimezoneOffset(offset int) bool {
	return offset >= MinTimezoneOffsetMinutes && offset <= MaxTimezoneOffsetMinutes
}

func localDate(at time.Time, offsetMinutes int) time.Time {
	local := at.In(time.FixedZone("browser", offsetMinutes*60))
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

func buildActivity(
	now time.Time,
	timezoneOffsetMinutes int,
	records []ActivityDayRecord,
	lifetime LifetimeCounts,
) (Activity, []Achievement) {
	records = append([]ActivityDayRecord(nil), records...)
	sort.Slice(records, func(left, right int) bool { return records[left].Date.Before(records[right].Date) })

	byDate := make(map[string]ActivityDayRecord, len(records))
	activity := Activity{Calendar: make([]ActivityDay, 0, activityCalendarDays)}
	uniqueDates := make([]time.Time, 0, len(records))
	for _, record := range records {
		date := normalizeDate(record.Date)
		key := date.Format(time.DateOnly)
		if _, exists := byDate[key]; !exists {
			uniqueDates = append(uniqueDates, date)
		}
		byDate[key] = record
		activity.TotalActiveSeconds += int64(record.ActiveSeconds)
		if record.LastActivityAt.After(activity.LastActivityAt) {
			activity.LastActivityAt = record.LastActivityAt
		}
	}

	today := localDate(now, timezoneOffsetMinutes)
	activity.TodayActive = hasActivityDate(byDate, today)
	activity.LongestStreakDays = longestStreak(uniqueDates)
	activity.CurrentStreakDays = currentStreak(byDate, today)
	start := today.AddDate(0, 0, -(activityCalendarDays - 1))
	for index := 0; index < activityCalendarDays; index++ {
		date := start.AddDate(0, 0, index)
		record := byDate[date.Format(time.DateOnly)]
		activity.Calendar = append(activity.Calendar, ActivityDay{
			Date: date.Format(time.DateOnly), ActiveSeconds: record.ActiveSeconds,
		})
	}

	achievements := []Achievement{
		achievement(AchievementFirstTask, int64(lifetime.CompletedTasks), 1),
		achievement(AchievementFirstLesson, int64(lifetime.CompletedLessons), 1),
		achievement(AchievementThreeDayStreak, int64(activity.LongestStreakDays), 3),
		achievement(AchievementActiveHour, activity.TotalActiveSeconds, 60*60),
	}
	return activity, achievements
}

func normalizeDate(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
}

func hasActivityDate(records map[string]ActivityDayRecord, date time.Time) bool {
	_, exists := records[date.Format(time.DateOnly)]
	return exists
}

func longestStreak(dates []time.Time) int {
	longest, current := 0, 0
	var previous time.Time
	for _, date := range dates {
		if !previous.IsZero() && date.Equal(previous) {
			continue
		}
		if !previous.IsZero() && date.Equal(previous.AddDate(0, 0, 1)) {
			current++
		} else {
			current = 1
		}
		if current > longest {
			longest = current
		}
		previous = date
	}
	return longest
}

func currentStreak(records map[string]ActivityDayRecord, today time.Time) int {
	anchor := today
	if !hasActivityDate(records, anchor) {
		anchor = today.AddDate(0, 0, -1)
		if !hasActivityDate(records, anchor) {
			return 0
		}
	}
	streak := 0
	for hasActivityDate(records, anchor) {
		streak++
		anchor = anchor.AddDate(0, 0, -1)
	}
	return streak
}

func achievement(code AchievementCode, current, target int64) Achievement {
	return Achievement{Code: code, Unlocked: current >= target, Current: current, Target: target}
}

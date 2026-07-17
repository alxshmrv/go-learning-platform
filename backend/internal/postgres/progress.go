package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"platform/backend/internal/dbsql"
	"platform/backend/internal/progress"
)

type ProgressRepository struct {
	pool *pgxpool.Pool
}

func NewProgressRepository(pool *pgxpool.Pool) *ProgressRepository {
	return &ProgressRepository{pool: pool}
}

func (repository *ProgressRepository) ListProgressLessonRows(
	ctx context.Context,
	subject string,
) ([]progress.LessonRecord, error) {
	rows, err := dbsql.New(repository.pool).ListProgressLessonRows(ctx, subject)
	if err != nil {
		return nil, fmt.Errorf("list progress lessons: %w", err)
	}
	records := make([]progress.LessonRecord, len(rows))
	for index, row := range rows {
		records[index] = progress.LessonRecord{
			CourseID: row.CourseID, CourseSlug: row.CourseSlug, CourseTitle: row.CourseTitle,
			SectionID: row.SectionID, SectionTitle: row.SectionTitle, SectionPosition: int(row.SectionPosition),
			ModuleID: row.ModuleID, ModuleTitle: row.ModuleTitle, ModulePosition: int(row.ModulePosition),
			LessonID: row.LessonID, LessonSlug: row.LessonSlug, LessonPosition: int(row.LessonPosition),
			LessonVersionID: row.LessonVersionID, LessonVersionNumber: int(row.VersionNumber.Int32),
			LessonTitle: row.LessonTitle, LessonSummary: row.LessonSummary,
			CompletedLessonVersionID: row.CompletedLessonVersionID.String,
			CompletedVersionNumber:   int(row.CompletedVersionNumber.Int32),
			CompletedAt:              row.CompletedAt.Time,
			RequiredTasks:            int(row.RequiredTasks), CompletedTasks: int(row.CompletedTasks),
			ActiveTasks: int(row.ActiveTasks), Attempts: int(row.Attempts),
			CompletedAfterSolution: int(row.CompletedAfterSolution),
		}
	}
	return records, nil
}

func (repository *ProgressRepository) ListActivityDays(
	ctx context.Context,
	subject string,
) ([]progress.ActivityDayRecord, error) {
	rows, err := dbsql.New(repository.pool).ListActivityDays(ctx, subject)
	if err != nil {
		return nil, fmt.Errorf("list learning activity days: %w", err)
	}
	records := make([]progress.ActivityDayRecord, len(rows))
	for index, row := range rows {
		if !row.ActivityDate.Valid || !row.LastActivityAt.Valid {
			return nil, fmt.Errorf("list learning activity days: invalid persisted timestamp")
		}
		records[index] = progress.ActivityDayRecord{
			Date: row.ActivityDate.Time, ActiveSeconds: int(row.ActiveSeconds),
			LastActivityAt: row.LastActivityAt.Time,
		}
	}
	return records, nil
}

func (repository *ProgressRepository) GetLifetimeCounts(
	ctx context.Context,
	subject string,
) (progress.LifetimeCounts, error) {
	row, err := dbsql.New(repository.pool).GetLifetimeProgressCounts(ctx, subject)
	if err != nil {
		return progress.LifetimeCounts{}, fmt.Errorf("get lifetime progress counts: %w", err)
	}
	return progress.LifetimeCounts{
		CompletedTasks: int(row.CompletedTasks), CompletedLessons: int(row.CompletedLessons),
	}, nil
}

func (repository *ProgressRepository) RecordActivity(
	ctx context.Context,
	heartbeat progress.ActivityHeartbeat,
) error {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin learning activity heartbeat: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)
	heartbeatAt := pgtype.Timestamptz{Time: heartbeat.At, Valid: true}
	previous, err := queries.LockActivityState(ctx, dbsql.LockActivityStateParams{
		UserSub: heartbeat.Subject, HeartbeatAt: heartbeatAt,
	})
	if err != nil {
		return fmt.Errorf("lock learning activity state: %w", err)
	}
	credited := progress.CreditedActivitySeconds(previous.Time, heartbeat.At, heartbeat.ActiveSeconds)
	if _, err := queries.AdvanceActivityState(ctx, dbsql.AdvanceActivityStateParams{
		UserSub: heartbeat.Subject, HeartbeatAt: heartbeatAt,
	}); err != nil {
		return fmt.Errorf("advance learning activity state: %w", err)
	}
	if _, err := queries.UpsertActivityDay(ctx, dbsql.UpsertActivityDayParams{
		UserSub:       heartbeat.Subject,
		ActivityDate:  pgtype.Date{Time: heartbeat.LocalDate, Valid: true},
		ActiveSeconds: int32(credited),
		ActivityAt:    heartbeatAt,
	}); err != nil {
		return fmt.Errorf("upsert learning activity day: %w", err)
	}
	return commitProgressTransaction(ctx, tx)
}

func (repository *ProgressRepository) CompleteLesson(
	ctx context.Context,
	subject string,
	lessonID string,
	lessonVersionID string,
) error {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin lesson completion: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)

	if _, err := queries.LockProgressLesson(ctx, lessonID); errors.Is(err, pgx.ErrNoRows) {
		return progress.ErrLessonNotFound
	} else if err != nil {
		return fmt.Errorf("lock progress lesson: %w", err)
	}
	if _, err := queries.GetLessonCompletion(ctx, dbsql.GetLessonCompletionParams{
		UserSub: subject, LessonID: lessonID,
	}); err == nil {
		return commitProgressTransaction(ctx, tx)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read lesson completion: %w", err)
	}

	published, err := queries.GetLatestPublishedLessonForProgress(ctx, lessonID)
	if errors.Is(err, pgx.ErrNoRows) {
		return progress.ErrLessonNotFound
	}
	if err != nil {
		return fmt.Errorf("read latest published lesson for completion: %w", err)
	}
	if published.ID != lessonVersionID {
		return progress.ErrVersionConflict
	}
	counts, err := queries.GetLessonTaskCompletionCounts(ctx, dbsql.GetLessonTaskCompletionCountsParams{
		UserSub: subject, LessonVersionID: published.ID,
	})
	if err != nil {
		return fmt.Errorf("read lesson task completion: %w", err)
	}
	if counts.CompletedTasks != counts.RequiredTasks {
		return progress.ErrCompletionNotReady
	}
	if _, err := queries.CreateLessonCompletion(ctx, dbsql.CreateLessonCompletionParams{
		UserSub: subject, LessonID: lessonID, CompletedLessonVersionID: published.ID,
	}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("create lesson completion: %w", err)
	}
	return commitProgressTransaction(ctx, tx)
}

func commitProgressTransaction(ctx context.Context, tx pgx.Tx) error {
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit progress transaction: %w", err)
	}
	return nil
}

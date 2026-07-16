package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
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
		return commitLessonCompletion(ctx, tx)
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
	return commitLessonCompletion(ctx, tx)
}

func commitLessonCompletion(ctx context.Context, tx pgx.Tx) error {
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit lesson completion: %w", err)
	}
	return nil
}

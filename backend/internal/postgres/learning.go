package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"platform/backend/internal/dbsql"
	"platform/backend/internal/learning"
)

type LearningRepository struct {
	pool *pgxpool.Pool
}

func NewLearningRepository(pool *pgxpool.Pool) *LearningRepository {
	return &LearningRepository{pool: pool}
}

func (repository *LearningRepository) PublishedCourse(ctx context.Context) (learning.Course, error) {
	rows, err := dbsql.New(repository.pool).ListPublishedCourseRows(ctx)
	if err != nil {
		return learning.Course{}, fmt.Errorf("list published course: %w", err)
	}
	if len(rows) == 0 {
		return learning.Course{}, learning.ErrNotFound
	}

	course := learning.Course{ID: rows[0].CourseID, Slug: rows[0].CourseSlug, Title: rows[0].CourseTitle}
	for _, row := range rows {
		if row.CourseID != course.ID {
			return learning.Course{}, fmt.Errorf("list published course: multiple courses violate the singleton invariant")
		}
		section := ensureSection(&course, row.SectionID, row.SectionTitle, int(row.SectionPosition))
		module := ensureModule(section, row.ModuleID, row.ModuleTitle, int(row.ModulePosition))
		module.Lessons = append(module.Lessons, learning.LessonSummary{
			ID:                     row.LessonID,
			Slug:                   row.LessonSlug,
			Position:               int(row.LessonPosition),
			Title:                  row.LessonTitle,
			Summary:                row.LessonSummary,
			PublishedVersionNumber: int(row.VersionNumber.Int32),
		})
	}
	return course, nil
}

func (repository *LearningRepository) AdminCourse(ctx context.Context) (learning.Course, error) {
	rows, err := dbsql.New(repository.pool).ListAdminCourseRows(ctx)
	if err != nil {
		return learning.Course{}, fmt.Errorf("list admin course: %w", err)
	}
	if len(rows) == 0 {
		return learning.Course{}, learning.ErrNotFound
	}

	course := learning.Course{ID: rows[0].CourseID, Slug: rows[0].CourseSlug, Title: rows[0].CourseTitle}
	for _, row := range rows {
		if row.CourseID != course.ID {
			return learning.Course{}, fmt.Errorf("list admin course: multiple courses violate the singleton invariant")
		}
		section := ensureSection(&course, row.SectionID, row.SectionTitle, int(row.SectionPosition))
		module := ensureModule(section, row.ModuleID, row.ModuleTitle, int(row.ModulePosition))
		module.Lessons = append(module.Lessons, learning.LessonSummary{
			ID:                     row.LessonID,
			Slug:                   row.LessonSlug,
			Position:               int(row.LessonPosition),
			Title:                  row.WorkingTitle,
			Summary:                row.WorkingSummary,
			PublishedVersionNumber: optionalInt(row.PublishedVersionNumber),
			WorkingStatus:          learning.VersionStatus(row.WorkingStatus),
			WorkingRevision:        row.WorkingRevision,
		})
	}
	return course, nil
}

func ensureSection(course *learning.Course, id, title string, position int) *learning.Section {
	if len(course.Sections) == 0 || course.Sections[len(course.Sections)-1].ID != id {
		course.Sections = append(course.Sections, learning.Section{ID: id, Title: title, Position: position})
	}
	return &course.Sections[len(course.Sections)-1]
}

func ensureModule(section *learning.Section, id, title string, position int) *learning.Module {
	if len(section.Modules) == 0 || section.Modules[len(section.Modules)-1].ID != id {
		section.Modules = append(section.Modules, learning.Module{ID: id, Title: title, Position: position})
	}
	return &section.Modules[len(section.Modules)-1]
}

func (repository *LearningRepository) PublishedLesson(ctx context.Context, slug string) (learning.LessonDocument, error) {
	queries := dbsql.New(repository.pool)
	row, err := queries.GetPublishedLessonBySlug(ctx, slug)
	if err != nil {
		return learning.LessonDocument{}, mapLearningQueryError("get published lesson", err)
	}
	return publishedDocument(ctx, queries, row.LessonID, row.LessonSlug, row.LessonVersionID, row.VersionNumber, row.Title, row.Summary, row.PublishedAt)
}

func (repository *LearningRepository) PublishedLessonVersion(ctx context.Context, lessonID string, version int) (learning.LessonDocument, error) {
	queries := dbsql.New(repository.pool)
	row, err := queries.GetPublishedLessonVersion(ctx, dbsql.GetPublishedLessonVersionParams{
		ID: lessonID, VersionNumber: pgtype.Int4{Int32: int32(version), Valid: true},
	})
	if err != nil {
		return learning.LessonDocument{}, mapLearningQueryError("get published lesson version", err)
	}
	return publishedDocument(ctx, queries, row.LessonID, row.LessonSlug, row.LessonVersionID, row.VersionNumber, row.Title, row.Summary, row.PublishedAt)
}

func publishedDocument(
	ctx context.Context,
	queries *dbsql.Queries,
	lessonID string,
	slug string,
	versionID string,
	versionNumber pgtype.Int4,
	title string,
	summary string,
	publishedAt pgtype.Timestamptz,
) (learning.LessonDocument, error) {
	blocks, err := queries.ListLessonBlocks(ctx, versionID)
	if err != nil {
		return learning.LessonDocument{}, fmt.Errorf("list published lesson blocks: %w", err)
	}
	return learning.LessonDocument{
		LessonID:      lessonID,
		Slug:          slug,
		VersionID:     versionID,
		Status:        learning.StatusPublished,
		VersionNumber: optionalInt(versionNumber),
		Title:         title,
		Summary:       summary,
		PublishedAt:   publishedAt.Time,
		Blocks:        mapLessonBlocks(blocks),
	}, nil
}

func (repository *LearningRepository) WorkingLesson(ctx context.Context, lessonID string) (learning.LessonDocument, error) {
	return workingDocument(ctx, dbsql.New(repository.pool), lessonID)
}

func workingDocument(ctx context.Context, queries *dbsql.Queries, lessonID string) (learning.LessonDocument, error) {
	row, err := queries.GetWorkingLesson(ctx, lessonID)
	if err != nil {
		return learning.LessonDocument{}, mapLearningQueryError("get lesson working copy", err)
	}
	blocks, err := queries.ListLessonBlocks(ctx, row.LessonVersionID)
	if err != nil {
		return learning.LessonDocument{}, fmt.Errorf("list lesson working blocks: %w", err)
	}
	return learning.LessonDocument{
		LessonID:               row.LessonID,
		Slug:                   row.LessonSlug,
		VersionID:              row.LessonVersionID,
		Status:                 learning.VersionStatus(row.Status),
		PublishedVersionNumber: optionalInt(row.PublishedVersionNumber),
		Revision:               row.Revision,
		Title:                  row.Title,
		Summary:                row.Summary,
		Blocks:                 mapLessonBlocks(blocks),
	}, nil
}

func (repository *LearningRepository) UpdateWorkingLesson(
	ctx context.Context,
	lessonID string,
	expectedRevision int32,
	title string,
	summary string,
	blocks []learning.Block,
) (learning.LessonDocument, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return learning.LessonDocument{}, fmt.Errorf("begin lesson draft update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)

	updated, err := queries.UpdateWorkingLesson(ctx, dbsql.UpdateWorkingLessonParams{
		LessonID: lessonID, Revision: expectedRevision, Title: title, Summary: summary,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return learning.LessonDocument{}, learning.ErrConflict
	}
	if err != nil {
		return learning.LessonDocument{}, fmt.Errorf("update lesson working metadata: %w", err)
	}
	if err := replaceBlocks(ctx, queries, updated.ID, blocks); err != nil {
		return learning.LessonDocument{}, err
	}

	document, err := workingDocument(ctx, queries, lessonID)
	if err != nil {
		return learning.LessonDocument{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return learning.LessonDocument{}, fmt.Errorf("commit lesson draft update: %w", err)
	}
	return document, nil
}

func (repository *LearningRepository) MarkPreview(ctx context.Context, lessonID string, expectedRevision int32) (learning.LessonDocument, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return learning.LessonDocument{}, fmt.Errorf("begin lesson preview: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)

	if _, err := queries.MarkWorkingLessonPreview(ctx, dbsql.MarkWorkingLessonPreviewParams{
		LessonID: lessonID, Revision: expectedRevision,
	}); errors.Is(err, pgx.ErrNoRows) {
		return learning.LessonDocument{}, learning.ErrConflict
	} else if err != nil {
		return learning.LessonDocument{}, fmt.Errorf("mark lesson preview: %w", err)
	}
	document, err := workingDocument(ctx, queries, lessonID)
	if err != nil {
		return learning.LessonDocument{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return learning.LessonDocument{}, fmt.Errorf("commit lesson preview: %w", err)
	}
	return document, nil
}

func (repository *LearningRepository) Publish(ctx context.Context, lessonID string, expectedRevision int32) (learning.LessonDocument, learning.LessonDocument, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("begin lesson publish: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)

	if _, err := queries.LockLesson(ctx, lessonID); errors.Is(err, pgx.ErrNoRows) {
		return learning.LessonDocument{}, learning.LessonDocument{}, learning.ErrNotFound
	} else if err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("lock lesson: %w", err)
	}
	working, err := queries.GetWorkingLessonForUpdate(ctx, dbsql.GetWorkingLessonForUpdateParams{
		ID: lessonID, Revision: expectedRevision,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return learning.LessonDocument{}, learning.LessonDocument{}, learning.ErrConflict
	}
	if err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("lock lesson working copy: %w", err)
	}
	if learning.VersionStatus(working.Status) != learning.StatusPreview {
		return learning.LessonDocument{}, learning.LessonDocument{}, learning.ErrInvalidState
	}

	blocks, err := queries.ListLessonBlocks(ctx, working.LessonVersionID)
	if err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("list preview blocks: %w", err)
	}
	nextVersion, err := queries.NextPublishedLessonVersion(ctx, lessonID)
	if err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("select next lesson version: %w", err)
	}
	publishedVersionID, err := randomContentID("lesson-version")
	if err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, err
	}
	if err := queries.CreatePublishingLessonVersion(ctx, dbsql.CreatePublishingLessonVersionParams{
		ID:             publishedVersionID,
		LessonID:       lessonID,
		VersionNumber:  pgtype.Int4{Int32: nextVersion, Valid: true},
		Title:          working.Title,
		Summary:        working.Summary,
		SourceRevision: pgtype.Int4{Int32: working.Revision, Valid: true},
	}); err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("create publishing lesson version: %w", err)
	}
	for _, block := range blocks {
		blockID, idErr := randomContentID("lesson-block")
		if idErr != nil {
			return learning.LessonDocument{}, learning.LessonDocument{}, idErr
		}
		if err := queries.CreateLessonBlock(ctx, dbsql.CreateLessonBlockParams{
			ID:              blockID,
			LessonVersionID: publishedVersionID,
			Position:        block.Position,
			Kind:            block.Kind,
			Title:           block.Title,
			Body:            block.Body,
			Language:        block.Language,
			CalloutTone:     block.CalloutTone,
		}); err != nil {
			return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("copy published lesson block: %w", err)
		}
	}
	if _, err := queries.FinishPublishingLessonVersion(ctx, publishedVersionID); err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("finish lesson publication: %w", err)
	}
	if _, err := queries.ResetWorkingLessonAfterPublish(ctx, working.LessonVersionID); err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("reset lesson working copy: %w", err)
	}

	publishedRow, err := queries.GetPublishedLessonVersion(ctx, dbsql.GetPublishedLessonVersionParams{
		ID: lessonID, VersionNumber: pgtype.Int4{Int32: nextVersion, Valid: true},
	})
	if err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("read published lesson: %w", err)
	}
	published, err := publishedDocument(ctx, queries, publishedRow.LessonID, publishedRow.LessonSlug, publishedRow.LessonVersionID, publishedRow.VersionNumber, publishedRow.Title, publishedRow.Summary, publishedRow.PublishedAt)
	if err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, err
	}
	workingAfterPublish, err := workingDocument(ctx, queries, lessonID)
	if err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return learning.LessonDocument{}, learning.LessonDocument{}, fmt.Errorf("commit lesson publication: %w", err)
	}
	return published, workingAfterPublish, nil
}

func replaceBlocks(ctx context.Context, queries *dbsql.Queries, versionID string, blocks []learning.Block) error {
	if err := queries.DeleteLessonBlocks(ctx, versionID); err != nil {
		return fmt.Errorf("delete lesson working blocks: %w", err)
	}
	for _, block := range blocks {
		blockID, err := randomContentID("lesson-block")
		if err != nil {
			return err
		}
		if err := queries.CreateLessonBlock(ctx, dbsql.CreateLessonBlockParams{
			ID:              blockID,
			LessonVersionID: versionID,
			Position:        int32(block.Position),
			Kind:            string(block.Kind),
			Title:           optionalText(block.Title),
			Body:            block.Body,
			Language:        optionalText(block.Language),
			CalloutTone:     optionalText(string(block.CalloutTone)),
		}); err != nil {
			return fmt.Errorf("create lesson working block: %w", err)
		}
	}
	return nil
}

func mapLessonBlocks(rows []dbsql.LessonBlock) []learning.Block {
	blocks := make([]learning.Block, len(rows))
	for index, row := range rows {
		blocks[index] = learning.Block{
			ID:          row.ID,
			Position:    int(row.Position),
			Kind:        learning.BlockKind(row.Kind),
			Title:       row.Title.String,
			Body:        row.Body,
			Language:    row.Language.String,
			CalloutTone: learning.CalloutTone(row.CalloutTone.String),
		}
	}
	return blocks
}

func optionalText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func optionalInt(value pgtype.Int4) int {
	if !value.Valid {
		return 0
	}
	return int(value.Int32)
}

func randomContentID(prefix string) (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", fmt.Errorf("generate %s id: %w", prefix, err)
	}
	return prefix + "-" + hex.EncodeToString(value[:]), nil
}

func mapLearningQueryError(operation string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return learning.ErrNotFound
	}
	return fmt.Errorf("%s: %w", operation, err)
}

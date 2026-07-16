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
	"platform/backend/internal/practice"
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
	return adminCourse(ctx, dbsql.New(repository.pool))
}

func adminCourse(ctx context.Context, queries *dbsql.Queries) (learning.Course, error) {
	rows, err := queries.ListAdminCourseRows(ctx)
	if err != nil {
		return learning.Course{}, fmt.Errorf("list admin course: %w", err)
	}
	if len(rows) == 0 {
		return learning.Course{}, learning.ErrNotFound
	}

	course := learning.Course{ID: rows[0].CourseID, Slug: rows[0].CourseSlug, Title: rows[0].CourseTitle, Revision: rows[0].CourseRevision}
	for _, row := range rows {
		if row.CourseID != course.ID {
			return learning.Course{}, fmt.Errorf("list admin course: multiple courses violate the singleton invariant")
		}
		if !row.SectionID.Valid {
			continue
		}
		section := ensureSection(&course, row.SectionID.String, row.SectionTitle.String, optionalPosition(row.SectionPosition))
		if !row.ModuleID.Valid {
			continue
		}
		module := ensureModule(section, row.ModuleID.String, row.ModuleTitle.String, optionalPosition(row.ModulePosition))
		if !row.LessonID.Valid {
			continue
		}
		module.Lessons = append(module.Lessons, learning.LessonSummary{
			ID:                     row.LessonID.String,
			Slug:                   row.LessonSlug.String,
			Position:               optionalPosition(row.LessonPosition),
			Title:                  row.WorkingTitle.String,
			Summary:                row.WorkingSummary.String,
			PublishedVersionNumber: optionalInt(row.PublishedVersionNumber),
			WorkingStatus:          learning.VersionStatus(row.WorkingStatus.String),
			WorkingRevision:        optionalInt32(row.WorkingRevision),
		})
	}
	return course, nil
}

func (repository *LearningRepository) UpdateCourseTree(ctx context.Context, expectedRevision int32, requested learning.Course) (learning.Course, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return learning.Course{}, fmt.Errorf("begin course tree update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)

	current, err := adminCourse(ctx, queries)
	if err != nil {
		return learning.Course{}, err
	}
	if _, err := queries.UpdateCourseTreeRevision(ctx, dbsql.UpdateCourseTreeRevisionParams{
		ID: current.ID, Title: requested.Title, Revision: expectedRevision,
	}); errors.Is(err, pgx.ErrNoRows) {
		return learning.Course{}, learning.ErrTreeConflict
	} else if err != nil {
		return learning.Course{}, fmt.Errorf("update course tree revision: %w", err)
	}
	if !sameExistingTree(current, requested) {
		return learning.Course{}, learning.ErrInvalidTree
	}
	if err := shiftCourseTree(ctx, queries, current.ID); err != nil {
		return learning.Course{}, err
	}
	if err := writeCourseTree(ctx, queries, current, requested); err != nil {
		return learning.Course{}, err
	}

	updated, err := adminCourse(ctx, queries)
	if err != nil {
		return learning.Course{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return learning.Course{}, fmt.Errorf("commit course tree update: %w", err)
	}
	return updated, nil
}

func sameExistingTree(current, requested learning.Course) bool {
	currentSections, currentModules, currentLessons := treeIdentity(current)
	requestedSections, requestedModules, requestedLessons := treeIdentity(requested)
	if !sameStringSet(currentSections, requestedSections) || !sameStringSet(currentModules, requestedModules) || !sameStringSet(currentLessons, requestedLessons) {
		return false
	}
	currentSlugs := make(map[string]string, len(currentLessons))
	for _, section := range current.Sections {
		for _, module := range section.Modules {
			for _, lesson := range module.Lessons {
				currentSlugs[lesson.ID] = lesson.Slug
			}
		}
	}
	for _, section := range requested.Sections {
		for _, module := range section.Modules {
			for _, lesson := range module.Lessons {
				if lesson.ID != "" && currentSlugs[lesson.ID] != lesson.Slug {
					return false
				}
			}
		}
	}
	return true
}

func treeIdentity(course learning.Course) (map[string]struct{}, map[string]struct{}, map[string]struct{}) {
	sections := make(map[string]struct{})
	modules := make(map[string]struct{})
	lessons := make(map[string]struct{})
	for _, section := range course.Sections {
		if section.ID != "" {
			sections[section.ID] = struct{}{}
		}
		for _, module := range section.Modules {
			if module.ID != "" {
				modules[module.ID] = struct{}{}
			}
			for _, lesson := range module.Lessons {
				if lesson.ID != "" {
					lessons[lesson.ID] = struct{}{}
				}
			}
		}
	}
	return sections, modules, lessons
}

func sameStringSet(left, right map[string]struct{}) bool {
	if len(left) != len(right) {
		return false
	}
	for value := range left {
		if _, exists := right[value]; !exists {
			return false
		}
	}
	return true
}

func shiftCourseTree(ctx context.Context, queries *dbsql.Queries, courseID string) error {
	if err := queries.ShiftLessonPositions(ctx, courseID); err != nil {
		return fmt.Errorf("shift lesson positions: %w", err)
	}
	if err := queries.ShiftCourseModulePositions(ctx, courseID); err != nil {
		return fmt.Errorf("shift module positions: %w", err)
	}
	if err := queries.ShiftCourseSectionPositions(ctx, courseID); err != nil {
		return fmt.Errorf("shift section positions: %w", err)
	}
	return nil
}

func writeCourseTree(ctx context.Context, queries *dbsql.Queries, current, requested learning.Course) error {
	for _, section := range requested.Sections {
		sectionID := section.ID
		if sectionID == "" {
			var err error
			sectionID, err = randomContentID("section")
			if err != nil {
				return err
			}
			if err := queries.CreateCourseSection(ctx, dbsql.CreateCourseSectionParams{
				ID: sectionID, CourseID: current.ID, Title: section.Title, Position: int32(section.Position),
			}); err != nil {
				return fmt.Errorf("create course section: %w", err)
			}
		} else if _, err := queries.UpdateCourseSection(ctx, dbsql.UpdateCourseSectionParams{
			ID: sectionID, Title: section.Title, Position: int32(section.Position),
		}); err != nil {
			return fmt.Errorf("update course section: %w", err)
		}

		for _, module := range section.Modules {
			moduleID := module.ID
			if moduleID == "" {
				var err error
				moduleID, err = randomContentID("module")
				if err != nil {
					return err
				}
				if err := queries.CreateCourseModule(ctx, dbsql.CreateCourseModuleParams{
					ID: moduleID, SectionID: sectionID, Title: module.Title, Position: int32(module.Position),
				}); err != nil {
					return fmt.Errorf("create course module: %w", err)
				}
			} else if _, err := queries.UpdateCourseModule(ctx, dbsql.UpdateCourseModuleParams{
				ID: moduleID, SectionID: sectionID, Title: module.Title, Position: int32(module.Position),
			}); err != nil {
				return fmt.Errorf("update course module: %w", err)
			}

			for _, lesson := range module.Lessons {
				if lesson.ID != "" {
					if _, err := queries.UpdateLessonPlacement(ctx, dbsql.UpdateLessonPlacementParams{
						ID: lesson.ID, ModuleID: moduleID, Position: int32(lesson.Position), Slug: lesson.Slug,
					}); err != nil {
						return fmt.Errorf("update lesson placement: %w", err)
					}
					continue
				}
				lessonID, err := randomContentID("lesson")
				if err != nil {
					return err
				}
				versionID, err := randomContentID("lesson-version")
				if err != nil {
					return err
				}
				if err := queries.CreateLesson(ctx, dbsql.CreateLessonParams{
					ID: lessonID, ModuleID: moduleID, Slug: lesson.Slug, Position: int32(lesson.Position),
				}); err != nil {
					return fmt.Errorf("create lesson: %w", err)
				}
				if err := queries.CreateWorkingLessonVersion(ctx, dbsql.CreateWorkingLessonVersionParams{
					ID: versionID, LessonID: lessonID, Title: lesson.Title, Summary: lesson.Summary,
				}); err != nil {
					return fmt.Errorf("create lesson working copy: %w", err)
				}
			}
		}
	}
	return nil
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
	mappedBlocks, err := mapWorkingLessonBlocks(ctx, queries, blocks)
	if err != nil {
		return learning.LessonDocument{}, err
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
		Blocks:                 mappedBlocks,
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
	if err := replaceBlocks(ctx, queries, lessonID, updated.ID, blocks); err != nil {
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
	publishedTasks := make(map[string]string)
	for _, block := range blocks {
		taskVersionID := ""
		if learning.BlockKind(block.Kind) == learning.BlockPractice {
			var exists bool
			taskVersionID, exists = publishedTasks[block.TaskID.String]
			if !exists {
				taskVersionID, err = publishPracticeTask(ctx, queries, lessonID, block.TaskID.String)
				if err != nil {
					return learning.LessonDocument{}, learning.LessonDocument{}, err
				}
				publishedTasks[block.TaskID.String] = taskVersionID
			}
		}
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
			AssetID:         block.AssetID,
			ImageAlt:        block.ImageAlt,
			VideoProvider:   block.VideoProvider,
			VideoID:         block.VideoID,
			TaskID:          block.TaskID,
			TaskVersionID:   optionalText(taskVersionID),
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

func replaceBlocks(ctx context.Context, queries *dbsql.Queries, lessonID, versionID string, blocks []learning.Block) error {
	for index := range blocks {
		if blocks[index].Kind != learning.BlockPractice {
			continue
		}
		if blocks[index].Task == nil {
			return fmt.Errorf("replace lesson blocks: practice block has no task configuration")
		}
		taskID, err := saveWorkingPracticeTask(ctx, queries, lessonID, blocks[index].TaskID, *blocks[index].Task)
		if err != nil {
			return err
		}
		blocks[index].TaskID = taskID
	}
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
			AssetID:         optionalText(block.AssetID),
			ImageAlt:        optionalText(block.ImageAlt),
			VideoProvider:   optionalText(block.VideoProvider),
			VideoID:         optionalText(block.VideoID),
			TaskID:          optionalText(block.TaskID),
		}); err != nil {
			return fmt.Errorf("create lesson working block: %w", err)
		}
	}
	return nil
}

func saveWorkingPracticeTask(ctx context.Context, queries *dbsql.Queries, lessonID, requestedTaskID string, task practice.TaskDraft) (string, error) {
	taskID := requestedTaskID
	versionID := ""
	if taskID == "" {
		var err error
		taskID, err = randomContentID("practice-task")
		if err != nil {
			return "", err
		}
		versionID, err = randomContentID("practice-task-version")
		if err != nil {
			return "", err
		}
		if err := queries.CreatePracticeTask(ctx, dbsql.CreatePracticeTaskParams{ID: taskID, LessonID: lessonID}); err != nil {
			return "", fmt.Errorf("create practice task: %w", err)
		}
		if err := queries.CreateWorkingPracticeTaskVersion(ctx, dbsql.CreateWorkingPracticeTaskVersionParams{
			ID: versionID, TaskID: taskID, Kind: string(task.Kind), Title: task.Title, Instructions: task.Instructions,
		}); err != nil {
			return "", fmt.Errorf("create working practice task: %w", err)
		}
	} else {
		working, err := queries.GetWorkingPracticeTask(ctx, taskID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && working.LessonID != lessonID) {
			return "", learning.ErrInvalidDraft
		}
		if err != nil {
			return "", fmt.Errorf("get working practice task: %w", err)
		}
		versionID = working.TaskVersionID
		if _, err := queries.UpdateWorkingPracticeTaskVersion(ctx, dbsql.UpdateWorkingPracticeTaskVersionParams{
			ID: versionID, Kind: string(task.Kind), Title: task.Title, Instructions: task.Instructions,
		}); err != nil {
			return "", fmt.Errorf("update working practice task: %w", err)
		}
	}
	if err := replacePracticeTaskChildren(ctx, queries, versionID, task.Files, task.HiddenChecks); err != nil {
		return "", err
	}
	return taskID, nil
}

func replacePracticeTaskChildren(ctx context.Context, queries *dbsql.Queries, versionID string, files []practice.FileTemplate, checks []practice.HiddenCheck) error {
	if err := queries.DeletePracticeTaskChecks(ctx, versionID); err != nil {
		return fmt.Errorf("delete working practice checks: %w", err)
	}
	if err := queries.DeletePracticeTaskFiles(ctx, versionID); err != nil {
		return fmt.Errorf("delete working practice files: %w", err)
	}
	return createPracticeTaskChildren(ctx, queries, versionID, files, checks)
}

func createPracticeTaskChildren(ctx context.Context, queries *dbsql.Queries, versionID string, files []practice.FileTemplate, checks []practice.HiddenCheck) error {
	for index, file := range files {
		id, err := randomContentID("practice-file")
		if err != nil {
			return err
		}
		if err := queries.CreatePracticeTaskFile(ctx, dbsql.CreatePracticeTaskFileParams{
			ID: id, TaskVersionID: versionID, Position: int32(index), Path: file.Path,
			Starter: file.Starter, Solution: file.Solution,
		}); err != nil {
			return fmt.Errorf("create practice task file: %w", err)
		}
	}
	for index, check := range checks {
		id, err := randomContentID("practice-check")
		if err != nil {
			return err
		}
		params := dbsql.CreatePracticeTaskCheckParams{
			ID: id, TaskVersionID: versionID, Position: int32(index), Kind: string(check.Kind),
		}
		if check.Kind == practice.CheckStdout {
			params.Stdin = requiredText(check.Stdin)
			params.ExpectedOutput = requiredText(check.ExpectedOutput)
		} else {
			params.FilePath = requiredText(check.Path)
			params.Source = requiredText(check.Source)
		}
		if err := queries.CreatePracticeTaskCheck(ctx, params); err != nil {
			return fmt.Errorf("create practice task check: %w", err)
		}
	}
	return nil
}

func publishPracticeTask(ctx context.Context, queries *dbsql.Queries, lessonID, taskID string) (string, error) {
	working, err := queries.GetWorkingPracticeTask(ctx, taskID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && working.LessonID != lessonID) {
		return "", learning.ErrInvalidDraft
	}
	if err != nil {
		return "", fmt.Errorf("get practice task for publication: %w", err)
	}
	nextVersion, err := queries.NextPublishedPracticeTaskVersion(ctx, taskID)
	if err != nil {
		return "", fmt.Errorf("select next practice task version: %w", err)
	}
	publishedID, err := randomContentID("practice-task-version")
	if err != nil {
		return "", err
	}
	if err := queries.CreatePublishingPracticeTaskVersion(ctx, dbsql.CreatePublishingPracticeTaskVersionParams{
		ID: publishedID, TaskID: taskID, VersionNumber: pgtype.Int4{Int32: nextVersion, Valid: true},
		Kind: working.Kind, Title: working.Title, Instructions: working.Instructions,
		SourceRevision: pgtype.Int4{Int32: working.Revision, Valid: true},
	}); err != nil {
		return "", fmt.Errorf("create publishing practice task: %w", err)
	}
	files, err := queries.ListPracticeTaskFiles(ctx, working.TaskVersionID)
	if err != nil {
		return "", fmt.Errorf("list working practice files: %w", err)
	}
	checks, err := queries.ListPracticeTaskChecks(ctx, working.TaskVersionID)
	if err != nil {
		return "", fmt.Errorf("list working practice checks: %w", err)
	}
	fileDrafts := make([]practice.FileTemplate, len(files))
	for index, file := range files {
		fileDrafts[index] = practice.FileTemplate{Path: file.Path, Starter: file.Starter, Solution: file.Solution}
	}
	checkDrafts := make([]practice.HiddenCheck, len(checks))
	for index, check := range checks {
		checkDrafts[index] = practice.HiddenCheck{
			Kind: practice.CheckKind(check.Kind), Stdin: check.Stdin.String,
			ExpectedOutput: check.ExpectedOutput.String, Path: check.FilePath.String, Source: check.Source.String,
		}
	}
	if err := createPracticeTaskChildren(ctx, queries, publishedID, fileDrafts, checkDrafts); err != nil {
		return "", err
	}
	if _, err := queries.FinishPublishingPracticeTaskVersion(ctx, publishedID); err != nil {
		return "", fmt.Errorf("finish practice task publication: %w", err)
	}
	return publishedID, nil
}

func mapLessonBlocks(rows []dbsql.ListLessonBlocksRow) []learning.Block {
	blocks := make([]learning.Block, len(rows))
	for index, row := range rows {
		blocks[index] = learning.Block{
			ID:            row.ID,
			Position:      int(row.Position),
			Kind:          learning.BlockKind(row.Kind),
			Title:         row.Title.String,
			Body:          row.Body,
			Language:      row.Language.String,
			CalloutTone:   learning.CalloutTone(row.CalloutTone.String),
			AssetID:       row.AssetID.String,
			ImageAlt:      row.ImageAlt.String,
			VideoProvider: row.VideoProvider.String,
			VideoID:       row.VideoID.String,
			TaskID:        row.TaskID.String,
			TaskVersionID: row.TaskVersionID.String,
		}
	}
	return blocks
}

func mapWorkingLessonBlocks(ctx context.Context, queries *dbsql.Queries, rows []dbsql.ListLessonBlocksRow) ([]learning.Block, error) {
	blocks := mapLessonBlocks(rows)
	for index := range blocks {
		if blocks[index].Kind != learning.BlockPractice {
			continue
		}
		working, err := queries.GetWorkingPracticeTask(ctx, blocks[index].TaskID)
		if err != nil {
			return nil, fmt.Errorf("get working practice task: %w", err)
		}
		files, err := queries.ListPracticeTaskFiles(ctx, working.TaskVersionID)
		if err != nil {
			return nil, fmt.Errorf("list working practice files: %w", err)
		}
		checks, err := queries.ListPracticeTaskChecks(ctx, working.TaskVersionID)
		if err != nil {
			return nil, fmt.Errorf("list working practice checks: %w", err)
		}
		task := practice.TaskDraft{
			ID: working.TaskID, Kind: practice.TaskKind(working.Kind),
			Title: working.Title, Instructions: working.Instructions,
			Files: make([]practice.FileTemplate, len(files)), HiddenChecks: make([]practice.HiddenCheck, len(checks)),
		}
		for fileIndex, file := range files {
			task.Files[fileIndex] = practice.FileTemplate{Path: file.Path, Starter: file.Starter, Solution: file.Solution}
		}
		for checkIndex, check := range checks {
			task.HiddenChecks[checkIndex] = practice.HiddenCheck{
				Kind: practice.CheckKind(check.Kind), Stdin: check.Stdin.String,
				ExpectedOutput: check.ExpectedOutput.String, Path: check.FilePath.String, Source: check.Source.String,
			}
		}
		blocks[index].Task = &task
	}
	return blocks, nil
}

func optionalText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func requiredText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: true}
}

func optionalInt(value pgtype.Int4) int {
	if !value.Valid {
		return 0
	}
	return int(value.Int32)
}

func optionalInt32(value pgtype.Int4) int32 {
	if !value.Valid {
		return 0
	}
	return value.Int32
}

func optionalPosition(value pgtype.Int4) int {
	return int(optionalInt32(value))
}

func (repository *LearningRepository) CreateContentAsset(ctx context.Context, asset learning.ContentAsset) error {
	if err := dbsql.New(repository.pool).CreateContentAsset(ctx, dbsql.CreateContentAssetParams{
		ID: asset.ID, ObjectKey: asset.ObjectKey, ContentType: asset.ContentType, ByteSize: asset.ByteSize,
	}); err != nil {
		return fmt.Errorf("create content asset: %w", err)
	}
	return nil
}

func (repository *LearningRepository) ContentAsset(ctx context.Context, assetID string) (learning.ContentAsset, error) {
	row, err := dbsql.New(repository.pool).GetContentAsset(ctx, assetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return learning.ContentAsset{}, learning.ErrImageNotFound
	}
	if err != nil {
		return learning.ContentAsset{}, fmt.Errorf("get content asset: %w", err)
	}
	return learning.ContentAsset{
		ID: row.ID, ObjectKey: row.ObjectKey, ContentType: row.ContentType, ByteSize: row.ByteSize,
	}, nil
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

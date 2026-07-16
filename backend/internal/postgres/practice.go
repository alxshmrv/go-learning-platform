package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"platform/backend/internal/dbsql"
	"platform/backend/internal/practice"
)

// PracticeRepository persists the single latest student snapshot and result.
// Task authoring remains in LearningRepository so a lesson draft and all of its
// inline task configurations share one transaction and optimistic revision.
type PracticeRepository struct {
	pool *pgxpool.Pool
}

func NewPracticeRepository(pool *pgxpool.Pool) *PracticeRepository {
	return &PracticeRepository{pool: pool}
}

func (repository *PracticeRepository) Task(ctx context.Context, subject, taskID string) (practice.TaskRecord, error) {
	queries := dbsql.New(repository.pool)
	row, err := queries.GetPublishedPracticeTask(ctx, dbsql.GetPublishedPracticeTaskParams{ID: taskID, UserSub: subject})
	if errors.Is(err, pgx.ErrNoRows) {
		return practice.TaskRecord{}, practice.ErrTaskNotFound
	}
	if err != nil {
		return practice.TaskRecord{}, fmt.Errorf("get published practice task: %w", err)
	}
	files, err := queries.ListPracticeTaskFiles(ctx, row.TaskVersionID)
	if err != nil {
		return practice.TaskRecord{}, fmt.Errorf("list published practice files: %w", err)
	}
	starter := make([]practice.File, len(files))
	for index, file := range files {
		starter[index] = practice.File{Path: file.Path, Content: file.Starter}
	}
	var saved []practice.File
	if len(row.SavedFiles) > 0 {
		if err := json.Unmarshal(row.SavedFiles, &saved); err != nil {
			return practice.TaskRecord{}, fmt.Errorf("decode saved practice files: %w", err)
		}
	}
	state, err := decodePracticeState(
		row.SavedVersionID.Valid,
		row.Attempts, row.SolutionViewed, row.Completed,
		row.FirstSucceededAt.Valid, row.FirstSucceededAt.Time,
		row.LastSucceededAt.Valid, row.LastSucceededAt.Time,
		row.LastResult,
	)
	if err != nil {
		return practice.TaskRecord{}, err
	}
	if row.SavedVersionID.Valid && row.SavedVersionID.String != row.TaskVersionID {
		state.LastResult = nil
	}
	return practice.TaskRecord{
		ID: row.TaskID, VersionID: row.TaskVersionID, VersionNumber: optionalInt(row.VersionNumber),
		Kind: practice.TaskKind(row.Kind), Title: row.Title, Instructions: row.Instructions,
		StarterFiles: starter, SavedFiles: saved, SavedVersionID: row.SavedVersionID.String, State: state,
	}, nil
}

func (repository *PracticeRepository) SaveFiles(ctx context.Context, subject, taskID, versionID string, files []practice.File) (practice.TaskState, error) {
	payload, err := json.Marshal(files)
	if err != nil {
		return practice.TaskState{}, fmt.Errorf("encode practice files: %w", err)
	}
	row, err := dbsql.New(repository.pool).SavePracticeTaskFiles(ctx, dbsql.SavePracticeTaskFilesParams{
		UserSub: subject, TaskID: taskID, TaskVersionID: versionID, Files: payload,
	})
	if err != nil {
		return practice.TaskState{}, fmt.Errorf("save practice files: %w", err)
	}
	return decodePracticeState(
		true,
		row.Attempts, row.SolutionViewed, row.Completed,
		row.FirstSucceededAt.Valid, row.FirstSucceededAt.Time,
		row.LastSucceededAt.Valid, row.LastSucceededAt.Time,
		row.LastResult,
	)
}

func (repository *PracticeRepository) HiddenChecks(ctx context.Context, taskID, versionID string) ([]practice.HiddenCheck, error) {
	_ = taskID
	rows, err := dbsql.New(repository.pool).ListPracticeTaskChecks(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("list hidden practice checks: %w", err)
	}
	checks := make([]practice.HiddenCheck, len(rows))
	for index, row := range rows {
		checks[index] = practice.HiddenCheck{
			Kind: practice.CheckKind(row.Kind), Stdin: row.Stdin.String,
			ExpectedOutput: row.ExpectedOutput.String, Path: row.FilePath.String, Source: row.Source.String,
		}
	}
	return checks, nil
}

func (repository *PracticeRepository) SaveResult(ctx context.Context, subject, taskID, versionID string, result practice.Result, countAttempt bool) (practice.TaskState, error) {
	payload, err := json.Marshal(result)
	if err != nil {
		return practice.TaskState{}, fmt.Errorf("encode practice result: %w", err)
	}
	row, err := dbsql.New(repository.pool).SavePracticeTaskResult(ctx, dbsql.SavePracticeTaskResultParams{
		UserSub: subject, TaskID: taskID, TaskVersionID: versionID,
		LastResult: payload, CountAttempt: countAttempt, Passed: result.Passed,
	})
	if err != nil {
		return practice.TaskState{}, fmt.Errorf("save practice result: %w", err)
	}
	return decodePracticeState(
		true,
		row.Attempts, row.SolutionViewed, row.Completed,
		row.FirstSucceededAt.Valid, row.FirstSucceededAt.Time,
		row.LastSucceededAt.Valid, row.LastSucceededAt.Time,
		row.LastResult,
	)
}

func (repository *PracticeRepository) RevealSolution(ctx context.Context, subject, taskID, versionID string) (practice.Solution, error) {
	queries := dbsql.New(repository.pool)
	row, err := queries.RevealPracticeTaskSolution(ctx, dbsql.RevealPracticeTaskSolutionParams{
		UserSub: subject, TaskID: taskID, TaskVersionID: versionID,
	})
	if err != nil {
		return practice.Solution{}, fmt.Errorf("mark practice solution viewed: %w", err)
	}
	files, err := queries.ListPracticeTaskFiles(ctx, versionID)
	if err != nil {
		return practice.Solution{}, fmt.Errorf("list practice solution files: %w", err)
	}
	solution := make([]practice.File, len(files))
	for index, file := range files {
		solution[index] = practice.File{Path: file.Path, Content: file.Solution}
	}
	state, err := decodePracticeState(
		true,
		row.Attempts, row.SolutionViewed, row.Completed,
		row.FirstSucceededAt.Valid, row.FirstSucceededAt.Time,
		row.LastSucceededAt.Valid, row.LastSucceededAt.Time,
		row.LastResult,
	)
	if err != nil {
		return practice.Solution{}, err
	}
	return practice.Solution{VersionID: versionID, Files: solution, State: state}, nil
}

func decodePracticeState(
	active bool,
	attempts int32,
	solutionViewed bool,
	completed bool,
	firstValid bool,
	firstSucceededAt time.Time,
	lastValid bool,
	lastSucceededAt time.Time,
	lastResultJSON []byte,
) (practice.TaskState, error) {
	state := practice.TaskState{
		Status: practice.TaskNotStarted, Attempts: int(attempts),
		SolutionViewed: solutionViewed, Completed: completed,
	}
	if active {
		state.Status = practice.TaskInProgress
	}
	if completed {
		state.Status = practice.TaskCompleted
	}
	if firstValid {
		state.FirstSucceededAt = firstSucceededAt
	}
	if lastValid {
		state.LastSucceededAt = lastSucceededAt
	}
	if len(lastResultJSON) > 0 {
		var result practice.Result
		if err := json.Unmarshal(lastResultJSON, &result); err != nil {
			return practice.TaskState{}, fmt.Errorf("decode practice result: %w", err)
		}
		state.LastResult = &result
	}
	return state, nil
}

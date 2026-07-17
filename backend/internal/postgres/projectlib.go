package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"platform/backend/internal/dbsql"
	"platform/backend/internal/projectlib"
)

type ProjectLibraryRepository struct{ pool *pgxpool.Pool }

func NewProjectLibraryRepository(pool *pgxpool.Pool) *ProjectLibraryRepository {
	return &ProjectLibraryRepository{pool: pool}
}

func (repository *ProjectLibraryRepository) Create(
	ctx context.Context,
	project projectlib.Project,
	snapshot projectlib.Snapshot,
	files []projectlib.File,
) (projectlib.Detail, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return projectlib.Detail{}, fmt.Errorf("begin project import: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)
	if _, err := queries.InsertProjectLibraryProject(ctx, dbsql.InsertProjectLibraryProjectParams{
		ID: project.ID, SourceKind: string(project.SourceKind), SourceUrl: nullableProjectText(project.SourceURL),
		Title: project.Metadata.Title, Description: project.Metadata.Description,
		Difficulty: string(project.Metadata.Difficulty), Topics: project.Metadata.Topics,
		Technologies: project.Metadata.Technologies, Practices: project.Metadata.Practices,
		CurrentSnapshotID: snapshot.ID,
	}); err != nil {
		return projectlib.Detail{}, mapProjectError("insert project", err)
	}
	if err := insertProjectSnapshot(ctx, queries, snapshot, 1, files); err != nil {
		return projectlib.Detail{}, err
	}
	detail, err := readProjectDetail(ctx, queries, project.ID, snapshot.ID)
	if err != nil {
		return projectlib.Detail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return projectlib.Detail{}, mapProjectError("commit project import", err)
	}
	return detail, nil
}

func (repository *ProjectLibraryRepository) Refresh(
	ctx context.Context,
	projectID string,
	snapshot projectlib.Snapshot,
	files []projectlib.File,
) (projectlib.Detail, error) {
	tx, err := repository.pool.Begin(ctx)
	if err != nil {
		return projectlib.Detail{}, fmt.Errorf("begin project refresh: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := dbsql.New(tx)
	source, err := queries.LockProjectLibraryProject(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return projectlib.Detail{}, projectlib.ErrNotFound
	}
	if err != nil {
		return projectlib.Detail{}, fmt.Errorf("lock project refresh: %w", err)
	}
	if source.SourceKind != string(projectlib.SourceGitHub) || !source.SourceUrl.Valid {
		return projectlib.Detail{}, projectlib.ErrConflict
	}
	ordinal, err := queries.NextProjectLibrarySnapshotOrdinal(ctx, projectID)
	if err != nil {
		return projectlib.Detail{}, fmt.Errorf("read project snapshot ordinal: %w", err)
	}
	if err := insertProjectSnapshot(ctx, queries, snapshot, ordinal, files); err != nil {
		return projectlib.Detail{}, err
	}
	if _, err := queries.SetProjectLibraryCurrentSnapshot(ctx, dbsql.SetProjectLibraryCurrentSnapshotParams{
		SnapshotID: snapshot.ID, ProjectID: projectID,
	}); err != nil {
		return projectlib.Detail{}, mapProjectError("switch project snapshot", err)
	}
	detail, err := readProjectDetail(ctx, queries, projectID, snapshot.ID)
	if err != nil {
		return projectlib.Detail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return projectlib.Detail{}, mapProjectError("commit project refresh", err)
	}
	return detail, nil
}

func insertProjectSnapshot(ctx context.Context, queries *dbsql.Queries, snapshot projectlib.Snapshot, ordinal int32, files []projectlib.File) error {
	if _, err := queries.InsertProjectLibrarySnapshot(ctx, dbsql.InsertProjectLibrarySnapshotParams{
		ID: snapshot.ID, ProjectID: snapshot.ProjectID, Ordinal: ordinal,
		CommitSha: nullableProjectText(snapshot.CommitSHA), SourceObjectKey: snapshot.SourceObjectKey,
	}); err != nil {
		return mapProjectError("insert project snapshot", err)
	}
	for _, file := range files {
		if _, err := queries.InsertProjectLibraryFile(ctx, dbsql.InsertProjectLibraryFileParams{
			SnapshotID: snapshot.ID, Path: file.Path, ObjectKey: file.ObjectKey, SizeBytes: file.Size,
			ContentSha256: file.SHA256, Language: file.Language, LineCount: int32(file.LineCount),
			Viewable: file.Viewable, IsReadme: file.README,
		}); err != nil {
			return mapProjectError("insert project file", err)
		}
	}
	return nil
}

func (repository *ProjectLibraryRepository) List(
	ctx context.Context,
	filter projectlib.CatalogFilter,
	cursor projectlib.Cursor,
	limit int,
) ([]projectlib.Summary, error) {
	difficulties := make([]string, len(filter.Difficulties))
	for index, value := range filter.Difficulties {
		difficulties[index] = string(value)
	}
	rows, err := dbsql.New(repository.pool).ListProjectLibraryProjects(ctx, dbsql.ListProjectLibraryProjectsParams{
		SearchQuery: filter.Query, Difficulties: difficulties, Topics: filter.Topics,
		Technologies: filter.Technologies, Practices: filter.Practices, HasCursor: cursor.Valid,
		CursorCreatedAt: projectTimestamp(cursor.CreatedAt, cursor.Valid), CursorID: cursor.ID, PageLimit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list project catalog: %w", err)
	}
	projects := make([]projectlib.Summary, len(rows))
	for index, row := range rows {
		projects[index], err = projectSummary(
			row.ID, row.SourceKind, row.SourceUrl, row.Title, row.Description, row.Difficulty,
			row.Topics, row.Technologies, row.Practices, row.CurrentSnapshotID, row.CreatedAt,
			row.SnapshotID, row.Ordinal, row.CommitSha, row.SourceObjectKey, row.SnapshotCreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("list project catalog: %w", err)
		}
	}
	return projects, nil
}

func (repository *ProjectLibraryRepository) Get(ctx context.Context, projectID, snapshotID string) (projectlib.Detail, error) {
	return readProjectDetail(ctx, dbsql.New(repository.pool), projectID, snapshotID)
}

func readProjectDetail(ctx context.Context, queries *dbsql.Queries, projectID, snapshotID string) (projectlib.Detail, error) {
	row, err := queries.GetProjectLibraryProject(ctx, dbsql.GetProjectLibraryProjectParams{
		SnapshotID: snapshotID, ProjectID: projectID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return projectlib.Detail{}, projectlib.ErrNotFound
	}
	if err != nil {
		return projectlib.Detail{}, fmt.Errorf("read project: %w", err)
	}
	summary, err := projectSummary(
		row.ID, row.SourceKind, row.SourceUrl, row.Title, row.Description, row.Difficulty,
		row.Topics, row.Technologies, row.Practices, row.CurrentSnapshotID, row.CreatedAt,
		row.SnapshotID, row.Ordinal, row.CommitSha, row.SourceObjectKey, row.SnapshotCreatedAt,
	)
	if err != nil {
		return projectlib.Detail{}, fmt.Errorf("read project: %w", err)
	}
	snapshotRows, err := queries.ListProjectLibrarySnapshots(ctx, projectID)
	if err != nil {
		return projectlib.Detail{}, fmt.Errorf("list project snapshots: %w", err)
	}
	snapshots := make([]projectlib.Snapshot, len(snapshotRows))
	for index, snapshotRow := range snapshotRows {
		snapshots[index], err = projectSnapshot(snapshotRow.ID, snapshotRow.ProjectID, snapshotRow.Ordinal, snapshotRow.CommitSha, snapshotRow.SourceObjectKey, snapshotRow.CreatedAt)
		if err != nil {
			return projectlib.Detail{}, fmt.Errorf("list project snapshots: %w", err)
		}
	}
	fileRows, err := queries.ListProjectLibraryFiles(ctx, summary.Snapshot.ID)
	if err != nil {
		return projectlib.Detail{}, fmt.Errorf("list project files: %w", err)
	}
	files := make([]projectlib.File, len(fileRows))
	for index, fileRow := range fileRows {
		files[index] = projectFile(fileRow)
	}
	annotationRows, err := queries.ListProjectLibraryAnnotations(ctx, dbsql.ListProjectLibraryAnnotationsParams{
		ProjectID: projectID, SnapshotID: nullableProjectText(summary.Snapshot.ID),
	})
	if err != nil {
		return projectlib.Detail{}, fmt.Errorf("list project annotations: %w", err)
	}
	annotations := make([]projectlib.Annotation, len(annotationRows))
	for index, annotationRow := range annotationRows {
		annotations[index], err = projectAnnotation(annotationRow)
		if err != nil {
			return projectlib.Detail{}, fmt.Errorf("list project annotations: %w", err)
		}
	}
	return projectlib.Detail{
		Project: summary.Project, Snapshot: summary.Snapshot, Snapshots: snapshots,
		Files: files, Annotations: annotations,
	}, nil
}

func (repository *ProjectLibraryRepository) GetFile(ctx context.Context, projectID, snapshotID, path string) (projectlib.File, error) {
	row, err := dbsql.New(repository.pool).GetProjectLibraryFile(ctx, dbsql.GetProjectLibraryFileParams{
		ProjectID: projectID, SnapshotID: snapshotID, Path: path,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return projectlib.File{}, projectlib.ErrNotFound
	}
	if err != nil {
		return projectlib.File{}, fmt.Errorf("read project file: %w", err)
	}
	return projectFile(row), nil
}

func (repository *ProjectLibraryRepository) GitHubSourceURL(ctx context.Context, projectID string) (string, error) {
	row, err := dbsql.New(repository.pool).GetProjectLibrarySource(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", projectlib.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read project source: %w", err)
	}
	if row.SourceKind != string(projectlib.SourceGitHub) || !row.SourceUrl.Valid {
		return "", projectlib.ErrConflict
	}
	return row.SourceUrl.String, nil
}

func (repository *ProjectLibraryRepository) CreateAnnotation(ctx context.Context, annotation projectlib.Annotation) (projectlib.Annotation, error) {
	row, err := dbsql.New(repository.pool).InsertProjectLibraryAnnotation(ctx, dbsql.InsertProjectLibraryAnnotationParams{
		ID: annotation.ID, ProjectID: annotation.ProjectID, TargetKind: string(annotation.Kind),
		SnapshotID: nullableProjectText(annotation.SnapshotID), FilePath: nullableProjectText(annotation.Path),
		LineStart: nullableProjectInt(annotation.LineStart), LineEnd: nullableProjectInt(annotation.LineEnd), Body: annotation.Body,
	})
	if err != nil {
		return projectlib.Annotation{}, mapProjectError("insert project annotation", err)
	}
	return projectAnnotation(row)
}

func (repository *ProjectLibraryRepository) DeleteAnnotation(ctx context.Context, projectID, annotationID string) error {
	_, err := dbsql.New(repository.pool).DeleteProjectLibraryAnnotation(ctx, dbsql.DeleteProjectLibraryAnnotationParams{
		ID: annotationID, ProjectID: projectID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return projectlib.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("delete project annotation: %w", err)
	}
	return nil
}

func projectSummary(
	id, sourceKind string,
	sourceURL pgtype.Text,
	title, description, difficulty string,
	topics, technologies, practices []string,
	currentSnapshotID string,
	createdAt pgtype.Timestamptz,
	snapshotID string,
	ordinal int32,
	commitSHA pgtype.Text,
	sourceObjectKey string,
	snapshotCreatedAt pgtype.Timestamptz,
) (projectlib.Summary, error) {
	if !createdAt.Valid || !snapshotCreatedAt.Valid {
		return projectlib.Summary{}, errors.New("invalid persisted project timestamp")
	}
	project := projectlib.Project{
		ID: id, SourceKind: projectlib.SourceKind(sourceKind), SourceURL: sourceURL.String,
		Metadata: projectlib.Metadata{
			Title: title, Description: description, Difficulty: projectlib.Difficulty(difficulty),
			Topics: topics, Technologies: technologies, Practices: practices,
		},
		CurrentSnapshotID: currentSnapshotID, CreatedAt: createdAt.Time.UTC(),
	}
	snapshot := projectlib.Snapshot{
		ID: snapshotID, ProjectID: id, Ordinal: int(ordinal), CommitSHA: commitSHA.String,
		SourceObjectKey: sourceObjectKey, CreatedAt: snapshotCreatedAt.Time.UTC(),
	}
	return projectlib.Summary{Project: project, Snapshot: snapshot}, nil
}

func projectSnapshot(id, projectID string, ordinal int32, commitSHA pgtype.Text, sourceObjectKey string, createdAt pgtype.Timestamptz) (projectlib.Snapshot, error) {
	if !createdAt.Valid {
		return projectlib.Snapshot{}, errors.New("invalid persisted snapshot timestamp")
	}
	return projectlib.Snapshot{
		ID: id, ProjectID: projectID, Ordinal: int(ordinal), CommitSHA: commitSHA.String,
		SourceObjectKey: sourceObjectKey, CreatedAt: createdAt.Time.UTC(),
	}, nil
}

func projectFile(row dbsql.ProjectLibraryFile) projectlib.File {
	return projectlib.File{
		SnapshotID: row.SnapshotID, Path: row.Path, ObjectKey: row.ObjectKey, Size: row.SizeBytes,
		SHA256: row.ContentSha256, Language: row.Language, LineCount: int(row.LineCount),
		Viewable: row.Viewable, README: row.IsReadme,
	}
}

func projectAnnotation(row dbsql.ProjectLibraryAnnotation) (projectlib.Annotation, error) {
	if !row.CreatedAt.Valid {
		return projectlib.Annotation{}, errors.New("invalid persisted annotation timestamp")
	}
	return projectlib.Annotation{
		ID: row.ID, ProjectID: row.ProjectID, Kind: projectlib.AnnotationKind(row.TargetKind),
		SnapshotID: row.SnapshotID.String, Path: row.FilePath.String,
		LineStart: int(row.LineStart.Int32), LineEnd: int(row.LineEnd.Int32),
		Body: row.Body, CreatedAt: row.CreatedAt.Time.UTC(),
	}, nil
}

func nullableProjectText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func nullableProjectInt(value int) pgtype.Int4 {
	return pgtype.Int4{Int32: int32(value), Valid: value != 0}
}

func projectTimestamp(value time.Time, valid bool) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: valid}
}

func mapProjectError(operation string, err error) error {
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && (postgresError.Code == "23505" || postgresError.Code == "23503") {
		return fmt.Errorf("%s: %w", operation, projectlib.ErrConflict)
	}
	return fmt.Errorf("%s: %w", operation, err)
}

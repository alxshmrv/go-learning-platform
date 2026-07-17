package projectlib

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const cleanupTimeout = 5 * time.Second

type Repository interface {
	Create(context.Context, Project, Snapshot, []File) (Detail, error)
	Refresh(context.Context, string, Snapshot, []File) (Detail, error)
	List(context.Context, CatalogFilter, Cursor, int) ([]Summary, error)
	Get(context.Context, string, string) (Detail, error)
	GetFile(context.Context, string, string, string) (File, error)
	GitHubSourceURL(context.Context, string) (string, error)
	CreateAnnotation(context.Context, Annotation) (Annotation, error)
	DeleteAnnotation(context.Context, string, string) error
}

type ObjectStore interface {
	Put(context.Context, string, string, io.Reader, int64) error
	Get(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

type GitHubSource interface {
	Fetch(context.Context, string) (GitHubArchive, error)
}

type Service struct {
	repository     Repository
	objects        ObjectStore
	github         GitHubSource
	renderMarkdown func(string) (string, error)
	reportCleanup  func(context.Context, error)
}

func NewService(
	repository Repository,
	objects ObjectStore,
	github GitHubSource,
	renderMarkdown func(string) (string, error),
	reportCleanup func(context.Context, error),
) *Service {
	return &Service{
		repository: repository, objects: objects, github: github, renderMarkdown: renderMarkdown,
		reportCleanup: reportCleanup,
	}
}

func (service *Service) Catalog(ctx context.Context, filter CatalogFilter, cursorToken string, limit int) (Page, error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return Page{}, err
	}
	cursor, pageSize, err := pageInput(cursorToken, limit)
	if err != nil {
		return Page{}, err
	}
	projects, err := service.repository.List(ctx, filter, cursor, pageSize+1)
	if err != nil {
		return Page{}, err
	}
	page := Page{Projects: projects}
	if len(page.Projects) > pageSize {
		page.Projects = page.Projects[:pageSize]
		page.NextCursor = encodeCursor(page.Projects[len(page.Projects)-1])
	}
	return page, nil
}

func (service *Service) Project(ctx context.Context, projectID, snapshotID string) (Detail, error) {
	projectID, snapshotID = strings.TrimSpace(projectID), strings.TrimSpace(snapshotID)
	if projectID == "" {
		return Detail{}, ErrInvalid
	}
	detail, err := service.repository.Get(ctx, projectID, snapshotID)
	if err != nil {
		return Detail{}, err
	}
	if err := service.attachREADME(ctx, &detail); err != nil {
		return Detail{}, err
	}
	return detail, nil
}

func (service *Service) File(ctx context.Context, projectID, snapshotID, path string) (ViewedFile, error) {
	projectID, snapshotID = strings.TrimSpace(projectID), strings.TrimSpace(snapshotID)
	path, err := NormalizeFilePath(path)
	if err != nil || projectID == "" || snapshotID == "" {
		return ViewedFile{}, ErrInvalid
	}
	file, err := service.repository.GetFile(ctx, projectID, snapshotID, path)
	if err != nil {
		return ViewedFile{}, err
	}
	if !file.Viewable || file.Size > MaxViewableBytes {
		return ViewedFile{}, ErrFileNotViewable
	}
	body, err := service.readObject(ctx, file)
	if err != nil {
		return ViewedFile{}, err
	}
	return ViewedFile{Path: file.Path, Language: file.Language, Content: string(body), LineCount: file.LineCount}, nil
}

func (service *Service) ImportZIP(ctx context.Context, metadata Metadata, source []byte) (Detail, error) {
	metadata, err := normalizeMetadata(metadata)
	if err != nil {
		return Detail{}, err
	}
	files, err := ParseZIP(source)
	if err != nil {
		return Detail{}, err
	}
	projectID, err := randomID("project")
	if err != nil {
		return Detail{}, err
	}
	snapshotID, err := randomID("snapshot")
	if err != nil {
		return Detail{}, err
	}
	project := Project{ID: projectID, SourceKind: SourceZIP, Metadata: metadata, CurrentSnapshotID: snapshotID}
	snapshot := Snapshot{ID: snapshotID, ProjectID: projectID, Ordinal: 1}
	return service.persistNew(ctx, project, snapshot, source, files)
}

func (service *Service) ImportGitHub(ctx context.Context, metadata Metadata, sourceURL string) (Detail, error) {
	metadata, err := normalizeMetadata(metadata)
	if err != nil || strings.TrimSpace(sourceURL) == "" {
		return Detail{}, ErrInvalid
	}
	archive, err := service.github.Fetch(ctx, sourceURL)
	if err != nil {
		return Detail{}, err
	}
	files, err := ParseZIP(archive.ZIP)
	if err != nil {
		return Detail{}, err
	}
	projectID, err := randomID("project")
	if err != nil {
		return Detail{}, err
	}
	snapshotID, err := randomID("snapshot")
	if err != nil {
		return Detail{}, err
	}
	project := Project{
		ID: projectID, SourceKind: SourceGitHub, SourceURL: archive.CanonicalURL,
		Metadata: metadata, CurrentSnapshotID: snapshotID,
	}
	snapshot := Snapshot{ID: snapshotID, ProjectID: projectID, Ordinal: 1, CommitSHA: archive.CommitSHA}
	return service.persistNew(ctx, project, snapshot, archive.ZIP, files)
}

func (service *Service) Refresh(ctx context.Context, projectID string) (Detail, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Detail{}, ErrInvalid
	}
	sourceURL, err := service.repository.GitHubSourceURL(ctx, projectID)
	if err != nil {
		return Detail{}, err
	}
	archive, err := service.github.Fetch(ctx, sourceURL)
	if err != nil {
		return Detail{}, err
	}
	files, err := ParseZIP(archive.ZIP)
	if err != nil {
		return Detail{}, err
	}
	snapshotID, err := randomID("snapshot")
	if err != nil {
		return Detail{}, err
	}
	snapshot := Snapshot{ID: snapshotID, ProjectID: projectID, CommitSHA: archive.CommitSHA}
	snapshot.SourceObjectKey = snapshotSourceKey(snapshot.ID)
	readmeHTML, err := service.renderImportedREADME(files)
	if err != nil {
		return Detail{}, err
	}
	files, uploaded, err := service.uploadSnapshot(ctx, snapshot, archive.ZIP, files)
	if err != nil {
		return Detail{}, err
	}
	detail, err := service.repository.Refresh(ctx, projectID, snapshot, files)
	if err != nil {
		service.cleanup(ctx, uploaded)
		return Detail{}, err
	}
	detail.READMEHTML = readmeHTML
	return detail, nil
}

func (service *Service) CreateAnnotation(ctx context.Context, input AnnotationInput) (Annotation, error) {
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.SnapshotID = strings.TrimSpace(input.SnapshotID)
	input.Body = strings.TrimSpace(norm.NFC.String(input.Body))
	if input.ProjectID == "" || !validText(input.Body, 1, MaxAnnotationBodyRunes) {
		return Annotation{}, ErrInvalid
	}
	if input.Kind == AnnotationProject {
		if input.SnapshotID != "" || strings.TrimSpace(input.Path) != "" || input.LineStart != 0 || input.LineEnd != 0 {
			return Annotation{}, ErrInvalid
		}
		if _, err := service.repository.Get(ctx, input.ProjectID, ""); err != nil {
			return Annotation{}, err
		}
	} else if input.Kind == AnnotationFile || input.Kind == AnnotationLine {
		path, err := NormalizeFilePath(input.Path)
		if err != nil || input.SnapshotID == "" {
			return Annotation{}, ErrInvalid
		}
		input.Path = path
		file, err := service.repository.GetFile(ctx, input.ProjectID, input.SnapshotID, path)
		if err != nil {
			return Annotation{}, err
		}
		if !file.Viewable {
			return Annotation{}, ErrFileNotViewable
		}
		if input.Kind == AnnotationFile {
			if input.LineStart != 0 || input.LineEnd != 0 {
				return Annotation{}, ErrInvalid
			}
		} else if input.LineStart < 1 || input.LineEnd < input.LineStart || input.LineEnd > file.LineCount {
			return Annotation{}, ErrInvalid
		}
	} else {
		return Annotation{}, ErrInvalid
	}
	id, err := randomID("annotation")
	if err != nil {
		return Annotation{}, err
	}
	return service.repository.CreateAnnotation(ctx, Annotation{
		ID: id, ProjectID: input.ProjectID, Kind: input.Kind, SnapshotID: input.SnapshotID,
		Path: input.Path, LineStart: input.LineStart, LineEnd: input.LineEnd, Body: input.Body,
	})
}

func (service *Service) DeleteAnnotation(ctx context.Context, projectID, annotationID string) error {
	projectID, annotationID = strings.TrimSpace(projectID), strings.TrimSpace(annotationID)
	if projectID == "" || annotationID == "" {
		return ErrInvalid
	}
	return service.repository.DeleteAnnotation(ctx, projectID, annotationID)
}

func (service *Service) persistNew(ctx context.Context, project Project, snapshot Snapshot, source []byte, files []File) (Detail, error) {
	snapshot.SourceObjectKey = snapshotSourceKey(snapshot.ID)
	readmeHTML, err := service.renderImportedREADME(files)
	if err != nil {
		return Detail{}, err
	}
	files, uploaded, err := service.uploadSnapshot(ctx, snapshot, source, files)
	if err != nil {
		return Detail{}, err
	}
	detail, err := service.repository.Create(ctx, project, snapshot, files)
	if err != nil {
		service.cleanup(ctx, uploaded)
		return Detail{}, err
	}
	detail.READMEHTML = readmeHTML
	return detail, nil
}

func (service *Service) uploadSnapshot(ctx context.Context, snapshot Snapshot, source []byte, files []File) ([]File, []string, error) {
	if snapshot.SourceObjectKey == "" {
		snapshot.SourceObjectKey = snapshotSourceKey(snapshot.ID)
	}
	uploaded := make([]string, 0, len(files)+1)
	uploaded = append(uploaded, snapshot.SourceObjectKey)
	if err := service.objects.Put(ctx, snapshot.SourceObjectKey, "application/zip", bytes.NewReader(source), int64(len(source))); err != nil {
		service.cleanup(ctx, uploaded)
		return nil, nil, fmt.Errorf("store project source: %w", err)
	}
	for index := range files {
		files[index].SnapshotID = snapshot.ID
		pathDigest := sha256.Sum256([]byte(files[index].Path))
		files[index].ObjectKey = "project-snapshots/" + snapshot.ID + "/files/" + hex.EncodeToString(pathDigest[:])
		uploaded = append(uploaded, files[index].ObjectKey)
		contentType := "application/octet-stream"
		if files[index].Viewable {
			contentType = "text/plain; charset=utf-8"
		}
		if err := service.objects.Put(ctx, files[index].ObjectKey, contentType, bytes.NewReader(files[index].Data), files[index].Size); err != nil {
			service.cleanup(ctx, uploaded)
			return nil, nil, fmt.Errorf("store project file: %w", err)
		}
		files[index].Data = nil
	}
	return files, uploaded, nil
}

func snapshotSourceKey(snapshotID string) string {
	return "project-snapshots/" + snapshotID + "/source.zip"
}

func (service *Service) attachREADME(ctx context.Context, detail *Detail) error {
	for _, file := range detail.Files {
		if !file.README || !file.Viewable {
			continue
		}
		body, err := service.readObject(ctx, file)
		if err != nil {
			return err
		}
		if service.renderMarkdown == nil {
			return errors.New("project README renderer is not configured")
		}
		detail.READMEHTML, err = service.renderMarkdown(string(body))
		if err != nil {
			return fmt.Errorf("render project README: %w", err)
		}
		return nil
	}
	return nil
}

func (service *Service) renderImportedREADME(files []File) (string, error) {
	for _, file := range files {
		if !file.README || !file.Viewable {
			continue
		}
		if service.renderMarkdown == nil {
			return "", errors.New("project README renderer is not configured")
		}
		rendered, err := service.renderMarkdown(string(file.Data))
		if err != nil {
			return "", fmt.Errorf("render project README: %w", err)
		}
		return rendered, nil
	}
	return "", nil
}

func (service *Service) readObject(ctx context.Context, file File) ([]byte, error) {
	body, err := service.objects.Get(ctx, file.ObjectKey)
	if err != nil {
		return nil, fmt.Errorf("%w: open project file: %v", ErrSourceFailure, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(body, MaxViewableBytes+1))
	closeErr := body.Close()
	if readErr != nil || closeErr != nil {
		return nil, fmt.Errorf("%w: read project file: %v", ErrSourceFailure, errors.Join(readErr, closeErr))
	}
	if int64(len(data)) != file.Size || len(data) > MaxViewableBytes || !utf8.Valid(data) || bytes.ContainsRune(data, 0) {
		return nil, fmt.Errorf("%w: project file integrity mismatch", ErrSourceFailure)
	}
	digest := sha256.Sum256(data)
	if hex.EncodeToString(digest[:]) != file.SHA256 {
		return nil, fmt.Errorf("%w: project file integrity mismatch", ErrSourceFailure)
	}
	return data, nil
}

func (service *Service) cleanup(parent context.Context, keys []string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), cleanupTimeout)
	defer cancel()
	var cleanupErr error
	for _, key := range keys {
		if err := service.objects.Delete(ctx, key); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("delete %s: %w", key, err))
		}
	}
	if cleanupErr != nil && service.reportCleanup != nil {
		service.reportCleanup(ctx, cleanupErr)
	}
}

func normalizeFilter(filter CatalogFilter) (CatalogFilter, error) {
	filter.Query = strings.TrimSpace(norm.NFC.String(filter.Query))
	if filter.Query != "" && !validText(filter.Query, 1, MaxTitleRunes) {
		return CatalogFilter{}, ErrInvalid
	}
	filter.Query = strings.ToLower(filter.Query)
	var err error
	if filter.Topics, err = normalizeFilterTags(filter.Topics); err != nil {
		return CatalogFilter{}, err
	}
	if filter.Technologies, err = normalizeFilterTags(filter.Technologies); err != nil {
		return CatalogFilter{}, err
	}
	if filter.Practices, err = normalizeFilterTags(filter.Practices); err != nil {
		return CatalogFilter{}, err
	}
	if len(filter.Difficulties) > 3 {
		return CatalogFilter{}, ErrInvalid
	}
	seen := make(map[Difficulty]struct{}, len(filter.Difficulties))
	difficulties := make([]Difficulty, 0, len(filter.Difficulties))
	for _, value := range filter.Difficulties {
		if !validDifficulty(value) {
			return CatalogFilter{}, ErrInvalid
		}
		if _, exists := seen[value]; !exists {
			seen[value] = struct{}{}
			difficulties = append(difficulties, value)
		}
	}
	filter.Difficulties = difficulties
	return filter, nil
}

func normalizeFilterTags(values []string) ([]string, error) {
	values, err := normalizeTags(values)
	if err != nil {
		return nil, err
	}
	for index := range values {
		values[index] = strings.ToLower(values[index])
	}
	return values, nil
}

func randomID(prefix string) (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", fmt.Errorf("generate %s id: %w", prefix, err)
	}
	return prefix + "-" + hex.EncodeToString(data), nil
}

// Package learning owns the course tree, lesson working copies, published versions,
// content blocks, and the Draft/Preview/Published workflow.
package learning

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxBlocks          = 64
	MaxBlockBodyBytes  = 128 << 10
	MaxLessonBodyBytes = 1 << 20
)

var (
	ErrNotFound     = errors.New("lesson content not found")
	ErrConflict     = errors.New("lesson draft was changed by another request")
	ErrInvalidDraft = errors.New("lesson draft is invalid")
	ErrInvalidState = errors.New("lesson must be previewed before publishing")
)

type VersionStatus string

const (
	StatusDraft     VersionStatus = "draft"
	StatusPreview   VersionStatus = "preview"
	StatusPublished VersionStatus = "published"
)

type BlockKind string

const (
	BlockMarkdown         BlockKind = "markdown"
	BlockCode             BlockKind = "code"
	BlockCallout          BlockKind = "callout"
	BlockCSharpComparison BlockKind = "csharp_comparison"
)

type CalloutTone string

const (
	CalloutInfo      CalloutTone = "info"
	CalloutWarning   CalloutTone = "warning"
	CalloutImportant CalloutTone = "important"
)

type Block struct {
	ID           string
	Position     int
	Kind         BlockKind
	Title        string
	Body         string
	Language     string
	CalloutTone  CalloutTone
	RenderedHTML string
}

type LessonDocument struct {
	LessonID               string
	Slug                   string
	VersionID              string
	Status                 VersionStatus
	VersionNumber          int
	PublishedVersionNumber int
	Revision               int32
	Title                  string
	Summary                string
	PublishedAt            time.Time
	Blocks                 []Block
}

type Course struct {
	ID       string
	Slug     string
	Title    string
	Sections []Section
}

type Section struct {
	ID       string
	Title    string
	Position int
	Modules  []Module
}

type Module struct {
	ID       string
	Title    string
	Position int
	Lessons  []LessonSummary
}

type LessonSummary struct {
	ID                     string
	Slug                   string
	Position               int
	Title                  string
	Summary                string
	PublishedVersionNumber int
	WorkingStatus          VersionStatus
	WorkingRevision        int32
}

type Store interface {
	PublishedCourse(context.Context) (Course, error)
	AdminCourse(context.Context) (Course, error)
	PublishedLesson(context.Context, string) (LessonDocument, error)
	PublishedLessonVersion(context.Context, string, int) (LessonDocument, error)
	WorkingLesson(context.Context, string) (LessonDocument, error)
	UpdateWorkingLesson(context.Context, string, int32, string, string, []Block) (LessonDocument, error)
	MarkPreview(context.Context, string, int32) (LessonDocument, error)
	Publish(context.Context, string, int32) (LessonDocument, LessonDocument, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (service *Service) PublishedCourse(ctx context.Context) (Course, error) {
	return service.store.PublishedCourse(ctx)
}

func (service *Service) AdminCourse(ctx context.Context) (Course, error) {
	return service.store.AdminCourse(ctx)
}

func (service *Service) PublishedLesson(ctx context.Context, slug string) (LessonDocument, error) {
	document, err := service.store.PublishedLesson(ctx, slug)
	if err != nil {
		return LessonDocument{}, err
	}
	return renderDocument(document)
}

func (service *Service) PublishedLessonVersion(ctx context.Context, lessonID string, version int) (LessonDocument, error) {
	document, err := service.store.PublishedLessonVersion(ctx, lessonID, version)
	if err != nil {
		return LessonDocument{}, err
	}
	return renderDocument(document)
}

func (service *Service) WorkingLesson(ctx context.Context, lessonID string) (LessonDocument, error) {
	document, err := service.store.WorkingLesson(ctx, lessonID)
	if err != nil || document.Status != StatusPreview {
		return document, err
	}
	return renderDocument(document)
}

func (service *Service) UpdateWorkingLesson(
	ctx context.Context,
	lessonID string,
	expectedRevision int32,
	title string,
	summary string,
	blocks []Block,
) (LessonDocument, error) {
	title = strings.TrimSpace(title)
	summary = strings.TrimSpace(summary)
	blocks = normalizeBlocks(blocks)
	if err := validateDocument(title, summary, blocks); err != nil {
		return LessonDocument{}, err
	}
	return service.store.UpdateWorkingLesson(ctx, lessonID, expectedRevision, title, summary, blocks)
}

func (service *Service) Preview(ctx context.Context, lessonID string, expectedRevision int32) (LessonDocument, error) {
	current, err := service.store.WorkingLesson(ctx, lessonID)
	if err != nil {
		return LessonDocument{}, err
	}
	if current.Revision != expectedRevision {
		return LessonDocument{}, ErrConflict
	}
	if err := validateDocument(current.Title, current.Summary, current.Blocks); err != nil {
		return LessonDocument{}, err
	}
	preview, err := service.store.MarkPreview(ctx, lessonID, expectedRevision)
	if err != nil {
		return LessonDocument{}, err
	}
	return renderDocument(preview)
}

func (service *Service) Publish(ctx context.Context, lessonID string, expectedRevision int32) (LessonDocument, LessonDocument, error) {
	current, err := service.store.WorkingLesson(ctx, lessonID)
	if err != nil {
		return LessonDocument{}, LessonDocument{}, err
	}
	if current.Revision != expectedRevision {
		return LessonDocument{}, LessonDocument{}, ErrConflict
	}
	if current.Status != StatusPreview {
		return LessonDocument{}, LessonDocument{}, ErrInvalidState
	}
	if err := validateDocument(current.Title, current.Summary, current.Blocks); err != nil {
		return LessonDocument{}, LessonDocument{}, err
	}

	published, working, err := service.store.Publish(ctx, lessonID, expectedRevision)
	if err != nil {
		return LessonDocument{}, LessonDocument{}, err
	}
	published, err = renderDocument(published)
	if err != nil {
		return LessonDocument{}, LessonDocument{}, err
	}
	return published, working, nil
}

func normalizeBlocks(blocks []Block) []Block {
	normalized := make([]Block, len(blocks))
	for index, block := range blocks {
		block.ID = ""
		block.Position = index
		block.Title = strings.TrimSpace(block.Title)
		block.Language = strings.TrimSpace(strings.ToLower(block.Language))
		block.RenderedHTML = ""
		normalized[index] = block
	}
	return normalized
}

func validateDocument(title, summary string, blocks []Block) error {
	if title == "" || utf8.RuneCountInString(title) > 200 || utf8.RuneCountInString(summary) > 500 {
		return fmt.Errorf("%w: title or summary length is outside the supported range", ErrInvalidDraft)
	}
	if len(blocks) == 0 || len(blocks) > MaxBlocks {
		return fmt.Errorf("%w: lesson must contain from 1 to %d blocks", ErrInvalidDraft, MaxBlocks)
	}

	totalBytes := 0
	for index, block := range blocks {
		totalBytes += len(block.Body)
		if strings.TrimSpace(block.Body) == "" || len(block.Body) > MaxBlockBodyBytes || totalBytes > MaxLessonBodyBytes {
			return fmt.Errorf("%w: block %d body is empty or too large", ErrInvalidDraft, index+1)
		}
		if utf8.RuneCountInString(block.Title) > 160 {
			return fmt.Errorf("%w: block %d title is too long", ErrInvalidDraft, index+1)
		}
		switch block.Kind {
		case BlockMarkdown, BlockCSharpComparison:
			if block.Language != "" || block.CalloutTone != "" {
				return fmt.Errorf("%w: block %d has fields that do not belong to its type", ErrInvalidDraft, index+1)
			}
		case BlockCode:
			if !validLanguage(block.Language) || block.CalloutTone != "" {
				return fmt.Errorf("%w: block %d has an invalid code language", ErrInvalidDraft, index+1)
			}
		case BlockCallout:
			if block.Language != "" || !validCalloutTone(block.CalloutTone) {
				return fmt.Errorf("%w: block %d has an invalid callout tone", ErrInvalidDraft, index+1)
			}
		default:
			return fmt.Errorf("%w: block %d has an unsupported type", ErrInvalidDraft, index+1)
		}
	}
	return nil
}

func validLanguage(language string) bool {
	if language == "" || len(language) > 32 {
		return false
	}
	for _, character := range language {
		if (character >= 'a' && character <= 'z') || (character >= '0' && character <= '9') || strings.ContainsRune("+#._-", character) {
			continue
		}
		return false
	}
	return true
}

func validCalloutTone(tone CalloutTone) bool {
	return tone == CalloutInfo || tone == CalloutWarning || tone == CalloutImportant
}

func renderDocument(document LessonDocument) (LessonDocument, error) {
	document.Blocks = append([]Block(nil), document.Blocks...)
	for index := range document.Blocks {
		if document.Blocks[index].Kind == BlockCode {
			continue
		}
		rendered, err := renderMarkdown(document.Blocks[index].Body)
		if err != nil {
			return LessonDocument{}, fmt.Errorf("render block %d: %w", index+1, err)
		}
		document.Blocks[index].RenderedHTML = rendered
	}
	return document, nil
}

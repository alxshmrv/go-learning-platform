// Package learning owns the course tree, lesson working copies, published versions,
// content blocks, and the Draft/Preview/Published workflow.
package learning

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"platform/backend/internal/practice"
)

const (
	MaxBlocks          = 64
	MaxBlockBodyBytes  = 128 << 10
	MaxLessonBodyBytes = 1 << 20
)

var (
	ErrNotFound        = errors.New("lesson content not found")
	ErrConflict        = errors.New("lesson draft was changed by another request")
	ErrInvalidDraft    = errors.New("lesson draft is invalid")
	ErrInvalidState    = errors.New("lesson must be previewed before publishing")
	ErrTreeConflict    = errors.New("course tree was changed by another request")
	ErrInvalidTree     = errors.New("course tree is invalid")
	ErrInvalidImage    = errors.New("lesson image must be a PNG, JPEG, or WebP file up to 5 MiB")
	ErrImageNotFound   = errors.New("lesson image not found")
	ErrInvalidMarkdown = errors.New("markdown source is invalid")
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
	BlockTable            BlockKind = "table"
	BlockImage            BlockKind = "image"
	BlockVideo            BlockKind = "video"
	BlockPractice         BlockKind = "practice"
)

type CalloutTone string

const (
	CalloutInfo      CalloutTone = "info"
	CalloutWarning   CalloutTone = "warning"
	CalloutImportant CalloutTone = "important"
)

type Block struct {
	ID            string
	Position      int
	Kind          BlockKind
	Title         string
	Body          string
	Language      string
	CalloutTone   CalloutTone
	AssetID       string
	ImageAlt      string
	VideoProvider string
	VideoID       string
	VideoURL      string
	EmbedURL      string
	RenderedHTML  string
	TaskID        string
	TaskVersionID string
	Task          *practice.TaskDraft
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
	Revision int32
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
	UpdateCourseTree(context.Context, int32, Course) (Course, error)
	CreateContentAsset(context.Context, ContentAsset) error
	ContentAsset(context.Context, string) (ContentAsset, error)
}

type ObjectStore interface {
	Put(context.Context, string, string, io.Reader, int64) error
	Get(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

type ContentAsset struct {
	ID          string
	ObjectKey   string
	ContentType string
	ByteSize    int64
}

type Service struct {
	store         Store
	objects       ObjectStore
	reportCleanup func(context.Context, error)
}

func NewService(store Store, objects ObjectStore, reportCleanup func(context.Context, error)) *Service {
	return &Service{store: store, objects: objects, reportCleanup: reportCleanup}
}

func (service *Service) PublishedCourse(ctx context.Context) (Course, error) {
	return service.store.PublishedCourse(ctx)
}

func (service *Service) AdminCourse(ctx context.Context) (Course, error) {
	return service.store.AdminCourse(ctx)
}

func (service *Service) PreviewMarkdown(source string) (string, error) {
	if strings.TrimSpace(source) == "" || len(source) > MaxBlockBodyBytes || !utf8.ValidString(source) {
		return "", ErrInvalidMarkdown
	}
	rendered, err := renderMarkdown(source)
	if err != nil {
		return "", fmt.Errorf("preview markdown: %w", err)
	}
	return rendered, nil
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
	if hasPreservedPracticeSecrets(blocks) {
		current, err := service.store.WorkingLesson(ctx, lessonID)
		if err != nil {
			return LessonDocument{}, err
		}
		if current.Revision != expectedRevision {
			return LessonDocument{}, ErrConflict
		}
		if err := restorePracticeSecrets(blocks, current.Blocks); err != nil {
			return LessonDocument{}, err
		}
	}
	var err error
	blocks, err = normalizeBlocks(blocks)
	if err != nil {
		return LessonDocument{}, err
	}
	if err := validateDocument(title, summary, blocks); err != nil {
		return LessonDocument{}, err
	}
	if err := service.validateContentAssets(ctx, blocks); err != nil {
		return LessonDocument{}, err
	}
	return service.store.UpdateWorkingLesson(ctx, lessonID, expectedRevision, title, summary, blocks)
}

func hasPreservedPracticeSecrets(blocks []Block) bool {
	for _, block := range blocks {
		if block.Task != nil && (block.Task.PreserveSolutions || block.Task.PreserveHiddenChecks) {
			return true
		}
	}
	return false
}

func restorePracticeSecrets(requested, current []Block) error {
	currentTasks := make(map[string]*practice.TaskDraft)
	for _, block := range current {
		if block.Kind == BlockPractice && block.TaskID != "" && block.Task != nil {
			currentTasks[block.TaskID] = block.Task
		}
	}
	for index := range requested {
		block := &requested[index]
		if block.Kind != BlockPractice || block.Task == nil || (!block.Task.PreserveSolutions && !block.Task.PreserveHiddenChecks) {
			continue
		}
		stored := currentTasks[block.TaskID]
		if stored == nil {
			return fmt.Errorf("%w: block %d cannot preserve unknown practice secrets", ErrInvalidDraft, index+1)
		}
		if block.Task.PreserveSolutions {
			solutions := make(map[string]string, len(stored.Files))
			for _, file := range stored.Files {
				solutions[file.Path] = file.Solution
			}
			for fileIndex := range block.Task.Files {
				if block.Task.Files[fileIndex].Solution != "" {
					continue
				}
				block.Task.Files[fileIndex].Solution = solutions[block.Task.Files[fileIndex].Path]
			}
		}
		if block.Task.PreserveHiddenChecks {
			block.Task.HiddenChecks = append([]practice.HiddenCheck(nil), stored.HiddenChecks...)
		}
		block.Task.PreserveSolutions = false
		block.Task.PreserveHiddenChecks = false
	}
	return nil
}

func (service *Service) validateContentAssets(ctx context.Context, blocks []Block) error {
	seen := make(map[string]struct{})
	for index, block := range blocks {
		if block.Kind != BlockImage {
			continue
		}
		if _, exists := seen[block.AssetID]; exists {
			continue
		}
		seen[block.AssetID] = struct{}{}
		if _, err := service.store.ContentAsset(ctx, block.AssetID); errors.Is(err, ErrImageNotFound) {
			return fmt.Errorf("%w: block %d references an unknown image", ErrInvalidDraft, index+1)
		} else if err != nil {
			return fmt.Errorf("validate block %d image: %w", index+1, err)
		}
	}
	return nil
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

func normalizeBlocks(blocks []Block) ([]Block, error) {
	normalized := make([]Block, len(blocks))
	for index, block := range blocks {
		block.ID = ""
		block.Position = index
		block.Title = strings.TrimSpace(block.Title)
		block.Language = strings.TrimSpace(strings.ToLower(block.Language))
		block.AssetID = strings.TrimSpace(block.AssetID)
		block.ImageAlt = strings.TrimSpace(block.ImageAlt)
		block.VideoProvider = strings.TrimSpace(strings.ToLower(block.VideoProvider))
		block.VideoID = strings.TrimSpace(block.VideoID)
		block.VideoURL = strings.TrimSpace(block.VideoURL)
		block.EmbedURL = ""
		block.TaskID = strings.TrimSpace(block.TaskID)
		block.TaskVersionID = ""
		if block.Kind == BlockPractice {
			if block.Task == nil {
				return nil, fmt.Errorf("%w: block %d has no practice task", ErrInvalidDraft, index+1)
			}
			task := *block.Task
			task.ID = block.TaskID
			validated, err := practice.ValidateTaskDraft(task)
			if err != nil {
				return nil, fmt.Errorf("%w: block %d has an invalid practice task: %v", ErrInvalidDraft, index+1, err)
			}
			block.Task = &validated
		}
		if block.Kind == BlockVideo && block.VideoURL != "" {
			provider, videoID, err := normalizeVideoURL(block.VideoURL)
			if err != nil {
				return nil, fmt.Errorf("%w: block %d has an unsafe video URL", ErrInvalidDraft, index+1)
			}
			block.VideoProvider = provider
			block.VideoID = videoID
		}
		block.RenderedHTML = ""
		normalized[index] = block
	}
	return normalized, nil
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
		totalBytes += len(block.Body) + len(block.ImageAlt) + len(block.VideoURL)
		bodyRequired := block.Kind != BlockImage && block.Kind != BlockVideo && block.Kind != BlockPractice
		if (bodyRequired && strings.TrimSpace(block.Body) == "") || (!bodyRequired && block.Body != "") || len(block.Body) > MaxBlockBodyBytes || totalBytes > MaxLessonBodyBytes {
			return fmt.Errorf("%w: block %d body is empty or too large", ErrInvalidDraft, index+1)
		}
		if utf8.RuneCountInString(block.Title) > 160 {
			return fmt.Errorf("%w: block %d title is too long", ErrInvalidDraft, index+1)
		}
		switch block.Kind {
		case BlockMarkdown, BlockCSharpComparison:
			if hasMediaOrCodeFields(block) {
				return fmt.Errorf("%w: block %d has fields that do not belong to its type", ErrInvalidDraft, index+1)
			}
		case BlockTable:
			if hasMediaOrCodeFields(block) {
				return fmt.Errorf("%w: block %d has fields that do not belong to its type", ErrInvalidDraft, index+1)
			}
			rendered, err := renderMarkdown(block.Body)
			if err != nil || !strings.Contains(rendered, "<table>") {
				return fmt.Errorf("%w: block %d does not contain a Markdown table", ErrInvalidDraft, index+1)
			}
		case BlockCode:
			if !validLanguage(block.Language) || block.CalloutTone != "" || block.AssetID != "" || block.ImageAlt != "" || block.VideoProvider != "" || block.VideoID != "" || block.VideoURL != "" || hasPracticeFields(block) {
				return fmt.Errorf("%w: block %d has an invalid code language", ErrInvalidDraft, index+1)
			}
		case BlockCallout:
			if block.Language != "" || !validCalloutTone(block.CalloutTone) || block.AssetID != "" || block.ImageAlt != "" || block.VideoProvider != "" || block.VideoID != "" || block.VideoURL != "" || hasPracticeFields(block) {
				return fmt.Errorf("%w: block %d has an invalid callout tone", ErrInvalidDraft, index+1)
			}
		case BlockImage:
			if block.AssetID == "" || block.ImageAlt == "" || utf8.RuneCountInString(block.ImageAlt) > 300 || block.Language != "" || block.CalloutTone != "" || block.VideoProvider != "" || block.VideoID != "" || block.VideoURL != "" || hasPracticeFields(block) {
				return fmt.Errorf("%w: block %d has invalid image fields", ErrInvalidDraft, index+1)
			}
		case BlockVideo:
			if block.VideoProvider != "youtube" || !validYouTubeID(block.VideoID) || block.Language != "" || block.CalloutTone != "" || block.AssetID != "" || block.ImageAlt != "" || block.EmbedURL != "" || hasPracticeFields(block) {
				return fmt.Errorf("%w: block %d has invalid video fields", ErrInvalidDraft, index+1)
			}
		case BlockPractice:
			if block.Title != "" || block.Body != "" || block.Language != "" || block.CalloutTone != "" || block.AssetID != "" || block.ImageAlt != "" || block.VideoProvider != "" || block.VideoID != "" || block.VideoURL != "" || block.EmbedURL != "" || block.Task == nil {
				return fmt.Errorf("%w: block %d has invalid practice fields", ErrInvalidDraft, index+1)
			}
			if _, err := practice.ValidateTaskDraft(*block.Task); err != nil {
				return fmt.Errorf("%w: block %d has an invalid practice task", ErrInvalidDraft, index+1)
			}
		default:
			return fmt.Errorf("%w: block %d has an unsupported type", ErrInvalidDraft, index+1)
		}
	}
	return nil
}

func hasMediaOrCodeFields(block Block) bool {
	return block.Language != "" || block.CalloutTone != "" || block.AssetID != "" || block.ImageAlt != "" || block.VideoProvider != "" || block.VideoID != "" || block.VideoURL != "" || block.EmbedURL != "" || block.TaskID != "" || block.TaskVersionID != "" || block.Task != nil
}

func hasPracticeFields(block Block) bool {
	return block.TaskID != "" || block.TaskVersionID != "" || block.Task != nil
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
		switch document.Blocks[index].Kind {
		case BlockCode, BlockImage, BlockPractice:
			continue
		case BlockVideo:
			document.Blocks[index].VideoURL = canonicalVideoURL(document.Blocks[index].VideoProvider, document.Blocks[index].VideoID)
			document.Blocks[index].EmbedURL = videoEmbedURL(document.Blocks[index].VideoProvider, document.Blocks[index].VideoID)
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

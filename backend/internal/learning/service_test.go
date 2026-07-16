package learning

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"platform/backend/internal/practice"
)

type fakeStore struct {
	working      LessonDocument
	published    LessonDocument
	updateCalled bool
	previewCalls int
	publishCalls int
	tree         Course
	asset        ContentAsset
	assetErr     error
}

func (store *fakeStore) PublishedCourse(context.Context) (Course, error) { return Course{}, nil }
func (store *fakeStore) AdminCourse(context.Context) (Course, error)     { return Course{}, nil }
func (store *fakeStore) PublishedLesson(context.Context, string) (LessonDocument, error) {
	return store.published, nil
}
func (store *fakeStore) PublishedLessonVersion(context.Context, string, int) (LessonDocument, error) {
	return store.published, nil
}
func (store *fakeStore) WorkingLesson(context.Context, string) (LessonDocument, error) {
	return store.working, nil
}
func (store *fakeStore) UpdateWorkingLesson(_ context.Context, _ string, expected int32, title, summary string, blocks []Block) (LessonDocument, error) {
	if store.working.Revision != expected {
		return LessonDocument{}, ErrConflict
	}
	store.updateCalled = true
	store.working.Status = StatusDraft
	store.working.Revision++
	store.working.Title = title
	store.working.Summary = summary
	store.working.Blocks = blocks
	return store.working, nil
}
func (store *fakeStore) MarkPreview(_ context.Context, _ string, expected int32) (LessonDocument, error) {
	if store.working.Revision != expected {
		return LessonDocument{}, ErrConflict
	}
	store.previewCalls++
	store.working.Status = StatusPreview
	store.working.Revision++
	return store.working, nil
}
func (store *fakeStore) Publish(_ context.Context, _ string, expected int32) (LessonDocument, LessonDocument, error) {
	if store.working.Revision != expected {
		return LessonDocument{}, LessonDocument{}, ErrConflict
	}
	store.publishCalls++
	store.published = store.working
	store.published.Status = StatusPublished
	store.published.VersionNumber++
	store.working.Status = StatusDraft
	store.working.Revision++
	return store.published, store.working, nil
}
func (store *fakeStore) UpdateCourseTree(_ context.Context, _ int32, course Course) (Course, error) {
	store.tree = course
	return course, nil
}
func (store *fakeStore) CreateContentAsset(_ context.Context, asset ContentAsset) error {
	if store.assetErr != nil {
		return store.assetErr
	}
	store.asset = asset
	return nil
}
func (store *fakeStore) ContentAsset(_ context.Context, assetID string) (ContentAsset, error) {
	if store.asset.ID == "" || store.asset.ID != assetID {
		return ContentAsset{}, ErrImageNotFound
	}
	return store.asset, nil
}

type fakeObjectStore struct {
	data        []byte
	contentType string
	key         string
	deletedKey  string
}

func (store *fakeObjectStore) Put(_ context.Context, key, contentType string, source io.Reader, size int64) error {
	data, err := io.ReadAll(source)
	if err != nil {
		return err
	}
	if int64(len(data)) != size {
		return errors.New("unexpected object size")
	}
	store.key = key
	store.contentType = contentType
	store.data = data
	return nil
}

func (store *fakeObjectStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	if key != store.key {
		return nil, errors.New("object not found")
	}
	return io.NopCloser(bytes.NewReader(store.data)), nil
}

func (store *fakeObjectStore) Delete(_ context.Context, key string) error {
	store.deletedKey = key
	return nil
}

func validWorkingDocument() LessonDocument {
	return LessonDocument{
		LessonID: "lesson-1", Status: StatusDraft, Revision: 1, Title: "Черновик",
		Blocks: []Block{{Kind: BlockMarkdown, Body: "Текст"}},
	}
}

func TestServiceRequiresPreviewBeforePublishingAndResetsWorkingCopy(t *testing.T) {
	store := &fakeStore{working: validWorkingDocument()}
	service := NewService(store, nil, nil)

	if _, _, err := service.Publish(t.Context(), "lesson-1", 1); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("Publish() before preview error = %v", err)
	}
	preview, err := service.Preview(t.Context(), "lesson-1", 1)
	if err != nil || preview.Status != StatusPreview || preview.Revision != 2 {
		t.Fatalf("Preview() = %+v, %v", preview, err)
	}
	published, working, err := service.Publish(t.Context(), "lesson-1", 2)
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if published.Status != StatusPublished || working.Status != StatusDraft || working.Revision != 3 {
		t.Fatalf("Publish() published = %+v, working = %+v", published, working)
	}
	if store.previewCalls != 1 || store.publishCalls != 1 {
		t.Fatalf("store calls preview=%d publish=%d", store.previewCalls, store.publishCalls)
	}
}

func TestServiceEditingPreviewReturnsWorkingCopyToDraft(t *testing.T) {
	working := validWorkingDocument()
	working.Status = StatusPreview
	store := &fakeStore{working: working}
	service := NewService(store, nil, nil)

	updated, err := service.UpdateWorkingLesson(t.Context(), "lesson-1", 1, " Новая версия ", " summary ", []Block{
		{Kind: BlockCode, Title: " main.go ", Body: " package main ", Language: " GO "},
	})
	if err != nil {
		t.Fatalf("UpdateWorkingLesson() error = %v", err)
	}
	if !store.updateCalled || updated.Status != StatusDraft || updated.Title != "Новая версия" {
		t.Fatalf("updated = %+v", updated)
	}
	if updated.Blocks[0].Position != 0 || updated.Blocks[0].Language != "go" || updated.Blocks[0].Body != " package main " {
		t.Fatalf("normalized block = %+v", updated.Blocks[0])
	}
}

func TestServicePreservesWriteOnlyPracticeSecretsDuringOrdinaryDraftEdit(t *testing.T) {
	storedTask := &practice.TaskDraft{
		ID: "task-1", Kind: practice.TaskGoTest, Title: "Add", Instructions: "Implement Add.",
		Files:        []practice.FileTemplate{{Path: "main.go", Starter: "package task\n", Solution: "package task\nfunc Add() {}\n"}},
		HiddenChecks: []practice.HiddenCheck{{Kind: practice.CheckGoTest, Path: "add_test.go", Source: "package task\n"}},
	}
	working := validWorkingDocument()
	working.Blocks = []Block{{Kind: BlockPractice, TaskID: "task-1", Task: storedTask}}
	store := &fakeStore{working: working}
	service := NewService(store, nil, nil)

	redacted := &practice.TaskDraft{
		ID: "task-1", Kind: practice.TaskGoTest, Title: "Add updated", Instructions: "Implement Add safely.",
		Files:             []practice.FileTemplate{{Path: "main.go", Starter: "package task\n"}},
		PreserveSolutions: true, PreserveHiddenChecks: true,
	}
	updated, err := service.UpdateWorkingLesson(t.Context(), "lesson-1", 1, "Практика", "", []Block{{
		Kind: BlockPractice, TaskID: "task-1", Task: redacted,
	}})
	if err != nil {
		t.Fatalf("UpdateWorkingLesson() error = %v", err)
	}
	task := updated.Blocks[0].Task
	if task == nil || task.Files[0].Solution != storedTask.Files[0].Solution || len(task.HiddenChecks) != 1 || task.HiddenChecks[0].Source != storedTask.HiddenChecks[0].Source || task.PreserveSolutions || task.PreserveHiddenChecks {
		t.Fatalf("persisted practice task = %+v", task)
	}
}

func TestServiceRendersWorkingPreviewWhenAdminReloads(t *testing.T) {
	working := validWorkingDocument()
	working.Status = StatusPreview
	store := &fakeStore{working: working}
	service := NewService(store, nil, nil)

	preview, err := service.WorkingLesson(t.Context(), "lesson-1")
	if err != nil {
		t.Fatalf("WorkingLesson() error = %v", err)
	}
	if !strings.Contains(preview.Blocks[0].RenderedHTML, "<p>Текст</p>") {
		t.Fatalf("reloaded preview block = %+v", preview.Blocks[0])
	}
}

func TestServiceRejectsInvalidTypedBlocksBeforePersistence(t *testing.T) {
	store := &fakeStore{working: validWorkingDocument()}
	service := NewService(store, nil, nil)

	tests := []struct {
		name  string
		block Block
	}{
		{name: "unknown_type", block: Block{Kind: "video", Body: "x"}},
		{name: "code_without_language", block: Block{Kind: BlockCode, Body: "package main"}},
		{name: "callout_without_tone", block: Block{Kind: BlockCallout, Body: "Важно"}},
		{name: "comparison_with_code_fields", block: Block{Kind: BlockCSharpComparison, Body: "Сравнение", Language: "go"}},
		{name: "table_without_table_syntax", block: Block{Kind: BlockTable, Body: "обычный текст"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.UpdateWorkingLesson(t.Context(), "lesson-1", 1, "Урок", "", []Block{test.block})
			if !errors.Is(err, ErrInvalidDraft) {
				t.Fatalf("error = %v", err)
			}
		})
	}
	if store.updateCalled {
		t.Fatal("invalid draft reached persistence")
	}
}

func TestServiceNormalizesStage2BBlocksBeforePersistenceAndRendering(t *testing.T) {
	store := &fakeStore{working: validWorkingDocument(), asset: ContentAsset{ID: "asset-1"}}
	service := NewService(store, nil, nil)
	blocks := []Block{
		{Kind: BlockTable, Title: " Сравнение ", Body: "| Go | C# |\n| --- | --- |\n| goroutine | Task |"},
		{Kind: BlockImage, Title: " Схема ", AssetID: " asset-1 ", ImageAlt: " Поток данных "},
		{Kind: BlockVideo, Title: " Разбор ", VideoURL: " https://youtu.be/dQw4w9WgXcQ "},
	}

	updated, err := service.UpdateWorkingLesson(t.Context(), "lesson-1", 1, "Stage 2B", "", blocks)
	if err != nil {
		t.Fatalf("UpdateWorkingLesson() error = %v", err)
	}
	if updated.Blocks[0].Kind != BlockTable || updated.Blocks[1].AssetID != "asset-1" || updated.Blocks[1].ImageAlt != "Поток данных" {
		t.Fatalf("normalized blocks = %+v", updated.Blocks)
	}
	video := updated.Blocks[2]
	if video.VideoProvider != "youtube" || video.VideoID != "dQw4w9WgXcQ" || video.VideoURL == "" {
		t.Fatalf("normalized video = %+v", video)
	}

	rendered, err := renderDocument(LessonDocument{Blocks: updated.Blocks})
	if err != nil {
		t.Fatalf("renderDocument() error = %v", err)
	}
	if !strings.Contains(rendered.Blocks[0].RenderedHTML, "<table>") {
		t.Fatalf("table render = %s", rendered.Blocks[0].RenderedHTML)
	}
	if rendered.Blocks[2].VideoURL != "https://www.youtube.com/watch?v=dQw4w9WgXcQ" || rendered.Blocks[2].EmbedURL != "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ" {
		t.Fatalf("rendered video = %+v", rendered.Blocks[2])
	}
}

func TestServiceRejectsUnknownContentImageBeforeDraftPersistence(t *testing.T) {
	store := &fakeStore{working: validWorkingDocument()}
	service := NewService(store, nil, nil)

	_, err := service.UpdateWorkingLesson(t.Context(), "lesson-1", 1, "Урок", "", []Block{{
		Kind: BlockImage, AssetID: "missing", ImageAlt: "Схема",
	}})
	if !errors.Is(err, ErrInvalidDraft) {
		t.Fatalf("unknown image error = %v", err)
	}
	if store.updateCalled {
		t.Fatal("unknown image reached persistence")
	}
}

func TestServiceRejectsUnsafeVideoBeforePersistence(t *testing.T) {
	store := &fakeStore{working: validWorkingDocument()}
	service := NewService(store, nil, nil)

	_, err := service.UpdateWorkingLesson(t.Context(), "lesson-1", 1, "Урок", "", []Block{{
		Kind: BlockVideo, VideoURL: "https://evil.example/embed/dQw4w9WgXcQ",
	}})
	if !errors.Is(err, ErrInvalidDraft) {
		t.Fatalf("unsafe video error = %v", err)
	}
	if store.updateCalled {
		t.Fatal("unsafe video reached persistence")
	}
}

func TestServiceNormalizesCourseTreeOrderingAndRejectsDuplicateIdentity(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, nil, nil)
	course := Course{Title: " Курс ", Sections: []Section{
		{
			ID: "section-b", Title: " Второй ",
			Modules: []Module{{
				ID: "module-b", Title: " Модуль B ",
				Lessons: []LessonSummary{{ID: "lesson-b", Slug: "LESSON-B"}},
			}},
		},
		{
			Title: " Новый ",
			Modules: []Module{{
				Title:   " Новый модуль ",
				Lessons: []LessonSummary{{Slug: " NEW-LESSON ", Title: " Новый урок "}},
			}},
		},
	}}

	updated, err := service.UpdateCourseTree(t.Context(), 4, course)
	if err != nil {
		t.Fatalf("UpdateCourseTree() error = %v", err)
	}
	if updated.Title != "Курс" || updated.Sections[1].Position != 1 || updated.Sections[1].Modules[0].Lessons[0].Slug != "new-lesson" {
		t.Fatalf("normalized tree = %+v", updated)
	}

	course.Sections[1].ID = "section-b"
	if _, err := service.UpdateCourseTree(t.Context(), 4, course); !errors.Is(err, ErrInvalidTree) {
		t.Fatalf("duplicate section error = %v", err)
	}
}

func TestServiceStoresAndOpensValidatedPrivateContentImage(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0, 'I', 'H', 'D', 'R'}
	metadata := &fakeStore{}
	objects := &fakeObjectStore{}
	service := NewService(metadata, objects, nil)

	asset, err := service.UploadContentImage(t.Context(), "image/png", png)
	if err != nil {
		t.Fatalf("UploadContentImage() error = %v", err)
	}
	if asset.ID == "" || metadata.asset.ID != asset.ID || objects.contentType != "image/png" || !bytes.Equal(objects.data, png) {
		t.Fatalf("asset=%+v metadata=%+v object=%x", asset, metadata.asset, objects.data)
	}
	body, contentType, err := service.OpenContentImage(t.Context(), asset.ID)
	if err != nil {
		t.Fatalf("OpenContentImage() error = %v", err)
	}
	defer body.Close()
	read, _ := io.ReadAll(body)
	if contentType != "image/png" || !bytes.Equal(read, png) {
		t.Fatalf("opened content type=%q data=%x", contentType, read)
	}
}

func TestServiceRejectsInvalidContentImagesBeforeObjectStorage(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0, 'I', 'H', 'D', 'R'}
	tests := []struct {
		name         string
		declaredType string
		data         []byte
	}{
		{name: "empty", declaredType: "image/png"},
		{name: "declared_type_mismatch", declaredType: "image/jpeg", data: png},
		{name: "unsupported_content", declaredType: "text/plain", data: []byte("not an image")},
		{name: "oversized", declaredType: "image/png", data: make([]byte, MaxContentImageBytes+1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			objects := &fakeObjectStore{}
			service := NewService(&fakeStore{}, objects, nil)
			if _, err := service.UploadContentImage(t.Context(), test.declaredType, test.data); !errors.Is(err, ErrInvalidImage) {
				t.Fatalf("UploadContentImage() error = %v", err)
			}
			if objects.key != "" {
				t.Fatalf("invalid image stored as %q", objects.key)
			}
		})
	}
}

func TestServiceRemovesObjectWhenContentImageMetadataWriteFails(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0, 'I', 'H', 'D', 'R'}
	metadata := &fakeStore{assetErr: errors.New("database unavailable")}
	objects := &fakeObjectStore{}
	service := NewService(metadata, objects, nil)

	if _, err := service.UploadContentImage(t.Context(), "image/png", png); err == nil {
		t.Fatal("UploadContentImage() error = nil")
	}
	if objects.deletedKey == "" || objects.deletedKey != objects.key {
		t.Fatalf("cleanup key=%q, stored key=%q", objects.deletedKey, objects.key)
	}
}

func TestMarkdownRendererRejectsRawHTMLAndUnsafeLinks(t *testing.T) {
	rendered, err := renderMarkdown("# Заголовок\n\n<script>alert(1)</script>\n\n[опасно](javascript:alert(1)) [безопасно](https://go.dev)")
	if err != nil {
		t.Fatalf("renderMarkdown() error = %v", err)
	}
	for _, forbidden := range []string{"<script", "alert(1)", "javascript:"} {
		if strings.Contains(rendered, forbidden) {
			t.Fatalf("rendered markdown contains %q: %s", forbidden, rendered)
		}
	}
	if !strings.Contains(rendered, `href="https://go.dev"`) || !strings.Contains(rendered, `rel="noopener noreferrer"`) {
		t.Fatalf("safe link contract missing: %s", rendered)
	}
	if safeMarkdownURL("  //evil.example/path") {
		t.Fatal("safeMarkdownURL() accepted a whitespace-prefixed protocol-relative URL")
	}
}

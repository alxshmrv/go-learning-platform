package learning

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeStore struct {
	working      LessonDocument
	published    LessonDocument
	updateCalled bool
	previewCalls int
	publishCalls int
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

func validWorkingDocument() LessonDocument {
	return LessonDocument{
		LessonID: "lesson-1", Status: StatusDraft, Revision: 1, Title: "Черновик",
		Blocks: []Block{{Kind: BlockMarkdown, Body: "Текст"}},
	}
}

func TestServiceRequiresPreviewBeforePublishingAndResetsWorkingCopy(t *testing.T) {
	store := &fakeStore{working: validWorkingDocument()}
	service := NewService(store)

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
	service := NewService(store)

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

func TestServiceRendersWorkingPreviewWhenAdminReloads(t *testing.T) {
	working := validWorkingDocument()
	working.Status = StatusPreview
	store := &fakeStore{working: working}
	service := NewService(store)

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
	service := NewService(store)

	tests := []struct {
		name  string
		block Block
	}{
		{name: "unknown_type", block: Block{Kind: "video", Body: "x"}},
		{name: "code_without_language", block: Block{Kind: BlockCode, Body: "package main"}},
		{name: "callout_without_tone", block: Block{Kind: BlockCallout, Body: "Важно"}},
		{name: "comparison_with_code_fields", block: Block{Kind: BlockCSharpComparison, Body: "Сравнение", Language: "go"}},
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

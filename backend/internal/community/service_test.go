package community

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type serviceStore struct {
	threads  []Thread
	comments []Comment
	created  CreateInput
	err      error
}

func (store *serviceStore) ListThreads(_ context.Context, _ Target, _ Cursor, limit int) ([]Thread, error) {
	if store.err != nil {
		return nil, store.err
	}
	if limit < len(store.threads) {
		return store.threads[:limit], nil
	}
	return store.threads, nil
}
func (store *serviceStore) Create(_ context.Context, input CreateInput) (Comment, error) {
	store.created = input
	return Comment{ID: "comment", Body: input.Body}, store.err
}
func (store *serviceStore) DeleteOwned(context.Context, string, string) error { return store.err }
func (store *serviceStore) ListModeration(_ context.Context, _ Cursor, limit int) ([]Comment, error) {
	if limit < len(store.comments) {
		return store.comments[:limit], nil
	}
	return store.comments, store.err
}
func (store *serviceStore) SetHidden(context.Context, string, string, bool) error { return store.err }
func (store *serviceStore) DeleteAny(context.Context, string, string) error       { return store.err }
func (store *serviceStore) SetRestriction(context.Context, string, string, bool) error {
	return store.err
}

func TestCreateValidatesAndNormalizesComment(t *testing.T) {
	t.Parallel()
	store := &serviceStore{}
	service := NewService(store)
	comment, err := service.Create(t.Context(), CreateInput{
		Subject: " student ", Target: Target{Kind: TargetLesson, ID: " lesson "},
		ParentID: " root ", Body: "  Привет, 世界  ",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if comment.Body != "Привет, 世界" || store.created.Subject != "student" || store.created.Target.ID != "lesson" || store.created.ParentID != "root" {
		t.Fatalf("created = %+v, input = %+v", comment, store.created)
	}
	if _, err := service.Create(t.Context(), CreateInput{
		Subject: "student", Target: Target{Kind: TargetProject, ID: "project"}, Body: "Проект",
	}); err != nil {
		t.Fatalf("project comment error = %v", err)
	}

	for name, input := range map[string]CreateInput{
		"missing subject": {Target: Target{Kind: TargetLesson, ID: "lesson"}, Body: "ok"},
		"unknown target":  {Subject: "student", Target: Target{Kind: "unknown", ID: "project"}, Body: "ok"},
		"blank body":      {Subject: "student", Target: Target{Kind: TargetTask, ID: "task"}, Body: " \n "},
		"too long":        {Subject: "student", Target: Target{Kind: TargetTask, ID: "task"}, Body: strings.Repeat("я", MaxBodyRunes+1)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := service.Create(t.Context(), input); !errors.Is(err, ErrInvalid) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestListUsesOpaqueRootCursorAndBounds(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	store := &serviceStore{threads: []Thread{
		{Root: Comment{ID: "one", CreatedAt: base}},
		{Root: Comment{ID: "two", CreatedAt: base.Add(time.Minute)}},
		{Root: Comment{ID: "three", CreatedAt: base.Add(2 * time.Minute)}},
	}}
	page, err := NewService(store).List(t.Context(), Target{Kind: TargetLesson, ID: "lesson"}, "", 2)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(page.Threads) != 2 || page.NextCursor == "" {
		t.Fatalf("page = %+v", page)
	}
	cursor, _, err := pageInput(page.NextCursor, 2)
	if err != nil || cursor.ID != "two" || !cursor.CreatedAt.Equal(base.Add(time.Minute)) {
		t.Fatalf("cursor = %+v, %v", cursor, err)
	}

	for _, test := range []struct {
		cursor string
		limit  int
	}{{cursor: "not-base64", limit: 2}, {limit: -1}, {limit: MaxPageSize + 1}} {
		if _, err := NewService(store).List(t.Context(), Target{Kind: TargetLesson, ID: "lesson"}, test.cursor, test.limit); !errors.Is(err, ErrInvalid) {
			t.Fatalf("List(%q, %d) error = %v", test.cursor, test.limit, err)
		}
	}
}

func TestServicePreservesStableStoreErrors(t *testing.T) {
	t.Parallel()
	for _, expected := range []error{ErrNotFound, ErrForbidden, ErrWriteRestricted, ErrReplyUnavailable} {
		store := &serviceStore{err: expected}
		service := NewService(store)
		if _, err := service.Create(t.Context(), CreateInput{Subject: "student", Target: Target{Kind: TargetTask, ID: "task"}, Body: "ok"}); !errors.Is(err, expected) {
			t.Fatalf("Create() error = %v, want %v", err, expected)
		}
	}
}

package community

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxBodyRunes    = 2000
	DefaultPageSize = 20
	MaxPageSize     = 50
)

var (
	ErrInvalid          = errors.New("invalid community request")
	ErrNotFound         = errors.New("community target or comment not found")
	ErrForbidden        = errors.New("community action is forbidden")
	ErrWriteRestricted  = errors.New("community writes are restricted")
	ErrReplyUnavailable = errors.New("community reply is unavailable")
)

type TargetKind string

const (
	TargetLesson  TargetKind = "lesson"
	TargetTask    TargetKind = "task"
	TargetProject TargetKind = "project"
)

type Target struct {
	Kind TargetKind
	ID   string
}

type Comment struct {
	ID               string
	Target           Target
	ParentID         string
	AuthorSub        string
	AuthorName       string
	Body             string
	Hidden           bool
	Deleted          bool
	AuthorRestricted bool
	CreatedAt        time.Time
}

type Thread struct {
	Root    Comment
	Replies []Comment
}

type Cursor struct {
	CreatedAt time.Time
	ID        string
	Valid     bool
}

type CreateInput struct {
	Subject  string
	Target   Target
	ParentID string
	Body     string
}

type Page struct {
	Threads    []Thread
	NextCursor string
}

type ModerationPage struct {
	Comments   []Comment
	NextCursor string
}

type Store interface {
	ListThreads(context.Context, Target, Cursor, int) ([]Thread, error)
	Create(context.Context, CreateInput) (Comment, error)
	DeleteOwned(context.Context, string, string) error
	ListModeration(context.Context, Cursor, int) ([]Comment, error)
	SetHidden(context.Context, string, string, bool) error
	DeleteAny(context.Context, string, string) error
	SetRestriction(context.Context, string, string, bool) error
}

type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }

func (service *Service) List(ctx context.Context, target Target, cursorToken string, limit int) (Page, error) {
	target.ID = strings.TrimSpace(target.ID)
	if !validTarget(target) {
		return Page{}, ErrInvalid
	}
	cursor, pageSize, err := pageInput(cursorToken, limit)
	if err != nil {
		return Page{}, err
	}
	threads, err := service.store.ListThreads(ctx, target, cursor, pageSize+1)
	if err != nil {
		return Page{}, err
	}
	page := Page{Threads: threads}
	if len(page.Threads) > pageSize {
		page.Threads = page.Threads[:pageSize]
		page.NextCursor = encodeCursor(page.Threads[len(page.Threads)-1].Root)
	}
	return page, nil
}

func (service *Service) Create(ctx context.Context, input CreateInput) (Comment, error) {
	input.Subject = strings.TrimSpace(input.Subject)
	input.Target.ID = strings.TrimSpace(input.Target.ID)
	input.ParentID = strings.TrimSpace(input.ParentID)
	input.Body = strings.TrimSpace(input.Body)
	if input.Subject == "" || !validTarget(input.Target) || input.Body == "" ||
		!utf8.ValidString(input.Body) || utf8.RuneCountInString(input.Body) > MaxBodyRunes {
		return Comment{}, ErrInvalid
	}
	return service.store.Create(ctx, input)
}

func (service *Service) Delete(ctx context.Context, subject, commentID string) error {
	subject, commentID = strings.TrimSpace(subject), strings.TrimSpace(commentID)
	if subject == "" || commentID == "" {
		return ErrInvalid
	}
	return service.store.DeleteOwned(ctx, subject, commentID)
}

func (service *Service) ListModeration(ctx context.Context, cursorToken string, limit int) (ModerationPage, error) {
	cursor, pageSize, err := pageInput(cursorToken, limit)
	if err != nil {
		return ModerationPage{}, err
	}
	comments, err := service.store.ListModeration(ctx, cursor, pageSize+1)
	if err != nil {
		return ModerationPage{}, err
	}
	page := ModerationPage{Comments: comments}
	if len(page.Comments) > pageSize {
		page.Comments = page.Comments[:pageSize]
		page.NextCursor = encodeCursor(page.Comments[len(page.Comments)-1])
	}
	return page, nil
}

func (service *Service) SetHidden(ctx context.Context, adminSub, commentID string, hidden bool) error {
	adminSub, commentID = strings.TrimSpace(adminSub), strings.TrimSpace(commentID)
	if adminSub == "" || commentID == "" {
		return ErrInvalid
	}
	return service.store.SetHidden(ctx, adminSub, commentID, hidden)
}

func (service *Service) DeleteAny(ctx context.Context, adminSub, commentID string) error {
	adminSub, commentID = strings.TrimSpace(adminSub), strings.TrimSpace(commentID)
	if adminSub == "" || commentID == "" {
		return ErrInvalid
	}
	return service.store.DeleteAny(ctx, adminSub, commentID)
}

func (service *Service) SetRestriction(ctx context.Context, adminSub, userSub string, restricted bool) error {
	adminSub, userSub = strings.TrimSpace(adminSub), strings.TrimSpace(userSub)
	if adminSub == "" || userSub == "" {
		return ErrInvalid
	}
	return service.store.SetRestriction(ctx, adminSub, userSub, restricted)
}

func validTarget(target Target) bool {
	return (target.Kind == TargetLesson || target.Kind == TargetTask || target.Kind == TargetProject) && strings.TrimSpace(target.ID) != ""
}

type cursorPayload struct {
	CreatedAt time.Time `json:"createdAt"`
	ID        string    `json:"id"`
}

func pageInput(token string, limit int) (Cursor, int, error) {
	if limit == 0 {
		limit = DefaultPageSize
	}
	if limit < 1 || limit > MaxPageSize {
		return Cursor{}, 0, ErrInvalid
	}
	if token == "" {
		return Cursor{}, limit, nil
	}
	if len(token) > 512 {
		return Cursor{}, 0, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return Cursor{}, 0, ErrInvalid
	}
	var payload cursorPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.CreatedAt.IsZero() || strings.TrimSpace(payload.ID) == "" {
		return Cursor{}, 0, ErrInvalid
	}
	return Cursor{CreatedAt: payload.CreatedAt.UTC(), ID: payload.ID, Valid: true}, limit, nil
}

func encodeCursor(comment Comment) string {
	raw, _ := json.Marshal(cursorPayload{CreatedAt: comment.CreatedAt.UTC(), ID: comment.ID})
	return base64.RawURLEncoding.EncodeToString(raw)
}

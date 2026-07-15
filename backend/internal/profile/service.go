// Package profile owns the authenticated user's application profile.
package profile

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

	"platform/backend/internal/auth"
)

const (
	MaxAvatarBytes       int64 = 2 << 20
	avatarCleanupTimeout       = 3 * time.Second
)

var (
	ErrNotFound           = errors.New("profile not found")
	ErrInvalidDisplayName = errors.New("display name must contain from 1 to 80 characters")
	ErrInvalidAvatar      = errors.New("avatar must be a PNG, JPEG, or WebP image up to 2 MiB")
	ErrAvatarNotFound     = errors.New("avatar not found")
)

type Profile struct {
	Subject           string
	DisplayName       string
	AutoExpandCSharp  bool
	AvatarObjectKey   string
	AvatarContentType string
}

type Repository interface {
	Get(context.Context, string) (Profile, error)
	Ensure(context.Context, string, string) (Profile, error)
	Update(context.Context, string, string, bool) (Profile, error)
	SwapAvatar(context.Context, string, string, string) (Profile, string, error)
	ClearAvatar(context.Context, string) (Profile, string, error)
}

type ObjectStore interface {
	Put(context.Context, string, string, io.Reader, int64) error
	Get(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

type Service struct {
	repository    Repository
	objects       ObjectStore
	reportCleanup func(context.Context, error)
}

func NewService(repository Repository, objects ObjectStore, reportCleanup func(context.Context, error)) *Service {
	return &Service{repository: repository, objects: objects, reportCleanup: reportCleanup}
}

func (service *Service) Get(ctx context.Context, identity auth.Identity) (Profile, error) {
	current, err := service.repository.Get(ctx, identity.Subject)
	if err == nil {
		return current, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return Profile{}, err
	}
	return service.repository.Ensure(ctx, identity.Subject, initialDisplayName(identity))
}

func (service *Service) Update(ctx context.Context, identity auth.Identity, displayName string, autoExpand bool) (Profile, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" || utf8.RuneCountInString(displayName) > 80 {
		return Profile{}, ErrInvalidDisplayName
	}
	if _, err := service.Get(ctx, identity); err != nil {
		return Profile{}, err
	}
	return service.repository.Update(ctx, identity.Subject, displayName, autoExpand)
}

func (service *Service) PutAvatar(ctx context.Context, identity auth.Identity, contentType string, data []byte) (Profile, error) {
	if int64(len(data)) == 0 || int64(len(data)) > MaxAvatarBytes || !allowedContentType(contentType) {
		return Profile{}, ErrInvalidAvatar
	}
	if _, err := service.Get(ctx, identity); err != nil {
		return Profile{}, err
	}

	key, err := avatarKey(identity.Subject)
	if err != nil {
		return Profile{}, err
	}
	if err := service.objects.Put(ctx, key, contentType, bytes.NewReader(data), int64(len(data))); err != nil {
		service.cleanup(ctx, key, "remove avatar after failed upload")
		return Profile{}, fmt.Errorf("store avatar: %w", err)
	}

	updated, previousKey, err := service.repository.SwapAvatar(ctx, identity.Subject, key, contentType)
	if err != nil {
		service.cleanup(ctx, key, "remove avatar after failed reference swap")
		return Profile{}, fmt.Errorf("save avatar reference: %w", err)
	}
	if previousKey != "" && previousKey != key {
		service.cleanup(ctx, previousKey, "remove replaced avatar")
	}
	return updated, nil
}

func (service *Service) OpenAvatar(ctx context.Context, identity auth.Identity) (io.ReadCloser, string, error) {
	current, err := service.Get(ctx, identity)
	if err != nil {
		return nil, "", err
	}
	if current.AvatarObjectKey == "" {
		return nil, "", ErrAvatarNotFound
	}
	body, err := service.objects.Get(ctx, current.AvatarObjectKey)
	if err != nil {
		return nil, "", fmt.Errorf("open avatar: %w", err)
	}
	return body, current.AvatarContentType, nil
}

func (service *Service) DeleteAvatar(ctx context.Context, identity auth.Identity) (Profile, error) {
	current, err := service.Get(ctx, identity)
	if err != nil {
		return Profile{}, err
	}
	if current.AvatarObjectKey == "" {
		return current, nil
	}
	updated, previousKey, err := service.repository.ClearAvatar(ctx, identity.Subject)
	if err != nil {
		return Profile{}, err
	}
	if previousKey != "" {
		service.cleanup(ctx, previousKey, "remove cleared avatar")
	}
	return updated, nil
}

// cleanup is synchronous, bounded, and detached from client cancellation after a
// database decision. Object deletion is idempotent, so retrying the same key is safe.
func (service *Service) cleanup(ctx context.Context, key, operation string) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), avatarCleanupTimeout)
	defer cancel()
	if err := service.objects.Delete(cleanupCtx, key); err != nil && service.reportCleanup != nil {
		service.reportCleanup(ctx, fmt.Errorf("%s: %w", operation, err))
	}
}

func initialDisplayName(identity auth.Identity) string {
	for _, candidate := range []string{identity.DisplayName, identity.PreferredUsername, identity.Email, "Ученик"} {
		candidate = strings.TrimSpace(candidate)
		if candidate != "" {
			return truncateRunes(candidate, 80)
		}
	}
	return "Ученик"
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}

func allowedContentType(contentType string) bool {
	return contentType == "image/png" || contentType == "image/jpeg" || contentType == "image/webp"
}

func avatarKey(subject string) (string, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", fmt.Errorf("generate avatar key: %w", err)
	}
	subjectHash := sha256.Sum256([]byte(subject))
	return "avatars/" + hex.EncodeToString(subjectHash[:16]) + "/" + hex.EncodeToString(nonce[:]), nil
}

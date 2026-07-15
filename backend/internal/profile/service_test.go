package profile

import (
	"context"
	"io"
	"strings"
	"testing"

	"platform/backend/internal/auth"
)

type fakeRepository struct {
	profile Profile
}

func (repository *fakeRepository) Ensure(_ context.Context, subject, displayName string) (Profile, error) {
	if repository.profile.Subject == "" {
		repository.profile = Profile{Subject: subject, DisplayName: displayName}
	}
	return repository.profile, nil
}
func (repository *fakeRepository) Update(_ context.Context, subject, displayName string, autoExpand bool) (Profile, error) {
	repository.profile.Subject = subject
	repository.profile.DisplayName = displayName
	repository.profile.AutoExpandCSharp = autoExpand
	return repository.profile, nil
}
func (repository *fakeRepository) SetAvatar(_ context.Context, subject, key, contentType string) (Profile, error) {
	repository.profile.Subject = subject
	repository.profile.AvatarObjectKey = key
	repository.profile.AvatarContentType = contentType
	return repository.profile, nil
}
func (repository *fakeRepository) ClearAvatar(_ context.Context, subject string) (Profile, error) {
	repository.profile.Subject = subject
	repository.profile.AvatarObjectKey = ""
	repository.profile.AvatarContentType = ""
	return repository.profile, nil
}

type fakeObjects struct{ value string }

func (objects *fakeObjects) Put(_ context.Context, _ string, _ string, body io.Reader, _ int64) error {
	data, _ := io.ReadAll(body)
	objects.value = string(data)
	return nil
}
func (objects *fakeObjects) Get(_ context.Context, _ string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(objects.value)), nil
}
func (objects *fakeObjects) Delete(_ context.Context, _ string) error { objects.value = ""; return nil }

func TestServiceCreatesAndUpdatesProfile(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository, &fakeObjects{})
	identity := auth.Identity{Subject: "subject-1", PreferredUsername: "student"}

	created, err := service.Get(context.Background(), identity)
	if err != nil || created.DisplayName != "student" {
		t.Fatalf("Get() = %+v, %v", created, err)
	}
	updated, err := service.Update(context.Background(), identity, " Алексей ", true)
	if err != nil || updated.DisplayName != "Алексей" || !updated.AutoExpandCSharp {
		t.Fatalf("Update() = %+v, %v", updated, err)
	}
}

func TestServiceRejectsInvalidProfileAndAvatar(t *testing.T) {
	service := NewService(&fakeRepository{}, &fakeObjects{})
	identity := auth.Identity{Subject: "subject-1"}

	if _, err := service.Update(context.Background(), identity, "   ", false); err != ErrInvalidDisplayName {
		t.Fatalf("Update() error = %v", err)
	}
	if _, err := service.PutAvatar(context.Background(), identity, "text/plain", []byte("x")); err != ErrInvalidAvatar {
		t.Fatalf("PutAvatar() error = %v", err)
	}
}

func TestServiceAvatarLifecycle(t *testing.T) {
	repository := &fakeRepository{}
	objects := &fakeObjects{}
	service := NewService(repository, objects)
	identity := auth.Identity{Subject: "subject-1"}

	updated, err := service.PutAvatar(context.Background(), identity, "image/png", []byte("image"))
	if err != nil || updated.AvatarObjectKey == "" || objects.value != "image" {
		t.Fatalf("PutAvatar() = %+v, %v", updated, err)
	}
	body, contentType, err := service.OpenAvatar(context.Background(), identity)
	if err != nil || contentType != "image/png" {
		t.Fatalf("OpenAvatar() contentType = %q, error = %v", contentType, err)
	}
	_ = body.Close()
	if _, err := service.DeleteAvatar(context.Background(), identity); err != nil || objects.value != "" {
		t.Fatalf("DeleteAvatar() error = %v", err)
	}
}

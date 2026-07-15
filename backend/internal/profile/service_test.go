package profile

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"platform/backend/internal/auth"
)

type fakeRepository struct {
	profile     Profile
	ensureCalls int
	swapErr     error
	clearErr    error
}

func (repository *fakeRepository) Get(_ context.Context, _ string) (Profile, error) {
	if repository.profile.Subject == "" {
		return Profile{}, ErrNotFound
	}
	return repository.profile, nil
}

func (repository *fakeRepository) Ensure(_ context.Context, subject, displayName string) (Profile, error) {
	repository.ensureCalls++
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

func (repository *fakeRepository) SwapAvatar(_ context.Context, subject, key, contentType string) (Profile, string, error) {
	if repository.swapErr != nil {
		return Profile{}, "", repository.swapErr
	}
	previousKey := repository.profile.AvatarObjectKey
	repository.profile.Subject = subject
	repository.profile.AvatarObjectKey = key
	repository.profile.AvatarContentType = contentType
	return repository.profile, previousKey, nil
}

func (repository *fakeRepository) ClearAvatar(_ context.Context, subject string) (Profile, string, error) {
	if repository.clearErr != nil {
		return Profile{}, "", repository.clearErr
	}
	previousKey := repository.profile.AvatarObjectKey
	repository.profile.Subject = subject
	repository.profile.AvatarObjectKey = ""
	repository.profile.AvatarContentType = ""
	return repository.profile, previousKey, nil
}

type fakeObjects struct {
	values    map[string]string
	putErr    error
	deleteErr error
	deleted   []string
}

func (objects *fakeObjects) Put(_ context.Context, key, _ string, body io.Reader, _ int64) error {
	data, _ := io.ReadAll(body)
	if objects.values == nil {
		objects.values = make(map[string]string)
	}
	objects.values[key] = string(data)
	return objects.putErr
}

func (objects *fakeObjects) Get(_ context.Context, key string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(objects.values[key])), nil
}

func (objects *fakeObjects) Delete(_ context.Context, key string) error {
	objects.deleted = append(objects.deleted, key)
	if objects.deleteErr != nil {
		return objects.deleteErr
	}
	delete(objects.values, key)
	return nil
}

func newTestService(repository *fakeRepository, objects *fakeObjects) (*Service, *[]error) {
	reported := make([]error, 0)
	service := NewService(repository, objects, func(_ context.Context, err error) {
		reported = append(reported, err)
	})
	return service, &reported
}

func TestServiceCreatesProfileOnlyOnceAndUpdatesIt(t *testing.T) {
	repository := &fakeRepository{}
	service, _ := newTestService(repository, &fakeObjects{})
	identity := auth.Identity{Subject: "subject-1", PreferredUsername: "student"}

	created, err := service.Get(t.Context(), identity)
	if err != nil || created.DisplayName != "student" {
		t.Fatalf("Get() = %+v, %v", created, err)
	}
	if _, err := service.Get(t.Context(), identity); err != nil {
		t.Fatalf("second Get() error = %v", err)
	}
	if repository.ensureCalls != 1 {
		t.Fatalf("Ensure() calls = %d, want 1", repository.ensureCalls)
	}

	updated, err := service.Update(t.Context(), identity, " Алексей ", true)
	if err != nil || updated.DisplayName != "Алексей" || !updated.AutoExpandCSharp {
		t.Fatalf("Update() = %+v, %v", updated, err)
	}
}

func TestServiceRejectsInvalidProfileAndAvatar(t *testing.T) {
	service, _ := newTestService(&fakeRepository{}, &fakeObjects{})
	identity := auth.Identity{Subject: "subject-1"}

	if _, err := service.Update(t.Context(), identity, "   ", false); err != ErrInvalidDisplayName {
		t.Fatalf("Update() error = %v", err)
	}
	if _, err := service.PutAvatar(t.Context(), identity, "text/plain", []byte("x")); err != ErrInvalidAvatar {
		t.Fatalf("PutAvatar() error = %v", err)
	}
}

func TestServiceAvatarLifecycleUsesAtomicSwap(t *testing.T) {
	repository := &fakeRepository{}
	objects := &fakeObjects{}
	service, _ := newTestService(repository, objects)
	identity := auth.Identity{Subject: "subject-1"}

	first, err := service.PutAvatar(t.Context(), identity, "image/png", []byte("first"))
	if err != nil || first.AvatarObjectKey == "" || objects.values[first.AvatarObjectKey] != "first" {
		t.Fatalf("first PutAvatar() = %+v, %v", first, err)
	}
	second, err := service.PutAvatar(t.Context(), identity, "image/png", []byte("second"))
	if err != nil || second.AvatarObjectKey == first.AvatarObjectKey {
		t.Fatalf("second PutAvatar() = %+v, %v", second, err)
	}
	if len(objects.deleted) != 1 || objects.deleted[0] != first.AvatarObjectKey {
		t.Fatalf("deleted keys = %v, want replaced key", objects.deleted)
	}

	body, contentType, err := service.OpenAvatar(t.Context(), identity)
	if err != nil || contentType != "image/png" {
		t.Fatalf("OpenAvatar() contentType = %q, error = %v", contentType, err)
	}
	_ = body.Close()
	if _, err := service.DeleteAvatar(t.Context(), identity); err != nil {
		t.Fatalf("DeleteAvatar() error = %v", err)
	}
	if objects.deleted[len(objects.deleted)-1] != second.AvatarObjectKey {
		t.Fatalf("deleted keys = %v, want cleared key", objects.deleted)
	}
}

func TestServiceCleansNewObjectWhenSwapFails(t *testing.T) {
	repository := &fakeRepository{swapErr: errors.New("database unavailable")}
	objects := &fakeObjects{}
	service, _ := newTestService(repository, objects)

	_, err := service.PutAvatar(t.Context(), auth.Identity{Subject: "subject-1"}, "image/png", []byte("image"))
	if err == nil || len(objects.deleted) != 1 {
		t.Fatalf("PutAvatar() error = %v, deleted keys = %v", err, objects.deleted)
	}
}

func TestServiceReportsPostCommitCleanupWithoutTurningSuccessIntoFailure(t *testing.T) {
	repository := &fakeRepository{profile: Profile{
		Subject: "subject-1", DisplayName: "student", AvatarObjectKey: "old-key", AvatarContentType: "image/png",
	}}
	objects := &fakeObjects{deleteErr: errors.New("storage unavailable")}
	service, reported := newTestService(repository, objects)
	identity := auth.Identity{Subject: "subject-1"}

	updated, err := service.PutAvatar(t.Context(), identity, "image/png", []byte("new"))
	if err != nil || updated.AvatarObjectKey == "old-key" || len(*reported) != 1 {
		t.Fatalf("PutAvatar() = %+v, %v; cleanup reports = %v", updated, err, *reported)
	}

	if _, err := service.DeleteAvatar(t.Context(), identity); err != nil {
		t.Fatalf("DeleteAvatar() error = %v", err)
	}
	if len(*reported) != 2 {
		t.Fatalf("cleanup reports = %v, want upload and delete reports", *reported)
	}
}

func TestServiceDoesNotDeleteObjectWhenDatabaseClearFails(t *testing.T) {
	repository := &fakeRepository{
		profile:  Profile{Subject: "subject-1", DisplayName: "student", AvatarObjectKey: "current-key"},
		clearErr: errors.New("database unavailable"),
	}
	objects := &fakeObjects{}
	service, _ := newTestService(repository, objects)

	if _, err := service.DeleteAvatar(t.Context(), auth.Identity{Subject: "subject-1"}); err == nil {
		t.Fatal("DeleteAvatar() error = nil")
	}
	if len(objects.deleted) != 0 {
		t.Fatalf("deleted keys = %v, want none", objects.deleted)
	}
}

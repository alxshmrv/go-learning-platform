//go:build integration

package blobstore

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"platform/backend/internal/config"
)

func TestS3AdapterAgainstMinIO(t *testing.T) {
	ctx := context.Background()
	container, err := testcontainers.Run(ctx,
		"quay.io/minio/minio:RELEASE.2025-06-13T11-33-47Z",
		testcontainers.WithExposedPorts("9000/tcp"),
		testcontainers.WithEnv(map[string]string{
			"MINIO_ROOT_USER":     "platform-test",
			"MINIO_ROOT_PASSWORD": "platform-test-password",
		}),
		testcontainers.WithCmd("server", "/data"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/minio/health/live").WithPort("9000/tcp")),
	)
	if err != nil {
		t.Fatalf("start MinIO: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	endpoint, err := container.Endpoint(ctx, "http")
	if err != nil {
		t.Fatalf("MinIO endpoint: %v", err)
	}
	store, err := NewS3(ctx, config.ObjectStore{
		Endpoint: endpoint, Region: "us-east-1", AccessKey: "platform-test",
		SecretKey: "platform-test-password", Bucket: "platform-private",
	})
	if err != nil {
		t.Fatalf("NewS3() error = %v", err)
	}
	if _, err := store.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(store.bucket)}); err != nil {
		t.Fatalf("create bucket: %v", err)
	}
	if err := store.Ping(ctx); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}

	const key = "avatars/subject/avatar"
	if err := store.Put(ctx, key, "image/png", strings.NewReader("image"), 5); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	body, err := store.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	data, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil || string(data) != "image" {
		t.Fatalf("read object = %q, %v", data, err)
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := store.Get(ctx, key); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("Get() after delete error = %v", err)
	}
}

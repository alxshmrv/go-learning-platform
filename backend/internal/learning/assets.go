package learning

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	MaxContentImageBytes       int64 = 5 << 20
	contentAssetCleanupTimeout       = 3 * time.Second
)

func (service *Service) UploadContentImage(ctx context.Context, declaredType string, data []byte) (ContentAsset, error) {
	if service.objects == nil || int64(len(data)) == 0 || int64(len(data)) > MaxContentImageBytes {
		return ContentAsset{}, ErrInvalidImage
	}
	detectedType := http.DetectContentType(data)
	if detectedType != declaredType || !allowedImageType(detectedType) {
		return ContentAsset{}, ErrInvalidImage
	}
	id, key, err := contentAssetIdentity()
	if err != nil {
		return ContentAsset{}, err
	}
	asset := ContentAsset{ID: id, ObjectKey: key, ContentType: detectedType, ByteSize: int64(len(data))}
	if err := service.objects.Put(ctx, key, detectedType, bytes.NewReader(data), int64(len(data))); err != nil {
		return ContentAsset{}, fmt.Errorf("store lesson image: %w", err)
	}
	if err := service.store.CreateContentAsset(ctx, asset); err != nil {
		service.cleanupContentAsset(ctx, key, "remove lesson image after failed metadata write")
		return ContentAsset{}, fmt.Errorf("save lesson image metadata: %w", err)
	}
	return asset, nil
}

func (service *Service) OpenContentImage(ctx context.Context, assetID string) (io.ReadCloser, string, error) {
	if service.objects == nil {
		return nil, "", errors.New("content image object store is not configured")
	}
	asset, err := service.store.ContentAsset(ctx, assetID)
	if err != nil {
		return nil, "", err
	}
	body, err := service.objects.Get(ctx, asset.ObjectKey)
	if err != nil {
		return nil, "", fmt.Errorf("open lesson image: %w", err)
	}
	return body, asset.ContentType, nil
}

func allowedImageType(contentType string) bool {
	return contentType == "image/png" || contentType == "image/jpeg" || contentType == "image/webp"
}

func contentAssetIdentity() (string, string, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", "", fmt.Errorf("generate lesson image identity: %w", err)
	}
	value := hex.EncodeToString(nonce[:])
	return "content-asset-" + value, "lesson-images/" + value, nil
}

func (service *Service) cleanupContentAsset(ctx context.Context, key, operation string) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), contentAssetCleanupTimeout)
	defer cancel()
	if err := service.objects.Delete(cleanupCtx, key); err != nil && service.reportCleanup != nil {
		service.reportCleanup(ctx, fmt.Errorf("%s: %w", operation, err))
	}
}

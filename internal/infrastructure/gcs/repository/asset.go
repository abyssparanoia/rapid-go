package repository

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"cloud.google.com/go/storage"
	"github.com/abyssparanoia/rapid-go/internal/domain/errors"
	"github.com/abyssparanoia/rapid-go/internal/domain/model"
	"github.com/abyssparanoia/rapid-go/internal/domain/repository"
	"github.com/abyssparanoia/rapid-go/internal/pkg/now"
)

const (
	// urlRoundingDuration is the time rounding unit for presigned URL cache optimization
	urlRoundingDuration = 5 * time.Minute
)

type asset struct {
	privateBucketHandle *storage.BucketHandle
	publicBucketHandle  *storage.BucketHandle
	publicAssetBaseURL  string
	emulatorHost        string
	privateBucketName   string
	publicBucketName    string
}

func NewAsset(
	privateBucketHandle *storage.BucketHandle,
	publicBucketHandle *storage.BucketHandle,
	publicAssetBaseURL string,
	emulatorHost string,
	privateBucketName string,
	publicBucketName string,
) repository.Asset {
	return &asset{
		privateBucketHandle: privateBucketHandle,
		publicBucketHandle:  publicBucketHandle,
		publicAssetBaseURL:  strings.TrimSuffix(publicAssetBaseURL, "/"),
		emulatorHost:        emulatorHost,
		privateBucketName:   privateBucketName,
		publicBucketName:    publicBucketName,
	}
}

func (r *asset) GenerateWritePresignedURL(
	ctx context.Context,
	contentType model.ContentType,
	path string,
	expires time.Duration,
) (string, error) {
	// Emulator mode: return direct HTTP URL (fake-gcs-server doesn't validate signatures)
	if r.emulatorHost != "" {
		bucketName := r.privateBucketName
		if strings.HasPrefix(path, "public/") {
			bucketName = r.publicBucketName
		}
		return fmt.Sprintf("%s/%s/%s", r.emulatorHost, bucketName, path), nil
	}

	// Production mode: generate signed URL
	bucketHandle := r.privateBucketHandle
	if strings.HasPrefix(path, "public/") {
		bucketHandle = r.publicBucketHandle
	}

	opts := &storage.SignedURLOptions{
		Expires:     now.Now().Add(expires),
		Method:      http.MethodPut,
		ContentType: contentType.String(),
	}
	signedURL, err := bucketHandle.SignedURL(path, opts)
	if err != nil {
		return "", errors.InternalErr.Wrap(err)
	}
	return signedURL, nil
}

func (r *asset) GenerateReadURL(
	ctx context.Context,
	path string,
	requestTime time.Time,
) (string, error) {
	// Public: return base URL + path (no signing)
	if strings.HasPrefix(path, "public/") {
		return fmt.Sprintf("%s/%s", r.publicAssetBaseURL, path), nil
	}

	// Emulator mode: return direct HTTP URL for private assets
	if r.emulatorHost != "" {
		return fmt.Sprintf("%s/%s/%s", r.emulatorHost, r.privateBucketName, path), nil
	}

	// Production mode: generate presigned URL with rounded expiration for cache optimization
	// Round request time to 5-minute intervals so same URL is generated within window
	roundedTime := requestTime.Truncate(urlRoundingDuration)
	// Expiration: rounded time + 2 * rounding duration (ensures URL valid for full window)
	expiresAt := roundedTime.Add(urlRoundingDuration * 2)

	opts := &storage.SignedURLOptions{
		Expires: expiresAt,
		Method:  http.MethodGet,
	}
	signedURL, err := r.privateBucketHandle.SignedURL(path, opts)
	if err != nil {
		return "", errors.InternalErr.Wrap(err)
	}
	return signedURL, nil
}

func (r *asset) GenerateReadPresignedURL(
	ctx context.Context,
	path string,
	expires time.Duration,
	requestTime time.Time,
) (string, error) {
	// Public: return base URL + path (no signing)
	if strings.HasPrefix(path, "public/") {
		return fmt.Sprintf("%s/%s", r.publicAssetBaseURL, path), nil
	}

	// Emulator mode: return direct HTTP URL for private assets
	if r.emulatorHost != "" {
		return fmt.Sprintf("%s/%s/%s", r.emulatorHost, r.privateBucketName, path), nil
	}

	// Production mode: generate signed URL that expires at requestTime + expires
	expiresAt := requestTime.Add(expires)
	// Reject an expiry that is not at least one second ahead, matching the S3 adapter.
	if expiresAt.Sub(now.Now()) < time.Second {
		return "", errors.InternalErr.Errorf("presigned URL expiry is not in the future: expires_at=%s", expiresAt)
	}
	opts := &storage.SignedURLOptions{
		Expires: expiresAt,
		Method:  http.MethodGet,
	}
	signedURL, err := r.privateBucketHandle.SignedURL(path, opts)
	if err != nil {
		return "", errors.InternalErr.Wrap(err)
	}
	return signedURL, nil
}

func (r *asset) Write(
	ctx context.Context,
	contentType model.ContentType,
	path string,
	body io.Reader,
) error {
	// Select bucket based on path prefix
	bucketHandle := r.privateBucketHandle
	if strings.HasPrefix(path, "public/") {
		bucketHandle = r.publicBucketHandle
	}

	// Cancelling writeCtx abandons the upload, so a failed copy never commits a partial body at path
	// (an object already at path stays as it was).
	writeCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	writer := bucketHandle.Object(path).NewWriter(writeCtx)
	writer.ContentType = contentType.String()
	if _, err := io.Copy(writer, body); err != nil {
		cancel()
		// Close only releases the writer here; it returns the cancellation error, which is not the cause.
		_ = writer.Close()
		return errors.InternalErr.Wrap(err)
	}
	// The upload is finalized on Close. An error here means the upload may not have been committed;
	// a commit whose response was lost can still leave the complete object.
	if err := writer.Close(); err != nil {
		return errors.InternalErr.Wrap(err)
	}
	return nil
}

package repository

import (
	"context"
	"io"
	"time"

	"github.com/abyssparanoia/rapid-go/internal/domain/model"
)

//go:generate go tool go.uber.org/mock/mockgen -source=$GOFILE -destination=mock/$GOFILE -package=mock_repository
type Asset interface {
	// GenerateWritePresignedURL selects bucket based on path prefix (public/ vs private/)
	GenerateWritePresignedURL(
		ctx context.Context,
		contentType model.ContentType,
		path string,
		expires time.Duration,
	) (string, error)

	// GenerateReadURL returns asset read URL
	// For private paths: returns presigned URL with rounded expiration for caching
	// For public paths: returns public base URL + path (no signing)
	GenerateReadURL(
		ctx context.Context,
		path string,
		requestTime time.Time,
	) (string, error)

	// GenerateReadPresignedURL returns a URL that allows reading the object at path.
	// The URL expires at requestTime + expires, truncated to whole seconds (no rounding to a window, unlike GenerateReadURL).
	// It returns an error when that time is not in the future.
	// For public paths: returns public base URL + path (no signing)
	GenerateReadPresignedURL(
		ctx context.Context,
		path string,
		expires time.Duration,
		requestTime time.Time,
	) (string, error)

	// Write stores body at path (bucket selected by path prefix like GenerateWritePresignedURL), reading it to EOF.
	// It does not close body. A failed Write never commits a partial body at path: an object already at path
	// stays as it was, and a commit whose response was lost can leave the complete object.
	Write(
		ctx context.Context,
		contentType model.ContentType,
		path string,
		body io.Reader,
	) error
}

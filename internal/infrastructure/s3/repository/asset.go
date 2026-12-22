package repository

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/abyssparanoia/rapid-go/internal/domain/errors"
	"github.com/abyssparanoia/rapid-go/internal/domain/model"
	"github.com/abyssparanoia/rapid-go/internal/domain/repository"
	"github.com/abyssparanoia/rapid-go/internal/pkg/now"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const (
	// urlRoundingDuration is the time rounding unit for presigned URL cache optimization
	urlRoundingDuration = 5 * time.Minute

	// Write streams the body in parts of uploadPartSizeBytes, uploading up to uploadConcurrency parts at once.
	// The part buffers are allocated when a multipart upload starts: besides the first part, the uploader pools
	// at most uploadConcurrency+1 of them, so memory stays within about 8 MiB * (4 + 2) = 48 MiB regardless of
	// the object size. The bound applies per concurrent Write.
	// With the S3 limit of 10,000 parts per upload, the maximum object size is 8 MiB * 10,000 (about 78 GiB).
	uploadPartSizeBytes = 8 * 1024 * 1024
	uploadConcurrency   = 4
	// uploadFailTimeout bounds aborting a failed multipart upload. The abort runs on a fresh context,
	// so the parts are cleaned up even when the request context was cancelled.
	uploadFailTimeout = 30 * time.Second
)

type asset struct {
	cli                *s3.Client
	presignCli         *s3.PresignClient
	uploader           *transfermanager.Client
	privateBucketName  string
	publicBucketName   string
	publicAssetBaseURL string
}

func NewAsset(
	cli *s3.Client,
	privateBucketName string,
	publicBucketName string,
	publicAssetBaseURL string,
) repository.Asset {
	presignCli := s3.NewPresignClient(cli)
	uploader := transfermanager.New(cli, func(o *transfermanager.Options) {
		o.PartSizeBytes = uploadPartSizeBytes
		// Switch to multipart at one part so that no more than one part is buffered before uploading starts.
		o.MultipartUploadThreshold = uploadPartSizeBytes
		o.Concurrency = uploadConcurrency
		o.FailTimeout = uploadFailTimeout
	})
	return &asset{
		cli:                cli,
		presignCli:         presignCli,
		uploader:           uploader,
		privateBucketName:  privateBucketName,
		publicBucketName:   publicBucketName,
		publicAssetBaseURL: strings.TrimSuffix(publicAssetBaseURL, "/"),
	}
}

func (r *asset) GenerateWritePresignedURL(
	ctx context.Context,
	contentType model.ContentType,
	path string,
	expires time.Duration,
) (string, error) {
	// Select bucket based on path prefix
	bucketName := r.privateBucketName
	if strings.HasPrefix(path, "public/") {
		bucketName = r.publicBucketName
	}

	req, err := r.presignCli.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(bucketName),
		Key:         aws.String(path),
		ContentType: aws.String(contentType.String()),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = expires
	})
	if err != nil {
		return "", errors.InternalErr.Wrap(err)
	}
	return req.URL, nil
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

	// Private: generate presigned URL with rounded expiration for cache optimization
	// Round request time to 5-minute intervals so same URL is generated within window
	roundedTime := requestTime.Truncate(urlRoundingDuration)
	// Expiration: rounded time + 2 * rounding duration (ensures URL valid for full window)
	expiresAt := roundedTime.Add(urlRoundingDuration * 2)

	req, err := r.presignCli.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(r.privateBucketName),
		Key:    aws.String(path),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = time.Until(expiresAt)
	})
	if err != nil {
		return "", errors.InternalErr.Wrap(err)
	}
	return req.URL, nil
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

	// Private: generate presigned URL that expires at requestTime + expires
	expiresAt := requestTime.Add(expires)
	remaining := expiresAt.Sub(now.Now())
	// The SDK turns a zero duration into its 15-minute default and rejects a negative one with an opaque error.
	if remaining < time.Second {
		return "", errors.InternalErr.Errorf("presigned URL expiry is not in the future: expires_at=%s", expiresAt)
	}

	req, err := r.presignCli.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(r.privateBucketName),
		Key:    aws.String(path),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = remaining
	})
	if err != nil {
		return "", errors.InternalErr.Wrap(err)
	}
	return req.URL, nil
}

func (r *asset) Write(
	ctx context.Context,
	contentType model.ContentType,
	path string,
	body io.Reader,
) error {
	// Select bucket based on path prefix
	bucketName := r.privateBucketName
	if strings.HasPrefix(path, "public/") {
		bucketName = r.publicBucketName
	}

	// The transfer manager reads body in parts, so a body of unknown length is never held in memory.
	// On failure it aborts the multipart upload, so a partial body is never committed at path
	// (an object already at path stays as it was).
	if _, err := r.uploader.UploadObject(ctx, &transfermanager.UploadObjectInput{
		Bucket:      aws.String(bucketName),
		Key:         aws.String(path),
		Body:        body,
		ContentType: aws.String(contentType.String()),
	}); err != nil {
		return errors.InternalErr.Wrap(err)
	}
	return nil
}

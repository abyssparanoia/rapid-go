package service

import (
	"context"
	"io"
	"time"

	"github.com/abyssparanoia/rapid-go/internal/domain/model"
)

//go:generate go tool go.uber.org/mock/mockgen -source=$GOFILE -destination=mock/$GOFILE -package=mock_service
type Asset interface {
	CreatePresignedURL(
		ctx context.Context,
		assetType model.AssetType,
		contentType model.ContentType,
		authContext model.AssetAuthContext,
		requestTime time.Time,
	) (*AssetCreatePresignedURLResult, error)
	// Store writes a server-generated file as a new asset and returns a download URL for it.
	// It is for private asset types: the returned expiry describes a signed URL, whereas a public/ path
	// has an unsigned URL that does not expire.
	// DownloadURL expires at DownloadURLExpiresAt, which is fixed from RequestTime before the upload starts,
	// so after a long upload (a large file produced by a job) the URL may be close to expiry when Store returns.
	// In that case persist Path on the caller's entity and issue a URL when the file is requested,
	// through BatchSet…URLs (GenerateReadURL), instead of handing out DownloadURL.
	Store(
		ctx context.Context,
		param *AssetStoreParam,
	) (*AssetStoreResult, error)
	GetWithValidate(
		ctx context.Context,
		assetType model.AssetType,
		assetID string,
		authContext model.AssetAuthContext,
	) (string, func(), error)
	BatchSetTenantURLs(
		ctx context.Context,
		tenants model.Tenants,
		requestTime time.Time,
	) error
	BatchSetTenantTagURLs(
		ctx context.Context,
		tenantTags model.TenantTags,
		requestTime time.Time,
	) error
	BatchSetStaffURLs(
		ctx context.Context,
		staffs model.Staffs,
		requestTime time.Time,
	) error
}

type AssetStoreParam struct {
	AssetType   model.AssetType
	ContentType model.ContentType
	AuthContext model.AssetAuthContext
	// Body is read to EOF. Store does not close it: a body from pipe.NewReader must be closed by the caller
	// even when Store fails before reading anything.
	Body        io.Reader
	RequestTime time.Time
}

type AssetStoreResult struct {
	AssetID              string
	Path                 string
	DownloadURL          string
	DownloadURLExpiresAt time.Time
}

type AssetCreatePresignedURLResult struct {
	AssetID      string
	PresignedURL string
}

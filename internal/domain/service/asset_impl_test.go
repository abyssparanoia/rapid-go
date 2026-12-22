package service

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	mock_cache "github.com/abyssparanoia/rapid-go/internal/domain/cache/mock"
	"github.com/abyssparanoia/rapid-go/internal/domain/model"
	"github.com/abyssparanoia/rapid-go/internal/domain/model/factory"
	mock_repository "github.com/abyssparanoia/rapid-go/internal/domain/repository/mock"
	"github.com/abyssparanoia/rapid-go/internal/pkg/id"
	"github.com/abyssparanoia/rapid-go/internal/pkg/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAssetService_CreatePresignedURL(t *testing.T) {
	t.Parallel()

	type args struct {
		assetType   model.AssetType
		contentType model.ContentType
		authContext model.AssetAuthContext
		requestTime time.Time
	}

	type want struct {
		got            *AssetCreatePresignedURLResult
		expectedResult error
	}

	type testcase struct {
		args    args
		service Asset
		want    want
	}

	type testcaseFunc func(ctx context.Context, ctrl *gomock.Controller) testcase

	tests := map[string]testcaseFunc{
		"success": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			mockID := id.Mock()
			uuid.MockUUIDBase64()
			testdata := factory.NewFactory()
			asset := testdata.Asset
			asset.ID = mockID
			presignedURL := "presignedURL"
			requestTime := testdata.RequestTime

			mockAssetRepo := mock_repository.NewMockAsset(ctrl)
			mockAssetPathCache := mock_cache.NewMockAssetPath(ctrl)
			mockAssetRepo.EXPECT().
				GenerateWritePresignedURL(
					gomock.Any(),
					asset.ContentType,
					asset.Path,
					asset.Expiration(),
				).
				Return(presignedURL, nil)
			mockAssetPathCache.EXPECT().
				Set(
					gomock.Any(),
					asset,
				).
				Return(nil)

			return testcase{
				args: args{
					assetType:   asset.Type,
					contentType: asset.ContentType,
					authContext: asset.AuthContext,
					requestTime: requestTime,
				},
				service: &assetService{
					assetRepository: mockAssetRepo,
					assetPathCache:  mockAssetPathCache,
				},
				want: want{
					got: &AssetCreatePresignedURLResult{
						AssetID:      asset.ID,
						PresignedURL: presignedURL,
					},
				},
			}
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			tc := tc(ctx, ctrl)

			got, err := tc.service.CreatePresignedURL(ctx, tc.args.assetType, tc.args.contentType, tc.args.authContext, tc.args.requestTime)
			if tc.want.expectedResult == nil {
				require.NoError(t, err)
				require.Equal(t, tc.want.got, got)
			} else {
				require.ErrorContains(t, err, tc.want.expectedResult.Error())
			}
		})
	}
}

func TestAssetService_Store(t *testing.T) {
	t.Parallel()

	type want struct {
		got            *AssetStoreResult
		expectedResult error
	}

	type testcase struct {
		param   *AssetStoreParam
		service Asset
		want    want
	}

	type testcaseFunc func(ctx context.Context, ctrl *gomock.Controller) testcase

	tests := map[string]testcaseFunc{
		"sign error: nothing is written": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			id.Mock()
			uuid.MockUUIDBase64()
			testdata := factory.NewFactory()
			authContext := model.NewAdminAssetAuthContext(testdata.Admin.ID)
			asset := model.NewAsset(model.AssetTypeCSVExport, model.ContentTypeTextCSV, authContext, testdata.RequestTime)
			body := strings.NewReader("id,name\n1,example\n")

			// Write and the cache are not called
			mockAssetRepo := mock_repository.NewMockAsset(ctrl)
			mockAssetPathCache := mock_cache.NewMockAssetPath(ctrl)
			mockAssetRepo.EXPECT().
				GenerateReadPresignedURL(gomock.Any(), asset.Path, asset.Expiration(), testdata.RequestTime).
				Return("", fmt.Errorf("sign error"))

			return testcase{
				param: &AssetStoreParam{
					AssetType:   model.AssetTypeCSVExport,
					ContentType: model.ContentTypeTextCSV,
					AuthContext: authContext,
					Body:        body,
					RequestTime: testdata.RequestTime,
				},
				service: &assetService{
					assetRepository: mockAssetRepo,
					assetPathCache:  mockAssetPathCache,
				},
				want: want{
					expectedResult: fmt.Errorf("sign error"),
				},
			}
		},
		"write error: nothing is cached": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			id.Mock()
			uuid.MockUUIDBase64()
			testdata := factory.NewFactory()
			authContext := model.NewAdminAssetAuthContext(testdata.Admin.ID)
			asset := model.NewAsset(model.AssetTypeCSVExport, model.ContentTypeTextCSV, authContext, testdata.RequestTime)
			body := strings.NewReader("id,name\n1,example\n")

			// The cache is not called
			mockAssetRepo := mock_repository.NewMockAsset(ctrl)
			mockAssetPathCache := mock_cache.NewMockAssetPath(ctrl)
			gomock.InOrder(
				mockAssetRepo.EXPECT().
					GenerateReadPresignedURL(gomock.Any(), asset.Path, asset.Expiration(), testdata.RequestTime).
					Return("downloadURL", nil),
				mockAssetRepo.EXPECT().
					Write(gomock.Any(), model.ContentTypeTextCSV, asset.Path, gomock.Cond(func(r io.Reader) bool { return r == body })).
					Return(fmt.Errorf("storage error")),
			)

			return testcase{
				param: &AssetStoreParam{
					AssetType:   model.AssetTypeCSVExport,
					ContentType: model.ContentTypeTextCSV,
					AuthContext: authContext,
					Body:        body,
					RequestTime: testdata.RequestTime,
				},
				service: &assetService{
					assetRepository: mockAssetRepo,
					assetPathCache:  mockAssetPathCache,
				},
				want: want{
					expectedResult: fmt.Errorf("storage error"),
				},
			}
		},
		"cache error": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			id.Mock()
			uuid.MockUUIDBase64()
			testdata := factory.NewFactory()
			authContext := model.NewAdminAssetAuthContext(testdata.Admin.ID)
			asset := model.NewAsset(model.AssetTypeCSVExport, model.ContentTypeTextCSV, authContext, testdata.RequestTime)
			body := strings.NewReader("id,name\n1,example\n")

			mockAssetRepo := mock_repository.NewMockAsset(ctrl)
			mockAssetPathCache := mock_cache.NewMockAssetPath(ctrl)
			gomock.InOrder(
				mockAssetRepo.EXPECT().
					GenerateReadPresignedURL(gomock.Any(), asset.Path, asset.Expiration(), testdata.RequestTime).
					Return("downloadURL", nil),
				mockAssetRepo.EXPECT().
					Write(gomock.Any(), model.ContentTypeTextCSV, asset.Path, gomock.Cond(func(r io.Reader) bool { return r == body })).
					Return(nil),
				mockAssetPathCache.EXPECT().
					Set(gomock.Any(), asset).
					Return(fmt.Errorf("cache error")),
			)

			return testcase{
				param: &AssetStoreParam{
					AssetType:   model.AssetTypeCSVExport,
					ContentType: model.ContentTypeTextCSV,
					AuthContext: authContext,
					Body:        body,
					RequestTime: testdata.RequestTime,
				},
				service: &assetService{
					assetRepository: mockAssetRepo,
					assetPathCache:  mockAssetPathCache,
				},
				want: want{
					expectedResult: fmt.Errorf("cache error"),
				},
			}
		},
		"success": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			id.Mock()
			uuid.MockUUIDBase64()
			testdata := factory.NewFactory()
			authContext := model.NewAdminAssetAuthContext(testdata.Admin.ID)
			asset := model.NewAsset(model.AssetTypeCSVExport, model.ContentTypeTextCSV, authContext, testdata.RequestTime)
			body := strings.NewReader("id,name\n1,example\n")
			downloadURL := "downloadURL"

			mockAssetRepo := mock_repository.NewMockAsset(ctrl)
			mockAssetPathCache := mock_cache.NewMockAssetPath(ctrl)
			gomock.InOrder(
				mockAssetRepo.EXPECT().
					GenerateReadPresignedURL(gomock.Any(), asset.Path, asset.Expiration(), testdata.RequestTime).
					Return(downloadURL, nil),
				mockAssetRepo.EXPECT().
					Write(gomock.Any(), model.ContentTypeTextCSV, asset.Path, gomock.Cond(func(r io.Reader) bool { return r == body })).
					Return(nil),
				mockAssetPathCache.EXPECT().
					Set(gomock.Any(), asset).
					Return(nil),
			)

			return testcase{
				param: &AssetStoreParam{
					AssetType:   model.AssetTypeCSVExport,
					ContentType: model.ContentTypeTextCSV,
					AuthContext: authContext,
					Body:        body,
					RequestTime: testdata.RequestTime,
				},
				service: &assetService{
					assetRepository: mockAssetRepo,
					assetPathCache:  mockAssetPathCache,
				},
				want: want{
					got: &AssetStoreResult{
						AssetID:              asset.ID,
						Path:                 asset.Path,
						DownloadURL:          downloadURL,
						DownloadURLExpiresAt: asset.ExpiresAt,
					},
				},
			}
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			tc := tc(ctx, ctrl)

			got, err := tc.service.Store(ctx, tc.param)
			if tc.want.expectedResult == nil {
				require.NoError(t, err)
				require.Equal(t, tc.want.got, got)
			} else {
				require.ErrorContains(t, err, tc.want.expectedResult.Error())
				require.Nil(t, got)
			}
		})
	}
}

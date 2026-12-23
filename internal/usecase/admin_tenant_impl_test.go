package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/aarondl/null/v8"
	"github.com/abyssparanoia/rapid-go/internal/domain/errors"
	"github.com/abyssparanoia/rapid-go/internal/domain/model"
	"github.com/abyssparanoia/rapid-go/internal/domain/model/factory"
	"github.com/abyssparanoia/rapid-go/internal/domain/repository"
	mock_repository "github.com/abyssparanoia/rapid-go/internal/domain/repository/mock"
	mock_service "github.com/abyssparanoia/rapid-go/internal/domain/service/mock"
	"github.com/abyssparanoia/rapid-go/internal/pkg/id"
	"github.com/abyssparanoia/rapid-go/internal/pkg/nullable"
	"github.com/abyssparanoia/rapid-go/internal/usecase/input"
	"github.com/abyssparanoia/rapid-go/internal/usecase/output"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAdminAdminTenantInteractor_Get(t *testing.T) {
	t.Parallel()

	type args struct {
		tenantID string
	}

	type want struct {
		tenant         *model.Tenant
		expectedResult error
	}

	type testcase struct {
		args    args
		usecase AdminTenantInteractor
		want    want
	}

	type testcaseFunc func(ctx context.Context, ctrl *gomock.Controller) testcase

	tests := map[string]testcaseFunc{
		"invalid argument": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			mockTenantRepo := mock_repository.NewMockTenant(ctrl)
			mockAssetService := mock_service.NewMockAsset(ctrl)
			return testcase{
				args: args{},
				usecase: &adminTenantInteractor{
					tenantRepository: mockTenantRepo,
					assetService:     mockAssetService,
				},
				want: want{
					expectedResult: errors.RequestInvalidArgumentErr,
				},
			}
		},
		"not found": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			testdata := factory.NewFactory()
			tenant := testdata.Tenant
			mockID := id.Mock()
			tenant.ID = mockID

			mockTenantRepo := mock_repository.NewMockTenant(ctrl)
			mockTenantRepo.EXPECT().
				Get(gomock.Any(),
					repository.GetTenantQuery{
						BaseGetOptions: repository.BaseGetOptions{
							OrFail:  true,
							Preload: true,
						},
						ID: null.StringFrom(tenant.ID),
					}).
				Return(nil, errors.TenantNotFoundErr)
			mockAssetService := mock_service.NewMockAsset(ctrl)

			return testcase{
				args: args{
					tenantID: tenant.ID,
				},
				usecase: &adminTenantInteractor{
					tenantRepository: mockTenantRepo,
					assetService:     mockAssetService,
				},
				want: want{
					expectedResult: errors.TenantNotFoundErr,
				},
			}
		},
		"success": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			testdata := factory.NewFactory()
			tenant := testdata.Tenant
			mockID := id.Mock()
			tenant.ID = mockID

			mockTenantRepo := mock_repository.NewMockTenant(ctrl)
			mockTenantRepo.EXPECT().
				Get(gomock.Any(),
					repository.GetTenantQuery{
						BaseGetOptions: repository.BaseGetOptions{
							OrFail:  true,
							Preload: true,
						},
						ID: null.StringFrom(tenant.ID),
					}).
				Return(tenant, nil)
			mockAssetService := mock_service.NewMockAsset(ctrl)
			mockAssetService.EXPECT().
				BatchSetTenantURLs(gomock.Any(), model.Tenants{tenant}, gomock.Any()).
				Return(nil)

			return testcase{
				args: args{
					tenantID: tenant.ID,
				},
				usecase: &adminTenantInteractor{
					tenantRepository: mockTenantRepo,
					assetService:     mockAssetService,
				},
				want: want{
					tenant: tenant,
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

			got, err := tc.usecase.Get(ctx, input.NewAdminGetTenant(
				tc.args.tenantID,
				time.Now(),
			))
			if tc.want.expectedResult == nil {
				require.NoError(t, err)
				require.Equal(t, tc.want.tenant, got)
			} else {
				require.ErrorContains(t, err, tc.want.expectedResult.Error())
			}
		})
	}
}

func TestAdminAdminTenantInteractor_List(t *testing.T) {
	t.Parallel()

	type args struct {
		page        uint64
		limit       uint64
		requestTime time.Time
	}

	type want struct {
		output         *output.ListTenants
		expectedResult error
	}

	type testcase struct {
		args    args
		usecase AdminTenantInteractor
		want    want
	}

	type testcaseFunc func(ctx context.Context, ctrl *gomock.Controller) testcase

	tests := map[string]testcaseFunc{
		"success": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			testdata := factory.NewFactory()
			tenant := testdata.Tenant

			mockTenantRepo := mock_repository.NewMockTenant(ctrl)
			mockTenantRepo.EXPECT().
				List(
					gomock.Any(),
					repository.ListTenantsQuery{
						BaseListOptions: repository.BaseListOptions{
							Page:    null.Uint64From(2),
							Limit:   null.Uint64From(30),
							Preload: true,
						},
						SortKey: nullable.TypeFrom(model.TenantSortKeyCreatedAtDesc),
					}).
				Return(model.Tenants{tenant}, nil)

			mockTenantRepo.EXPECT().
				Count(
					gomock.Any(),
					repository.ListTenantsQuery{
						BaseListOptions: repository.BaseListOptions{
							Page:    null.Uint64From(2),
							Limit:   null.Uint64From(30),
							Preload: true,
						},
						SortKey: nullable.TypeFrom(model.TenantSortKeyCreatedAtDesc),
					},
				).
				Return(uint64(60), nil)
			mockAssetService := mock_service.NewMockAsset(ctrl)
			mockAssetService.EXPECT().
				BatchSetTenantURLs(gomock.Any(), model.Tenants{tenant}, gomock.Any()).
				Return(nil)

			return testcase{
				args: args{
					page:        2,
					limit:       30,
					requestTime: testdata.RequestTime,
				},
				usecase: &adminTenantInteractor{
					tenantRepository: mockTenantRepo,
					assetService:     mockAssetService,
				},
				want: want{
					output: output.NewAdminListTenants(
						model.Tenants{tenant},
						model.NewPagination(2, 30, 60),
					),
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

			got, err := tc.usecase.List(ctx, input.NewAdminListTenants(
				tc.args.page,
				tc.args.limit,
				nullable.Type[model.TenantSortKey]{}, // Use empty nullable for default
				tc.args.requestTime,
			))
			if tc.want.expectedResult == nil {
				require.NoError(t, err)
				require.Equal(t, tc.want.output, got)
			} else {
				require.ErrorContains(t, err, tc.want.expectedResult.Error())
			}
		})
	}
}

func TestAdminAdminTenantInteractor_Create(t *testing.T) {
	t.Parallel()

	type args struct {
		name        string
		requestTime time.Time
	}

	type want struct {
		tenant         *model.Tenant
		expectedResult error
	}

	type testcase struct {
		args    args
		usecase AdminTenantInteractor
		want    want
	}

	type testcaseFunc func(ctx context.Context, ctrl *gomock.Controller) testcase

	tests := map[string]testcaseFunc{
		"invalid argument": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			mockTenantRepo := mock_repository.NewMockTenant(ctrl)
			return testcase{
				args: args{},
				usecase: &adminTenantInteractor{
					tenantRepository: mockTenantRepo,
				},
				want: want{
					expectedResult: errors.RequestInvalidArgumentErr,
				},
			}
		},
		"success": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			testdata := factory.NewFactory()
			requestTime := testdata.RequestTime
			tenant := testdata.Tenant
			mockID := id.Mock()
			tenant.ID = mockID
			tenant.Tags = model.TenantTags{}

			mockTransactable := mock_repository.TestMockTransactable()
			mockTenantRepo := mock_repository.NewMockTenant(ctrl)
			mockTenantRepo.EXPECT().
				Create(gomock.Any(), tenant).
				Return(nil)
			mockTenantRepo.EXPECT().
				Get(gomock.Any(), repository.GetTenantQuery{
					BaseGetOptions: repository.BaseGetOptions{
						OrFail:  true,
						Preload: true,
					},
					ID: null.StringFrom(tenant.ID),
				}).
				Return(tenant, nil)
			mockAssetService := mock_service.NewMockAsset(ctrl)
			mockAssetService.EXPECT().
				BatchSetTenantURLs(gomock.Any(), model.Tenants{tenant}, gomock.Any()).
				Return(nil)

			return testcase{
				args: args{
					name:        tenant.Name,
					requestTime: requestTime,
				},
				usecase: &adminTenantInteractor{
					transactable:     mockTransactable,
					tenantRepository: mockTenantRepo,
					assetService:     mockAssetService,
				},
				want: want{
					tenant: tenant,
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

			got, err := tc.usecase.Create(ctx, input.NewAdminCreateTenant(
				tc.args.name,
				tc.args.requestTime,
			))
			if tc.want.expectedResult == nil {
				require.NoError(t, err)
				require.Equal(t, tc.want.tenant, got)
			} else {
				require.ErrorContains(t, err, tc.want.expectedResult.Error())
			}
		})
	}
}

func TestAdminAdminTenantInteractor_Update(t *testing.T) {
	t.Parallel()

	type args struct {
		tenantID    string
		name        null.String
		requestTime time.Time
	}

	type want struct {
		tenant         *model.Tenant
		expectedResult error
	}

	type testcase struct {
		args    args
		usecase AdminTenantInteractor
		want    want
	}

	type testcaseFunc func(ctx context.Context, ctrl *gomock.Controller) testcase

	tests := map[string]testcaseFunc{
		"invalid argument": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			return testcase{
				args:    args{},
				usecase: &adminTenantInteractor{},
				want: want{
					expectedResult: errors.RequestInvalidArgumentErr,
				},
			}
		},
		"success": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			testdata := factory.NewFactory()
			requestTime := testdata.RequestTime
			tenant := testdata.Tenant
			updatedName := "Updated Name"
			updatedTenant := &model.Tenant{} //nolint:exhaustruct_v5
			factory.CloneValue(tenant, updatedTenant)
			updatedTenant.Name = updatedName

			mockTenantRepo := mock_repository.NewMockTenant(ctrl)
			mockTenantRepo.EXPECT().
				Get(gomock.Any(),
					repository.GetTenantQuery{
						BaseGetOptions: repository.BaseGetOptions{
							OrFail:    true,
							ForUpdate: true,
						},
						ID: null.StringFrom(tenant.ID),
					}).
				Return(tenant, nil)
			mockTenantRepo.EXPECT().
				Update(gomock.Any(), updatedTenant).
				Return(nil)
			mockTenantRepo.EXPECT().
				Get(gomock.Any(),
					repository.GetTenantQuery{
						BaseGetOptions: repository.BaseGetOptions{
							OrFail:  true,
							Preload: true,
						},
						ID: null.StringFrom(tenant.ID),
					}).
				Return(updatedTenant, nil)
			mockAssetService := mock_service.NewMockAsset(ctrl)
			mockAssetService.EXPECT().
				BatchSetTenantURLs(gomock.Any(), model.Tenants{updatedTenant}, gomock.Any()).
				Return(nil)

			return testcase{
				args: args{
					tenantID:    tenant.ID,
					name:        null.StringFrom(updatedName),
					requestTime: requestTime,
				},
				usecase: &adminTenantInteractor{
					transactable:     mock_repository.TestMockTransactable(),
					tenantRepository: mockTenantRepo,
					assetService:     mockAssetService,
				},
				want: want{
					tenant: updatedTenant,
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

			got, err := tc.usecase.Update(ctx, input.NewAdminUpdateTenant(
				tc.args.tenantID,
				tc.args.name,
				tc.args.requestTime,
			))
			if tc.want.expectedResult == nil {
				require.NoError(t, err)
				require.Equal(t, tc.want.tenant, got)
			} else {
				require.ErrorContains(t, err, tc.want.expectedResult.Error())
			}
		})
	}
}

func TestAdminAdminTenantInteractor_Delete(t *testing.T) {
	t.Parallel()

	type args struct {
		tenantID    string
		requestTime time.Time
	}

	type want struct {
		expectedResult error
	}

	type testcase struct {
		args    args
		usecase AdminTenantInteractor
		want    want
	}

	type testcaseFunc func(ctx context.Context, ctrl *gomock.Controller) testcase

	tests := map[string]testcaseFunc{
		"invalid argument": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			return testcase{
				args:    args{},
				usecase: &adminTenantInteractor{},
				want: want{
					expectedResult: errors.RequestInvalidArgumentErr,
				},
			}
		},
		"success": func(ctx context.Context, ctrl *gomock.Controller) testcase {
			testdata := factory.NewFactory()
			tenant := testdata.Tenant

			mockTransactable := mock_repository.NewMockTransactable(ctrl)
			mockTransactable.EXPECT().RWTx(gomock.Any(), gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				},
			)
			mockTenantRepo := mock_repository.NewMockTenant(ctrl)
			mockTenantRepo.EXPECT().
				Get(gomock.Any(), repository.GetTenantQuery{
					BaseGetOptions: repository.BaseGetOptions{
						OrFail:    true,
						ForUpdate: true,
					},
					ID: null.StringFrom(tenant.ID),
				}).
				Return(tenant, nil)
			mockTenantRepo.EXPECT().
				Delete(gomock.Any(), tenant.ID).
				Return(nil)
			mockAssetService := mock_service.NewMockAsset(ctrl)

			return testcase{
				args: args{
					tenantID:    tenant.ID,
					requestTime: testdata.RequestTime,
				},
				usecase: &adminTenantInteractor{
					transactable:     mockTransactable,
					tenantRepository: mockTenantRepo,
					assetService:     mockAssetService,
				},
				want: want{},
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

			err := tc.usecase.Delete(ctx, input.NewAdminDeleteTenant(
				tc.args.tenantID,
				tc.args.requestTime,
			))
			if tc.want.expectedResult == nil {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.want.expectedResult.Error())
			}
		})
	}
}

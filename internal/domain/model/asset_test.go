package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewAssetType(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		str  string
		want AssetType
	}{
		"user image": {
			str:  "private/user_images",
			want: AssetTypeUserImage,
		},
		"csv export": {
			str:  "private/csv_exports",
			want: AssetTypeCSVExport,
		},
		"unknown": {
			str:  "private/unknown_type",
			want: AssetTypeUnknown,
		},
		"empty": {
			str:  "",
			want: AssetTypeUnknown,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, NewAssetType(tc.str))
		})
	}
}

func TestAssetType_Uploadable(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		assetType AssetType
		want      bool
	}{
		"user image is uploadable": {
			assetType: AssetTypeUserImage,
			want:      true,
		},
		"csv export is not uploadable": {
			assetType: AssetTypeCSVExport,
			want:      false,
		},
		"unknown is not uploadable": {
			assetType: AssetTypeUnknown,
			want:      false,
		},
		"empty is not uploadable": {
			assetType: AssetType(""),
			want:      false,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, tc.assetType.Uploadable())
		})
	}
}

func TestAssetType_IsPrivate(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		assetType AssetType
		want      bool
	}{
		"user image is private": {
			assetType: AssetTypeUserImage,
			want:      true,
		},
		"csv export is private so exported files stay behind signed URLs": {
			assetType: AssetTypeCSVExport,
			want:      true,
		},
		"unknown is not private": {
			assetType: AssetTypeUnknown,
			want:      false,
		},
		"empty is not private": {
			assetType: AssetType(""),
			want:      false,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, tc.assetType.IsPrivate())
		})
	}
}

func TestAssetType_Valid(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		assetType AssetType
		want      bool
	}{
		"user image is valid": {
			assetType: AssetTypeUserImage,
			want:      true,
		},
		"csv export is valid": {
			assetType: AssetTypeCSVExport,
			want:      true,
		},
		"unknown is invalid": {
			assetType: AssetTypeUnknown,
			want:      false,
		},
		"empty is invalid": {
			assetType: AssetType(""),
			want:      false,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, tc.assetType.Valid())
		})
	}
}

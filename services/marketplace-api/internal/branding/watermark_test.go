package branding

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

func wmField(t *testing.T, in UpdateInput) error {
	t.Helper()
	svc, _ := newTestService(nil)
	in.StoreID = uuid.New()
	_, err := svc.Update(context.Background(), in)
	return err
}

func requireField(t *testing.T, err error, field string) {
	t.Helper()
	var ae *apperrors.Error
	require.ErrorAs(t, err, &ae)
	require.Equal(t, field, ae.Details["field"])
}

func intp(i int) *int { return &i }

func TestUpdateRejectsWatermarkOpacityOutOfRange(t *testing.T) {
	for _, v := range []int{9, 61} {
		err := wmField(t, UpdateInput{WatermarkOpacity: intp(v)})
		require.Error(t, err)
		requireField(t, err, "watermark_opacity")
	}
	for _, v := range []int{10, 60} {
		require.NoError(t, wmField(t, UpdateInput{WatermarkOpacity: intp(v)}))
	}
}

func TestUpdateRejectsUnknownWatermarkPlacement(t *testing.T) {
	err := wmField(t, UpdateInput{WatermarkPlacement: ptr("middle")})
	require.Error(t, err)
	requireField(t, err, "watermark_placement")
	require.NoError(t, wmField(t, UpdateInput{WatermarkPlacement: ptr("centre")}))
}

func TestUpdateRejectsUnknownWatermarkMarkAndSize(t *testing.T) {
	err := wmField(t, UpdateInput{WatermarkMark: ptr("star")})
	require.Error(t, err)
	requireField(t, err, "watermark_mark")
	err = wmField(t, UpdateInput{WatermarkSize: ptr("huge")})
	require.Error(t, err)
	requireField(t, err, "watermark_size")
}

func TestDefaultBrandingWatermarkDefaults(t *testing.T) {
	b := defaultBranding(uuid.New())
	require.False(t, b.WatermarkEnabled)
	require.Equal(t, "logo", b.WatermarkMark)
	require.Equal(t, "bottom-right", b.WatermarkPlacement)
	require.Equal(t, 30, b.WatermarkOpacity)
	require.Equal(t, "medium", b.WatermarkSize)
	require.Equal(t, "original", b.WatermarkColor)
	require.Equal(t, "diagonal", b.WatermarkDirection)
}

func TestUpdateValidatesWatermarkColorAndDirection(t *testing.T) {
	err := wmField(t, UpdateInput{WatermarkColor: ptr("red")})
	require.Error(t, err)
	requireField(t, err, "watermark_color")
	err = wmField(t, UpdateInput{WatermarkDirection: ptr("spiral")})
	require.Error(t, err)
	requireField(t, err, "watermark_direction")
	for _, c := range []string{"original", "white", "dark"} {
		require.NoError(t, wmField(t, UpdateInput{WatermarkColor: ptr(c)}))
	}
	for _, d := range []string{"diagonal", "horizontal", "vertical"} {
		require.NoError(t, wmField(t, UpdateInput{WatermarkDirection: ptr(d)}))
	}
}

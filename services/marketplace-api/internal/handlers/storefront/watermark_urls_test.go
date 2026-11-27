package storefront

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/branding"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/watermark"
)

const (
	wmMediaID = "6f1c2d3e-4a5b-4c6d-8e7f-901234567890"
	wmFieldID = "0a1b2c3d-4e5f-4a6b-8c7d-8e9f0a1b2c3d"
)

func testPolicy(opacity int) *watermark.Policy {
	return watermark.NewPolicy(&branding.StoreBranding{
		WatermarkEnabled: true, WatermarkMark: "name", WatermarkPlacement: "centre",
		WatermarkSize: "medium", WatermarkOpacity: opacity,
	}, "Sugarcoat")
}

func wmAggregate(mediaType string) *product.Aggregate {
	return &product.Aggregate{Media: []product.Media{{
		ID: wmMediaID, URL: "https://storage.googleapis.com/b/t/h/a.jpg",
		StorageKey: "t/h/a.jpg", MediaType: mediaType,
	}}}
}

func TestProductResponseUsesRouteURLWhenWatermarked(t *testing.T) {
	out := ToStorefrontProductResponse(wmAggregate("image"), nil, testPolicy(40))
	require.Len(t, out.Media, 1)
	require.Regexp(t, regexp.MustCompile(`^/media/p/`+wmMediaID+`/[0-9a-f]{12}$`), out.Media[0].URL)

	b, err := json.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(b), "storage.googleapis.com")
	require.NotContains(t, string(b), "t/h/a.jpg")
}

func TestProductResponseUnchangedWhenOff(t *testing.T) {
	a := wmAggregate("image")
	out := ToStorefrontProductResponse(a, nil, nil)
	require.Equal(t, a.Media[0].URL, out.Media[0].URL)
}

func TestVideoMediaNotRewritten(t *testing.T) {
	a := wmAggregate("video")
	out := ToStorefrontProductResponse(a, nil, testPolicy(40))
	require.Equal(t, a.Media[0].URL, out.Media[0].URL)
}

func TestMockupURLRoutedWhenWatermarked(t *testing.T) {
	area := datatypes.JSON([]byte(`{"x":0,"y":0,"w":100,"h":100}`))
	key := "tenants/t1/m/a.jpg"
	out := ToStorefrontPersonalisationFields([]product.PersonalisationField{{
		ID: wmFieldID, Kind: product.PersonalisationKindImage,
		MockupStorageKey: &key, PrintArea: &area,
	}}, "https://cdn.mark8ly.com", testPolicy(40))
	require.NotNil(t, out[0].MockupURL)
	require.Regexp(t, regexp.MustCompile(`^/media/m/`+wmFieldID+`/[0-9a-f]{12}$`), *out[0].MockupURL)

	b, err := json.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(b), key)
}

func TestETagChangesWithWatermarkSettings(t *testing.T) {
	store := &stores.Store{ID: "11111111-1111-4111-8111-111111111111"}
	at := time.UnixMilli(1_700_000_000_000)
	off := buildETag(store, at, (*watermark.Policy)(nil).Tag())
	tagA := buildETag(store, at, testPolicy(40).Tag())
	tagB := buildETag(store, at, testPolicy(41).Tag())
	require.NotEqual(t, off, tagA)
	require.NotEqual(t, tagA, tagB)
	require.NotEqual(t, off, tagB)
}

type fixedStamp struct{}

func (fixedStamp) GetProductsWatermark(context.Context, string) (time.Time, error) {
	return time.UnixMilli(1_700_000_000_000), nil
}

func TestListFailsClosedWhenPolicyUnreadable(t *testing.T) {
	// Nothing listens on port 1, so the branding read errors.
	db, err := gorm.Open(postgres.Open("host=127.0.0.1 port=1 user=x dbname=x sslmode=disable connect_timeout=1"),
		&gorm.Config{DisableAutomaticPing: true})
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	h := NewStorefrontHandler(nil, nil, fixedStamp{}, slog.New(slog.NewTextHandler(io.Discard, nil))).WithWatermarks(db)
	r := gin.New()
	r.GET("/products", func(c *gin.Context) {
		c.Set("store", &stores.Store{ID: "11111111-1111-4111-8111-111111111111", Name: "Sugarcoat"})
		h.List(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/products", nil))
	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.NotContains(t, w.Body.String(), "storage.googleapis.com")
}

package admin_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/branding"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
)

func TestBrandingPutRoundTripsWatermark(t *testing.T) {
	gin.SetMode(gin.TestMode)
	storeID := uuid.New()
	repo := &recordingBrandingRepo{}
	svc := branding.NewService(branding.ServiceConfig{Repo: repo})
	h := admin.NewBrandingHandler(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))

	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("tenant_id", uuid.New().String()) })
	r.PUT("/admin/stores/:storeId/branding", h.Update)
	r.GET("/admin/stores/:storeId/branding", h.Get)
	path := "/admin/stores/" + storeID.String() + "/branding"

	do := func(method, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := do(http.MethodPut, `{"watermark_enabled":true,"watermark_placement":"repeated","watermark_opacity":45,"watermark_color":"dark","watermark_direction":"vertical"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// Persisted state is what GET reads back.
	repo.existing = repo.upserted
	rec = do(http.MethodGet, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var resp map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, true, resp["watermark_enabled"])
	require.Equal(t, "repeated", resp["watermark_placement"])
	require.EqualValues(t, 45, resp["watermark_opacity"])
	require.Equal(t, "logo", resp["watermark_mark"])
	require.Equal(t, "medium", resp["watermark_size"])
	require.Equal(t, "dark", resp["watermark_color"])
	require.Equal(t, "vertical", resp["watermark_direction"])

	rec = do(http.MethodPut, `{"watermark_opacity":61}`)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "watermark_opacity")

	rec = do(http.MethodPut, `{"watermark_color":"red"}`)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "watermark_color")
}

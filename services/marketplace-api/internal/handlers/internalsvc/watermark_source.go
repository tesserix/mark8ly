package internalsvc

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/watermark"
)

// WatermarkSourceResponse is what the storefront image route needs to draw one
// watermarked image.
type WatermarkSourceResponse struct {
	Version   string `json:"version"`
	SourceURL string `json:"source_url"`
	Placement string `json:"placement"`
	Opacity   int    `json:"opacity"`
	Size      string `json:"size"`
	Color     string `json:"color"`
	Direction string `json:"direction"`
	MarkKind  string `json:"mark_kind"`
	LogoURL   string `json:"logo_url,omitempty"`
	StoreName string `json:"store_name"`
	StoreSlug string `json:"store_slug"`
}

// WatermarkSourceHandler answers GET /internal/watermark-source/:slug/:kind/:id.
// Every "nothing to draw" case is a 404; a DB error is a 500.
type WatermarkSourceHandler struct {
	db           *gorm.DB
	mediaBaseURL string
}

func NewWatermarkSourceHandler(db *gorm.DB, mediaBaseURL string) *WatermarkSourceHandler {
	return &WatermarkSourceHandler{db: db, mediaBaseURL: strings.TrimRight(mediaBaseURL, "/")}
}

func (h *WatermarkSourceHandler) Get(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	notFound := func() { c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not_found"}) }
	fail := func() { c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "lookup_failed"}) }

	kind := c.Param("kind")
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || (kind != watermark.KindProduct && kind != watermark.KindMockup) {
		notFound()
		return
	}
	ctx := c.Request.Context()
	store, err := stores.NewRepository(h.db).GetBySlug(ctx, strings.ToLower(strings.TrimSpace(c.Param("slug"))))
	if errors.Is(err, stores.ErrNotFound) {
		notFound()
		return
	}
	if err != nil {
		fail()
		return
	}
	// The storefront 404s inactive stores; do not hand out their sources.
	if store.Status != stores.StatusActive {
		notFound()
		return
	}
	policy, err := watermark.LoadPolicy(ctx, h.db, store)
	if err != nil {
		fail()
		return
	}
	if policy == nil {
		notFound()
		return
	}

	// Scoped by store so one store can never read another's media.
	var key *string
	if kind == watermark.KindProduct {
		err = h.db.WithContext(ctx).Raw(`
			SELECT m.storage_key FROM product_media m
			  JOIN products p ON p.id = m.product_id
			 WHERE m.id = ? AND p.store_id = ? AND m.media_type = 'image'`, id, store.ID).Row().Scan(&key)
	} else {
		err = h.db.WithContext(ctx).Raw(`
			SELECT mockup_storage_key FROM product_personalisation_fields
			 WHERE id = ? AND store_id = ?`, id, store.ID).Row().Scan(&key)
	}
	if isNoRowsError(err) {
		notFound()
		return
	}
	if err != nil {
		fail()
		return
	}
	if key == nil || *key == "" {
		notFound()
		return
	}

	s, m := policy.Settings(), policy.Mark()
	resp := WatermarkSourceResponse{
		Version:   policy.VersionFor(*key),
		SourceURL: h.mediaBaseURL + "/" + strings.TrimLeft(*key, "/"),
		Placement: s.Placement,
		Opacity:   s.Opacity,
		Size:      s.Size,
		Color:     s.Color,
		Direction: s.Direction,
		MarkKind:  m.Kind,
		StoreName: store.Name,
		StoreSlug: store.Slug,
	}
	if m.Kind == "logo" {
		resp.LogoURL = m.Value
	}
	c.JSON(http.StatusOK, resp)
}

func (h *WatermarkSourceHandler) Register(group *gin.RouterGroup, internalSecret string) {
	group.GET("/watermark-source/:slug/:kind/:id", RequireInternalAuth(internalSecret), h.Get)
}

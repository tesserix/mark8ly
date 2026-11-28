package storefront

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/category"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/internal/stores"
	wmpolicy "github.com/mark8ly/marketplace-api/internal/watermark"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// maxStorefrontSlugBatch caps how many product handles a single
// ?slugs=a,b,c request can resolve. Mirrors homepage_content's
// maxProductSlugs. Anything above is trimmed silently.
const maxStorefrontSlugBatch = 6

// StorefrontHandler serves the public read routes rooted under
// /storefront/stores/:storeSlug. It owns no admin or tenant-scoped
// dependencies — every lookup is store-scoped by ID resolved from the
// path slug via the SlugCache in the middleware chain.
type StorefrontHandler struct {
	productRepo  product.Repository
	categoryRepo category.Repository
	watermarks   stores.WatermarkReader
	logger       *slog.Logger
	// mediaBaseURL turns a mockup storage key into a fetchable URL for
	// the 2D composite (#966). Empty simply omits the mockup.
	mediaBaseURL string
	// wmDB reads the store's image-watermark settings. Nil means off.
	wmDB *gorm.DB
}

// WithWatermarks enables watermark route URLs for stores that turn them on.
func (h *StorefrontHandler) WithWatermarks(db *gorm.DB) *StorefrontHandler {
	h.wmDB = db
	return h
}

// loadWatermarkPolicy returns the store's policy (nil when off). On error it
// has already responded 500: never fall back to unwatermarked originals.
func (h *StorefrontHandler) loadWatermarkPolicy(c *gin.Context, store *stores.Store) (*wmpolicy.Policy, bool) {
	return loadWatermarkPolicy(c, h.wmDB, store, h.logger)
}

// loadWatermarkPolicy is the shared form: a nil db means off.
func loadWatermarkPolicy(c *gin.Context, db *gorm.DB, store *stores.Store, logger *slog.Logger) (*wmpolicy.Policy, bool) {
	if db == nil {
		return nil, true
	}
	wm, err := wmpolicy.LoadPolicy(c.Request.Context(), db, store)
	if err != nil {
		respondInternal(c, logger, err)
		return nil, false
	}
	return wm, true
}

// WithMediaBaseURL sets the public base for merchant media. Returns the
// handler so it can be chained at construction.
func (h *StorefrontHandler) WithMediaBaseURL(base string) *StorefrontHandler {
	h.mediaBaseURL = base
	return h
}

// NewStorefrontHandler constructs a handler. All deps are required.
func NewStorefrontHandler(
	productRepo product.Repository,
	categoryRepo category.Repository,
	watermarks stores.WatermarkReader,
	logger *slog.Logger,
) *StorefrontHandler {
	return &StorefrontHandler{
		productRepo:  productRepo,
		categoryRepo: categoryRepo,
		watermarks:   watermarks,
		logger:       logger,
	}
}

// listPublishedQuery is the storefront pagination input. Validation
// failures translate to 404 — the anonymous path never leaks field names.
type listPublishedQuery struct {
	Page     int    `form:"page" binding:"omitempty,min=1"`
	PageSize int    `form:"page_size" binding:"omitempty,min=1,max=100"`
	Search   string `form:"search" binding:"omitempty,max=200"`
}

func (q *listPublishedQuery) defaults() {
	if q.Page == 0 {
		q.Page = 1
	}
	if q.PageSize == 0 {
		q.PageSize = 20
	}
}

// List handles GET /storefront/stores/:storeSlug/products.
//
// When the ?slugs=a,b,c query param is present, resolves those exact
// handles in order (capped at maxStorefrontSlugBatch) via the batched
// ListPublishedBySlugs path — used by the featured_products homepage
// block when the merchant hand-picks products. Otherwise returns the
// paginated published listing.
func (h *StorefrontHandler) List(c *gin.Context) {
	store := c.MustGet("store").(*stores.Store)
	watermark, err := h.watermarks.GetProductsWatermark(c.Request.Context(), store.ID)
	if err != nil {
		respondInternal(c, h.logger, err)
		return
	}
	wm, ok := h.loadWatermarkPolicy(c, store)
	if !ok {
		return
	}
	if checkIfNoneMatch(c, store, watermark, wm.Tag()) {
		return
	}

	if rawSlugs := c.Query("slugs"); rawSlugs != "" {
		h.listBySlugs(c, store, watermark, wm, rawSlugs)
		return
	}

	var q listPublishedQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		respondNotFound(c)
		return
	}
	q.defaults()

	aggs, err := h.productRepo.ListPublished(c.Request.Context(), product.ListPublishedQuery{
		StoreID:  store.ID,
		Page:     q.Page,
		PageSize: q.PageSize,
		Search:   q.Search,
	})
	if err != nil {
		respondInternal(c, h.logger, err)
		return
	}

	catByID, err := h.storeCategoryMap(c, store.ID)
	if err != nil {
		respondInternal(c, h.logger, err)
		return
	}

	out := make([]StorefrontProductResponse, 0, len(aggs))
	for i := range aggs {
		refs := resolveStorefrontCategoryRefs(&aggs[i], catByID)
		out = append(out, ToStorefrontProductResponse(&aggs[i], refs, wm))
	}

	setCacheHeaders(c, store, watermark, wm.Tag())
	c.JSON(http.StatusOK, gin.H{
		"data": out,
		"meta": gin.H{"page": q.Page, "page_size": q.PageSize},
	})
}

// listBySlugs resolves the ?slugs=a,b,c batch path. Duplicate and
// empty tokens are dropped; the set is capped at maxStorefrontSlugBatch.
// Missing handles silently drop from the response (no 404).
func (h *StorefrontHandler) listBySlugs(c *gin.Context, store *stores.Store, watermark time.Time, wm *wmpolicy.Policy, rawSlugs string) {
	parts := strings.Split(rawSlugs, ",")
	slugs := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		slugs = append(slugs, p)
		if len(slugs) >= maxStorefrontSlugBatch {
			break
		}
	}

	aggs, err := h.productRepo.ListPublishedBySlugs(c.Request.Context(), store.ID, slugs)
	if err != nil {
		respondInternal(c, h.logger, err)
		return
	}

	catByID, err := h.storeCategoryMap(c, store.ID)
	if err != nil {
		respondInternal(c, h.logger, err)
		return
	}

	out := make([]StorefrontProductResponse, 0, len(aggs))
	for i := range aggs {
		refs := resolveStorefrontCategoryRefs(&aggs[i], catByID)
		out = append(out, ToStorefrontProductResponse(&aggs[i], refs, wm))
	}

	setCacheHeaders(c, store, watermark, wm.Tag())
	c.JSON(http.StatusOK, gin.H{"data": out})
}

// GetByHandle handles GET /storefront/stores/:storeSlug/products/:handle.
func (h *StorefrontHandler) GetByHandle(c *gin.Context) {
	store := c.MustGet("store").(*stores.Store)
	handle := c.Param("handle")
	if handle == "" {
		respondNotFound(c)
		return
	}
	watermark, err := h.watermarks.GetProductsWatermark(c.Request.Context(), store.ID)
	if err != nil {
		respondInternal(c, h.logger, err)
		return
	}
	wm, ok := h.loadWatermarkPolicy(c, store)
	if !ok {
		return
	}
	if checkIfNoneMatch(c, store, watermark, wm.Tag()) {
		return
	}
	agg, err := h.productRepo.GetPublishedByHandle(c.Request.Context(), store.ID, handle)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			respondNotFound(c)
			return
		}
		respondInternal(c, h.logger, err)
		return
	}
	catByID, err := h.storeCategoryMap(c, store.ID)
	if err != nil {
		respondInternal(c, h.logger, err)
		return
	}
	refs := resolveStorefrontCategoryRefs(agg, catByID)

	resp := ToStorefrontProductResponse(agg, refs, wm)

	// Personalisation fields, detail-only (#965). Loaded separately
	// because they are deliberately not part of product.Aggregate — see
	// internal/product/models_personalisation.go — and because a listing
	// must not pay for them.
	//
	// A failure here does NOT fail the page. A product whose fields could
	// not be read still sells as a plain product; refusing to render it
	// would turn a read error on an optional section into a dead product
	// page. The buyer simply sees no form, and the error is logged.
	fields, fErr := h.productRepo.ListPersonalisationFields(
		c.Request.Context(), agg.Product.ID, store.ID, agg.Product.TenantID)
	if fErr != nil {
		h.logger.ErrorContext(c.Request.Context(),
			"storefront: personalisation fields unreadable; rendering product without them",
			"product_id", agg.Product.ID, "err", fErr)
	} else {
		resp.Personalisation = ToStorefrontPersonalisationFields(fields, h.mediaBaseURL, wm)
	}

	setCacheHeaders(c, store, watermark, wm.Tag())
	c.JSON(http.StatusOK, resp)
}

// storeCategoryMap loads all active categories for the store into an
// id-keyed map so the mapper can hydrate product category refs without
// an extra DB hop per product.
func (h *StorefrontHandler) storeCategoryMap(c *gin.Context, storeID string) (map[string]category.Category, error) {
	cats, err := h.categoryRepo.ListActiveByStoreID(c.Request.Context(), storeID)
	if err != nil {
		return nil, err
	}
	m := make(map[string]category.Category, len(cats))
	for _, cat := range cats {
		m[cat.ID] = cat
	}
	return m, nil
}

// resolveStorefrontCategoryRefs filters a product aggregate's category
// links through the pre-built id-keyed store category map, dropping any
// link whose category is not active / not in the store's visible tree.
func resolveStorefrontCategoryRefs(a *product.Aggregate, catByID map[string]category.Category) []StorefrontCategoryRef {
	refs := make([]StorefrontCategoryRef, 0, len(a.CategoryLinks))
	for _, link := range a.CategoryLinks {
		cat, ok := catByID[link.CategoryID]
		if !ok {
			continue
		}
		refs = append(refs, StorefrontCategoryRef{Name: cat.Name, Slug: cat.Slug})
	}
	return refs
}

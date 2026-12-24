package storefront

import (
	"context"
	"errors"
	"github.com/mark8ly/marketplace-api/internal/checkoutcore"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/allocation"
	"github.com/mark8ly/marketplace-api/internal/stockhold"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

// CartTokenCookie is the first-party cookie carrying the server-minted cart
// identity.
//
// httpOnly: the token identifies a stock reservation, so script access buys
// the storefront nothing and costs XSS exposure. The storefront learns its
// token from the response body when it needs it; the cookie is what makes
// the identity survive a reload.
const CartTokenCookie = "mk_cart_token"

// HoldTTL is how long a cart keeps its units; see checkoutcore.HoldTTL.
const HoldTTL = checkoutcore.HoldTTL

// CartHoldsHandler serves the storefront's stock-hold surface (#232).
type CartHoldsHandler struct {
	db     *gorm.DB
	holds  *stockhold.Repository
	logger *slog.Logger
}

func NewCartHoldsHandler(db *gorm.DB, holds *stockhold.Repository, logger *slog.Logger) *CartHoldsHandler {
	return &CartHoldsHandler{db: db, holds: holds, logger: logger}
}

type cartHoldItem struct {
	VariantID string `json:"variant_id" binding:"required,uuid"`
	Quantity  int    `json:"quantity"   binding:"required,min=1"`
}

type cartHoldsRequest struct {
	CartToken string         `json:"cart_token"`
	Items     []cartHoldItem `json:"items" binding:"required,min=1,dive"`
}

type cartHoldItemResult struct {
	VariantID string `json:"variant_id"`
	// Status is "held", "unheld" (in stock only split across warehouses;
	// checkout splits it) or "insufficient".
	Status string `json:"status"`
	// Available is what the shopper can actually have right now. Reported
	// so the storefront can say "only 2 left" rather than a bare failure.
	Available int `json:"available"`
}

// Place creates or refreshes holds for a cart.
//
// # Per-item status rather than all-or-nothing
//
// A cart of five items where one is short must tell the shopper WHICH one.
// Failing the whole request would lose the other four holds to whoever asks
// next, and would give the storefront nothing to render.
//
// # One transaction for the whole cart
//
// Each item's hold takes a row lock on its own variant_stock row, and they
// commit together. A partial commit would leave a cart holding some of what
// the shopper believes they have.
func (h *CartHoldsHandler) Place(c *gin.Context) {
	var req cartHoldsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "message": "cart hold request could not be parsed"})
		return
	}

	cartToken := req.CartToken
	if cartToken == "" {
		if ck, err := c.Cookie(CartTokenCookie); err == nil {
			cartToken = ck
		}
	}
	if _, err := uuid.Parse(cartToken); err != nil {
		// Mint rather than reject: a first cart write has no token yet, and
		// an unparseable one from a stale client is not worth an error the
		// shopper cannot act on.
		cartToken = uuid.NewString()
	}

	store := c.MustGet("store").(*stores.Store)
	storeID := store.ID
	expiresAt := time.Now().Add(HoldTTL)
	results := make([]cartHoldItemResult, 0, len(req.Items))

	err := h.db.Transaction(func(tx *gorm.DB) error {
		// Where this store's stock lives, in the order checkout fills it.
		// Read-only on purpose: a shopper adding to their cart must never
		// create merchant configuration. A store without a warehouse has no
		// stock rows either, so its items are reported insufficient.
		//
		// Every warehouse, not just the default: a variant stocked only at
		// a second warehouse is sellable (checkout allocates across all of
		// them), and holding only at the default reported it as sold out,
		// which emptied it from the shopper's cart (S1 F172).
		whs, err := checkoutcore.StoreWarehousesInFillOrder(c.Request.Context(), tx, storeID)
		if err != nil {
			return err
		}
		var keep []stockhold.VariantLocation

		for _, item := range req.Items {
			// Ownership check FIRST. This surface is unauthenticated beyond
			// the shared storefront key, so without it a caller could hold
			// — and probe the stock of — any variant in the estate through
			// any store's slug.
			var owned int64
			if err := tx.Raw(
				`SELECT count(*) FROM product_variants WHERE id = ? AND store_id = ?`,
				item.VariantID, storeID).Scan(&owned).Error; err != nil {
				return err
			}
			if owned == 0 {
				return errVariantNotInStore
			}

			res, at, err := holdAtFirstWarehouse(c.Request.Context(), tx, h.holds, cartToken, item.VariantID, item.Quantity, whs)
			if err != nil {
				return err
			}
			results = append(results, res)
			if at != "" {
				keep = append(keep, stockhold.VariantLocation{VariantID: item.VariantID, LocationID: at})
			}
		}
		// A line that moved warehouse, shrank to unheld or left the cart
		// must not keep its old reservation.
		if err := h.holds.ReleaseExcept(c.Request.Context(), tx, cartToken, keep); err != nil {
			return err
		}
		return nil
	})

	switch {
	case errors.Is(err, errVariantNotInStore):
		c.JSON(http.StatusNotFound, gin.H{"error": "variant_not_found", "message": "variant does not belong to this store"})
		return
	case err != nil:
		if h.logger != nil {
			h.logger.Error("cart holds: place failed", "err", err, "store_id", storeID)
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": "could not place stock holds"})
		return
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(CartTokenCookie, cartToken, int(HoldTTL.Seconds()), "/", "", c.Request.TLS != nil, true)
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"cart_token": cartToken,
		"expires_at": expiresAt.UTC(),
		"items":      results,
	}})
}

// Release drops a cart's holds, for an explicit cart clear.
//
// Idempotent and deliberately incurious: releasing a cart that holds nothing
// is a success, because the caller's intent — "this cart holds nothing" — is
// satisfied either way.
func (h *CartHoldsHandler) Release(c *gin.Context) {
	cartToken := c.Param("cartToken")
	if _, err := uuid.Parse(cartToken); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_cart_token", "message": "cart_token must be a UUID"})
		return
	}

	if err := h.db.Transaction(func(tx *gorm.DB) error {
		return h.holds.Release(c.Request.Context(), tx, cartToken)
	}); err != nil {
		if h.logger != nil {
			h.logger.Error("cart holds: release failed", "err", err)
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": "could not release stock holds"})
		return
	}

	c.SetCookie(CartTokenCookie, "", -1, "/", "", c.Request.TLS != nil, true)
	c.Status(http.StatusNoContent)
}

// holdAtFirstWarehouse holds the whole quantity at the first warehouse, in
// fill order, that has it. When none does alone but together they do, the
// line is reported "unheld": checkout can still split it across warehouses,
// so it must not be capped. Only a real shortfall is "insufficient".
func holdAtFirstWarehouse(ctx context.Context, tx *gorm.DB, holds *stockhold.Repository,
	cartToken, variantID string, qty int, whs []allocation.Warehouse) (cartHoldItemResult, string, error) {
	total := 0
	for _, wh := range whs {
		err := holds.Hold(ctx, tx, cartToken, variantID, wh.ID, qty, HoldTTL)
		if err == nil {
			return cartHoldItemResult{VariantID: variantID, Status: "held", Available: qty}, wh.ID, nil
		}
		if !errors.Is(err, stockhold.ErrInsufficientStock) {
			return cartHoldItemResult{}, "", err
		}
		avail, err := holds.Available(ctx, tx, variantID, wh.ID, cartToken)
		if err != nil {
			return cartHoldItemResult{}, "", err
		}
		total += avail
	}
	if total >= qty {
		return cartHoldItemResult{VariantID: variantID, Status: "unheld", Available: total}, "", nil
	}
	return cartHoldItemResult{VariantID: variantID, Status: "insufficient", Available: total}, "", nil
}

var errVariantNotInStore = errors.New("storefront: variant does not belong to this store")

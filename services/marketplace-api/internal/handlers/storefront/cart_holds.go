package storefront

import (
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/inventory"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// CartHoldsHandler reserves stock for a shopper about to pay. Holds are keyed
// by the httpOnly cart cookie, not by customer, so guests are covered too.
type CartHoldsHandler struct {
	db     *gorm.DB
	logger *slog.Logger
}

func NewCartHoldsHandler(db *gorm.DB, logger *slog.Logger) *CartHoldsHandler {
	return &CartHoldsHandler{db: db, logger: logger}
}

type cartHoldItem struct {
	VariantID string `json:"variant_id"`
	Quantity  int    `json:"quantity"`
}

type cartHoldRequest struct {
	Items []cartHoldItem `json:"items"`
}

type cartHoldResponse struct {
	ExpiresAt time.Time      `json:"expires_at"`
	Items     []cartHoldItem `json:"items"`
}

// Reserve takes or refreshes this cart's holds. All-or-nothing: one short line
// releases the whole request, so a shopper is never sent to payment holding
// part of their basket.
func (h *CartHoldsHandler) Reserve(c *gin.Context) {
	var req cartHoldRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCartHoldBadRequest(c,"invalid request body")
		return
	}
	if len(req.Items) == 0 {
		respondCartHoldBadRequest(c,"items must not be empty")
		return
	}
	for _, it := range req.Items {
		if it.Quantity <= 0 {
			respondCartHoldBadRequest(c,"quantity must be greater than zero")
			return
		}
		if _, err := uuid.Parse(it.VariantID); err != nil {
			respondCartHoldBadRequest(c,"variant_id must be a uuid")
			return
		}
	}

	items := append([]cartHoldItem(nil), req.Items...)
	// Consistent lock order across concurrent multi-line reservations.
	sort.Slice(items, func(i, j int) bool { return items[i].VariantID < items[j].VariantID })

	token := ensureCartToken(c, requestIsSecure(c))
	ttl := cartHoldTTLMinutes * time.Minute
	expiresAt := time.Now().Add(ttl)

	err := h.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		for _, it := range items {
			err := inventory.Hold(c.Request.Context(), tx, inventory.HoldRequest{
				CartToken:  token,
				VariantID:  it.VariantID,
				LocationID: inventory.DefaultLocationID,
				Qty:        it.Quantity,
				TTL:        ttl,
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		h.respondErr(c, err)
		return
	}

	c.JSON(http.StatusOK, cartHoldResponse{ExpiresAt: expiresAt, Items: items})
}

// Release hands the cart's reserved units back, e.g. when the shopper
// abandons checkout. Releasing a cart that holds nothing is not an error.
func (h *CartHoldsHandler) Release(c *gin.Context) {
	token := readCartToken(c)
	if token == "" {
		c.Status(http.StatusNoContent)
		return
	}
	if err := inventory.Release(c.Request.Context(), h.db, token); err != nil {
		h.respondErr(c, err)
		return
	}
	clearCartToken(c, requestIsSecure(c))
	c.Status(http.StatusNoContent)
}

func (h *CartHoldsHandler) respondErr(c *gin.Context, err error) {
	if errors.Is(err, apperrors.ErrInsufficientStock) {
		c.AbortWithStatusJSON(http.StatusConflict, map[string]any{
			"error":   string(apperrors.CodeInsufficientStock),
			"message": "not enough stock available",
		})
		return
	}
	if h.logger != nil {
		h.logger.Error("storefront cart holds: unhandled error", "err", err.Error())
	}
	c.AbortWithStatusJSON(http.StatusInternalServerError, map[string]any{
		"error":   "internal",
		"message": "internal server error",
	})
}

func respondCartHoldBadRequest(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusBadRequest, map[string]any{
		"error":   string(apperrors.CodeValidationFailed),
		"message": msg,
	})
}

// requestIsSecure reports whether the shopper reached us over TLS, including
// through the mesh's TLS-terminating gateway.
func requestIsSecure(c *gin.Context) bool {
	return c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
}

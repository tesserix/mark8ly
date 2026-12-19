// Package admin — subscription_keep_store.go: POST .../subscription/keep-store,
// the "keep your store" card-add (see internal/subscription/keepstore).
package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/keepstore"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// KeepStoreStarter is satisfied by *keepstore.Service.
type KeepStoreStarter interface {
	Start(ctx context.Context, in keepstore.Input) (keepstore.Output, error)
}

type KeepStoreHandler struct {
	svc    KeepStoreStarter
	logger *slog.Logger
}

func NewKeepStoreHandler(svc KeepStoreStarter, logger *slog.Logger) *KeepStoreHandler {
	return &KeepStoreHandler{svc: svc, logger: logger}
}

// KeepStoreRequest is the body of POST .../subscription/keep-store.
type KeepStoreRequest struct {
	Period     string `json:"period"      binding:"required,oneof=monthly annual"`
	SuccessURL string `json:"success_url" binding:"required"`
	CancelURL  string `json:"cancel_url"  binding:"required"`
}

// Start handles POST /admin/stores/:storeId/subscription/keep-store and
// answers {"url", "kind"} where kind is "checkout" or "portal".
func (h *KeepStoreHandler) Start(c *gin.Context) {
	storeID, err := uuid.Parse(c.Param("storeId"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("storeId", "invalid uuid"), h.logger)
		return
	}
	tenantID, err := uuid.Parse(c.GetString("tenant_id"))
	if err != nil {
		RespondErr(c, apperrors.ValidationFailed("tenant_id", "invalid uuid"), h.logger)
		return
	}

	var req KeepStoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		RespondErr(c, apperrors.ValidationFailed("body", "invalid request body"), h.logger)
		return
	}

	out, err := h.svc.Start(c.Request.Context(), keepstore.Input{
		TenantID:   tenantID,
		StoreID:    storeID,
		Period:     subscription.SubscriptionPeriod(req.Period),
		Email:      c.GetString("user_email"),
		SuccessURL: req.SuccessURL,
		CancelURL:  req.CancelURL,
		Now:        time.Now().UTC(),
	})
	switch {
	case errors.Is(err, keepstore.ErrBillingCurrencyMissing):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "billing_currency_missing"})
		return
	case errors.Is(err, keepstore.ErrNotEligible):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "not_eligible"})
		return
	case err != nil:
		RespondErr(c, err, h.logger)
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": out.URL, "kind": out.Kind})
}

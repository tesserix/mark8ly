// Package admin — subscription_keep_store.go: POST .../subscription/keep-store,
// the "keep your store" card-add (see internal/subscription/keepstore).
package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/keepstore"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// KeepStoreStarter is satisfied by *keepstore.Service.
type KeepStoreStarter interface {
	Start(ctx context.Context, in keepstore.Input) (keepstore.Output, error)
}

// AdminOrigin returns the store's admin origin (ADMIN_BASE_URL_TEMPLATE with
// its slug), or "" when unknown.
type AdminOrigin func(ctx context.Context, tenantID, storeID uuid.UUID) string

type KeepStoreHandler struct {
	svc    KeepStoreStarter
	origin AdminOrigin
	logger *slog.Logger
}

func NewKeepStoreHandler(svc KeepStoreStarter, origin AdminOrigin, logger *slog.Logger) *KeepStoreHandler {
	return &KeepStoreHandler{svc: svc, origin: origin, logger: logger}
}

// onOrigin reports whether raw is an absolute URL on origin (same scheme and
// host, no userinfo). Stripe redirects the merchant there, so anything else
// would make this endpoint an open redirect.
func onOrigin(raw, origin string) bool {
	u, err := url.Parse(raw)
	o, oerr := url.Parse(origin)
	if err != nil || oerr != nil || o.Host == "" || u.User != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, o.Scheme) && strings.EqualFold(u.Host, o.Host)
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

	origin := ""
	if h.origin != nil {
		origin = h.origin(c.Request.Context(), tenantID, storeID)
	}
	if !onOrigin(req.SuccessURL, origin) || !onOrigin(req.CancelURL, origin) {
		RespondErr(c, apperrors.ValidationFailed("success_url", "success_url and cancel_url must be on the store's admin site"), h.logger)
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
	case errors.Is(err, billingstripe.ErrCurrencyNotAvailable):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error":   "currency_not_available",
			"message": "Studio is not yet available in your store's currency. No charge has been made. Please contact support.",
		})
		return
	case errors.Is(err, keepstore.ErrRestoreFirst):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error":   "restore_first",
			"message": "Your subscription is scheduled to cancel. Please restore your subscription first.",
		})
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

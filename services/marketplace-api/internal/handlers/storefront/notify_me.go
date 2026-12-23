// Package storefront — notify_me.go: NotifyMeHandler manages product
// notification subscriptions (back_in_stock, price_drop) for mobile
// storefront customers.
package storefront

import (
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/customer"
	"github.com/mark8ly/marketplace-api/internal/notifyme"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// NotifyMeHandler serves notify-me subscription endpoints.
type NotifyMeHandler struct {
	repo     *notifyme.Repository
	products product.Repository
	logger   *slog.Logger
}

// NewNotifyMeHandler constructs a NotifyMeHandler. products is needed only
// by the web route (SubscribeWeb).
func NewNotifyMeHandler(repo *notifyme.Repository, products product.Repository, logger *slog.Logger) *NotifyMeHandler {
	return &NotifyMeHandler{repo: repo, products: products, logger: logger}
}

type notifyMeWebRequest struct {
	Email     string `json:"email"`
	VariantID string `json:"variant_id"`
}

func notifyMeRefuse(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": "notify_me_refused", "message": message})
}

// SubscribeWeb handles POST /storefront/stores/:storeSlug/products/:handle/notify-me
// (F59). Public: a guest gives an address; a signed-in member's profile is
// attached too. Only an out-of-stock variant of a published product of this
// store can be signed up for.
func (h *NotifyMeHandler) SubscribeWeb(c *gin.Context) {
	store := c.MustGet("store").(*stores.Store)

	var req notifyMeWebRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		notifyMeRefuse(c, http.StatusBadRequest, "Enter a valid email address.")
		return
	}
	email, ok := validNotifyEmail(req.Email)
	if !ok {
		notifyMeRefuse(c, http.StatusBadRequest, "Enter a valid email address.")
		return
	}

	agg, err := h.products.GetPublishedByHandle(c.Request.Context(), store.ID, c.Param("handle"))
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			respondNotFound(c)
			return
		}
		respondInternal(c, h.logger, err)
		return
	}

	var variant *product.Variant
	switch {
	case req.VariantID != "":
		for i := range agg.Variants {
			if agg.Variants[i].ID == req.VariantID {
				variant = &agg.Variants[i]
			}
		}
	case len(agg.Variants) == 1:
		variant = &agg.Variants[0]
	default:
		notifyMeRefuse(c, http.StatusBadRequest, "Choose an option first.")
		return
	}
	if variant == nil {
		notifyMeRefuse(c, http.StatusBadRequest, "That option isn't available for this product.")
		return
	}
	if variant.InStock() {
		notifyMeRefuse(c, http.StatusUnprocessableEntity, "This is in stock — you can order it now.")
		return
	}

	tenantID, _ := uuid.Parse(store.TenantID)
	storeID, _ := uuid.Parse(store.ID)
	productID, _ := uuid.Parse(agg.Product.ID)
	variantID, _ := uuid.Parse(variant.ID)
	sub := &notifyme.ProductNotifySubscription{
		TenantID:   tenantID,
		StoreSlug:  store.Slug,
		StoreID:    storeID,
		ProductID:  productID,
		VariantID:  &variantID,
		Email:      email,
		NotifyType: notifyme.TypeBackInStock,
	}
	if v, ok := c.Get(CustomerProfileKey); ok {
		if p, ok := v.(*customer.CustomerProfile); ok && p != nil {
			id := p.ID
			sub.CustomerID = &id
		}
	}
	if err := h.repo.Upsert(sub); err != nil {
		respondInternal(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"subscribed": true})
}

// validNotifyEmail accepts a bare address only ("a@b.example"), not a
// display-name form, and returns it trimmed.
func validNotifyEmail(raw string) (string, bool) {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > 320 {
		return "", false
	}
	addr, err := mail.ParseAddress(v)
	if err != nil || addr.Address != v || !strings.Contains(v[strings.LastIndex(v, "@"):], ".") {
		return "", false
	}
	return v, true
}

// Subscribe handles POST /mobile/storefront/stores/:storeSlug/products/:handle/notify-me.
// Upserts a notification subscription for the authenticated customer.
func (h *NotifyMeHandler) Subscribe(c *gin.Context) {
	profile := mustGetCustomerProfile(c)
	if profile == nil {
		return
	}

	storeVal, _ := c.Get("store")
	store, _ := storeVal.(*stores.Store)
	if store == nil {
		respondNotFound(c)
		return
	}

	var req notifyme.SubscribeInput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": err.Error(),
		})
		return
	}

	productID, err := uuid.Parse(req.ProductID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "invalid product_id",
		})
		return
	}

	tenantID, _ := uuid.Parse(store.TenantID)
	storeID, _ := uuid.Parse(store.ID)
	customerID := profile.ID

	sub := &notifyme.ProductNotifySubscription{
		TenantID:   tenantID,
		StoreSlug:  store.Slug,
		StoreID:    storeID,
		CustomerID: &customerID,
		ProductID:  productID,
		Email:      profile.Email,
		NotifyType: req.NotifyType,
	}

	if err := h.repo.Upsert(sub); err != nil {
		h.logger.Error("notify-me subscribe failed",
			"error", err,
			"customer_id", profile.ID,
			"product_id", req.ProductID,
		)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to subscribe",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":      sub.ID,
		"message": "subscribed",
	})
}

// Unsubscribe handles DELETE /mobile/storefront/stores/:storeSlug/products/:handle/notify-me/:notifyType.
// Removes the notification subscription for the authenticated customer.
func (h *NotifyMeHandler) Unsubscribe(c *gin.Context) {
	profile := mustGetCustomerProfile(c)
	if profile == nil {
		return
	}

	notifyType := c.Param("notifyType")
	if notifyType != notifyme.TypeBackInStock && notifyType != notifyme.TypePriceDrop {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "notify_type must be back_in_stock or price_drop",
		})
		return
	}

	// The product_id needs to come from somewhere — in the mobile route,
	// :handle is the product handle, not the UUID. We accept product_id
	// as a query parameter for the delete endpoint.
	productIDStr := c.Query("product_id")
	if productIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "product_id query parameter is required",
		})
		return
	}

	productID, err := uuid.Parse(productIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "validation_error",
			"message": "invalid product_id",
		})
		return
	}

	if err := h.repo.Delete(profile.ID, productID, notifyType); err != nil {
		h.logger.Error("notify-me unsubscribe failed",
			"error", err,
			"customer_id", profile.ID,
			"product_id", productID,
		)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal",
			"message": "failed to unsubscribe",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "unsubscribed"})
}

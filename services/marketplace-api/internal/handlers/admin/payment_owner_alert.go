package admin

import (
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/email"
)

// WithOwnerAlerts emails the owner whenever payment settings change. Admins
// can change where customer payments go, so the owner must hear about it. The
// mail goes to the billing address (store_subscriptions.email): every merchant
// email uses it, and only the owner can change it. adminURLTemplate is ADMIN_BASE_URL_TEMPLATE; empty omits the link.
func (h *PaymentSettingsHandler) WithOwnerAlerts(mail email.Client, adminURLTemplate string) *PaymentSettingsHandler {
	h.ownerMail = mail
	h.adminURL = adminURLTemplate
	return h
}

// alertOwner is best effort: the change is already saved, so failures are
// logged, never returned. change is fixed text, never provider output.
func (h *PaymentSettingsHandler) alertOwner(c *gin.Context, change string) {
	store := storeFromCtx(c)
	if store == nil {
		return
	}
	h.alertStoreOwner(c.Request.Context(), store.ID, store.TenantID, change, strings.TrimSpace(c.GetString("user_email")))
}

// alertStoreOwner is alertOwner without a request (background jobs pass no changedBy).
func (h *PaymentSettingsHandler) alertStoreOwner(parent context.Context, storeID, tenantID, change, changedBy string) {
	if h.ownerMail == nil {
		return
	}
	store := struct{ ID, TenantID string }{storeID, tenantID}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	var row struct {
		Email     *string
		StoreName string
		Slug      string
	}
	err := h.db.WithContext(ctx).Raw(`
		SELECT sub.email, s.name AS store_name, s.slug
		FROM stores s
		LEFT JOIN store_subscriptions sub ON sub.store_id = s.id
		WHERE s.id = ? AND s.tenant_id = ?
		LIMIT 1`, store.ID, store.TenantID).Scan(&row).Error
	if err != nil || row.Email == nil || strings.TrimSpace(*row.Email) == "" {
		h.logger.Warn("payment change owner email: owner not found", "store_id", store.ID)
		return
	}
	data := map[string]any{
		"store_id":     store.ID,
		"tenant_id":    store.TenantID,
		"store_name":   row.StoreName,
		"change":       change,
		"changed_by":   changedBy,
		"settings_url": "",
	}
	if h.adminURL != "" && row.Slug != "" {
		data["settings_url"] = strings.ReplaceAll(h.adminURL, "{slug}", row.Slug) + "/settings/payments"
	}
	if err := h.ownerMail.Send(ctx, email.TemplatePaymentSettingsChanged, *row.Email, data); err != nil {
		h.logger.Warn("payment change owner email: send failed", "store_id", store.ID)
	}
}

// paymentProviderName turns a provider key into the name a seller recognises.
func paymentProviderName(provider string) string {
	switch strings.ToLower(provider) {
	case "stripe":
		return "Stripe"
	case "razorpay":
		return "Razorpay"
	case "paypal":
		return "PayPal"
	}
	if provider == "" {
		return "A payment provider"
	}
	return strings.ToUpper(provider[:1]) + provider[1:]
}

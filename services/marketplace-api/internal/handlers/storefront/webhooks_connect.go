package storefront

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/payment"
)

// WithStripeConnectWebhookSecret sets the signing secret of the platform's
// Connect webhook endpoint (events from sellers' connected accounts).
func (h *WebhookHandler) WithStripeConnectWebhookSecret(s string) *WebhookHandler {
	h.connectWebhookSecret = s
	return h
}

// HandleStripeConnectWebhook handles POST /connect-webhooks/stripe: one
// endpoint for every connected account. The event's "account" names the
// seller; the store is found by stripe_account_id, then the event runs
// through the same processing as a store's own webhook.
//
// Always 200 except on success paths that already answer: Stripe would retry
// anything else for days, and an unknown account will never become known.
func (h *WebhookHandler) HandleStripeConnectWebhook(c *gin.Context) {
	if h.connectWebhookSecret == "" {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error"})
		return
	}
	ctx := c.Request.Context()
	verifier := payment.NewStripeGateway("", h.connectWebhookSecret, "live")
	if _, err := verifier.VerifyWebhook(ctx, body, extractWebhookSignature(c, "stripe")); err != nil {
		h.logError("connect webhook: signature verification failed", "err", err)
		c.JSON(http.StatusOK, gin.H{"status": "rejected"})
		return
	}
	var head struct {
		Type     string `json:"type"`
		Account  string `json:"account"`
		Livemode bool   `json:"livemode"`
	}
	if err := json.Unmarshal(body, &head); err != nil || head.Account == "" {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}

	var cfg webhookGatewayConfigRow
	res := h.db.WithContext(ctx).Where("provider = 'stripe' AND stripe_account_id = ?", head.Account).Limit(1).Find(&cfg)
	if res.Error != nil || res.RowsAffected == 0 {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	if head.Type == "account.application.deauthorized" {
		if err := h.db.WithContext(ctx).Model(&cfg).Where("id = ?", cfg.ID).Update("is_active", false).Error; err != nil {
			h.logError("connect webhook: deactivate after deauthorization", "store_id", cfg.StoreID.String(), "err", err)
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
		return
	}
	if !cfg.IsActive {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	// The live Connect endpoint also receives test-mode events; a test card
	// costs nothing, so a test event must never act on a live connection.
	if head.Livemode != (cfg.Mode == "live") {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	cfg.signingOverride = h.connectWebhookSecret
	h.processWithConfig(c, ctx, "stripe", body, cfg)
}

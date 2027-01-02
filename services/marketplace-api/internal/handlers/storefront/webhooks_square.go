package storefront

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/payment"
)

// WithSquareConnect sets the platform Square webhook subscription's signature
// key and the notification URL it was registered with (Square signs the URL).
func (h *WebhookHandler) WithSquareConnect(signatureKey, notificationURL string) *WebhookHandler {
	h.squareSignatureKey, h.squareNotificationURL = signatureKey, notificationURL
	return h
}

// WithSquareBaseURL points Square calls at another host (tests).
func (h *WebhookHandler) WithSquareBaseURL(u string) *WebhookHandler {
	h.squareBaseURL = u
	return h
}

// HandleSquareConnectWebhook handles POST /connect-webhooks/square: one
// endpoint for every connected Square seller. The signature is checked, the
// store is found by merchant_id, and the event runs through the same
// processing as a store's own webhook (which reads the payment back).
//
// An unknown merchant answers 200: Square retries anything else, and an
// unknown merchant will never become known.
func (h *WebhookHandler) HandleSquareConnectWebhook(c *gin.Context) {
	if h.squareSignatureKey == "" {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error"})
		return
	}
	if !payment.VerifySquareSignature(h.squareSignatureKey, h.squareNotificationURL, body, c.GetHeader("X-Square-Hmacsha256-Signature")) {
		h.logError("square webhook: signature verification failed")
		c.JSON(http.StatusForbidden, gin.H{"status": "rejected"})
		return
	}
	var head struct {
		Type       string `json:"type"`
		MerchantID string `json:"merchant_id"`
	}
	if err := json.Unmarshal(body, &head); err != nil || head.MerchantID == "" {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	ctx := c.Request.Context()
	var cfg webhookGatewayConfigRow
	res := h.db.WithContext(ctx).Where("provider = 'square' AND square_merchant_id = ?", head.MerchantID).Limit(1).Find(&cfg)
	if res.Error != nil || res.RowsAffected == 0 {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	if head.Type == "oauth.authorization.revoked" {
		if err := h.db.WithContext(ctx).Model(&cfg).Where("id = ?", cfg.ID).Update("is_active", false).Error; err != nil {
			h.logError("square webhook: deactivate after revocation", "store_id", cfg.StoreID.String(), "err", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "retry"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
		return
	}
	if !cfg.IsActive {
		c.JSON(http.StatusOK, gin.H{"status": "ignored"})
		return
	}
	h.processWithConfig(c, ctx, "square", body, cfg)
}

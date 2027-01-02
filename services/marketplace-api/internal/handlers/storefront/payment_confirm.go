package storefront

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/mark8ly/marketplace-api/internal/payment"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

// HandleConfirmPayment handles POST /orders/:id/confirm-payment, called when a
// buyer comes back from a hosted payment page. It trusts nothing from the
// client: it asks the provider, with the store's own credentials, about the
// order's pending transaction (capturing it if the buyer approved it) and
// records the result through the same path the webhook uses. Providers that
// cannot be asked (Stripe: the webhook records the payment) answer
// nothing_to_confirm.
func (h *WebhookHandler) HandleConfirmPayment(c *gin.Context) {
	ctx := c.Request.Context()
	storeVal, _ := c.Get("store")
	store, _ := storeVal.(*stores.Store)
	if store == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "store context missing"})
		return
	}
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	var tx struct {
		Provider         string
		ProviderIntentID string
		Amount           decimal.Decimal
		CurrencyCode     string
	}
	res := h.db.WithContext(ctx).Raw(
		`SELECT pt.provider, pt.provider_intent_id, pt.amount, pt.currency_code
		   FROM payment_transactions pt
		   JOIN orders o ON o.id = pt.order_id
		  WHERE pt.order_id = ? AND o.store_id = ? AND pt.status <> 'captured'
		  ORDER BY pt.created_at DESC LIMIT 1`, orderID, store.ID).Scan(&tx)
	if res.Error != nil {
		h.logError("confirm-payment: transaction lookup failed", "order_id", orderID.String(), "err", res.Error)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lookup failed"})
		return
	}
	if res.RowsAffected == 0 || tx.ProviderIntentID == "" {
		c.JSON(http.StatusOK, gin.H{"status": "nothing_to_confirm"})
		return
	}

	var cfg webhookGatewayConfigRow
	if err := h.db.WithContext(ctx).
		Where("store_id = ? AND provider = ? AND is_active = true", store.ID, tx.Provider).
		First(&cfg).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "nothing_to_confirm"})
		return
	}
	apiKey, err := h.decryptAPIKey(ctx, cfg.APIKey)
	if err == nil {
		var secret string
		if secret, err = h.decryptAPIKey(ctx, cfg.SecretKeyEncrypted); err == nil {
			var gw payment.Gateway
			if gw, err = payment.NewGateway(tx.Provider, apiKey, secret, cfg.Mode); err == nil {
				h.pointPayPal(gw)
				h.confirmWith(c, gw, orderID, tx.Provider, tx.ProviderIntentID, tx.Amount, tx.CurrencyCode)
				return
			}
		}
	}
	h.logError("confirm-payment: gateway unavailable", "order_id", orderID.String(), "provider", tx.Provider, "err", err)
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "gateway not configured"})
}

func (h *WebhookHandler) confirmWith(c *gin.Context, gw payment.Gateway, orderID uuid.UUID, provider, providerOrderID string, amount decimal.Decimal, currency string) {
	sg, ok := gw.(payment.OrderStatusGateway)
	if !ok {
		c.JSON(http.StatusOK, gin.H{"status": "nothing_to_confirm"})
		return
	}
	ctx := c.Request.Context()
	op, err := sg.FetchOrderPayment(ctx, providerOrderID)
	if err != nil {
		h.logError("confirm-payment: provider check failed", "order_id", orderID.String(), "provider", provider, "err", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "provider_unavailable"})
		return
	}
	if op == nil {
		c.JSON(http.StatusOK, gin.H{"status": "pending"})
		return
	}
	// PayPal was sent the total at two decimals (zero for JPY, where the stored
	// total is whole anyway), so compare at that precision.
	// The provider order was created by us with the store's credentials, so a
	// mismatch means a bug or a swapped order, never a payment to record.
	if op.ReferenceID != orderID.String() || !op.Amount.Equal(amount.Round(2)) || !strings.EqualFold(op.CurrencyCode, currency) {
		h.logError("confirm-payment: provider payment does not match the order",
			"order_id", orderID.String(), "provider", provider, "reference", op.ReferenceID,
			"amount", op.Amount.String(), "want_amount", amount.String(), "currency", op.CurrencyCode)
		c.JSON(http.StatusConflict, gin.H{"error": "payment_mismatch"})
		return
	}
	evt := &payment.WebhookEvent{
		ProviderEventID:   "confirm-" + op.ProviderPaymentID,
		EventType:         op.Status,
		OrderID:           orderID.String(),
		ProviderPaymentID: op.ProviderPaymentID,
		Amount:            op.Amount,
		CurrencyCode:      op.CurrencyCode,
		PaymentMethod:     op.PaymentMethod,
	}
	switch op.Status {
	case "payment.succeeded":
		h.handlePaymentSucceeded(ctx, provider, evt)
	case "payment.failed":
		h.handlePaymentFailed(ctx, provider, evt)
	case "payment.pending":
		h.handlePaymentProcessing(ctx, provider, evt)
	}
	c.JSON(http.StatusOK, gin.H{"status": op.Status})
}

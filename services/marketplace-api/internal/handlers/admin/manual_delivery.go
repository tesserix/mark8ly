package admin

import (
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/shipping"
)

func (h *ShipmentsHandler) WithManualDelivery(enabled bool) *ShipmentsHandler {
	h.manualDelivery = enabled
	return h
}
func (h *ShippingSettingsHandler) WithManualDelivery(enabled bool) *ShippingSettingsHandler {
	h.manualDelivery = enabled
	return h
}
func (h *SettingsMetaHandler) WithManualDelivery(enabled bool) *SettingsMetaHandler {
	h.manualDelivery = enabled
	return h
}
func automatedDeliveryDisabled(c *gin.Context, enabled bool) bool {
	if !enabled {
		return false
	}
	c.AbortWithStatusJSON(409, gin.H{"error": "automated_delivery_disabled", "message": "Arrange delivery with your courier, then record shipping and tracking details in Mark8ly."})
	return true
}

var errManualDelivery = errors.New("automated delivery is disabled; arrange delivery manually")

func safeCarrierFailure(err error) string {
	if errors.Is(err, shipping.ErrShippitLabelPending) {
		return "Shippit is preparing the label. Retry this order with the same service in a moment."
	}
	var mismatch *shipping.ShippitAddressMismatch
	if errors.As(err, &mismatch) {
		return "This order ships from a warehouse that is not your Shippit pickup address. Shippit can only book from the address it verified. Use Ship another way, or move the stock to your Shippit warehouse for future orders."
	}
	var rejected *shipping.CarrierRejection
	if errors.As(err, &rejected) {
		return "Your delivery account refused the label: " + rejected.Reason + " Nothing was charged. Fix this and try again, or use Ship another way."
	}
	if errors.Is(err, shipping.ErrCarrierAuthentication) {
		return "Your delivery account could not be authenticated. Check its API key in Shipping settings."
	}
	return "Could not confirm label creation. Check your delivery account before trying again, or arrange delivery manually."
}

// carrierFailureCause is a log-only cause for a failed label. Shippit's errors
// are fixed text plus an HTTP status, never request data, so they are safe to
// log; other carriers can echo addresses back, so only their kind is kept.
func carrierFailureCause(provider string, err error) string {
	if err == nil {
		return ""
	}
	if shipping.AdapterProvider(provider) != "shippit" {
		return fmt.Sprintf("%T", errors.Unwrap(err))
	}
	msg := err.Error()
	if r := []rune(msg); len(r) > 300 {
		msg = string(r[:300])
	}
	return msg
}

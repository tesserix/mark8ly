package storefront

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/mark8ly/marketplace-api/internal/order"
)

func TestToStorefrontReturnResponse_RefundFields(t *testing.T) {
	at := time.Date(2026, 12, 23, 0, 47, 19, 0, time.UTC)
	amt := decimal.RequireFromString("899")
	got := toStorefrontReturnResponse(&order.Return{ReceivedAt: &at, RefundedAt: &at, RefundAmount: &amt})
	if got.RefundAmount == nil || *got.RefundAmount != "899.00" {
		t.Fatalf("refund_amount = %v, want 899.00", got.RefundAmount)
	}
	if got.RefundedAt == nil || *got.RefundedAt != "2026-12-23T00:47:19Z" || got.ReceivedAt == nil {
		t.Fatalf("dates = %v %v", got.ReceivedAt, got.RefundedAt)
	}
}

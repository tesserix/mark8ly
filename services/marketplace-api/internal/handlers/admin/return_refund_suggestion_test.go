package admin

import (
	"testing"

	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestReturnRefundSuggestion(t *testing.T) {
	cases := []struct {
		name                                   string
		items, subtotal, grand, ship, refunded string
		want                                   string
	}{
		// Order 00201: ₹899 kurta + ₹161.82 GST + ₹50 shipping. Buyer paid 1,060.82 for the kurta.
		{"whole order, tax included, shipping kept", "899", "899", "1110.82", "50", "0", "1060.82"},
		{"one of two items gets its share of tax and discount", "500", "1000", "1130", "50", "0", "540"},
		{"never more than what is left to refund", "899", "899", "1110.82", "50", "1000", "110.82"},
		{"no subtotal, no suggestion", "0", "0", "50", "50", "0", "0"},
	}
	for _, c := range cases {
		got := returnRefundSuggestion(d(c.items), d(c.subtotal), d(c.grand), d(c.ship), d(c.refunded))
		if !got.Equal(d(c.want)) {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

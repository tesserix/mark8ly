package instore

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/tax"
)

// auGST prices like an AU store: GST 10% inside the price (F153).
type auGST struct{}

func (auGST) QuoteCounterTax(ctx context.Context, _ *stores.Store, _ *country.SupportedCountry, items []tax.TaxableItem) (*tax.TaxBreakdown, error) {
	return tax.NewInclusiveFlatCalculator(decimal.RequireFromString("0.10"), "GST").
		Calculate(ctx, tax.TaxRequest{Items: items})
}

// An AU counter sale charges the shelf price; the GST is shown, not added.
func TestInStore_AUQuoteIncludesGST(t *testing.T) {
	s := newTestService()
	s.taxes = auGST{}
	in := baseInput() // 2 × A$20.00
	in.CanDiscount = true
	in.Discount = decimal.RequireFromString("4.00")
	q, err := s.Quote(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if !q.TaxInclusive {
		t.Error("quote not marked tax inclusive")
	}
	if !q.GrandTotal.Equal(decimal.RequireFromString("36.00")) {
		t.Errorf("grand = %s, want 36.00 (subtotal − discount)", q.GrandTotal)
	}
	// 40/11 = 3.64 GST in the shelf price, scaled by 36/40 for the discount.
	if !q.TaxTotal.Equal(decimal.RequireFromString("3.28")) {
		t.Errorf("tax = %s, want 3.28", q.TaxTotal)
	}
}

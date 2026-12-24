package tax

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

func incl(t *testing.T, rate string, in TaxRequest) *TaxBreakdown {
	t.Helper()
	bd, err := NewInclusiveFlatCalculator(decimal.RequireFromString(rate), "GST").Calculate(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if !bd.Inclusive {
		t.Fatal("breakdown not marked inclusive")
	}
	return bd
}

func wantDec(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(decimal.RequireFromString(want)) {
		t.Errorf("%s = %s, want %s", what, got, want)
	}
}

// An A$34.95 candle includes A$3.18 GST; A$10.00 shipping includes A$0.91.
func TestFlatInclusive_ExtractsGSTFromItemsAndShipping(t *testing.T) {
	bd := incl(t, "0.10", TaxRequest{Items: []TaxableItem{item("34.95", 1)}, ShippingAmount: decimal.RequireFromString("10.00")})
	if len(bd.Lines) != 2 {
		t.Fatalf("lines = %+v", bd.Lines)
	}
	wantDec(t, "item GST", bd.Lines[0].Amount, "3.18")
	wantDec(t, "shipping GST", bd.Lines[1].Amount, "0.91")
	wantDec(t, "total", bd.TaxTotal, "4.09")
	if bd.Lines[0].Description != "GST 10% included in items" || bd.Lines[1].Description != "GST 10% included in shipping" {
		t.Errorf("descriptions = %q, %q", bd.Lines[0].Description, bd.Lines[1].Description)
	}
}

func TestFlatInclusive_ExemptItemHasNoTax(t *testing.T) {
	ex := item("34.95", 2)
	ex.TaxCategory = TaxCategoryExempt
	bd := incl(t, "0.10", TaxRequest{Items: []TaxableItem{ex}, ShippingAmount: decimal.RequireFromString("10.00")})
	wantDec(t, "total", bd.TaxTotal, "0")
}

// Discount comes off the items first (DiscountTaxableItems scales Amount),
// then GST is extracted from what is paid.
func TestFlatInclusive_DiscountThenExtract(t *testing.T) {
	share := decimal.RequireFromString("0.9") // A$5 off A$50
	a, b := item("34.95", 1), item("15.05", 1)
	a.Amount, b.Amount = a.Amount.Mul(share), b.Amount.Mul(share)
	bd := incl(t, "0.10", TaxRequest{Items: []TaxableItem{a, b}})
	// 31.455/11 = 2.86, 13.545/11 = 1.23
	wantDec(t, "total", bd.TaxTotal, "4.09")
}

func TestFlatInclusive_MixedRates(t *testing.T) {
	reduced := item("21.00", 1)
	reduced.TaxRate = decimal.RequireFromString("0.05")
	bd := incl(t, "0.20", TaxRequest{Items: []TaxableItem{item("60.00", 2), reduced}})
	byRate := map[string]decimal.Decimal{}
	for _, l := range bd.Lines {
		byRate[l.Rate.String()] = l.Amount
	}
	wantDec(t, "20% line", byRate["0.2"], "20.00")
	wantDec(t, "5% line", byRate["0.05"], "1.00")
	wantDec(t, "total", bd.TaxTotal, "21.00")
}

func TestNewCalculator_PricesIncludeTaxOnlyAffectsFlat(t *testing.T) {
	rate := 10.0
	c, err := NewCalculator("flat", &rate, "AU", true, "", "")
	if err != nil {
		t.Fatal(err)
	}
	bd, err := c.Calculate(context.Background(), TaxRequest{Items: []TaxableItem{item("34.95", 1)}})
	if err != nil {
		t.Fatal(err)
	}
	wantDec(t, "AU inclusive", bd.TaxTotal, "3.18")

	c, _ = NewCalculator("flat", &rate, "CA", false, "", "")
	bd, _ = c.Calculate(context.Background(), TaxRequest{Items: []TaxableItem{item("34.95", 1)}})
	if bd.Inclusive {
		t.Error("exclusive calculator marked inclusive")
	}
	wantDec(t, "CA exclusive", bd.TaxTotal, "3.50")

	c, _ = NewCalculator("india_gst", nil, "IN", true, "", "")
	if _, ok := c.(*IndiaGSTCalculator); !ok {
		t.Errorf("india_gst = %T", c)
	}
}

func TestIncludesLabel(t *testing.T) {
	for cc, want := range map[string]string{"AU": "Includes GST", "GB": "Includes VAT", "CA": "Includes tax"} {
		if got := IncludesLabel(cc); got != want {
			t.Errorf("IncludesLabel(%q) = %q, want %q", cc, got, want)
		}
	}
}

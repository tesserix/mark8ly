package tax

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

func TestTaxName(t *testing.T) {
	cases := map[string]string{"AU": "GST", "nz": "GST", " GB ": "VAT", "DE": "VAT", "US": "Tax", "CA": "Tax", "": "Tax"}
	for cc, want := range cases {
		if got := TaxName(cc); got != want {
			t.Errorf("TaxName(%q) = %q, want %q", cc, got, want)
		}
	}
}

// The flat label used to be "Tax 10% 10% on items": the calculator was named
// "Tax 10%" and the line appends the rate again.
func TestFlatLineLabelNamesTheTaxOnce(t *testing.T) {
	rate := 10.0
	calc, err := NewCalculator("flat", &rate, "AU", false, "", "")
	if err != nil {
		t.Fatal(err)
	}
	bd, err := calc.Calculate(context.Background(), TaxRequest{Items: []TaxableItem{{Amount: decimal.NewFromInt(45), Quantity: 3}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(bd.Lines) != 1 || bd.Lines[0].Description != "GST 10% on items" {
		t.Fatalf("lines = %+v, want one line \"GST 10%% on items\"", bd.Lines)
	}
	if !bd.Lines[0].Amount.Equal(decimal.RequireFromString("13.50")) {
		t.Fatalf("amount = %s, want 13.50", bd.Lines[0].Amount)
	}
}

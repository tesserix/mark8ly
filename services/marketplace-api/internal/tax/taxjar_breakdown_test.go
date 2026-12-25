package tax

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"
)

// F193: TaxJar's documented /v2/taxes response (origin-based sourcing
// example, Austin TX, taxable freight). The breakdown's *_tax_collectable
// amounts already include shipping, and special-district tax is its own
// field. The parser read state_amount etc., so every line was empty and
// validateBreakdown rejected the quote.
const taxjarDocsResponse = `{"tax":{"order_total_amount":16.5,"shipping":1.5,"taxable_amount":16.5,
"amount_to_collect":1.36,"rate":0.0825,"has_nexus":true,"freight_taxable":true,"tax_source":"origin",
"breakdown":{"taxable_amount":16.5,"tax_collectable":1.36,"combined_tax_rate":0.0825,
"state_taxable_amount":16.5,"state_tax_rate":0.0625,"state_tax_collectable":1.03,
"county_taxable_amount":0,"county_tax_rate":0,"county_tax_collectable":0,
"city_taxable_amount":16.5,"city_tax_rate":0.01,"city_tax_collectable":0.17,
"special_district_taxable_amount":16.5,"special_tax_rate":0.01,"special_district_tax_collectable":0.17,
"shipping":{"taxable_amount":1.5,"tax_collectable":0.12,"combined_tax_rate":0.0825,
"state_sales_tax_rate":0.0625,"state_amount":0.09,"city_amount":0.02,"special_district_amount":0.02}}}}`

func TestTaxJarCalculate_DocumentedResponseBuildsValidLines(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(taxjarDocsResponse))
	}))
	defer srv.Close()

	calc := NewTaxJarCalculator("k", "test")
	calc.baseURL = srv.URL

	bd, err := NewService().CalculateOrderTax(context.Background(), "US",
		Address{CountryCode: "US", Region: "TX"},
		Address{CountryCode: "US", Region: "TX", City: "Austin", PostalCode: "78701"},
		[]TaxableItem{item("15", 1)}, decimal.RequireFromString("1.5"), "USD", calc)
	if err != nil {
		t.Fatalf("CalculateOrderTax: %v", err)
	}
	if !bd.TaxTotal.Equal(decimal.RequireFromString("1.36")) {
		t.Errorf("total %s, want 1.36", bd.TaxTotal)
	}
	sum := decimal.Zero
	for _, l := range bd.Lines {
		sum = sum.Add(l.Amount)
	}
	if !sum.Equal(decimal.RequireFromString("1.37")) { // state + city + special; shipping is inside them
		t.Errorf("lines sum %s, want 1.37 (lines %+v)", sum, bd.Lines)
	}
}

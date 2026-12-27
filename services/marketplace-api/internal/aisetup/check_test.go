package aisetup

import (
	"testing"

	"github.com/mark8ly/onboard"
)

func TestCheckKeepsRowsToFix(t *testing.T) {
	p := onboard.Plan{
		Categories: []onboard.Category{{Code: "hats", Name: "Hats"}, {Code: "gift", Name: "Gift"}, {Code: "wear", Name: "Wear"}, {Code: "tops", Name: "Tops", Parent: "wear"}},
		Products: []onboard.Product{
			{Code: "beanie", Title: "Beanie", Category: "hats", Status: "active", Variants: []onboard.Variant{{SKU: "B-1", Price: ""}}},
			{Code: "tee", Title: "Tee", Category: "tops", Status: "active", Variants: []onboard.Variant{{SKU: "T-1", Price: "10"}}},
		},
	}
	got := check(p)
	if len(got.Products) != 2 {
		t.Fatalf("a row with a problem must stay so the seller can fix it: %+v", got.Products)
	}
	found := false
	for _, i := range got.Issues {
		found = found || i.Ref == "beanie"
	}
	if !found {
		t.Errorf("want an issue pointing at beanie, got %+v", got.Issues)
	}
	names := []string{}
	for _, c := range got.Categories {
		names = append(names, c.Code)
	}
	if len(names) != 3 || names[0] != "hats" || names[1] != "wear" || names[2] != "tops" {
		t.Errorf("unused categories go, parents of used ones stay: %v", names)
	}
}

func TestLocalJobsRefusedOnLambda(t *testing.T) {
	if err := LocalJobsAllowed(func(string) string { return "" }); err != nil {
		t.Errorf("local process refused: %v", err)
	}
	if err := LocalJobsAllowed(func(k string) string {
		if k == "AWS_LAMBDA_FUNCTION_NAME" {
			return "marketplace-api"
		}
		return ""
	}); err == nil {
		t.Error("LocalJobs allowed on Lambda, where goroutines freeze after the response")
	}
}

func TestCustomerSheetsNotSentToAI(t *testing.T) {
	for _, h := range [][]string{
		{"Name", "Email", "Financial Status", "Billing Name", "Billing Address1", "Lineitem name"}, // Shopify orders export
		{"First Name", "Last Name", "Email", "Phone", "Accepts Email Marketing"},                   // customers export
		{"Order ID", "Customer", "Total"},
	} {
		if !personalSheet(h) {
			t.Errorf("%v sent to AI", h)
		}
	}
	for _, h := range [][]string{
		{"Handle", "Title", "Vendor", "Variant SKU", "Variant Price", "Image Src"},
		{"Product", "Price", "Customer reviews"},
	} {
		if personalSheet(h) {
			t.Errorf("product sheet %v held back", h)
		}
	}
}

func TestHasMoneyDecimalComma(t *testing.T) {
	for _, c := range []struct {
		cell, want string
		ok         bool
	}{
		{"12,50 €", "12.50", true},
		{"1.234,56", "1234.56", true},
		{"$1,234.56", "1234.56", true},
		{"59.00", "59", true},
		{"12,50", "1250", true}, // ambiguous: a thousands comma is still accepted
		{"12,50", "13.50", false},
	} {
		if got := hasMoney([]string{"x", c.cell}, c.want); got != c.ok {
			t.Errorf("hasMoney(%q, %q) = %v, want %v", c.cell, c.want, got, c.ok)
		}
	}
}

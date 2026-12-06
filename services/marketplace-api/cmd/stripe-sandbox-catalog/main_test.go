package main

import (
	"testing"

	"github.com/mark8ly/marketplace-api/internal/billing/pricing"
)

func TestRefusesLiveKeys(t *testing.T) {
	for _, k := range []string{"", "sk_live_x", "rk_live_x", "pk_test_x"} {
		if checkKey(k) == nil {
			t.Fatalf("key %q accepted", k)
		}
	}
	if checkKey("sk_test_x") != nil || checkKey("rk_test_x") != nil {
		t.Fatal("test keys refused")
	}
}

func TestPriceParamsCoverTheCatalog(t *testing.T) {
	all := pricing.AllDescriptors()
	if len(all) != 42 {
		t.Fatalf("catalog has %d descriptors, want 42", len(all))
	}
	for _, d := range all {
		p := priceParams(d, "prod_x")
		if *p.LookupKey != d.LookupKey || *p.Currency != d.Currency {
			t.Fatalf("%s: wrong key or currency", d.LookupKey)
		}
		if got := 1 + len(p.CurrencyOptions); got != len(d.Options) {
			t.Fatalf("%s: %d currencies, want %d", d.LookupKey, got, len(d.Options))
		}
		if *p.UnitAmount <= 0 {
			t.Fatalf("%s: non-positive amount", d.LookupKey)
		}
	}
}

func TestZeroDecimalDividesVNDOnly(t *testing.T) {
	if got := stripeAmount(pricing.Amount{Currency: "vnd", UnitAmountMinor: 32900000}); got != 329000 {
		t.Fatalf("vnd: got %d", got)
	}
	if got := stripeAmount(pricing.Amount{Currency: "idr", UnitAmountMinor: 19900000}); got != 19900000 {
		t.Fatalf("idr: got %d", got)
	}
}

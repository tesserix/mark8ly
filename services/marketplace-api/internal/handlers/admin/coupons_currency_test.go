package admin

import (
	"testing"

	"github.com/mark8ly/marketplace-api/internal/stores"
)

// A fixed-amount coupon sent without a currency (the CLI and assisted setup do
// not know it) takes the store's currency; anything else is left alone.
func TestCouponCurrencyDefaultsToStoreForFixedAmount(t *testing.T) {
	aud := &stores.Store{CurrencyCode: "AUD"}
	usd := "USD"
	empty := ""
	for _, tc := range []struct {
		name  string
		typ   string
		given *string
		store *stores.Store
		want  string
	}{
		{"fixed, none sent", "fixed_amount", nil, aud, "AUD"},
		{"fixed, empty sent", "fixed_amount", &empty, aud, "AUD"},
		{"fixed, sent wins", "fixed_amount", &usd, aud, "USD"},
		{"percentage untouched", "percentage", nil, aud, ""},
		{"no store in context", "fixed_amount", nil, nil, ""},
	} {
		got := couponCurrency(tc.typ, tc.given, tc.store)
		gotS := ""
		if got != nil {
			gotS = *got
		}
		if gotS != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, gotS, tc.want)
		}
	}
}

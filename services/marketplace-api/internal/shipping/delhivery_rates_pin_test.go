package shipping

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Delhivery answers a missing or malformed destination PIN with a ₹0
// charge. Passing that through showed buyers "Free" shipping and let an
// order with no PIN reach the merchant, who then cannot create a label.
func TestDelhivery_GetRates_RejectsMissingOrBadDestinationPIN(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = io.WriteString(w, `[{"total_amount":0}]`)
	}))
	defer srv.Close()
	c := &DelhiveryCarrier{apiKey: "k", mode: "test", baseURL: srv.URL, client: srv.Client()}

	for _, pin := range []string{"", "4000", "040002", "40002A", "4000201"} {
		_, err := c.GetRates(context.Background(), RateRequest{
			FromAddress: Address{PostalCode: "560001", CountryCode: "IN"},
			ToAddress:   Address{PostalCode: pin, CountryCode: "IN"},
			Items:       []ParcelItem{{Quantity: 1, WeightGrams: 500}},
		})
		if err == nil {
			t.Errorf("pin %q: want error, got none", pin)
		}
	}
	if called {
		t.Error("Delhivery must not be called without a valid destination PIN")
	}
}

func TestDelhivery_GetRates_DropsZeroCharge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `[{"total_amount":0}]`)
	}))
	defer srv.Close()
	c := &DelhiveryCarrier{apiKey: "k", mode: "test", baseURL: srv.URL, client: srv.Client()}

	rates, err := c.GetRates(context.Background(), RateRequest{
		FromAddress: Address{PostalCode: "560001", CountryCode: "IN"},
		ToAddress:   Address{PostalCode: "400020", CountryCode: "IN"},
		Items:       []ParcelItem{{Quantity: 1, WeightGrams: 500}},
	})
	if err == nil && len(rates) > 0 {
		t.Fatalf("a ₹0 Delhivery charge must not be offered as a rate, got %+v", rates)
	}
}

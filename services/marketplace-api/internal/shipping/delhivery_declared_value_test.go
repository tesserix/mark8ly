package shipping

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// Delhivery recorded every label at ₹0 because total_amount was never
// sent on forward shipments. It must carry the items' value.
func TestDelhivery_CreateShipment_DeclaresItemValue(t *testing.T) {
	var shipment map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(b))
		var data struct {
			Shipments []map[string]any `json:"shipments"`
		}
		_ = json.Unmarshal([]byte(form.Get("data")), &data)
		if len(data.Shipments) > 0 {
			shipment = data.Shipments[0]
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"upload_wbn":"U","packages":[{"waybill":"W1","status":"Success","serviceable":true,"remarks":[]}]}`)
	}))
	defer srv.Close()

	c := &DelhiveryCarrier{apiKey: "k", mode: "test", baseURL: srv.URL, client: srv.Client()}
	_, err := c.CreateShipment(context.Background(), ShipmentRequest{
		OrderID:     "ORD-1",
		FromAddress: Address{Name: "W", Line1: "1 Rd", City: "Bengaluru", Region: "KA", PostalCode: "560001", CountryCode: "IN", Phone: "9000000000"},
		ToAddress:   Address{Name: "J", Line1: "2 Ln", City: "Mumbai", Region: "MH", PostalCode: "400001", CountryCode: "IN", Phone: "9111111111"},
		Items: []ParcelItem{
			{Title: "Kurta", Quantity: 2, WeightGrams: 300, DeclaredUnitPrice: "899.00"},
			{Title: "Scarf", Quantity: 1, WeightGrams: 100, DeclaredUnitPrice: "250.50"},
		},
		Service: "standard",
	})
	if err != nil {
		t.Fatalf("CreateShipment: %v", err)
	}
	if got := shipment["total_amount"]; got != 2048.5 {
		t.Errorf("total_amount = %v, want 2048.5 (2×899 + 250.50)", got)
	}
}

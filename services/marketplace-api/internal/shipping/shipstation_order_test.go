package shipping

import (
	"encoding/json"
	"github.com/shopspring/decimal"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShipStationOrderExport(t *testing.T) {
	created := 0
	var rows = []any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/shipments", r.URL.Path)
		switch r.Method {
		case http.MethodGet:
			assert.Equal(t, "test-uuid", r.URL.Query().Get("external_shipment_id"))
		case http.MethodPost:
			created++
			var body struct {
				Shipments []map[string]any `json:"shipments"`
			}
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			if !assert.Len(t, body.Shipments, 1) {
				return
			}
			s := body.Shipments[0]
			assert.Equal(t, "M-TEST-1", s["shipment_number"])
			assert.Equal(t, "test-uuid", s["external_shipment_id"])
			assert.Equal(t, true, s["create_sales_order"])
			assert.Len(t, s["items"], 1)
			assert.NotContains(t, s, "carrier_id")
			rows = append(rows, map[string]any{"shipment_id": "se-123", "external_shipment_id": "test-uuid", "shipment_number": "M-TEST-1", "shipment_status": "pending"})
		default:
			t.Error("unexpected method")
		}
		json.NewEncoder(w).Encode(map[string]any{"shipments": rows, "total": len(rows)})
	}))
	defer srv.Close()
	c := newShipStationV2Carrier("test")
	c.baseURL = srv.URL
	in := ShipmentRequest{OrderID: "test-uuid", Items: []ParcelItem{{Title: "Mug", Quantity: 1, WeightGrams: 400}}, CurrencyCode: "AUD"}
	for range 2 {
		s, err := c.ExportOrder(t.Context(), PaidOrder{ShipmentRequest: in, Number: "M-TEST-1", UnitPrices: []decimal.Decimal{decimal.NewFromInt(24)}, AmountPaid: decimal.NewFromInt(35)})
		require.NoError(t, err)
		require.Equal(t, "se-123", s.ID)
	}
	require.Equal(t, 1, created)
	rows = append(rows, rows[0])
	_, err := c.ExportOrder(t.Context(), PaidOrder{ShipmentRequest: in, Number: "M-TEST-1", UnitPrices: []decimal.Decimal{decimal.NewFromInt(24)}, AmountPaid: decimal.NewFromInt(35)})
	require.Error(t, err)
	require.Equal(t, 1, created)
}

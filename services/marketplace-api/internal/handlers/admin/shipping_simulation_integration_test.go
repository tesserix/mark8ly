//go:build integration

package admin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestSimulatedLabelAndTrackingPersistThroughRealHandlers(t *testing.T) {
	for _, tc := range []struct{ provider, country, currency, postal string }{{"shipengine", "AU", "AUD", "3000"}, {"delhivery", "IN", "INR", "110042"}, {"shiprocket", "IN", "INR", "110042"}} {
		t.Run(tc.provider, func(t *testing.T) {
			db := testdb.NewDB(t, perWarehouseTables...)
			storeID, tenantID := seedPerWarehouseStore(t, db)
			require.NoError(t, db.Exec("UPDATE stores SET country_code=?,currency_code=? WHERE id=?", tc.country, tc.currency, storeID).Error)
			wh, err := warehouse.NewRepository().Upsert(t.Context(), db, warehouse.Warehouse{TenantID: tenantID.String(), StoreID: storeID.String(), Name: "Simulation Warehouse", Line1: "1 Example Road", City: "Test City", Region: "Test Region", PostalCode: tc.postal, CountryCode: tc.country, Phone: "+61390000000", Email: "test@example.com"})
			require.NoError(t, err)
			raw := fmt.Sprintf(`[{"provider":%q,"countries":[%q],"mode":"test","simulate":true,"scenario":"delivered"}]`, tc.provider, tc.country)
			catalog, err := shipping.NewManagedCatalog(raw, "/mark8ly/development", true)
			require.NoError(t, err)
			repo := shipping.WithManagedAccounts(shipping.NewRepository(db), db, catalog)
			secrets := carriersecrets.NewSimulationReader(carriersecrets.NewInlineStore(crypto.NewNoopEncryptor()), catalog.SimulationReferences())
			handler := NewShipmentsHandler(db, shipping.NewShippingService(repo), repo, nil, slog.Default()).WithSecretStore(secrets)
			provider := "mark8ly_mock_" + tc.provider
			adapter, err := handler.CarrierForStore(t.Context(), storeID, provider)
			require.NoError(t, err)
			address := shipping.Address{Name: shipping.ManagedWarehouseName(provider, wh.ID, wh.Name), Line1: wh.Line1, City: wh.City, Region: wh.Region, PostalCode: wh.PostalCode, CountryCode: wh.CountryCode, Phone: wh.Phone}
			rates, err := adapter.GetRates(t.Context(), shipping.RateRequest{FromAddress: address, ToAddress: address, Items: []shipping.ParcelItem{{Quantity: 1, WeightGrams: 500}}, CurrencyCode: tc.currency})
			require.NoError(t, err)
			require.NotEmpty(t, rates)
			selection := shipping.EncodeSelection(provider, rates[0].CarrierID, rates[0].Service)
			orderID := seedPerWarehouseOrder(t, db, storeID, tenantID)
			seedPerWarehouseItem(t, db, orderID, "SIMULATION", 1)
			require.NoError(t, db.Exec("UPDATE orders SET currency_code=?,shipping_carrier=?,shipping_service=? WHERE id=?", tc.currency, provider, selection, orderID).Error)
			require.NoError(t, db.Exec("UPDATE order_addresses SET country_code=?,postal_code=?,region=?,phone='+919999999999' WHERE order_id=?", tc.country, tc.postal, "Test Region", orderID).Error)
			invoke := func(method string, body any, shipmentID string, fn gin.HandlerFunc) *httptest.ResponseRecorder {
				data, _ := json.Marshal(body)
				response := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(response)
				c.Params = gin.Params{{Key: "storeId", Value: storeID.String()}, {Key: "id", Value: orderID.String()}, {Key: "shipmentId", Value: shipmentID}}
				c.Set("tenant_id", tenantID.String())
				c.Request = httptest.NewRequest(method, "/", bytes.NewReader(data))
				c.Request.Header.Set("Content-Type", "application/json")
				fn(c)
				return response
			}
			response := invoke(http.MethodPost, CreateShipmentRequest{Provider: provider, Service: selection}, "", handler.Create)
			require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
			var created ShipmentResponse
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &created))
			require.Contains(t, created.TrackingNumber, "M8SIM-")
			require.Equal(t, provider, created.Provider)
			shipmentID, err := uuid.Parse(created.ID)
			require.NoError(t, err)
			_, pdf, contentType, err := handler.fetchLabelBytes(t.Context(), storeID.String(), orderID, shipmentID)
			require.NoError(t, err)
			require.Equal(t, "application/pdf", contentType)
			require.Contains(t, string(pdf), "NOT VALID FOR SHIPPING")
			_, _, _, err = handler.fetchLabelBytes(t.Context(), uuid.NewString(), orderID, shipmentID)
			require.Error(t, err, "cross-store label download must fail")
			for i := 0; i < 2; i++ {
				refresh := invoke(http.MethodPost, nil, created.ID, handler.RefreshTracking)
				require.Equal(t, http.StatusOK, refresh.Code, refresh.Body.String())
				var current ShipmentResponse
				require.NoError(t, json.Unmarshal(refresh.Body.Bytes(), &current))
				require.Equal(t, "delivered", current.Status)
				require.Equal(t, provider, current.Provider)
			}
			var events int64
			require.NoError(t, db.Table("order_events").Where("order_id=? AND kind='shipment_delivered'", orderID).Count(&events).Error)
			require.EqualValues(t, 1, events, "replayed tracking must not duplicate delivery events")
		})
	}
}

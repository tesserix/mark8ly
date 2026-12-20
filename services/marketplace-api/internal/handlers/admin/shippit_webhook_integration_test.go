//go:build integration

package admin

import (
	"context"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShippitWebhookIsolatesRepeatedTrackingNumbers(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&shipping.ShippitCommand{}, &shipping.ShipmentRecord{}))
	var accounts []shipping.CarrierConfig
	var commands []shipping.ShippitCommand
	tenant := uuid.New()
	for i := 0; i < 3; i++ {
		if i == 2 {
			tenant = uuid.New()
		}
		cfg := shipping.CarrierConfig{ID: uuid.New(), TenantID: tenant, StoreID: uuid.New()}
		cmd := shipping.ShippitCommand{ID: uuid.New(), TenantID: tenant, StoreID: cfg.StoreID, OrderID: uuid.New(), ConfigID: cfg.ID, State: "booked", TrackingNumber: "PPrepeated"}
		rec := shipping.ShipmentRecord{ID: uuid.New(), TenantID: tenant, StoreID: cfg.StoreID, OrderID: cmd.OrderID, TrackingNumber: cmd.TrackingNumber, Carrier: "shippit", Status: "in_transit", ShipFrom: datatypes.JSON(`{}`), ShipTo: datatypes.JSON(`{}`)}
		require.NoError(t, db.Create(&cmd).Error)
		require.NoError(t, db.Create(&rec).Error)
		accounts = append(accounts, cfg)
		commands = append(commands, cmd)
	}
	for i, cfg := range accounts {
		for j, cmd := range commands {
			rec, err := shippitWebhookShipment(db, cfg, cmd.ID, cmd.TrackingNumber)
			if i != j {
				require.Error(t, err)
				continue
			}
			require.NoError(t, err)
			require.Equal(t, cmd.OrderID, rec.OrderID)
			require.Empty(t, rec.ShipTo)
		}
	}
	_, err := shippitWebhookShipment(db, accounts[0], commands[0].ID, "PPother")
	require.Error(t, err)
	rec, err := shippitWebhookShipment(db, accounts[0], commands[0].ID, commands[0].TrackingNumber)
	require.NoError(t, err)
	require.NoError(t, db.Model(&shipping.ShipmentRecord{}).Where("id=?", rec.ID).Update("status", "delivered").Error)
	h := &ShipmentsHandler{db: db}
	changed, err := h.AdvanceShipmentFromTracking(t.Context(), &rec, &shipping.Tracking{Status: "out_for_delivery"})
	require.NoError(t, err)
	require.False(t, changed)
}

type shippitHookSecrets struct{ carriersecrets.Store }

func (shippitHookSecrets) Get(context.Context, string) (string, error) { return "synthetic", nil }

func TestShippitWebhookRegistrationAndAuthenticatedRefresh(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&shipping.CarrierConfig{}, &shipping.ShippitCommand{}, &shipping.ShipmentRecord{}))
	wh := uuid.New()
	cfg := shipping.CarrierConfig{ID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New(), WarehouseID: &wh, Enabled: true, Mode: "test", Provider: "shippit"}
	cfg.APIKey = "ssm:///mark8ly/development/tenants/" + cfg.TenantID.String() + "/shipping/" + cfg.StoreID.String() + "/" + wh.String() + "/shippit/test/" + cfg.ID.String() + "/api-key"
	cmd := shipping.ShippitCommand{ID: uuid.New(), TenantID: cfg.TenantID, StoreID: cfg.StoreID, ConfigID: cfg.ID, TrackingNumber: "PPtest", State: "booked", OrderID: uuid.New()}
	rec := shipping.ShipmentRecord{ID: uuid.New(), TenantID: cfg.TenantID, StoreID: cfg.StoreID, OrderID: cmd.OrderID, Carrier: "shippit", TrackingNumber: "PPtest", Status: "in_transit", ShipFrom: datatypes.JSON(`{}`), ShipTo: datatypes.JSON(`{}`)}
	require.NoError(t, db.Create(&cfg).Error)
	require.NoError(t, db.Create(&cmd).Error)
	require.NoError(t, db.Create(&rec).Error)
	var proof string
	queries := 0
	h := &ShippingSettingsHandler{db: db, shippitStoreID: cfg.StoreID.String(), shippitConnector: &shippitConnectorFixture{}, secretStore: shippitHookSecrets{}}
	h.shippitTransport = shippitFixtureTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "app.staging.shippit.com", r.URL.Host)
		code := 200
		var body string
		switch r.Method + " " + r.URL.Path {
		case "GET /api/3/merchants/webhooks":
			body = `{"webhooks":[]}`
		case "POST /api/3/merchants/webhooks":
			var hook map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&hook))
			proof = hook["headers"].([]any)[0].(map[string]any)["value"].(string)
			require.Equal(t, "https://admin.dev.mark8ly.com/webhooks/shippit/"+cfg.ID.String(), hook["webhook_url"])
			hook["publishable_id"] = "twhs_example"
			b, err := json.Marshal(map[string]any{"webhook": hook})
			require.NoError(t, err)
			body = string(b)
			code = 201
		case "GET /api/3/orders/PPtest":
			queries++
			body = `{"response":{"tracking_number":"PPtest","status":"in_transit"}}`
		case "GET /api/3/orders/PPtest/tracking":
			body = `{"response":{"success":true,"tracking_number":"PPtest","track":[]}}`
		default:
			t.Fatalf("unexpected route %s", r.URL.Path)
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	out := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(out)
	c.Set("store", &stores.Store{ID: cfg.StoreID.String(), TenantID: cfg.TenantID.String(), CountryCode: "AU"})
	c.Request = httptest.NewRequest("POST", "/", nil)
	h.EnableShippitWebhook(c)
	require.Equal(t, 200, out.Code)
	require.Len(t, proof, 43)
	require.NotContains(t, out.Body.String(), proof)
	send := func(token, ref string) int {
		out := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(out)
		c.Params = gin.Params{{Key: "connection", Value: cfg.ID.String()}}
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(`{"tracking_number":"PPtest","current_state":"completed","retailer_reference":"`+ref+`"}`))
		c.Request.Header.Set(shipping.ShippitHookHeader, token)
		h.ShippitWebhook(&ShipmentsHandler{db: db})(c)
		return c.Writer.Status()
	}
	require.Equal(t, 401, send(strings.Repeat("X", 43), cmd.ID.String()))
	require.Equal(t, 200, send(proof, uuid.NewString()))
	require.Zero(t, queries)
	require.Equal(t, 200, send(proof, cmd.ID.String()))
	require.Equal(t, 200, send(proof, cmd.ID.String()))
	require.Equal(t, 2, queries)
	var after shipping.ShipmentRecord
	require.NoError(t, db.First(&after, rec.ID).Error)
	require.Equal(t, "in_transit", after.Status)
}

func TestShippitPickupTimelineIsAtomicAndDeduplicated(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&shipping.ShipmentRecord{}, &order.OrderEvent{}))
	rec := shipping.ShipmentRecord{ID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New(), OrderID: uuid.New(), Carrier: "shippit", TrackingNumber: "PPtest", Status: "pending", ShipFrom: datatypes.JSON(`{}`), ShipTo: datatypes.JSON(`{}`)}
	require.NoError(t, db.Create(&rec).Error)
	stale := rec
	h := &ShipmentsHandler{db: db}
	tracking := &shipping.Tracking{Status: "ready_for_pickup", Events: []shipping.TrackingEvent{{Description: "untrusted carrier text"}}}
	require.NoError(t, db.Exec("ALTER TABLE order_events ADD CONSTRAINT simulate_failure CHECK (false)").Error)
	changed, err := h.AdvanceShipmentFromTracking(t.Context(), &rec, tracking)
	require.Error(t, err)
	require.False(t, changed)
	require.Equal(t, "pending", rec.Status)
	require.NoError(t, db.Exec("ALTER TABLE order_events DROP CONSTRAINT simulate_failure").Error)
	changed, err = h.AdvanceShipmentFromTracking(t.Context(), &rec, tracking)
	require.NoError(t, err)
	require.True(t, changed)
	changed, err = h.AdvanceShipmentFromTracking(t.Context(), &stale, tracking)
	require.NoError(t, err)
	require.False(t, changed)
	var events []order.OrderEvent
	require.NoError(t, db.Where("order_id=?", rec.OrderID).Find(&events).Error)
	require.Len(t, events, 1)
	require.Equal(t, "shipment_ready_for_pickup", events[0].Kind)
	require.Contains(t, string(events[0].Payload), "Ready for courier pickup")
	require.NotContains(t, string(events[0].Payload), "untrusted")
}

//go:build integration

package admin

import (
	"context"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/shippingconnect"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type shippitConnectorFixture struct{ calls int }

func (f *shippitConnectorFixture) Connect(context.Context, shippingconnect.Input) shippingconnect.Output {
	f.calls++
	return shippingconnect.Output{Status: "verified"}
}
func TestShippitConnectDeniesForeignWarehouseAndClassifiesDatabaseOutage(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&warehouse.Warehouse{}))
	wh := warehouse.Warehouse{ID: uuid.NewString(), StoreID: uuid.NewString(), TenantID: uuid.NewString(), Name: "Synthetic pickup", CountryCode: "AU"}
	require.NoError(t, db.Create(&wh).Error)
	broker := &shippitConnectorFixture{}
	h := (&ShippingSettingsHandler{db: db}).WithShippitConnector(broker, wh.StoreID)
	invoke := func(tenant string) *httptest.ResponseRecorder {
		out := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(out)
		c.Set("store", &stores.Store{ID: wh.StoreID, TenantID: tenant, CountryCode: "AU"})
		c.Set("user_id", uuid.NewString())
		c.Request = httptest.NewRequest(http.MethodPost, "/settings/shipping/shippit/connect", strings.NewReader(`{"api_key":"synthetic-private-key","warehouse_id":"`+wh.ID+`"}`))
		c.Request.Header.Set("Content-Type", "application/json")
		h.ConnectShippit(c)
		return out
	}
	h.WithShippitConnector(broker, uuid.NewString())
	require.Equal(t, 503, invoke(wh.TenantID).Code)
	require.Zero(t, broker.calls)
	h.WithShippitConnector(broker, wh.StoreID)
	out := invoke(uuid.NewString())
	require.Equal(t, 400, out.Code)
	require.Zero(t, broker.calls)
	require.NotContains(t, out.Body.String(), "synthetic-private-key")
	require.NoError(t, db.Exec(`ALTER TABLE warehouses RENAME COLUMN archived_at TO unavailable_archived_at`).Error)
	out = invoke(wh.TenantID)
	require.Equal(t, 503, out.Code)
	require.Zero(t, broker.calls)
	require.NotContains(t, out.Body.String(), "unavailable_archived_at")
	require.NotContains(t, out.Body.String(), "synthetic-private-key")
}

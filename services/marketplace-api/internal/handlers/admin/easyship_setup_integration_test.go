//go:build integration

package admin

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"io"

	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/require"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEasyshipOwnerCheckAndSave(t *testing.T) {
	db := testdb.NewDB(t, append([]string{"merchant_push_outbox", "notifications"}, perWarehouseTables...)...)
	storeID, tenantID := seedPerWarehouseStore(t, db)
	store := &stores.Store{ID: storeID.String(), TenantID: tenantID.String(), CountryCode: "AU", CurrencyCode: "AUD"}
	require.NoError(t, db.Exec("UPDATE stores SET country_code='AU' WHERE id=?", storeID).Error)
	wh, err := warehouse.NewRepository().Upsert(t.Context(), db, warehouse.Warehouse{TenantID: store.TenantID, StoreID: store.ID, Name: "Warehouse", Line1: "1 Road", City: "Sydney", Region: "NSW", PostalCode: "2000", CountryCode: "AU", Email: "warehouse@example.com", Phone: "+61212345678"})
	require.NoError(t, err)
	broker := &stationBroker{}
	handler := NewShippingSettingsHandler(db, country.NewRepository(db), crypto.NewNoopEncryptor(), slog.Default()).WithStationConnector(broker, carriersecrets.Development)
	handler.easyshipTransport = shippitFixtureTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "public-api-sandbox.easyship.com", r.URL.Host)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"rates":[]}`))}, nil
	})
	router := gin.New()
	fga := authz.NewFakeClient()
	router.Use(func(c *gin.Context) { c.Set("store", store) })
	RegisterAdmin(router.Group("/api/v1"), Deps{ShippingSettingsHandler: handler, AuthzMiddleware: authz.NewMiddleware(fga, nil)})
	active := true
	call := func(role authz.Role, method, path, id string) int {
		user := uuid.NewString()
		fga.Grant(user, role, store.TenantID)
		req := httptest.NewRequest(method, "/api/v1/admin/stores/"+store.ID+"/settings/shipping/"+path, strings.NewReader(fmt.Sprintf(`{"api_key":"sand_synthetic","mode":"test","warehouse_id":%q,"publish_warehouse":false,"is_active":%t}`, id, active)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-Id", user)
		req.Header.Set("X-Tenant-Id", store.TenantID)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		require.NotContains(t, resp.Body.String(), "sand_synthetic")
		require.NotContains(t, resp.Body.String(), "ssm://")
		return resp.Code
	}
	require.Equal(t, 404, call(authz.RoleAdmin, http.MethodPut, "easyship", wh.ID))
	require.Equal(t, 400, call(authz.RoleOwner, http.MethodPut, "easyship", uuid.NewString()))
	require.Zero(t, broker.calls)
	require.Equal(t, 200, call(authz.RoleOwner, http.MethodPut, "easyship", wh.ID))
	require.Equal(t, 1, broker.calls)
	var row ShippingCarrierConfigRow
	require.NoError(t, db.Where("store_id=? AND provider='easyship'", storeID).First(&row).Error)
	require.True(t, row.IsActive)
	require.True(t, carriersecrets.EasyshipReferenceMatches(row.APIKeyEncrypted, store.TenantID, store.ID))
}

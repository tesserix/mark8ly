//go:build integration

package admin

import (
	"context"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/internal/push"
	"github.com/mark8ly/marketplace-api/internal/shippingconnect"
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

type stationBroker struct{ calls int }

func (b *stationBroker) Connect(ctx context.Context, in shippingconnect.Input) shippingconnect.Output {
	b.calls++
	return shippingconnect.Output{Status: "ready"}
}
func TestStationAdminCheckAndSave(t *testing.T) {
	db := testdb.NewDB(t, append([]string{"merchant_push_outbox", "notifications"}, perWarehouseTables...)...)
	storeID, tenantID := seedPerWarehouseStore(t, db)
	store := &stores.Store{ID: storeID.String(), TenantID: tenantID.String(), CountryCode: "AU"}
	require.NoError(t, db.Exec("UPDATE stores SET country_code='AU' WHERE id=?", storeID).Error)
	wh, err := warehouse.NewRepository().Upsert(t.Context(), db, warehouse.Warehouse{TenantID: store.TenantID, StoreID: store.ID, Name: "Warehouse", Line1: "1 Road", City: "Sydney", Region: "NSW", PostalCode: "2000", CountryCode: "AU", Phone: "+61212345678"})
	require.NoError(t, err)
	broker := &stationBroker{}
	account := &stationFixture{count: 1}
	handler := NewShippingSettingsHandler(db, country.NewRepository(db), crypto.NewNoopEncryptor(), slog.Default()).WithStationConnector(broker, carriersecrets.Development).WithSetupNotifications(notification.NewService(notification.ServiceConfig{DB: db, Repo: notification.NewRepository(), Pusher: push.NewOutboxPublisher(db, nil)}))
	handler.stationSetup = account
	router := gin.New()
	fga := authz.NewFakeClient()
	router.Use(func(c *gin.Context) { c.Set("store", store) })
	RegisterAdmin(router.Group("/api/v1"), Deps{ShippingSettingsHandler: handler, AuthzMiddleware: authz.NewMiddleware(fga, nil)})
	active := false
	call := func(role authz.Role, method, path, id string) int {
		user := uuid.NewString()
		fga.Grant(user, role, store.TenantID)
		req := httptest.NewRequest(method, "/api/v1/admin/stores/"+store.ID+"/settings/shipping/"+path, strings.NewReader(fmt.Sprintf(`{"api_key":"TEST_synthetic","mode":"test","warehouse_id":%q,"publish_warehouse":true,"is_active":%t}`, id, active)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-Id", user)
		req.Header.Set("X-Tenant-Id", store.TenantID)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		require.NotContains(t, resp.Body.String(), "TEST_synthetic")
		require.NotContains(t, resp.Body.String(), "ssm://")
		return resp.Code
	}
	require.Equal(t, 404, call(authz.RoleStaff, http.MethodPost, "shipstation/check", wh.ID))
	require.Equal(t, 400, call(authz.RoleOwner, http.MethodPost, "shipstation/check", uuid.NewString()))
	require.Equal(t, 200, call(authz.RoleOwner, http.MethodPost, "shipstation/check", wh.ID))
	require.False(t, account.published)
	require.Zero(t, broker.calls)
	var count int64
	require.NoError(t, db.Model(&ShippingCarrierConfigRow{}).Where("store_id=? AND provider='shipengine'", storeID).Count(&count).Error)
	require.Zero(t, count)
	require.Equal(t, 200, call(authz.RoleOwner, http.MethodPut, "shipengine", wh.ID))
	require.True(t, account.published)
	require.Equal(t, 1, broker.calls)
	var row ShippingCarrierConfigRow
	require.NoError(t, db.Where("store_id=? AND provider='shipengine'", storeID).First(&row).Error)
	count = 0
	require.NoError(t, db.Raw("SELECT count(*) FROM merchant_push_outbox p JOIN notifications n ON n.id=p.id AND n.store_id=p.store_id WHERE p.store_id=? AND p.body LIKE '%paused%'", store.ID).Scan(&count).Error)
	require.EqualValues(t, 1, count)
	require.False(t, row.IsActive)
	require.True(t, strings.HasPrefix(row.APIKeyEncrypted, "ssm:///mark8ly/development/tenants/"+store.TenantID+"/shipping/"+store.ID+"/shipstation/"))
}

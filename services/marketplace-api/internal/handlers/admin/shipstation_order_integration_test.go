//go:build integration

package admin

import (
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestExportStationOrderGuards(t *testing.T) {
	db := testdb.NewDB(t, perWarehouseTables...)
	store, tenant := seedPerWarehouseStore(t, db)
	id := seedPerWarehouseOrder(t, db, store, tenant)
	seedPerWarehouseItem(t, db, id, "MUG", 1)
	h := NewShipmentsHandler(db, nil, shipping.NewRepository(db), nil, slog.Default())
	invoke := func(storeID uuid.UUID) int {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "storeId", Value: storeID.String()}, {Key: "id", Value: id.String()}}
		c.Set("tenant_id", tenant.String())
		c.Request = httptest.NewRequest("POST", "/", nil)
		h.ExportStationOrder(c)
		return w.Code
	}
	require.Equal(t, 404, invoke(uuid.New()))
	require.NoError(t, db.Exec("UPDATE orders SET payment_status='pending',shipping_carrier='own' WHERE id=?", id).Error)
	require.Equal(t, 409, invoke(store))
	require.NoError(t, db.Exec("UPDATE orders SET payment_status='paid',shipping_carrier='mark8ly_mock_shipengine' WHERE id=?", id).Error)
	require.Equal(t, 409, invoke(store))
	require.NoError(t, db.Exec("UPDATE orders SET payment_status='paid',shipping_carrier='own',fulfillment_status='unfulfilled',status='confirmed' WHERE id=?", id).Error)
	require.Equal(t, 422, invoke(store))
}

func TestEasyshipOrderRequiresEnabledStoreConnection(t *testing.T) {
	db := testdb.NewDB(t, perWarehouseTables...)
	store, tenant := seedPerWarehouseStore(t, db)
	id := seedPerWarehouseOrder(t, db, store, tenant)
	h := NewShipmentsHandler(db, nil, shipping.NewRepository(db), nil, slog.Default())
	require.NoError(t, db.Exec("UPDATE orders SET payment_status='paid',shipping_carrier='easyship',fulfillment_status='unfulfilled',status='confirmed' WHERE id=?", id).Error)
	require.NoError(t, db.Exec("INSERT INTO shipping_carrier_configs(id,tenant_id,store_id,provider,api_key_encrypted,mode,is_active) VALUES (?,?,?,'easyship','fixture','test',false)", uuid.NewString(), tenant, store).Error)
	for _, method := range []string{"GET", "POST"} {
		invoke := func(s uuid.UUID) int {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Params = gin.Params{{Key: "storeId", Value: s.String()}, {Key: "id", Value: id.String()}}
			c.Set("tenant_id", tenant.String())
			c.Request = httptest.NewRequest(method, "/", nil)
			if method == "GET" {
				h.LookupEasyshipOrder(c)
			} else {
				h.ExportEasyshipOrder(c)
			}
			return w.Code
		}
		require.Equal(t, 404, invoke(uuid.New()))
		require.Equal(t, 409, invoke(store))
	}
}

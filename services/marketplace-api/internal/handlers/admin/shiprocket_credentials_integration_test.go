//go:build integration

package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestShiprocketCredentialsAreBoundToStore(t *testing.T) {
	db := testdb.NewTx(t)
	sid, tid := seedPerWarehouseStore(t, db)
	origin, err := warehouse.NewRepository().Upsert(t.Context(), db, warehouse.Warehouse{TenantID: tid.String(), StoreID: sid.String(), Name: "Origin", Line1: "1 Example", City: "Delhi", PostalCode: "110001", CountryCode: "IN", Phone: "9999999999"})
	require.NoError(t, err)
	key := make([]byte, 32)
	rand.Read(key)
	enc, err := crypto.NewAESEncryptor(key)
	require.NoError(t, err)
	h := NewShippingSettingsHandler(db, nil, enc, nil)
	store := &stores.Store{ID: sid.String(), TenantID: tid.String(), CountryCode: "IN", CurrencyCode: "INR"}
	email := "api@example.invalid"
	pwd := uuid.NewString()
	calls := 0
	h.verifyShiprocket = func(_ context.Context, user, secret string, _ shipping.Address) error {
		calls++
		if user != email || secret != pwd {
			return errors.New("invalid")
		}
		return nil
	}
	invoke := func(tenant, wh, password string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("store", store)
		c.Set("tenant_id", tenant)
		c.Set("user_id", uuid.NewString())
		c.Params = gin.Params{{Key: "storeId", Value: sid.String()}}
		body := map[string]string{"warehouse_id": wh}
		if password != "" {
			body["email"] = email
			body["password"] = password
		}
		data, _ := json.Marshal(body)
		c.Request = httptest.NewRequest("POST", "/", bytes.NewReader(data))
		c.Request.Header.Set("Content-Type", "application/json")
		h.ConnectShiprocket(c)
		require.NotContains(t, w.Body.String(), pwd)
		require.NotContains(t, w.Body.String(), email)
		return w
	}
	require.Equal(t, 404, invoke(store.TenantID, origin.ID, pwd).Code)
	h.managed, err = shipping.NewManagedCatalog(`[{"provider":"shiprocket","mode":"test","simulate":true,"countries":["IN"]}]`, "/mark8ly/development", true)
	require.NoError(t, err)
	require.Equal(t, 403, invoke(uuid.NewString(), origin.ID, pwd).Code)
	require.Equal(t, 400, invoke(store.TenantID, uuid.NewString(), pwd).Code)
	store.CountryCode = "AU"
	require.Equal(t, 404, invoke(store.TenantID, origin.ID, pwd).Code)
	store.CountryCode = "IN"
	require.Zero(t, calls)
	require.Equal(t, 200, invoke(store.TenantID, origin.ID, pwd).Code)
	get := func() ShippingCarrierConfigRow {
		var row ShippingCarrierConfigRow
		require.NoError(t, db.Where("tenant_id=? AND store_id=? AND provider='shiprocket'", tid, sid).First(&row).Error)
		return row
	}
	row := get()
	require.False(t, row.IsActive)
	require.NotContains(t, row.APIKeyEncrypted, email)
	require.NotContains(t, row.SecretKeyEncrypted, pwd)
	require.Equal(t, 200, invoke(store.TenantID, origin.ID, "").Code)
	require.Equal(t, 422, invoke(store.TenantID, origin.ID, uuid.NewString()).Code)
	require.Equal(t, row.SecretKeyEncrypted, get().SecretKeyEncrypted)
	pwd = uuid.NewString()
	require.Equal(t, 200, invoke(store.TenantID, origin.ID, pwd).Code)
	require.NotEqual(t, row.SecretKeyEncrypted, get().SecretKeyEncrypted)
	require.NoError(t, db.Exec("UPDATE shipping_carrier_configs SET secret_key_encrypted=api_key_encrypted WHERE id=?", row.ID).Error)
	before := calls
	require.Equal(t, 409, invoke(store.TenantID, origin.ID, "").Code)
	require.Equal(t, before, calls)
}

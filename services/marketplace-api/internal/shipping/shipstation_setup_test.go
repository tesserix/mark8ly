package shipping

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShipStationSetup(t *testing.T) {
	origin := Address{Name: "Store Contact", Line1: "1 Main Street", City: "Sydney", Region: "NSW", PostalCode: "2000", Phone: "+61212345678", CountryCode: "AU"}
	warehouses := []map[string]any{}
	creates := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v2/carriers":
			json.NewEncoder(w).Encode(map[string]any{"carriers": []any{}})
		case "GET /v2/warehouses":
			json.NewEncoder(w).Encode(map[string]any{"warehouses": warehouses})
		case "POST /v2/warehouses":
			creates++
			var data map[string]any
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&data))
			assert.Equal(t, "Sydney Warehouse", data["name"])
			assert.Equal(t, data["origin_address"], data["return_address"])
			data["warehouse_id"] = "se-123"
			warehouses = append(warehouses, data)
			json.NewEncoder(w).Encode(data)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := newShipStationV2Carrier("TEST_fixture")
	c.baseURL = server.URL
	info, err := c.Setup(t.Context(), "Sydney Warehouse", origin, SetupOptions{})
	require.NoError(t, err)
	require.Zero(t, info.Carriers)
	require.Equal(t, "missing", info.Warehouse)
	require.Zero(t, creates)
	_, err = c.Setup(t.Context(), "Sydney Warehouse", origin, SetupOptions{PublishWarehouse: true, RequireCarrier: true})
	require.NoError(t, err)
	require.Zero(t, creates)
	info, err = c.Setup(t.Context(), "Sydney Warehouse", origin, SetupOptions{PublishWarehouse: true})
	require.NoError(t, err)
	require.Equal(t, "created", info.Warehouse)
	info, err = c.Setup(t.Context(), "Sydney Warehouse", origin, SetupOptions{PublishWarehouse: true})
	require.NoError(t, err)
	require.Equal(t, "matched", info.Warehouse)
	origin.Line1 = "2 Main Street"
	_, err = c.Setup(t.Context(), "Sydney Warehouse", origin, SetupOptions{PublishWarehouse: true})
	require.ErrorIs(t, err, ErrShipStationWarehouseConflict)
	require.Equal(t, 1, creates)
}

func TestStationPlanRestriction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		json.NewEncoder(w).Encode(map[string]any{"errors": []any{map[string]string{"message": "You must upgrade your billing plan or add required features to access this endpoint."}}})
	}))
	defer server.Close()
	c := newShipStationV2Carrier("test")
	c.baseURL = server.URL
	_, err := c.doJSON(t.Context(), "POST", "/v2/warehouses", nil)
	require.ErrorContains(t, err, "billing plan")
	require.NotErrorIs(t, err, ErrCarrierAuthentication)
}

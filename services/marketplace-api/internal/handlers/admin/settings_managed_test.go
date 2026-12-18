package admin

import (
	"context"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMerchantCannotMutateManagedShipping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			handler := &ShippingSettingsHandler{}
			router := gin.New()
			storeID, tenantID := uuid.NewString(), uuid.NewString()
			router.Use(func(c *gin.Context) {
				c.Set("tenant_id", tenantID)
				c.Set("store", &stores.Store{ID: storeID, TenantID: tenantID, CountryCode: "AU"})
			})
			if method == http.MethodPut {
				router.PUT("/:storeId/:provider", handler.Upsert)
			} else {
				router.DELETE("/:storeId/:provider", handler.Delete)
			}
			response := httptest.NewRecorder()
			request := httptest.NewRequest(method, "/"+storeID+"/mark8ly_shipengine", strings.NewReader(`{"api_key":"synthetic-attempt","is_active":false}`))
			request.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(response, request)
			require.Equal(t, http.StatusForbidden, response.Code)
			require.Contains(t, response.Body.String(), "managed_shipping_read_only")
		})
	}
}

type connectionListRepo struct {
	shipping.Repository
	configs []shipping.CarrierConfig
}

func (r connectionListRepo) ListCarrierConfigs(context.Context, string) ([]shipping.CarrierConfig, error) {
	return r.configs, nil
}

func TestFulfilmentConnectionsNeverExposeCredentials(t *testing.T) {
	wh := uuid.New()
	repo := connectionListRepo{configs: []shipping.CarrierConfig{
		{Provider: "mark8ly_shipengine", Mode: "test", APIKey: "TEST_private-platform-value", SecretKey: "private-webhook-value", WarehouseID: &wh, Enabled: true},
		{Provider: "shipengine", Mode: "test", APIKey: "TEST_private-merchant-value", WarehouseID: &wh, Enabled: true},
		{Provider: "delhivery", Mode: "test", APIKey: "private-india-value", WarehouseID: &wh, Enabled: true},
	}}
	handler := &ShipmentsHandler{repo: repo}
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Set("store", &stores.Store{ID: uuid.NewString(), CountryCode: "AU"})
	c.Request = httptest.NewRequest(http.MethodGet, "/shipping-connections", nil)
	handler.ShippingConnections(c)
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), "mark8ly_shipengine")
	require.Contains(t, response.Body.String(), "\"shipengine\"")
	require.NotContains(t, response.Body.String(), "delhivery")
	require.NotContains(t, response.Body.String(), "private-")
	require.NotContains(t, response.Body.String(), "api_key")
}

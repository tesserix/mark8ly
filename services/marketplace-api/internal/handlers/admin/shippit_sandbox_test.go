package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/stretchr/testify/require"
)

func TestShippitSandboxRequiresExactTenantStoreAndWarehouseConfiguration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tenant, store, wh := uuid.NewString(), uuid.NewString(), uuid.NewString()
	raw, _ := json.Marshal([]string{shipping.ShippitSandboxParameter(tenant, store, wh)})
	catalog, err := shipping.NewShippitSandboxCatalog(string(raw))
	require.NoError(t, err)
	for _, tc := range []struct{ tenant, store, warehouse string }{
		{uuid.NewString(), store, wh}, {tenant, uuid.NewString(), wh}, {tenant, store, uuid.NewString()},
	} {
		h := (&ShippingSettingsHandler{}).WithShippitSandbox(catalog)
		out := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(out)
		c.Set("store", &stores.Store{TenantID: tc.tenant, ID: tc.store, CountryCode: "AU"})
		c.Request = httptest.NewRequest(http.MethodPost, "/settings/shipping/shippit/verify", strings.NewReader(`{"warehouse_id":"`+tc.warehouse+`","ship_to":{"line1":"2 Example Street","city":"Darwin","region":"NT","postal_code":"0800","country_code":"AU"},"items":[{"quantity":1,"weight_grams":500}]}`))
		c.Request.Header.Set("Content-Type", "application/json")
		h.VerifyShippitSandbox(c)
		require.Equal(t, http.StatusServiceUnavailable, out.Code)
		require.Contains(t, out.Body.String(), "shippit_sandbox_not_configured")
		require.NotContains(t, out.Body.String(), "ssm://")
	}
}

func TestShippitSandboxRouteRequiresAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, role := range []authz.Role{authz.RoleOwner, authz.RoleAdmin, authz.RoleStaff, authz.RoleViewer} {
		t.Run(string(role), func(t *testing.T) {
			user, tenant, store := uuid.NewString(), uuid.NewString(), uuid.NewString()
			fga := authz.NewFakeClient()
			fga.Grant(user, role, tenant)
			r := gin.New()
			r.Use(func(c *gin.Context) { c.Set("store", &stores.Store{ID: store, TenantID: tenant, CountryCode: "AU"}) })
			RegisterAdmin(r.Group("/api/v1"), Deps{ShippingSettingsHandler: &ShippingSettingsHandler{}, AuthzMiddleware: authz.NewMiddleware(fga, nil)})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/stores/"+store+"/settings/shipping/shippit/verify", strings.NewReader(`{"warehouse_id":"`+uuid.NewString()+`","ship_to":{"line1":"2 Example Street","city":"Darwin","region":"NT","postal_code":"0800","country_code":"AU"},"items":[{"quantity":1,"weight_grams":500}]}`))
			req.Header.Set("X-User-Id", user)
			req.Header.Set("X-Tenant-Id", tenant)
			req.Header.Set("Content-Type", "application/json")
			out := httptest.NewRecorder()
			r.ServeHTTP(out, req)
			if role == authz.RoleOwner || role == authz.RoleAdmin {
				require.Equal(t, http.StatusServiceUnavailable, out.Code, out.Body.String())
			} else {
				require.Equal(t, http.StatusNotFound, out.Code, out.Body.String())
			}
		})
	}
}

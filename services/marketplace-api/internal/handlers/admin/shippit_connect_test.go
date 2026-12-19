package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShippitConnectionRequiresAdminAndNeverEchoesCredential(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, action := range []string{"connect", "webhook"} {
		for _, role := range []authz.Role{authz.RoleOwner, authz.RoleAdmin, authz.RoleStaff, authz.RoleViewer} {
			t.Run(action+"/"+string(role), func(t *testing.T) {
				user, tenant, store := uuid.NewString(), uuid.NewString(), uuid.NewString()
				fga := authz.NewFakeClient()
				fga.Grant(user, role, tenant)
				router := gin.New()
				router.Use(func(c *gin.Context) { c.Set("store", &stores.Store{ID: store, TenantID: tenant, CountryCode: "AU"}) })
				RegisterAdmin(router.Group("/api/v1"), Deps{ShippingSettingsHandler: &ShippingSettingsHandler{}, AuthzMiddleware: authz.NewMiddleware(fga, nil)})
				req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/stores/"+store+"/settings/shipping/shippit/"+action, strings.NewReader(`{"api_key":"synthetic-private-key"}`))
				req.Header.Set("X-User-Id", user)
				req.Header.Set("X-Tenant-Id", tenant)
				req.Header.Set("Content-Type", "application/json")
				out := httptest.NewRecorder()
				router.ServeHTTP(out, req)
				if role == authz.RoleOwner || role == authz.RoleAdmin {
					if action == "connect" {
						require.Equal(t, 503, out.Code)
					} else {
						require.Equal(t, 404, out.Code)
					}
				} else {
					require.Equal(t, 404, out.Code)
				}
				require.NotContains(t, out.Body.String(), "synthetic-private-key")
			})
		}
	}
}

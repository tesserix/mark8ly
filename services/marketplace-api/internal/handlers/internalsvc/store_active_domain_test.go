//go:build integration

package internalsvc_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/handlers/internalsvc"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestStoreActiveDomainSwitchesCanonicalHostOnlyAfterTLSReady(t *testing.T) {
	db := testdb.NewDB(t, "custom_domains", "stores")
	s := seedStoreFixture(t, db, "domain-ready-fixture")
	id := uuid.New()
	require.NoError(t, db.Exec(`INSERT INTO custom_domains (id,tenant_id,store_id,domain,dns_method,status,ssl_status) VALUES (?,?,?,'shop.example.test','cloudflare','active','pending')`, id, s.tenantID, s.storeID).Error)
	r := gin.New()
	internalsvc.NewStoreActiveDomainHandler(db).Register(r.Group("/internal"), "")
	lookup := func() internalsvc.StoreActiveDomainResponse {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/internal/store-active-domain/"+s.slug, nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var out internalsvc.StoreActiveDomainResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out
	}
	require.Empty(t, lookup().CustomDomain, "pending TLS must keep the platform storefront usable")
	require.NoError(t, db.Exec(`UPDATE custom_domains SET ssl_status='active' WHERE id=?`, id).Error)
	require.Equal(t, "shop.example.test", lookup().CustomDomain)
	require.NoError(t, db.Exec(`UPDATE custom_domains SET status='error' WHERE id=?`, id).Error)
	require.Empty(t, lookup().CustomDomain)
}

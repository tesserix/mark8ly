//go:build integration

package internalsvc_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/domain"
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

func TestDomainUpdatesCannotRestoreDiscardedCredentialOrRemovedRow(t *testing.T) {
	db := testdb.NewDB(t, "custom_domains", "stores")
	s := seedStoreFixture(t, db, "domain-credential-fixture")
	d := &domain.CustomDomain{ID: uuid.New(), TenantID: s.tenantID, StoreID: s.storeID, Domain: "token.example.test", DNSMethod: domain.DNSMethodCloudflare, Status: domain.DomainStatusActive, SSLStatus: domain.SSLStatusPending, CFAPITokenRef: "synthetic-encrypted-reference"}
	repo := domain.NewRepository()
	require.NoError(t, repo.Create(t.Context(), db, d))
	stale := *d
	d.CFAPITokenRef = ""
	require.NoError(t, repo.Update(t.Context(), db, d))
	require.NoError(t, repo.Update(t.Context(), db, &stale))
	stored, err := repo.GetByID(t.Context(), db, s.storeID, d.ID)
	require.NoError(t, err)
	require.Empty(t, stored.CFAPITokenRef, "a stale setup request must never restore the discarded credential")
	require.NoError(t, repo.Delete(t.Context(), db, s.storeID, d.ID))
	require.Error(t, repo.Update(t.Context(), db, &stale), "a late worker update must not recreate a disconnected domain")
}

func TestDomainSetupBatchIncludesUnfinishedCredentialsAndBoundsWork(t *testing.T) {
	db := testdb.NewDB(t, "custom_domains", "stores")
	s := seedStoreFixture(t, db, "domain-batch-fixture")
	repo := domain.NewRepository()
	for i, name := range []string{"pending.example.test", "complete.example.test", "cleanup.example.test", "other-stage.example.test"} {
		d := &domain.CustomDomain{ID: uuid.New(), TenantID: s.tenantID, StoreID: s.storeID, Domain: name, DNSMethod: domain.DNSMethodCloudflare, Status: domain.DomainStatusActive, SSLStatus: domain.SSLStatusActive}
		target := "edge.dev.example.test"
		if i == 3 {
			target = "edge.production.example.test"
			d.Status = domain.DomainStatusPending
		}
		d.CnameTarget = &target
		if i == 0 {
			d.Status = domain.DomainStatusPending
			d.SSLStatus = domain.SSLStatusPending
		}
		if i == 2 {
			d.CFAPITokenRef = "synthetic-encrypted-reference"
		}
		require.NoError(t, repo.Create(t.Context(), db, d))
	}
	rows, err := repo.ListNeedingSetup(t.Context(), db, "edge.dev.example.test", 100)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, "pending.example.test", rows[0].Domain)
	require.Equal(t, "cleanup.example.test", rows[1].Domain)
	rows, err = repo.ListNeedingSetup(t.Context(), db, "edge.dev.example.test", 1)
	require.NoError(t, err)
	require.Len(t, rows, 1)
}

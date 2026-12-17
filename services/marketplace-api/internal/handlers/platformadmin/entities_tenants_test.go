package platformadmin_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/handlers/platformadmin"
	"github.com/mark8ly/marketplace-api/internal/tenantdirectory"
)

// stubDirectory records params and returns canned results.
type stubDirectory struct {
	gotParams tenantdirectory.ListParams
	list      *tenantdirectory.ListResult
	detail    *tenantdirectory.TenantDetail
	err       error

	// gotEmail and conversion back FindByOwnerEmail (#279).
	gotEmail   string
	conversion *tenantdirectory.Tenant
}

func (s *stubDirectory) List(_ context.Context, p tenantdirectory.ListParams) (*tenantdirectory.ListResult, error) {
	s.gotParams = p
	if s.err != nil {
		return nil, s.err
	}
	if s.list == nil {
		s.list = &tenantdirectory.ListResult{Tenants: []tenantdirectory.Tenant{}}
	}
	return s.list, nil
}

func (s *stubDirectory) Get(_ context.Context, _ string) (*tenantdirectory.TenantDetail, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.detail, nil
}

func (s *stubDirectory) FindByOwnerEmail(_ context.Context, email string) (*tenantdirectory.Tenant, error) {
	s.gotEmail = email
	if s.err != nil {
		return nil, s.err
	}
	return s.conversion, nil
}

func tenantsRouter(t *testing.T, dir platformadmin.TenantDirectory) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	platformadmin.NewEntitiesTenantsHandler(dir, nil).Register(r.Group(""))
	return r
}

// THE test. Real handler output compared to the committed contract.
func TestEntitiesTenantsMatchesContract(t *testing.T) {
	dir := &stubDirectory{list: &tenantdirectory.ListResult{
		Total: 2, Page: 1, Limit: 50,
		Tenants: []tenantdirectory.Tenant{
			{
				ID: "3f2504e0-4f89-11d3-9a0c-0305e82c3301", Name: "Acme Trading",
				OwnerEmail: "founder@acme.example", Status: "active",
				CreatedAt: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC),
				Countries: []string{"GB", "US"},
			},
			{
				ID: "3f2504e0-4f89-11d3-9a0c-0305e82c3302", Name: "Beta Goods",
				OwnerEmail: "owner@beta.example", Status: "suspended",
				CreatedAt: time.Date(2026, 8, 21, 9, 30, 0, 0, time.UTC),
			},
		},
	}}

	rec := httptest.NewRecorder()
	tenantsRouter(t, dir).ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/admin/entities/tenants", nil))

	require.Equal(t, http.StatusOK, rec.Code)

	want, err := os.ReadFile("testdata/entities_tenants_response.json")
	require.NoError(t, err)
	require.JSONEq(t, string(want), rec.Body.String())
}

func TestEntitiesTenantsEmptyIsArray(t *testing.T) {
	rec := httptest.NewRecorder()
	tenantsRouter(t, &stubDirectory{}).ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/admin/entities/tenants", nil))

	require.Equal(t, http.StatusOK, rec.Code)

	var body struct {
		Data json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "[]", string(body.Data))
}

func TestEntitiesTenantsPassesFilters(t *testing.T) {
	dir := &stubDirectory{}
	rec := httptest.NewRecorder()
	tenantsRouter(t, dir).ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/admin/entities/tenants?q=acme&status=active&limit=25&page=2", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "acme", dir.gotParams.Q)
	require.Equal(t, "active", dir.gotParams.Status)
	require.Equal(t, 25, dir.gotParams.Limit)
	require.Equal(t, 2, dir.gotParams.Page)
}

// An unreachable upstream must NOT look like an empty directory. A 200 with
// no tenants would have a console operator conclude none exist.
func TestEntitiesTenantsUpstreamDownIs503(t *testing.T) {
	rec := httptest.NewRecorder()
	tenantsRouter(t, &stubDirectory{err: tenantdirectory.ErrUnavailable}).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/entities/tenants", nil))

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "upstream_unavailable", errorCode(t, rec))
}

func TestEntitiesTenantDetailNotFoundIs404(t *testing.T) {
	rec := httptest.NewRecorder()
	tenantsRouter(t, &stubDirectory{err: tenantdirectory.ErrNotFound}).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/entities/tenants/missing", nil))

	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Equal(t, "not_found", errorCode(t, rec))
}

func TestEntitiesTenantDetailReturnsRollup(t *testing.T) {
	dir := &stubDirectory{detail: &tenantdirectory.TenantDetail{
		Tenant: tenantdirectory.Tenant{
			ID: "t1", Name: "Acme", OwnerEmail: "a@example.com", Status: "active",
			CreatedAt: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC),
		},
		Stores: []tenantdirectory.StoreSummary{
			{ID: "s1", Slug: "acme", Name: "Acme Store", Status: "active"},
		},
	}}

	rec := httptest.NewRecorder()
	tenantsRouter(t, dir).ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/admin/entities/tenants/t1", nil))

	require.Equal(t, http.StatusOK, rec.Code)

	var body struct {
		Data struct {
			ID         string `json:"id"`
			StoreCount int    `json:"store_count"`
			Stores     []struct {
				Slug string `json:"slug"`
			} `json:"stores"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "t1", body.Data.ID)
	require.Equal(t, 1, body.Data.StoreCount)
	require.Len(t, body.Data.Stores, 1)
	require.Equal(t, "acme", body.Data.Stores[0].Slug)
}

// §8.9 of the Product Admin Integration Contract: every /admin/entities/{type}
// row carries a non-empty string id and label, sublabel is optional but must be
// OMITTED rather than sent empty, and source must not be sent at all.
//
// This is not a hypothetical. The in-cluster admin-conformance CronJob failed
// on exactly this for three days — the rows served `name` and no `label`, so a
// console rendering §8.9 rows showed a blank, unclickable line per tenant.
func TestEntitiesTenantsRowsSatisfyContract89(t *testing.T) {
	dir := &stubDirectory{list: &tenantdirectory.ListResult{
		Total: 2, Page: 1, Limit: 50,
		Tenants: []tenantdirectory.Tenant{
			{
				ID: "3f2504e0-4f89-11d3-9a0c-0305e82c3301", Name: "Acme Trading",
				OwnerEmail: "founder@acme.example", Status: "active",
				CreatedAt: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC),
			},
			// A tenant with no name still has to produce a non-empty label:
			// §8.9 rejects "" as loudly as it rejects a missing key.
			{
				ID: "3f2504e0-4f89-11d3-9a0c-0305e82c3302", Name: "",
				OwnerEmail: "owner@beta.example", Status: "suspended",
				CreatedAt: time.Date(2026, 8, 21, 9, 30, 0, 0, time.UTC),
			},
		},
	}}

	rec := httptest.NewRecorder()
	tenantsRouter(t, dir).ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/admin/entities/tenants", nil))

	require.Equal(t, http.StatusOK, rec.Code)

	var body struct {
		Data []map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.Data, 2)

	for i, row := range body.Data {
		for _, field := range []string{"id", "label"} {
			value, ok := row[field]
			require.Truef(t, ok, "row %d has no %s; §8.9 requires it on every row", i, field)
			s, ok := value.(string)
			require.Truef(t, ok, "row %d has a non-string %s; §8.9 requires a string", i, field)
			require.NotEmptyf(t, s, "row %d has an empty %s; §8.9 requires a non-empty string", i, field)
		}

		_, hasSublabel := row["sublabel"]
		if hasSublabel {
			s, ok := row["sublabel"].(string)
			require.Truef(t, ok, "row %d sublabel must be a string when present", i)
			require.NotEmptyf(t, s,
				"row %d sends an empty sublabel; §8.9 requires omitting the key instead", i)
		}

		require.NotContainsf(t, row, "source",
			"row %d sends source; §8.9 forbids it — the platform stamps provenance", i)
	}

	require.Equal(t, "Acme Trading", body.Data[0]["label"])
	require.NotEmpty(t, body.Data[1]["label"], "an unnamed tenant still needs a label")
}

// countries is always on the row: sorted codes pass through, and a tenant
// with none serialises [] rather than null or absent.
func TestEntitiesTenantsCountriesAlwaysPresent(t *testing.T) {
	dir := &stubDirectory{list: &tenantdirectory.ListResult{Tenants: []tenantdirectory.Tenant{
		{ID: "a", Name: "A", Countries: []string{"AU", "GB"}},
		{ID: "b", Name: "B"}, // nil upstream
	}}}
	rec := httptest.NewRecorder()
	tenantsRouter(t, dir).ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/admin/entities/tenants", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var body struct {
		Data []map[string]json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.JSONEq(t, `["AU","GB"]`, string(body.Data[0]["countries"]))
	require.JSONEq(t, `[]`, string(body.Data[1]["countries"]))
}

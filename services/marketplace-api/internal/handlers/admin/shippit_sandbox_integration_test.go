//go:build integration

package admin

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/require"
)

type shippitSSMFixture struct {
	keys  map[string]string
	reads []string
}

func (f *shippitSSMFixture) GetParameter(_ context.Context, in *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	name := aws.ToString(in.Name)
	f.reads = append(f.reads, name)
	return &ssm.GetParameterOutput{Parameter: &types.Parameter{Type: types.ParameterTypeSecureString, Value: aws.String(f.keys[name])}}, nil
}

type shippitFixtureTransport func(*http.Request) (*http.Response, error)

func (f shippitFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestShippitSandboxAPIUsesRealWarehouseScopeAndNativeAdapter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := shippitTestTx(t)
	// The isolated test database uses the production warehouse model; no shared data is touched.
	require.NoError(t, db.AutoMigrate(&warehouse.Warehouse{}))
	a := warehouse.Warehouse{ID: uuid.NewString(), TenantID: uuid.NewString(), StoreID: uuid.NewString(), Name: "Melbourne fixture", Line1: "1 Example Street", City: "Melbourne", Region: "VIC", PostalCode: "3000", CountryCode: "AU", Phone: "+61390000000"}
	b := warehouse.Warehouse{ID: uuid.NewString(), TenantID: uuid.NewString(), StoreID: uuid.NewString(), Name: "Sydney fixture", Line1: "2 Example Street", City: "Sydney", Region: "NSW", PostalCode: "2000", CountryCode: "AU", Phone: "+61290000000"}
	require.NoError(t, db.Create(&a).Error)
	require.NoError(t, db.Create(&b).Error)
	nameA := shipping.ShippitSandboxParameter(a.TenantID, a.StoreID, a.ID)
	nameB := shipping.ShippitSandboxParameter(b.TenantID, b.StoreID, b.ID)
	// Deliberately authorize an incorrect mapping too; the SQL boundary must still refuse it.
	foreign := shipping.ShippitSandboxParameter(a.TenantID, a.StoreID, b.ID)
	raw, _ := json.Marshal([]string{nameA, nameB, foreign})
	catalog, err := shipping.NewShippitSandboxCatalog(string(raw))
	require.NoError(t, err)
	ssmFixture := &shippitSSMFixture{keys: map[string]string{nameA: "synthetic-tenant-a", nameB: "synthetic-tenant-b"}}
	h := (&ShippingSettingsHandler{db: db}).WithShippitSandbox(catalog).WithSecretStore(carriersecrets.NewParameterReader(nil, ssmFixture, catalog.Parameters()))
	h.shippitTransport = shippitFixtureTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "app.staging.shippit.com", r.URL.Host)
		current := a
		if r.Header.Get("Authorization") == "Bearer synthetic-tenant-b" {
			current = b
		} else {
			require.Equal(t, "Bearer synthetic-tenant-a", r.Header.Get("Authorization"))
		}
		var body []byte
		if r.URL.Path == "/api/3/merchant" {
			body, _ = json.Marshal(map[string]any{"response": map[string]string{"address_1": current.Line1, "suburb": current.City, "state": current.Region, "postcode": current.PostalCode, "country_code": "AU"}})
		} else {
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "/api/3/quotes", r.URL.Path)
			body = []byte(`{"response":[{"courier_type":"CouriersPlease","success":true,"quotes":[{"price":12.34}]}]}`)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(body))), Request: r}, nil
	})
	invoke := func(current warehouse.Warehouse, wh string) *httptest.ResponseRecorder {
		out := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(out)
		c.Set("store", &stores.Store{TenantID: current.TenantID, ID: current.StoreID, CountryCode: "AU"})
		body := `{"warehouse_id":"` + wh + `","ship_to":{"line1":"3 Example Street","city":"Darwin","region":"NT","postal_code":"0800","country_code":"AU"},"items":[{"quantity":1,"weight_grams":500}]}`
		c.Request = httptest.NewRequest(http.MethodPost, "/settings/shipping/shippit/verify", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		h.VerifyShippitSandbox(c)
		return out
	}
	for _, wh := range []warehouse.Warehouse{a, b} {
		out := invoke(wh, wh.ID)
		require.Equal(t, http.StatusOK, out.Code, out.Body.String())
		require.Contains(t, out.Body.String(), `"account_verified":true`)
		require.Contains(t, out.Body.String(), `"price":"12.34"`)
		require.Contains(t, out.Body.String(), `"booking_enabled":false`)
		require.NotContains(t, out.Body.String(), "synthetic-")
		require.NotContains(t, out.Body.String(), "ssm://")
	}
	require.Equal(t, []string{nameA, nameB}, ssmFixture.reads)
	out := invoke(a, b.ID)
	require.Equal(t, http.StatusNotFound, out.Code, out.Body.String())
	require.Len(t, ssmFixture.reads, 2)
	require.NoError(t, db.Model(&warehouse.Warehouse{}).Where("id=?", a.ID).Update("archived_at", "2026-12-13T00:00:00Z").Error)
	out = invoke(a, a.ID)
	require.Equal(t, http.StatusNotFound, out.Code, out.Body.String())
	require.Len(t, ssmFixture.reads, 2)
	delete(ssmFixture.keys, nameB)
	out = invoke(b, b.ID)
	require.Equal(t, http.StatusServiceUnavailable, out.Code, out.Body.String())
	require.Contains(t, out.Body.String(), "credential_store_unavailable")
	require.NoError(t, db.Exec("ALTER TABLE warehouses RENAME COLUMN archived_at TO unavailable_archived_at").Error)
	out = invoke(b, b.ID)
	require.Equal(t, http.StatusServiceUnavailable, out.Code, out.Body.String())
	require.Contains(t, out.Body.String(), "shipping_unavailable")
	require.NotContains(t, out.Body.String(), "unavailable_archived_at")
}

// Each fixture owns a rollback schema and is safe against a fully migrated local DB.
func shippitTestTx(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.NewTx(t)
	name := "shippit_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	require.NoError(t, db.Exec("CREATE SCHEMA "+name).Error)
	require.NoError(t, db.Exec("SET LOCAL search_path TO "+name).Error)
	return db
}

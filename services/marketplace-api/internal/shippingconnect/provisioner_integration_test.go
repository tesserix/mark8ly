//go:build integration

package shippingconnect

import (
	"context"
	"github.com/google/uuid"
	marketplaceapi "github.com/mark8ly/marketplace-api"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"strings"
	"testing"
	"time"
)

type originCheck struct {
	calls  int
	origin shipping.Address
}

func (o *originCheck) VerifyOrigin(_ context.Context, a shipping.Address) error {
	o.calls++
	o.origin = a
	return nil
}
func TestProvisionerConsumesScopedGrantAndNeverStoresPlaintextInDatabase(t *testing.T) {
	for _, status := range []string{"verified", "ready"} {
		t.Run(status, func(t *testing.T) {
			fulfilment := status == "ready"
			db := shippitTestTx(t)
			require.NoError(t, db.AutoMigrate(&Grant{}, &warehouse.Warehouse{}, &shipping.CarrierConfig{}))
			require.NoError(t, db.Exec(`CREATE TABLE IF NOT EXISTS tenant_members (tenant_id uuid,user_id uuid,role text)`).Error)
			migration, err := marketplaceapi.MigrationsFS.ReadFile("migrations/000207_shippit_key_ownership.up.sql")
			require.NoError(t, err)
			require.NoError(t, db.Exec(string(migration)).Error)
			wh := warehouse.Warehouse{ID: uuid.NewString(), TenantID: uuid.NewString(), StoreID: uuid.NewString(), Name: "Synthetic pickup", CountryCode: "AU", Line1: "1 Example Street", City: "Melbourne", Region: "VIC", PostalCode: "3000"}
			require.NoError(t, db.Create(&wh).Error)
			require.NoError(t, db.Exec(`CREATE TABLE stores(id uuid PRIMARY KEY,tenant_id uuid NOT NULL,country_code char(2) NOT NULL)`).Error)
			require.NoError(t, db.Exec(`INSERT INTO stores VALUES (?,?,'AU')`, wh.StoreID, wh.TenantID).Error)
			actor := uuid.NewString()
			require.NoError(t, db.Exec(`INSERT INTO tenant_members VALUES (?,?, 'owner')`, wh.TenantID, actor).Error)
			grant := Grant{ID: uuid.NewString(), TenantID: wh.TenantID, StoreID: wh.StoreID, WarehouseID: wh.ID, ActorID: actor, Mode: "test", Status: "pending", ExpiresAt: time.Now().Add(time.Minute)}
			require.NoError(t, db.Create(&grant).Error)
			check := &originCheck{}
			api := &parameterAPI{}
			p := NewProvisioner(db, api, "development", fulfilment, func(string, string) (OriginVerifier, error) { return check, nil })
			out := p.Connect(t.Context(), Input{GrantID: grant.ID, APIKey: "synthetic-secret"})
			require.Equal(t, status, out.Status)
			require.Empty(t, out.Error)
			require.Equal(t, 1, check.calls)
			require.Equal(t, wh.Line1, check.origin.Line1)
			var cfg shipping.CarrierConfig
			require.NoError(t, db.Where("store_id=? AND provider='shippit'", wh.StoreID).Take(&cfg).Error)
			require.NotContains(t, cfg.APIKey, "synthetic-secret")
			require.Contains(t, cfg.APIKey, "ssm:///mark8ly/development/tenants/"+wh.TenantID+"/")
			require.Equal(t, fulfilment, cfg.Enabled)
			require.Equal(t, "test", cfg.Mode)
			require.Equal(t, wh.ID, cfg.WarehouseID.String())
			out = p.Connect(t.Context(), Input{GrantID: grant.ID, APIKey: "another-secret"})
			require.Equal(t, status, out.Status)
			require.Equal(t, 1, check.calls)
		})
	}
}
func TestProvisionerRefusesExpiredForeignWarehouseAndRevokedOwnerGrants(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&Grant{}, &warehouse.Warehouse{}))
	require.NoError(t, db.Exec(`CREATE TABLE IF NOT EXISTS tenant_members (tenant_id uuid,user_id uuid,role text)`).Error)
	wh := warehouse.Warehouse{ID: uuid.NewString(), TenantID: uuid.NewString(), StoreID: uuid.NewString(), Name: "Synthetic pickup", CountryCode: "AU"}
	require.NoError(t, db.Create(&wh).Error)
	require.NoError(t, db.Exec(`CREATE TABLE stores(id uuid PRIMARY KEY,tenant_id uuid NOT NULL,country_code char(2) NOT NULL)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO stores VALUES (?,?,'AU')`, wh.StoreID, wh.TenantID).Error)
	for _, kind := range []string{"expired", "foreign", "revoked"} {
		t.Run(kind, func(t *testing.T) {
			grant := Grant{ID: uuid.NewString(), TenantID: wh.TenantID, StoreID: wh.StoreID, WarehouseID: wh.ID, ActorID: uuid.NewString(), Mode: "test", Status: "pending", ExpiresAt: time.Now().Add(time.Minute)}
			if kind == "expired" {
				grant.ExpiresAt = time.Now().Add(-time.Second)
			}
			if kind == "foreign" {
				grant.StoreID = uuid.NewString()
			}
			if kind != "revoked" {
				require.NoError(t, db.Exec(`INSERT INTO tenant_members VALUES (?,?, 'owner')`, wh.TenantID, grant.ActorID).Error)
			}
			require.NoError(t, db.Create(&grant).Error)
			check := &originCheck{}
			api := &parameterAPI{}
			p := NewProvisioner(db, api, "development", false, func(string, string) (OriginVerifier, error) { return check, nil })
			out := p.Connect(t.Context(), Input{GrantID: grant.ID, APIKey: "synthetic-secret"})
			require.NotEmpty(t, out.Error)
			require.Zero(t, check.calls)
			require.Nil(t, api.input)
		})
	}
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

func TestShippitCredentialCannotBeReusedAcrossStoresOrTenants(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&Grant{}, &warehouse.Warehouse{}, &shipping.CarrierConfig{}))
	require.NoError(t, db.Exec("CREATE TABLE stores(id uuid PRIMARY KEY,tenant_id uuid NOT NULL,country_code char(2) NOT NULL); CREATE TABLE tenant_members(tenant_id uuid,user_id text,role text)").Error)
	migration, err := marketplaceapi.MigrationsFS.ReadFile("migrations/000207_shippit_key_ownership.up.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(migration)).Error)
	owner := uuid.NewString()
	api := &parameterAPI{}
	p := NewProvisioner(db, api, "development", true, func(string, string) (OriginVerifier, error) { return &originCheck{}, nil })
	connect := func(tenant, key string) Output {
		wh := warehouse.Warehouse{ID: uuid.NewString(), TenantID: tenant, StoreID: uuid.NewString(), Name: "Synthetic", CountryCode: "AU", Line1: "1 Example Street", City: "Melbourne", Region: "VIC", PostalCode: "3000"}
		require.NoError(t, db.Create(&wh).Error)
		require.NoError(t, db.Exec("INSERT INTO stores VALUES (?,?,'AU')", wh.StoreID, tenant).Error)
		require.NoError(t, db.Exec("INSERT INTO tenant_members VALUES (?,?,'owner')", tenant, owner).Error)
		grant := Grant{ID: uuid.NewString(), TenantID: tenant, StoreID: wh.StoreID, WarehouseID: wh.ID, ActorID: owner, Mode: "test", Status: "pending", ExpiresAt: time.Now().Add(time.Minute)}
		require.NoError(t, db.Create(&grant).Error)
		api.input = nil
		return p.Connect(t.Context(), Input{GrantID: grant.ID, APIKey: key})
	}
	tenant := uuid.NewString()
	require.Equal(t, "ready", connect(tenant, "synthetic-one").Status)
	for _, id := range []string{tenant, uuid.NewString()} {
		require.Equal(t, "credential_unavailable", connect(id, "synthetic-one").Error)
		require.Nil(t, api.input)
	}
	require.Equal(t, "ready", connect(uuid.NewString(), "synthetic-two").Status)
	var n int64
	require.NoError(t, db.Model(&Grant{}).Where("octet_length(key_fingerprint)=32").Count(&n).Error)
	require.EqualValues(t, 2, n)
	down, err := marketplaceapi.MigrationsFS.ReadFile("migrations/000207_shippit_key_ownership.down.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(down)).Error)
}

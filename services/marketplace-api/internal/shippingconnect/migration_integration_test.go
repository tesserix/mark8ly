//go:build integration

package shippingconnect

import (
	"github.com/google/uuid"
	marketplaceapi "github.com/mark8ly/marketplace-api"

	"github.com/stretchr/testify/require"
	"testing"
)

func TestShippitMigrationCreatesRecoveryStateAndPreventsConcurrentProvisioning(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.Exec(`CREATE TABLE stores(id uuid PRIMARY KEY); CREATE TABLE warehouses(id uuid PRIMARY KEY); CREATE TABLE orders(id uuid PRIMARY KEY); CREATE TABLE shipments(store_id uuid,carrier text,tracking_number text); CREATE TABLE supported_countries(country_code text PRIMARY KEY,shipping_carriers text[] NOT NULL); INSERT INTO supported_countries VALUES ('AU', ARRAY['shipengine']),('NZ',ARRAY['shipengine'])`).Error)
	sql, err := marketplaceapi.MigrationsFS.ReadFile("migrations/000200_shippit_workflows.up.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(sql)).Error)
	tenant, store, wh := uuid.NewString(), uuid.NewString(), uuid.NewString()

	require.NoError(t, db.Exec(`INSERT INTO stores VALUES (?)`, store).Error)
	require.NoError(t, db.Exec(`INSERT INTO warehouses VALUES (?)`, wh).Error)
	require.NoError(t, db.Exec(`INSERT INTO shipping_connection_grants(id,tenant_id,store_id,warehouse_id,actor_id,mode,status,expires_at) VALUES (?,?,?,?,?,'test','verifying',NOW()+INTERVAL '1 minute')`, uuid.NewString(), tenant, store, wh, uuid.NewString()).Error)
	// Savepoint keeps the intentional constraint violation inside the rollback fixture.
	require.NoError(t, db.Exec(`SAVEPOINT concurrent_attempt`).Error)
	err = db.Exec(`INSERT INTO shipping_connection_grants(id,tenant_id,store_id,warehouse_id,actor_id,mode,status,expires_at) VALUES (?,?,?,?,?,'test','verifying',NOW()+INTERVAL '1 minute')`, uuid.NewString(), tenant, store, wh, uuid.NewString()).Error
	require.Error(t, err)
	require.NoError(t, db.Exec(`ROLLBACK TO SAVEPOINT concurrent_attempt`).Error)
	var supported bool
	require.NoError(t, db.Raw(`SELECT 'shippit'=ANY(shipping_carriers) FROM supported_countries WHERE country_code='AU'`).Scan(&supported).Error)
	require.True(t, supported)
	require.NoError(t, db.Raw(`SELECT 'shippit'=ANY(shipping_carriers) FROM supported_countries WHERE country_code='NZ'`).Scan(&supported).Error)
	require.False(t, supported)
	down, err := marketplaceapi.MigrationsFS.ReadFile("migrations/000200_shippit_workflows.down.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(down)).Error)
}

//go:build integration

package marketplaceapi_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// On AWS the app role has USAGE but not CREATE on schema public. The stores
// AFTER INSERT trigger creates two sequences, so it must run with the
// function owner's rights (migration 000157), not the inserting role's.
func TestStoreInsertCreatesSequencesWithoutSchemaCreate(t *testing.T) {
	tx := testdb.NewTx(t) // rolled back at the end, so the role and grants vanish too

	// Roles are cluster-wide; a unique name keeps parallel packages apart.
	role := "mk_noddl_" + uuid.NewString()[:8]
	for _, stmt := range []string{
		`REVOKE CREATE ON SCHEMA public FROM PUBLIC`,
		`CREATE ROLE ` + role + ` NOLOGIN`,
		`GRANT USAGE ON SCHEMA public TO ` + role,
		`GRANT INSERT ON stores TO ` + role,
		`SET LOCAL ROLE ` + role,
	} {
		require.NoError(t, tx.Exec(stmt).Error, stmt)
	}

	storeID := uuid.New()
	require.NoError(t, tx.Exec(
		`INSERT INTO stores (id, tenant_id, name, slug, status, country_code, currency_code,
		                     timezone, storefront_customer_portal_secret)
		 VALUES (?, ?, 'No DDL Store', ?, 'active', 'AU', 'AUD', 'Australia/Sydney', ?)`,
		storeID, uuid.New(), "nd-"+uuid.NewString()[:8], uuid.NewString()).Error,
		"inserting a store as a role without CREATE on public must succeed")

	require.NoError(t, tx.Exec(`RESET ROLE`).Error)
	for _, kind := range []string{"order", "return"} {
		var n int
		require.NoError(t, tx.Raw(
			`SELECT count(*) FROM pg_class WHERE relkind = 'S' AND relname = ?`,
			"mk_seq_"+kind+"_"+replaceDashes(storeID.String())).Scan(&n).Error)
		require.Equal(t, 1, n, "mk_seq_%s_<id> must exist", kind)
	}
}

func replaceDashes(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c == '-' {
			out[i] = '_'
		}
	}
	return string(out)
}

//go:build integration

package campaign

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// Every segment rule must end at opted-in customers only: loyalty members and
// past buyers who never consented (or unsubscribed) are never emailed.
func TestIntegration_SegmentsOnlyReachOptedIn(t *testing.T) {
	db := testdb.NewTx(t)
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)

	yes, no, loyaltyOnly := uuid.NewString()+"@x.com", uuid.NewString()+"@x.com", uuid.NewString()+"@x.com"
	for _, p := range []struct {
		email string
		optIn bool
	}{{yes, true}, {no, false}} {
		require.NoError(t, db.Exec(`INSERT INTO customer_profiles (tenant_id, store_id, email, marketing_opt_in)
			VALUES (?, ?, ?, ?)`, tenantID, storeID, p.email, p.optIn).Error)
	}
	for i, e := range []string{yes, no, loyaltyOnly} {
		require.NoError(t, db.Exec(`INSERT INTO customer_loyalties (tenant_id, store_id, customer_email, referral_code, tier)
			VALUES (?, ?, ?, ?, 'gold')`, tenantID, storeID, e, uuid.NewString()[:8]+string(rune('a'+i))).Error)
	}

	eng := NewSegmentEngine(db)
	for _, rules := range []string{`[]`, `[{"type":"all"}]`, `[{"type":"loyalty_tier","value":"gold"}]`} {
		got, err := eng.ResolveEmails(context.Background(), tenantID, storeID, []byte(rules))
		require.NoError(t, err, rules)
		require.Equal(t, []string{yes}, got, rules)
	}
}

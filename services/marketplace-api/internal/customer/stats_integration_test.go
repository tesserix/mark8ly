//go:build integration

package customer

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// F61: "Total spent" counted a cancelled order. It now matches Analytics'
// top-customers spend: cancelled orders excluded, refunds subtracted.
func TestIntegration_TotalSpentExcludesCancelledAndRefunds(t *testing.T) {
	db := testdb.NewTx(t)
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	email := uuid.NewString() + "@example.com"
	profileID := uuid.New()
	require.NoError(t, db.Exec(`INSERT INTO customer_profiles (id, tenant_id, store_id, email) VALUES (?, ?, ?, ?)`, profileID, tenantID, storeID, email).Error)

	add := func(total, refunded, status string) {
		id := uuid.New()
		require.NoError(t, db.Exec(`INSERT INTO orders (id, tenant_id, store_id, order_number, idempotency_key, customer_email, customer_name, subtotal, grand_total, currency_code, status, refunded_amount, cancelled_at)
			VALUES (?, ?, ?, ?, ?, ?, 'T', ?, ?, 'INR', ?, ?, CASE WHEN ? = 'cancelled' THEN now() END)`,
			id, tenantID, storeID, "ORD-"+id.String()[:8], id.String(), email, total, total, status, refunded, status).Error)
	}
	add("955.78", "0", "confirmed")
	add("1685.08", "0", "cancelled")
	add("500.00", "100.00", "fulfilled")

	row, err := NewRepository(db).GetByIDForAdmin(context.Background(), storeID.String(), tenantID.String(), profileID.String())
	require.NoError(t, err)
	require.InDelta(t, 1355.78, row.TotalSpent, 0.001)
	require.EqualValues(t, 3, row.OrderCount, "order count still shows every order")
}

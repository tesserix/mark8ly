//go:build integration

package tax

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// Until migration 152 the table had no created_at, so every SaveTaxLines
// failed and every GetTaxLines errored: no order ever had tax lines.
func TestIntegration_SaveThenGetTaxLines_RoundTripsInOrder(t *testing.T) {
	tx := testdb.NewTx(t)
	ctx := context.Background()

	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, tx, tenantID, storeID)
	orderID := uuid.New()
	require.NoError(t, tx.Exec(`
		INSERT INTO orders (id, tenant_id, store_id, order_number, idempotency_key,
		                    customer_email, subtotal, grand_total, currency_code)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		orderID, tenantID, storeID, "ORD-TAX-1", uuid.NewString(),
		"buyer@example.com", "100.00", "108.88", "USD").Error)

	// Rates are fractions; TaxJar returns sub-percent precision (0.08875).
	in := []TaxLine{
		{Description: "NY State Tax", Rate: decimal.RequireFromString("0.04"), Amount: decimal.RequireFromString("4.00"), Jurisdiction: "NY"},
		{Description: "NY City Tax", Rate: decimal.RequireFromString("0.04875"), Amount: decimal.RequireFromString("4.88"), Jurisdiction: "NY-New York"},
		{Description: "CGST 2.5%", Rate: decimal.RequireFromString("0.025"), Amount: decimal.RequireFromString("0.00"), Jurisdiction: ""},
	}
	repo := NewRepository()
	require.NoError(t, repo.SaveTaxLines(ctx, tx, orderID, in))

	got, err := repo.GetTaxLines(ctx, tx, orderID)
	require.NoError(t, err)
	require.Len(t, got, len(in))
	for i := range in {
		require.Equal(t, in[i].Description, got[i].Description, "line %d order", i)
		require.True(t, in[i].Rate.Equal(got[i].Rate), "line %d rate: want %s got %s", i, in[i].Rate, got[i].Rate)
		require.True(t, in[i].Amount.Equal(got[i].Amount), "line %d amount", i)
		require.Equal(t, in[i].Jurisdiction, got[i].Jurisdiction)
	}

	// Recalculation replaces, not appends.
	require.NoError(t, repo.SaveTaxLines(ctx, tx, orderID, in[:1]))
	got, err = repo.GetTaxLines(ctx, tx, orderID)
	require.NoError(t, err)
	require.Len(t, got, 1)
}

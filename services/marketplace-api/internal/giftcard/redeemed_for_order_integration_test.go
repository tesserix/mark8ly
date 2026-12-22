//go:build integration

package giftcard

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// The order's totals show what gift cards paid; refunds back to a card are
// already the order's refunded_amount, so only redeems count.
func TestRedeemedForOrder_SumsRedeemsOnThatOrder(t *testing.T) {
	tx := testdb.NewTx(t)
	storeID, tenantID := seedStore(t, tx)
	cardA, _ := seedCard(t, tx, storeID, tenantID, StatusActive, "100.00")
	cardB, _ := seedCard(t, tx, storeID, tenantID, StatusActive, "100.00")
	repo := NewRepository()
	order, other := uuid.New(), uuid.New()

	_, err := repo.DebitInTx(tx, cardA, decimal.RequireFromString("40.00"), order, tenantID)
	require.NoError(t, err)
	_, err = repo.DebitInTx(tx, cardB, decimal.RequireFromString("10.00"), order, tenantID)
	require.NoError(t, err)
	_, err = repo.DebitInTx(tx, cardB, decimal.RequireFromString("5.00"), other, tenantID)
	require.NoError(t, err)
	_, err = repo.CreditInTx(tx, cardA, decimal.RequireFromString("40.00"), &order, TxnRefund, nil, tenantID)
	require.NoError(t, err)

	got, err := RedeemedForOrder(context.Background(), tx, order)
	require.NoError(t, err)
	require.True(t, decimal.RequireFromString("50.00").Equal(got), "got %s", got)

	none, err := RedeemedForOrder(context.Background(), tx, uuid.New())
	require.NoError(t, err)
	require.True(t, none.IsZero())
}

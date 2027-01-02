//go:build integration

package order_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/outbox"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func TestCancelUnpaid_OnlyStaleUnpaidOnlineOrders(t *testing.T) {
	ctx := context.Background()
	db := testdb.NewDB(t,
		"order_events", "order_addresses", "order_items", "orders",
		"outbox_events", "store_watermarks", "payment_transactions",
		"gift_card_transactions", "gift_cards",
	)
	storeID, tenantID := uuid.New(), uuid.New()
	seedStoreWithTenant(t, db, storeID, tenantID)
	svc := order.NewService(db, order.NewRepository(), outbox.NewRepository(db))

	var seq int64
	place := func(ageHours int) uuid.UUID {
		seq++
		addr := order.OrderAddress{Name: "A", Line1: "1", City: "Perth", CountryCode: "AU"}
		res, err := svc.Create(ctx, order.CreateInput{
			TenantID: tenantID, StoreID: storeID, StorePrefix: "UNP", OrderNumberSeq: seq,
			IdempotencyKey: "unpaid-" + uuid.NewString(), CustomerEmail: "buyer@example.com",
			Items: []order.OrderItem{{TitleSnapshot: "Dish", SKUSnapshot: "D-1", UnitPrice: decimal.NewFromInt(22),
				Quantity: 1, LineTotal: decimal.NewFromInt(22), CurrencyCode: "AUD"}},
			Shipping: addr, Billing: addr, Subtotal: decimal.NewFromInt(22), GrandTotal: decimal.NewFromInt(22),
			CurrencyCode: "AUD", PlacedAt: time.Now().UTC(),
		})
		require.NoError(t, err)
		id := res.Order.ID
		require.NoError(t, db.Exec(`UPDATE orders SET created_at = now() - make_interval(hours => ?) WHERE id = ?`, ageHours, id).Error)
		return id
	}
	paymentTx := func(orderID uuid.UUID, status string) {
		require.NoError(t, db.Exec(`INSERT INTO payment_transactions
			(id, tenant_id, store_id, order_id, provider, provider_intent_id, amount, currency_code, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'paypal', ?, 22, 'AUD', ?, now(), now())`,
			uuid.New(), tenantID, storeID, orderID, "PP-"+uuid.NewString()[:8], status).Error)
	}

	abandoned := place(26)
	paymentTx(abandoned, "pending")
	fresh := place(2)
	clearing := place(26)
	paymentTx(clearing, "processing")
	inStore := place(26)
	require.NoError(t, db.Exec(`UPDATE orders SET channel = 'in_store' WHERE id = ?`, inStore).Error)
	giftCard := place(26)
	cardID := uuid.New()
	require.NoError(t, db.Exec(`INSERT INTO gift_cards (id, tenant_id, store_id, code, initial_balance, current_balance, currency_code)
		VALUES (?, ?, ?, ?, 50, 28, 'AUD')`, cardID, tenantID, storeID, "GC-"+uuid.NewString()[:8]).Error)
	require.NoError(t, db.Exec(`INSERT INTO gift_card_transactions (id, tenant_id, gift_card_id, order_id, type, amount, balance_after)
		VALUES (?, ?, ?, ?, 'debit', 22, 28)`, uuid.New(), tenantID, cardID, giftCard).Error)

	n, err := svc.CancelUnpaid(ctx, order.UnpaidCancelAfter, 100)
	require.NoError(t, err)
	require.Equal(t, 1, n)

	status := func(id uuid.UUID) string {
		var s string
		require.NoError(t, db.Raw(`SELECT status FROM orders WHERE id = ?`, id).Scan(&s).Error)
		return s
	}
	require.Equal(t, "cancelled", status(abandoned))
	for name, id := range map[string]uuid.UUID{"fresh": fresh, "clearing": clearing, "in-store": inStore, "gift card": giftCard} {
		require.Equal(t, "pending", status(id), name)
	}
	var events int64
	require.NoError(t, db.Model(&order.OrderEvent{}).Where("order_id = ? AND kind = ?", abandoned, string(order.EventKindCancelled)).Count(&events).Error)
	require.EqualValues(t, 1, events)

	// A rerun finds nothing left to do.
	n, err = svc.CancelUnpaid(ctx, order.UnpaidCancelAfter, 100)
	require.NoError(t, err)
	require.Zero(t, n)
}

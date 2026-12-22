//go:build integration

package notification_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// A buyer's own notifications (recipient_user_id set) share the store_id but
// belong in the storefront bell, not the merchant's: listing them showed
// "Your payment ... your order is confirmed" to the merchant, and "Mark all
// read" in admin cleared the buyer's unread badge.
func TestStoreScopedQueriesIgnoreCustomerNotifications(t *testing.T) {
	db := testdb.NewDB(t, "notifications")
	repo := notification.NewRepository()
	ctx := context.Background()
	tenant, store := uuid.New(), uuid.New()
	buyer := uuid.NewString()

	seedNotification(t, db, notification.Notification{TenantID: tenant, StoreID: store, Title: "New order received"})
	cust := seedNotification(t, db, notification.Notification{TenantID: tenant, StoreID: store, Title: "Order confirmed",
		Type: notification.TypeOrderPlaced, RecipientUserID: &buyer})

	list, err := repo.ListByStore(ctx, db, notification.ListFilter{StoreID: store, Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), list.Total)
	require.Len(t, list.Notifications, 1)
	require.Equal(t, "New order received", list.Notifications[0].Title)

	unread, err := repo.GetUnreadCount(ctx, db, store)
	require.NoError(t, err)
	require.Equal(t, int64(1), unread)

	require.Error(t, repo.MarkRead(ctx, db, store, cust.ID), "admin must not mark a buyer's notification read")
	require.NoError(t, repo.MarkAllRead(ctx, db, store))
	buyerUnread, err := repo.GetUnreadCountByCustomer(ctx, db, store, buyer)
	require.NoError(t, err)
	require.Equal(t, int64(1), buyerUnread, "merchant's mark-all-read cleared the buyer's badge")
}

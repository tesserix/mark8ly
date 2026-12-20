//go:build integration

package lifecycle_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/lifecycle"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func TestCloseCron_KeepsLapsedStoreReadOnlyUntilTheGraceWindowPasses(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")
	now := time.Date(2026, 12, 20, 1, 30, 0, 0, time.UTC)

	cases := []struct {
		name        string
		expiredDays int
		want        subscription.SubscriptionStatus
	}{
		{"expired 100 days ago stays read-only", 100, subscription.StatusExpired},
		{"expired 181 days ago closes", 181, subscription.StatusStoreClosed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub := seedExpired(t, db, now, nil)
			require.NoError(t, db.Exec(`UPDATE store_subscriptions SET updated_at = ? WHERE id = ?`,
				now.AddDate(0, 0, -tc.expiredDays), sub.ID).Error)

			require.NoError(t, lifecycle.NewCloseCron(db, nil, slog.Default(), func() time.Time { return now }).Run(context.Background()))

			var got subscription.StoreSubscription
			require.NoError(t, db.First(&got, "id = ?", sub.ID).Error)
			require.Equal(t, tc.want, got.Status)
		})
	}
}

//go:build integration

package campaign

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// seedCampaignSends logs n earlier campaign sends for the store: complaints
// complained, bounces bounced, the rest delivered.
func seedCampaignSends(t *testing.T, db *gorm.DB, c Campaign, n, complaints, bounces int) {
	t.Helper()
	for i := 0; i < n; i++ {
		status := "delivered"
		switch {
		case i < complaints:
			status = "complained"
		case i < complaints+bounces:
			status = "bounced"
		}
		require.NoError(t, db.Exec(`INSERT INTO email_sends (id, tenant_id, store_id, recipient, kind, status, created_at)
			VALUES (?, ?, ?, ?, 'campaign', ?, now() - interval '1 day')`,
			uuid.New(), c.TenantID, c.StoreID, uuid.NewString()+"@example.com", status).Error)
	}
}

type recordingNotifier struct{ got []*notification.Notification }

func (r *recordingNotifier) Create(_ context.Context, n *notification.Notification) error {
	r.got = append(r.got, n)
	return nil
}

func runGuardedSend(t *testing.T, db *gorm.DB, c Campaign) (*okDispatcher, *recordingNotifier, Campaign) {
	t.Helper()
	disp, notes := &okDispatcher{}, &recordingNotifier{}
	repo := NewRepository(db)
	w := NewSendWorker(SendWorkerConfig{
		DB: db, Repo: repo, Dispatcher: disp, ThemeLoader: noThemeLoader{}, Notifier: notes,
		Unsubscribe: NewUnsubscribeSigner("test"), StorefrontBaseURLTemplate: "https://{slug}.example.com",
		Logger: slog.New(slog.NewTextHandler(nopWriter{}, nil)),
	})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	require.NoError(t, w.dispatchCampaign(ctx, c))
	got, err := repo.GetCampaignByID(ctx, db, c.ID)
	require.NoError(t, err)
	return disp, notes, *got
}

func TestIntegration_SendGuard_BelowLimitsSends(t *testing.T) {
	db := testdb.NewTx(t)
	c := seedCampaignWithRecipients(t, db, 2)
	seedCampaignSends(t, db, c, 1000, 1, 50) // 0.1% complaints, 5% bounces: at, not over

	disp, notes, got := runGuardedSend(t, db, c)
	require.Equal(t, 2, disp.calls)
	require.Equal(t, StatusSent, got.Status)
	require.Nil(t, got.PausedReason)
	require.Empty(t, notes.got)
}

func TestIntegration_SendGuard_OverLimitPausesWithReason(t *testing.T) {
	cases := map[string]struct{ n, complaints, bounces int }{
		"complaints over 0.5% of 100+": {150, 1, 0},
		"complaints over 0.1% of 500+": {600, 1, 0},
		"bounces over 5% of 100+":      {100, 0, 6},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db := testdb.NewTx(t)
			c := seedCampaignWithRecipients(t, db, 2)
			seedCampaignSends(t, db, c, tc.n, tc.complaints, tc.bounces)

			disp, notes, got := runGuardedSend(t, db, c)
			require.Zero(t, disp.calls, "a paused campaign must send nothing")
			require.Equal(t, StatusPaused, got.Status)
			require.NotNil(t, got.PausedReason)
			require.Equal(t, AutoPausedReason, *got.PausedReason)
			require.Len(t, notes.got, 1)
			require.Equal(t, c.StoreID, notes.got[0].StoreID)
			require.Equal(t, notification.TypeSystemAlert, notes.got[0].Type)
			require.Equal(t, 2, recipientStatuses(t, db, c.ID)[RecipientPending])
		})
	}
}

func TestIntegration_SendGuard_SmallSampleNeverPauses(t *testing.T) {
	db := testdb.NewTx(t)
	c := seedCampaignWithRecipients(t, db, 1)
	seedCampaignSends(t, db, c, 99, 40, 40)

	disp, _, got := runGuardedSend(t, db, c)
	require.Equal(t, 1, disp.calls)
	require.Equal(t, StatusSent, got.Status)
}

func TestIntegration_SendGuard_IgnoresOtherKindsStoresAndOldSends(t *testing.T) {
	db := testdb.NewTx(t)
	c := seedCampaignWithRecipients(t, db, 1)
	for i := 0; i < 200; i++ {
		// Order mail, sends older than 30 days, and another store's campaigns don't count.
		require.NoError(t, db.Exec(`INSERT INTO email_sends (id, tenant_id, store_id, recipient, kind, status, created_at) VALUES
			(?, ?, ?, 'a@example.com', 'order_confirmation', 'complained', now()),
			(?, ?, ?, 'a@example.com', 'campaign', 'complained', now() - interval '31 days'),
			(?, ?, ?, 'a@example.com', 'campaign', 'complained', now())`,
			uuid.New(), c.TenantID, c.StoreID,
			uuid.New(), c.TenantID, c.StoreID,
			uuid.New(), c.TenantID, uuid.New()).Error)
	}

	disp, _, got := runGuardedSend(t, db, c)
	require.Equal(t, 1, disp.calls)
	require.Equal(t, StatusSent, got.Status)
}

func TestIntegration_SendGuard_ResumeRefusedWhileOverLimit(t *testing.T) {
	db := testdb.NewTx(t)
	c := seedCampaignWithRecipients(t, db, 1)
	seedCampaignSends(t, db, c, 100, 0, 6)
	_, _, got := runGuardedSend(t, db, c)
	require.Equal(t, StatusPaused, got.Status)

	svc := NewService(ServiceConfig{DB: db, Repo: NewRepository(db), Logger: slog.New(slog.NewTextHandler(nopWriter{}, nil))})
	_, err := svc.ResumeCampaign(context.Background(), c.ID)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr), "want an app error, got %v", err)
	require.Equal(t, apperrors.CodeInvalidTransition, appErr.Code)

	// Once the store's rates recover, resume works and clears the reason.
	require.NoError(t, db.Exec(`UPDATE email_sends SET status = 'delivered' WHERE store_id = ?`, c.StoreID).Error)
	resumed, err := svc.ResumeCampaign(context.Background(), c.ID)
	require.NoError(t, err)
	require.Equal(t, StatusSending, resumed.Status)
	require.Nil(t, resumed.PausedReason)
}

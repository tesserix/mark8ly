//go:build integration

package ticket_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/ticket"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

type recordingNotifier struct {
	got  []ticket.FeatureNotice
	fail bool
}

func (r *recordingNotifier) NotifyFeatureRequest(_ context.Context, n ticket.FeatureNotice) error {
	r.got = append(r.got, n)
	if r.fail {
		return errors.New("slack down")
	}
	return nil
}

func seedStore(t *testing.T, db *gorm.DB) (tenantID, storeID uuid.UUID) {
	t.Helper()
	tenantID, storeID = uuid.New(), uuid.New()
	require.NoError(t, db.Exec(`
		INSERT INTO stores (id, tenant_id, slug, name, country_code, currency_code, timezone, status,
		                    storefront_customer_portal_secret, synced_at)
		VALUES (?, ?, ?, 'Bondi Test', 'AU', 'AUD', 'UTC', 'active', encode(gen_random_bytes(32), 'hex'), now())`,
		storeID, tenantID, "fr-"+storeID.String()[:8]).Error)
	return tenantID, storeID
}

func newService(db *gorm.DB, n ticket.FeatureNotifier) *ticket.Service {
	return ticket.NewService(ticket.ServiceConfig{
		DB: db, Repo: ticket.NewRepository(), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}).WithFeatureNotifier(n)
}

func TestFeatureRequest_PostsOnceWithoutContactDetails(t *testing.T) {
	db := testdb.NewDB(t, "support_tickets")
	tenantID, storeID := seedStore(t, db)
	n := &recordingNotifier{}
	svc := newService(db, n)

	tk, err := svc.Create(context.Background(), ticket.CreateInput{
		TenantID: tenantID, StoreID: storeID, Kind: "feature_request",
		Subject: "Bulk edit prices", Description: "Let me change many prices at once.",
		SubmittedByName: "Owner", SubmittedByEmail: "owner@example.com",
	})
	require.NoError(t, err)
	require.Equal(t, ticket.TicketKindFeatureRequest, tk.Kind)
	require.Len(t, n.got, 1)
	require.Equal(t, "Bulk edit prices", n.got[0].Subject)
	require.Equal(t, "Bondi Test", n.got[0].StoreName)

	var row struct {
		SlackNotifiedAt  *string
		SlackAvailableAt *string
	}
	require.NoError(t, db.Raw(`SELECT slack_notified_at::text, slack_available_at::text FROM support_tickets WHERE id = ?`, tk.ID).Scan(&row).Error)
	require.NotNil(t, row.SlackNotifiedAt)
	require.Nil(t, row.SlackAvailableAt, "a delivered notice leaves the queue")
}

func TestFeatureRequest_FailedPostStaysQueued(t *testing.T) {
	db := testdb.NewDB(t, "support_tickets")
	tenantID, storeID := seedStore(t, db)
	svc := newService(db, &recordingNotifier{fail: true})

	tk, err := svc.Create(context.Background(), ticket.CreateInput{
		TenantID: tenantID, StoreID: storeID, Kind: "feature_request",
		Subject: "Gift wrap option", Description: "Shoppers keep asking for gift wrap.",
	})
	require.NoError(t, err, "a Slack failure never fails the request")

	var attempts int
	var queued bool
	require.NoError(t, db.Raw(`SELECT slack_attempts, slack_available_at > now() FROM support_tickets WHERE id = ?`, tk.ID).Row().Scan(&attempts, &queued))
	require.Equal(t, 1, attempts)
	require.True(t, queued, "retry is pushed back, not dropped")
}

func TestSupportTicket_NeverQueued(t *testing.T) {
	db := testdb.NewDB(t, "support_tickets")
	tenantID, storeID := seedStore(t, db)
	n := &recordingNotifier{}
	tk, err := newService(db, n).Create(context.Background(), ticket.CreateInput{
		TenantID: tenantID, StoreID: storeID, Subject: "Payout missing", Description: "My payout has not arrived.",
	})
	require.NoError(t, err)
	require.Equal(t, ticket.TicketKindSupport, tk.Kind)
	require.Empty(t, n.got)

	got, err := ticket.NewRepository().ListPlatform(context.Background(), db, ticket.PlatformListFilter{Kind: "feature_request"})
	require.NoError(t, err)
	require.Zero(t, got.Total, "the console's feature-request filter excludes support tickets")
}

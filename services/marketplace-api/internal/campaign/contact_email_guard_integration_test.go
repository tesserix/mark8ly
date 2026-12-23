//go:build integration

package campaign

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/pkg/apperrors"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// A campaign is sent from a no-reply domain, so a store without a
// contact email can't send or schedule one: replies would bounce.
func TestIntegration_SendAndSchedule_RequireStoreContactEmail(t *testing.T) {
	db := testdb.NewTx(t)
	ctx := context.Background()
	c := seedCampaignWithRecipients(t, db, 1)
	require.NoError(t, db.Model(&Campaign{}).Where("id = ?", c.ID).Update("status", StatusDraft).Error)
	svc := NewService(ServiceConfig{DB: db, Repo: NewRepository(db)})

	_, err := svc.SendCampaign(ctx, c.ID)
	var ae *apperrors.Error
	require.True(t, errors.As(err, &ae), "got %v", err)
	require.Equal(t, apperrors.CodeCampaignNoContactEmail, ae.Code)

	_, err = svc.ScheduleCampaign(ctx, c.ID, time.Now().Add(time.Hour))
	require.True(t, errors.As(err, &ae), "got %v", err)
	require.Equal(t, apperrors.CodeCampaignNoContactEmail, ae.Code)

	require.NoError(t, db.Exec(`INSERT INTO store_branding (tenant_id, store_id, support_email) VALUES (?, ?, 'help@example.com')`, c.TenantID, c.StoreID).Error)
	got, err := svc.SendCampaign(ctx, c.ID)
	require.NoError(t, err)
	require.Equal(t, StatusSending, got.Status)
}

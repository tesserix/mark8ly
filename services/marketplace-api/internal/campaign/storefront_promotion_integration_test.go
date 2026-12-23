//go:build integration

package campaign_test

import (
	"context"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/campaign"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// The storefront promotion bar follows the campaign: it shows while the
// campaign is sending or sent, and not while it is a draft, scheduled,
// paused or cancelled.
func TestIntegration_StorefrontPromotion_OnlyWhileActive(t *testing.T) {
	cases := map[string]bool{
		campaign.StatusDraft:     false,
		campaign.StatusScheduled: false,
		campaign.StatusSending:   true,
		campaign.StatusSent:      true,
		campaign.StatusPaused:    false,
		campaign.StatusCancelled: false,
	}
	for status, want := range cases {
		t.Run(status, func(t *testing.T) {
			tx := testdb.NewTx(t)
			storeID, tenantID := seedStoreForSegment(t, tx)
			label := "10% off this week"
			if err := tx.Create(&campaign.Campaign{
				TenantID: tenantID, StoreID: storeID, Name: "Promo", Status: status,
				ShowOnStorefront: true, StorefrontLabel: &label,
			}).Error; err != nil {
				t.Fatal(err)
			}
			got, err := campaign.NewRepository(tx).FindActiveStorefrontPromotion(context.Background(), tx, storeID)
			if err != nil {
				t.Fatal(err)
			}
			if (got != nil) != want {
				t.Errorf("status %s: bar shown = %v, want %v", status, got != nil, want)
			}
		})
	}
}

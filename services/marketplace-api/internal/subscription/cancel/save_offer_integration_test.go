//go:build integration

package cancel_test

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/promo"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/cancel"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// okPromo applies whatever it is asked to and records the codes.
type okPromo struct {
	mu      sync.Mutex
	applied []string
}

func (p *okPromo) ValidateForSaveOffer(context.Context, promo.ApplyInput) (promo.ApplyOutput, error) {
	return promo.ApplyOutput{}, nil
}

func (p *okPromo) ApplyPromo(_ context.Context, in promo.ApplyInput) (promo.ApplyOutput, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.applied = append(p.applied, in.Code)
	return promo.ApplyOutput{}, nil
}

func seedSaveOfferCode(t *testing.T, db *gorm.DB, basisPoints, months int) uuid.UUID {
	t.Helper()
	pct := promo.DiscountTypePercentage
	pc := &promo.PromoCode{
		Code: cancel.SaveOfferPromoCode, DiscountType: &pct, DiscountValue: &basisPoints,
		MaxDurationMonths: &months, ValidFrom: time.Now().Add(-time.Hour), MaxPerEmail: 1, CreatedBy: "test",
	}
	require.NoError(t, db.Create(pc).Error)
	return pc.ID
}

func saveOfferDB(t *testing.T) *gorm.DB {
	return testdb.NewDB(t, "promo_redemptions", "promo_codes", "store_subscriptions", "stores")
}

// #1436: the terms come from the promo row, and only a paying monthly store
// that has not used the offer gets them.
func TestSaveOfferTerms(t *testing.T) {
	db := saveOfferDB(t)
	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default())
	ctx := context.Background()

	active := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_test_terms"))

	terms, err := svc.SaveOffer(ctx, active.TenantID, active.StoreID)
	require.NoError(t, err)
	assert.False(t, terms.Available, "no promo row, no offer")

	codeID := seedSaveOfferCode(t, db, 2000, 3)
	terms, err = svc.SaveOffer(ctx, active.TenantID, active.StoreID)
	require.NoError(t, err)
	assert.Equal(t, cancel.SaveOfferTerms{Available: true, PercentOff: 20, Months: 3}, terms)

	trialing := seedCancellableSub(t, db, subscription.StatusTrialing, stringPtr("sub_test_trial"))
	terms, _ = svc.SaveOffer(ctx, trialing.TenantID, trialing.StoreID)
	assert.False(t, terms.Available, "trials get no offer")

	annual := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_test_annual"))
	require.NoError(t, db.Model(&subscription.StoreSubscription{}).Where("id = ?", annual.ID).
		Update("subscription_period", subscription.PeriodAnnual).Error)
	terms, _ = svc.SaveOffer(ctx, annual.TenantID, annual.StoreID)
	assert.False(t, terms.Available, "annual plans get no offer")

	require.NoError(t, db.Create(&promo.Redemption{
		PromoCodeID: codeID, StoreID: active.StoreID, SubscriptionID: active.ID, Email: "owner@example.test",
	}).Error)
	terms, _ = svc.SaveOffer(ctx, active.TenantID, active.StoreID)
	assert.False(t, terms.Available, "once per store")
}

// The wizard offers the discount before anything is cancelled, so accepting
// it on an active subscription applies the code and states the real terms.
func TestSaveOffer_AcceptedWhileActive_AppliesTheRealTerms(t *testing.T) {
	db := saveOfferDB(t)
	seedSaveOfferCode(t, db, 2000, 3)
	row := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_test_accept"))
	p := &okPromo{}
	stripe := &recordingCanceller{}
	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithPromo(p).WithStripe(stripe)

	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID, StoreID: row.StoreID, Actor: "user:" + uuid.NewString(), AcceptSaveOffer: true,
	})
	require.NoError(t, err)
	assert.Equal(t, string(subscription.StatusActive), out.Status)
	assert.Contains(t, out.SaveOfferMsg, "20%")
	assert.Contains(t, out.SaveOfferMsg, "3 months")
	assert.Equal(t, []string{cancel.SaveOfferPromoCode}, p.applied)
	assert.Empty(t, stripe.resumed, "nothing was cancelled, so nothing is resumed")
}

func TestSaveOffer_AcceptedWithoutAnOffer_IsRefused(t *testing.T) {
	db := saveOfferDB(t)
	row := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_test_nooffer"))
	p := &okPromo{}
	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithPromo(p)

	_, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID, StoreID: row.StoreID, Actor: "user:" + uuid.NewString(), AcceptSaveOffer: true,
	})
	require.ErrorIs(t, err, cancel.ErrSaveOfferUnavailable)
	assert.Empty(t, p.applied)
}

// Restore on the billing page undoes a cancellation; it is not the save
// offer. Applying the discount there let anyone cancel and restore for 20%
// off without ever being offered it.
func TestRestore_UndoesTheCancellationWithoutTheDiscount(t *testing.T) {
	db := saveOfferDB(t)
	seedSaveOfferCode(t, db, 2000, 3)
	row := seedCancellableSub(t, db, subscription.StatusCancelScheduled, stringPtr("sub_test_restore"))
	p := &okPromo{}
	stripe := &recordingCanceller{}
	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithPromo(p).WithStripe(stripe)

	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID, StoreID: row.StoreID, Actor: "user:" + uuid.NewString(),
		AcceptSaveOffer: true, RestoreOnly: true,
	})
	require.NoError(t, err)
	assert.NotEqual(t, string(subscription.StatusCancelScheduled), out.Status)
	assert.Empty(t, p.applied, "restoring is not accepting the offer")
	assert.Empty(t, out.SaveOfferMsg)
	assert.Equal(t, []string{"sub_test_restore"}, stripe.resumed)
}

// A card-less trial cancelled and then restored goes back to an ordinary
// trial: no lingering cancellation flag and no stand-in period end.
func TestRestore_CardlessTrial_ClearsTheCancellation(t *testing.T) {
	db := saveOfferDB(t)
	row := seedCancellableSub(t, db, subscription.StatusTrialing, nil)
	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(&recordingCanceller{})
	ctx := context.Background()
	actor := "user:" + uuid.NewString()

	_, err := svc.Cancel(ctx, cancel.Input{TenantID: row.TenantID, StoreID: row.StoreID, Actor: actor})
	require.NoError(t, err)
	out, err := svc.Cancel(ctx, cancel.Input{
		TenantID: row.TenantID, StoreID: row.StoreID, Actor: actor, AcceptSaveOffer: true, RestoreOnly: true,
	})
	require.NoError(t, err)
	assert.Equal(t, string(subscription.StatusTrialing), out.Status)

	var got subscription.StoreSubscription
	require.NoError(t, db.First(&got, "id = ?", row.ID).Error)
	assert.False(t, got.CancelAtPeriodEnd)
	assert.Nil(t, got.CurrentPeriodEnd)
}

// A card-less trial that has already ended cannot be restored: there is no
// card to bill, and restoring it used to land on `active`, which no cron
// ever closes — a permanent free store.
func TestRestore_CardlessTrialAfterItEnded_IsRefused(t *testing.T) {
	db := saveOfferDB(t)
	row := seedCancellableSub(t, db, subscription.StatusTrialing, nil)
	ended := time.Now().Add(-time.Hour).UTC()
	require.NoError(t, db.Model(&subscription.StoreSubscription{}).Where("id = ?", row.ID).
		Update("trial_ends_at", ended).Error)
	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(&recordingCanceller{})
	ctx := context.Background()
	actor := "user:" + uuid.NewString()
	require.NoError(t, db.Model(&subscription.StoreSubscription{}).Where("id = ?", row.ID).
		Updates(map[string]any{"status": subscription.StatusCancelScheduled, "current_period_end": ended}).Error)

	for _, restoreOnly := range []bool{true, false} {
		_, err := svc.Cancel(ctx, cancel.Input{
			TenantID: row.TenantID, StoreID: row.StoreID, Actor: actor, AcceptSaveOffer: true, RestoreOnly: restoreOnly,
		})
		require.ErrorIs(t, err, cancel.ErrTrialEnded)
	}
	var got subscription.StoreSubscription
	require.NoError(t, db.First(&got, "id = ?", row.ID).Error)
	assert.Equal(t, subscription.StatusCancelScheduled, got.Status)
	require.NotNil(t, got.CurrentPeriodEnd, "left for FinalizeCron to close")
}

// The real promo service refuses the save-offer code unless the cancel flow
// marks the call (promo.ApplyInput.SaveOffer). This proves the flow still
// redeems it end to end.
func TestSaveOffer_RedeemsThroughTheRealPromoService(t *testing.T) {
	db := saveOfferDB(t)
	codeID := seedSaveOfferCode(t, db, 2000, 3)
	row := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_test_real_promo"))
	require.NoError(t, db.Model(&subscription.StoreSubscription{}).Where("id = ?", row.ID).
		Updates(map[string]any{"billing_currency": "usd", "email": "merchant@example.com"}).Error)
	p := promo.NewService(db, promo.NewRepository(), nil, slog.Default())
	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).
		WithPromo(p).WithStripe(&recordingCanceller{})

	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID, StoreID: row.StoreID, Actor: "user:" + uuid.NewString(), AcceptSaveOffer: true,
	})
	require.NoError(t, err)
	assert.Contains(t, out.SaveOfferMsg, "20%")

	var n int64
	require.NoError(t, db.Model(&promo.Redemption{}).
		Where("promo_code_id = ? AND store_id = ?", codeID, row.StoreID).Count(&n).Error)
	assert.EqualValues(t, 1, n, "the cancel flow must redeem the save offer")
}

// The save-offer apply runs under the store's advisory lock, like the
// merchant apply path, so the one-active-discount check cannot race.
func TestSaveOffer_ApplyWaitsForTheStoreLock(t *testing.T) {
	db := saveOfferDB(t)
	seedSaveOfferCode(t, db, 2000, 3)
	row := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_test_lock"))
	p := &okPromo{}
	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).
		WithPromo(p).WithStripe(&recordingCanceller{})

	locked, release := make(chan struct{}), make(chan struct{})
	lockDone := make(chan error, 1)
	go func() {
		lockDone <- subscription.WithAdvisoryLock(context.Background(), db, row.StoreID, func(*gorm.DB) error {
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked

	done := make(chan error, 1)
	go func() {
		_, err := svc.Cancel(context.Background(), cancel.Input{
			TenantID: row.TenantID, StoreID: row.StoreID, Actor: "user:" + uuid.NewString(), AcceptSaveOffer: true,
		})
		done <- err
	}()

	time.Sleep(500 * time.Millisecond)
	p.mu.Lock()
	early := len(p.applied)
	p.mu.Unlock()
	close(release)
	require.NoError(t, <-lockDone)
	require.NoError(t, <-done)
	assert.Zero(t, early, "the save offer was applied while the store lock was held")
	assert.Equal(t, []string{cancel.SaveOfferPromoCode}, p.applied)
}

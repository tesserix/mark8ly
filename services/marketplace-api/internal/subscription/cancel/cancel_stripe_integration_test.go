//go:build integration

package cancel_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/cancel"
	"github.com/mark8ly/marketplace-api/internal/subscription/lifecycle"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// recordingCanceller stands in for Stripe and reports the period end Stripe
// would hold. It records the subscription ids it was asked about, so a test
// can prove the call was made at all — the whole defect was that it never was.
type recordingCanceller struct {
	periodEnd time.Time
	// status is what Stripe says the subscription is. Empty behaves like a
	// Stripe that reported none, which is the fallback path.
	status string

	cancelled []string
	resumed   []string
}

func (r *recordingCanceller) CancelAtPeriodEnd(_ context.Context, subscriptionID string) (cancel.StripeState, error) {
	r.cancelled = append(r.cancelled, subscriptionID)
	return cancel.StripeState{CancelAtPeriodEnd: true, CurrentPeriodEnd: r.periodEnd, Status: r.status}, nil
}

func (r *recordingCanceller) Resume(_ context.Context, subscriptionID string) (cancel.StripeState, error) {
	r.resumed = append(r.resumed, subscriptionID)
	return cancel.StripeState{CancelAtPeriodEnd: false, CurrentPeriodEnd: r.periodEnd, Status: r.status}, nil
}

func seedCancellableSub(t *testing.T, db *gorm.DB, status subscription.SubscriptionStatus, stripeSubID *string) subscription.StoreSubscription {
	t.Helper()

	row := subscription.StoreSubscription{
		ID:                   uuid.New(),
		TenantID:             uuid.New(),
		StoreID:              uuid.New(),
		StripeCustomerID:     "cus_" + uuid.NewString()[:8],
		StripeSubscriptionID: stripeSubID,
		Plan:                 subscription.PlanStudio,
		Status:               status,
		SubscriptionPeriod:   subscription.PeriodMonthly,
		PriceTier:            subscription.PriceTierDeveloped,
		// Deliberately NULL: this is the state a subscriber was left in
		// while nothing wrote the period at subscribe time.
		CurrentPeriodEnd: nil,
	}
	testdb.SeedStore(t, db, row.TenantID, row.StoreID)
	require.NoError(t, db.Create(&row).Error)
	t.Cleanup(func() {
		db.Unscoped().Delete(&subscription.StoreSubscription{}, "id = ?", row.ID)
	})
	return row
}

func stringPtr(s string) *string { return &s }

// TestCancel_SchedulesAtStripeAndPersistsThePeriodEnd is the whole §1.5 fix in
// one pass: Stripe is told, the date it reports is written to the row, and the
// merchant is told that date.
func TestCancel_SchedulesAtStripeAndPersistsThePeriodEnd(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_live_1"))
	periodEnd := time.Now().Add(18 * 24 * time.Hour).UTC().Truncate(time.Second)
	stripe := &recordingCanceller{periodEnd: periodEnd}

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(stripe)

	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID:     row.TenantID,
		StoreID:      row.StoreID,
		Actor:        "user:" + uuid.NewString(),
		SurveyReason: "too expensive",
	})
	require.NoError(t, err)

	require.Equal(t, []string{"sub_live_1"}, stripe.cancelled,
		"the cancellation must reach Stripe — recording it locally is what left merchants being charged")
	assert.Equal(t, string(subscription.StatusCancelScheduled), out.Status)
	assert.Equal(t, periodEnd.Format("2006-01-02T15:04:05Z"), out.CancelsAt,
		"the merchant is told the date Stripe holds, not an empty string")

	var updated subscription.StoreSubscription
	require.NoError(t, db.Where("id = ?", row.ID).First(&updated).Error)
	assert.Equal(t, subscription.StatusCancelScheduled, updated.Status)
	assert.True(t, updated.CancelAtPeriodEnd)
	require.NotNil(t, updated.CurrentPeriodEnd)
	assert.Equal(t, periodEnd.Unix(), updated.CurrentPeriodEnd.UTC().Unix())
}

// TestCancel_KeepsAccessUntilThePeriodEnds is the regression the merchant
// actually feels. FinalizeCron treats a NULL current_period_end as "already
// ended", so a cancelled subscriber used to lose access on the next tick —
// while Stripe, never told, kept billing them.
func TestCancel_KeepsAccessUntilThePeriodEnds(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_live_2"))
	periodEnd := time.Now().Add(30 * 24 * time.Hour).UTC()
	stripe := &recordingCanceller{periodEnd: periodEnd}

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(stripe)
	_, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID,
		StoreID:  row.StoreID,
		Actor:    "user:" + uuid.NewString(),
	})
	require.NoError(t, err)

	// The cron runs now; the period has not ended.
	cron := lifecycle.NewFinalizeCron(db, nil, slog.Default(), func() time.Time { return time.Now().UTC() })
	require.NoError(t, cron.Run(context.Background()))

	var after subscription.StoreSubscription
	require.NoError(t, db.Where("id = ?", row.ID).First(&after).Error)
	assert.Equal(t, subscription.StatusCancelScheduled, after.Status,
		"a merchant who cancelled keeps the period they paid for")

	// And it does expire once the period has passed.
	late := lifecycle.NewFinalizeCron(db, nil, slog.Default(), func() time.Time {
		return periodEnd.Add(time.Hour)
	})
	require.NoError(t, late.Run(context.Background()))

	require.NoError(t, db.Where("id = ?", row.ID).First(&after).Error)
	assert.Equal(t, subscription.StatusExpired, after.Status)
}

// TestSaveOffer_ClearsTheScheduleAtStripe — un-cancelling must reverse the
// Stripe schedule, or the merchant is still cancelled on the date they were
// just told they would not be.
func TestSaveOffer_ClearsTheScheduleAtStripe(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusCancelScheduled, stringPtr("sub_live_3"))
	require.NoError(t, db.Model(&subscription.StoreSubscription{}).
		Where("id = ?", row.ID).
		Update("cancel_at_period_end", true).Error)

	// Stripe says active: this is a paying subscription, whatever the local
	// trial window would compute.
	stripe := &recordingCanceller{periodEnd: time.Now().Add(12 * 24 * time.Hour).UTC(), status: "active"}
	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(stripe)

	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID:        row.TenantID,
		StoreID:         row.StoreID,
		Actor:           "user:" + uuid.NewString(),
		AcceptSaveOffer: true,
	})
	require.NoError(t, err)

	require.Equal(t, []string{"sub_live_3"}, stripe.resumed)
	assert.Equal(t, string(subscription.StatusActive), out.Status)

	var updated subscription.StoreSubscription
	require.NoError(t, db.Where("id = ?", row.ID).First(&updated).Error)
	assert.Equal(t, subscription.StatusActive, updated.Status)
	assert.False(t, updated.CancelAtPeriodEnd, "the local flag must not outlive the reversal")
}

// TestSaveOffer_DuringATrial_ReturnsToTheTrial — the reversal's other half.
//
// Reversing a mid-trial cancellation to `active` would claim the merchant is
// paying before their first invoice, and the trial reminder and expiry crons
// select on `trialing` — so they would quietly stop being told the trial was
// ending and then simply be billed. They go back to the trial they were in.
func TestSaveOffer_DuringATrial_ReturnsToTheTrial(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusCancelScheduled, stringPtr("sub_live_trial_save"))
	stripe := &recordingCanceller{periodEnd: time.Now().Add(80 * 24 * time.Hour).UTC(), status: cancel.StatusTrialing}

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(stripe)
	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID:        row.TenantID,
		StoreID:         row.StoreID,
		Actor:           "user:" + uuid.NewString(),
		AcceptSaveOffer: true,
	})
	require.NoError(t, err)

	require.Equal(t, []string{"sub_live_trial_save"}, stripe.resumed)
	assert.Equal(t, string(subscription.StatusTrialing), out.Status,
		"a trial that is still running is what they return to")

	var after subscription.StoreSubscription
	require.NoError(t, db.Where("id = ?", row.ID).First(&after).Error)
	assert.Equal(t, subscription.StatusTrialing, after.Status)
	assert.False(t, after.CancelAtPeriodEnd)
}

// TestSaveOffer_ForAnEarlyConverter_ReturnsToActive is the case the local
// trial window gets wrong.
//
// A merchant who adds a card on day 30 converts to active while
// created_at + 90d is still sixty days away. Deciding from the window alone
// would restore them to `trialing` — a paying subscriber demoted into a
// trial and back inside the expiry crons. Stripe knows they are active.
func TestSaveOffer_ForAnEarlyConverter_ReturnsToActive(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusCancelScheduled, stringPtr("sub_live_early"))
	// Created now: the local window says "still in trial" and is wrong.
	stripe := &recordingCanceller{periodEnd: time.Now().Add(10 * 24 * time.Hour).UTC(), status: "active"}

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(stripe)
	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID:        row.TenantID,
		StoreID:         row.StoreID,
		Actor:           "user:" + uuid.NewString(),
		AcceptSaveOffer: true,
	})
	require.NoError(t, err)
	assert.Equal(t, string(subscription.StatusActive), out.Status,
		"Stripe is the authority on whether this is still a trial")

	var after subscription.StoreSubscription
	require.NoError(t, db.Where("id = ?", row.ID).First(&after).Error)
	assert.Equal(t, subscription.StatusActive, after.Status)
}

// TestCancel_WithoutAStripeSubscriptionStaysLocal — a subscription Stripe is
// not billing has nothing to cancel there, and must not be blocked on one.
func TestCancel_WithoutAStripeSubscriptionStaysLocal(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusActive, nil)
	stripe := &recordingCanceller{periodEnd: time.Now().Add(24 * time.Hour).UTC()}

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(stripe)
	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID,
		StoreID:  row.StoreID,
		Actor:    "user:" + uuid.NewString(),
	})
	require.NoError(t, err)

	assert.Empty(t, stripe.cancelled, "there is no Stripe subscription to cancel")
	assert.Equal(t, string(subscription.StatusCancelScheduled), out.Status)
}

// TestCancel_TrialWithoutACard_EndsAtTheTrialEnd: a trial that never added a
// card has no Stripe period, so the trial end is the period end. Leaving it
// NULL let FinalizeCron close the store on its next tick while the merchant
// was told they kept access until the trial ended.
func TestCancel_TrialWithoutACard_EndsAtTheTrialEnd(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusTrialing, nil)
	trialEnd := time.Now().Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
	require.NoError(t, db.Model(&subscription.StoreSubscription{}).Where("id = ?", row.ID).
		Update("trial_ends_at", trialEnd).Error)

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(&recordingCanceller{})
	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID,
		StoreID:  row.StoreID,
		Actor:    "user:" + uuid.NewString(),
	})
	require.NoError(t, err)
	assert.Equal(t, trialEnd.Format("2006-01-02T15:04:05Z"), out.CancelsAt)

	var got subscription.StoreSubscription
	require.NoError(t, db.First(&got, "id = ?", row.ID).Error)
	require.NotNil(t, got.CurrentPeriodEnd, "a NULL period end is finalised on the next cron tick")
	assert.True(t, got.CurrentPeriodEnd.Equal(trialEnd))
}

// TestCancel_WhileTrialing_StopsTheDeferredCharge is the §15/§17.2
// contradiction, resolved.
//
// §15 always called trialing cancellable and cancel.IsCancellableStatus
// implemented that, but the §17.2 table carried no trialing →
// cancel_scheduled move, so the request passed the guard and fell out of the
// state machine as a 500. Resolved in favour of §15: a trial holds a card for
// the day-90 deferred charge, and a merchant who wants out needs a way to
// stop it. That way is this — the cancellation reaches Stripe, which is what
// prevents the first invoice.
func TestCancel_WhileTrialing_StopsTheDeferredCharge(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusTrialing, stringPtr("sub_live_trial"))
	trialEnd := time.Now().Add(40 * 24 * time.Hour).UTC().Truncate(time.Second)
	stripe := &recordingCanceller{periodEnd: trialEnd}

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(stripe)
	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID,
		StoreID:  row.StoreID,
		Actor:    "user:" + uuid.NewString(),
	})
	require.NoError(t, err)

	require.Equal(t, []string{"sub_live_trial"}, stripe.cancelled,
		"Stripe is what holds the deferred charge — a local-only cancel still bills them at day 90")
	assert.Equal(t, string(subscription.StatusCancelScheduled), out.Status)
	assert.Equal(t, trialEnd.Format("2006-01-02T15:04:05Z"), out.CancelsAt,
		"a cancelled trial runs to its trial end, which is the period end Stripe reports")

	var after subscription.StoreSubscription
	require.NoError(t, db.Where("id = ?", row.ID).First(&after).Error)
	assert.Equal(t, subscription.StatusCancelScheduled, after.Status)
	assert.True(t, after.CancelAtPeriodEnd)
}

// TestCancel_FromAnUncancellableStatus_Is409NotA500 keeps the guard the
// contradiction produced. The status check and the transition table are two
// separate statements of what may be cancelled and can drift apart again; a
// 409 naming the reason beats a 500 out of the state machine.
func TestCancel_FromAnUncancellableStatus_Is409NotA500(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusExpired, stringPtr("sub_live_expired"))
	stripe := &recordingCanceller{periodEnd: time.Now().Add(24 * time.Hour).UTC()}

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(stripe)
	_, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID,
		StoreID:  row.StoreID,
		Actor:    "user:" + uuid.NewString(),
	})

	require.ErrorIs(t, err, cancel.ErrNotCancellable)
	assert.Empty(t, stripe.cancelled,
		"a state the machine will refuse must not be cancelled at Stripe first")
}

type recordingMailer struct {
	template email.TemplateID
	to       string
	data     map[string]any
	calls    int
}

func (m *recordingMailer) Send(_ context.Context, template email.TemplateID, to string, data map[string]any) error {
	m.calls++
	m.template, m.to, m.data = template, to, data
	return nil
}

// TestCancel_MailsTheConfirmationWithTheEndDate: after a scheduled
// cancellation the merchant gets one email naming the date access ends.
func TestCancel_MailsTheConfirmationWithTheEndDate(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_live_mail"))
	addr := "owner@example.com"
	require.NoError(t, db.Model(&subscription.StoreSubscription{}).Where("id = ?", row.ID).Update("email", addr).Error)
	periodEnd := time.Date(2027, 1, 14, 0, 0, 0, 0, time.UTC)
	mailer := &recordingMailer{}

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).
		WithStripe(&recordingCanceller{periodEnd: periodEnd}).WithMailer(mailer)
	_, err := svc.Cancel(context.Background(), cancel.Input{TenantID: row.TenantID, StoreID: row.StoreID, Actor: "user:" + uuid.NewString()})
	require.NoError(t, err)

	require.Equal(t, 1, mailer.calls)
	assert.Equal(t, email.TemplateSubscriptionCancelled, mailer.template)
	assert.Equal(t, addr, mailer.to)
	assert.Equal(t, "14 January 2027", mailer.data["ends_on"])
}

type goneCanceller struct{ recordingCanceller }

func (g *goneCanceller) CancelAtPeriodEnd(_ context.Context, id string) (cancel.StripeState, error) {
	g.cancelled = append(g.cancelled, id)
	return cancel.StripeState{}, cancel.ErrStripeSubscriptionGone
}

// #1436: Stripe already cancelled the subscription, so the merchant's cancel
// is recorded locally instead of failing with 503. Access runs to the period
// already paid for.
func TestCancel_StripeAlreadyCancelled_CancelsLocally(t *testing.T) {
	db := testdb.NewDB(t, "store_subscriptions", "stores")

	row := seedCancellableSub(t, db, subscription.StatusActive, stringPtr("sub_gone_1"))
	paidTo := time.Now().Add(9 * 24 * time.Hour).UTC().Truncate(time.Second)
	require.NoError(t, db.Model(&subscription.StoreSubscription{}).Where("id = ?", row.ID).
		Update("current_period_end", paidTo).Error)
	stripe := &goneCanceller{}

	svc := cancel.NewService(db, subscription.NewRepository(), nil, slog.Default()).WithStripe(stripe)
	out, err := svc.Cancel(context.Background(), cancel.Input{
		TenantID: row.TenantID, StoreID: row.StoreID, Actor: "user:" + uuid.NewString(),
	})
	require.NoError(t, err)
	assert.Equal(t, string(subscription.StatusCancelScheduled), out.Status)
	assert.Equal(t, paidTo.Format("2006-01-02T15:04:05Z"), out.CancelsAt)

	var updated subscription.StoreSubscription
	require.NoError(t, db.Where("id = ?", row.ID).First(&updated).Error)
	assert.Equal(t, subscription.StatusCancelScheduled, updated.Status)
	assert.True(t, updated.CancelAtPeriodEnd)
}

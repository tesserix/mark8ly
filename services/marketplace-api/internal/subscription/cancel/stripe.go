package cancel

import (
	"context"
	"errors"
	"fmt"
	"time"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
)

// ErrStripeUnavailable is returned when a subscription that Stripe is billing
// cannot be reached or updated. The local row is left alone: a merchant who
// is told "cancelled" while Stripe keeps charging is the defect this whole
// change exists to remove, so a Stripe failure must fail the request instead.
var ErrStripeUnavailable = errors.New("cancel: stripe subscription could not be updated")

// ErrStripeNotWired is returned when the row carries a Stripe subscription id
// but no Stripe client is configured. Same reasoning as ErrStripeUnavailable:
// the only safe answer is to refuse, because the money is real and this
// process cannot stop it.
var ErrStripeNotWired = errors.New("cancel: stripe billing is not configured for a subscription Stripe is billing")

// ErrStripeSubscriptionGone: Stripe has no live subscription to schedule —
// it is missing (resource_missing) or already canceled. Nothing will be
// charged, so the cancellation is recorded locally rather than refused.
var ErrStripeSubscriptionGone = errors.New("cancel: stripe subscription already cancelled")

// StripeState is what the cancellation flow needs back from Stripe. Stripe is
// the authority on the period end — the date the merchant is told their
// access runs to — so it is read from the response rather than assumed from
// the local row, which may never have been populated.
type StripeState struct {
	CancelAtPeriodEnd bool
	CurrentPeriodEnd  time.Time // zero when Stripe reports none
	// Status is Stripe's own subscription status ("trialing", "active", …),
	// empty when unknown. It is the authority on whether a subscription is
	// still in its trial: the local trial window says when a trial WOULD end,
	// which is a different question once a merchant has converted early.
	Status string
}

// StatusTrialing is the Stripe subscription status for a subscription inside
// its trial period.
const StatusTrialing = "trialing"

// StripeCanceller is the narrow slice of the Stripe client this flow needs.
// Declared here so the dependency is optional and stubbable, the same shape
// as PromoApplier above it and trial.StripeAPI next door.
type StripeCanceller interface {
	CancelAtPeriodEnd(ctx context.Context, subscriptionID string) (StripeState, error)
	Resume(ctx context.Context, subscriptionID string) (StripeState, error)
}

// WithStripe returns a copy of the Service that schedules and reverses
// cancellations at Stripe. Passing a nil canceller leaves the Service
// unchanged — which is correct only for stores Stripe is not billing; see
// requireStripe.
func (s *Service) WithStripe(sc StripeCanceller) *Service {
	if s == nil || sc == nil {
		return s
	}
	cp := *s
	cp.stripe = sc
	return &cp
}

// StripeAdapter wraps *billingstripe.Client to satisfy StripeCanceller.
// Construct one in main.go and hand it to WithStripe.
type StripeAdapter struct{ C *billingstripe.Client }

// CancelAtPeriodEnd delegates to billingstripe.CancelAtPeriodEnd.
func (a *StripeAdapter) CancelAtPeriodEnd(ctx context.Context, subscriptionID string) (StripeState, error) {
	sub, err := billingstripe.CancelAtPeriodEnd(ctx, a.C, billingstripe.CancelAtPeriodEndParams{
		SubscriptionID: subscriptionID,
	})
	if err != nil {
		if a.gone(ctx, subscriptionID, err) {
			return StripeState{}, fmt.Errorf("%w: %v", ErrStripeSubscriptionGone, err)
		}
		return StripeState{}, err
	}
	return toStripeState(sub), nil
}

// gone reports whether err means Stripe no longer has a live subscription:
// resource_missing, or a read-back that says canceled. Stripe rejects
// updates to a canceled subscription with a generic invalid_request_error,
// hence the read.
func (a *StripeAdapter) gone(ctx context.Context, subscriptionID string, err error) bool {
	var apiErr *billingstripe.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.Code == "resource_missing" {
		return true
	}
	sub, gerr := billingstripe.GetSubscription(ctx, a.C, subscriptionID)
	return gerr == nil && sub.Status == "canceled"
}

// Resume delegates to billingstripe.ResumeSubscription.
func (a *StripeAdapter) Resume(ctx context.Context, subscriptionID string) (StripeState, error) {
	sub, err := billingstripe.ResumeSubscription(ctx, a.C, billingstripe.ResumeSubscriptionParams{
		SubscriptionID: subscriptionID,
	})
	if err != nil {
		return StripeState{}, err
	}
	return toStripeState(sub), nil
}

func toStripeState(sub *billingstripe.Subscription) StripeState {
	out := StripeState{CancelAtPeriodEnd: sub.CancelAtPeriodEnd, Status: sub.Status}
	if sub.CurrentPeriodEnd > 0 {
		out.CurrentPeriodEnd = time.Unix(sub.CurrentPeriodEnd, 0).UTC()
	}
	return out
}

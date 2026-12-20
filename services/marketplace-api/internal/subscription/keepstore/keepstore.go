// Package keepstore implements "keep your store": a trial (or expired)
// merchant adds a card to stay on Studio (the public plan, id starter). During the trial the card is taken
// by a Stripe Checkout session whose first charge is deferred to the trial
// end; after the trial it is charged at once. A store that already has a live
// Stripe subscription is sent to the billing portal instead, so a store never
// gets a second subscription.
package keepstore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/billing/trial"
	"github.com/mark8ly/marketplace-api/internal/subscription"
)

var (
	// ErrBillingCurrencyMissing: the row has no billing currency, so no price can be resolved.
	ErrBillingCurrencyMissing = errors.New("keepstore: billing currency missing")
	// ErrNotEligible: the store is paying, in dunning, or being deleted.
	ErrNotEligible = errors.New("keepstore: not eligible")
	// ErrRestoreFirst: the subscription is scheduled to cancel. A card added
	// now would bill while the row still ends at the old period end, so the
	// merchant restores the subscription instead.
	ErrRestoreFirst = errors.New("keepstore: restore the subscription first")
)

// minTrialLead is how far ahead trial_end must be; Stripe Checkout rejects
// anything under 48h, so an hour of margin is added.
const minTrialLead = 49 * time.Hour

// day is the bucket CheckoutIdempotencyKey uses (unix seconds / 86400, UTC).
const day = 24 * time.Hour

// Subscriptions is the slice of *subscription.Service the flow needs.
type Subscriptions interface {
	GetSubscription(ctx context.Context, tenantID, storeID uuid.UUID) (*subscription.StoreSubscription, error)
	EnsureStripeCustomer(ctx context.Context, tenantID, storeID uuid.UUID, email, name string) (*subscription.StoreSubscription, error)
	SetStripeCustomer(ctx context.Context, tenantID, storeID uuid.UUID, customerID string) (*subscription.StoreSubscription, error)
}

// StripeAPI is the narrow Stripe surface; StripeAdapter is the real one.
type StripeAPI interface {
	PriceIDFor(ctx context.Context, plan subscription.SubscriptionPlan, period subscription.SubscriptionPeriod, currency string, tier subscription.PriceTier) (string, error)
	CreateCheckoutSession(ctx context.Context, in billingstripe.CheckoutInput) (*billingstripe.CheckoutSession, error)
	CreatePortalSession(ctx context.Context, in billingstripe.PortalInput) (*billingstripe.PortalSession, error)
	GetSubscription(ctx context.Context, id string) (*billingstripe.Subscription, error)
	CustomerSummary(ctx context.Context, customerID string) (billingstripe.CustomerSummary, error)
	CreateCustomer(ctx context.Context, in billingstripe.CreateCustomerInput) (string, error)
}

// StripeAdapter wraps *billingstripe.Client to satisfy StripeAPI.
type StripeAdapter struct{ C *billingstripe.Client }

func (a *StripeAdapter) PriceIDFor(ctx context.Context, plan subscription.SubscriptionPlan, period subscription.SubscriptionPeriod, currency string, tier subscription.PriceTier) (string, error) {
	return billingstripe.PriceIDFor(ctx, a.C, plan, period, currency, tier)
}

func (a *StripeAdapter) CreateCheckoutSession(ctx context.Context, in billingstripe.CheckoutInput) (*billingstripe.CheckoutSession, error) {
	return billingstripe.CreateCheckoutSession(ctx, a.C, in)
}

func (a *StripeAdapter) CustomerSummary(ctx context.Context, customerID string) (billingstripe.CustomerSummary, error) {
	return billingstripe.GetCustomerSummary(ctx, a.C, customerID)
}

func (a *StripeAdapter) CreateCustomer(ctx context.Context, in billingstripe.CreateCustomerInput) (string, error) {
	cu, err := billingstripe.CreateCustomer(ctx, a.C, in)
	if err != nil {
		return "", err
	}
	return cu.ID, nil
}

func (a *StripeAdapter) CreatePortalSession(ctx context.Context, in billingstripe.PortalInput) (*billingstripe.PortalSession, error) {
	return billingstripe.CreatePortalSession(ctx, a.C, in)
}

func (a *StripeAdapter) GetSubscription(ctx context.Context, id string) (*billingstripe.Subscription, error) {
	return billingstripe.GetSubscription(ctx, a.C, id)
}

// liveStatuses are the Stripe subscription statuses the portal can still
// manage. A canceled or incomplete_expired one cannot be revived there, so
// the store gets a new Checkout instead.
var liveStatuses = map[string]bool{
	"trialing": true, "active": true, "past_due": true, "incomplete": true, "unpaid": true,
}

// Service runs the keep-store flow.
type Service struct {
	subs   Subscriptions
	stripe StripeAPI
}

func New(subs Subscriptions, stripe StripeAPI) *Service {
	return &Service{subs: subs, stripe: stripe}
}

type Input struct {
	TenantID, StoreID     uuid.UUID
	Period                subscription.SubscriptionPeriod
	Email                 string
	SuccessURL, CancelURL string
	Now                   time.Time
}

type Output struct {
	URL  string
	Kind string // "checkout" or "portal"
}

// Start returns where to send the merchant to add their card.
func (s *Service) Start(ctx context.Context, in Input) (Output, error) {
	if in.Now.IsZero() {
		in.Now = time.Now().UTC()
	}
	row, err := s.subs.GetSubscription(ctx, in.TenantID, in.StoreID)
	if err != nil {
		return Output{}, err
	}
	switch row.Status {
	case subscription.StatusActive, subscription.StatusPastDue, subscription.StatusPaymentActionRequired,
		subscription.StatusPendingHardDelete, subscription.StatusHardDeleted:
		return Output{}, ErrNotEligible
	case subscription.StatusCancelScheduled:
		return Output{}, ErrRestoreFirst
	}

	row, err = s.subs.EnsureStripeCustomer(ctx, in.TenantID, in.StoreID, in.Email, "")
	if err != nil {
		return Output{}, err
	}

	live := false
	if row.StripeSubscriptionID != nil && *row.StripeSubscriptionID != "" {
		existing, err := s.stripe.GetSubscription(ctx, *row.StripeSubscriptionID)
		if err != nil {
			return Output{}, fmt.Errorf("keepstore: read subscription: %w", err)
		}
		live = liveStatuses[existing.Status]
	}
	if live {
		ps, err := s.stripe.CreatePortalSession(ctx, billingstripe.PortalInput{
			StoreID:    in.StoreID.String(),
			CustomerID: row.StripeCustomerID,
			ReturnURL:  in.CancelURL,
			Now:        in.Now,
		})
		if err != nil {
			return Output{}, fmt.Errorf("keepstore: portal session: %w", err)
		}
		return Output{URL: ps.URL, Kind: "portal"}, nil
	}

	if row.BillingCurrency == nil || strings.TrimSpace(*row.BillingCurrency) == "" {
		return Output{}, ErrBillingCurrencyMissing
	}
	currency := strings.ToLower(strings.TrimSpace(*row.BillingCurrency))

	// Stripe locks a customer to the currency of its first invoice and then
	// refuses a checkout in any other, so a customer billed in another
	// currency (an earlier plan change, a country change) is replaced.
	cust, err := s.stripe.CustomerSummary(ctx, row.StripeCustomerID)
	if err != nil {
		return Output{}, fmt.Errorf("keepstore: read customer: %w", err)
	}
	if cust.Currency != "" && !strings.EqualFold(cust.Currency, currency) {
		newID, err := s.stripe.CreateCustomer(ctx, billingstripe.CreateCustomerInput{
			StoreID:  in.StoreID.String(),
			TenantID: in.TenantID.String(),
			Email:    cust.Email,
			Name:     cust.Name,
			Currency: currency,
		})
		if err != nil {
			return Output{}, fmt.Errorf("keepstore: replace %s customer: %w", cust.Currency, err)
		}
		if row, err = s.subs.SetStripeCustomer(ctx, in.TenantID, in.StoreID, newID); err != nil {
			return Output{}, fmt.Errorf("keepstore: record replacement customer: %w", err)
		}
	}

	priceID, err := s.stripe.PriceIDFor(ctx, subscription.PlanStarter, in.Period, currency, row.PriceTier)
	if err != nil {
		return Output{}, fmt.Errorf("keepstore: resolve price: %w", err)
	}

	sess, err := s.stripe.CreateCheckoutSession(ctx, billingstripe.CheckoutInput{
		StoreID:    in.StoreID.String(),
		TenantID:   in.TenantID.String(),
		CustomerID: row.StripeCustomerID,
		PriceID:    priceID,
		Currency:   currency,
		Plan:       string(subscription.PlanStarter),
		Period:     string(in.Period),
		SuccessURL: in.SuccessURL,
		CancelURL:  in.CancelURL,
		TrialEnd:   trialEnd(*row, in.Now),
		KeepStore:  true,
		Now:        in.Now,
	})
	if err != nil {
		return Output{}, fmt.Errorf("keepstore: checkout session: %w", err)
	}
	return Output{URL: sess.URL, Kind: "checkout"}, nil
}

// trialEnd is the unix time Stripe should first charge, or 0 to charge now.
func trialEnd(row subscription.StoreSubscription, now time.Time) int64 {
	if row.Status == subscription.StatusExpired || row.Status == subscription.StatusStoreClosed {
		return 0
	}
	ends := trial.EndsAt(row)
	if !ends.After(now) {
		return 0
	}
	// The floor depends only on the UTC day, so every retry within one
	// idempotency-key bucket sends the same trial_end; a value that moved
	// with now would make Stripe reject the retry as an idempotency_error.
	// dayStart+day+minTrialLead >= now+minTrialLead for any now in the day.
	floor := now.UTC().Truncate(day).Add(day + minTrialLead)
	if ends.Before(floor) {
		ends = floor
	}
	return ends.Unix()
}

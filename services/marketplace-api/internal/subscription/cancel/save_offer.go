package cancel

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/billing/trial"

	"github.com/mark8ly/marketplace-api/internal/promo"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// SaveOfferPromoCode is the promo code the cancellation save offer redeems:
// 20% off for 3 months, repeating (#1436).
//
// A promo_codes row whose code is exactly this string is what switches the
// save offer on, and its discount_value and max_duration_months are the terms
// the merchant is shown. mark8ly does not mint codes: rows arrive from the
// tesserix-home promo catalog through internal/billing/consolepromo (#726),
// so authoring this code is a console action. Until the row exists the offer
// is not shown (SaveOffer reports it unavailable).
const SaveOfferPromoCode = promo.SaveOfferCode

const saveOfferMsgReversalOnly = "Save offer accepted. Your subscription stays active and will not be cancelled."

// ErrSaveOfferUnavailable: the merchant accepted an offer this store does not
// have (not a paying monthly store, already used, or no promo row).
var ErrSaveOfferUnavailable = errors.New("cancel: save offer not available")

// SaveOfferTerms is whether the store is offered the save discount, and its
// terms as the promo row states them.
type SaveOfferTerms struct {
	Available  bool `json:"available"`
	PercentOff int  `json:"percent_off,omitempty"`
	Months     int  `json:"months,omitempty"`
}

// SaveOffer reports the save offer for a store: only a paying (active)
// monthly subscription that has not redeemed it, and only while the promo row
// exists with a percentage discount and a duration.
func (s *Service) SaveOffer(ctx context.Context, tenantID, storeID uuid.UUID) (SaveOfferTerms, error) {
	sub, err := s.repo.GetByStoreID(ctx, s.db, tenantID, storeID)
	if err != nil {
		return SaveOfferTerms{}, fmt.Errorf("cancel: find subscription: %w", err)
	}
	return s.saveOfferFor(ctx, sub, sub.Status), nil
}

// saveOfferFor evaluates the offer as if sub were in status. Lookup failures
// mean no offer: a merchant is never shown terms that were not read.
func (s *Service) saveOfferFor(ctx context.Context, sub *subscription.StoreSubscription, status subscription.SubscriptionStatus) SaveOfferTerms {
	if sub == nil || s.db == nil || status != subscription.StatusActive ||
		sub.SubscriptionPeriod != subscription.PeriodMonthly {
		return SaveOfferTerms{}
	}
	repo := promo.NewRepository()
	pc, err := repo.GetByCode(ctx, s.db, SaveOfferPromoCode)
	if err != nil {
		return SaveOfferTerms{}
	}
	if pc.DiscountType == nil || *pc.DiscountType != promo.DiscountTypePercentage ||
		pc.DiscountValue == nil || *pc.DiscountValue <= 0 ||
		pc.MaxDurationMonths == nil || *pc.MaxDurationMonths <= 0 {
		return SaveOfferTerms{}
	}
	if _, err := repo.GetRedemptionByStore(ctx, s.db, pc.ID, sub.StoreID); !errors.As(err, new(*apperrors.Error)) {
		return SaveOfferTerms{} // already redeemed (err == nil), or the lookup failed
	}
	if active, err := repo.HasActiveDiscount(ctx, s.db, sub.StoreID, time.Now().UTC()); err != nil || active {
		return SaveOfferTerms{} // discounts do not stack
	}
	return SaveOfferTerms{Available: true, PercentOff: *pc.DiscountValue / 100, Months: *pc.MaxDurationMonths}
}

// PromoApplier is the narrow slice of promo.Service the save offer needs.
// Declared here (rather than depending on *promo.Service) so the dependency is
// optional and stubbable; promo does not import this package, so there is no
// import cycle.
type PromoApplier interface {
	ValidateForSaveOffer(ctx context.Context, in promo.ApplyInput) (promo.ApplyOutput, error)
	ApplyPromo(ctx context.Context, in promo.ApplyInput) (promo.ApplyOutput, error)
}

// WithPromo returns a copy of the Service that attempts the save-offer discount
// through p. A Service without one behaves exactly as before, minus the false
// discount claim. Passing a nil applier leaves the Service unchanged.
func (s *Service) WithPromo(p PromoApplier) *Service {
	if s == nil || p == nil {
		return s
	}
	cp := *s
	cp.promo = p
	return &cp
}

// SaveOfferMessage returns the merchant-facing message for an accepted save
// offer. It claims the discount only when one was actually applied — the
// merchant un-cancels in reliance on this sentence, so it must never describe a
// discount that does not exist (#701) — and states the promo row's terms.
func SaveOfferMessage(terms SaveOfferTerms, discountApplied bool) string {
	if discountApplied {
		return fmt.Sprintf("Save offer accepted. You get %d%% off for the next %d months.", terms.PercentOff, terms.Months)
	}
	return saveOfferMsgReversalOnly
}

// saveOfferOutput builds the response for a completed save-offer reversal.
// `restored` is the status the subscription went back to — active, or trialing
// when the trial is still running. Whether the discount applied has no bearing
// on the reversal, which has already been committed by the time this is
// called.
func saveOfferOutput(restored subscription.SubscriptionStatus, terms SaveOfferTerms, discountApplied bool) Output {
	return Output{
		Status:       string(restored),
		SaveOfferMsg: SaveOfferMessage(terms, discountApplied),
	}
}

// applySaveOfferDiscount attempts to attach the save-offer discount and reports
// whether it was actually applied.
//
// It deliberately returns no error. The merchant asked to un-cancel and that
// has already succeeded; a discount that cannot be applied must never fail the
// reversal or surface an error to them. Every failure path is logged and
// reported as "not applied", which the message then reflects honestly.
func (s *Service) applySaveOfferDiscount(ctx context.Context, in Input, sub *subscription.StoreSubscription) bool {
	if s.promo == nil {
		s.logger.Info("cancel: save offer accepted without a promo service — no discount applied",
			"store_id", in.StoreID, "tenant_id", in.TenantID)
		return false
	}
	if sub == nil {
		s.logger.Warn("cancel: save offer accepted with no subscription loaded — no discount applied",
			"store_id", in.StoreID, "tenant_id", in.TenantID)
		return false
	}

	applyIn := promo.ApplyInput{
		TenantID:       in.TenantID,
		StoreID:        in.StoreID,
		SubscriptionID: sub.ID,
		Code:           SaveOfferPromoCode,
		MerchantEmail:  derefString(sub.Email),
		Plan:           sub.Plan,
		Period:         sub.SubscriptionPeriod,
		// The §7.4 absolute floor is computed FROM this price, so a zero
		// here rejected every priced plan out of hand — the save-offer
		// discount could never apply to a paying merchant. See
		// promo.BasePriceMinorFor.
		BasePriceMinor: promo.BasePriceMinorFor(
			sub.Plan, sub.SubscriptionPeriod, sub.PriceTier, derefString(sub.BillingCurrency)),
		Currency:             derefString(sub.BillingCurrency),
		StripeSubscriptionID: derefString(sub.StripeSubscriptionID),
		Actor:                in.Actor,
		// The save-offer code carries a discount, not trial days, so this
		// changes nothing today. It is passed because promo decides that,
		// not this call site: a code that grew a trial extension would
		// otherwise fail closed here rather than be applied (#620).
		Sub:       sub,
		SaveOffer: true,
	}

	// The store lock serialises the one-active-discount check, the Stripe
	// attach and the ledger insert against a concurrent apply-promo.
	applied := false
	run := func(*gorm.DB) error {
		if _, err := s.promo.ValidateForSaveOffer(ctx, applyIn); err != nil {
			s.logger.Info("cancel: save-offer discount not available — reversal stands, no discount claimed",
				"store_id", in.StoreID, "tenant_id", in.TenantID, "code", SaveOfferPromoCode, "err", err)
			return nil
		}
		if _, err := s.promo.ApplyPromo(ctx, applyIn); err != nil {
			s.logger.Warn("cancel: save-offer discount failed to apply — reversal stands, no discount claimed",
				"store_id", in.StoreID, "tenant_id", in.TenantID, "code", SaveOfferPromoCode, "err", err)
			return nil
		}
		applied = true
		return nil
	}
	var lockErr error
	if s.db == nil {
		// No database, so nothing to lock; saveOfferFor never offers the
		// discount without one, so only unit tests reach this.
		lockErr = run(nil)
	} else {
		lockErr = subscription.WithAdvisoryLock(ctx, s.db, in.StoreID, run)
	}
	if lockErr != nil {
		s.logger.Warn("cancel: save-offer discount not attempted — store lock failed; reversal stands",
			"store_id", in.StoreID, "tenant_id", in.TenantID, "err", lockErr)
		return false
	}
	if !applied {
		return false
	}

	s.logger.Info("cancel: save-offer discount applied",
		"store_id", in.StoreID, "tenant_id", in.TenantID, "code", SaveOfferPromoCode)
	return true
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// restoredStatus is the status a save-offer reversal returns the subscription
// to: the trial it came from while that trial is still running, otherwise
// active.
//
// Reversing a mid-trial cancellation to `active` would claim the merchant is
// paying before their first invoice. The trial reminder and expiry crons
// select on `trialing`, so they would quietly stop being told the trial was
// ending and then simply be billed — a row that corrects itself at the first
// invoice, weeks after the messages that should have preceded it.
//
// STRIPE IS THE AUTHORITY, not the local trial window. trial.EndsAt answers
// "when would this trial end" — the operator-extended date, else signup plus
// the trial length — which is a DIFFERENT question from "is this a trial".
// A merchant who added a card on day 30 converted to active while
// created_at + 90d is still sixty days away, and deciding from the window
// alone would have restored them to `trialing`: a paying subscriber demoted
// into a trial, back inside the expiry crons. Stripe's own status does not
// have that ambiguity.
//
// stripeStatus is empty for a subscription Stripe never billed — a trial that
// added no card. Those cannot have converted (conversion requires the card),
// so the local window is a sound answer for them and the only one available.
func restoredStatus(sub *subscription.StoreSubscription, stripeStatus string, now time.Time) subscription.SubscriptionStatus {
	if sub == nil {
		return subscription.StatusActive
	}
	if stripeStatus != "" {
		if stripeStatus == StatusTrialing {
			return subscription.StatusTrialing
		}
		return subscription.StatusActive
	}
	if trial.EndsAt(*sub).After(now) {
		return subscription.StatusTrialing
	}
	return subscription.StatusActive
}

package promo

import (
	"crypto/subtle"
	"strings"
	"time"

	"github.com/mark8ly/marketplace-api/internal/subscription"
)

// ValidationInput holds all the context needed to validate a promo code
// application. The submitted code is compared against the stored code using
// constant-time comparison to prevent timing-based enumeration (§7.3 pattern A).
type ValidationInput struct {
	// SubmittedCode is the raw code string from the HTTP request.
	SubmittedCode string
	// PromoCode is the row fetched from DB (looked up by code, not by this field).
	PromoCode *PromoCode
	// Now is the validation wall-clock time; injected for testability.
	Now time.Time
	// TotalRedemptions is the current global redemption count for this code.
	TotalRedemptions int
	// EmailRedemptions is the number of times the merchant's email has used this code.
	EmailRedemptions int
	// Plan is the store's current subscription plan.
	Plan subscription.SubscriptionPlan
	// Period is the store's current billing period.
	Period subscription.SubscriptionPeriod
	// BasePriceMinor is the undiscounted price in minor units (for floor check).
	BasePriceMinor int64
	// Currency is the store's billing currency (for floor check).
	Currency string
}

// ValidationRejectReason records the precise reason for audit events. It is
// the internal record and stays complete: not_found and expired remain
// separate here even though a client is told the same thing for both.
//
// It is never returned to a client as-is. PublicReasonFor (public_reason.go)
// decides what leaves the server; go through it rather than casting.
type ValidationRejectReason string

const (
	RejectReasonNotFound           ValidationRejectReason = "not_found"
	RejectReasonExpired            ValidationRejectReason = "expired"
	RejectReasonMaxRedemptions     ValidationRejectReason = "max_redemptions_reached"
	RejectReasonMaxPerEmail        ValidationRejectReason = "max_per_email_reached"
	RejectReasonWrongPlan          ValidationRejectReason = "wrong_plan"
	RejectReasonAnnualOnly         ValidationRejectReason = "annual_only"
	RejectReasonBelowFloor         ValidationRejectReason = "below_absolute_floor"
	RejectReasonCurrencyNotCovered ValidationRejectReason = "currency_not_covered"
	// RejectReasonUnknownDiscountType covers a row whose discount_type is set
	// to a value this build does not understand — only reachable via a bad
	// ingest from the console (#726). Rejecting is safer than applying no
	// discount and calling it a success.
	RejectReasonUnknownDiscountType ValidationRejectReason = "unknown_discount_type"
	// RejectReasonTrialNotExtendable covers a code that grants a trial
	// extension applied to a subscription whose trial cannot move — already
	// converted, not trialing, or already lapsed. The rule is
	// trial.Extendable's; this is only the name the promo audit trail gives
	// its refusal (#620).
	//
	// It is NOT produced by Validate: it is a fact about the subscription
	// rather than about the code, and Validate is given no subscription.
	// Service.planTrialExtension sets it.
	RejectReasonTrialNotExtendable ValidationRejectReason = "trial_not_extendable"
	// RejectReasonRedeemInBilling covers a code whose benefit cannot be
	// delivered at signup — one carrying a discount, which needs a Stripe
	// subscription that does not exist yet (#620). The code is fine; only
	// the moment is wrong. Set by the signup path, never by Validate.
	RejectReasonRedeemInBilling ValidationRejectReason = "redeem_in_billing"
	// RejectReasonDiscountAlreadyActive covers a discount code applied to a
	// store that already holds an active discount. Discounts do not stack:
	// each clears the price floor alone, two together need not. Set by the
	// service, never by Validate.
	RejectReasonDiscountAlreadyActive ValidationRejectReason = "discount_already_active"
)

// ValidationResult is returned by Validate. On success Accepted is true and
// RejectReason is empty. On failure Accepted is false and RejectReason records
// the internal reason for audit logging.
type ValidationResult struct {
	Accepted     bool
	RejectReason ValidationRejectReason
	// EffectiveMinor is the price after the discount is applied (set only on success).
	EffectiveMinor int64
}

// Validate performs constant-time code matching plus all business-rule checks
// for a promo application (§7.3). The order of checks deliberately
// runs constant-time comparison first so timing signals cannot distinguish
// "code not found" from "code found but invalid" at the HTTP layer.
func Validate(in ValidationInput) ValidationResult {
	// Constant-time comparison of submitted code vs stored code (§7.3 pattern A).
	// Even though the DB lookup is indexed (leaking length timing), the comparison
	// itself must be constant-time to prevent byte-by-byte enumeration on valid prefixes.
	storedBytes := []byte(strings.ToUpper(strings.TrimSpace(in.PromoCode.Code)))
	submittedBytes := []byte(strings.ToUpper(strings.TrimSpace(in.SubmittedCode)))
	if subtle.ConstantTimeCompare(storedBytes, submittedBytes) != 1 {
		return ValidationResult{Accepted: false, RejectReason: RejectReasonNotFound}
	}

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	// valid_from / valid_until window.
	if in.PromoCode.ValidFrom.After(now) {
		return ValidationResult{Accepted: false, RejectReason: RejectReasonExpired}
	}
	if in.PromoCode.ValidUntil != nil && now.After(*in.PromoCode.ValidUntil) {
		return ValidationResult{Accepted: false, RejectReason: RejectReasonExpired}
	}

	// Global max redemptions check.
	if in.PromoCode.MaxRedemptions != nil && in.TotalRedemptions >= *in.PromoCode.MaxRedemptions {
		return ValidationResult{Accepted: false, RejectReason: RejectReasonMaxRedemptions}
	}

	// Per-email max redemptions.
	if in.EmailRedemptions >= in.PromoCode.MaxPerEmail {
		return ValidationResult{Accepted: false, RejectReason: RejectReasonMaxPerEmail}
	}

	// Allowed plan check.
	if len(in.PromoCode.AllowedPlans) > 0 {
		planAllowed := false
		for _, p := range in.PromoCode.AllowedPlans {
			if strings.EqualFold(p, string(in.Plan)) {
				planAllowed = true
				break
			}
		}
		if !planAllowed {
			return ValidationResult{Accepted: false, RejectReason: RejectReasonWrongPlan}
		}
	}

	// Annual-only shape check.
	if in.PromoCode.AnnualOnly && in.Period != subscription.PeriodAnnual {
		return ValidationResult{Accepted: false, RejectReason: RejectReasonAnnualOnly}
	}

	// Compute effective price and run floor check.
	//
	// A console-defined code may carry NO discount at all — a
	// trial-extension-only code (#620, #726). That is not a zero discount:
	// the price is simply untouched, and the benefit is delivered elsewhere
	// (the trial extension). Treating nil as 0 here would be wrong in both
	// directions — for DiscountTypePercentage it reads as "0% off" and for
	// DiscountTypeAmount as "0 minor units off"; both are silently correct
	// arithmetic for the wrong code, and both would hide a failed ingest.
	// The DB guarantees a discount is complete when present
	// (promo_codes_discount_pair), so nil type and nil value travel together.
	effectiveMinor := in.BasePriceMinor
	if in.PromoCode.DiscountType != nil && in.PromoCode.DiscountValue != nil {
		switch *in.PromoCode.DiscountType {
		case DiscountTypePercentage:
			effectiveMinor = ComputeEffective(in.BasePriceMinor, *in.PromoCode.DiscountValue, 0)
		case DiscountTypeAmount:
			effectiveMinor = ComputeEffective(in.BasePriceMinor, 0, int64(*in.PromoCode.DiscountValue))
		default:
			// An unrecognised discount type is a data fault, not a free pass.
			// Leaving the price undiscounted here would apply nothing while
			// reporting success, so reject instead.
			return ValidationResult{Accepted: false, RejectReason: RejectReasonUnknownDiscountType}
		}
	}

	if err := CheckFloor(in.Plan, in.Currency, effectiveMinor); err != nil {
		switch err {
		case ErrCurrencyNotCovered:
			return ValidationResult{Accepted: false, RejectReason: RejectReasonCurrencyNotCovered}
		default:
			return ValidationResult{Accepted: false, RejectReason: RejectReasonBelowFloor}
		}
	}

	return ValidationResult{Accepted: true, EffectiveMinor: effectiveMinor}
}

// Package plangate — matrix.go encodes the v2.3 feature matrix (spec §9)
// as the single source of truth for plan × feature limits. Every feature
// constant and sentinel value used by callers lives here.
package plangate

import (
	"slices"
	"time"

	"github.com/mark8ly/marketplace-api/internal/subscription"
)

// Feature identifies a matrix row. String values are stable and surface in
// API responses (e.g. AllFeatureLimits), so renaming one is a breaking
// change for the frontend.
type Feature string

const (
	// Limits.
	FeatureStores           Feature = "stores"
	FeatureImagesPerProduct Feature = "images_per_product"
	// FeaturePersonalisationFields caps the fields a buyer can be asked to
	// fill in on one product (#962). Enforced at creation only, mirroring
	// FeatureImagesPerProduct: a downgrade does not retroactively break a
	// product a merchant already sells.
	//
	// It is a limit rather than a boolean because the maker this feature
	// courts is exactly who the Trial has to work for — gating
	// personalisation off the entry plan would undercut the
	// ecommerce-for-makers funnel it was built to serve.
	FeaturePersonalisationFields Feature = "personalisation_fields"
	// FeaturePersonalisationUploadMB caps one buyer-supplied image, in
	// megabytes. Shopper-driven storage spend, so unlike every other limit
	// here it is not bounded by merchant behaviour.
	FeaturePersonalisationUploadMB Feature = "personalisation_upload_mb"
	FeatureAuditRetentionDays      Feature = "audit_retention_days"
	FeatureCampaignEmailsPerMonth  Feature = "campaign_emails_per_month"
	FeatureTransactionalEmails     Feature = "transactional_emails"
	// FeatureWebhookSubscriptions caps outbound webhook subscriptions per
	// STORE (not per tenant) — #586. Dispatch fan-out is
	// `outbox rows × matching subscriptions`, so an unbounded count turns
	// one order.placed into an unbounded number of delivery rows and
	// outbound HTTP attempts against a shared db-f1-micro. Enforced at
	// creation only, mirroring FeatureImagesPerProduct: a downgrade does
	// not delete a merchant's existing subscriptions.
	FeatureWebhookSubscriptions Feature = "webhook_subscriptions"

	// Storefront.
	FeatureCustomDomain     Feature = "custom_domain"
	FeatureFullColorPalette Feature = "full_color_palette"
	FeatureAnnouncementBar  Feature = "announcement_bar"
	FeatureRemovePoweredBy  Feature = "remove_powered_by"
	FeatureCustomCSS        Feature = "custom_css"
	// FeatureCustomCodeInjection — reserved for the future head/body
	// script-injection surface. No handler accepts arbitrary <script>
	// payloads today, so the gate is a forward-compat hedge. When the
	// surface ships, add plangate.RequireFeature(FeatureCustomCodeInjection)
	// at the write handler AND ensure the render path CSPs/escapes the
	// stored value. Pro-only in the matrix.
	FeatureCustomCodeInjection Feature = "custom_code_injection"
	FeatureWhiteLabelApp       Feature = "white_label_app" // always Disabled in matrix; gated by add-on

	// Platform.
	FeatureCSVImportExport Feature = "csv_import_export"
	FeatureShippingLabels  Feature = "shipping_labels"
	FeatureReturns         Feature = "returns"
	FeatureReviews         Feature = "reviews"
	FeatureTickets         Feature = "tickets"
	FeatureGiftCards       Feature = "gift_cards"
	FeatureReadAPI         Feature = "read_api"
	FeatureFullAPI         Feature = "full_read_write_api"
	FeatureSSO             Feature = "sso"
	FeatureUptimeSLA       Feature = "uptime_sla"

	// Support.
	FeatureStandardEmailSupport Feature = "standard_email_support"
	FeaturePriorityEmailSupport Feature = "priority_email_support"
	FeatureNamedCSM             Feature = "named_csm"
)

// Sentinel values stored in the matrix. 0 (Disabled) is the zero value so an
// unset cell is implicitly disabled. Unlimited and Negotiated use negative
// ints so Limit() callers can distinguish "off" from "no cap" without an
// extra bool return.
const (
	Disabled   = 0
	Unlimited  = -1
	Negotiated = -2 // frontend renders "contact sales"
)

// allFeatures is the canonical ordered list used by AllFeatures() and the
// parity test. Keep it in sync with the const block above — the parity
// test asserts the length matches the number of constants.
var allFeatures = []Feature{
	FeatureStores,
	FeatureImagesPerProduct,
	FeaturePersonalisationFields,
	FeaturePersonalisationUploadMB,
	FeatureAuditRetentionDays,
	FeatureCampaignEmailsPerMonth,
	FeatureTransactionalEmails,
	FeatureWebhookSubscriptions,
	FeatureCustomDomain,
	FeatureFullColorPalette,
	FeatureAnnouncementBar,
	FeatureRemovePoweredBy,
	FeatureCustomCSS,
	FeatureCustomCodeInjection,
	FeatureWhiteLabelApp,
	FeatureCSVImportExport,
	FeatureShippingLabels,
	FeatureReturns,
	FeatureReviews,
	FeatureTickets,
	FeatureGiftCards,
	FeatureReadAPI,
	FeatureFullAPI,
	FeatureSSO,
	FeatureUptimeSLA,
	FeatureStandardEmailSupport,
	FeaturePriorityEmailSupport,
	FeatureNamedCSM,
}

// AllFeatures returns a defensive copy of the canonical feature list. The
// copy protects callers from accidentally mutating the package-level slice.
func AllFeatures() []Feature {
	out := make([]Feature, len(allFeatures))
	copy(out, allFeatures)
	return out
}

// AllPlans returns the plans featureMatrix actually keys on, public tier
// order first.
//
// DERIVED from the matrix, never restated. A caller that publishes "the
// plans" from a hand-written list is describing a matrix that may no
// longer exist: a plan added to or removed from featureMatrix would leave
// that list silently wrong while every one of its own tests still passed.
// The public-plan order is used only for ORDERING; membership comes from
// the matrix alone, and any matrix plan the public list does not know
// about is appended (sorted, so the output is deterministic) rather than
// dropped.
//
// subscription.PlanMarketplace is deliberately absent from the matrix —
// it is a hidden platform tier and platform routes bypass plangate — so
// it is absent here too. That is not an omission to fix: AllFeatureLimits
// would answer all-Disabled for it, which would publish "marketplace is a
// plan on which nothing is enabled" rather than "marketplace is not gated
// by this matrix".
func AllPlans() []subscription.SubscriptionPlan {
	out := make([]subscription.SubscriptionPlan, 0, len(featureMatrix))
	seen := make(map[subscription.SubscriptionPlan]bool, len(featureMatrix))
	for _, p := range subscription.AllPublicPlans() {
		if _, ok := featureMatrix[p]; ok {
			out = append(out, p)
			seen[p] = true
		}
	}

	rest := make([]subscription.SubscriptionPlan, 0)
	for p := range featureMatrix {
		if !seen[p] {
			rest = append(rest, p)
		}
	}
	slices.Sort(rest)
	return append(out, rest...)
}

type planLimits map[Feature]int

// featureMatrix encodes spec §9 verbatim. Cells that diverge from the raw
// spec text are annotated inline. Shape is map[Plan]map[Feature]int so
// reads are two map lookups (both constant-time) rather than an iteration
// over features.
//
// PlanMarketplace is intentionally absent — it's a hidden platform tier;
// platform routes bypass plangate entirely.
var featureMatrix = map[subscription.SubscriptionPlan]planLimits{
	subscription.PlanTrial: {
		FeatureStores:                  1,
		FeatureImagesPerProduct:        25,
		FeaturePersonalisationFields:   5, // matches Starter: a trial product must still save after upgrading
		FeaturePersonalisationUploadMB: 5,
		FeatureAuditRetentionDays:      90,
		FeatureCampaignEmailsPerMonth:  3_000,
		FeatureTransactionalEmails:     Unlimited, // ∞ with 100k/mo fair-use (§9)
		FeatureWebhookSubscriptions:    5,

		FeatureCustomDomain:        1,
		FeatureFullColorPalette:    1,
		FeatureAnnouncementBar:     1,
		FeatureRemovePoweredBy:     1,
		FeatureCustomCSS:           Disabled,
		FeatureCustomCodeInjection: Disabled,
		FeatureWhiteLabelApp:       Disabled, // add-on only (§9 Pro+App)

		FeatureCSVImportExport: 1,
		FeatureShippingLabels:  1,
		FeatureReturns:         1,
		FeatureReviews:         1,
		FeatureTickets:         1,
		FeatureGiftCards:       1,
		// #585 (follow-up): widened from Disabled for the same reason
		// Starter was. Webhooks ship on every plan and deliver only an
		// event name and an aggregate id, so a Trial merchant evaluating
		// an integration could receive order.placed and have no way to
		// resolve it — and would reasonably conclude webhooks are broken
		// during the exact window we are trying to convert them in.
		// The read API is consequently no longer a paid differentiator
		// on any tier; FeatureFullAPI (write) remains Pro-only.
		FeatureReadAPI:   1,
		FeatureFullAPI:   Disabled,
		FeatureSSO:       Disabled,
		FeatureUptimeSLA: Disabled,

		FeatureStandardEmailSupport: 1,
		FeaturePriorityEmailSupport: Disabled,
		FeatureNamedCSM:             Disabled,
	},
	subscription.PlanStarter: {
		FeatureStores:                  1, // one shop; more by arrangement (8 Dec 2026)
		FeatureImagesPerProduct:        25,
		FeaturePersonalisationFields:   5,
		FeaturePersonalisationUploadMB: 15,
		FeatureAuditRetentionDays:      90,
		FeatureCampaignEmailsPerMonth:  3_000, // was 15,000; Resend cost and shared reputation (8 Dec 2026)
		FeatureTransactionalEmails:     Unlimited,
		FeatureWebhookSubscriptions:    10,

		FeatureCustomDomain:        1,
		FeatureFullColorPalette:    1,
		FeatureAnnouncementBar:     1,
		FeatureRemovePoweredBy:     1,
		FeatureCustomCSS:           Disabled,
		FeatureCustomCodeInjection: Disabled,
		FeatureWhiteLabelApp:       Disabled,

		FeatureCSVImportExport: 1,
		FeatureShippingLabels:  1,
		FeatureReturns:         1,
		FeatureReviews:         1,
		FeatureTickets:         1,
		FeatureGiftCards:       1,
		// #585: widened from Disabled. Outbound webhooks (#562) ship on
		// every plan and use a notify-and-fetch payload — the delivery
		// body carries only an event name and an aggregate id, so the
		// merchant MUST call the read API to resolve it. Leaving this
		// Disabled on Starter shipped "a doorbell with the door locked":
		// a Starter merchant could register a webhook, receive
		// order.placed, and have no supported way to act on it.
		// Diverges from spec §9, deliberately — see #585 for the
		// trade-off (the read API stops being a Studio differentiator).
		FeatureReadAPI:   1,
		FeatureFullAPI:   Disabled,
		FeatureSSO:       Disabled,
		FeatureUptimeSLA: Disabled,

		FeatureStandardEmailSupport: 1,
		FeaturePriorityEmailSupport: Disabled,
		FeatureNamedCSM:             Disabled,
	},
	subscription.PlanStudio: {
		FeatureStores:                  5,
		FeatureImagesPerProduct:        50,
		FeaturePersonalisationFields:   10,
		FeaturePersonalisationUploadMB: 25,
		FeatureAuditRetentionDays:      365,
		FeatureCampaignEmailsPerMonth:  50_000,
		FeatureTransactionalEmails:     Unlimited,
		FeatureWebhookSubscriptions:    25,

		FeatureCustomDomain:        1,
		FeatureFullColorPalette:    1,
		FeatureAnnouncementBar:     1,
		FeatureRemovePoweredBy:     1,
		FeatureCustomCSS:           1,
		FeatureCustomCodeInjection: Disabled,
		FeatureWhiteLabelApp:       Disabled,

		FeatureCSVImportExport: 1,
		FeatureShippingLabels:  1,
		FeatureReturns:         1,
		FeatureReviews:         1,
		FeatureTickets:         1,
		FeatureGiftCards:       1,
		FeatureReadAPI:         1,
		FeatureFullAPI:         Disabled,
		FeatureSSO:             Disabled,
		FeatureUptimeSLA:       Disabled,

		FeatureStandardEmailSupport: 1,
		FeaturePriorityEmailSupport: Disabled,
		FeatureNamedCSM:             Disabled,
	},
	subscription.PlanPro: {
		FeatureStores:                  10,
		FeatureImagesPerProduct:        Unlimited,
		FeaturePersonalisationFields:   Unlimited,
		FeaturePersonalisationUploadMB: 50,
		FeatureAuditRetentionDays:      Unlimited, // "Forever" (§9)
		FeatureCampaignEmailsPerMonth:  Negotiated,
		FeatureTransactionalEmails:     Negotiated, // "Negotiated ceiling" (§9)
		// 100, deliberately under the ~132 subscriptions that overflowed
		// Postgres's 65535-parameter limit in the original fan-out outage
		// (#562 chunked the insert; this keeps even the top tier away from
		// the region that broke it).
		FeatureWebhookSubscriptions: 100,

		FeatureCustomDomain:        1,
		FeatureFullColorPalette:    1,
		FeatureAnnouncementBar:     1,
		FeatureRemovePoweredBy:     1,
		FeatureCustomCSS:           1,
		FeatureCustomCodeInjection: 1,
		FeatureWhiteLabelApp:       Disabled, // add-on boolean; see WhiteLabelAppEnabled()

		FeatureCSVImportExport: 1,
		FeatureShippingLabels:  1,
		FeatureReturns:         1,
		FeatureReviews:         1,
		FeatureTickets:         1,
		FeatureGiftCards:       1,
		FeatureReadAPI:         1,
		FeatureFullAPI:         1,
		FeatureSSO:             1,
		FeatureUptimeSLA:       Disabled, // add-on only (Pro + App)

		// §9: Pro drops standard support in favor of priority. CSM is add-on only.
		FeatureStandardEmailSupport: Disabled,
		FeaturePriorityEmailSupport: 1,
		FeatureNamedCSM:             Disabled,
	},
	// PlanMarketplace intentionally omitted — platform tier bypasses plangate.
}

// IsAllowed reports whether the feature is enabled (non-Disabled) for p.
// Unknown plans and unknown features both fail closed.
func IsAllowed(p subscription.SubscriptionPlan, f Feature) bool {
	limits, ok := featureMatrix[p]
	if !ok {
		return false
	}
	v, ok := limits[f]
	if !ok {
		return false
	}
	return v != Disabled
}

// Limit returns the numeric limit (or a sentinel: Disabled / Unlimited /
// Negotiated) for (p, f). Unknown (p, f) pairs return Disabled (0).
func Limit(p subscription.SubscriptionPlan, f Feature) int {
	limits, ok := featureMatrix[p]
	if !ok {
		return Disabled
	}
	return limits[f]
}

// WhiteLabelAppEnabled is the single source of truth for white-label app
// eligibility: the plan must be Pro AND the tenant must have purchased the
// add-on. The matrix deliberately keeps FeatureWhiteLabelApp disabled for
// every plan so accidental IsAllowed() calls fail closed.
func WhiteLabelAppEnabled(p subscription.SubscriptionPlan, hasAddOn bool) bool {
	return p == subscription.PlanPro && hasAddOn
}

// AllFeatureLimits returns a JSON-ready snapshot of every feature's value
// for p. Every Feature returned by AllFeatures() is represented in the
// output — unset cells surface as Disabled (0) — so frontends can iterate
// without branching on key presence.
func AllFeatureLimits(p subscription.SubscriptionPlan) map[string]int {
	limits := featureMatrix[p]
	out := make(map[string]int, len(allFeatures))
	for _, f := range allFeatures {
		if v, ok := limits[f]; ok {
			out[string(f)] = v
		} else {
			out[string(f)] = Disabled
		}
	}
	return out
}

// MinPlanForFeature returns the lowest plan that enables f. Falls back to
// PlanPro when no plan enables the feature — intentionally conservative so
// the 403 "upgrade to X" hint never points at a plan that can't satisfy it.
func MinPlanForFeature(f Feature) subscription.SubscriptionPlan {
	order := []subscription.SubscriptionPlan{
		subscription.PlanTrial,
		subscription.PlanStarter,
		subscription.PlanStudio,
		subscription.PlanPro,
	}
	for _, p := range order {
		if IsAllowed(p, f) {
			return p
		}
	}
	return subscription.PlanPro
}

// ImagesAllowed returns the image-per-product cap for a product, applying the
// Studio→Starter grandfathering rule from §11. Products created before a
// Studio→Starter change keep the Studio cap (50); products created on or
// after the change date use the Starter cap (25).
//
// Semantics:
//   - If plan is Studio or higher, or Pro: returns the matrix limit for plan (no grandfathering).
//   - If plan is Starter/Trial and lastPlanChangeAt is non-nil and productCreatedAt is
//     strictly before the change timestamp: returns 50 (grandfathered Studio cap).
//   - Otherwise: returns the matrix limit for plan (Starter=25, Trial=25).
//
// lastPlanChangeAt is the subscription.LastPlanChangeAt field, which records
// the most recent plan change. This is the single grandfathering anchor —
// products older than it inherit the previous tier's cap.
func ImagesAllowed(plan subscription.SubscriptionPlan, productCreatedAt time.Time, lastPlanChangeAt *time.Time) int {
	// Non-downgraded plans: straightforward matrix lookup.
	if plan == subscription.PlanStudio || plan == subscription.PlanPro {
		return Limit(plan, FeatureImagesPerProduct)
	}

	// On Starter/Trial, check whether the product predates the plan change.
	if lastPlanChangeAt != nil && productCreatedAt.Before(*lastPlanChangeAt) {
		// Grandfathered at the previous tier's Studio cap.
		return Limit(subscription.PlanStudio, FeatureImagesPerProduct)
	}
	return Limit(plan, FeatureImagesPerProduct)
}

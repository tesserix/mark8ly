// Package dispatch routes Stripe webhook events to per-type handlers that
// perform minimal column updates on store_subscriptions and emit audit events.
package dispatch

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/internal/billing/appaddon"
	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/metrics"
	"github.com/mark8ly/marketplace-api/internal/refund"
	"github.com/mark8ly/marketplace-api/internal/subscription/statemachine"
	"github.com/mark8ly/marketplace-api/internal/webhookevents"
)

// Handler is a function that processes a single Stripe webhook event type.
// It receives the locked transaction handle and the raw JSON payload.
type Handler func(ctx context.Context, tx *gorm.DB, raw []byte) error

// chain runs handlers in order inside the same transaction. Bails on
// first error — used by invoice.paid to sequence the generic handler
// ahead of the P15 sub-handler.
func chain(handlers ...Handler) Handler {
	return func(ctx context.Context, tx *gorm.DB, raw []byte) error {
		for _, h := range handlers {
			if err := h(ctx, tx, raw); err != nil {
				return err
			}
		}
		return nil
	}
}

// Dispatcher routes incoming webhook events to registered per-type handlers.
type Dispatcher struct {
	emitter *audit.Emitter
	emailCl email.Client // nil-safe: trial-billed confirmation email is skipped when nil
	// db is a NON-transactional handle, deliberately separate from the tx
	// passed to Dispatch. The trial-billed claim is taken at drain time,
	// after the webhook transaction has committed (see sendTrialBilled), so
	// tx is long gone by then and this is the only usable handle. Nil
	// disables the trial-billed email entirely — there is no way to make it
	// at-most-once without a claim store.
	db *gorm.DB
	// refunds reads refund_audit to tell a refund we issued from one issued
	// in the Stripe Dashboard (see handleChargeRefunded). Read-only — nothing
	// here ever writes that fraud-control table. Nil-safe: a nil repo makes
	// every refund look externally initiated.
	refunds refund.Repository
	// charges resolves a Stripe charge id to its customer so a
	// radar.early_fraud_warning can be attributed to a store. That event
	// carries a charge id and no customer, and there is no local
	// charge→store mapping, so this Stripe read is the only attribution
	// path (#704). Read-only. Nil-safe: a nil getter makes every fraud
	// warning unattributed — logged and counted, never dropped.
	charges ChargeGetter
	// defaulter promotes a keep-store checkout's card to the customer's
	// invoice default. Nil-safe: the call is skipped.
	defaulter CustomerDefaulter
	// subs reads a Stripe subscription so checkout.session.completed can
	// tell a dead stored subscription id from a live one. Nil-safe: without
	// it a different stored id is never replaced.
	subs SubscriptionGetter
	// adminURLTemplate is ADMIN_BASE_URL_TEMPLATE ("{slug}" placeholder);
	// it builds the billed email's "Go to Billing" link. Empty omits it.
	adminURLTemplate string
	skip             SkipCounter // nil-safe: skipped-send counting is optional
	sent             SentCounter // nil-safe: delivered-send counting is optional
	handlers         map[string]Handler
}

// New returns a Dispatcher with all P2/P3 handlers wired. em may be nil for
// tests that opt out of audit emission — Emitter.EmitStateTransition is a
// no-op on a nil receiver.
func New(em *audit.Emitter) *Dispatcher {
	d := &Dispatcher{emitter: em, refunds: refund.NewRepository(), handlers: map[string]Handler{}}
	// Side-effect-only handlers that don't advance status. Most are free
	// functions; customer.subscription.updated is a method because it emits
	// a period/cancel-flag transition event through d.emitter (#705).
	d.handlers["customer.subscription.updated"] = d.handleSubscriptionUpdated
	// invoice.paid runs a chain: the generic handler first (stamps
	// first_charge_at, clears hosted_invoice_url, emits trial-billed
	// confirmation email if this is the first charge), then the P15
	// white-label app sub-handler that flips has_white_label_app_add_on
	// when metadata.kind matches. Errors in either stage bail the chain.
	d.handlers["invoice.paid"] = chain(d.handleInvoicePaid, appaddon.HandleInvoicePaidForAppAddOn)
	d.handlers["customer.updated"] = handleCustomerUpdated
	d.handlers["charge.refunded"] = d.handleChargeRefunded
	d.handlers["payment_method.attached"] = handlePaymentMethodAttached
	d.handlers["payment_method.detached"] = handlePaymentMethodDetached
	// radar.early_fraud_warning is a method for the same reason
	// charge.refunded is: it emits through d.emitter, and it needs d.charges
	// to attribute the charge to a store (#704).
	//
	// Registered under BOTH real event names. Stripe has no bare
	// `radar.early_fraud_warning` event — only `.created` and `.updated` —
	// and Dispatch looks handlers up by exact EventType, so the bare key
	// this used to carry could never match anything Stripe sends. The
	// endpoint subscribed to the two suffixed names, the allowlist held the
	// bare one, and every fraud warning was stamped processed and dropped at
	// the allowlist gate without ever reaching #704's attribution.
	d.handlers["radar.early_fraud_warning.created"] = d.handleFraudWarning
	d.handlers["radar.early_fraud_warning.updated"] = d.handleFraudWarning
	// Methods — state mutations routed through statemachine.Transition.
	d.handlers["checkout.session.completed"] = d.handleCheckoutSessionCompleted
	d.handlers["customer.subscription.deleted"] = d.handleSubscriptionDeleted
	d.handlers["invoice.payment_failed"] = d.handleInvoicePaymentFailed
	d.handlers["invoice.payment_action_required"] = d.handleInvoicePaymentActionRequired
	return d
}

// HandledEventTypes returns every Stripe event type this dispatcher can
// route, sorted. It exists so that the webhook allowlist and the tests that
// exercise it are DERIVED from the handler map rather than hand-copied
// beside it: the two lists drifted apart once already (`invoice.finalized`
// handled but never allowed, `radar.early_fraud_warning` allowed under a
// name Stripe does not emit) and a copied list cannot catch that.
//
// Call it on the fully-built dispatcher. The optional builders register
// handlers too — WithReverseChargeAnnotator is what adds invoice.finalized —
// so a bare New() reports a smaller set than production runs.
func (d *Dispatcher) HandledEventTypes() []string {
	out := make([]string, 0, len(d.handlers))
	for t := range d.handlers {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// ChargeGetter reads a single Stripe charge. Narrow by design: the only
// caller is the fraud-warning handler, and the only field it needs is the
// charge's customer.
type ChargeGetter interface {
	GetCharge(ctx context.Context, id string) (*billingstripe.Charge, error)
}

// stripeChargeGetterAdapter wraps the package-level billingstripe.GetCharge
// helper into the ChargeGetter interface, mirroring
// stripeInvoiceUpdaterAdapter.
type stripeChargeGetterAdapter struct {
	client *billingstripe.Client
}

func (a *stripeChargeGetterAdapter) GetCharge(ctx context.Context, id string) (*billingstripe.Charge, error) {
	return billingstripe.GetCharge(ctx, a.client, id)
}

// WithChargeGetter wires the Stripe charge lookup used to attribute
// radar.early_fraud_warning events to a store. A nil client leaves the getter
// unset, which downgrades every fraud warning to unattributed rather than
// panicking. Tests use withChargeGetter with a stub directly.
func (d *Dispatcher) WithChargeGetter(client *billingstripe.Client) *Dispatcher {
	if client == nil {
		return d
	}
	return d.withChargeGetter(&stripeChargeGetterAdapter{client: client})
}

// withChargeGetter is the test seam for WithChargeGetter.
func (d *Dispatcher) withChargeGetter(g ChargeGetter) *Dispatcher {
	d.charges = g
	return d
}

// CustomerDefaulter sets a Stripe customer's invoice default payment method
// from the one a subscription was created with. Narrow by design: its only
// caller is the keep-store branch of checkout.session.completed.
type CustomerDefaulter interface {
	SetDefaultPaymentMethodFromSubscription(ctx context.Context, customerID, subscriptionID string) error
}

type stripeCustomerDefaulterAdapter struct {
	client *billingstripe.Client
}

func (a *stripeCustomerDefaulterAdapter) SetDefaultPaymentMethodFromSubscription(ctx context.Context, customerID, subscriptionID string) error {
	return billingstripe.SetDefaultPaymentMethodFromSubscription(ctx, a.client, customerID, subscriptionID)
}

// WithCustomerDefaulter wires the Stripe call that makes a keep-store
// checkout's card the customer's default. A nil client leaves it unset.
func (d *Dispatcher) WithCustomerDefaulter(client *billingstripe.Client) *Dispatcher {
	if client == nil {
		return d
	}
	return d.withCustomerDefaulter(&stripeCustomerDefaulterAdapter{client: client})
}

// withCustomerDefaulter is the test seam for WithCustomerDefaulter.
func (d *Dispatcher) withCustomerDefaulter(c CustomerDefaulter) *Dispatcher {
	d.defaulter = c
	return d
}

// SubscriptionGetter reads one Stripe subscription. Its only caller is
// checkout.session.completed, deciding whether a stored id is still live.
type SubscriptionGetter interface {
	GetSubscription(ctx context.Context, id string) (*billingstripe.Subscription, error)
}

type stripeSubscriptionGetterAdapter struct {
	client *billingstripe.Client
}

func (a *stripeSubscriptionGetterAdapter) GetSubscription(ctx context.Context, id string) (*billingstripe.Subscription, error) {
	return billingstripe.GetSubscription(ctx, a.client, id)
}

// WithSubscriptionGetter wires the Stripe subscription read. A nil client
// leaves it unset.
func (d *Dispatcher) WithSubscriptionGetter(client *billingstripe.Client) *Dispatcher {
	if client == nil {
		return d
	}
	return d.withSubscriptionGetter(&stripeSubscriptionGetterAdapter{client: client})
}

// withSubscriptionGetter is the test seam for WithSubscriptionGetter.
func (d *Dispatcher) withSubscriptionGetter(g SubscriptionGetter) *Dispatcher {
	d.subs = g
	return d
}

// CounterIncrementer is a one-method counter so tests can stub it.
type CounterIncrementer interface{ Inc() }

// SkipCounter counts billing emails deliberately not sent, labeled by
// template and reason. Mirrors dunning.SkipCounter and lifecycle.SkipCounter
// so main can feed all three from metrics.BillingEmailsSkippedTotal.
type SkipCounter interface {
	WithTemplateReason(template, reason string) CounterIncrementer
}

// SentCounter counts billing emails actually delivered, labeled by template.
type SentCounter interface {
	WithTemplate(template string) CounterIncrementer
}

// WithDB attaches a non-transactional database handle used to claim a
// billing_email_sends row immediately before the trial-billed confirmation is
// sent. It must NOT be the webhook transaction: claim and send both run after
// that transaction has committed, when its handle is no longer usable.
func (d *Dispatcher) WithDB(conn *gorm.DB) *Dispatcher {
	d.db = conn
	return d
}

// WithSkipCounter attaches the counter for trial-billed emails deliberately
// not sent. Optional.
func (d *Dispatcher) WithSkipCounter(c SkipCounter) *Dispatcher {
	d.skip = c
	return d
}

// WithSentCounter attaches the counter for trial-billed emails delivered.
// Optional.
func (d *Dispatcher) WithSentCounter(c SentCounter) *Dispatcher {
	d.sent = c
	return d
}

// WithAdminURLTemplate sets the admin base URL template used to link the
// trial-billed email to Settings -> Billing. Empty omits the link.
func (d *Dispatcher) WithAdminURLTemplate(tmpl string) *Dispatcher {
	d.adminURLTemplate = tmpl
	return d
}

// WithEmail attaches an email.Client so the dispatcher can emit the
// trial-billed confirmation email on the first successful invoice charge.
// emailCl may be nil — the send is then skipped without affecting other
// invoice.paid side effects. WithDB must be called too; without a claim
// store the send is skipped.
func (d *Dispatcher) WithEmail(c email.Client) *Dispatcher {
	d.emailCl = c
	return d
}

// Dispatch routes e to the handler registered for e.EventType. The caller
// already holds pg_advisory_xact_lock on the store, and tx is that locked
// transaction's handle.
//
// On each invocation the handler latency is observed on
// metrics.Subscription.StripeWebhookProcessingDuration and, when the handler
// returns a non-nil error, metrics.Subscription.StripeWebhookFailedTotal is
// incremented with a classified reason.
func (d *Dispatcher) Dispatch(ctx context.Context, tx *gorm.DB, e webhookevents.StripeWebhookEvent) error {
	h, ok := d.handlers[e.EventType]
	if !ok {
		return fmt.Errorf("dispatch: no handler for %s", e.EventType)
	}

	start := time.Now()
	err := h(ctx, tx, []byte(e.Payload))
	durationSecs := time.Since(start).Seconds()

	if metrics.Subscription != nil {
		statusLabel := "ok"
		if err != nil {
			statusLabel = "error"
		}
		metrics.Subscription.StripeWebhookProcessingDuration.
			WithLabelValues(e.EventType, statusLabel).Observe(durationSecs)

		if err != nil {
			metrics.Subscription.StripeWebhookFailedTotal.
				WithLabelValues(e.EventType, classifyWebhookErr(err)).Inc()
		}
	}

	return err
}

// classifyWebhookErr maps a handler error to a short label suitable for the
// stripe_webhook_failed_total counter. The label vocabulary must stay small and
// stable so dashboards can reference fixed values.
func classifyWebhookErr(err error) string {
	if errors.Is(err, statemachine.ErrCASConflict) {
		return "cas_conflict"
	}
	if errors.Is(err, statemachine.ErrInvalidTransition) {
		return "invalid_transition"
	}
	var apiErr *billingstripe.APIError
	if errors.As(err, &apiErr) {
		return "stripe_api"
	}
	// Heuristic: GORM / pgx errors tend to contain "sql" or "pq" in the chain.
	// Use a simple string check rather than importing internal pgx types.
	msg := err.Error()
	if len(msg) > 0 {
		for _, token := range []string{"sql:", "pq:", "ERROR:", "pgconn"} {
			if containsSubstring(msg, token) {
				return "db"
			}
		}
	}
	return "unknown"
}

// containsSubstring is a minimal helper to avoid importing strings in the
// package-level function — kept package-private.
func containsSubstring(s, sub string) bool {
	if len(sub) > len(s) {
		return false
	}
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

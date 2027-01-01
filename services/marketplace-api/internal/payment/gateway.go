// Package payment defines the payment gateway provider abstraction.
// Concrete implementations (Stripe, Razorpay, PayPal) live in
// separate files and are wired in P2.
package payment

import (
	"context"

	"github.com/shopspring/decimal"
)

// Gateway is the interface every payment provider must implement.
type Gateway interface {
	CreateIntent(ctx context.Context, in CreateIntentInput) (*Intent, error)
	CapturePayment(ctx context.Context, captureID string) (*Capture, error)
	RefundPayment(ctx context.Context, in RefundInput) (*Refund, error)
	VerifyWebhook(ctx context.Context, payload []byte, signature string) (*WebhookEvent, error)
	ProviderName() string
	SupportedCountries() []string
}

// CheckoutGateway is an optional capability interface for providers
// that can host their own payment page (Stripe Checkout, Razorpay hosted
// checkout). The storefront gift-card purchase flow uses this to avoid
// embedding provider-specific JS; the customer is redirected to the
// provider's page, pays, and is redirected back.
//
// Not every provider implements this — use type assertion at call sites.
type CheckoutGateway interface {
	CreateCheckoutSession(ctx context.Context, in CreateCheckoutSessionInput) (*CheckoutSession, error)
}

// OrderStatusGateway is an optional capability interface for providers whose
// client SDK returns no signed payment receipt. Razorpay Checkout hands the
// browser an HMAC of order_id|payment_id that the server re-derives (see
// handlers/storefront/payment_verify.go); a gateway whose SDK returns nothing
// signed at all, so the only authority on "did this actually get paid" is the
// provider itself. Polling here is a STRONGER gate than the Razorpay path, not
// a weaker one — it never trusts a client-supplied value — but it means the
// confirm flow has to ask the gateway rather than verify a signature.
//
// Not every provider implements this — use type assertion at call sites.
type OrderStatusGateway interface {
	// FetchOrderPayment returns the captured payment on a provider-side order,
	// or (nil, nil) when the order exists but nothing has been captured yet.
	// providerOrderID is the id CreateIntent submitted, which for order-scoped
	// providers is our own order id (see RefundInput.OrderID).
	FetchOrderPayment(ctx context.Context, providerOrderID string) (*OrderPayment, error)
}

// OrderPayment is a captured provider-side payment as reported by a status
// poll. Status is already normalized to the same vocabulary WebhookEvent
// uses, so a confirm handler and a webhook handler can share one code path.
type OrderPayment struct {
	ProviderPaymentID string
	// ReferenceID is our own order id as the provider stored it, for a
	// provider whose order id is its own (PayPal's custom_id).
	ReferenceID   string
	Status        string // "payment.succeeded" | "payment.failed" | "payment.pending"
	PaymentMethod string
	Amount        decimal.Decimal
	CurrencyCode  string
}

// CreateCheckoutSessionInput describes a hosted checkout session.
type CreateCheckoutSessionInput struct {
	ReferenceID   string // our internal id (e.g. gift card uuid) — passed as metadata
	Amount        decimal.Decimal
	CurrencyCode  string
	CustomerEmail string
	Description   string
	Name          string            // short product-style label shown on the hosted page
	SuccessURL    string            // where the provider redirects on success (may include {CHECKOUT_SESSION_ID})
	CancelURL     string            // where the provider redirects on cancel
	Metadata      map[string]string // arbitrary metadata (surfaced on webhook)
}

// CheckoutSession is what a hosted-checkout provider returns.
type CheckoutSession struct {
	ID  string // provider-side session id (webhook idempotency key)
	URL string // public URL to redirect the customer to
}

// CreateIntentInput describes what the checkout handler sends to the
// payment provider to initiate a payment.
type CreateIntentInput struct {
	OrderID       string
	Amount        decimal.Decimal
	CurrencyCode  string
	CustomerEmail string
	// CustomerName and CustomerPhone are optional for Stripe/Razorpay/PayPal
	// but customer_phone is MANDATORY at some UPI gateways — it is what intent
	// keys off, so a blank one fails order creation outright rather than
	// degrading to a card-only checkout.
	CustomerName  string
	CustomerPhone string
	Description   string
	Metadata      map[string]string
}

// Intent is the provider's response to CreateIntent. ClientToken is the
// value the storefront JS SDK needs: Stripe's client_secret, Razorpay's
// order_id, or PayPal's approval_url.
type Intent struct {
	ProviderIntentID string
	ClientToken      string
	Status           string
}

// Capture represents a successful payment capture confirmation.
type Capture struct {
	ProviderPaymentID string
	Status            string
	PaymentMethod     string
}

// RefundInput describes a refund request.
type RefundInput struct {
	ProviderPaymentID string
	// OrderID is OUR internal order id. Stripe, Razorpay and PayPal refund
	// against ProviderPaymentID and ignore this field; an order-scoped gateway
	// by order (POST /pg/orders/{order_id}/refunds) with no payment-level
	// endpoint, so it needs the provider-side order id. The two always agree
	// because such a gateway's CreateIntent submits this same value as its
	// order_id — that is what makes its refund resolvable from the ledger.
	OrderID        string
	Amount         decimal.Decimal
	CurrencyCode   string
	Reason         string
	IdempotencyKey string // provider idempotency key; retries with the same key never double-refund
}

// Refund is the provider's response to a refund request.
type Refund struct {
	ProviderRefundID string
	Status           string
	Amount           decimal.Decimal
}

// WebhookEvent is the normalized event parsed from a provider webhook
// callback. The handler uses ProviderEventID for idempotency.
type WebhookEvent struct {
	ProviderEventID string
	EventType       string // "payment.succeeded", "payment.failed", "refund.succeeded", "checkout.completed"
	OrderID         string
	// Arbitrary provider metadata surfaced to the handler. For Stripe
	// Checkout sessions + PaymentIntents, we propagate the `metadata`
	// map so downstream handlers (gift card webhook, etc.) can correlate
	// via custom keys like `gift_card_id`.
	Metadata map[string]string
	// ProviderPaymentID is the payment intent / charge id (Stripe) or
	// equivalent — useful when the event originated from a session and
	// the caller needs to record the settled payment intent separately.
	ProviderPaymentID string
	// SessionID is the provider hosted-checkout session id (Stripe
	// checkout.session.*). Empty for direct intent events.
	SessionID     string
	Amount        decimal.Decimal
	CurrencyCode  string
	PaymentMethod string
	RawPayload    []byte

	// Refund carries the amount breakdown of a "refund.succeeded" event.
	//
	// NIL MEANS UNKNOWN, NOT FULL. Providers that cannot report the
	// breakdown leave this nil, and a caller that needs to distinguish a
	// partial refund from a full one MUST refuse to act rather than assume.
	// Assuming "full" here is exactly how a $10 refund destroys a $100
	// gift card.
	Refund *RefundDetail
}

// RefundDetail is the amount breakdown of a refund event, in MAJOR currency
// units (the domain's decimal), already converted from whatever minor-unit
// representation the provider used.
type RefundDetail struct {
	// RefundedTotal is the CUMULATIVE value refunded against the original
	// payment so far — not just this one refund. Stripe's
	// `charge.amount_refunded` is cumulative and this mirrors it
	// deliberately: a running total makes sequential partial refunds
	// accumulate exactly once each, and makes a redelivered webhook a
	// no-op for any consumer that stores what it has already applied.
	RefundedTotal decimal.Decimal

	// OriginalTotal is the full value of the payment being refunded.
	OriginalTotal decimal.Decimal

	// Full reports that the entire original payment has now been refunded
	// (RefundedTotal >= OriginalTotal). Consumers that void or cancel
	// something on refund must gate on this, never on the mere arrival of
	// a refund event.
	Full bool
}

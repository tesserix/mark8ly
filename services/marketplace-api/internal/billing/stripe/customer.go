package stripe

import (
	"context"
	"errors"
	"net/http"
	"strings"

	sdk "github.com/stripe/stripe-go/v82"
)

type Customer struct {
	ID       string            `json:"id"`
	Email    string            `json:"email"`
	Metadata map[string]string `json:"metadata"`
}

type CreateCustomerInput struct {
	StoreID  string
	TenantID string
	Email    string
	Name     string
	Country  string // ISO 3166 alpha-2
	// Currency only scopes the idempotency key: a customer replacing one Stripe
	// has locked to another currency must not replay that customer.
	Currency string
}

func CreateCustomer(ctx context.Context, c *Client, in CreateCustomerInput) (*Customer, error) {
	params := &sdk.CustomerCreateParams{}
	params.Context = ctx
	key := CustomerIdempotencyKey(in.StoreID, in.Email, in.Name, in.Country)
	if in.Currency != "" {
		key += ":" + strings.ToLower(in.Currency)
	}
	params.IdempotencyKey = sdk.String(key)
	if in.Email != "" {
		params.Email = sdk.String(in.Email)
	}
	if in.Name != "" {
		params.Name = sdk.String(in.Name)
	}
	if in.Country != "" {
		params.Address = &sdk.AddressParams{Country: sdk.String(in.Country)}
	}
	params.AddMetadata("store_id", in.StoreID)
	params.AddMetadata("tenant_id", in.TenantID)

	cu, err := c.sdk.V1Customers.Create(ctx, params)
	if err != nil {
		return nil, toAPIError(err)
	}
	return &Customer{
		ID:       cu.ID,
		Email:    cu.Email,
		Metadata: cu.Metadata,
	}, nil
}

// DeleteCustomer permanently deletes a Stripe customer. This is irreversible
// and is only called as part of the hard-delete pipeline (§15.2 — 150-day step).
//
// PaymentMethodSummary captures the card-brand + last4 (or Link email)
// surfaced to the billing page. Empty Type + Brand means no PM on file.
// For Type="card" the UI renders "<Brand> ending in ···· <Last4>".
// For Type="link" Last4 holds the Link account email (for display only).
type PaymentMethodSummary struct {
	Type  string // "card" | "link" | "" (none)
	Brand string // card brand (visa/mastercard/...) or "link"
	Last4 string // card last-4 digits, or Link account email for Type=link
}

// GetCustomerDefaultPaymentMethod returns a summary of the customer's current
// billing method. Prefers invoice_settings.default_payment_method; falls back
// to the most recently attached PaymentMethod of any type so portal-added
// methods surface even when Stripe hasn't promoted them to default yet.
//
// Handles both card and Stripe Link payment methods. Missing PM is not an
// error — returns (PaymentMethodSummary{}, false, nil).
func GetCustomerDefaultPaymentMethod(ctx context.Context, c *Client, customerID string) (PaymentMethodSummary, bool, error) {
	if customerID == "" {
		return PaymentMethodSummary{}, false, nil
	}

	cuParams := &sdk.CustomerRetrieveParams{}
	cuParams.Context = ctx
	cuParams.AddExpand("invoice_settings.default_payment_method")
	cu, err := c.sdk.V1Customers.Retrieve(ctx, customerID, cuParams)
	if err != nil {
		return PaymentMethodSummary{}, false, toAPIError(err)
	}
	if cu != nil && cu.InvoiceSettings != nil && cu.InvoiceSettings.DefaultPaymentMethod != nil {
		if sum, ok := summariseSDKPaymentMethod(cu.InvoiceSettings.DefaultPaymentMethod); ok {
			return sum, true, nil
		}
	}

	// Fallback — list attached payment methods of any type and take the
	// first. Stripe Link PMs don't get listed under type=card, so don't
	// filter by type.
	listParams := &sdk.PaymentMethodListParams{
		Customer: sdk.String(customerID),
	}
	listParams.Context = ctx
	listParams.Limit = sdk.Int64(5)
	for pm, err := range c.sdk.V1PaymentMethods.List(ctx, listParams) {
		if err != nil {
			return PaymentMethodSummary{}, false, toAPIError(err)
		}
		if pm == nil {
			continue
		}
		if sum, ok := summariseSDKPaymentMethod(pm); ok {
			return sum, true, nil
		}
	}
	return PaymentMethodSummary{}, false, nil
}

func summariseSDKPaymentMethod(pm *sdk.PaymentMethod) (PaymentMethodSummary, bool) {
	if pm == nil {
		return PaymentMethodSummary{}, false
	}
	switch string(pm.Type) {
	case "card":
		if pm.Card != nil {
			return PaymentMethodSummary{
				Type:  "card",
				Brand: string(pm.Card.Brand),
				Last4: pm.Card.Last4,
			}, true
		}
	case "link":
		email := ""
		if pm.Link != nil {
			email = pm.Link.Email
		}
		return PaymentMethodSummary{
			Type:  "link",
			Brand: "link",
			Last4: email,
		}, true
	}
	return PaymentMethodSummary{}, false
}

// GetCustomerEmail returns the billing address Stripe holds for a customer,
// or "" when the customer has none. Used by cmd/backfill-email to populate
// store_subscriptions.email for rows predating migration 104 (#381).
//
// An empty customerID is not an error — it means the subscription was never
// bootstrapped against Stripe, which the caller skips.
func GetCustomerEmail(ctx context.Context, c *Client, customerID string) (string, error) {
	if customerID == "" {
		return "", nil
	}
	params := &sdk.CustomerRetrieveParams{}
	params.Context = ctx
	cu, err := c.sdk.V1Customers.Retrieve(ctx, customerID, params)
	if err != nil {
		return "", toAPIError(err)
	}
	if cu == nil {
		return "", nil
	}
	return cu.Email, nil
}

// Idempotent: if the customer is already deleted in Stripe (HTTP 404), the
// error is treated as a no-op success so the caller can safely retry.
func DeleteCustomer(ctx context.Context, c *Client, customerID string) error {
	_, err := c.sdk.V1Customers.Delete(ctx, customerID, nil)
	if err != nil {
		var se *sdk.Error
		if errors.As(err, &se) && se.HTTPStatusCode == http.StatusNotFound {
			// Already deleted — idempotent success.
			return nil
		}
		return toAPIError(err)
	}
	return nil
}

// SetDefaultPaymentMethodFromSubscription makes the payment method a
// subscription was created with the customer's invoice default, so later
// invoices (and the "card on file" check) find it. A subscription with no
// default payment method is a no-op, not an error.
func SetDefaultPaymentMethodFromSubscription(ctx context.Context, c *Client, customerID, subscriptionID string) error {
	s, err := c.sdk.V1Subscriptions.Retrieve(ctx, subscriptionID, nil)
	if err != nil {
		return toAPIError(err)
	}
	if s.DefaultPaymentMethod == nil || s.DefaultPaymentMethod.ID == "" {
		return nil
	}
	params := &sdk.CustomerUpdateParams{
		InvoiceSettings: &sdk.CustomerUpdateInvoiceSettingsParams{
			DefaultPaymentMethod: sdk.String(s.DefaultPaymentMethod.ID),
		},
	}
	params.Context = ctx
	if _, err := c.sdk.V1Customers.Update(ctx, customerID, params); err != nil {
		return toAPIError(err)
	}
	return nil
}

// CustomerSummary is what Add card needs from an existing customer: the
// currency Stripe has locked it to ("" until its first invoice) and the
// details to carry over if it has to be replaced.
type CustomerSummary struct {
	Currency string
	Email    string
	Name     string
}

// GetCustomerSummary reads a customer's currency, email and name.
func GetCustomerSummary(ctx context.Context, c *Client, customerID string) (CustomerSummary, error) {
	params := &sdk.CustomerRetrieveParams{}
	params.Context = ctx
	cu, err := c.sdk.V1Customers.Retrieve(ctx, customerID, params)
	if err != nil {
		return CustomerSummary{}, toAPIError(err)
	}
	return CustomerSummary{Currency: string(cu.Currency), Email: cu.Email, Name: cu.Name}, nil
}

// UpdateCustomerEmail changes only the email Stripe holds for a customer:
// invoices and receipts go there. Used when store ownership moves (#1699).
func UpdateCustomerEmail(ctx context.Context, c *Client, customerID, email string) error {
	params := &sdk.CustomerUpdateParams{Email: sdk.String(email)}
	params.Context = ctx
	if _, err := c.sdk.V1Customers.Update(ctx, customerID, params); err != nil {
		return toAPIError(err)
	}
	return nil
}

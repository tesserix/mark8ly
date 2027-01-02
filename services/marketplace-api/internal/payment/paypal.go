package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

const (
	paypalLiveURL    = "https://api-m.paypal.com"
	paypalSandboxURL = "https://api-m.sandbox.paypal.com"
)

// PayPalGateway implements Gateway for PayPal using the REST API v2.
type PayPalGateway struct {
	apiKey    string // client ID
	secretKey string // client secret
	mode      string
	baseURL   string
	client    *http.Client

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
}

// NewPayPalGateway returns a PayPal Gateway ready for use.
func NewPayPalGateway(apiKey, secretKey, mode string) *PayPalGateway {
	base := paypalLiveURL
	if mode == "test" {
		base = paypalSandboxURL
	}
	return &PayPalGateway{
		apiKey:    apiKey,
		secretKey: secretKey,
		mode:      mode,
		baseURL:   base,
		client:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *PayPalGateway) ProviderName() string { return "paypal" }

// WithBaseURL points the gateway at another PayPal host (tests).
func (p *PayPalGateway) WithBaseURL(u string) *PayPalGateway {
	p.baseURL = u
	return p
}

// SupportedCountries lists the store countries PayPal is offered in. India is
// left out on purpose: PayPal stopped domestic payments for Indian merchants in
// 2021. Keep in step with the payment_providers column (migration 000227).
func (p *PayPalGateway) SupportedCountries() []string {
	return []string{"AU", "CA", "DE", "ES", "FR", "GB", "IE", "IT", "NL", "NZ", "US"}
}

// CreateIntent is not supported: a PayPal buyer approves on PayPal's own page,
// which needs the return URLs only CreateCheckoutSession carries. Checkout
// takes that path for every CheckoutGateway (checkout_ext.createPaymentIntent).
func (p *PayPalGateway) CreateIntent(context.Context, CreateIntentInput) (*Intent, error) {
	return nil, fmt.Errorf("paypal: checkout needs return URLs; use CreateCheckoutSession")
}

// CreateCheckoutSession creates a PayPal order the buyer approves on PayPal,
// returning the approval URL. PayPal sends the buyer back to SuccessURL; the
// order page then calls FetchOrderPayment, which captures the money.
// custom_id carries our order id so every later lookup maps back to it.
func (p *PayPalGateway) CreateCheckoutSession(ctx context.Context, in CreateCheckoutSessionInput) (*CheckoutSession, error) {
	currency := strings.ToUpper(in.CurrencyCode)
	experience := map[string]any{
		"return_url":          in.SuccessURL,
		"cancel_url":          in.CancelURL,
		"user_action":         "PAY_NOW",
		"shipping_preference": "NO_SHIPPING", // the address was taken at our checkout
	}
	source := map[string]any{"experience_context": experience}
	if in.CustomerEmail != "" {
		source["email_address"] = in.CustomerEmail
	}
	body := map[string]any{
		"intent": "CAPTURE",
		"purchase_units": []any{map[string]any{
			"reference_id": in.ReferenceID,
			"custom_id":    in.ReferenceID,
			"description":  in.Description,
			"amount": map[string]string{
				"currency_code": currency,
				"value":         in.Amount.StringFixed(currencyExponent(currency)),
			},
		}},
		"payment_source": map[string]any{"paypal": source},
	}
	var out struct {
		ID    string `json:"id"`
		Links []struct {
			Href string `json:"href"`
			Rel  string `json:"rel"`
		} `json:"links"`
	}
	if _, err := p.call(ctx, http.MethodPost, "/v2/checkout/orders", body, "order-"+in.ReferenceID, &out); err != nil {
		return nil, fmt.Errorf("paypal: create order: %w", err)
	}
	for _, l := range out.Links {
		if l.Rel == "payer-action" || l.Rel == "approve" {
			return &CheckoutSession{ID: out.ID, URL: l.Href}, nil
		}
	}
	return nil, fmt.Errorf("paypal: create order %s: no approval link", out.ID)
}

// FetchOrderPayment reads a PayPal order and, when the buyer has approved it,
// captures it. It returns nil, nil while nothing has been captured. Capturing
// is idempotent (PayPal-Request-Id), and a capture that lost a race with
// another caller is resolved by reading the order back.
func (p *PayPalGateway) FetchOrderPayment(ctx context.Context, paypalOrderID string) (*OrderPayment, error) {
	path := "/v2/checkout/orders/" + url.PathEscape(paypalOrderID)
	var ord paypalOrder
	if _, err := p.call(ctx, http.MethodGet, path, nil, "", &ord); err != nil {
		return nil, fmt.Errorf("paypal: get order: %w", err)
	}
	if ord.Status == "APPROVED" {
		status, err := p.call(ctx, http.MethodPost, path+"/capture", nil, "capture-"+paypalOrderID, &ord)
		// 422: another caller captured first. A success without the capture in
		// it: PayPal sent its minimal reply. Either way, read the order back.
		if status == http.StatusUnprocessableEntity || (err == nil && ord.payment() == nil) {
			ord = paypalOrder{}
			_, err = p.call(ctx, http.MethodGet, path, nil, "", &ord)
		}
		if err != nil {
			return nil, fmt.Errorf("paypal: capture order: %w", err)
		}
	}
	return ord.payment(), nil
}

// CapturePayment captures an approved PayPal order by its order id.
func (p *PayPalGateway) CapturePayment(ctx context.Context, paypalOrderID string) (*Capture, error) {
	op, err := p.FetchOrderPayment(ctx, paypalOrderID)
	if err != nil {
		return nil, err
	}
	if op == nil {
		return nil, fmt.Errorf("paypal: order %s is not approved", paypalOrderID)
	}
	return &Capture{ProviderPaymentID: op.ProviderPaymentID, Status: op.Status, PaymentMethod: "paypal"}, nil
}

// RefundPayment refunds a captured payment via POST /v2/payments/captures/:id/refund.
func (p *PayPalGateway) RefundPayment(ctx context.Context, in RefundInput) (*Refund, error) {
	token, err := p.ensureAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("paypal: refund payment: auth: %w", err)
	}

	currency := in.CurrencyCode
	if currency == "" {
		currency = "USD"
	}
	refundBody := map[string]any{
		"amount": map[string]string{
			"currency_code": strings.ToUpper(currency),
			// PayPal requires the value's decimal places to match the
			// currency's exponent — "1000" for JPY, "10.00" for USD,
			// "10.000" for KWD. StringFixed(2) unconditionally 422s on
			// zero-decimal currencies.
			"value": in.Amount.StringFixed(currencyExponent(currency)),
		},
	}
	// PayPal rejects an empty note_to_payer (INVALID_STRING_LENGTH).
	if in.Reason != "" {
		refundBody["note_to_payer"] = in.Reason
	}

	payload, err := json.Marshal(refundBody)
	if err != nil {
		return nil, fmt.Errorf("paypal: refund payment: marshal: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v2/payments/captures/%s/refund", p.baseURL, in.ProviderPaymentID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("paypal: refund payment: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	if in.IdempotencyKey != "" {
		req.Header.Set("PayPal-Request-Id", in.IdempotencyKey)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("paypal: refund payment: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("paypal: refund payment: read body: %w", err)
	}

	if resp.StatusCode != http.StatusCreated {
		return nil, &GatewayError{Provider: "paypal", StatusCode: resp.StatusCode, Body: string(body)}
	}

	var result struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Amount struct {
			Value string `json:"value"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("paypal: refund payment: decode: %w", err)
	}

	refundedAmount, _ := decimal.NewFromString(result.Amount.Value)

	return &Refund{
		ProviderRefundID: result.ID,
		Status:           result.Status,
		Amount:           refundedAmount,
	}, nil
}

// paypalOrderEvents are the webhook events that concern a payment, and where
// each one keeps the PayPal order id.
var paypalOrderEvents = map[string]bool{
	"CHECKOUT.ORDER.APPROVED":   true, // resource is the order
	"CHECKOUT.ORDER.COMPLETED":  true,
	"PAYMENT.CAPTURE.COMPLETED": false, // resource is a capture
	"PAYMENT.CAPTURE.PENDING":   false,
	"PAYMENT.CAPTURE.DENIED":    false,
	"PAYMENT.CAPTURE.DECLINED":  false,
}

// VerifyWebhook trusts nothing in the body but the event and order ids: it
// reads the order back from PayPal with the store's own credentials (capturing
// it if the buyer approved and nobody has yet) and builds the event from that.
// A forged event can at worst make us ask PayPal about an order. This needs no
// webhook id from the seller, so signature is unused.
func (p *PayPalGateway) VerifyWebhook(ctx context.Context, payload []byte, _ string) (*WebhookEvent, error) {
	var ev struct {
		ID        string `json:"id"`
		EventType string `json:"event_type"`
		Resource  struct {
			ID                string `json:"id"`
			SupplementaryData struct {
				RelatedIDs struct {
					OrderID string `json:"order_id"`
				} `json:"related_ids"`
			} `json:"supplementary_data"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return nil, fmt.Errorf("paypal: webhook: decode: %w", err)
	}
	if ev.ID == "" {
		return nil, fmt.Errorf("paypal: webhook: no event id")
	}
	isOrder, ok := paypalOrderEvents[ev.EventType]
	if !ok {
		// Refunds are recorded from the refund API's own reply.
		return &WebhookEvent{ProviderEventID: ev.ID, EventType: ev.EventType, PaymentMethod: "paypal"}, nil
	}
	orderID := ev.Resource.SupplementaryData.RelatedIDs.OrderID
	if isOrder {
		orderID = ev.Resource.ID
	}
	if orderID == "" {
		return nil, fmt.Errorf("paypal: webhook %s: no order id", ev.ID)
	}
	op, err := p.FetchOrderPayment(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("paypal: webhook %s: %w", ev.ID, err)
	}
	if op == nil {
		return &WebhookEvent{ProviderEventID: ev.ID, EventType: "payment.pending", PaymentMethod: "paypal"}, nil
	}
	return &WebhookEvent{
		ProviderEventID:   ev.ID,
		EventType:         op.Status,
		OrderID:           op.ReferenceID,
		ProviderPaymentID: op.ProviderPaymentID,
		Amount:            op.Amount,
		CurrencyCode:      op.CurrencyCode,
		PaymentMethod:     "paypal",
		RawPayload:        payload,
	}, nil
}

// call sends a JSON request and decodes a 2xx reply into out. It returns the
// HTTP status so callers can act on a specific refusal.
func (p *PayPalGateway) call(ctx context.Context, method, path string, body any, requestID string, out any) (int, error) {
	token, err := p.ensureAccessToken(ctx)
	if err != nil {
		return 0, fmt.Errorf("auth: %w", err)
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	if requestID != "" {
		req.Header.Set("PayPal-Request-Id", requestID)
	}
	req.Header.Set("Prefer", "return=representation")
	resp, err := p.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.StatusCode, &GatewayError{Provider: "paypal", StatusCode: resp.StatusCode, Body: string(respBody)}
	}
	if out != nil {
		if err := json.Unmarshal(respBody, out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode: %w", err)
		}
	}
	return resp.StatusCode, nil
}

// CheckKeys asks PayPal for a token with the client id and secret. A 401
// (wrong keys, or sandbox keys in live mode and vice versa) is ErrKeysRejected.
func (p *PayPalGateway) CheckKeys(ctx context.Context) error {
	_, err := p.ensureAccessToken(ctx)
	var ge *GatewayError
	if errors.As(err, &ge) && ge.StatusCode == http.StatusUnauthorized {
		return ErrKeysRejected
	}
	return err
}

// ensureAccessToken returns a valid OAuth2 access token, refreshing if needed.
func (p *PayPalGateway) ensureAccessToken(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.accessToken != "" && time.Now().Before(p.tokenExpiry) {
		return p.accessToken, nil
	}

	form := url.Values{}
	form.Set("grant_type", "client_credentials")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		p.baseURL+"/v1/oauth2/token",
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("paypal: get token: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(p.apiKey, p.secretKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("paypal: get token: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("paypal: get token: read body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("paypal: get token: %w", &GatewayError{Provider: "paypal", StatusCode: resp.StatusCode, Body: string(body)})
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", fmt.Errorf("paypal: get token: decode: %w", err)
	}

	p.accessToken = tokenResp.AccessToken
	// Expire 60 seconds early to avoid edge-case expiry during a request.
	p.tokenExpiry = time.Now().Add(time.Duration(tokenResp.ExpiresIn-60) * time.Second)

	return p.accessToken, nil
}

// paypalOrder is the part of an Orders v2 order we read.
type paypalOrder struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	PurchaseUnits []struct {
		ReferenceID string `json:"reference_id"`
		CustomID    string `json:"custom_id"`
		Payments    struct {
			Captures []struct {
				ID     string       `json:"id"`
				Status string       `json:"status"`
				Amount paypalAmount `json:"amount"`
			} `json:"captures"`
		} `json:"payments"`
	} `json:"purchase_units"`
}

// payment reports the order's capture, or nil when there is none yet.
func (o paypalOrder) payment() *OrderPayment {
	if len(o.PurchaseUnits) == 0 || len(o.PurchaseUnits[0].Payments.Captures) == 0 {
		return nil
	}
	pu := o.PurchaseUnits[0]
	c := pu.Payments.Captures[0]
	status := "payment.failed"
	switch c.Status {
	case "COMPLETED":
		status = "payment.succeeded"
	case "PENDING":
		status = "payment.pending"
	}
	ref := pu.CustomID
	if ref == "" {
		ref = pu.ReferenceID
	}
	amt, _ := decimal.NewFromString(c.Amount.Value)
	return &OrderPayment{
		ProviderPaymentID: c.ID,
		ReferenceID:       ref,
		Status:            status,
		PaymentMethod:     "paypal",
		Amount:            amt,
		CurrencyCode:      c.Amount.CurrencyCode,
	}
}

type paypalAmount struct {
	CurrencyCode string `json:"currency_code"`
	Value        string `json:"value"`
}

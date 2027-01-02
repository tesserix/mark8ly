package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	squareLiveURL    = "https://connect.squareup.com"
	squareSandboxURL = "https://connect.squareupsandbox.com"
	// squareVersion pins the API version so a change to the app's default in
	// Square's console cannot change request or reply shapes under us.
	squareVersion = "2025-01-23"
)

// SquareBaseURL is Square's API (and OAuth) host for a mode.
func SquareBaseURL(mode string) string {
	if mode == "test" {
		return squareSandboxURL
	}
	return squareLiveURL
}

// SquareGateway implements Gateway for a seller's Square account, reached with
// the OAuth access token from "Connect with Square". The buyer pays on a
// Square-hosted payment link; the order page then reads the payment back.
type SquareGateway struct {
	token   string
	mode    string
	baseURL string
	client  *http.Client
}

// NewSquareGateway returns a Square gateway using the seller's access token.
func NewSquareGateway(accessToken, mode string) *SquareGateway {
	return &SquareGateway{token: accessToken, mode: mode, baseURL: SquareBaseURL(mode), client: &http.Client{Timeout: 30 * time.Second}}
}

func (s *SquareGateway) ProviderName() string { return "square" }

// WithBaseURL points the gateway at another Square host (tests).
func (s *SquareGateway) WithBaseURL(u string) *SquareGateway {
	s.baseURL = u
	return s
}

// SupportedCountries lists the open store countries where Square takes online
// payments. Keep in step with the payment_providers column (migration 000228).
func (s *SquareGateway) SupportedCountries() []string {
	return []string{"AU", "CA", "ES", "FR", "GB", "IE", "US"}
}

// CreateIntent is not supported: the buyer pays on Square's page, which needs
// the return URL only CreateCheckoutSession carries.
func (s *SquareGateway) CreateIntent(context.Context, CreateIntentInput) (*Intent, error) {
	return nil, fmt.Errorf("square: checkout needs a return URL; use CreateCheckoutSession")
}

// SquareLocation is the part of a Square location we check.
type SquareLocation struct {
	ID       string
	Currency string
	Status   string
	// CanCharge reports the location can take card payments.
	CanCharge bool
}

// MainLocation reads the seller's main location. Checkout charges there, so
// its currency must be the store's. A refused token is ErrKeysRejected.
func (s *SquareGateway) MainLocation(ctx context.Context) (*SquareLocation, error) {
	var out struct {
		Location struct {
			ID           string   `json:"id"`
			Currency     string   `json:"currency"`
			Status       string   `json:"status"`
			Capabilities []string `json:"capabilities"`
		} `json:"location"`
	}
	status, err := s.call(ctx, http.MethodGet, "/v2/locations/main", nil, &out)
	if status == http.StatusUnauthorized {
		return nil, ErrKeysRejected
	}
	if err != nil {
		return nil, fmt.Errorf("square: main location: %w", err)
	}
	loc := &SquareLocation{ID: out.Location.ID, Currency: out.Location.Currency, Status: out.Location.Status}
	for _, c := range out.Location.Capabilities {
		if c == "CREDIT_CARD_PROCESSING" {
			loc.CanCharge = true
		}
	}
	return loc, nil
}

// CreateCheckoutSession creates a Square payment link for the order at the
// seller's main location. The Square order carries our order id as its
// reference, and Square sends the buyer to SuccessURL after paying (Square has
// no cancel return). The session id is the Square order id.
// shortcut: always the main location; let sellers pick one if they ask.
func (s *SquareGateway) CreateCheckoutSession(ctx context.Context, in CreateCheckoutSessionInput) (*CheckoutSession, error) {
	currency := strings.ToUpper(in.CurrencyCode)
	loc, err := s.MainLocation(ctx)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(loc.Currency, currency) {
		return nil, fmt.Errorf("square: main location charges %s, order is in %s", loc.Currency, currency)
	}
	name := in.Name
	if name == "" {
		name = in.Description
	}
	if name == "" {
		name = "Order"
	}
	body := map[string]any{
		"idempotency_key": "order-" + in.ReferenceID,
		"order": map[string]any{
			"location_id":  loc.ID,
			"reference_id": in.ReferenceID,
			"line_items": []any{map[string]any{
				"name":             name,
				"quantity":         "1",
				"base_price_money": squareMoney(in.Amount, currency),
			}},
		},
		"checkout_options": map[string]any{"redirect_url": in.SuccessURL},
	}
	if in.CustomerEmail != "" {
		body["pre_populated_data"] = map[string]any{"buyer_email": in.CustomerEmail}
	}
	var out struct {
		PaymentLink struct {
			URL     string `json:"url"`
			OrderID string `json:"order_id"`
		} `json:"payment_link"`
	}
	_, err = s.call(ctx, http.MethodPost, "/v2/online-checkout/payment-links", body, &out)
	var ge *GatewayError
	if errors.As(err, &ge) && ge.StatusCode == http.StatusBadRequest && strings.Contains(ge.Body, "INVALID_EMAIL_ADDRESS") && body["pre_populated_data"] != nil {
		// The email only pre-fills Square's page; Square refuses some valid ones
		// (reserved domains), so the buyer types it there instead. New key: new body.
		delete(body, "pre_populated_data")
		body["idempotency_key"] = "order-" + in.ReferenceID + "-noemail"
		_, err = s.call(ctx, http.MethodPost, "/v2/online-checkout/payment-links", body, &out)
	}
	if err != nil {
		return nil, fmt.Errorf("square: create payment link: %w", err)
	}
	if out.PaymentLink.URL == "" || out.PaymentLink.OrderID == "" {
		return nil, fmt.Errorf("square: create payment link: no url or order in reply")
	}
	return &CheckoutSession{ID: out.PaymentLink.OrderID, URL: out.PaymentLink.URL}, nil
}

// FetchOrderPayment reads a Square order and its payment. It returns nil, nil
// while the order has no payment. Payment links complete the payment
// themselves, so there is nothing to capture.
func (s *SquareGateway) FetchOrderPayment(ctx context.Context, squareOrderID string) (*OrderPayment, error) {
	var ord struct {
		Order struct {
			ReferenceID string `json:"reference_id"`
			Tenders     []struct {
				PaymentID string `json:"payment_id"`
			} `json:"tenders"`
		} `json:"order"`
	}
	if _, err := s.call(ctx, http.MethodGet, "/v2/orders/"+url.PathEscape(squareOrderID), nil, &ord); err != nil {
		return nil, fmt.Errorf("square: get order: %w", err)
	}
	// A buyer may split the total across tenders (a Square gift card plus a
	// card); the order is paid when every tender's payment has completed.
	var (
		total    decimal.Decimal
		currency string
		largest  squareMoneyJSON
		refundID string
		pending  bool
		settled  int
	)
	for _, t := range ord.Order.Tenders {
		if t.PaymentID == "" {
			continue
		}
		var pay struct {
			Payment struct {
				ID          string          `json:"id"`
				Status      string          `json:"status"`
				AmountMoney squareMoneyJSON `json:"amount_money"`
			} `json:"payment"`
		}
		if _, err := s.call(ctx, http.MethodGet, "/v2/payments/"+url.PathEscape(t.PaymentID), nil, &pay); err != nil {
			return nil, fmt.Errorf("square: get payment: %w", err)
		}
		switch pay.Payment.Status {
		case "COMPLETED":
			total = total.Add(pay.Payment.AmountMoney.decimal())
			currency = pay.Payment.AmountMoney.Currency
			settled++
			// shortcut: a refund targets the largest payment only, so a split
			// order refunds at most that payment's amount; refund per tender if needed.
			if pay.Payment.AmountMoney.Amount > largest.Amount {
				largest, refundID = pay.Payment.AmountMoney, pay.Payment.ID
			}
		case "APPROVED", "PENDING":
			pending = true
		}
	}
	if settled == 0 && !pending {
		if len(ord.Order.Tenders) == 0 {
			return nil, nil
		}
		return &OrderPayment{ReferenceID: ord.Order.ReferenceID, Status: "payment.failed", PaymentMethod: "square"}, nil
	}
	status := "payment.succeeded"
	if pending {
		status = "payment.pending"
	}
	return &OrderPayment{
		ProviderPaymentID: refundID,
		ReferenceID:       ord.Order.ReferenceID,
		Status:            status,
		PaymentMethod:     "square",
		Amount:            total,
		CurrencyCode:      currency,
	}, nil
}

// CapturePayment reports the payment on a Square order (already captured).
func (s *SquareGateway) CapturePayment(ctx context.Context, squareOrderID string) (*Capture, error) {
	op, err := s.FetchOrderPayment(ctx, squareOrderID)
	if err != nil {
		return nil, err
	}
	if op == nil {
		return nil, fmt.Errorf("square: order %s is not paid", squareOrderID)
	}
	return &Capture{ProviderPaymentID: op.ProviderPaymentID, Status: op.Status, PaymentMethod: "square"}, nil
}

// RefundPayment refunds all or part of a Square payment.
func (s *SquareGateway) RefundPayment(ctx context.Context, in RefundInput) (*Refund, error) {
	body := map[string]any{
		"idempotency_key": squareIdempotencyKey(in.IdempotencyKey),
		"payment_id":      in.ProviderPaymentID,
		"amount_money":    squareMoney(in.Amount, strings.ToUpper(in.CurrencyCode)),
	}
	if in.Reason != "" {
		body["reason"] = in.Reason
	}
	var out struct {
		Refund struct {
			ID          string          `json:"id"`
			Status      string          `json:"status"`
			AmountMoney squareMoneyJSON `json:"amount_money"`
		} `json:"refund"`
	}
	if _, err := s.call(ctx, http.MethodPost, "/v2/refunds", body, &out); err != nil {
		return nil, fmt.Errorf("square: refund payment: %w", err)
	}
	return &Refund{ProviderRefundID: out.Refund.ID, Status: out.Refund.Status, Amount: out.Refund.AmountMoney.decimal()}, nil
}

// VerifyWebhook trusts nothing in the body but the event id and the payment's
// order id: it reads the payment back from Square with the seller's token. The
// platform endpoint has already checked Square's signature; signature is unused.
func (s *SquareGateway) VerifyWebhook(ctx context.Context, payload []byte, _ string) (*WebhookEvent, error) {
	var ev struct {
		EventID string `json:"event_id"`
		Type    string `json:"type"`
		Data    struct {
			Object struct {
				Payment struct {
					OrderID string `json:"order_id"`
				} `json:"payment"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return nil, fmt.Errorf("square: webhook: decode: %w", err)
	}
	if ev.EventID == "" {
		return nil, fmt.Errorf("square: webhook: no event id")
	}
	if ev.Type != "payment.created" && ev.Type != "payment.updated" {
		// Refunds are recorded from the refund API's own reply.
		return &WebhookEvent{ProviderEventID: ev.EventID, EventType: ev.Type, PaymentMethod: "square"}, nil
	}
	orderID := ev.Data.Object.Payment.OrderID
	if orderID == "" {
		return nil, fmt.Errorf("square: webhook %s: no order id", ev.EventID)
	}
	op, err := s.FetchOrderPayment(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("square: webhook %s: %w", ev.EventID, err)
	}
	if op == nil {
		return &WebhookEvent{ProviderEventID: ev.EventID, EventType: "payment.pending", PaymentMethod: "square"}, nil
	}
	return &WebhookEvent{
		ProviderEventID:   ev.EventID,
		EventType:         op.Status,
		OrderID:           op.ReferenceID,
		ProviderPaymentID: op.ProviderPaymentID,
		Amount:            op.Amount,
		CurrencyCode:      op.CurrencyCode,
		PaymentMethod:     "square",
		RawPayload:        payload,
	}, nil
}

// VerifySquareSignature checks Square's x-square-hmacsha256-signature header:
// base64 HMAC-SHA256 over the subscription's notification URL and raw body.
func VerifySquareSignature(signatureKey, notificationURL string, body []byte, header string) bool {
	if signatureKey == "" || header == "" {
		return false
	}
	m := hmac.New(sha256.New, []byte(signatureKey))
	m.Write([]byte(notificationURL))
	m.Write(body)
	got, err := base64.StdEncoding.DecodeString(header)
	return err == nil && hmac.Equal(got, m.Sum(nil))
}

// call sends a JSON request and decodes a 2xx reply into out, returning the
// HTTP status so callers can act on a specific refusal.
func (s *SquareGateway) call(ctx context.Context, method, path string, body, out any) (int, error) {
	return squareCall(ctx, s.client, method, s.baseURL+path, "Bearer "+s.token, body, out)
}

func squareCall(ctx context.Context, client *http.Client, method, endpoint, auth string, body, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Square-Version", squareVersion)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.StatusCode, &GatewayError{Provider: "square", StatusCode: resp.StatusCode, Body: string(respBody)}
	}
	if out != nil {
		if err := json.Unmarshal(respBody, out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode: %w", err)
		}
	}
	return resp.StatusCode, nil
}

// squareIdempotencyKey fits a key into Square's 45-character refund limit,
// the same input always giving the same key so a retry never refunds twice.
func squareIdempotencyKey(k string) string {
	if k != "" && len(k) <= 45 {
		return k
	}
	if k == "" {
		k = fmt.Sprint(time.Now().UnixNano())
	}
	sum := sha256.Sum256([]byte(k))
	return hex.EncodeToString(sum[:])[:40]
}

type squareMoneyJSON struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

func (m squareMoneyJSON) decimal() decimal.Decimal {
	return decimal.New(m.Amount, -currencyExponent(m.Currency))
}

// squareMoney converts a major-unit amount to Square's minor units.
func squareMoney(amount decimal.Decimal, currency string) squareMoneyJSON {
	return squareMoneyJSON{Amount: amount.Shift(currencyExponent(currency)).Round(0).IntPart(), Currency: currency}
}

// ErrSquareAccessRevoked means Square refused the refresh token: the seller
// removed Mark8ly in Square, so the store must stop offering Square.
var ErrSquareAccessRevoked = errors.New("square: access revoked")

// SquareOAuth is the platform's Square application (Connect with Square).
type SquareOAuth struct {
	AppID     string
	AppSecret string
	BaseURL   string // SquareBaseURL(mode); tests point it elsewhere
	Client    *http.Client
}

// SquareModeForApp: sandbox application ids start with "sandbox-".
func SquareModeForApp(appID string) string {
	if strings.HasPrefix(appID, "sandbox-") {
		return "test"
	}
	return "live"
}

// SquareScopes are the permissions Mark8ly asks a seller for: payment links
// (orders + payments write), reading them back, refunds, and the location.
const SquareScopes = "MERCHANT_PROFILE_READ PAYMENTS_READ PAYMENTS_WRITE ORDERS_READ ORDERS_WRITE"

// AuthorizeURL is where the seller approves Mark8ly in Square.
func (o SquareOAuth) AuthorizeURL(state string) string {
	q := url.Values{"client_id": {o.AppID}, "scope": {SquareScopes}, "session": {"false"}, "state": {state}}
	return o.BaseURL + "/oauth2/authorize?" + q.Encode()
}

// SquareTokens is Square's ObtainToken reply.
type SquareTokens struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	MerchantID   string    `json:"merchant_id"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// ExchangeCode turns the approval code into the seller's tokens.
func (o SquareOAuth) ExchangeCode(ctx context.Context, code string) (*SquareTokens, error) {
	return o.token(ctx, map[string]any{"grant_type": "authorization_code", "code": code})
}

// Refresh gets a new access token. A refused refresh token is ErrSquareAccessRevoked.
func (o SquareOAuth) Refresh(ctx context.Context, refreshToken string) (*SquareTokens, error) {
	t, err := o.token(ctx, map[string]any{"grant_type": "refresh_token", "refresh_token": refreshToken})
	var ge *GatewayError
	if errors.As(err, &ge) && ge.StatusCode == http.StatusUnauthorized {
		return nil, ErrSquareAccessRevoked
	}
	return t, err
}

func (o SquareOAuth) token(ctx context.Context, body map[string]any) (*SquareTokens, error) {
	body["client_id"], body["client_secret"] = o.AppID, o.AppSecret
	var t SquareTokens
	if _, err := squareCall(ctx, o.client(), http.MethodPost, o.BaseURL+"/oauth2/token", "", body, &t); err != nil {
		return nil, fmt.Errorf("square oauth: token: %w", err)
	}
	if t.AccessToken == "" || t.MerchantID == "" {
		return nil, fmt.Errorf("square oauth: token: no access token or merchant in reply")
	}
	return &t, nil
}

// Revoke removes Mark8ly's access to the seller's Square account.
func (o SquareOAuth) Revoke(ctx context.Context, merchantID string) error {
	_, err := squareCall(ctx, o.client(), http.MethodPost, o.BaseURL+"/oauth2/revoke", "Client "+o.AppSecret,
		map[string]any{"client_id": o.AppID, "merchant_id": merchantID}, nil)
	return err
}

func (o SquareOAuth) client() *http.Client {
	if o.Client != nil {
		return o.Client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

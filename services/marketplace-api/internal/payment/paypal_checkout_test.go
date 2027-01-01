package payment

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/shopspring/decimal"
)

// fakePayPal is a minimal in-memory PayPal Orders v2 API.
type fakePayPal struct {
	mu           sync.Mutex
	orders       map[string]map[string]any // PayPal order id → order JSON
	created      map[string]any            // last create-order body
	createReqID  string
	captureCalls int
	captureReqID string
	raceCapture  bool // capture lands elsewhere first; ours gets a 422
	minimal      bool // capture replies with PayPal's minimal body (no captures)
	preferHeader string
}

func newFakePayPal() *fakePayPal {
	return &fakePayPal{orders: map[string]map[string]any{}}
}

func (f *fakePayPal) addOrder(id, status, customID, currency, value string) {
	f.orders[id] = map[string]any{
		"id":     id,
		"status": status,
		"purchase_units": []any{map[string]any{
			"reference_id": customID,
			"custom_id":    customID,
			"amount":       map[string]any{"currency_code": currency, "value": value},
		}},
	}
}

func (f *fakePayPal) complete(id, captureStatus string) {
	o := f.orders[id]
	o["status"] = "COMPLETED"
	pu := o["purchase_units"].([]any)[0].(map[string]any)
	pu["payments"] = map[string]any{"captures": []any{map[string]any{
		"id": "CAP-" + id, "status": captureStatus, "amount": pu["amount"],
	}}}
}

func (f *fakePayPal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	switch {
	case p == "/v1/oauth2/token":
		_, _ = w.Write([]byte(`{"access_token":"t","expires_in":3600}`))
	case p == "/v2/checkout/orders" && r.Method == http.MethodPost:
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &f.created)
		f.createReqID = r.Header.Get("PayPal-Request-Id")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"PP-NEW","status":"PAYER_ACTION_REQUIRED","links":[{"rel":"self","href":"https://x/self"},{"rel":"payer-action","href":"https://www.sandbox.paypal.com/checkoutnow?token=PP-NEW"}]}`))
	case strings.HasSuffix(p, "/capture") && r.Method == http.MethodPost:
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/v2/checkout/orders/"), "/capture")
		f.captureCalls++
		f.captureReqID = r.Header.Get("PayPal-Request-Id")
		o, ok := f.orders[id]
		if ok && f.raceCapture {
			f.complete(id, "COMPLETED")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"name":"UNPROCESSABLE_ENTITY","details":[{"issue":"ORDER_ALREADY_CAPTURED"}]}`))
			return
		}
		if !ok || o["status"] != "APPROVED" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		f.preferHeader = r.Header.Get("Prefer")
		f.complete(id, "COMPLETED")
		w.WriteHeader(http.StatusCreated)
		if f.minimal {
			_, _ = w.Write([]byte(`{"id":"` + id + `","status":"COMPLETED"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(o)
	case strings.HasPrefix(p, "/v2/checkout/orders/") && r.Method == http.MethodGet:
		o, ok := f.orders[strings.TrimPrefix(p, "/v2/checkout/orders/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(o)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newTestPayPal(t *testing.T) (*PayPalGateway, *fakePayPal) {
	t.Helper()
	f := newFakePayPal()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	g := NewPayPalGateway("id", "secret", "test")
	g.baseURL = srv.URL
	return g, f
}

func TestPayPalCheckoutSession_SendsReturnURLsAndOrderRef(t *testing.T) {
	g, f := newTestPayPal(t)

	sess, err := g.CreateCheckoutSession(context.Background(), CreateCheckoutSessionInput{
		ReferenceID:  "ord-1",
		Amount:       decimal.NewFromInt(1500),
		CurrencyCode: "jpy",
		Description:  "Order M-1",
		SuccessURL:   "https://shop.test/orders/ord-1?payment=success",
		CancelURL:    "https://shop.test/orders/ord-1?payment=cancelled",
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if sess.ID != "PP-NEW" || sess.URL != "https://www.sandbox.paypal.com/checkoutnow?token=PP-NEW" {
		t.Fatalf("session = %+v", sess)
	}
	if f.createReqID == "" {
		t.Fatal("create order sent no PayPal-Request-Id")
	}
	pu := f.created["purchase_units"].([]any)[0].(map[string]any)
	if pu["custom_id"] != "ord-1" {
		t.Fatalf("custom_id = %v, want ord-1", pu["custom_id"])
	}
	amt := pu["amount"].(map[string]any)
	if amt["currency_code"] != "JPY" || amt["value"] != "1500" {
		t.Fatalf("amount = %v, want JPY 1500 (no decimals)", amt)
	}
	ctx := f.created["payment_source"].(map[string]any)["paypal"].(map[string]any)["experience_context"].(map[string]any)
	if ctx["return_url"] != "https://shop.test/orders/ord-1?payment=success" ||
		ctx["cancel_url"] != "https://shop.test/orders/ord-1?payment=cancelled" {
		t.Fatalf("experience_context = %v", ctx)
	}
}

func TestPayPalFetchOrderPayment_CapturesApprovedOrder(t *testing.T) {
	g, f := newTestPayPal(t)
	f.addOrder("PP-1", "APPROVED", "ord-1", "AUD", "50.00")

	op, err := g.FetchOrderPayment(context.Background(), "PP-1")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if op == nil || op.Status != "payment.succeeded" || op.ProviderPaymentID != "CAP-PP-1" ||
		op.ReferenceID != "ord-1" || op.CurrencyCode != "AUD" || !op.Amount.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("payment = %+v", op)
	}
	if f.captureCalls != 1 || f.captureReqID == "" {
		t.Fatalf("capture calls = %d, request id %q", f.captureCalls, f.captureReqID)
	}
}

func TestPayPalFetchOrderPayment_NotApprovedYet(t *testing.T) {
	g, f := newTestPayPal(t)
	f.addOrder("PP-1", "PAYER_ACTION_REQUIRED", "ord-1", "AUD", "50.00")

	op, err := g.FetchOrderPayment(context.Background(), "PP-1")
	if err != nil || op != nil {
		t.Fatalf("got %+v, %v; want nil, nil", op, err)
	}
	if f.captureCalls != 0 {
		t.Fatalf("captured an order the buyer has not approved")
	}
}

func TestPayPalFetchOrderPayment_AlreadyCompletedIsNotRecaptured(t *testing.T) {
	g, f := newTestPayPal(t)
	f.addOrder("PP-1", "APPROVED", "ord-1", "AUD", "50.00")
	f.complete("PP-1", "COMPLETED")

	op, err := g.FetchOrderPayment(context.Background(), "PP-1")
	if err != nil || op == nil || op.Status != "payment.succeeded" {
		t.Fatalf("got %+v, %v", op, err)
	}
	if f.captureCalls != 0 {
		t.Fatalf("re-captured a completed order")
	}
}

func TestPayPalFetchOrderPayment_CaptureRaceReadsBack(t *testing.T) {
	g, f := newTestPayPal(t)
	f.addOrder("PP-1", "APPROVED", "ord-1", "AUD", "50.00")
	f.raceCapture = true // the webhook captured between our read and our capture

	op, err := g.FetchOrderPayment(context.Background(), "PP-1")
	if err != nil || op == nil || op.Status != "payment.succeeded" || op.ProviderPaymentID != "CAP-PP-1" {
		t.Fatalf("got %+v, %v", op, err)
	}
}

func TestPayPalFetchOrderPayment_PendingCapture(t *testing.T) {
	g, f := newTestPayPal(t)
	f.addOrder("PP-1", "APPROVED", "ord-1", "AUD", "50.00")
	f.complete("PP-1", "PENDING")

	op, err := g.FetchOrderPayment(context.Background(), "PP-1")
	if err != nil || op == nil || op.Status != "payment.pending" {
		t.Fatalf("got %+v, %v", op, err)
	}
}

func TestPayPalVerifyWebhook_TrustsPayPalNotTheBody(t *testing.T) {
	g, f := newTestPayPal(t)
	f.addOrder("PP-1", "APPROVED", "ord-real", "AUD", "50.00")

	// The body claims another order and a tiny amount; only the id is used.
	payload := []byte(`{"id":"WH-1","event_type":"CHECKOUT.ORDER.APPROVED","resource":{"id":"PP-1","purchase_units":[{"reference_id":"ord-evil","custom_id":"ord-evil","amount":{"currency_code":"AUD","value":"0.01"}}]}}`)
	evt, err := g.VerifyWebhook(context.Background(), payload, "")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if evt.ProviderEventID != "WH-1" || evt.EventType != "payment.succeeded" || evt.OrderID != "ord-real" ||
		evt.ProviderPaymentID != "CAP-PP-1" || !evt.Amount.Equal(decimal.NewFromInt(50)) {
		t.Fatalf("event = %+v", evt)
	}
}

func TestPayPalVerifyWebhook_CaptureEventUsesRelatedOrder(t *testing.T) {
	g, f := newTestPayPal(t)
	f.addOrder("PP-1", "APPROVED", "ord-1", "AUD", "50.00")
	f.complete("PP-1", "COMPLETED")

	payload := []byte(`{"id":"WH-2","event_type":"PAYMENT.CAPTURE.COMPLETED","resource":{"id":"CAP-PP-1","supplementary_data":{"related_ids":{"order_id":"PP-1"}}}}`)
	evt, err := g.VerifyWebhook(context.Background(), payload, "")
	if err != nil || evt.EventType != "payment.succeeded" || evt.OrderID != "ord-1" {
		t.Fatalf("got %+v, %v", evt, err)
	}
}

func TestPayPalVerifyWebhook_UnknownOrderRejected(t *testing.T) {
	g, _ := newTestPayPal(t)
	payload := []byte(`{"id":"WH-3","event_type":"CHECKOUT.ORDER.APPROVED","resource":{"id":"PP-FORGED"}}`)
	if _, err := g.VerifyWebhook(context.Background(), payload, ""); err == nil {
		t.Fatal("accepted an event for an order PayPal does not know")
	}
}

func TestPayPalVerifyWebhook_RefundEventIsNotAPayment(t *testing.T) {
	g, f := newTestPayPal(t)
	f.addOrder("PP-1", "APPROVED", "ord-1", "AUD", "50.00")
	f.complete("PP-1", "COMPLETED")

	payload := []byte(`{"id":"WH-4","event_type":"PAYMENT.CAPTURE.REFUNDED","resource":{"id":"RF-1","supplementary_data":{"related_ids":{"order_id":"PP-1"}}}}`)
	evt, err := g.VerifyWebhook(context.Background(), payload, "")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if evt.EventType == "payment.succeeded" || evt.OrderID != "" {
		t.Fatalf("refund event acted on as %+v", evt)
	}
}

func TestPayPalFetchOrderPayment_MinimalCaptureReplyReadsBack(t *testing.T) {
	g, f := newTestPayPal(t)
	f.addOrder("PP-1", "APPROVED", "ord-1", "AUD", "50.00")
	f.minimal = true

	op, err := g.FetchOrderPayment(context.Background(), "PP-1")
	if err != nil || op == nil || op.Status != "payment.succeeded" || op.ProviderPaymentID != "CAP-PP-1" {
		t.Fatalf("got %+v, %v; a completed capture read as not paid", op, err)
	}
	if f.preferHeader != "return=representation" {
		t.Fatalf("Prefer = %q, want return=representation", f.preferHeader)
	}
}

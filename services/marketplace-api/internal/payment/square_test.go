package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

// fakeSquare is a minimal Square API: one main location, orders and payments
// keyed by id, and a record of the last request bodies.
type fakeSquare struct {
	t         *testing.T
	token     string
	currency  string
	orders    map[string]map[string]any // order id → order object
	payments  map[string]map[string]any // payment id → payment object
	lastLink  map[string]any
	lastRef   map[string]any
	refundErr int
	badEmail  bool // reject any pre-filled buyer email, as Square does for reserved domains
	links     int
}

func newFakeSquare(t *testing.T) (*fakeSquare, *httptest.Server) {
	f := &fakeSquare{t: t, token: "tok", currency: "AUD", orders: map[string]map[string]any{}, payments: map[string]map[string]any{}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeSquare) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"errors":[{"code":"UNAUTHORIZED"}]}`)
		return
	}
	if r.Header.Get("Square-Version") == "" {
		f.t.Errorf("%s %s: no Square-Version header", r.Method, r.URL.Path)
	}
	var body map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v2/locations/main":
		reply(map[string]any{"location": map[string]any{
			"id": "LOC1", "currency": f.currency, "country": "AU", "status": "ACTIVE",
			"capabilities": []string{"CREDIT_CARD_PROCESSING"},
		}})
	case r.Method == http.MethodPost && r.URL.Path == "/v2/online-checkout/payment-links":
		f.lastLink = body
		f.links++
		if _, ok := body["pre_populated_data"]; ok && f.badEmail {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"errors":[{"category":"INVALID_REQUEST_ERROR","code":"INVALID_EMAIL_ADDRESS","field":"pre_populated_data.buyer_email"}]}`)
			return
		}
		reply(map[string]any{"payment_link": map[string]any{
			"id": "PL1", "url": "https://sandbox.square.link/u/abc", "order_id": "SQORDER1",
		}})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v2/orders/"):
		o, ok := f.orders[strings.TrimPrefix(r.URL.Path, "/v2/orders/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		reply(map[string]any{"order": o})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v2/payments/"):
		p, ok := f.payments[strings.TrimPrefix(r.URL.Path, "/v2/payments/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		reply(map[string]any{"payment": p})
	case r.Method == http.MethodPost && r.URL.Path == "/v2/refunds":
		f.lastRef = body
		if f.refundErr != 0 {
			w.WriteHeader(f.refundErr)
			_, _ = io.WriteString(w, `{"errors":[{"code":"REFUND_AMOUNT_INVALID"}]}`)
			return
		}
		amt := body["amount_money"].(map[string]any)
		reply(map[string]any{"refund": map[string]any{"id": "RF1", "status": "PENDING", "amount_money": amt}})
	default:
		f.t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

// paidOrder records a Square order for our order id paid by one payment.
func (f *fakeSquare) paidOrder(sqOrder, ourOrder, payID, status string, amount int64, currency string) {
	f.orders[sqOrder] = map[string]any{"id": sqOrder, "reference_id": ourOrder, "state": "OPEN",
		"tenders": []any{map[string]any{"id": payID, "payment_id": payID}}}
	f.payments[payID] = map[string]any{"id": payID, "status": status, "order_id": sqOrder,
		"amount_money": map[string]any{"amount": amount, "currency": currency}}
}

func squareFor(srv *httptest.Server) *SquareGateway {
	return NewSquareGateway("tok", "test").WithBaseURL(srv.URL)
}

func TestSquareCheckout_PaymentLinkCarriesOrderRefAndReturnURL(t *testing.T) {
	f, srv := newFakeSquare(t)
	s, err := squareFor(srv).CreateCheckoutSession(context.Background(), CreateCheckoutSessionInput{
		ReferenceID: "11111111-1111-1111-1111-111111111111", Amount: decimal.RequireFromString("42.50"),
		CurrencyCode: "aud", CustomerEmail: "buyer@example.test", Name: "Order 1001",
		SuccessURL: "https://shop.example.test/orders/1?payment=success",
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "SQORDER1" || s.URL != "https://sandbox.square.link/u/abc" {
		t.Fatalf("session = %+v, want Square order id and link url", s)
	}
	order := f.lastLink["order"].(map[string]any)
	if order["location_id"] != "LOC1" || order["reference_id"] != "11111111-1111-1111-1111-111111111111" {
		t.Errorf("order = %v, want main location and our order id as reference", order)
	}
	item := order["line_items"].([]any)[0].(map[string]any)
	money := item["base_price_money"].(map[string]any)
	if money["amount"] != float64(4250) || money["currency"] != "AUD" || item["quantity"] != "1" {
		t.Errorf("line item = %v, want 4250 AUD x1", item)
	}
	if f.lastLink["checkout_options"].(map[string]any)["redirect_url"] != "https://shop.example.test/orders/1?payment=success" {
		t.Errorf("checkout_options = %v", f.lastLink["checkout_options"])
	}
	if f.lastLink["idempotency_key"] != "order-11111111-1111-1111-1111-111111111111" {
		t.Errorf("idempotency_key = %v", f.lastLink["idempotency_key"])
	}
}

func TestSquareCheckout_RejectedEmailRetriesWithoutPrefill(t *testing.T) {
	f, srv := newFakeSquare(t)
	f.badEmail = true
	s, err := squareFor(srv).CreateCheckoutSession(context.Background(), CreateCheckoutSessionInput{
		ReferenceID: "22222222-2222-2222-2222-222222222222", Amount: decimal.RequireFromString("10"),
		CurrencyCode: "AUD", CustomerEmail: "buyer@example.com", SuccessURL: "https://shop.example.test/done",
	})
	if err != nil {
		t.Fatalf("checkout failed on a rejected pre-fill email: %v", err)
	}
	if s.ID != "SQORDER1" || f.links != 2 {
		t.Fatalf("session = %+v after %d link calls, want a link on the 2nd call", s, f.links)
	}
	if _, ok := f.lastLink["pre_populated_data"]; ok {
		t.Errorf("retry still pre-fills the email: %v", f.lastLink["pre_populated_data"])
	}
	if f.lastLink["idempotency_key"] == "order-22222222-2222-2222-2222-222222222222" {
		t.Errorf("retry reused the first request's idempotency key with a different body")
	}
}

func TestSquareCheckout_ZeroDecimalCurrency(t *testing.T) {
	f, srv := newFakeSquare(t)
	f.currency = "JPY"
	if _, err := squareFor(srv).CreateCheckoutSession(context.Background(), CreateCheckoutSessionInput{
		ReferenceID: "r", Amount: decimal.RequireFromString("1500"), CurrencyCode: "JPY", SuccessURL: "https://x.test/",
	}); err != nil {
		t.Fatal(err)
	}
	money := f.lastLink["order"].(map[string]any)["line_items"].([]any)[0].(map[string]any)["base_price_money"].(map[string]any)
	if money["amount"] != float64(1500) {
		t.Errorf("amount = %v, want 1500 (JPY has no minor unit)", money["amount"])
	}
}

func TestSquareCheckout_RefusesLocationInAnotherCurrency(t *testing.T) {
	f, srv := newFakeSquare(t)
	f.currency = "USD"
	_, err := squareFor(srv).CreateCheckoutSession(context.Background(), CreateCheckoutSessionInput{
		ReferenceID: "r", Amount: decimal.NewFromInt(10), CurrencyCode: "AUD", SuccessURL: "https://x.test/",
	})
	if err == nil || f.lastLink != nil {
		t.Fatalf("err = %v, link created = %v; want refusal before any link", err, f.lastLink != nil)
	}
}

func TestSquareFetchOrderPayment(t *testing.T) {
	f, srv := newFakeSquare(t)
	f.paidOrder("SQ1", "our-1", "PAY1", "COMPLETED", 4250, "AUD")
	f.paidOrder("SQ2", "our-2", "PAY2", "APPROVED", 100, "AUD")
	f.paidOrder("SQ3", "our-3", "PAY3", "FAILED", 100, "AUD")
	f.orders["SQ4"] = map[string]any{"id": "SQ4", "reference_id": "our-4", "state": "DRAFT"}
	g := squareFor(srv)
	ctx := context.Background()

	op, err := g.FetchOrderPayment(ctx, "SQ1")
	if err != nil || op == nil {
		t.Fatalf("paid order: %v %v", op, err)
	}
	if op.Status != "payment.succeeded" || op.ProviderPaymentID != "PAY1" || op.ReferenceID != "our-1" ||
		!op.Amount.Equal(decimal.RequireFromString("42.50")) || op.CurrencyCode != "AUD" {
		t.Errorf("paid order = %+v", op)
	}
	if op, _ := g.FetchOrderPayment(ctx, "SQ2"); op == nil || op.Status != "payment.pending" {
		t.Errorf("approved payment = %+v, want pending", op)
	}
	if op, _ := g.FetchOrderPayment(ctx, "SQ3"); op == nil || op.Status != "payment.failed" {
		t.Errorf("failed payment = %+v, want failed", op)
	}
	if op, err := g.FetchOrderPayment(ctx, "SQ4"); op != nil || err != nil {
		t.Errorf("unpaid order = %+v %v, want nil, nil", op, err)
	}
	if _, err := g.FetchOrderPayment(ctx, "nope"); err == nil {
		t.Error("unknown order: want error")
	}
}

func TestSquareRefund(t *testing.T) {
	f, srv := newFakeSquare(t)
	long := strings.Repeat("k", 80)
	r, err := squareFor(srv).RefundPayment(context.Background(), RefundInput{
		ProviderPaymentID: "PAY1", Amount: decimal.RequireFromString("10.05"), CurrencyCode: "AUD", Reason: "damaged", IdempotencyKey: long,
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.ProviderRefundID != "RF1" || !r.Amount.Equal(decimal.RequireFromString("10.05")) {
		t.Errorf("refund = %+v", r)
	}
	if f.lastRef["payment_id"] != "PAY1" || f.lastRef["amount_money"].(map[string]any)["amount"] != float64(1005) {
		t.Errorf("refund request = %v", f.lastRef)
	}
	key := f.lastRef["idempotency_key"].(string)
	if len(key) > 45 || key == "" {
		t.Errorf("idempotency_key %q: Square allows at most 45 characters", key)
	}
	// The same long key must map to the same Square key, or a retry double-refunds.
	_, _ = squareFor(srv).RefundPayment(context.Background(), RefundInput{ProviderPaymentID: "PAY1", Amount: decimal.NewFromInt(1), CurrencyCode: "AUD", IdempotencyKey: long})
	if f.lastRef["idempotency_key"] != key {
		t.Error("idempotency key is not stable across retries")
	}

	f.refundErr = http.StatusBadRequest
	var ge *GatewayError
	if _, err := squareFor(srv).RefundPayment(context.Background(), RefundInput{ProviderPaymentID: "PAY1", Amount: decimal.NewFromInt(1), CurrencyCode: "AUD"}); !errors.As(err, &ge) {
		t.Errorf("refused refund err = %v, want GatewayError", err)
	}
}

func TestSquareVerifyWebhook_ReadsPaymentBack(t *testing.T) {
	f, srv := newFakeSquare(t)
	f.paidOrder("SQ1", "our-1", "PAY1", "COMPLETED", 4250, "AUD")
	// The body claims a different amount and status; only the ids are used.
	body := `{"event_id":"EV1","type":"payment.updated","merchant_id":"M1",
	  "data":{"type":"payment","id":"PAY1","object":{"payment":{"id":"PAY1","order_id":"SQ1","status":"COMPLETED","amount_money":{"amount":1,"currency":"AUD"}}}}}`
	evt, err := squareFor(srv).VerifyWebhook(context.Background(), []byte(body), "")
	if err != nil {
		t.Fatal(err)
	}
	if evt.ProviderEventID != "EV1" || evt.EventType != "payment.succeeded" || evt.OrderID != "our-1" ||
		evt.ProviderPaymentID != "PAY1" || !evt.Amount.Equal(decimal.RequireFromString("42.50")) {
		t.Errorf("event = %+v", evt)
	}

	other := `{"event_id":"EV2","type":"refund.updated","merchant_id":"M1","data":{"type":"refund","id":"RF1"}}`
	evt, err = squareFor(srv).VerifyWebhook(context.Background(), []byte(other), "")
	if err != nil || evt.EventType != "refund.updated" || evt.OrderID != "" {
		t.Errorf("non-payment event = %+v %v, want passed through with no order", evt, err)
	}
	if _, err := squareFor(srv).VerifyWebhook(context.Background(), []byte(`{"type":"payment.updated"}`), ""); err == nil {
		t.Error("event without id: want error")
	}
}

// A payment still clearing must carry our order id, so the unpaid-order sweep
// can see it is processing and leave the order alone.
func TestSquareVerifyWebhook_ClearingPaymentKeepsOrder(t *testing.T) {
	f, srv := newFakeSquare(t)
	f.paidOrder("SQ3", "our-3", "PAY3", "APPROVED", 4250, "AUD")
	body := `{"event_id":"EV3","type":"payment.updated","merchant_id":"M1",
	  "data":{"type":"payment","id":"PAY3","object":{"payment":{"id":"PAY3","order_id":"SQ3"}}}}`
	evt, err := squareFor(srv).VerifyWebhook(context.Background(), []byte(body), "")
	if err != nil {
		t.Fatal(err)
	}
	if evt.EventType != "payment.pending" || evt.OrderID != "our-3" {
		t.Errorf("event = %+v, want payment.pending for our-3", evt)
	}
}

func TestSquareMainLocation_RejectedToken(t *testing.T) {
	_, srv := newFakeSquare(t)
	_, err := NewSquareGateway("wrong", "test").WithBaseURL(srv.URL).MainLocation(context.Background())
	if !errors.Is(err, ErrKeysRejected) {
		t.Errorf("err = %v, want ErrKeysRejected", err)
	}
}

func TestSquareSignature(t *testing.T) {
	key, url, body := "sigkey", "https://api.example.test/api/v1/connect-webhooks/square", []byte(`{"a":1}`)
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(url))
	m.Write(body)
	good := base64.StdEncoding.EncodeToString(m.Sum(nil))
	if !VerifySquareSignature(key, url, body, good) {
		t.Error("valid signature rejected")
	}
	if VerifySquareSignature(key, url, []byte(`{"a":2}`), good) || VerifySquareSignature(key, url+"x", body, good) ||
		VerifySquareSignature(key, url, body, "") || VerifySquareSignature("", url, body, good) {
		t.Error("tampered body, wrong url, empty signature or empty key accepted")
	}
}

func TestNewGateway_Square(t *testing.T) {
	g, err := NewGateway("square", "tok", "", "sandbox")
	if err != nil || g.ProviderName() != "square" {
		t.Fatalf("NewGateway(square) = %v, %v", g, err)
	}
	if sg := g.(*SquareGateway); sg.baseURL != squareSandboxURL {
		t.Errorf("test mode base = %s", sg.baseURL)
	}
}

func TestSquareFetchOrderPayment_SplitTenders(t *testing.T) {
	f, srv := newFakeSquare(t)
	f.orders["SQ1"] = map[string]any{"id": "SQ1", "reference_id": "our-1",
		"tenders": []any{map[string]any{"payment_id": "GC"}, map[string]any{"payment_id": "CARD"}}}
	f.payments["GC"] = map[string]any{"id": "GC", "status": "COMPLETED", "amount_money": map[string]any{"amount": 3000, "currency": "AUD"}}
	f.payments["CARD"] = map[string]any{"id": "CARD", "status": "COMPLETED", "amount_money": map[string]any{"amount": 1250, "currency": "AUD"}}
	op, err := squareFor(srv).FetchOrderPayment(context.Background(), "SQ1")
	if err != nil || op == nil || op.Status != "payment.succeeded" || !op.Amount.Equal(decimal.RequireFromString("42.50")) {
		t.Fatalf("split payment = %+v %v, want succeeded for the 42.50 total", op, err)
	}
	if op.ProviderPaymentID != "GC" {
		t.Errorf("refund target = %s, want the largest payment", op.ProviderPaymentID)
	}
	f.payments["CARD"]["status"] = "APPROVED"
	if op, _ := squareFor(srv).FetchOrderPayment(context.Background(), "SQ1"); op == nil || op.Status != "payment.pending" {
		t.Errorf("one tender still pending = %+v, want pending", op)
	}
}

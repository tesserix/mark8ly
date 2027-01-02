//go:build integration

package storefront

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

const (
	sqSigKey  = "sq-sig-key"
	sqHookURL = "https://api.example.test/api/v1/connect-webhooks/square"
)

// squareStub serves one Square order (id intent_<order>) paid by PAY-1,
// answering only to the seller's token.
type squareStub struct {
	mu        sync.Mutex
	orderID   string
	reference string
	paid      bool
	amount    int64
	down      bool
	badToken  bool
}

func (s *squareStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if r.Header.Get("Authorization") != "Bearer sq-access" {
		s.badToken = true
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/v2/orders/" + s.orderID:
		o := map[string]any{"id": s.orderID, "reference_id": s.reference}
		if s.paid {
			o["tenders"] = []any{map[string]any{"payment_id": "PAY-1"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"order": o})
	case "/v2/payments/PAY-1":
		_ = json.NewEncoder(w).Encode(map[string]any{"payment": map[string]any{
			"id": "PAY-1", "status": "COMPLETED", "amount_money": map[string]any{"amount": s.amount, "currency": "EUR"},
		}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

type squareFixture struct {
	db      *gorm.DB
	h       *WebhookHandler
	stub    *squareStub
	storeID uuid.UUID
	orderID uuid.UUID
}

func newSquareFixture(t *testing.T) *squareFixture {
	t.Helper()
	db := testdb.NewDB(t, "webhook_events", "payment_gateway_configs", "payment_transactions", "orders", "stores")
	tenantID, storeID, orderID := uuid.New(), uuid.New(), uuid.New()
	seedCaptureTestStore(t, db, storeID, tenantID)
	seedCaptureTestOrder(t, db, orderID, storeID, tenantID)
	seedCaptureTestPaymentTxn(t, db, tenantID, storeID, orderID, "square")
	if err := db.Exec(`INSERT INTO payment_gateway_configs (id, tenant_id, store_id, provider, api_key_encrypted, secret_key_encrypted, square_merchant_id, mode, is_active)
		VALUES (gen_random_uuid(), ?, ?, 'square', 'sq-access', 'sq-refresh', 'SF-MERCHANT-1', 'test', true)`, tenantID, storeID).Error; err != nil {
		t.Fatal(err)
	}
	stub := &squareStub{orderID: "intent_" + orderID.String(), reference: orderID.String(), paid: true, amount: 10000}
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	h := (&WebhookHandler{db: db}).WithSquareBaseURL(srv.URL).WithSquareConnect(sqSigKey, sqHookURL)
	return &squareFixture{db: db, h: h, stub: stub, storeID: storeID, orderID: orderID}
}

func (f *squareFixture) paymentEvent(eventID string) string {
	return `{"merchant_id":"SF-MERCHANT-1","type":"payment.updated","event_id":"` + eventID + `",
	  "data":{"type":"payment","id":"PAY-1","object":{"payment":{"id":"PAY-1","order_id":"` + f.stub.orderID + `","status":"COMPLETED"}}}}`
}

func sign(body string) string {
	m := hmac.New(sha256.New, []byte(sqSigKey))
	m.Write([]byte(sqHookURL + body))
	return base64.StdEncoding.EncodeToString(m.Sum(nil))
}

func (f *squareFixture) post(t *testing.T, body, signature string) (int, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/connect-webhooks/square", f.h.HandleSquareConnectWebhook)
	req := httptest.NewRequest(http.MethodPost, "/connect-webhooks/square", strings.NewReader(body))
	req.Header.Set("X-Square-Hmacsha256-Signature", signature)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func TestSquareWebhook_PaidOrderIsRecorded(t *testing.T) {
	f := newSquareFixture(t)
	body := f.paymentEvent("EV-1")
	if code, resp := f.post(t, body, sign(body)); code != http.StatusOK {
		t.Fatalf("webhook = %d %s", code, resp)
	}
	status, payID := fetchCaptureTestRow(t, f.db, f.orderID)
	if status != "captured" || payID != "PAY-1" {
		t.Fatalf("transaction = %s / %s, want captured / PAY-1 (the refund target)", status, payID)
	}
	if f.stub.badToken {
		t.Fatal("Square was called without the seller's access token")
	}
}

func TestSquareWebhook_BadSignatureChangesNothing(t *testing.T) {
	f := newSquareFixture(t)
	body := f.paymentEvent("EV-2")
	if code, _ := f.post(t, body, sign(body+" ")); code != http.StatusForbidden {
		t.Fatalf("forged webhook = %d, want 403", code)
	}
	if status, _ := fetchCaptureTestRow(t, f.db, f.orderID); status != "pending" {
		t.Fatalf("transaction = %s after a forged event, want pending", status)
	}
}

func TestSquareWebhook_UnknownMerchantIgnored(t *testing.T) {
	f := newSquareFixture(t)
	body := strings.Replace(f.paymentEvent("EV-3"), "SF-MERCHANT-1", "SOMEONE-ELSE", 1)
	if code, resp := f.post(t, body, sign(body)); code != http.StatusOK || !strings.Contains(resp, "ignored") {
		t.Fatalf("unknown merchant = %d %s, want 200 ignored", code, resp)
	}
	if status, _ := fetchCaptureTestRow(t, f.db, f.orderID); status != "pending" {
		t.Fatalf("transaction = %s, want pending", status)
	}
}

func TestSquareWebhook_RevokedSwitchesSquareOff(t *testing.T) {
	f := newSquareFixture(t)
	body := `{"merchant_id":"SF-MERCHANT-1","type":"oauth.authorization.revoked","event_id":"EV-4","data":{"type":"revocation","object":{}}}`
	if code, _ := f.post(t, body, sign(body)); code != http.StatusOK {
		t.Fatalf("revoked = %d", code)
	}
	var active bool
	f.db.Raw(`SELECT is_active FROM payment_gateway_configs WHERE store_id = ? AND provider = 'square'`, f.storeID).Scan(&active)
	if active {
		t.Fatal("square still active after the seller revoked access")
	}
	// Later payment events for that store are ignored.
	ev := f.paymentEvent("EV-5")
	if _, resp := f.post(t, ev, sign(ev)); !strings.Contains(resp, "ignored") {
		t.Fatalf("event after revocation = %s, want ignored", resp)
	}
}

func TestSquareWebhook_SquareDownAsksForRetry(t *testing.T) {
	f := newSquareFixture(t)
	f.stub.down = true
	body := f.paymentEvent("EV-6")
	if code, _ := f.post(t, body, sign(body)); code != http.StatusServiceUnavailable {
		t.Fatalf("webhook with Square down = %d, want 503 so Square retries", code)
	}
	if status, _ := fetchCaptureTestRow(t, f.db, f.orderID); status != "pending" {
		t.Fatalf("transaction = %s, want pending", status)
	}
}

func TestConfirmPayment_SquarePaidOrderRecorded(t *testing.T) {
	f := newSquareFixture(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/orders/:id/confirm-payment", func(c *gin.Context) {
		c.Set("store", &stores.Store{ID: f.storeID.String()})
		f.h.HandleConfirmPayment(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/orders/"+f.orderID.String()+"/confirm-payment", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "payment.succeeded") {
		t.Fatalf("confirm = %d %s", w.Code, w.Body)
	}
	if status, payID := fetchCaptureTestRow(t, f.db, f.orderID); status != "captured" || payID != "PAY-1" {
		t.Fatalf("transaction = %s / %s", status, payID)
	}
}

func TestConfirmPayment_SquareWrongAmountNotRecorded(t *testing.T) {
	f := newSquareFixture(t)
	f.stub.amount = 100 // 1.00 EUR paid for a 100.00 order
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/orders/:id/confirm-payment", func(c *gin.Context) {
		c.Set("store", &stores.Store{ID: f.storeID.String()})
		f.h.HandleConfirmPayment(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/orders/"+f.orderID.String()+"/confirm-payment", nil))
	if w.Code != http.StatusConflict {
		t.Fatalf("confirm = %d %s, want 409 payment_mismatch", w.Code, w.Body)
	}
	if status, _ := fetchCaptureTestRow(t, f.db, f.orderID); status != "pending" {
		t.Fatalf("transaction = %s, want pending", status)
	}
}

// A read-back payment that does not cover the order is never recorded.
func TestSquareWebhook_WrongAmountNotRecorded(t *testing.T) {
	f := newSquareFixture(t)
	f.stub.amount = 100 // 1.00 EUR against a 100.00 order
	body := f.paymentEvent("EV-7")
	if code, _ := f.post(t, body, sign(body)); code != http.StatusOK {
		t.Fatalf("webhook = %d", code)
	}
	if status, _ := fetchCaptureTestRow(t, f.db, f.orderID); status != "pending" {
		t.Fatalf("transaction = %s after an underpayment, want pending", status)
	}
}

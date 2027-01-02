//go:build integration

package storefront

import (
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

// paypalStub serves one PayPal order. Token requests must carry the client
// secret; capture completes an approved order.
type paypalStub struct {
	mu        sync.Mutex
	orderID   string // PayPal's order id
	status    string
	customID  string
	value     string
	captured  bool
	badSecret bool
	down      bool
	clearing  bool // capture comes back PENDING (e.g. an eCheck)
}

func (s *paypalStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := func() map[string]any {
		pu := map[string]any{"custom_id": s.customID, "amount": map[string]string{"currency_code": "EUR", "value": s.value}}
		if s.captured {
			pu["payments"] = map[string]any{"captures": []any{map[string]any{
				"id": "CAP-1", "status": map[bool]string{false: "COMPLETED", true: "PENDING"}[s.clearing], "amount": map[string]string{"currency_code": "EUR", "value": s.value},
			}}}
		}
		return map[string]any{"id": s.orderID, "status": s.status, "purchase_units": []any{pu}}
	}
	if s.down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	switch {
	case r.URL.Path == "/v1/oauth2/token":
		if id, secret, _ := r.BasicAuth(); id != "cid" || secret != "csecret" {
			s.badSecret = true
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"t","expires_in":3600}`))
	case r.URL.Path == "/v2/checkout/orders/"+s.orderID+"/capture":
		if s.status != "APPROVED" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		s.status, s.captured = "COMPLETED", true
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(order())
	case r.URL.Path == "/v2/checkout/orders/"+s.orderID:
		_ = json.NewEncoder(w).Encode(order())
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

type paypalFixture struct {
	db      *gorm.DB
	h       *WebhookHandler
	stub    *paypalStub
	storeID uuid.UUID
	orderID uuid.UUID
}

func newPayPalFixture(t *testing.T, provider string) *paypalFixture {
	t.Helper()
	db := testdb.NewDB(t, "webhook_events", "payment_gateway_configs", "payment_transactions", "orders", "stores")
	tenantID, storeID, orderID := uuid.New(), uuid.New(), uuid.New()
	seedCaptureTestStore(t, db, storeID, tenantID)
	seedCaptureTestOrder(t, db, orderID, storeID, tenantID)
	seedCaptureTestPaymentTxn(t, db, tenantID, storeID, orderID, provider)
	// A webhook secret is saved too: PayPal must still get the client secret.
	if err := db.Exec(`INSERT INTO payment_gateway_configs (id, tenant_id, store_id, provider, api_key_encrypted, secret_key_encrypted, webhook_secret_encrypted, mode, is_active)
		VALUES (gen_random_uuid(), ?, ?, ?, 'cid', 'csecret', 'not-the-secret', 'test', true)`, tenantID, storeID, provider).Error; err != nil {
		t.Fatal(err)
	}
	stub := &paypalStub{orderID: "intent_" + orderID.String(), status: "APPROVED", customID: orderID.String(), value: "100.00"}
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	return &paypalFixture{db: db, h: (&WebhookHandler{db: db}).WithPayPalBaseURL(srv.URL), stub: stub, storeID: storeID, orderID: orderID}
}

func (f *paypalFixture) confirm(t *testing.T) (int, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/orders/:id/confirm-payment", func(c *gin.Context) {
		c.Set("store", &stores.Store{ID: f.storeID.String()})
		f.h.HandleConfirmPayment(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/orders/"+f.orderID.String()+"/confirm-payment", nil))
	return w.Code, w.Body.String()
}

func TestConfirmPayment_PayPalApprovedIsCapturedAndRecorded(t *testing.T) {
	f := newPayPalFixture(t, "paypal")

	code, body := f.confirm(t)
	if code != http.StatusOK || !strings.Contains(body, "payment.succeeded") {
		t.Fatalf("confirm = %d %s", code, body)
	}
	status, capID := fetchCaptureTestRow(t, f.db, f.orderID)
	if status != "captured" || capID != "CAP-1" {
		t.Fatalf("transaction = %s / %s, want captured / CAP-1 (the refund target)", status, capID)
	}
	if f.stub.badSecret {
		t.Fatal("PayPal was called with the wrong client secret")
	}
}

func TestConfirmPayment_PayPalNotApprovedLeavesOrderPending(t *testing.T) {
	f := newPayPalFixture(t, "paypal")
	f.stub.status = "PAYER_ACTION_REQUIRED"

	code, body := f.confirm(t)
	if code != http.StatusOK || !strings.Contains(body, "pending") {
		t.Fatalf("confirm = %d %s", code, body)
	}
	if status, _ := fetchCaptureTestRow(t, f.db, f.orderID); status != "pending" {
		t.Fatalf("transaction = %s, want pending", status)
	}
}

func TestConfirmPayment_PayPalClearingCaptureMarkedProcessing(t *testing.T) {
	f := newPayPalFixture(t, "paypal")
	f.stub.clearing = true

	code, body := f.confirm(t)
	if code != http.StatusOK || !strings.Contains(body, "payment.pending") {
		t.Fatalf("confirm = %d %s", code, body)
	}
	// The unpaid-order sweep skips processing, so a slow eCheck is not cancelled.
	if status, _ := fetchCaptureTestRow(t, f.db, f.orderID); status != "processing" {
		t.Fatalf("transaction = %s, want processing", status)
	}
}

func TestConfirmPayment_PayPalAmountMismatchRefused(t *testing.T) {
	f := newPayPalFixture(t, "paypal")
	f.stub.value = "1.00"

	if code, body := f.confirm(t); code != http.StatusConflict {
		t.Fatalf("confirm = %d %s, want 409", code, body)
	}
	if status, _ := fetchCaptureTestRow(t, f.db, f.orderID); status != "pending" {
		t.Fatalf("transaction = %s, want pending", status)
	}
}

func TestConfirmPayment_PayPalOtherOrderRefused(t *testing.T) {
	f := newPayPalFixture(t, "paypal")
	f.stub.customID = uuid.NewString()

	if code, body := f.confirm(t); code != http.StatusConflict {
		t.Fatalf("confirm = %d %s, want 409", code, body)
	}
}

func TestConfirmPayment_ProviderWithoutStatusCheckIsANoOp(t *testing.T) {
	f := newPayPalFixture(t, "stripe")

	code, body := f.confirm(t)
	if code != http.StatusOK || !strings.Contains(body, "nothing_to_confirm") {
		t.Fatalf("confirm = %d %s", code, body)
	}
	if status, _ := fetchCaptureTestRow(t, f.db, f.orderID); status != "pending" {
		t.Fatalf("transaction = %s, want pending", status)
	}
}

func TestPayPalWebhook_ApprovedEventCapturesWithClientSecret(t *testing.T) {
	f := newPayPalFixture(t, "paypal")
	var cfg webhookGatewayConfigRow
	if err := f.db.Where("store_id = ? AND provider = 'paypal'", f.storeID).First(&cfg).Error; err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	body := []byte(`{"id":"WH-1","event_type":"CHECKOUT.ORDER.APPROVED","resource":{"id":"` + f.stub.orderID + `"}}`)
	f.h.processWithConfig(c, c.Request.Context(), "paypal", body, cfg)

	if !strings.Contains(w.Body.String(), `"ok"`) {
		t.Fatalf("webhook = %s", w.Body.String())
	}
	if status, capID := fetchCaptureTestRow(t, f.db, f.orderID); status != "captured" || capID != "CAP-1" {
		t.Fatalf("transaction = %s / %s, want captured / CAP-1", status, capID)
	}
}

// PayPal retries a webhook only on a non-2xx reply. When we cannot reach PayPal
// to check the event, the money may be taken with no other way to record it.
func TestPayPalWebhook_PayPalUnreachableAsksForRetry(t *testing.T) {
	f := newPayPalFixture(t, "paypal")
	f.stub.down = true
	var cfg webhookGatewayConfigRow
	if err := f.db.Where("store_id = ? AND provider = 'paypal'", f.storeID).First(&cfg).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	body := []byte(`{"id":"WH-9","event_type":"CHECKOUT.ORDER.APPROVED","resource":{"id":"` + f.stub.orderID + `"}}`)
	f.h.processWithConfig(c, c.Request.Context(), "paypal", body, cfg)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("webhook = %d %s, want 503 so PayPal retries", w.Code, w.Body)
	}
	var n int64
	f.db.Raw(`SELECT count(*) FROM webhook_events WHERE provider_event_id = 'WH-9'`).Scan(&n)
	if n != 0 {
		t.Fatal("event recorded, so PayPal's retry would be dropped as a duplicate")
	}
}

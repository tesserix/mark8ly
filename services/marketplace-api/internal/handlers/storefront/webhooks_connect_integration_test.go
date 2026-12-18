//go:build integration

package storefront

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

const connectWebhookSecret = "whsec_connect_test"

func signConnect(payload []byte, secret string) string {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + string(payload)))
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func seedConnectRow(t *testing.T, db *gorm.DB, account string) uuid.UUID {
	t.Helper()
	storeID, tenantID := uuid.New(), uuid.New()
	seedCaptureTestStore(t, db, storeID, tenantID)
	if err := db.Exec(`INSERT INTO payment_gateway_configs (id, tenant_id, store_id, provider, api_key_encrypted, mode, is_active, stripe_account_id)
		VALUES (gen_random_uuid(), ?, ?, 'stripe', '', 'live', true, ?)`, tenantID, storeID, account).Error; err != nil {
		t.Fatal(err)
	}
	return storeID
}

func postConnect(t *testing.T, h *WebhookHandler, body, sig string) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.POST("/connect-webhooks/stripe", h.HandleStripeConnectWebhook)
	req := httptest.NewRequest(http.MethodPost, "/connect-webhooks/stripe", strings.NewReader(body))
	req.Header.Set("Stripe-Signature", sig)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	return w.Body.String()
}

func event(id, typ, account string) string {
	return eventFor(id, typ, account, true, "")
}

func eventFor(id, typ, account string, live bool, orderID string) string {
	return fmt.Sprintf(`{"id":%q,"type":%q,"account":%q,"livemode":%t,"data":{"object":{"id":"pi_x","amount":1000,"currency":"aud","metadata":{"order_id":%q}}}}`, id, typ, account, live, orderID)
}

func storedEvents(t *testing.T, db *gorm.DB, id string) int64 {
	t.Helper()
	var n int64
	db.Raw(`SELECT count(*) FROM webhook_events WHERE provider_event_id = ?`, id).Scan(&n)
	return n
}

func TestConnectWebhook_RejectsBadSignature(t *testing.T) {
	db := testdb.NewDB(t, "webhook_events", "payment_gateway_configs", "stores")
	seedConnectRow(t, db, "acct_w1")
	h := (&WebhookHandler{db: db}).WithStripeConnectWebhookSecret(connectWebhookSecret)
	body := event("evt_bad", "payment_intent.succeeded", "acct_w1")
	if got := postConnect(t, h, body, signConnect([]byte(body), "whsec_wrong")); !strings.Contains(got, "rejected") {
		t.Fatalf("got %s", got)
	}
	var n int64
	db.Raw(`SELECT count(*) FROM webhook_events`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d events stored for a bad signature", n)
	}
}

func TestConnectWebhook_UnknownAccountIgnored(t *testing.T) {
	db := testdb.NewDB(t, "webhook_events", "payment_gateway_configs", "stores")
	h := (&WebhookHandler{db: db}).WithStripeConnectWebhookSecret(connectWebhookSecret)
	body := event("evt_unknown", "payment_intent.succeeded", "acct_nobody")
	if got := postConnect(t, h, body, signConnect([]byte(body), connectWebhookSecret)); !strings.Contains(got, "ignored") {
		t.Fatalf("got %s", got)
	}
}

func TestConnectWebhook_RoutesKnownAccountToItsStore(t *testing.T) {
	db := testdb.NewDB(t, "webhook_events", "payment_gateway_configs", "stores")
	seedConnectRow(t, db, "acct_w2")
	h := (&WebhookHandler{db: db}).WithStripeConnectWebhookSecret(connectWebhookSecret)
	body := event("evt_known", "payment_intent.payment_failed", "acct_w2")
	body = strings.Replace(body, `"metadata":{`, `"client_secret":"private_token","receipt_email":"private@example.test","metadata":{"note":"private_note",`, 1)
	postConnect(t, h, body, signConnect([]byte(body), connectWebhookSecret))
	var n int64
	db.Raw(`SELECT count(*) FROM webhook_events WHERE provider = 'stripe' AND provider_event_id = 'evt_known'`).Scan(&n)
	if n != 1 {
		t.Fatalf("event not processed for its store (rows=%d)", n)
	}
	var summary string
	if err := db.Raw("SELECT payload::text FROM webhook_events WHERE provider_event_id='evt_known'").Scan(&summary).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(summary, "private") || strings.Contains(summary, "pi_x") || !strings.Contains(summary, "store_id") {
		t.Fatal("event history must contain only safe reconciliation metadata")
	}

}

// A seller who disconnects Mark8ly in their own Stripe dashboard stops being
// offered at checkout.
func TestConnectWebhook_DeauthorizedDeactivates(t *testing.T) {
	db := testdb.NewDB(t, "webhook_events", "payment_gateway_configs", "stores")
	storeID := seedConnectRow(t, db, "acct_w3")
	h := (&WebhookHandler{db: db}).WithStripeConnectWebhookSecret(connectWebhookSecret)
	body := fmt.Sprintf(`{"id":"evt_deauth","type":"account.application.deauthorized","account":"acct_w3","data":{"object":{"id":"ca_x"}}}`)
	postConnect(t, h, body, signConnect([]byte(body), connectWebhookSecret))
	var active bool
	db.Raw(`SELECT is_active FROM payment_gateway_configs WHERE store_id = ?`, storeID).Scan(&active)
	if active {
		t.Fatal("still active after deauthorization")
	}
}

// A test-mode event (free test cards) must never act on a live connection.
func TestConnectWebhook_TestModeEventIgnoredForLiveRow(t *testing.T) {
	db := testdb.NewDB(t, "webhook_events", "payment_gateway_configs", "stores")
	seedConnectRow(t, db, "acct_w4")
	h := (&WebhookHandler{db: db}).WithStripeConnectWebhookSecret(connectWebhookSecret)
	body := eventFor("evt_testmode", "payment_intent.succeeded", "acct_w4", false, "")
	if got := postConnect(t, h, body, signConnect([]byte(body), connectWebhookSecret)); !strings.Contains(got, "ignored") {
		t.Fatalf("got %s", got)
	}
	if storedEvents(t, db, "evt_testmode") != 0 {
		t.Fatal("test-mode event processed for a live connection")
	}
}

// An event signed for one store must not touch another store's order.
func TestConnectWebhook_OtherStoresOrderIgnored(t *testing.T) {
	db := testdb.NewDB(t, "webhook_events", "payment_gateway_configs", "orders", "stores")
	seedConnectRow(t, db, "acct_w5")
	victimStore, victimTenant, victimOrder := uuid.New(), uuid.New(), uuid.New()
	seedCaptureTestStore(t, db, victimStore, victimTenant)
	seedCaptureTestOrder(t, db, victimOrder, victimStore, victimTenant)
	h := (&WebhookHandler{db: db}).WithStripeConnectWebhookSecret(connectWebhookSecret)
	body := eventFor("evt_cross", "payment_intent.succeeded", "acct_w5", true, victimOrder.String())
	if got := postConnect(t, h, body, signConnect([]byte(body), connectWebhookSecret)); !strings.Contains(got, "ignored") {
		t.Fatalf("got %s", got)
	}
	if storedEvents(t, db, "evt_cross") != 0 {
		t.Fatal("event for another store's order was processed")
	}
}

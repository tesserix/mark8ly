//go:build integration

package admin_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

type paymentRow struct {
	APIKeyEncrypted        string
	SecretKeyEncrypted     string
	WebhookSecretEncrypted string
	IsActive               bool
}

// paymentRouter mounts the payment settings routes for an Indian store, the
// way the store middleware does in production.
func paymentRouter(t *testing.T, db *gorm.DB, h *admin.PaymentSettingsHandler) (*gin.Engine, string, string) {
	return paymentRouterIn(t, db, h, "IN", "INR")
}

func paymentRouterIn(t *testing.T, db *gorm.DB, h *admin.PaymentSettingsHandler, country, currency string) (*gin.Engine, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	storeID, tid := seedStoreRow(t, db, "")
	if err := db.Exec(`UPDATE stores SET country_code = ?, currency_code = ? WHERE id = ?`, country, currency, storeID).Error; err != nil {
		t.Fatal(err)
	}
	repo := stores.NewRepository(db)
	e := gin.New()
	g := e.Group("/admin/stores/:storeId", func(c *gin.Context) {
		s, err := repo.GetByIDForTenant(c.Request.Context(), storeID, tid)
		if err != nil {
			t.Fatalf("load store: %v", err)
		}
		c.Set("user_id", "u-1")
		c.Set("tenant_id", tid)
		c.Set("store", s)
	})
	g.PUT("/settings/payments/:provider", h.Upsert)
	g.DELETE("/settings/payments/:provider", h.Delete)
	g.POST("/settings/payments/:provider/test", h.TestConnection)
	g.POST("/settings/stripe-connect", h.StartStripeConnect)
	g.POST("/settings/stripe-connect/complete", h.CompleteStripeConnect)
	g.DELETE("/settings/stripe-connect", h.DisconnectStripe)
	g.POST("/settings/square-connect", h.StartSquareConnect)
	g.POST("/settings/square-connect/complete", h.CompleteSquareConnect)
	g.DELETE("/settings/square-connect", h.DisconnectSquare)
	return e, storeID, tid
}

func doPaymentJSON(t *testing.T, e *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	return w
}

func loadPaymentRow(t *testing.T, db *gorm.DB, storeID string) paymentRow {
	t.Helper()
	var r paymentRow
	if err := db.Raw(`SELECT api_key_encrypted, COALESCE(secret_key_encrypted,'') AS secret_key_encrypted,
		COALESCE(webhook_secret_encrypted,'') AS webhook_secret_encrypted, is_active
		FROM payment_gateway_configs WHERE store_id = ? AND provider = 'razorpay'`, storeID).Scan(&r).Error; err != nil {
		t.Fatal(err)
	}
	return r
}

// newPaymentHandler never reaches the real Razorpay: the key check goes to a
// local fake that accepts the keys unless a test points it elsewhere.
func newPaymentHandler(t *testing.T, db *gorm.DB, store carriersecrets.Store) *admin.PaymentSettingsHandler {
	return admin.NewPaymentSettingsHandler(db, country.NewRepository(db), crypto.NewNoopEncryptor(), slog.Default()).
		WithSecretStore(store).WithRazorpayBaseURL(fakeRazorpay(t, http.StatusOK).URL)
}

// Re-saving with the secret box left blank (toggling Active, changing mode)
// must keep the stored secret: the form says "leave blank to keep".
func TestIntegration_PaymentUpsert_BlankSecretKeepsStoredSecret(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor()))
	e, storeID, _ := paymentRouter(t, db, h)
	base := "/admin/stores/" + storeID + "/settings/payments/razorpay"

	if w := doPaymentJSON(t, e, http.MethodPut, base, `{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"ssssssssssssssssssssssss","mode":"test","is_active":true}`); w.Code >= 300 {
		t.Fatalf("first save: %d %s", w.Code, w.Body)
	}
	before := loadPaymentRow(t, db, storeID)
	if before.SecretKeyEncrypted == "" {
		t.Fatal("secret not stored on first save")
	}
	if w := doPaymentJSON(t, e, http.MethodPut, base, `{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"","mode":"test","is_active":false}`); w.Code >= 300 {
		t.Fatalf("second save: %d %s", w.Code, w.Body)
	}
	after := loadPaymentRow(t, db, storeID)
	if after.SecretKeyEncrypted != before.SecretKeyEncrypted {
		t.Fatalf("blank secret_key replaced the stored secret: %q -> %q", before.SecretKeyEncrypted, after.SecretKeyEncrypted)
	}
	if after.IsActive {
		t.Fatal("is_active not updated")
	}
}

// Removing a gateway must destroy every stored secret, the webhook secret too.
func TestIntegration_PaymentDelete_DestroysWebhookSecret(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	store := carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())
	h := newPaymentHandler(t, db, store)
	e, storeID, _ := paymentRouter(t, db, h)
	base := "/admin/stores/" + storeID + "/settings/payments/razorpay"

	if w := doPaymentJSON(t, e, http.MethodPut, base, `{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"ssssssssssssssssssssssss","webhook_secret":"whsecret-value-9876","mode":"test","is_active":true}`); w.Code >= 300 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	ref := loadPaymentRow(t, db, storeID).WebhookSecretEncrypted
	if ref == "" {
		t.Fatal("webhook secret not stored")
	}
	if w := doPaymentJSON(t, e, http.MethodDelete, base, ``); w.Code >= 300 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if v, err := store.Get(context.Background(), ref); err == nil && v != "" {
		t.Fatal("webhook secret still readable after delete")
	}
}

// The checklist's "Set up a payment gateway" step needs a gateway that is on.
func TestIntegration_SetupChecklist_InactiveGatewayDoesNotCount(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor()))
	e, storeID, tid := paymentRouter(t, db, h)
	base := "/admin/stores/" + storeID + "/settings/payments/razorpay"
	sid, tenant := uuid.MustParse(storeID), uuid.MustParse(tid)

	if w := doPaymentJSON(t, e, http.MethodPut, base, `{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"ssssssssssssssssssssssss","mode":"test","is_active":false}`); w.Code >= 300 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	if admin.ComputeSetupChecklistForTest(db, sid, tenant).HasPaymentProvider {
		t.Fatal("an inactive gateway ticked has_payment_provider")
	}
	if err := db.Exec(`UPDATE payment_gateway_configs SET is_active = true WHERE store_id = ?`, storeID).Error; err != nil {
		t.Fatal(err)
	}
	if !admin.ComputeSetupChecklistForTest(db, sid, tenant).HasPaymentProvider {
		t.Fatal("an active gateway did not tick has_payment_provider")
	}
}

// A test key saved as Live is refused, with nothing stored, so live checkout
// never runs on test keys.
func TestIntegration_PaymentUpsert_RazorpayRejectsTestKeyInLiveMode(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor()))
	e, storeID, _ := paymentRouter(t, db, h)

	w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/razorpay",
		`{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"ssssssssssssssssssssssss","mode":"live","is_active":true}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", w.Code, w.Body)
	}
	body := w.Body.String()
	for _, want := range []string{`"error":"invalid_key"`, `"field":"mode"`, `"This is a test key. Switch to Test mode, or paste your Live keys."`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body %s missing %s", body, want)
		}
	}
	var n int64
	db.Raw(`SELECT count(*) FROM payment_gateway_configs WHERE store_id = ?`, storeID).Scan(&n)
	if n != 0 {
		t.Fatalf("%d rows written for a refused key", n)
	}
}

// fakeRazorpay answers the key check with the given status.
func fakeRazorpay(t *testing.T, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"entity":"collection","count":0,"items":[]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func countPaymentRows(t *testing.T, db *gorm.DB, storeID string) int64 {
	t.Helper()
	var n int64
	db.Raw(`SELECT count(*) FROM payment_gateway_configs WHERE store_id = ?`, storeID).Scan(&n)
	return n
}

const goodRazorpayBody = `{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"ssssssssssssssssssssssss","mode":"test","is_active":true}`

func TestIntegration_PaymentUpsert_RazorpayRejectedKeysNotStored(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())).WithRazorpayBaseURL(fakeRazorpay(t, http.StatusUnauthorized).URL)
	e, storeID, _ := paymentRouter(t, db, h)

	w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/razorpay", goodRazorpayBody)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error":"keys_rejected"`) {
		t.Fatalf("got %d %s, want 400 keys_rejected", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), "Razorpay rejected these keys. Generate new keys in Razorpay and save them here.") {
		t.Fatalf("message missing: %s", w.Body)
	}
	if n := countPaymentRows(t, db, storeID); n != 0 {
		t.Fatalf("%d rows stored for rejected keys", n)
	}
}

func TestIntegration_PaymentUpsert_RazorpayUnavailableNotStored(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())).WithRazorpayBaseURL(fakeRazorpay(t, http.StatusServiceUnavailable).URL)
	e, storeID, _ := paymentRouter(t, db, h)

	w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/razorpay", goodRazorpayBody)
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), `"error":"provider_unavailable"`) {
		t.Fatalf("got %d %s, want 502 provider_unavailable", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), "We couldn't reach Razorpay to check your keys. Nothing was saved. Try again in a minute.") {
		t.Fatalf("message missing: %s", w.Body)
	}
	if n := countPaymentRows(t, db, storeID); n != 0 {
		t.Fatalf("%d rows stored while Razorpay was unreachable", n)
	}
}

func TestIntegration_PaymentTestConnection_RazorpayCallsProvider(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, _ := r.BasicAuth(); user != "rzp_test_aaaaaaaaaaaaaa" || pass != "ssssssssssssssssssssssss" {
			t.Errorf("test connection sent other keys: %s", user)
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())).WithRazorpayBaseURL(srv.URL)
	e, storeID, _ := paymentRouter(t, db, h)
	base := "/admin/stores/" + storeID + "/settings/payments/razorpay"
	if w := doPaymentJSON(t, e, http.MethodPut, base, goodRazorpayBody); w.Code >= 300 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}

	if w := doPaymentJSON(t, e, http.MethodPost, base+"/test", ``); !strings.Contains(w.Body.String(), `"success":true`) {
		t.Fatalf("working keys: %d %s", w.Code, w.Body)
	}
	status = http.StatusUnauthorized
	w := doPaymentJSON(t, e, http.MethodPost, base+"/test", ``)
	if !strings.Contains(w.Body.String(), `"success":false`) ||
		!strings.Contains(w.Body.String(), "Razorpay rejected these keys. Generate new keys in Razorpay and save them here.") {
		t.Fatalf("rejected keys: %d %s", w.Code, w.Body)
	}
}

// The first Razorpay save must include the Key Secret: without it nothing can
// be checked and checkout would run on an empty secret.
func TestIntegration_PaymentUpsert_RazorpayFirstSaveNeedsSecret(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor()))
	e, storeID, _ := paymentRouter(t, db, h)

	w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/razorpay",
		`{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"","mode":"test","is_active":true}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"field":"secret_key"`) ||
		!strings.Contains(w.Body.String(), "Paste the Key Secret from Razorpay.") {
		t.Fatalf("got %d %s, want 400 secret_key", w.Code, w.Body)
	}
	if n := countPaymentRows(t, db, storeID); n != 0 {
		t.Fatalf("%d rows stored without a secret", n)
	}
}

// A new Key ID saved with the secret left blank is checked against the stored
// secret, so a live Key ID never sits next to a test secret unchecked.
func TestIntegration_PaymentUpsert_RazorpayNewKeyIDCheckedWithStoredSecret(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	var calls []string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		calls = append(calls, user+":"+pass)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())).WithRazorpayBaseURL(srv.URL)
	e, storeID, _ := paymentRouter(t, db, h)
	base := "/admin/stores/" + storeID + "/settings/payments/razorpay"
	if w := doPaymentJSON(t, e, http.MethodPut, base, goodRazorpayBody); w.Code >= 300 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}

	// Same Key ID, blank secret: nothing new to prove, no call.
	calls = nil
	if w := doPaymentJSON(t, e, http.MethodPut, base, `{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"","mode":"test","is_active":false}`); w.Code >= 300 {
		t.Fatalf("toggle: %d %s", w.Code, w.Body)
	}
	if len(calls) != 0 {
		t.Fatalf("unchanged keys were re-checked: %v", calls)
	}

	// New live Key ID, blank secret: checked with the stored secret, refused.
	status = http.StatusUnauthorized
	w := doPaymentJSON(t, e, http.MethodPut, base, `{"api_key":"rzp_live_bbbbbbbbbbbbbb","secret_key":"","mode":"live","is_active":true}`)
	if len(calls) != 1 || calls[0] != "rzp_live_bbbbbbbbbbbbbb:ssssssssssssssssssssssss" {
		t.Fatalf("new Key ID not checked with the stored secret: %v", calls)
	}
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error":"keys_rejected"`) {
		t.Fatalf("got %d %s, want 400 keys_rejected", w.Code, w.Body)
	}
	if r := loadPaymentRow(t, db, storeID); r.IsActive {
		t.Fatal("refused change was saved")
	}
}

type ownerMailCapture struct {
	to   []string
	data []map[string]any
}

func (m *ownerMailCapture) Send(_ context.Context, tpl email.TemplateID, to string, data map[string]any) error {
	if tpl == email.TemplatePaymentSettingsChanged {
		m.to, m.data = append(m.to, to), append(m.data, data)
	}
	return nil
}

// Admins can change payments, so every save and removal emails the owner.
func TestIntegration_PaymentChange_EmailsOwner(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "store_subscriptions", "stores")
	mail := &ownerMailCapture{}
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())).
		WithOwnerAlerts(mail, "https://{slug}-admin.example.com")
	e, storeID, tid := paymentRouter(t, db, h)
	addr := "owner@example.com"
	if err := db.Create(&subscription.StoreSubscription{
		ID: uuid.New(), TenantID: uuid.MustParse(tid), StoreID: uuid.MustParse(storeID), StripeCustomerID: "cus_" + uuid.NewString()[:8],
		Plan: subscription.PlanStudio, Status: subscription.StatusTrialing,
		SubscriptionPeriod: subscription.PeriodMonthly, PriceTier: subscription.PriceTierDeveloped, Email: &addr,
	}).Error; err != nil {
		t.Fatal(err)
	}
	base := "/admin/stores/" + storeID + "/settings/payments/razorpay"

	if w := doPaymentJSON(t, e, http.MethodPut, base, `{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"ssssssssssssssssssssssss","mode":"test","is_active":true}`); w.Code >= 300 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	if w := doPaymentJSON(t, e, http.MethodDelete, base, ``); w.Code >= 300 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if len(mail.to) != 2 || mail.to[0] != "owner@example.com" || mail.to[1] != "owner@example.com" {
		t.Fatalf("owner emails = %v, want two to owner@example.com", mail.to)
	}
	if mail.data[0]["change"] != "Razorpay settings were saved" || mail.data[1]["change"] != "Razorpay was removed" {
		t.Fatalf("changes = %v / %v", mail.data[0]["change"], mail.data[1]["change"])
	}
	if !strings.HasSuffix(mail.data[0]["settings_url"].(string), "-admin.example.com/settings/payments") {
		t.Fatalf("settings_url = %v", mail.data[0]["settings_url"])
	}
}

// A rejected save changes nothing, so the owner is not emailed.
func TestIntegration_PaymentChange_RejectedSaveDoesNotEmailOwner(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	mail := &ownerMailCapture{}
	h := admin.NewPaymentSettingsHandler(db, country.NewRepository(db), crypto.NewNoopEncryptor(), slog.Default()).
		WithSecretStore(carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())).
		WithRazorpayBaseURL(fakeRazorpay(t, http.StatusUnauthorized).URL).
		WithOwnerAlerts(mail, "")
	e, storeID, _ := paymentRouter(t, db, h)
	w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/razorpay", `{"api_key":"rzp_test_aaaaaaaaaaaaaa","secret_key":"ssssssssssssssssssssssss","mode":"test","is_active":true}`)
	if w.Code < 300 {
		t.Fatalf("save unexpectedly succeeded: %d", w.Code)
	}
	if len(mail.to) != 0 {
		t.Fatalf("owner emailed for a rejected save: %v", mail.to)
	}
}

// F184: the first TaxJar save inserted a deleted_at column the table does not
// have, so every US store got "failed to save TaxJar configuration".
func TestIntegration_TaxJarUpsert_FirstSaveStoresRow(t *testing.T) {
	db := testdb.NewDB(t, "tax_provider_configs", "stores")
	gin.SetMode(gin.TestMode)
	storeID, tid := seedStoreRow(t, db, "")
	if err := db.Exec(`UPDATE stores SET country_code = 'US', currency_code = 'USD' WHERE id = ?`, storeID).Error; err != nil {
		t.Fatal(err)
	}
	repo := stores.NewRepository(db)
	h := admin.NewTaxSettingsHandler(db, country.NewRepository(db), crypto.NewNoopEncryptor(), slog.Default()).
		WithSecretStore(carriersecrets.NewFakeStore(crypto.NewNoopEncryptor()))
	e := gin.New()
	e.PUT("/admin/stores/:storeId/settings/tax/taxjar", func(c *gin.Context) {
		s, err := repo.GetByIDForTenant(c.Request.Context(), storeID, tid)
		if err != nil {
			t.Fatalf("load store: %v", err)
		}
		c.Set("tenant_id", tid)
		c.Set("store", s)
	}, h.UpsertTaxJar)
	path := "/admin/stores/" + storeID + "/settings/tax/taxjar"

	for i, body := range []string{`{"api_key":"fake-taxjar-key-one","mode":"test"}`, `{"api_key":"fake-taxjar-key-two","mode":"live"}`} {
		if w := doPaymentJSON(t, e, http.MethodPut, path, body); w.Code != http.StatusOK {
			t.Fatalf("save %d: %d %s", i+1, w.Code, w.Body)
		}
	}
	var row struct {
		Mode     string
		IsActive bool
		Count    int
	}
	if err := db.Raw(`SELECT max(mode) AS mode, bool_and(is_active) AS is_active, count(*) AS count
		FROM tax_provider_configs WHERE store_id = ? AND provider = 'taxjar'`, storeID).Scan(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Count != 1 || row.Mode != "live" || !row.IsActive {
		t.Fatalf("row = %+v, want one active live row", row)
	}
}

func fakePayPalToken(t *testing.T, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"access_token":"t","expires_in":3600}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

const goodPayPalBody = `{"api_key":"client-id","secret_key":"client-secret","mode":"test","is_active":true}`

func TestIntegration_PaymentUpsert_PayPalKeysCheckedBeforeSaving(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		code   int
		error  string
		rows   int64
	}{
		{"accepted", http.StatusOK, http.StatusOK, "", 1},
		{"rejected", http.StatusUnauthorized, http.StatusBadRequest, "keys_rejected", 0},
		{"unreachable", http.StatusServiceUnavailable, http.StatusBadGateway, "provider_unavailable", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := testdb.NewDB(t, "payment_gateway_configs", "stores")
			h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())).WithPayPalBaseURL(fakePayPalToken(t, tc.status).URL)
			e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")

			w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/paypal", goodPayPalBody)
			if w.Code != tc.code || (tc.error != "" && !strings.Contains(w.Body.String(), `"error":"`+tc.error+`"`)) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, tc.code, tc.error)
			}
			if n := countPaymentRows(t, db, storeID); n != tc.rows {
				t.Fatalf("%d rows stored, want %d", n, tc.rows)
			}
		})
	}
}

// India is left out of PayPal: it stopped domestic payments there in 2021.
func TestIntegration_PaymentUpsert_PayPalNotOfferedInIndia(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	h := newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())).WithPayPalBaseURL(fakePayPalToken(t, http.StatusOK).URL)
	e, storeID, _ := paymentRouter(t, db, h)

	if w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/paypal", goodPayPalBody); w.Code != http.StatusBadRequest {
		t.Fatalf("got %d %s, want 400", w.Code, w.Body)
	}
}

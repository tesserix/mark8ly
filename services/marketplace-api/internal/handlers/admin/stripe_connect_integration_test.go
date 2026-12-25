//go:build integration

package admin_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// fakeStripeOAuth stands in for connect.stripe.com. tokenStatus is what the
// token exchange answers; deauthorized records disconnect calls.
type fakeStripeOAuth struct {
	srv          *httptest.Server
	mu           sync.Mutex
	tokenStatus  int
	accountID    string
	livemode     bool
	deauthorized []string
	// accountStatus is what GET /v1/account answers (0 = 200).
	accountStatus   int
	paymentsBlocked bool
}

func newFakeStripeOAuth(t *testing.T) *fakeStripeOAuth {
	t.Helper()
	f := &fakeStripeOAuth{tokenStatus: http.StatusOK, accountID: "acct_conn1", livemode: true}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if user, _, _ := r.BasicAuth(); user != "sk_test_platform" {
			t.Errorf("%s authenticated as %q, want the platform key", r.URL.Path, user)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/oauth/token":
			if form.Get("grant_type") != "authorization_code" || form.Get("code") != "ac_good" {
				t.Errorf("token form = %v", form)
			}
			w.WriteHeader(f.tokenStatus)
			if f.tokenStatus == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{"stripe_user_id": f.accountID, "livemode": f.livemode})
			} else {
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			}
		case "/oauth/deauthorize":
			f.deauthorized = append(f.deauthorized, form.Get("stripe_user_id"))
			_ = json.NewEncoder(w).Encode(map[string]any{"stripe_user_id": form.Get("stripe_user_id")})
		case "/v1/account":
			if got := r.Header.Get("Stripe-Account"); got != f.accountID {
				t.Errorf("account check for %q, want %q", got, f.accountID)
			}
			if f.accountStatus != 0 {
				w.WriteHeader(f.accountStatus)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": f.accountID, "charges_enabled": !f.paymentsBlocked, "payouts_enabled": true})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func connectHandler(t *testing.T, db *gorm.DB, oauth *fakeStripeOAuth) *admin.PaymentSettingsHandler {
	return newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())).
		WithStripeConnect(admin.StripeConnectConfig{
			ClientID:    "ca_test",
			PlatformKey: "sk_test_platform",
			StateKey:    []byte("0123456789abcdef0123456789abcdef"),
			RedirectURL: "https://admin.dev.mark8ly.com/payments/stripe/callback",
			OAuthBase:   oauth.srv.URL,
			APIBase:     oauth.srv.URL,
		})
}

// startState begins a connection and returns the state Stripe would hand back.
func startState(t *testing.T, e *gin.Engine, storeID string) string {
	t.Helper()
	w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect", ``)
	if w.Code != http.StatusOK {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	var body struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	u, err := url.Parse(body.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("client_id") != "ca_test" || q.Get("scope") != "read_write" || q.Get("response_type") != "code" ||
		q.Get("redirect_uri") != "https://admin.dev.mark8ly.com/payments/stripe/callback" || q.Get("state") == "" {
		t.Fatalf("authorize url = %s", body.URL)
	}
	return q.Get("state")
}

func TestIntegration_StripeConnect_ConnectsAndStoresNoKeys(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	oauth := newFakeStripeOAuth(t)
	e, storeID, _ := paymentRouterIn(t, db, connectHandler(t, db, oauth), "AU", "AUD")
	state := startState(t, e, storeID)

	w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect/complete",
		`{"code":"ac_good","state":"`+state+`"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"connection":"connect"`) ||
		!strings.Contains(w.Body.String(), `"stripe_account_id":"acct_conn1"`) {
		t.Fatalf("complete: %d %s", w.Code, w.Body)
	}
	var row struct {
		APIKeyEncrypted string
		StripeAccountID string
		Mode            string
		IsActive        bool
	}
	db.Raw(`SELECT api_key_encrypted, stripe_account_id, mode, is_active FROM payment_gateway_configs WHERE store_id = ? AND provider = 'stripe'`, storeID).Scan(&row)
	if row.StripeAccountID != "acct_conn1" || row.Mode != "live" || !row.IsActive || row.APIKeyEncrypted != "" {
		t.Fatalf("row = %+v", row)
	}
}

func TestIntegration_StripeConnect_RejectsBadState(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	oauth := newFakeStripeOAuth(t)
	h := connectHandler(t, db, oauth)
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	other, otherStore, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	foreign := startState(t, other, otherStore)

	for name, state := range map[string]string{"tampered": "x" + startState(t, e, storeID), "other store": foreign, "empty": ""} {
		w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect/complete",
			`{"code":"ac_good","state":"`+state+`"}`)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error":"invalid_state"`) {
			t.Fatalf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if n := countPaymentRows(t, db, storeID); n != 0 {
		t.Fatalf("%d rows written for a bad state", n)
	}
}

// Switching from keys keeps the key row untouched when Stripe refuses, and
// destroys the stored keys once the connection succeeds.
func TestIntegration_StripeConnect_SwitchFromKeys(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	oauth := newFakeStripeOAuth(t)
	store := carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())
	h := newPaymentHandler(t, db, store).
		WithStripeConnect(admin.StripeConnectConfig{ClientID: "ca_test", PlatformKey: "sk_test_platform",
			StateKey: []byte("0123456789abcdef0123456789abcdef"), RedirectURL: "https://admin.dev.mark8ly.com/payments/stripe/callback", OAuthBase: oauth.srv.URL})
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	if w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/stripe",
		`{"api_key":"sk_test_xxxxxxxx","mode":"test","is_active":true}`); w.Code >= 300 {
		t.Fatalf("key save: %d %s", w.Code, w.Body)
	}
	var keyRef string
	db.Raw(`SELECT api_key_encrypted FROM payment_gateway_configs WHERE store_id = ?`, storeID).Scan(&keyRef)

	oauth.tokenStatus = http.StatusBadRequest
	w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect/complete",
		`{"code":"ac_good","state":"`+startState(t, e, storeID)+`"}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error":"connect_failed"`) {
		t.Fatalf("refused exchange: %d %s", w.Code, w.Body)
	}
	var still string
	db.Raw(`SELECT api_key_encrypted FROM payment_gateway_configs WHERE store_id = ?`, storeID).Scan(&still)
	if still != keyRef {
		t.Fatal("a failed connection changed the key row")
	}

	oauth.tokenStatus = http.StatusOK
	w = doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect/complete",
		`{"code":"ac_good","state":"`+startState(t, e, storeID)+`"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("switch: %d %s", w.Code, w.Body)
	}
	if v, err := store.Get(t.Context(), keyRef); err == nil && v != "" {
		t.Fatal("the old Stripe key is still readable after switching")
	}
}

func TestIntegration_StripeConnect_Disconnect(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	oauth := newFakeStripeOAuth(t)
	e, storeID, _ := paymentRouterIn(t, db, connectHandler(t, db, oauth), "AU", "AUD")
	doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect/complete",
		`{"code":"ac_good","state":"`+startState(t, e, storeID)+`"}`)

	w := doPaymentJSON(t, e, http.MethodDelete, "/admin/stores/"+storeID+"/settings/stripe-connect", ``)
	if w.Code != http.StatusNoContent {
		t.Fatalf("disconnect: %d %s", w.Code, w.Body)
	}
	if len(oauth.deauthorized) != 1 || oauth.deauthorized[0] != "acct_conn1" {
		t.Fatalf("deauthorized = %v", oauth.deauthorized)
	}
	if n := countPaymentRows(t, db, storeID); n != 0 {
		t.Fatalf("%d rows left after disconnect", n)
	}
}

func TestIntegration_StripeConnect_UnavailableWhenNotConfigured(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	e, storeID, _ := paymentRouterIn(t, db, newPaymentHandler(t, db, carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())), "AU", "AUD")
	w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect", ``)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"error":"connect_unavailable"`) {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
}

func TestIntegration_StripeConnect_RefusedWhereStripeIsNotOffered(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	e, storeID, _ := paymentRouterIn(t, db, connectHandler(t, db, newFakeStripeOAuth(t)), "IN", "INR")
	w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect", ``)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("India store start: %d %s", w.Code, w.Body)
	}
}

// Saving Stripe keys on a connected store switches it back to keys, so the
// new keys are the ones checkout uses.
func TestIntegration_StripeConnect_KeySaveSwitchesBackToKeys(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	oauth := newFakeStripeOAuth(t)
	e, storeID, _ := paymentRouterIn(t, db, connectHandler(t, db, oauth), "AU", "AUD")
	doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect/complete",
		`{"code":"ac_good","state":"`+startState(t, e, storeID)+`"}`)

	w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/stripe",
		`{"api_key":"sk_test_xxxxxxxx","mode":"test","is_active":true}`)
	if w.Code >= 300 || !strings.Contains(w.Body.String(), `"connection":"keys"`) {
		t.Fatalf("key save: %d %s", w.Code, w.Body)
	}
	var acct *string
	db.Raw(`SELECT stripe_account_id FROM payment_gateway_configs WHERE store_id = ?`, storeID).Scan(&acct)
	if acct != nil {
		t.Fatalf("stripe_account_id still %q after a key save", *acct)
	}
}

// An account already connected to another store is refused, and Mark8ly
// gives the access back to Stripe instead of keeping an unrecorded grant.
func TestIntegration_StripeConnect_AccountInUseIsDeauthorized(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	oauth := newFakeStripeOAuth(t)
	h := connectHandler(t, db, oauth)
	first, firstStore, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	if w := doPaymentJSON(t, first, http.MethodPost, "/admin/stores/"+firstStore+"/settings/stripe-connect/complete",
		`{"code":"ac_good","state":"`+startState(t, first, firstStore)+`"}`); w.Code != http.StatusOK {
		t.Fatalf("first connect: %d %s", w.Code, w.Body)
	}

	second, secondStore, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	w := doPaymentJSON(t, second, http.MethodPost, "/admin/stores/"+secondStore+"/settings/stripe-connect/complete",
		`{"code":"ac_good","state":"`+startState(t, second, secondStore)+`"}`)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"error":"account_in_use"`) {
		t.Fatalf("second connect: %d %s", w.Code, w.Body)
	}
	if len(oauth.deauthorized) != 1 || oauth.deauthorized[0] != "acct_conn1" {
		t.Fatalf("deauthorized = %v, want the refused account", oauth.deauthorized)
	}
	if n := countPaymentRows(t, db, firstStore); n != 1 {
		t.Fatal("the first store's connection was touched")
	}
}

// "Test connection" on a one-click store asks Stripe whether Mark8ly can
// still act on that account; there is no pasted key to check.
func TestIntegration_StripeConnect_TestConnection(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	oauth := newFakeStripeOAuth(t)
	e, storeID, _ := paymentRouterIn(t, db, connectHandler(t, db, oauth), "AU", "AUD")
	if w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect/complete",
		`{"code":"ac_good","state":"`+startState(t, e, storeID)+`"}`); w.Code != http.StatusOK {
		t.Fatalf("connect: %d %s", w.Code, w.Body)
	}
	test := "/admin/stores/" + storeID + "/settings/payments/stripe/test"
	if w := doPaymentJSON(t, e, http.MethodPost, test, ``); !strings.Contains(w.Body.String(), `"success":true`) {
		t.Fatalf("connected account: %s", w.Body)
	}
	oauth.mu.Lock()
	oauth.paymentsBlocked = true
	oauth.mu.Unlock()
	if w := doPaymentJSON(t, e, http.MethodPost, test, ""); !strings.Contains(w.Body.String(), `"success":false`) {
		t.Fatal("disabled charges must not pass verification")
	}
	oauth.mu.Lock()
	oauth.accountStatus = http.StatusForbidden
	oauth.mu.Unlock()
	if w := doPaymentJSON(t, e, http.MethodPost, test, ``); !strings.Contains(w.Body.String(), `"success":false`) ||
		!strings.Contains(w.Body.String(), "Reconnect") {
		t.Fatalf("revoked account: %s", w.Body)
	}
}

// A new Stripe account must open in the store's country, not the platform's.
func TestIntegration_StripeConnect_PrefillsStoreCountry(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	oauth := newFakeStripeOAuth(t)
	e, storeID, _ := paymentRouterIn(t, db, connectHandler(t, db, oauth), "GB", "GBP")
	w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/stripe-connect", ``)
	var body struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	u, err := url.Parse(body.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("stripe_user[country]"); got != "GB" {
		t.Fatalf("stripe_user[country] = %q, want GB (url %s)", got, body.URL)
	}
}

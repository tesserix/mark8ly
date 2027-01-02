//go:build integration

package admin_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
	"github.com/mark8ly/marketplace-api/internal/payment"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// fakeSquareOAuth stands in for connect.squareupsandbox.com: OAuth token and
// revoke, and the main location for the tokens it issued.
type fakeSquareOAuth struct {
	srv           *httptest.Server
	mu            sync.Mutex
	merchant      string
	currency      string
	refreshStatus int
	refreshes     int
	revoked       []string
}

func newFakeSquareOAuth(t *testing.T) *fakeSquareOAuth {
	t.Helper()
	f := &fakeSquareOAuth{merchant: "MERCHANT-1", currency: "AUD", refreshStatus: http.StatusOK}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/oauth2/token":
			if body["client_id"] != "sandbox-sq0idb-app" || body["client_secret"] != "app-secret" {
				t.Errorf("token request without the app credentials: %v", body)
			}
			switch body["grant_type"] {
			case "authorization_code":
				if body["code"] != "sq_good" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "acc-1", "refresh_token": "ref-1", "merchant_id": f.merchant, "expires_at": time.Now().Add(720 * time.Hour)})
			case "refresh_token":
				f.refreshes++
				if body["refresh_token"] != "ref-1" {
					t.Errorf("refresh with %v, want the stored refresh token", body["refresh_token"])
				}
				w.WriteHeader(f.refreshStatus)
				if f.refreshStatus == http.StatusOK {
					_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "acc-2", "refresh_token": "ref-1", "merchant_id": f.merchant, "expires_at": time.Now().Add(720 * time.Hour)})
				}
			}
		case "/oauth2/revoke":
			if r.Header.Get("Authorization") != "Client app-secret" {
				t.Errorf("revoke auth = %q", r.Header.Get("Authorization"))
			}
			f.revoked = append(f.revoked, body["merchant_id"].(string))
			_, _ = w.Write([]byte(`{"success":true}`))
		case "/v2/locations/main":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer acc-") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"location": map[string]any{
				"id": "LOC1", "currency": f.currency, "status": "ACTIVE", "capabilities": []string{"CREDIT_CARD_PROCESSING"},
			}})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func squareHandler(t *testing.T, db *gorm.DB, f *fakeSquareOAuth) (*admin.PaymentSettingsHandler, carriersecrets.Store) {
	store := carriersecrets.NewFakeStore(crypto.NewNoopEncryptor())
	return newPaymentHandler(t, db, store).WithSquareConnect(admin.SquareConnectConfig{
		OAuth:    payment.SquareOAuth{AppID: "sandbox-sq0idb-app", AppSecret: "app-secret", BaseURL: f.srv.URL},
		StateKey: []byte("0123456789abcdef0123456789abcdef"),
	}), store
}

func startSquare(t *testing.T, e *gin.Engine, storeID string) string {
	t.Helper()
	w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/square-connect", ``)
	if w.Code != http.StatusOK {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	var body struct{ URL string }
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	u, _ := url.Parse(body.URL)
	q := u.Query()
	if u.Path != "/oauth2/authorize" || q.Get("client_id") != "sandbox-sq0idb-app" || q.Get("scope") != payment.SquareScopes ||
		q.Get("session") != "false" || q.Get("state") == "" {
		t.Fatalf("authorize url = %s", body.URL)
	}
	return q.Get("state")
}

type squareRow struct {
	APIKeyEncrypted    string
	SecretKeyEncrypted string
	SquareMerchantID   string
	Mode               string
	IsActive           bool
	TokenRefreshedAt   *time.Time
}

func loadSquareRow(t *testing.T, db *gorm.DB, storeID string) (squareRow, bool) {
	t.Helper()
	var r squareRow
	res := db.Raw(`SELECT api_key_encrypted, secret_key_encrypted, COALESCE(square_merchant_id,'') AS square_merchant_id, mode, is_active, token_refreshed_at
		FROM payment_gateway_configs WHERE store_id = ? AND provider = 'square'`, storeID).Scan(&r)
	return r, res.RowsAffected == 1
}

func completeSquare(t *testing.T, e *gin.Engine, storeID, code, state string) *httptest.ResponseRecorder {
	return doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/square-connect/complete", `{"code":"`+code+`","state":"`+state+`"}`)
}

func TestIntegration_SquareConnect_StoresTokensForTheStore(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	h, secrets := squareHandler(t, db, f)
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")

	w := completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"connection":"connect"`) || !strings.Contains(w.Body.String(), `"square_merchant_id":"MERCHANT-1"`) {
		t.Fatalf("complete: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "acc-1") || strings.Contains(w.Body.String(), "ref-1") {
		t.Fatal("a token was sent back to the browser")
	}
	row, ok := loadSquareRow(t, db, storeID)
	if !ok || row.SquareMerchantID != "MERCHANT-1" || row.Mode != "test" || !row.IsActive || row.TokenRefreshedAt == nil {
		t.Fatalf("row = %+v", row)
	}
	if access, _ := secrets.Get(context.Background(), row.APIKeyEncrypted); access != "acc-1" {
		t.Fatalf("stored access token = %q", access)
	}
	if refresh, _ := secrets.Get(context.Background(), row.SecretKeyEncrypted); refresh != "ref-1" {
		t.Fatalf("stored refresh token = %q", refresh)
	}
}

func TestIntegration_SquareConnect_RefusesForgedState(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	h, _ := squareHandler(t, db, newFakeSquareOAuth(t))
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	e2, otherStore, _ := paymentRouterIn(t, db, h, "AU", "AUD")

	for name, state := range map[string]string{
		"tampered":      startSquare(t, e, storeID) + "x",
		"other store":   startSquare(t, e2, otherStore),
		"not our state": "abc.def",
	} {
		if w := completeSquare(t, e, storeID, "sq_good", state); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", name, w.Code, w.Body)
		}
	}
	if _, ok := loadSquareRow(t, db, storeID); ok {
		t.Fatal("a row was saved from a forged state")
	}
}

func TestIntegration_SquareConnect_RefusesLocationInAnotherCurrency(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	f.currency = "USD"
	h, _ := squareHandler(t, db, f)
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")

	w := completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "USD") {
		t.Fatalf("complete: %d %s, want 400 naming the location's currency", w.Code, w.Body)
	}
	if _, ok := loadSquareRow(t, db, storeID); ok {
		t.Fatal("saved a Square account that can't charge in the store's currency")
	}
	if len(f.revoked) != 1 {
		t.Fatalf("revoked = %v, want the unused grant handed back", f.revoked)
	}
}

func TestIntegration_SquareConnect_AccountUsedByAnotherStore(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	h, _ := squareHandler(t, db, f)
	e, first, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	if w := completeSquare(t, e, first, "sq_good", startSquare(t, e, first)); w.Code != http.StatusOK {
		t.Fatalf("first: %d %s", w.Code, w.Body)
	}
	e2, second, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	if w := completeSquare(t, e2, second, "sq_good", startSquare(t, e2, second)); w.Code != http.StatusConflict {
		t.Fatalf("second: %d %s, want 409", w.Code, w.Body)
	}
	if _, ok := loadSquareRow(t, db, second); ok {
		t.Fatal("second store saved an account already connected elsewhere")
	}
	if len(f.revoked) != 0 {
		t.Fatalf("revoked %v: refusing the second store cut off the first store's Square", f.revoked)
	}
	if row, ok := loadSquareRow(t, db, first); !ok || !row.IsActive {
		t.Fatal("the first store's connection was disturbed")
	}
}

func TestIntegration_SquareConnect_Disconnect(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	h, secrets := squareHandler(t, db, f)
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	row, _ := loadSquareRow(t, db, storeID)

	if w := doPaymentJSON(t, e, http.MethodDelete, "/admin/stores/"+storeID+"/settings/square-connect", ``); w.Code != http.StatusNoContent {
		t.Fatalf("disconnect: %d %s", w.Code, w.Body)
	}
	if _, ok := loadSquareRow(t, db, storeID); ok {
		t.Fatal("row still there after disconnect")
	}
	if len(f.revoked) != 1 || f.revoked[0] != "MERCHANT-1" {
		t.Fatalf("revoked = %v", f.revoked)
	}
	if v, err := secrets.Get(context.Background(), row.APIKeyEncrypted); err == nil && v != "" {
		t.Fatal("access token still stored after disconnect")
	}
}

func TestIntegration_SquareConnect_KeysCannotBePasted(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	h, _ := squareHandler(t, db, newFakeSquareOAuth(t))
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/square", `{"api_key":"EAAAxxxx","mode":"test","is_active":true}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("pasted square key: %d %s, want 400", w.Code, w.Body)
	}
}

func TestIntegration_SquareTokens_RenewedAfterAWeek(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	h, secrets := squareHandler(t, db, f)
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	ctx := context.Background()

	// Connected today: nothing to renew.
	if n, err := h.RefreshSquareTokens(ctx, 10); err != nil || n != 0 || f.refreshes != 0 {
		t.Fatalf("fresh token renewed: n=%d err=%v calls=%d", n, err, f.refreshes)
	}
	db.Exec(`UPDATE payment_gateway_configs SET token_refreshed_at = now() - interval '8 days' WHERE store_id = ?`, storeID)
	before, _ := loadSquareRow(t, db, storeID)
	if n, err := h.RefreshSquareTokens(ctx, 10); err != nil || n != 1 {
		t.Fatalf("renew: n=%d err=%v", n, err)
	}
	after, _ := loadSquareRow(t, db, storeID)
	if access, _ := secrets.Get(ctx, after.APIKeyEncrypted); access != "acc-2" {
		t.Fatalf("access token after renewal = %q, want acc-2", access)
	}
	if !after.TokenRefreshedAt.After(time.Now().Add(-time.Minute)) || !after.IsActive {
		t.Fatalf("row after renewal = %+v", after)
	}
	if before.APIKeyEncrypted != after.APIKeyEncrypted {
		if v, err := secrets.Get(ctx, before.APIKeyEncrypted); err == nil && v != "" {
			t.Fatal("old access token still stored")
		}
	}
}

func TestIntegration_SquareTokens_RevokedSwitchesSquareOff(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	h, _ := squareHandler(t, db, f)
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	db.Exec(`UPDATE payment_gateway_configs SET token_refreshed_at = now() - interval '8 days' WHERE store_id = ?`, storeID)

	f.refreshStatus = http.StatusUnauthorized
	if _, err := h.RefreshSquareTokens(context.Background(), 10); err != nil {
		t.Fatal(err)
	}
	if row, _ := loadSquareRow(t, db, storeID); row.IsActive {
		t.Fatal("Square still offered after the seller removed Mark8ly's access")
	}

	// A Square outage is not a revocation: the store keeps Square.
	db.Exec(`UPDATE payment_gateway_configs SET is_active = true WHERE store_id = ?`, storeID)
	f.refreshStatus = http.StatusServiceUnavailable
	_, _ = h.RefreshSquareTokens(context.Background(), 10)
	if row, _ := loadSquareRow(t, db, storeID); !row.IsActive {
		t.Fatal("a Square outage switched Square off")
	}
}

func TestIntegration_SquareTest_ChecksAccess(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	h, _ := squareHandler(t, db, f)
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	w := doPaymentJSON(t, e, http.MethodPost, "/admin/stores/"+storeID+"/settings/payments/square/test", ``)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"success":true`) {
		t.Fatalf("test connection: %d %s", w.Code, w.Body)
	}
}

// Refusing a location for a merchant another store already uses must not
// revoke: Square revokes by merchant, which would cut that store off.
func TestIntegration_SquareConnect_LocationRefusalKeepsOtherStoresGrant(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	h, _ := squareHandler(t, db, f)
	e, first, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	completeSquare(t, e, first, "sq_good", startSquare(t, e, first))
	e2, second, _ := paymentRouterIn(t, db, h, "CA", "CAD") // AUD location, CAD store
	if w := completeSquare(t, e2, second, "sq_good", startSquare(t, e2, second)); w.Code != http.StatusBadRequest {
		t.Fatalf("second: %d %s", w.Code, w.Body)
	}
	if len(f.revoked) != 0 {
		t.Fatalf("revoked %v: the first store's grant was revoked", f.revoked)
	}
}

// Each write of a token goes to a new secret, so a reconnect that fails
// never touches the tokens checkout is using, and old ones are destroyed.
func TestIntegration_SquareConnect_ReconnectUsesNewSecrets(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	h, secrets := squareHandler(t, db, f)
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	before, _ := loadSquareRow(t, db, storeID)
	completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	after, _ := loadSquareRow(t, db, storeID)
	if after.APIKeyEncrypted == before.APIKeyEncrypted || after.SecretKeyEncrypted == before.SecretKeyEncrypted {
		t.Fatal("reconnect rewrote the live secrets in place")
	}
	if v, err := secrets.Get(context.Background(), before.APIKeyEncrypted); err == nil && v != "" {
		t.Fatal("old access token still stored after reconnect")
	}
}

// A renewal that loaded the row before a reconnect must not write the old
// account's token over the new one.
func TestIntegration_SquareTokens_StaleRenewalLosesToReconnect(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	f := newFakeSquareOAuth(t)
	h, secrets := squareHandler(t, db, f)
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	var stale admin.PaymentGatewayConfig
	db.Where("store_id = ? AND provider = 'square'", storeID).First(&stale)

	f.merchant = "MERCHANT-2" // the seller reconnects another Square account
	completeSquare(t, e, storeID, "sq_good", startSquare(t, e, storeID))
	if err := h.RenewSquareRowForTest(context.Background(), stale); err == nil {
		t.Fatal("stale renewal reported success")
	}
	row, _ := loadSquareRow(t, db, storeID)
	if access, _ := secrets.Get(context.Background(), row.APIKeyEncrypted); row.SquareMerchantID != "MERCHANT-2" || access != "acc-1" {
		t.Fatalf("after stale renewal: merchant %s, token %q; want MERCHANT-2 with its own token acc-1", row.SquareMerchantID, access)
	}
}

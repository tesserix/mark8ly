package google

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

const (
	testSecret   = "internal-s3cret"
	testRedirect = "https://admin.dev.mark8ly.com/auth/google/callback"
)

// fakeGoogle hands back whatever claims the test sets and records the
// verifier and nonce Exchange was given.
type fakeGoogle struct {
	claims   Claims
	err      error
	verifier string
	nonce    string
}

func (f *fakeGoogle) AuthCodeURL(state, nonce, verifier string) string {
	return "https://accounts.google.com/o/oauth2/v2/auth?state=" + url.QueryEscape(state) + "&nonce=" + nonce
}

func (f *fakeGoogle) Exchange(_ context.Context, code, verifier, nonce string) (*Claims, error) {
	f.verifier, f.nonce = verifier, nonce
	if f.err != nil {
		return nil, f.err
	}
	if code != "good-code" {
		return nil, errors.New("bad code")
	}
	c := f.claims
	return &c, nil
}

type fakeSellers struct {
	ids           map[string]string // email -> user id
	disabled      map[string]bool   // user id -> disabled
	err           error             // AccountEnabled failure
	validationErr error
}

func (f fakeSellers) ResolveUserIDByEmail(_ context.Context, email string) (string, error) {
	if id, ok := f.ids[email]; ok {
		return id, nil
	}
	return "", idperr.ErrUserNotFound
}

func (f fakeSellers) AccountEnabled(_ context.Context, userID string) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return !f.disabled[userID], nil
}

type members map[string][]string

func (m members) ListMemberTenants(_ context.Context, uid string) ([]string, error) {
	return m[uid], nil
}
func (m members) CheckMembership(_ context.Context, uid, tenant string) (bool, error) {
	for _, t := range m[uid] {
		if t == tenant {
			return true, nil
		}
	}
	return false, nil
}

type fakeShoppers struct {
	ensured []string
	err     error
}

func (f *fakeShoppers) EnsureShopper(_ context.Context, email string) (string, error) {
	f.ensured = append(f.ensured, email)
	if f.err != nil {
		return "", f.err
	}
	return "sub-" + email, nil
}

type memReplay map[string]bool

func (m memReplay) Claim(_ context.Context, jti string, _ time.Time) (bool, error) {
	if m[jti] {
		return false, nil
	}
	m[jti] = true
	return true, nil
}

type mfaOn bool

func (m mfaOn) IsEnabled(context.Context, string) (bool, error) { return bool(m), nil }

type env struct {
	h        *Handler
	r        *gin.Engine
	google   *fakeGoogle
	shoppers *fakeShoppers
	mgr      *session.Manager
	now      time.Time
}

func newEnv(t *testing.T, mfa bool) *env {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mgr, err := session.NewManager(session.Config{CookieName: "m8_session", EncryptKey: testKey})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{
		google:   &fakeGoogle{claims: Claims{Subject: "google-owner", Email: "Owner@Example.com", EmailVerified: true}},
		shoppers: &fakeShoppers{},
		mgr:      mgr,
		now:      time.Unix(1_800_000_000, 0),
	}
	h, err := NewHandler(Config{
		Provider:       e.google,
		Key:            testKey,
		RedirectURL:    testRedirect,
		InternalSecret: testSecret,
		Sessions:       mgr,
		Sellers:        fakeSellers{ids: map[string]string{"owner@example.com": "u-1"}},
		Tenants:        members{"u-1": {"tenant-a"}},
		Complete: autologin.NewService(autologin.Config{
			FGA: members{"u-1": {"tenant-a"}}, Sessions: mgr, MFA: mfaOn(mfa),
		}),
		Shoppers: e.shoppers,
		Replay:   memReplay{},
		Now:      func() time.Time { return e.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	e.h = h
	e.r = gin.New()
	a := e.r.Group("/auth")
	h.RegisterStart(a)
	h.RegisterCallback(a)
	h.RegisterRedeem(a)
	return e
}

func (e *env) post(t *testing.T, path string, body any, secret bool) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0)")
	if secret {
		req.Header.Set("X-Internal-Auth", testSecret)
	}
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

func data(out map[string]any) map[string]any {
	d, _ := out["data"].(map[string]any)
	return d
}

// start returns the sealed state (from auth_url) and the binding.
func (e *env) start(t *testing.T, body map[string]any) (state, binding string) {
	t.Helper()
	w, out := e.post(t, "/auth/google/start", body, true)
	if w.Code != http.StatusOK {
		t.Fatalf("start: %d %v", w.Code, out)
	}
	d := data(out)
	u, err := url.Parse(d["auth_url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	binding, _ = d["binding"].(string)
	if binding == "" {
		t.Fatal("no binding")
	}
	return u.Query().Get("state"), binding
}

func TestStartNeedsInternalSecret(t *testing.T) {
	e := newEnv(t, false)
	w, _ := e.post(t, "/auth/google/start", map[string]any{"kind": "seller"}, false)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", w.Code)
	}
}

func TestStartValidatesBody(t *testing.T) {
	e := newEnv(t, false)
	for _, body := range []map[string]any{
		{"kind": "admin"},
		{"kind": "shopper"},
		{"kind": "shopper", "store_slug": "Bad.Slug"},
	} {
		if w, out := e.post(t, "/auth/google/start", body, true); w.Code != http.StatusBadRequest || out["error"] != "invalid_request" {
			t.Fatalf("%v: %d %v", body, w.Code, out)
		}
	}
}

func TestStartRewritesForeignReturnTo(t *testing.T) {
	e := newEnv(t, false)
	st, binding := e.start(t, map[string]any{"kind": "shopper", "store_slug": "bondi", "return_to": "https://evil.com/x"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	if w.Code != http.StatusOK || data(out)["return_to"] != "https://bondi.dev.mark8ly.com/" {
		t.Fatalf("%d %v", w.Code, out)
	}
}

func TestCallbackRefusesBadState(t *testing.T) {
	e := newEnv(t, false)
	st, binding := e.start(t, map[string]any{"kind": "seller"})

	for name, body := range map[string]map[string]any{
		"tampered":        {"code": "good-code", "state": st[:len(st)-2] + "AA", "binding": binding},
		"missing binding": {"code": "good-code", "state": st, "binding": ""},
		"other binding":   {"code": "good-code", "state": st, "binding": "someone-elses-cookie"},
	} {
		w, out := e.post(t, "/auth/google/callback", body, true)
		if w.Code != http.StatusBadRequest || out["error"] != "invalid_state" {
			t.Fatalf("%s: %d %v", name, w.Code, out)
		}
	}
	if e.google.nonce != "" {
		t.Fatal("Google was called for a refused state")
	}

	e.now = e.now.Add(10*time.Minute + time.Second)
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	if w.Code != http.StatusBadRequest || out["error"] != "invalid_state" {
		t.Fatalf("expired: %d %v", w.Code, out)
	}
}

func TestCallbackPassesPKCEAndNonce(t *testing.T) {
	e := newEnv(t, false)
	st, binding := e.start(t, map[string]any{"kind": "seller"})
	e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	var s state
	if err := e.h.state.open(st, &s); err != nil {
		t.Fatal(err)
	}
	if e.google.verifier == "" || e.google.verifier != s.CodeVerifier || e.google.nonce != s.Nonce {
		t.Fatalf("exchange got verifier %q nonce %q, state has %q %q", e.google.verifier, e.google.nonce, s.CodeVerifier, s.Nonce)
	}
}

func TestCallbackGoogleFailure(t *testing.T) {
	e := newEnv(t, false)
	st, binding := e.start(t, map[string]any{"kind": "shopper", "store_slug": "bondi"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "bad", "state": st, "binding": binding}, true)
	if w.Code != http.StatusUnauthorized || out["error"] != "google_failed" || out["store_slug"] != "bondi" {
		t.Fatalf("%d %v", w.Code, out)
	}
}

func TestCallbackUnverifiedEmailCreatesNothing(t *testing.T) {
	for _, kind := range []string{"seller", "shopper"} {
		e := newEnv(t, false)
		e.google.claims.EmailVerified = false
		st, binding := e.start(t, map[string]any{"kind": kind, "store_slug": "bondi"})
		w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
		if w.Code != http.StatusUnauthorized || out["error"] != "email_not_verified" {
			t.Fatalf("%s: %d %v", kind, w.Code, out)
		}
		if len(e.shoppers.ensured) != 0 || len(w.Result().Cookies()) != 0 {
			t.Fatalf("%s: unverified email reached an account or a cookie", kind)
		}
	}
}

func TestSellerNoAccount(t *testing.T) {
	e := newEnv(t, false)
	e.google.claims.Email = "stranger@example.com"
	st, binding := e.start(t, map[string]any{"kind": "seller"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	if w.Code != http.StatusUnauthorized || out["error"] != "no_account" || len(w.Result().Cookies()) != 0 {
		t.Fatalf("%d %v", w.Code, out)
	}
}

func TestSellerNotMember(t *testing.T) {
	e := newEnv(t, false)
	e.h.cfg.Tenants = members{}
	st, binding := e.start(t, map[string]any{"kind": "seller"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	if w.Code != http.StatusForbidden || out["error"] != "not_member" {
		t.Fatalf("%d %v", w.Code, out)
	}
}

func TestSellerHappyPathSetsSession(t *testing.T) {
	e := newEnv(t, false)
	st, binding := e.start(t, map[string]any{"kind": "seller", "return_to": "https://admin.dev.mark8ly.com/orders"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	d := data(out)
	if w.Code != http.StatusOK || d["kind"] != "seller" || d["uid"] != "u-1" || d["tenant_id"] != "tenant-a" ||
		d["email"] != "owner@example.com" || d["return_to"] != "https://admin.dev.mark8ly.com/orders" {
		t.Fatalf("%d %v", w.Code, out)
	}
	if _, stepUp := d["mfa_required"]; stepUp {
		t.Fatalf("completed login carries step-up flags: %v", d)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	s, err := e.mgr.Read(req)
	if err != nil || s == nil || s.UID != "u-1" || s.TenantID != "tenant-a" {
		t.Fatalf("session = %+v, %v", s, err)
	}
}

func TestSellerWithTOTPGetsChallengeNotSession(t *testing.T) {
	e := newEnv(t, true)
	st, binding := e.start(t, map[string]any{"kind": "seller"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	if w.Code != http.StatusOK || data(out)["mfa_required"] != true {
		t.Fatalf("%d %v", w.Code, out)
	}
	pending := false
	for _, c := range w.Result().Cookies() {
		if c.Name == "m8_session" && c.MaxAge >= 0 && c.Value != "" {
			t.Fatal("a TOTP seller got a session cookie")
		}
		pending = pending || (c.Name == session.PendingCookieName && c.Value != "")
	}
	if !pending {
		t.Fatal("no MFA pending cookie")
	}
}

func TestDisabledSellerIsRefused(t *testing.T) {
	e := newEnv(t, false)
	e.h.cfg.Sellers = fakeSellers{ids: map[string]string{"owner@example.com": "u-1"}, disabled: map[string]bool{"u-1": true}}
	st, binding := e.start(t, map[string]any{"kind": "seller"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	if w.Code != http.StatusForbidden || out["error"] != "account_disabled" || len(w.Result().Cookies()) != 0 {
		t.Fatalf("%d %v cookies %v", w.Code, out, w.Result().Cookies())
	}
}

func TestSellerCognitoDownFailsClosed(t *testing.T) {
	e := newEnv(t, false)
	e.h.cfg.Sellers = fakeSellers{ids: map[string]string{"owner@example.com": "u-1"}, err: errors.New("cognito down")}
	st, binding := e.start(t, map[string]any{"kind": "seller"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	if w.Code != http.StatusServiceUnavailable || out["error"] != "unavailable" || len(w.Result().Cookies()) != 0 {
		t.Fatalf("%d %v", w.Code, out)
	}
}

// The state key and the handoff key are different keys: neither token is
// accepted where the other belongs.
func TestStateAndHandoffKeysAreSeparate(t *testing.T) {
	e := newEnv(t, false)
	st, binding := e.start(t, map[string]any{"kind": "shopper", "store_slug": "bondi"})
	w, out := e.post(t, "/auth/google/redeem", map[string]any{"handoff_code": st, "store_slug": "bondi"}, true)
	if w.Code != http.StatusBadRequest || out["error"] != "invalid_code" {
		t.Fatalf("state as handoff: %d %v", w.Code, out)
	}
	_, out = e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	code, _ := data(out)["handoff_code"].(string)
	w, out = e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": code, "binding": binding}, true)
	if w.Code != http.StatusBadRequest || out["error"] != "invalid_state" {
		t.Fatalf("handoff as state: %d %v", w.Code, out)
	}
}

func TestShopperHandoffRedeemsOnce(t *testing.T) {
	e := newEnv(t, false)
	st, binding := e.start(t, map[string]any{"kind": "shopper", "store_slug": "bondi", "return_to": "https://bondi.dev.mark8ly.com/cart"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	d := data(out)
	if w.Code != http.StatusOK || d["kind"] != "shopper" || d["store_slug"] != "bondi" || d["return_to"] != "https://bondi.dev.mark8ly.com/cart" {
		t.Fatalf("%d %v", w.Code, out)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Fatal("shopper callback set a cookie")
	}
	if len(e.shoppers.ensured) != 1 || e.shoppers.ensured[0] != "owner@example.com" {
		t.Fatalf("ensured %v", e.shoppers.ensured)
	}
	code, _ := d["handoff_code"].(string)

	// Another store's storefront cannot redeem it.
	w, out = e.post(t, "/auth/google/redeem", map[string]any{"handoff_code": code, "store_slug": "other", "binding": binding}, true)
	if w.Code != http.StatusBadRequest || out["error"] != "invalid_code" {
		t.Fatalf("wrong store: %d %v", w.Code, out)
	}
	w, out = e.post(t, "/auth/google/redeem", map[string]any{"handoff_code": code, "store_slug": "bondi", "binding": binding}, true)
	if w.Code != http.StatusOK || data(out)["uid"] != "sub-owner@example.com" || data(out)["email"] != "owner@example.com" {
		t.Fatalf("redeem: %d %v", w.Code, out)
	}
	w, out = e.post(t, "/auth/google/redeem", map[string]any{"handoff_code": code, "store_slug": "bondi", "binding": binding}, true)
	if w.Code != http.StatusBadRequest || out["error"] != "invalid_code" {
		t.Fatalf("replay: %d %v", w.Code, out)
	}
}

// The handoff is bound to the browser that started the login: a code
// replayed into another browser (login CSRF) is refused, and refusing it
// does not burn the code.
func TestShopperHandoffNeedsTheBinding(t *testing.T) {
	e := newEnv(t, false)
	st, binding := e.start(t, map[string]any{"kind": "shopper", "store_slug": "bondi"})
	_, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	code, _ := data(out)["handoff_code"].(string)
	for name, body := range map[string]map[string]any{
		"wrong":   {"handoff_code": code, "store_slug": "bondi", "binding": "someone-elses"},
		"missing": {"handoff_code": code, "store_slug": "bondi"},
		"empty":   {"handoff_code": code, "store_slug": "bondi", "binding": ""},
	} {
		w, out := e.post(t, "/auth/google/redeem", body, true)
		if w.Code != http.StatusBadRequest || out["error"] != "invalid_code" {
			t.Fatalf("%s binding: %d %v", name, w.Code, out)
		}
	}
	w, out := e.post(t, "/auth/google/redeem", map[string]any{"handoff_code": code, "store_slug": "bondi", "binding": binding}, true)
	if w.Code != http.StatusOK || data(out)["uid"] != "sub-owner@example.com" {
		t.Fatalf("right binding after refusals: %d %v", w.Code, out)
	}
}

func TestShopperHandoffExpires(t *testing.T) {
	e := newEnv(t, false)
	st, binding := e.start(t, map[string]any{"kind": "shopper", "store_slug": "bondi"})
	_, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	code, _ := data(out)["handoff_code"].(string)
	e.now = e.now.Add(31 * time.Second)
	w, out := e.post(t, "/auth/google/redeem", map[string]any{"handoff_code": code, "store_slug": "bondi", "binding": binding}, true)
	if w.Code != http.StatusBadRequest || out["error"] != "invalid_code" {
		t.Fatalf("%d %v", w.Code, out)
	}
	w, out = e.post(t, "/auth/google/redeem", map[string]any{"handoff_code": "garbage", "store_slug": "bondi"}, true)
	if w.Code != http.StatusBadRequest || out["error"] != "invalid_code" {
		t.Fatalf("garbage: %d %v", w.Code, out)
	}
}

func TestShopperEnsureFailureIsUnavailable(t *testing.T) {
	e := newEnv(t, false)
	e.shoppers.err = errors.New("cognito down")
	st, binding := e.start(t, map[string]any{"kind": "shopper", "store_slug": "bondi"})
	w, out := e.post(t, "/auth/google/callback", map[string]any{"code": "good-code", "state": st, "binding": binding}, true)
	if w.Code != http.StatusServiceUnavailable || out["error"] != "unavailable" || out["store_slug"] != "bondi" {
		t.Fatalf("%d %v", w.Code, out)
	}
}

func TestNewHandlerValidatesConfig(t *testing.T) {
	if _, err := NewHandler(Config{Provider: &fakeGoogle{}, Key: testKey, RedirectURL: "https://shop.mark8ly.com/cb"}); err == nil {
		t.Fatal("a redirect URL not on admin.<base> was accepted")
	}
	if _, err := NewHandler(Config{Provider: &fakeGoogle{}, Key: "", RedirectURL: testRedirect}); err == nil {
		t.Fatal("empty key accepted")
	}
	for _, u := range []string{"http://admin.dev.mark8ly.com/auth/google/callback", "ftp://admin.dev.mark8ly.com/cb"} {
		if _, err := NewHandler(Config{Provider: &fakeGoogle{}, Key: testKey, RedirectURL: u}); err == nil {
			t.Fatalf("%s accepted", u)
		}
	}
	for _, u := range []string{"http://admin.localhost:3001/auth/google/callback", "https://admin.dev.mark8ly.com/cb"} {
		if _, err := NewHandler(Config{Provider: &fakeGoogle{}, Key: testKey, RedirectURL: u}); err != nil {
			t.Fatalf("%s refused: %v", u, err)
		}
	}
}

func (f fakeSellers) ValidateGoogle(context.Context, string, string) error         { return f.validationErr }
func (f fakeSellers) LinkGoogleOnly(context.Context, string, string, string) error { return nil }

func (f fakeSellers) ValidateSocial(context.Context, string, string, string) error { return nil }

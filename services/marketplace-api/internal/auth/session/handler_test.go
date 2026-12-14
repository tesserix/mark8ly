package session

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/signin/usersessions"
)

// fakeRegistry is an in-memory user_sessions table. active maps session
// id → owner; anything absent is revoked or unknown.
type fakeRegistry struct {
	active   map[string]string
	err      error
	created  []usersessions.CreateParams
	nextID   string
	isActive int
}

func (f *fakeRegistry) Create(_ context.Context, p usersessions.CreateParams) (string, error) {
	f.created = append(f.created, p)
	return f.nextID, nil
}

func (f *fakeRegistry) IsActive(_ context.Context, id, userID string) (bool, error) {
	f.isActive++
	if f.err != nil {
		return false, f.err
	}
	return f.active[id] == userID, nil
}

func (f *fakeRegistry) ListForUser(context.Context, string) ([]usersessions.Session, error) {
	return nil, nil
}
func (f *fakeRegistry) Revoke(context.Context, string, string) error   { return nil }
func (f *fakeRegistry) RevokeAllForUser(context.Context, string) error { return nil }

func registryRouter(mgr *Manager, reg SessionRegistry) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(mgr, nil).WithRegistry(reg, nil).Register(r.Group("/auth"))
	return r
}

func cookieRequest(t *testing.T, mgr *Manager, method, path, body string, s Session) *http.Request {
	t.Helper()
	w := httptest.NewRecorder()
	if err := mgr.Mint(w, s); err != nil {
		t.Fatalf("Mint: %v", err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	return req
}

func readBack(t *testing.T, mgr *Manager, w *httptest.ResponseRecorder) *Session {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	s, err := mgr.Read(req)
	if err != nil || s == nil {
		t.Fatalf("Read: %v, %v", s, err)
	}
	return s
}

func TestGetSessionRejectsRevokedSession(t *testing.T) {
	mgr := newTestManager(t)
	reg := &fakeRegistry{active: map[string]string{}}
	req := cookieRequest(t, mgr, http.MethodGet, "/auth/session", "", Session{UID: "user-1", Email: "u@e.com", TenantID: "t-1", SessionID: "sid-1"})

	w := httptest.NewRecorder()
	registryRouter(mgr, reg).ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body=%s", w.Code, w.Body.String())
	}
	cleared := false
	for _, c := range w.Result().Cookies() {
		if c.Name == "m8_test" && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Error("revoked session cookie was not cleared")
	}
}

func TestGetSessionAcceptsActiveSession(t *testing.T) {
	mgr := newTestManager(t)
	reg := &fakeRegistry{active: map[string]string{"sid-1": "user-1"}}
	req := cookieRequest(t, mgr, http.MethodGet, "/auth/session", "", Session{UID: "user-1", TenantID: "t-1", SessionID: "sid-1"})

	w := httptest.NewRecorder()
	registryRouter(mgr, reg).ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
}

func TestGetSessionAcceptsLegacyCookieWithoutSID(t *testing.T) {
	mgr := newTestManager(t)
	reg := &fakeRegistry{active: map[string]string{}}
	req := cookieRequest(t, mgr, http.MethodGet, "/auth/session", "", Session{UID: "user-1", TenantID: "t-1"})

	w := httptest.NewRecorder()
	registryRouter(mgr, reg).ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if reg.isActive != 0 {
		t.Errorf("registry consulted %d times for a cookie with no sid", reg.isActive)
	}
}

func TestGetSessionFailsOpenWhenRegistryErrors(t *testing.T) {
	mgr := newTestManager(t)
	reg := &fakeRegistry{err: errors.New("db down")}
	req := cookieRequest(t, mgr, http.MethodGet, "/auth/session", "", Session{UID: "user-1", TenantID: "t-1", SessionID: "sid-1"})

	w := httptest.NewRecorder()
	registryRouter(mgr, reg).ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (fail open); body=%s", w.Code, w.Body.String())
	}
}

func TestSwitchTenantKeepsSessionID(t *testing.T) {
	mgr := newTestManager(t)
	for _, tc := range []struct{ path, body string }{
		{"/auth/switch-tenant", `{"tenant_id":"t-2"}`},
		{"/auth/switch-store", `{"store_id":"s-2"}`},
	} {
		req := cookieRequest(t, mgr, http.MethodPost, tc.path, tc.body, Session{UID: "user-1", TenantID: "t-1", SessionID: "sid-1"})
		w := httptest.NewRecorder()
		switchRouter(mgr).ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d; body=%s", tc.path, w.Code, w.Body.String())
		}
		if got := readBack(t, mgr, w).SessionID; got != "sid-1" {
			t.Errorf("%s: SessionID = %q, want sid-1", tc.path, got)
		}
	}
}

type okMFA struct{}

func (okMFA) Verify(context.Context, string, string) error { return nil }

// A TOTP step-up ends in a web session too; it must be revocable.
func TestMFAChallengeCookieCarriesRegistrySessionID(t *testing.T) {
	mgr := newTestManager(t)
	reg := &fakeRegistry{nextID: "sid-9"}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(mgr, nil).WithRegistry(reg, nil).WithMFA(okMFA{}).Register(r.Group("/auth"))

	pw := httptest.NewRecorder()
	if err := mgr.MintPending(pw, Pending{Kind: PendingKindTOTP, UID: "user-1", Email: "u@e.com", TenantID: "t-1"}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/auth/mfa-challenge", strings.NewReader(`{"code":"123456"}`))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range pw.Result().Cookies() {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", w.Code, w.Body.String())
	}
	if len(reg.created) != 1 || reg.created[0].UserID != "user-1" || reg.created[0].TenantID != "t-1" {
		t.Fatalf("registry rows = %+v", reg.created)
	}
	if got := readBack(t, mgr, w).SessionID; got != "sid-9" {
		t.Errorf("SessionID = %q, want sid-9", got)
	}
}

// A revoked cookie on a custom admin host lives on that host's domain, so
// the clear must target it or the browser keeps the dead cookie.
func TestGetSessionClearsRevokedCookieOnCustomHost(t *testing.T) {
	mgr := newTestManager(t)
	reg := &fakeRegistry{active: map[string]string{}}
	req := cookieRequest(t, mgr, http.MethodGet, "/auth/session", "", Session{UID: "user-1", TenantID: "t-1", SessionID: "sid-1"})
	req.Host = "admin.primasyss.com"

	w := httptest.NewRecorder()
	registryRouter(mgr, reg).ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	var domain string
	for _, c := range w.Result().Cookies() {
		if c.Name == "m8_test" && c.MaxAge < 0 {
			domain = c.Domain
		}
	}
	if domain != "admin.primasyss.com" {
		t.Errorf("cleared on domain %q, want admin.primasyss.com", domain)
	}
}

func TestGetSessionReturnsSessionID(t *testing.T) {
	mgr := newTestManager(t)
	reg := &fakeRegistry{active: map[string]string{"sid-1": "user-1"}}
	req := cookieRequest(t, mgr, http.MethodGet, "/auth/session", "", Session{UID: "user-1", TenantID: "t-1", SessionID: "sid-1"})
	w := httptest.NewRecorder()
	registryRouter(mgr, reg).ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), `"session_id":"sid-1"`) {
		t.Errorf("body lacks session_id: %s", w.Body.String())
	}
}

package signin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/platform/identity"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

const testSecret = "internal-s3cret"

type fakeAuth struct {
	userID, email string
	err           error
}

func (f fakeAuth) SignIn(context.Context, string, string) (string, string, error) {
	return f.userID, f.email, f.err
}

// recordingCompleter stands in for autologin and remembers what it was asked.
type recordingCompleter struct {
	calls  []autologin.LoginContext
	result autologin.Result
	err    error
}

func (r *recordingCompleter) CompleteForProvider(_ context.Context, _ http.ResponseWriter, lc autologin.LoginContext) (*autologin.Result, error) {
	r.calls = append(r.calls, lc)
	if r.err != nil {
		return nil, r.err
	}
	res := r.result
	res.UID, res.Email, res.TenantID = lc.UID, lc.Email, lc.TenantID
	return &res, nil
}

type members map[string][]string

func (m members) CheckMembership(_ context.Context, userID, tenantID string) (bool, error) {
	for _, t := range m[userID] {
		if t == tenantID {
			return true, nil
		}
	}
	return false, nil
}

func (m members) ListMemberTenants(_ context.Context, userID string) ([]string, error) {
	return m[userID], nil
}

func newRouter(h *LoginHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h.Register(r.Group("/auth"))
	return r
}

func post(t *testing.T, r *gin.Engine, body string, withSecret bool) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0)")
	req.Header.Set("CloudFront-Viewer-Country", "AU")
	if withSecret {
		req.Header.Set("X-Internal-Auth", testSecret)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

const goodBody = `{"email":"owner@example.com","password":"pw","workspace_tenant":"tenant-a"}`

func TestLogin_MapsEachCognitoError(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{idperr.ErrInvalidCredentials, http.StatusUnauthorized, "invalid_credentials"},
		{idperr.ErrNotConfirmed, http.StatusForbidden, "not_confirmed"},
		{idperr.ErrPasswordResetRequired, http.StatusForbidden, "reset_required"},
		{idperr.ErrTooManyAttempts, http.StatusTooManyRequests, "too_many_attempts"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			done := &recordingCompleter{}
			r := newRouter(NewLoginHandler(LoginConfig{
				Auth: fakeAuth{err: fmt.Errorf("cognito: %w", tc.err)}, Complete: done, InternalSecret: testSecret,
			}))
			w, out := post(t, r, goodBody, true)
			if w.Code != tc.status || out["error"] != tc.code {
				t.Fatalf("got %d %v, want %d %s", w.Code, out, tc.status, tc.code)
			}
			if len(done.calls) != 0 || len(w.Result().Cookies()) != 0 {
				t.Fatal("a refused sign-in must not reach the gauntlet or set a cookie")
			}
		})
	}
}

func TestLogin_UnmappedSubGetsNoSession(t *testing.T) {
	done := &recordingCompleter{}
	r := newRouter(NewLoginHandler(LoginConfig{
		Auth: fakeAuth{err: identity.ErrNotLinked}, Complete: done, InternalSecret: testSecret,
	}))
	w, out := post(t, r, goodBody, true)
	if w.Code != http.StatusUnauthorized || out["error"] != "invalid_credentials" {
		t.Fatalf("got %d %v", w.Code, out)
	}
	if len(done.calls) != 0 || len(w.Result().Cookies()) != 0 {
		t.Fatal("an unmapped account must not get a session")
	}
}

// The whole path with the real gauntlet: a member gets a session cookie the
// session manager reads back as that user in that tenant.
func TestLogin_CompleteMintsSession(t *testing.T) {
	mgr, err := session.NewManager(session.Config{CookieName: "m8_session", EncryptKey: "0123456789abcdef0123456789abcdef"})
	if err != nil {
		t.Fatal(err)
	}
	svc := autologin.NewService(autologin.Config{FGA: members{"u-1": {"tenant-a"}}, Sessions: mgr})
	r := newRouter(NewLoginHandler(LoginConfig{
		Auth: fakeAuth{userID: "u-1", email: "owner@example.com"}, Complete: svc, InternalSecret: testSecret,
	}))

	w, out := post(t, r, goodBody, true)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %v", w.Code, out)
	}
	data, _ := out["data"].(map[string]any)
	if data["uid"] != "u-1" || data["tenant_id"] != "tenant-a" || data["email"] != "owner@example.com" {
		t.Fatalf("data = %v", data)
	}
	if _, stepUp := data["mfa_required"]; stepUp {
		t.Fatalf("a completed login must not carry step-up flags: %v", data)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range w.Result().Cookies() {
		req.AddCookie(c)
	}
	s, err := mgr.Read(req)
	if err != nil || s == nil || s.UID != "u-1" || s.TenantID != "tenant-a" {
		t.Fatalf("session = %+v, %v", s, err)
	}
}

func TestLogin_NonMemberTenantIsForbidden(t *testing.T) {
	mgr, _ := session.NewManager(session.Config{CookieName: "m8_session", EncryptKey: "0123456789abcdef0123456789abcdef"})
	svc := autologin.NewService(autologin.Config{
		FGA: members{"u-1": {"tenant-b"}}, Sessions: mgr,
		Policy: autologin.RetryPolicy{MaxAttempts: 1},
	})
	r := newRouter(NewLoginHandler(LoginConfig{
		Auth: fakeAuth{userID: "u-1", email: "owner@example.com"}, Complete: svc, InternalSecret: testSecret,
	}))
	w, out := post(t, r, goodBody, true)
	if w.Code != http.StatusForbidden || len(w.Result().Cookies()) != 0 {
		t.Fatalf("got %d %v", w.Code, out)
	}
}

func TestLogin_StepUpsAnswerWithTheirFlags(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result autologin.Result
		flag   string
	}{
		{"mfa", autologin.Result{MFARequired: true}, "mfa_required"},
		{"email otp", autologin.Result{EmailOTPRequired: true}, "email_otp_required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRouter(NewLoginHandler(LoginConfig{
				Auth:     fakeAuth{userID: "u-1", email: "owner@example.com"},
				Complete: &recordingCompleter{result: tc.result}, InternalSecret: testSecret,
			}))
			w, out := post(t, r, goodBody, true)
			data, _ := out["data"].(map[string]any)
			if w.Code != http.StatusOK || data[tc.flag] != true || data["uid"] != "u-1" {
				t.Fatalf("got %d %v", w.Code, out)
			}
		})
	}
}

// Client metadata reaches the gauntlet: deviceguard fingerprints the user
// agent and reads the CloudFront country.
func TestLogin_PassesClientMetadata(t *testing.T) {
	done := &recordingCompleter{}
	r := newRouter(NewLoginHandler(LoginConfig{
		Auth: fakeAuth{userID: "u-1", email: "owner@example.com"}, Complete: done, InternalSecret: testSecret,
	}))
	post(t, r, goodBody, true)
	if len(done.calls) != 1 {
		t.Fatalf("calls = %d", len(done.calls))
	}
	lc := done.calls[0]
	if lc.UID != "u-1" || lc.TenantID != "tenant-a" || lc.Country != "AU" || lc.Device != "Mac" ||
		!strings.Contains(lc.UserAgent, "Macintosh") || lc.IPAddress == "" {
		t.Fatalf("login context = %+v", lc)
	}
}

func TestLogin_WithoutWorkspaceTenantUsesAMemberTenant(t *testing.T) {
	done := &recordingCompleter{}
	r := newRouter(NewLoginHandler(LoginConfig{
		Auth: fakeAuth{userID: "u-1", email: "owner@example.com"}, Complete: done,
		Tenants: members{"u-1": {"tenant-z"}}, InternalSecret: testSecret,
	}))
	w, out := post(t, r, `{"email":"owner@example.com","password":"pw"}`, true)
	if w.Code != http.StatusOK || len(done.calls) != 1 || done.calls[0].TenantID != "tenant-z" {
		t.Fatalf("got %d %v", w.Code, out)
	}

	// No tenant at all: no session.
	none := &recordingCompleter{}
	r = newRouter(NewLoginHandler(LoginConfig{
		Auth: fakeAuth{userID: "u-2", email: "x@example.com"}, Complete: none,
		Tenants: members{}, InternalSecret: testSecret,
	}))
	w, out = post(t, r, `{"email":"x@example.com","password":"pw"}`, true)
	if w.Code != http.StatusForbidden || len(none.calls) != 0 {
		t.Fatalf("no tenant: got %d %v", w.Code, out)
	}
}

func TestLogin_RequiresInternalAuth(t *testing.T) {
	r := newRouter(NewLoginHandler(LoginConfig{
		Auth: fakeAuth{userID: "u-1"}, Complete: &recordingCompleter{}, InternalSecret: testSecret,
	}))
	if w, _ := post(t, r, goodBody, false); w.Code != http.StatusUnauthorized {
		t.Fatalf("no header: %d", w.Code)
	}

	// Unconfigured secret fails closed: the route is a credential oracle.
	r = newRouter(NewLoginHandler(LoginConfig{Auth: fakeAuth{userID: "u-1"}, Complete: &recordingCompleter{}}))
	if w, _ := post(t, r, goodBody, true); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("no secret: %d", w.Code)
	}
}

func TestLogin_RejectsIncompleteBody(t *testing.T) {
	r := newRouter(NewLoginHandler(LoginConfig{
		Auth: fakeAuth{userID: "u-1"}, Complete: &recordingCompleter{}, InternalSecret: testSecret,
	}))
	if w, _ := post(t, r, `{"email":"owner@example.com"}`, true); w.Code != http.StatusBadRequest {
		t.Fatalf("missing password: %d", w.Code)
	}
}

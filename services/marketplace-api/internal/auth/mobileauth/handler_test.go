package mobileauth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/auth/passkey"
	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/emailotp"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usermfa"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usersessions"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
	"github.com/mark8ly/marketplace-api/internal/teamproxy"
)

type fakePassword struct {
	uid, email string
	err        error
	resetErr   error
	forgotErr  error
}

func (f *fakePassword) SignIn(context.Context, string, string) (string, string, error) {
	return f.uid, f.email, f.err
}
func (f *fakePassword) SendPasswordResetCode(context.Context, string) error { return f.forgotErr }
func (f *fakePassword) ResetPassword(context.Context, string, string, string) error {
	return f.resetErr
}

type fakeRemover struct {
	emails []string
	err    error
	ctxErr error
}

func (f *fakeRemover) RemoveAllForEmail(ctx context.Context, email string) (int, error) {
	f.emails, f.ctxErr = append(f.emails, email), ctx.Err()
	return 1, f.err
}

// fakeCompleter behaves like autologin: on a step-up it writes the pending
// cookie, otherwise it reports the registry row it wrote.
type fakeCompleter struct {
	sessions *session.Manager
	step     string // "", session.PendingKindEmailOTP or session.PendingKindTOTP
	err      error
	got      autologin.LoginContext
}

func (f *fakeCompleter) CompleteForProvider(_ context.Context, w http.ResponseWriter, lc autologin.LoginContext) (*autologin.Result, error) {
	f.got = lc
	if f.err != nil {
		return nil, f.err
	}
	res := &autologin.Result{UID: lc.UID, Email: lc.Email, TenantID: lc.TenantID}
	if f.step != "" {
		if err := f.sessions.MintPending(w, session.Pending{Kind: f.step, UID: lc.UID, Email: lc.Email, TenantID: lc.TenantID, Device: "iPhone", Fingerprint: "fp"}); err != nil {
			return nil, err
		}
		res.MFARequired = f.step == session.PendingKindTOTP
		res.EmailOTPRequired = f.step == session.PendingKindEmailOTP
		return res, nil
	}
	res.RegistrySessionID = "row-1"
	return res, nil
}

type fakeTenants struct{ list []teamproxy.TenantMembership }

func (f *fakeTenants) ListMyTenants(context.Context, string) ([]teamproxy.TenantMembership, error) {
	return f.list, nil
}

type fakeOTP struct {
	verifyErr error
	issued    int
}

func (f *fakeOTP) IssueChallenge(context.Context, string, string) error { f.issued++; return nil }
func (f *fakeOTP) Verify(context.Context, string, string) error         { return f.verifyErr }

type fakeMFA struct{ err error }

func (f *fakeMFA) Verify(context.Context, string, string) error { return f.err }

type fakeRegistry struct {
	revoked   map[string]bool
	created   int
	createdAt map[string]time.Time
}

func (f *fakeRegistry) CreatedAt(_ context.Context, id, _ string) (time.Time, error) {
	if at, ok := f.createdAt[id]; ok {
		return at, nil
	}
	return time.Time{}, sql.ErrNoRows
}

func (f *fakeRegistry) Create(context.Context, usersessions.CreateParams) (string, error) {
	f.created++
	return fmt.Sprintf("row-%d", f.created+1), nil
}
func (f *fakeRegistry) IsActive(_ context.Context, id, _ string) (bool, error) {
	return !f.revoked[id], nil
}
func (f *fakeRegistry) Touch(context.Context, string) error { return nil }
func (f *fakeRegistry) Revoke(_ context.Context, id, _ string) error {
	f.revoked[id] = true
	return nil
}

type rig struct {
	engine   *gin.Engine
	pw       *fakePassword
	passkeys *fakeRemover
	complete *fakeCompleter
	otp      *fakeOTP
	mfa      *fakeMFA
	reg      *fakeRegistry
	tenants  *fakeTenants
	codec    *Codec
	sellers  *fakeSellers
	google   *fakeIDToken
	apple    *fakeIDToken
	pk       *fakePasskeys
	demo     bool
}

func newRig(t *testing.T) *rig { t.Helper(); return newRigWith(t, testRPID) }

func newRigWith(t *testing.T, rpID string) *rig {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mgr, err := session.NewManager(session.Config{CookieName: "m8_test", EncryptKey: "0123456789abcdef0123456789abcdef"})
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{
		passkeys: &fakeRemover{},
		pw:       &fakePassword{uid: "user-1", email: "seller@example.com"},
		complete: &fakeCompleter{sessions: mgr},
		otp:      &fakeOTP{},
		mfa:      &fakeMFA{},
		reg:      &fakeRegistry{revoked: map[string]bool{}},
		tenants:  &fakeTenants{list: []teamproxy.TenantMembership{{TenantID: "tenant-1", Name: "Bondi", Role: "owner"}}},
		codec:    NewCodec(mgr),
		sellers:  &fakeSellers{uid: "user-1", enabled: true},
		google:   &fakeIDToken{claims: &SocialClaims{Subject: "google-owner", Email: "Seller@Example.com", EmailVerified: true}},
		apple:    &fakeIDToken{claims: &SocialClaims{Subject: "apple-owner", Email: "seller@example.com", EmailVerified: true}},
		pk: &fakePasskeys{
			loginCred: passkey.Credential{ID: "pk-1", UserID: "user-1"},
			emails:    map[string]string{"user-1": "seller@example.com"},
		},
	}
	h := New(Config{
		Password: r.pw, Complete: r.complete, Tenants: r.tenants, EmailOTP: r.otp,
		MFA: r.mfa, Registry: r.reg, Sessions: mgr, Codec: r.codec,
		Sellers: r.sellers, Google: r.google, Apple: r.apple, Passkeys: r.passkeys,
		Passkey: PasskeyConfig{
			RPID: rpID, AndroidCertSHA256: []string{testCert},
			Ceremonies: r.pk, Store: r.pk, Notifier: r.pk, Audit: r.pk,
			IsDemo: func(string) bool { return r.demo },
		},
	})
	r.engine = gin.New()
	h.Register(r.engine.Group("/auth"))
	h.RegisterMe(r.engine.Group("/me", auth.BearerAuth(NewVerifier(r.codec))))
	return r
}

func (r *rig) post(t *testing.T, path string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth"+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mark8lyAdmin/1.0 (iPhone; iOS 19)")
	w := httptest.NewRecorder()
	r.engine.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if d, ok := out["data"].(map[string]any); ok {
		return w.Code, d
	}
	return w.Code, out
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }

func TestLoginWithoutStepUpReturnsWorkingTokens(t *testing.T) {
	r := newRig(t)
	code, d := r.post(t, "/login", map[string]string{"email": "seller@example.com", "password": "pw"})
	if code != http.StatusOK {
		t.Fatalf("status %d %v", code, d)
	}
	if str(d, "tenant_id") != "tenant-1" || str(d, "token_type") != "Bearer" {
		t.Fatalf("bad body %v", d)
	}
	if r.complete.got.UserAgent == "" || r.complete.got.Device != "iPhone" {
		t.Fatalf("gauntlet missing client context: %+v", r.complete.got)
	}
	v := NewVerifier(r.codec)
	claims, err := v.Verify(context.Background(), str(d, "access_token"))
	if err != nil || claims.UserID != "user-1" || claims.TenantID != "" {
		t.Fatalf("access token rejected: %v %+v", err, claims)
	}
	if _, err := v.Verify(context.Background(), str(d, "refresh_token")); err == nil {
		t.Fatal("a refresh token must not work as a bearer")
	}
	if _, ok := d["pending_token"]; ok {
		t.Fatal("no pending token expected")
	}
}

func TestLoginErrors(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(*rig)
		status int
		code   string
	}{
		{"wrong password", func(r *rig) { r.pw.err = fmt.Errorf("x: %w", idperr.ErrInvalidCredentials) }, 401, "invalid_credentials"},
		{"reset required", func(r *rig) { r.pw.err = idperr.ErrPasswordResetRequired }, 403, "reset_required"},
		{"outage", func(r *rig) { r.pw.err = idperr.ErrUnavailable }, 502, "auth_unavailable"},
		{"no store", func(r *rig) { r.tenants.list = nil }, 404, "no_store"},
		{"not member", func(r *rig) { r.complete.err = autologin.ErrNotMember }, 403, "forbidden"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			tc.setup(r)
			code, d := r.post(t, "/login", map[string]string{"email": "a@b.c", "password": "pw"})
			if code != tc.status || str(d, "error") != tc.code {
				t.Fatalf("got %d %v", code, d)
			}
		})
	}
}

func TestEmailCodeStepUp(t *testing.T) {
	r := newRig(t)
	r.complete.step = session.PendingKindEmailOTP
	code, d := r.post(t, "/login", map[string]string{"email": "seller@example.com", "password": "pw"})
	if code != 200 || d["email_otp_required"] != true || str(d, "pending_token") == "" || str(d, "access_token") != "" {
		t.Fatalf("got %d %v", code, d)
	}
	pending := str(d, "pending_token")

	// Resend returns a different, usable token.
	code, rd := r.post(t, "/otp/resend", map[string]string{"pending_token": pending})
	if code != 200 || str(rd, "pending_token") == "" || str(rd, "pending_token") == pending || r.otp.issued != 1 {
		t.Fatalf("resend %d %v", code, rd)
	}

	// The email token cannot be used on the authenticator route.
	if code, _ := r.post(t, "/totp/verify", map[string]string{"pending_token": pending, "code": "123456"}); code != 401 {
		t.Fatalf("kind confusion allowed: %d", code)
	}

	r.otp.verifyErr = emailotp.ErrInvalidCode
	if code, d := r.post(t, "/otp/verify", map[string]string{"pending_token": pending, "code": "000000"}); code != 401 || str(d, "error") != "invalid_code" {
		t.Fatalf("wrong code: %d %v", code, d)
	}
	r.otp.verifyErr = nil
	code, d = r.post(t, "/otp/verify", map[string]string{"pending_token": str(rd, "pending_token"), "code": "123456"})
	if code != 200 || str(d, "access_token") == "" || r.reg.created != 1 {
		t.Fatalf("verify %d %v", code, d)
	}
}

func TestAuthenticatorStepUp(t *testing.T) {
	r := newRig(t)
	r.complete.step = session.PendingKindTOTP
	_, d := r.post(t, "/login", map[string]string{"email": "seller@example.com", "password": "pw"})
	if d["totp_required"] != true {
		t.Fatalf("expected totp_required: %v", d)
	}
	pending := str(d, "pending_token")
	r.mfa.err = usermfa.ErrLocked
	if code, _ := r.post(t, "/totp/verify", map[string]string{"pending_token": pending, "code": "1"}); code != 429 {
		t.Fatalf("locked: %d", code)
	}
	r.mfa.err = errors.New("bad code")
	if code, d := r.post(t, "/totp/verify", map[string]string{"pending_token": pending, "code": "1"}); code != 401 || str(d, "error") != "invalid_totp" {
		t.Fatalf("bad: %d %v", code, d)
	}
	r.mfa.err = nil
	if code, d := r.post(t, "/totp/verify", map[string]string{"pending_token": pending, "code": "1"}); code != 200 || str(d, "access_token") == "" {
		t.Fatalf("ok: %d %v", code, d)
	}
}

func TestRefreshAndLogout(t *testing.T) {
	r := newRig(t)
	_, d := r.post(t, "/login", map[string]string{"email": "seller@example.com", "password": "pw"})
	refresh := str(d, "refresh_token")

	if code, _ := r.post(t, "/refresh", map[string]string{"refresh_token": str(d, "access_token")}); code != 401 {
		t.Fatalf("access token accepted as refresh: %d", code)
	}
	code, nd := r.post(t, "/refresh", map[string]string{"refresh_token": refresh})
	if code != 200 || str(nd, "access_token") == "" || str(nd, "refresh_token") == "" {
		t.Fatalf("refresh %d %v", code, nd)
	}

	if code, _ := r.post(t, "/logout", map[string]string{"refresh_token": refresh}); code != 200 {
		t.Fatalf("logout %d", code)
	}
	if !r.reg.revoked["row-1"] {
		t.Fatal("logout did not revoke the session row")
	}
	if code, d := r.post(t, "/refresh", map[string]string{"refresh_token": str(nd, "refresh_token")}); code != 401 || str(d, "error") != "invalid_refresh" {
		t.Fatalf("refresh after revoke: %d %v", code, d)
	}
}

func TestPasswordReset(t *testing.T) {
	r := newRig(t)
	r.pw.forgotErr = idperr.ErrUserNotFound
	if code, _ := r.post(t, "/password/forgot", map[string]string{"email": "nobody@example.com"}); code != 200 {
		t.Fatalf("forgot must not reveal unknown accounts: %d", code)
	}
	r.pw.resetErr = fmt.Errorf("cognito: %w", idperr.ErrWeakPassword)
	if code, d := r.post(t, "/password/reset", map[string]string{"email": "a@b.c", "code": "1", "password": "x"}); code != 400 || str(d, "error") != "weak_password" {
		t.Fatalf("weak: %d %v", code, d)
	}
	r.pw.resetErr = nil
	if code, _ := r.post(t, "/password/reset", map[string]string{"email": "a@b.c", "code": "1", "password": "Str0ng!Passw0rd"}); code != 200 {
		t.Fatalf("reset: %d", code)
	}
}

func TestVerifierRejectsWebCookie(t *testing.T) {
	mgr, _ := session.NewManager(session.Config{CookieName: "m8_test", EncryptKey: "0123456789abcdef0123456789abcdef"})
	web, _ := mgr.EncodeSession(session.Session{UID: "user-1", TenantID: "t"})
	if _, err := NewVerifier(NewCodec(mgr)).Verify(context.Background(), web); err == nil {
		t.Fatal("a web session cookie must not work as a mobile bearer")
	}
}

func TestMobileResetRemovesPasskeys(t *testing.T) {
	r := newRig(t)
	body := map[string]string{"email": " Seller@Example.com ", "code": "1", "password": "Str0ng!Passw0rd"}
	if code, _ := r.post(t, "/password/reset", body); code != 200 || len(r.passkeys.emails) != 1 || r.passkeys.emails[0] != "seller@example.com" {
		t.Fatalf("code %d, removed for %v", code, r.passkeys.emails)
	}
	// A remover failure does not fail the reset; a failed reset removes nothing.
	r.passkeys.err = fmt.Errorf("db down")
	if code, _ := r.post(t, "/password/reset", body); code != 200 {
		t.Fatalf("remover failure: %d", code)
	}
	r.passkeys.emails, r.pw.resetErr = nil, idperr.ErrInvalidOobCode
	if code, _ := r.post(t, "/password/reset", body); code != 400 || len(r.passkeys.emails) != 0 {
		t.Fatalf("bad code: %d, removed %v", code, r.passkeys.emails)
	}
}

func TestMobileResetRemovesPasskeysEvenWhenRequestCancelled(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b, _ := json.Marshal(map[string]string{"email": "seller@example.com", "code": "1", "password": "Str0ng!Passw0rd"})
	req := httptest.NewRequest(http.MethodPost, "/auth/password/reset", bytes.NewReader(b)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	r.engine.ServeHTTP(httptest.NewRecorder(), req)
	if len(r.passkeys.emails) != 1 || r.passkeys.ctxErr != nil {
		t.Fatalf("removed %v, remover ctx err %v", r.passkeys.emails, r.passkeys.ctxErr)
	}
}

package mobileauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/auth/passkey"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
)

const (
	testRPID = "mark8ly.com"
	// A fixture certificate fingerprint and its Android origin.
	testCert          = "00:01:02:03:04:05:06:07:08:09:0A:0B:0C:0D:0E:0F:10:11:12:13:14:15:16:17:18:19:1A:1B:1C:1D:1E:1F"
	testAndroidOrigin = "android:apk-key-hash:AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
)

// fakePasskeys is the ceremonies, credential store, notifier and auditor.
type fakePasskeys struct {
	origins   []string
	loginCred passkey.Credential
	loginErr  error
	regErr    error
	regUser   passkey.User
	creds     []passkey.Credential
	emails    map[string]string
	sentTo    []string
	events    []audit.Event
}

func (f *fakePasskeys) BeginLogin(_ context.Context, origin string) (string, json.RawMessage, error) {
	f.origins = append(f.origins, origin)
	return "ch-1", json.RawMessage(`{"publicKey":{}}`), nil
}
func (f *fakePasskeys) FinishLogin(context.Context, string, json.RawMessage) (passkey.Credential, error) {
	return f.loginCred, f.loginErr
}
func (f *fakePasskeys) BeginRegister(_ context.Context, origin string, u passkey.User, _ []passkey.Credential) (string, json.RawMessage, error) {
	f.origins = append(f.origins, origin)
	f.regUser = u
	return "ch-2", json.RawMessage(`{"publicKey":{}}`), nil
}
func (f *fakePasskeys) FinishRegister(_ context.Context, _, userID string, _ json.RawMessage, name string) (passkey.Credential, error) {
	if f.regErr != nil {
		return passkey.Credential{}, f.regErr
	}
	return passkey.Credential{ID: "pk-new", UserID: userID, Name: name}, nil
}
func (f *fakePasskeys) ListForUser(context.Context, string) ([]passkey.Credential, error) {
	return f.creds, nil
}
func (f *fakePasskeys) Rename(context.Context, string, string, string) error { return nil }
func (f *fakePasskeys) Remove(context.Context, string, string) error         { return nil }
func (f *fakePasskeys) EmailForUser(_ context.Context, uid string) (string, error) {
	if e, ok := f.emails[uid]; ok {
		return e, nil
	}
	return "", passkey.ErrNotFound
}
func (f *fakePasskeys) NotifyPasskeyAdded(_ context.Context, to string, _ notification.PasskeyAddedVars) error {
	f.sentTo = append(f.sentTo, to)
	return nil
}
func (f *fakePasskeys) EmitAsync(ev audit.Event) { f.events = append(f.events, ev) }

// bearer sends an authenticated request to the signed-in routes.
func (r *rig) bearer(t *testing.T, token, path string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/me"+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.engine.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if d, ok := out["data"].(map[string]any); ok {
		return w.Code, d
	}
	return w.Code, out
}

func (r *rig) access(t *testing.T, sessionID string) string {
	t.Helper()
	toks, err := r.codec.Mint(Identity{UID: "user-1", Email: "seller@example.com", TenantID: "tenant-1", SessionID: sessionID})
	if err != nil {
		t.Fatal(err)
	}
	return toks.Access
}

func TestMobilePasskeyLoginReturnsTokensWithoutStepUp(t *testing.T) {
	r := newRig(t)
	code, d := r.post(t, "/passkey/login/begin", map[string]string{"platform": "ios"})
	if code != http.StatusOK || str(d, "challenge_id") != "ch-1" || d["options"] == nil {
		t.Fatalf("begin: %d %v", code, d)
	}
	if code, _ := r.post(t, "/passkey/login/begin", map[string]string{"platform": "android"}); code != http.StatusOK {
		t.Fatalf("android begin: %d", code)
	}
	if got := r.pk.origins; len(got) != 2 || got[0] != "https://"+testRPID || got[1] != testAndroidOrigin {
		t.Fatalf("origins %v", got)
	}
	for _, p := range []string{"", "web", "https://admin.mark8ly.com"} {
		if code, d := r.post(t, "/passkey/login/begin", map[string]string{"platform": p}); code != http.StatusBadRequest || str(d, "error") != "invalid_request" {
			t.Fatalf("platform %q: %d %v", p, code, d)
		}
	}

	code, d = r.post(t, "/passkey/login/finish", map[string]any{"challenge_id": "ch-1", "credential": map[string]any{"id": "x"}, "platform": "ios"})
	if code != http.StatusOK {
		t.Fatalf("finish: %d %v", code, d)
	}
	got := r.complete.got
	if got.Provider != autologin.ProviderPasskey || got.PasskeyID != "pk-1" || got.UID != "user-1" || got.Email != "seller@example.com" || got.TenantID != "tenant-1" {
		t.Fatalf("login context %+v", got)
	}
	if str(d, "token_type") != "Bearer" || str(d, "access_token") == "" || d["pending_token"] != nil {
		t.Fatalf("body %v", d)
	}
	claims, err := NewVerifier(r.codec).Verify(context.Background(), str(d, "access_token"))
	if err != nil || claims.UserID != "user-1" {
		t.Fatalf("access token: %v %+v", err, claims)
	}
}

func TestMobilePasskeyLoginRefusalsLookAlike(t *testing.T) {
	for _, err := range []error{passkey.ErrNotFound, passkey.ErrVerificationFailed, passkey.ErrSignCountRegressed} {
		r := newRig(t)
		r.pk.loginErr = errors.New("library detail: " + err.Error())
		r.pk.loginErr = errors.Join(err, r.pk.loginErr)
		code, d := r.post(t, "/passkey/login/finish", map[string]any{"challenge_id": "ch-1", "credential": map[string]any{"id": "x"}})
		if code != http.StatusUnauthorized || str(d, "error") != "invalid_credentials" || str(d, "message") != passkeyFailMsg {
			t.Fatalf("%v: %d %v", err, code, d)
		}
		if r.complete.got.UID != "" {
			t.Fatal("gauntlet ran after a refused assertion")
		}
	}
	r := newRig(t)
	r.pk.emails = map[string]string{}
	if code, d := r.post(t, "/passkey/login/finish", map[string]any{"challenge_id": "ch-1", "credential": map[string]any{"id": "x"}}); code != http.StatusUnauthorized || str(d, "error") != "invalid_credentials" {
		t.Fatalf("no email: %d %v", code, d)
	}
}

func TestMobilePasskeyLoginDisabledAccount(t *testing.T) {
	r := newRig(t)
	r.sellers.enabled = false
	code, d := r.post(t, "/passkey/login/finish", map[string]any{"challenge_id": "ch-1", "credential": map[string]any{"id": "x"}})
	if code != http.StatusForbidden || str(d, "error") != "account_disabled" {
		t.Fatalf("%d %v", code, d)
	}
	if r.complete.got.UID != "" {
		t.Fatal("gauntlet ran for a disabled account")
	}
}

func TestMobilePasskeyRegisterNeedsRecentSignIn(t *testing.T) {
	r := newRig(t)
	r.reg.createdAt = map[string]time.Time{
		"row-old":   time.Now().Add(-20 * time.Minute),
		"row-fresh": time.Now().Add(-2 * time.Minute),
	}
	for _, sid := range []string{"", "row-old", "row-missing"} {
		code, d := r.bearer(t, r.access(t, sid), "/passkeys/register/begin", map[string]string{"platform": "ios"})
		if code != http.StatusForbidden || str(d, "error") != "reauthentication_required" {
			t.Fatalf("session %q: %d %v", sid, code, d)
		}
	}
	if len(r.pk.origins) != 0 {
		t.Fatal("a ceremony began without a recent sign-in")
	}

	fresh := r.access(t, "row-fresh")
	code, d := r.bearer(t, fresh, "/passkeys/register/begin", map[string]string{"platform": "android"})
	if code != http.StatusOK || str(d, "challenge_id") != "ch-2" {
		t.Fatalf("begin: %d %v", code, d)
	}
	if r.pk.origins[0] != testAndroidOrigin || r.pk.regUser.ID != "user-1" || r.pk.regUser.Email != "seller@example.com" {
		t.Fatalf("begin args %v %+v", r.pk.origins, r.pk.regUser)
	}

	code, d = r.bearer(t, fresh, "/passkeys/register/finish", map[string]any{"challenge_id": "ch-2", "credential": map[string]any{"id": "x"}, "platform": "android", "name": " Pixel "})
	if code != http.StatusOK || str(d, "id") != "pk-new" || str(d, "name") != "Pixel" {
		t.Fatalf("finish: %d %v", code, d)
	}
	if len(r.pk.sentTo) != 1 || r.pk.sentTo[0] != "seller@example.com" {
		t.Fatalf("email %v", r.pk.sentTo)
	}
	if len(r.pk.events) != 1 || r.pk.events[0].Action != "user.passkey_added" || r.pk.events[0].ActorUserID != "user-1" || r.pk.events[0].TenantID != "tenant-1" {
		t.Fatalf("audit %+v", r.pk.events)
	}

	if code, _ := r.bearer(t, "not-a-token", "/passkeys/register/begin", map[string]string{"platform": "ios"}); code != http.StatusUnauthorized {
		t.Fatalf("no bearer: %d", code)
	}
}

func TestMobilePasskeyRegisterRefusals(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(r *rig)
		path   string
		status int
		code   string
	}{
		{"demo", func(r *rig) { r.demo = true }, "/passkeys/register/begin", http.StatusForbidden, "not_allowed"},
		{"limit", func(r *rig) { r.pk.creds = make([]passkey.Credential, passkey.MaxPerUser) }, "/passkeys/register/begin", http.StatusConflict, "limit_reached"},
		{"expired", func(r *rig) { r.pk.regErr = passkey.ErrNotFound }, "/passkeys/register/finish", http.StatusBadRequest, "challenge_expired"},
		{"unverified", func(r *rig) { r.pk.regErr = passkey.ErrVerificationFailed }, "/passkeys/register/finish", http.StatusBadRequest, "verification_failed"},
		{"duplicate", func(r *rig) { r.pk.regErr = passkey.ErrAlreadyRegistered }, "/passkeys/register/finish", http.StatusConflict, "already_registered"},
		{"full", func(r *rig) { r.pk.regErr = passkey.ErrLimitReached }, "/passkeys/register/finish", http.StatusConflict, "limit_reached"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.reg.createdAt = map[string]time.Time{"row-fresh": time.Now()}
			tc.setup(r)
			code, d := r.bearer(t, r.access(t, "row-fresh"), tc.path, map[string]any{"platform": "ios", "challenge_id": "ch-2", "credential": map[string]any{"id": "x"}})
			if code != tc.status || str(d, "error") != tc.code {
				t.Fatalf("%d %v", code, d)
			}
			if len(r.pk.events) != 0 || len(r.pk.sentTo) != 0 {
				t.Fatal("a refused registration was announced")
			}
		})
	}
}

func TestMobilePasskeysOffWithoutRPID(t *testing.T) {
	r := newRigWith(t, "")
	if code, _ := r.post(t, "/passkey/login/begin", map[string]string{"platform": "ios"}); code != http.StatusNotFound {
		t.Fatalf("login begin: %d", code)
	}
	if code, _ := r.bearer(t, r.access(t, "row-fresh"), "/passkeys/register/begin", map[string]string{"platform": "ios"}); code != http.StatusNotFound {
		t.Fatalf("register begin: %d", code)
	}
}

func TestMobilePasskeyEligibility(t *testing.T) {
	get := func(r *rig, token string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodGet, "/me/passkeys/eligibility", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.engine.ServeHTTP(w, req)
		var out struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out.Data
	}

	r := newRig(t)
	if code, d := get(r, r.access(t, "row-fresh")); code != http.StatusOK || d["eligible"] != true {
		t.Fatalf("seller: %d %v", code, d)
	}
	r.demo = true
	if code, d := get(r, r.access(t, "row-fresh")); code != http.StatusOK || d["eligible"] != false {
		t.Fatalf("demo: %d %v", code, d)
	}
	if code, _ := get(r, "not-a-token"); code != http.StatusUnauthorized {
		t.Fatalf("no bearer: %d", code)
	}
	off := newRigWith(t, "")
	if code, _ := get(off, off.access(t, "row-fresh")); code != http.StatusNotFound {
		t.Fatalf("passkeys off: %d", code)
	}
}

func TestMobilePasskeyNameRefusesControlCharacters(t *testing.T) {
	r := newRig(t)
	r.reg.createdAt = map[string]time.Time{"row-fresh": time.Now()}
	tok := r.access(t, "row-fresh")
	code, d := r.bearer(t, tok, "/passkeys/register/finish", map[string]any{"challenge_id": "ch-2", "credential": map[string]any{"id": "x"}, "name": "\nRoutine update"})
	if code != http.StatusBadRequest || str(d, "error") != "invalid_name" || str(d, "message") == "" {
		t.Fatalf("control: %d %v", code, d)
	}
	if len(r.pk.sentTo) != 0 {
		t.Fatal("a refused name was emailed")
	}
	code, d = r.bearer(t, tok, "/passkeys/register/finish", map[string]any{"challenge_id": "ch-2", "credential": map[string]any{"id": "x"}, "name": "Ноутбук 東京"})
	if code != http.StatusOK || str(d, "name") != "Ноутбук 東京" {
		t.Fatalf("multibyte: %d %v", code, d)
	}
}

func TestMobilePasskeyLoginWithoutSessionRowIs502(t *testing.T) {
	r := newRig(t)
	r.complete.err = fmt.Errorf("%w: db down", autologin.ErrSessionRecordFail)
	code, d := r.post(t, "/passkey/login/finish", map[string]any{"challenge_id": "ch-1", "credential": map[string]any{"id": "x"}})
	if code != http.StatusBadGateway || str(d, "error") != "auth_unavailable" || d["access_token"] != nil {
		t.Fatalf("%d %v", code, d)
	}
}

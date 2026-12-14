package passkey

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
)

const (
	testSecret = "internal-secret"
	testKey    = "0123456789abcdef0123456789abcdef"
	pkID       = "11111111-1111-4111-8111-111111111111"
	otherPkID  = "22222222-2222-4222-8222-222222222222"
)

var now = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

// fakes records the order of side-effecting calls across all fakes.
type fakes struct {
	calls []string

	loginCred   Credential
	loginErr    error
	regErr      error
	begun       []string // origins a ceremony began at
	completeErr error

	creds    []Credential
	emails   map[string]string
	enabled  bool
	tenants  []string
	created  map[string]time.Time
	revoked  int64
	sent     []notification.PasskeyAddedVars
	sentTo   []string
	events   []audit.Event
	complete []autologin.LoginContext
}

func newFakes() *fakes {
	return &fakes{
		loginCred: Credential{ID: pkID, UserID: "u-1"},
		emails:    map[string]string{"u-1": "seller@example.com"},
		enabled:   true,
		tenants:   []string{"t-1"},
		created:   map[string]time.Time{"sid-1": now.Add(-5 * time.Minute)},
	}
}

// Ceremonies
// The ceremonies accept every origin the real allowlist does, native ones included.
func (f *fakes) BeginLogin(_ context.Context, origin string) (string, json.RawMessage, error) {
	if !AllowedOrigin("mark8ly.com", origin, []string{fixtureFP}) {
		return "", nil, ErrOriginNotAllowed
	}
	f.begun = append(f.begun, origin)
	return "ch-1", json.RawMessage(`{"publicKey":{}}`), nil
}
func (f *fakes) FinishLogin(context.Context, string, json.RawMessage) (Credential, error) {
	return f.loginCred, f.loginErr
}
func (f *fakes) BeginRegister(_ context.Context, origin string, u User, existing []Credential) (string, json.RawMessage, error) {
	if !AllowedOrigin("mark8ly.com", origin, []string{fixtureFP}) {
		return "", nil, ErrOriginNotAllowed
	}
	f.begun = append(f.begun, origin)
	f.calls = append(f.calls, "BeginRegister:"+u.ID)
	return "ch-2", json.RawMessage(`{"publicKey":{}}`), nil
}
func (f *fakes) FinishRegister(_ context.Context, _, userID string, _ json.RawMessage, name string) (Credential, error) {
	if f.regErr != nil {
		return Credential{}, f.regErr
	}
	if name == "" {
		name = "iCloud Keychain"
	}
	return Credential{ID: pkID, UserID: userID, Name: name}, nil
}

// Store
func (f *fakes) ListForUser(_ context.Context, userID string) ([]Credential, error) {
	var out []Credential
	for _, c := range f.creds {
		if c.UserID == userID {
			out = append(out, c)
		}
	}
	return out, nil
}
func (f *fakes) owned(userID, id string) bool {
	for _, c := range f.creds {
		if c.ID == id && c.UserID == userID {
			return true
		}
	}
	return false
}
func (f *fakes) Rename(_ context.Context, userID, id, name string) error {
	f.calls = append(f.calls, "Rename:"+name)
	if !f.owned(userID, id) {
		return ErrNotFound
	}
	return nil
}
func (f *fakes) Remove(_ context.Context, userID, id string) error {
	f.calls = append(f.calls, "Remove")
	if !f.owned(userID, id) {
		return ErrNotFound
	}
	return nil
}
func (f *fakes) EmailForUser(_ context.Context, userID string) (string, error) {
	if e, ok := f.emails[userID]; ok {
		return e, nil
	}
	return "", ErrNotFound
}

// Registry
func (f *fakes) CreatedAt(_ context.Context, id, _ string) (time.Time, error) {
	if t, ok := f.created[id]; ok {
		return t, nil
	}
	return time.Time{}, sql.ErrNoRows
}
func (f *fakes) RevokeByPasskey(context.Context, string, string) (int64, error) {
	f.calls = append(f.calls, "RevokeByPasskey")
	return f.revoked, nil
}

// Sellers, tenants, completer, notifier, audit
func (f *fakes) AccountEnabled(context.Context, string) (bool, error) { return f.enabled, nil }
func (f *fakes) ListMemberTenants(context.Context, string) ([]string, error) {
	return f.tenants, nil
}
func (f *fakes) CompleteForProvider(_ context.Context, w http.ResponseWriter, lc autologin.LoginContext) (*autologin.Result, error) {
	f.complete = append(f.complete, lc)
	if f.completeErr != nil {
		return nil, f.completeErr
	}
	http.SetCookie(w, &http.Cookie{Name: "m8_test", Value: "minted"})
	return &autologin.Result{UID: lc.UID, Email: lc.Email, TenantID: lc.TenantID}, nil
}
func (f *fakes) NotifyPasskeyAdded(_ context.Context, to string, v notification.PasskeyAddedVars) error {
	f.sentTo = append(f.sentTo, to)
	f.sent = append(f.sent, v)
	return errors.New("mail down") // must not fail registration
}
func (f *fakes) EmitAsync(ev audit.Event) { f.events = append(f.events, ev) }

func newRouter(t *testing.T, f *fakes, rpID string) (*gin.Engine, *session.Manager) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	sm, err := session.NewManager(session.Config{CookieName: "m8_test", Domain: "localhost", EncryptKey: testKey})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(HandlerConfig{
		RPID:           rpID,
		InternalSecret: testSecret,
		Sessions:       sm,
		Ceremonies:     f,
		Store:          f,
		Registry:       f,
		Sellers:        f,
		Tenants:        f,
		Complete:       f,
		IsDemo:         func(email string) bool { return email == "demo@example.com" },
		Notifier:       f,
		Audit:          f,
		Now:            func() time.Time { return now },
	})
	r := gin.New()
	h.Register(r.Group("/auth"))
	return r, sm
}

// do sends a request with the internal secret and, when s is set, a session cookie.
func do(t *testing.T, r *gin.Engine, sm *session.Manager, s *session.Session, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Auth", testSecret)
	if s != nil {
		rec := httptest.NewRecorder()
		if err := sm.Mint(rec, *s); err != nil {
			t.Fatal(err)
		}
		for _, c := range rec.Result().Cookies() {
			req.AddCookie(c)
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func errCode(w *httptest.ResponseRecorder) string {
	var body struct{ Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return body.Error
}

func seller(sid string) *session.Session {
	return &session.Session{UID: "u-1", Email: "seller@example.com", TenantID: "t-1", SessionID: sid}
}

const finishBody = `{"challenge_id":"ch-1","credential":{"id":"x"},"device":"Mac"}`

func TestLoginFinishMintsSessionWithMethodPasskey(t *testing.T) {
	f := newFakes()
	r, sm := newRouter(t, f, "mark8ly.com")
	w := do(t, r, sm, nil, http.MethodPost, "/auth/passkey/login/finish", finishBody)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d %s", w.Code, w.Body)
	}
	if len(f.complete) != 1 {
		t.Fatalf("CompleteForProvider calls = %d", len(f.complete))
	}
	lc := f.complete[0]
	if lc.Provider != autologin.ProviderPasskey || lc.PasskeyID != pkID || lc.UID != "u-1" || lc.Email != "seller@example.com" || lc.TenantID != "t-1" {
		t.Errorf("login context = %+v", lc)
	}
	if len(w.Result().Cookies()) == 0 {
		t.Error("no session cookie")
	}
	var body struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.Data["uid"] != "u-1" || body.Data["email"] != "seller@example.com" || body.Data["tenant_id"] != "t-1" {
		t.Errorf("body = %s", w.Body)
	}
}

func TestPasskeyLoginRefusesDisabledAccount(t *testing.T) {
	f := newFakes()
	f.enabled = false
	r, sm := newRouter(t, f, "mark8ly.com")
	w := do(t, r, sm, nil, http.MethodPost, "/auth/passkey/login/finish", finishBody)
	if w.Code != http.StatusForbidden || errCode(w) != "account_disabled" {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if len(f.complete) != 0 {
		t.Error("a disabled account was signed in")
	}
}

func TestLoginFinishUnknownCredentialIs401(t *testing.T) {
	var bodies []string
	for _, err := range []error{ErrNotFound, ErrVerificationFailed, ErrSignCountRegressed, errors.Join(ErrVerificationFailed, errors.New("library detail"))} {
		f := newFakes()
		f.loginErr = err
		r, sm := newRouter(t, f, "mark8ly.com")
		w := do(t, r, sm, nil, http.MethodPost, "/auth/passkey/login/finish", finishBody)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%v: status %d", err, w.Code)
		}
		bodies = append(bodies, w.Body.String())
	}
	for _, b := range bodies {
		if b != bodies[0] {
			t.Fatalf("bodies differ: %q vs %q", b, bodies[0])
		}
	}
	if errCode := bodies[0]; !strings.Contains(errCode, `"invalid_credentials"`) || strings.Contains(errCode, "library") {
		t.Errorf("body = %s", bodies[0])
	}
}

func TestLoginBeginForeignOriginIs400(t *testing.T) {
	r, sm := newRouter(t, newFakes(), "mark8ly.com")
	w := do(t, r, sm, nil, http.MethodPost, "/auth/passkey/login/begin", `{"origin":"https://evil.example"}`)
	if w.Code != http.StatusBadRequest || errCode(w) != "origin_not_allowed" {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	w = do(t, r, sm, nil, http.MethodPost, "/auth/passkey/login/begin", `{"origin":"https://admin.mark8ly.com"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"challenge_id":"ch-1"`) {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
}

func TestLoginRequiresInternalSecret(t *testing.T) {
	r, _ := newRouter(t, newFakes(), "mark8ly.com")
	req := httptest.NewRequest(http.MethodPost, "/auth/passkey/login/begin", strings.NewReader(`{"origin":"https://admin.mark8ly.com"}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", w.Code)
	}
}

func TestRegisterBeginRequiresRecentSignIn(t *testing.T) {
	f := newFakes()
	f.created["sid-old"] = now.Add(-16 * time.Minute)
	r, sm := newRouter(t, f, "mark8ly.com")
	body := `{"origin":"https://admin.mark8ly.com"}`
	for _, tc := range []struct {
		sid  string
		want int
	}{{"", 403}, {"sid-old", 403}, {"sid-revoked", 403}, {"sid-1", 200}} {
		w := do(t, r, sm, seller(tc.sid), http.MethodPost, "/auth/passkeys/register/begin", body)
		if w.Code != tc.want {
			t.Fatalf("sid %q: status %d %s", tc.sid, w.Code, w.Body)
		}
		if tc.want == 403 && errCode(w) != "reauthentication_required" {
			t.Fatalf("sid %q: code %q", tc.sid, errCode(w))
		}
	}
	if w := do(t, r, sm, nil, http.MethodPost, "/auth/passkeys/register/begin", body); w.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: status %d", w.Code)
	}
}

func TestRegisterBeginRefusesDemo(t *testing.T) {
	f := newFakes()
	r, sm := newRouter(t, f, "mark8ly.com")
	demo := seller("sid-1")
	demo.Email = "demo@example.com"
	w := do(t, r, sm, demo, http.MethodPost, "/auth/passkeys/register/begin", `{"origin":"https://admin.mark8ly.com"}`)
	if w.Code != http.StatusForbidden || errCode(w) != "not_allowed" {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	w = do(t, r, sm, demo, http.MethodGet, "/auth/passkeys", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"eligible":false`) {
		t.Fatalf("list for demo: %d %s", w.Code, w.Body)
	}
}

func TestRegisterBeginLimitReached(t *testing.T) {
	f := newFakes()
	for range MaxPerUser {
		f.creds = append(f.creds, Credential{ID: pkID, UserID: "u-1"})
	}
	r, sm := newRouter(t, f, "mark8ly.com")
	w := do(t, r, sm, seller("sid-1"), http.MethodPost, "/auth/passkeys/register/begin", `{"origin":"https://admin.mark8ly.com"}`)
	if w.Code != http.StatusConflict || errCode(w) != "limit_reached" {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
}

func TestRegisterFinishSendsEmailAndAudits(t *testing.T) {
	f := newFakes()
	r, sm := newRouter(t, f, "mark8ly.com")
	w := do(t, r, sm, seller("sid-1"), http.MethodPost, "/auth/passkeys/register/finish", `{"challenge_id":"ch-2","credential":{"id":"x"},"name":"  Work laptop "}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), `"id":"`+pkID+`"`) || !strings.Contains(w.Body.String(), `"name":"Work laptop"`) {
		t.Errorf("body = %s", w.Body)
	}
	if len(f.sentTo) != 1 || f.sentTo[0] != "seller@example.com" || f.sent[0].Device != "Work laptop" || f.sent[0].At == "" {
		t.Errorf("email = %v %+v", f.sentTo, f.sent)
	}
	if len(f.events) != 1 || f.events[0].Action != "user.passkey_added" || f.events[0].ResourceType != "passkey" || f.events[0].ResourceID != pkID || f.events[0].TenantID != "t-1" {
		t.Errorf("events = %+v", f.events)
	}
}

func TestRegisterFinishErrors(t *testing.T) {
	for err, want := range map[error]struct {
		status int
		code   string
	}{
		ErrNotFound:           {400, "challenge_expired"},
		ErrVerificationFailed: {400, "verification_failed"},
		ErrAlreadyRegistered:  {409, "already_registered"},
		ErrLimitReached:       {409, "limit_reached"},
		ErrOriginNotAllowed:   {400, "origin_not_allowed"},
		errors.New("db down"): {500, "internal_error"},
	} {
		f := newFakes()
		f.regErr = err
		r, sm := newRouter(t, f, "mark8ly.com")
		w := do(t, r, sm, seller("sid-1"), http.MethodPost, "/auth/passkeys/register/finish", `{"challenge_id":"ch-2","credential":{"id":"x"}}`)
		if w.Code != want.status || errCode(w) != want.code {
			t.Errorf("%v: got %d %s", err, w.Code, w.Body)
		}
	}
}

func TestDeleteRevokesSessionsFirst(t *testing.T) {
	f := newFakes()
	f.creds = []Credential{{ID: pkID, UserID: "u-1"}}
	f.revoked = 2
	r, sm := newRouter(t, f, "mark8ly.com")
	w := do(t, r, sm, seller("sid-1"), http.MethodDelete, "/auth/passkeys/"+pkID, "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("status %d %s", w.Code, w.Body)
	}
	if strings.Join(f.calls, ",") != "RevokeByPasskey,Remove" {
		t.Errorf("calls = %v", f.calls)
	}
	if len(f.events) != 1 || f.events[0].Action != "user.passkey_removed" || f.events[0].ResourceID != pkID {
		t.Errorf("events = %+v", f.events)
	}
}

func TestOtherUsersPasskeyIs404(t *testing.T) {
	f := newFakes()
	f.creds = []Credential{{ID: otherPkID, UserID: "u-2"}}
	r, sm := newRouter(t, f, "mark8ly.com")
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPatch, "/auth/passkeys/" + otherPkID, `{"name":"mine now"}`},
		{http.MethodDelete, "/auth/passkeys/" + otherPkID, ""},
		{http.MethodPatch, "/auth/passkeys/not-a-uuid", `{"name":"x"}`},
		{http.MethodDelete, "/auth/passkeys/not-a-uuid", ""},
	} {
		w := do(t, r, sm, seller("sid-1"), tc.method, tc.path, tc.body)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s %s: status %d %s", tc.method, tc.path, w.Code, w.Body)
		}
	}
	if len(f.events) != 0 {
		t.Errorf("events = %+v", f.events)
	}
}

func TestRenameValidatesName(t *testing.T) {
	f := newFakes()
	f.creds = []Credential{{ID: pkID, UserID: "u-1"}}
	r, sm := newRouter(t, f, "mark8ly.com")
	for body, want := range map[string]int{
		`{"name":"   "}`: 400,
		`{"name":"` + strings.Repeat("é", 61) + `"}`:   400,
		`{"name":" ` + strings.Repeat("é", 60) + ` "}`: 204,
	} {
		if w := do(t, r, sm, seller("sid-1"), http.MethodPatch, "/auth/passkeys/"+pkID, body); w.Code != want {
			t.Errorf("%s: status %d %s", body, w.Code, w.Body)
		}
	}
	if len(f.calls) != 1 || f.calls[0] != "Rename:"+strings.Repeat("é", 60) {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestListPasskeys(t *testing.T) {
	f := newFakes()
	used := now.Add(-time.Hour)
	f.creds = []Credential{{ID: pkID, UserID: "u-1", Name: "Mac", CreatedAt: now, LastUsedAt: &used}, {ID: otherPkID, UserID: "u-2"}}
	r, sm := newRouter(t, f, "mark8ly.com")
	w := do(t, r, sm, seller(""), http.MethodGet, "/auth/passkeys", "")
	var body struct {
		Data struct {
			Eligible bool `json:"eligible"`
			Passkeys []struct {
				ID, Name   string
				CreatedAt  time.Time  `json:"created_at"`
				LastUsedAt *time.Time `json:"last_used_at"`
			} `json:"passkeys"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if !body.Data.Eligible || len(body.Data.Passkeys) != 1 || body.Data.Passkeys[0].ID != pkID || body.Data.Passkeys[0].LastUsedAt == nil {
		t.Errorf("body = %s", w.Body)
	}
	if strings.Contains(w.Body.String(), "public_key") || strings.Contains(w.Body.String(), "credential_id") {
		t.Errorf("leaks key material: %s", w.Body)
	}
}

func TestPasskeysOffWithoutRPID(t *testing.T) {
	f := newFakes()
	f.creds = []Credential{{ID: pkID, UserID: "u-1"}}
	r, sm := newRouter(t, f, "")
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/auth/passkey/login/begin"},
		{http.MethodPost, "/auth/passkey/login/finish"},
		{http.MethodGet, "/auth/passkeys"},
		{http.MethodPost, "/auth/passkeys/register/begin"},
		{http.MethodPost, "/auth/passkeys/register/finish"},
		{http.MethodPatch, "/auth/passkeys/" + pkID},
		{http.MethodDelete, "/auth/passkeys/" + pkID},
	} {
		if w := do(t, r, sm, seller("sid-1"), tc.method, tc.path, `{}`); w.Code != http.StatusNotFound {
			t.Errorf("%s %s: status %d", tc.method, tc.path, w.Code)
		}
	}
}

// The admin server calls login server-to-server, so a per-IP limit would put
// every seller in one bucket: rapid calls from one address must all pass.
func TestLoginRoutesHaveNoPerIPLimit(t *testing.T) {
	r, sm := newRouter(t, newFakes(), "mark8ly.com")
	for i := range 20 {
		if w := do(t, r, sm, nil, http.MethodPost, "/auth/passkey/login/begin", `{"origin":"https://admin.mark8ly.com"}`); w.Code != http.StatusOK {
			t.Fatalf("begin %d: status %d", i, w.Code)
		}
		if w := do(t, r, sm, nil, http.MethodPost, "/auth/passkey/login/finish", finishBody); w.Code != http.StatusOK {
			t.Fatalf("finish %d: status %d", i, w.Code)
		}
	}
}

// A passkey name lands in the "passkey added" email, so a control or format
// character (a forged line, a bidi override) is refused on every path.
func TestPasskeyNamesRefuseControlCharacters(t *testing.T) {
	bad := []string{"\nRoutine update", "Mac\r\nBcc: x", "Mac‮gnp.exe", "Mac​", "Mac\tBook", "Mac Book"}
	for _, name := range bad {
		body, _ := json.Marshal(map[string]any{"challenge_id": "ch-2", "credential": map[string]any{"id": "x"}, "name": name})
		f := newFakes()
		f.creds = []Credential{{ID: pkID, UserID: "u-1"}}
		r, sm := newRouter(t, f, "mark8ly.com")
		if w := do(t, r, sm, seller("sid-1"), http.MethodPost, "/auth/passkeys/register/finish", string(body)); w.Code != http.StatusBadRequest || errCode(w) != "invalid_name" {
			t.Errorf("register %q: %d %s", name, w.Code, w.Body)
		}
		rb, _ := json.Marshal(map[string]string{"name": name})
		if w := do(t, r, sm, seller("sid-1"), http.MethodPatch, "/auth/passkeys/"+pkID, string(rb)); w.Code != http.StatusBadRequest || errCode(w) != "invalid_name" {
			t.Errorf("rename %q: %d %s", name, w.Code, w.Body)
		}
		if len(f.sent) != 0 || len(f.calls) != 0 {
			t.Errorf("%q reached the store or the email: %v %v", name, f.calls, f.sent)
		}
	}
	f := newFakes()
	f.creds = []Credential{{ID: pkID, UserID: "u-1"}}
	r, sm := newRouter(t, f, "mark8ly.com")
	if w := do(t, r, sm, seller("sid-1"), http.MethodPost, "/auth/passkeys/register/finish", `{"challenge_id":"ch-2","credential":{"id":"x"},"name":"Ноутбук 東京 ✓"}`); w.Code != http.StatusOK || f.sent[0].Device != "Ноутбук 東京 ✓" {
		t.Errorf("multibyte register: %d %s", w.Code, w.Body)
	}
	if w := do(t, r, sm, seller("sid-1"), http.MethodPatch, "/auth/passkeys/"+pkID, `{"name":"Ноутбук 東京 ✓"}`); w.Code != http.StatusNoContent {
		t.Errorf("multibyte rename: %d %s", w.Code, w.Body)
	}
}

// A device label that is not a clean name falls back to the user agent.
func TestLoginDeviceRefusesControlCharacters(t *testing.T) {
	f := newFakes()
	r, sm := newRouter(t, f, "mark8ly.com")
	body := `{"challenge_id":"ch-1","credential":{"id":"x"},"device":"\nRoutine update"}`
	if w := do(t, r, sm, nil, http.MethodPost, "/auth/passkey/login/finish", body); w.Code != http.StatusOK {
		t.Fatalf("status %d %s", w.Code, w.Body)
	}
	if d := f.complete[0].Device; strings.ContainsAny(d, "\n") || strings.Contains(d, "Routine") {
		t.Errorf("device = %q", d)
	}
}

// The web routes serve only the admin hosts: the iOS app's origin (the bare
// RP ID, i.e. the marketing site) and the Android app's are refused here.
func TestWebBeginRefusesNativeOrigins(t *testing.T) {
	native := []string{"https://mark8ly.com", "android:apk-key-hash:-sYXRdwJA3hvue3mKpYrOZ9zSPC7b4mbgzJmdZEDO5w"}
	for _, origin := range native {
		f := newFakes()
		r, sm := newRouter(t, f, "mark8ly.com")
		body, _ := json.Marshal(map[string]string{"origin": origin})
		for _, path := range []string{"/auth/passkey/login/begin", "/auth/passkeys/register/begin"} {
			if w := do(t, r, sm, seller("sid-1"), http.MethodPost, path, string(body)); w.Code != http.StatusBadRequest || errCode(w) != "origin_not_allowed" {
				t.Errorf("%s %s: %d %s", path, origin, w.Code, w.Body)
			}
		}
		if len(f.begun) != 0 {
			t.Errorf("ceremony began at %v", f.begun)
		}
	}
	f := newFakes()
	r, sm := newRouter(t, f, "mark8ly.com")
	for _, origin := range []string{"https://admin.mark8ly.com", "https://bondi-admin.mark8ly.com"} {
		body, _ := json.Marshal(map[string]string{"origin": origin})
		for _, path := range []string{"/auth/passkey/login/begin", "/auth/passkeys/register/begin"} {
			if w := do(t, r, sm, seller("sid-1"), http.MethodPost, path, string(body)); w.Code != http.StatusOK {
				t.Errorf("%s %s: %d %s", path, origin, w.Code, w.Body)
			}
		}
	}
}

// No registry row means no way to end the session by removing the passkey:
// the sign-in fails as an outage, with no cookie.
func TestLoginFinishWithoutSessionRowIs503(t *testing.T) {
	f := newFakes()
	f.completeErr = fmt.Errorf("%w: db down", autologin.ErrSessionRecordFail)
	r, sm := newRouter(t, f, "mark8ly.com")
	w := do(t, r, sm, nil, http.MethodPost, "/auth/passkey/login/finish", finishBody)
	if w.Code != http.StatusServiceUnavailable || errCode(w) != "unavailable" || len(w.Result().Cookies()) != 0 {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
}

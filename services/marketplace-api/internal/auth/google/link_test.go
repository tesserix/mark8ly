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

	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

type linkSellers struct {
	fakeSellers
	linked  []string
	errLink error
}

func (s *linkSellers) LinkGoogleOnly(_ context.Context, uid, email, subject string) error {
	s.linked = []string{uid, email, subject}
	return s.errLink
}

func TestGoogleLinkRequiresSession(t *testing.T) {
	e := newEnv(t, false)
	w, _ := e.post(t, "/auth/google/start", map[string]string{"kind": "seller_link"}, true)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated linking: %d %s", w.Code, w.Body.String())
	}
}

func linkPost(t *testing.T, e *env, path string, body any, cookie *http.Cookie) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", path, strings.NewReader(string(b)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Internal-Auth", testSecret)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}
func linkCookie(t *testing.T, e *env, uid string, age time.Duration) *http.Cookie {
	t.Helper()
	w := httptest.NewRecorder()
	if err := e.mgr.Mint(w, session.Session{UID: uid, Email: "owner@example.com", TenantID: "tenant-a", IssuedAt: e.now.Add(-age), ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	return w.Result().Cookies()[0]
}

func TestGoogleLinkBoundToSessionAndVerifiedIdentity(t *testing.T) {
	for _, scenario := range []string{"success", "wrong email", "changed session", "expired session", "replay", "cleanup failure", "missing subject", "unverified email", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			e := newEnv(t, false)
			e.now = time.Now().UTC().Truncate(time.Second)
			sellers := &linkSellers{fakeSellers: fakeSellers{ids: map[string]string{"owner@example.com": "u-1", "other@example.com": "u-2"}}}
			e.h.cfg.Sellers = sellers
			cookie := linkCookie(t, e, "u-1", time.Minute)
			w, out := linkPost(t, e, "/auth/google/start", map[string]string{"kind": "seller_link", "return_to": "https://test-admin.dev.mark8ly.com/settings/security"}, cookie)
			if w.Code != 200 {
				t.Fatalf("start: %d %s", w.Code, w.Body.String())
			}
			d := data(out)
			u, err := url.Parse(d["auth_url"].(string))
			if err != nil {
				t.Fatal(err)
			}
			body := map[string]any{"code": "good-code", "state": u.Query().Get("state"), "binding": d["binding"].(string)}
			switch scenario {
			case "cancelled":
				body["cancelled"] = true
			case "wrong email":
				e.google.claims.Email = "other@example.com"
			case "changed session":
				cookie = linkCookie(t, e, "u-2", time.Minute)
			case "expired session":
				e.now = e.now.Add(16 * time.Minute)
			case "cleanup failure":
				sellers.errLink = errors.New("Cognito unavailable")
			case "missing subject":
				e.google.claims.Subject = ""
			case "unverified email":
				e.google.claims.EmailVerified = false
			}
			w, out = linkPost(t, e, "/auth/google/callback", body, cookie)
			if scenario == "cancelled" {
				if w.Code != 200 || data(out)["kind"] != "link_cancelled" || sellers.linked != nil {
					t.Fatalf("cancellation mutated credentials: %d %v", w.Code, out)
				}
				return
			}
			if scenario == "success" || scenario == "replay" {
				if w.Code != 200 || data(out)["kind"] != "linked" {
					t.Fatalf("link: %d %v", w.Code, out)
				}
				if len(w.Result().Cookies()) != 0 {
					t.Fatal("linking must not replace the signed-in session")
				}
				if len(sellers.linked) != 3 || sellers.linked[0] != "u-1" || sellers.linked[2] != "google-owner" {
					t.Fatalf("linked wrong identity: %v", sellers.linked)
				}
				if scenario == "replay" {
					sellers.linked = nil
					w, _ = linkPost(t, e, "/auth/google/callback", body, cookie)
					if w.Code == 200 || sellers.linked != nil {
						t.Fatal("replayed link mutated credentials")
					}
				}
			} else {
				if w.Code == 200 {
					t.Fatalf("unsafe link accepted: %v", out)
				}
				if scenario != "cleanup failure" && sellers.linked != nil {
					t.Fatal("failed verification changed credentials")
				}
			}
		})
	}
}

func TestGoogleLinkStartRequiresRecentFullSession(t *testing.T) {
	e := newEnv(t, false)
	e.now = time.Now().UTC().Truncate(time.Second)
	cookie := linkCookie(t, e, "u-1", 16*time.Minute)
	w, out := linkPost(t, e, "/auth/google/start", map[string]string{"kind": "seller_link"}, cookie)
	if w.Code != 401 || out["error"] != "reauthentication_required" {
		t.Fatalf("old session: %d %v", w.Code, out)
	}
}

func TestSellerSignInRefusesGoogleIdentityMismatch(t *testing.T) {
	e := newEnv(t, false)
	e.h.cfg.Sellers = fakeSellers{ids: map[string]string{"owner@example.com": "u-1"}, validationErr: idperr.ErrInvalidCredentials}
	state, binding := e.start(t, map[string]any{"kind": "seller"})
	w, out := e.post(t, "/auth/google/callback", map[string]string{"code": "good-code", "state": state, "binding": binding}, true)
	if w.Code != http.StatusUnauthorized || out["error"] != "google_identity_mismatch" || len(w.Result().Cookies()) != 0 {
		t.Fatalf("mismatched Google identity authenticated: %d %v", w.Code, out)
	}
}

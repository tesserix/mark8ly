package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/customer"
	"github.com/mark8ly/marketplace-api/internal/auth/google"
	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/identity"
	"github.com/mark8ly/marketplace-api/pkg/config"
)

type noPassword struct{}

func (noPassword) SignIn(context.Context, string, string) (string, string, error) {
	return "", "", nil
}

func authTestEngine(t *testing.T, send func(context.Context, string, string, any) error) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mount, err := buildAuthRoutes(authRouteDeps{
		cfg: &config.Config{
			Env:                "dev",
			SessionCookieName:  "m8_session",
			SessionEncryptKey:  "0123456789abcdef0123456789abcdef",
			EmailOTPPepper:     "pepper-pepper-pepper",
			InternalAuthSecret: "s3cret",
		},
		authz:       authz.NewFakeClient(),
		password:    noPassword{},
		send:        send,
		auditIngest: http.NotFoundHandler(),
		log:         slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	e := gin.New()
	mount(e)
	return e
}

// Every route auth-bff served (minus Zitadel) plus POST /auth/login, at the
// same paths, so the admin app only changes its base URL.
func TestAuthRoutesMountAuthBFFPaths(t *testing.T) {
	e := authTestEngine(t, func(context.Context, string, string, any) error { return nil })
	var got []string
	for _, r := range e.Routes() {
		got = append(got, r.Method+" "+r.Path)
	}
	sort.Strings(got)
	want := []string{
		"DELETE /api/v1/sessions/:id",
		"DELETE /internal/users/:id",
		"GET /api/v1/mfa/status",
		"GET /api/v1/sessions",
		"GET /auth/me/providers",
		"GET /auth/session",
		"GET /internal/users/:id/display-name",
		"GET /internal/users/:id/providers",
		"POST /api/v1/mfa/disable",
		"POST /api/v1/mfa/enable",
		"POST /api/v1/mfa/verify",
		"POST /auth/login",
		"POST /auth/logout",
		"POST /auth/mfa-challenge",
		"POST /auth/mint-from-admin-handoff",
		"POST /auth/otp/resend",
		"POST /auth/otp/verify",
		"POST /auth/switch-store",
		"POST /auth/switch-tenant",
		"POST /internal/mint-session",
	}
	if len(got) != len(want) {
		t.Fatalf("routes =\n%v\nwant\n%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("routes =\n%v\nwant\n%v", got, want)
		}
	}
}

// Without a notification sender the email step-up cannot mail its code, so
// its routes are not mounted (and autologin never issues one).
func TestAuthRoutesWithoutSenderSkipEmailOTP(t *testing.T) {
	e := authTestEngine(t, nil)
	for _, r := range e.Routes() {
		if r.Path == "/auth/otp/verify" {
			t.Fatal("email OTP mounted without a sender")
		}
	}
}

// On the public engine X-User-Id is only believed with the internal secret.
func TestAuthRoutesRefuseForgedUserHeader(t *testing.T) {
	e := authTestEngine(t, nil)
	for _, path := range []string{"/api/v1/sessions", "/api/v1/mfa/status"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-User-Id", "victim")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s with a forged X-User-Id: %d", path, w.Code)
		}
	}
}

func TestMyProvidersIsPasswordOnly(t *testing.T) {
	e := authTestEngine(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/internal/users/u-1/providers", nil)
	req.Header.Set("X-Internal-Auth", "s3cret")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != `{"data":{"providers":[{"provider_id":"password"}]}}` {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func routeSet(e *gin.Engine) map[string]bool {
	got := map[string]bool{}
	for _, r := range e.Routes() {
		got[r.Method+" "+r.Path] = true
	}
	return got
}

// Google sign-in mounts only with GOOGLE_CLIENT_ID: start and callback on
// the admin engine, start and redeem on the storefront engine, and MODE=both
// (one engine) mounts start once instead of panicking.
func TestGoogleRoutesMount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		Env:                "dev",
		SessionCookieName:  "m8_session",
		SessionEncryptKey:  "0123456789abcdef0123456789abcdef",
		InternalAuthSecret: "s3cret",
		GoogleClientID:     "cid",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://admin.dev.mark8ly.com/auth/google/callback",
	}
	log := slog.New(slog.DiscardHandler)
	mountAdmin, err := buildAuthRoutes(authRouteDeps{
		cfg: cfg, authz: authz.NewFakeClient(), password: noPassword{}, auditIngest: http.NotFoundHandler(), log: log,
	})
	if err != nil {
		t.Fatal(err)
	}
	googleAuth, err := newGoogleHandler(cfg, google.Config{}, log)
	if err != nil {
		t.Fatal(err)
	}
	mountStore := mountCustomerAuth(customer.NewHandler(nil, "", "", "s3cret", log), googleAuth)

	admin := gin.New()
	mountAdmin(admin)
	if got := routeSet(admin); !got["POST /auth/google/start"] || !got["POST /auth/google/callback"] || got["POST /auth/google/redeem"] {
		t.Fatalf("admin routes: %v", got)
	}
	store := gin.New()
	mountStore(store)
	if got := routeSet(store); !got["POST /auth/google/start"] || !got["POST /auth/google/redeem"] || got["POST /auth/google/callback"] {
		t.Fatalf("storefront routes: %v", got)
	}
	both := gin.New()
	mountAdmin(both)
	mountStore(both)
	if got := routeSet(both); !got["POST /auth/google/callback"] || !got["POST /auth/google/redeem"] {
		t.Fatalf("both: %v", got)
	}

	cfg.GoogleClientID = ""
	mountOff, err := buildAuthRoutes(authRouteDeps{
		cfg: cfg, authz: authz.NewFakeClient(), password: noPassword{}, auditIngest: http.NotFoundHandler(), log: log,
	})
	if err != nil {
		t.Fatal(err)
	}
	off := gin.New()
	mountOff(off)
	if routeSet(off)["POST /auth/google/start"] {
		t.Fatal("Google routes mounted without GOOGLE_CLIENT_ID")
	}
}

func (noPassword) SignInMethods(context.Context, string) (identity.SignInMethods, error) {
	return identity.SignInMethods{Password: true}, nil
}

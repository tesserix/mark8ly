package mobileauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

type fakeSellers struct {
	uid           string
	enabled       bool
	resolveErr    error
	gotEmail      string
	validationErr error
}

func (f *fakeSellers) ResolveUserIDByEmail(_ context.Context, email string) (string, error) {
	f.gotEmail = email
	return f.uid, f.resolveErr
}
func (f *fakeSellers) AccountEnabled(context.Context, string) (bool, error) { return f.enabled, nil }

type fakeIDToken struct {
	claims *SocialClaims
	err    error
}

func (f *fakeIDToken) Verify(context.Context, string) (*SocialClaims, error) { return f.claims, f.err }

func hashNonce(raw string) string {
	s := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(s[:])
}

func TestGoogleSignInIssuesTokens(t *testing.T) {
	r := newRig(t)
	code, d := r.post(t, "/google", map[string]string{"id_token": "tok"})
	if code != http.StatusOK || str(d, "access_token") == "" {
		t.Fatalf("status %d %v", code, d)
	}
	if r.sellers.gotEmail != "seller@example.com" {
		t.Fatalf("email not normalised: %q", r.sellers.gotEmail)
	}
	if r.complete.got.Provider != "google_mobile" {
		t.Fatalf("provider %q", r.complete.got.Provider)
	}
}

func TestAppleSignInChecksNonce(t *testing.T) {
	r := newRig(t)
	r.apple.claims.Nonce = hashNonce("raw-nonce")
	if code, d := r.post(t, "/apple", map[string]string{"id_token": "tok", "nonce": "other"}); code != http.StatusUnauthorized || str(d, "error") != "apple_failed" {
		t.Fatalf("wrong nonce accepted: %d %v", code, d)
	}
	if code, d := r.post(t, "/apple", map[string]string{"id_token": "tok"}); code != http.StatusBadRequest {
		t.Fatalf("missing nonce: %d %v", code, d)
	}
	if code, d := r.post(t, "/apple", map[string]string{"id_token": "tok", "nonce": "raw-nonce"}); code != http.StatusOK || str(d, "access_token") == "" {
		t.Fatalf("status %d %v", code, d)
	}
}

func TestSocialSignInRefusals(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*rig)
		status int
		code   string
	}{
		{"bad token", func(r *rig) { r.google.err = errors.New("sig") }, http.StatusUnauthorized, "google_failed"},
		{"unverified email", func(r *rig) { r.google.claims.EmailVerified = false }, http.StatusUnauthorized, "email_not_verified"},
		{"no seller", func(r *rig) { r.sellers.resolveErr = idperr.ErrUserNotFound }, http.StatusUnauthorized, "no_account"},
		{"disabled", func(r *rig) { r.sellers.enabled = false }, http.StatusForbidden, "account_disabled"},
		{"lookup down", func(r *rig) { r.sellers.resolveErr = errors.New("down") }, http.StatusBadGateway, "auth_unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			tc.mutate(r)
			code, d := r.post(t, "/google", map[string]string{"id_token": "tok"})
			if code != tc.status || str(d, "error") != tc.code {
				t.Fatalf("got %d %v", code, d)
			}
			if r.complete.got.UID != "" {
				t.Fatal("gauntlet must not run")
			}
		})
	}
}

func TestSocialSignInUnconfigured(t *testing.T) {
	r := newRig(t)
	r.engine = gin.New()
	New(Config{}).Register(r.engine.Group("/auth"))
	if code, d := r.post(t, "/google", map[string]string{"id_token": "tok"}); code != http.StatusServiceUnavailable || str(d, "error") != "provider_unavailable" {
		t.Fatalf("got %d %v", code, d)
	}
}

func (f *fakeSellers) ValidateSocial(context.Context, string, string, string) error {
	return f.validationErr
}

func TestGoogleOnlyPolicyRefusesOtherNativeIdentities(t *testing.T) {
	for _, provider := range []string{"google", "apple"} {
		t.Run(provider, func(t *testing.T) {
			r := newRig(t)
			r.sellers.validationErr = idperr.ErrInvalidCredentials
			body := map[string]string{"id_token": "tok"}
			if provider == "apple" {
				body["nonce"] = "nonce"
				r.apple.claims.Nonce = hashNonce("nonce")
			}
			code, d := r.post(t, "/"+provider, body)
			if code != http.StatusUnauthorized || str(d, "error") != "social_identity_mismatch" || r.complete.got.UID != "" {
				t.Fatalf("unlinked identity passed: %d %v", code, d)
			}
		})
	}
}

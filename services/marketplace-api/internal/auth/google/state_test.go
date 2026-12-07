package google

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

const testKey = "0123456789abcdef0123456789abcdef"

func TestSealerRoundTrip(t *testing.T) {
	s, err := newSealer(testKey, stateInfo)
	if err != nil {
		t.Fatal(err)
	}
	in := state{Kind: "shopper", StoreSlug: "bondi", ReturnTo: "https://bondi.dev.mark8ly.com/", Nonce: "n", CodeVerifier: "v", BindingHash: "h", Exp: 42}
	tok, err := s.seal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out state
	if err := s.open(tok, &out); err != nil || out != in {
		t.Fatalf("open = %+v, %v", out, err)
	}
}

func TestSealerRefusesTamperedAndForeignTokens(t *testing.T) {
	s, _ := newSealer(testKey, stateInfo)
	tok, _ := s.seal(state{Kind: "seller", Exp: 1})
	// Flip one character in the middle of the ciphertext.
	i := len(tok) / 2
	c := byte('A')
	if tok[i] == 'A' {
		c = 'B'
	}
	tampered := tok[:i] + string(c) + tok[i+1:]
	var out state
	if err := s.open(tampered, &out); err == nil {
		t.Fatal("tampered state opened")
	}
	// The handoff key is a different key from the same secret.
	h, _ := newSealer(testKey, handoffInfo)
	if err := h.open(tok, &out); err == nil {
		t.Fatal("a state opened under the handoff key")
	}
	if err := s.open("", &out); err == nil {
		t.Fatal("empty token opened")
	}
	if err := s.open(strings.Repeat("A", 8), &out); err == nil {
		t.Fatal("short token opened")
	}
}

func TestNewSealerNeedsAKey(t *testing.T) {
	if _, err := newSealer("", stateInfo); err == nil {
		t.Fatal("empty key accepted")
	}
}

func TestReturnToValidation(t *testing.T) {
	h := &Handler{scheme: "https", base: "dev.mark8ly.com"}
	for _, tc := range []struct {
		kind, slug, in, want string
	}{
		{"seller", "", "https://admin.dev.mark8ly.com/orders?x=1", "https://admin.dev.mark8ly.com/orders?x=1"},
		{"seller", "", "https://bondi-admin.dev.mark8ly.com/", "https://bondi-admin.dev.mark8ly.com/"},
		{"seller", "", "https://evil.com/", "https://admin.dev.mark8ly.com/"},
		{"seller", "", "https://admin.dev.mark8ly.com.evil.com/", "https://admin.dev.mark8ly.com/"},
		{"seller", "", "http://admin.dev.mark8ly.com/", "https://admin.dev.mark8ly.com/"},
		{"seller", "", "https://user@admin.dev.mark8ly.com/", "https://admin.dev.mark8ly.com/"},
		{"seller", "", "https://bondi.dev.mark8ly.com/", "https://admin.dev.mark8ly.com/"},
		{"seller", "", "https://a.b-admin.dev.mark8ly.com/", "https://admin.dev.mark8ly.com/"},
		{"seller", "", "", "https://admin.dev.mark8ly.com/"},
		{"shopper", "bondi", "https://bondi.dev.mark8ly.com/account", "https://bondi.dev.mark8ly.com/account"},
		{"shopper", "bondi", "https://other.dev.mark8ly.com/account", "https://bondi.dev.mark8ly.com/"},
		{"shopper", "bondi", "https://admin.dev.mark8ly.com/", "https://bondi.dev.mark8ly.com/"},
		{"shopper", "bondi", "//evil.com/", "https://bondi.dev.mark8ly.com/"},
	} {
		if got := h.returnTo(tc.kind, tc.slug, tc.in); got != tc.want {
			t.Errorf("returnTo(%s, %q) = %q, want %q", tc.kind, tc.in, got, tc.want)
		}
	}
}

func TestStateExpiry(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	if (state{Exp: now.Unix()}).expired(now) {
		t.Fatal("expired at its own exp second")
	}
	if !(state{Exp: now.Unix() - 1}).expired(now) {
		t.Fatal("not expired after exp")
	}
}

func TestClientAuthCodeURL(t *testing.T) {
	c := NewClient(t.Context(), "cid", "secret", "https://admin.dev.mark8ly.com/auth/google/callback")
	u, err := url.Parse(c.AuthCodeURL("st", "nn", "verifier-verifier-verifier-verifier-verifier"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Host != "accounts.google.com" || q.Get("state") != "st" || q.Get("nonce") != "nn" ||
		q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" ||
		q.Get("prompt") != "select_account" || q.Get("scope") != "openid email profile" ||
		q.Get("client_id") != "cid" || q.Get("redirect_uri") != "https://admin.dev.mark8ly.com/auth/google/callback" {
		t.Fatalf("auth url %s", u)
	}
	if strings.Contains(u.String(), "secret") {
		t.Fatal("client secret in the auth URL")
	}
}

package google

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// fakeGoogleServer serves a token endpoint whose id_token carries nonce and
// is signed by a test key, and the JWKS for that key.
func fakeGoogleServer(t *testing.T, nonce string) *httptest.Server {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/jwks":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
		case "/token":
			now := time.Now()
			tok, err := jwt.Signed(signer).Claims(map[string]any{
				"iss": issuer, "sub": "g-1", "aud": "cid", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
				"nonce": nonce, "email": "a@example.com", "email_verified": true,
			}).Serialize()
			if err != nil {
				t.Error(err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": tok})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testClient(t *testing.T, srv *httptest.Server) *Client {
	return newClient(t.Context(), gooidc.ProviderConfig{
		IssuerURL: issuer, AuthURL: srv.URL + "/auth", TokenURL: srv.URL + "/token", JWKSURL: srv.URL + "/jwks",
	}, "cid", "secret", testRedirect)
}

func TestClientExchangeChecksNonce(t *testing.T) {
	srv := fakeGoogleServer(t, "right-nonce")
	c := testClient(t, srv)

	cl, err := c.Exchange(t.Context(), "code", "verifier", "right-nonce")
	if err != nil || cl.Email != "a@example.com" || !cl.EmailVerified || cl.Subject != "g-1" {
		t.Fatalf("good token: %+v %v", cl, err)
	}
	if _, err := c.Exchange(t.Context(), "code", "verifier", "other-nonce"); err == nil {
		t.Fatal("a token with another login's nonce was accepted")
	}
}

func TestClientHasATimeout(t *testing.T) {
	c := testClient(t, fakeGoogleServer(t, "n"))
	if c.http == nil || c.http.Timeout <= 0 {
		t.Fatal("no HTTP timeout on the Google client")
	}
}

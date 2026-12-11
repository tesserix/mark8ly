package mobileauth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"testing"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	jose "github.com/go-jose/go-jose/v4"
)

func signToken(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(claims)
	obj, err := signer.Sign(b)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := obj.CompactSerialize()
	return s
}

func testVerifier(key *rsa.PrivateKey, issuer, alt string, auds []string) *oidcVerifier {
	ks := &gooidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}
	return &oidcVerifier{
		v:         gooidc.NewVerifier(issuer, ks, &gooidc.Config{SkipClientIDCheck: true, SkipIssuerCheck: alt != ""}),
		audiences: auds,
		altIssuer: alt,
	}
}

func TestOIDCVerifierAudienceIssuerAndClaims(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	exp := time.Now().Add(time.Hour).Unix()
	g := testVerifier(key, googleIssuer, "accounts.google.com", []string{"web-id", "ios-id"})

	ok := signToken(t, key, map[string]any{"iss": "accounts.google.com", "aud": "ios-id", "exp": exp, "email": "a@b.com", "email_verified": true})
	cl, err := g.Verify(context.Background(), ok)
	if err != nil || cl.Email != "a@b.com" || !cl.EmailVerified {
		t.Fatalf("valid token refused: %v %+v", err, cl)
	}
	for name, c := range map[string]map[string]any{
		"foreign audience": {"iss": googleIssuer, "aud": "someone-else", "exp": exp},
		"foreign issuer":   {"iss": "https://evil.example", "aud": "web-id", "exp": exp},
		"expired":          {"iss": googleIssuer, "aud": "web-id", "exp": time.Now().Add(-time.Hour).Unix()},
	} {
		if _, err := g.Verify(context.Background(), signToken(t, key, c)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}

	a := testVerifier(key, appleIssuer, "", []string{"com.mark8ly.admin"})
	tok := signToken(t, key, map[string]any{"iss": appleIssuer, "aud": "com.mark8ly.admin", "exp": exp, "email": "x@y.com", "email_verified": "true", "nonce": "n"})
	cl, err = a.Verify(context.Background(), tok)
	if err != nil || !cl.EmailVerified || cl.Nonce != "n" {
		t.Fatalf("apple token: %v %+v", err, cl)
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	if _, err := a.Verify(context.Background(), signToken(t, other, map[string]any{"iss": appleIssuer, "aud": "com.mark8ly.admin", "exp": exp})); err == nil {
		t.Fatal("token signed by another key accepted")
	}
}

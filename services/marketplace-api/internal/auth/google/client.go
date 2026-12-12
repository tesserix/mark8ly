package google

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Claims is what a verified Google id_token tells us.
type Claims struct {
	Subject       string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
}

// Provider is Google's side of the code flow.
type Provider interface {
	AuthCodeURL(state, nonce, verifier string) string
	// Exchange redeems the code with the PKCE verifier and returns the
	// claims of an id_token whose signature, issuer, audience, expiry and
	// nonce all checked out.
	Exchange(ctx context.Context, code, verifier, nonce string) (*Claims, error)
}

// Google endpoints, fixed so boot needs no discovery round trip.
const (
	issuer   = "https://accounts.google.com"
	authURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	tokenURL = "https://oauth2.googleapis.com/token"
	jwksURL  = "https://www.googleapis.com/oauth2/v3/certs"
)

// Client is the production Provider.
type Client struct {
	oauth    *oauth2.Config
	verifier *gooidc.IDTokenVerifier
	http     *http.Client
}

// NewClient builds the Google client. It makes no network call.
func NewClient(ctx context.Context, clientID, clientSecret, redirectURL string) *Client {
	return newClient(ctx, gooidc.ProviderConfig{IssuerURL: issuer, AuthURL: authURL, TokenURL: tokenURL, JWKSURL: jwksURL},
		clientID, clientSecret, redirectURL)
}

func newClient(ctx context.Context, pc gooidc.ProviderConfig, clientID, clientSecret, redirectURL string) *Client {
	hc := &http.Client{Timeout: 10 * time.Second}
	// The JWKS fetches use the client stored in this context.
	p := pc.NewProvider(gooidc.ClientContext(ctx, hc))
	return &Client{
		oauth: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Endpoint:     p.Endpoint(),
			Scopes:       []string{gooidc.ScopeOpenID, "email", "profile"},
		},
		verifier: p.Verifier(&gooidc.Config{ClientID: clientID}),
		http:     hc,
	}
}

// AuthCodeURL is Google's consent URL with PKCE S256 and the nonce.
func (c *Client) AuthCodeURL(state, nonce, verifier string) string {
	return c.oauth.AuthCodeURL(state,
		oauth2.S256ChallengeOption(verifier),
		gooidc.Nonce(nonce),
		oauth2.SetAuthURLParam("prompt", "select_account"),
	)
}

// Exchange implements Provider.
func (c *Client) Exchange(ctx context.Context, code, verifier, nonce string) (*Claims, error) {
	tok, err := c.oauth.Exchange(context.WithValue(ctx, oauth2.HTTPClient, c.http), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("google: exchange: %w", err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return nil, errors.New("google: no id_token")
	}
	idt, err := c.verifier.Verify(ctx, raw)
	if err != nil {
		return nil, fmt.Errorf("google: verify id_token: %w", err)
	}
	if idt.Nonce != nonce {
		return nil, errors.New("google: nonce mismatch")
	}
	var cl Claims
	if err := idt.Claims(&cl); err != nil {
		return nil, fmt.Errorf("google: claims: %w", err)
	}
	return &cl, nil
}

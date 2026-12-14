package mobileauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

// SocialClaims is what a verified Google or Apple identity token says.
type SocialClaims struct {
	Subject       string
	Email         string
	EmailVerified bool
	Nonce         string
}

// IDTokenVerifier checks an identity token minted on the phone by Google's
// or Apple's native SDK: signature against the provider's JWKS, issuer,
// expiry and an audience from the app's own client ids.
type IDTokenVerifier interface {
	Verify(ctx context.Context, raw string) (*SocialClaims, error)
}

// Sellers maps a verified email to a seller. *identity.Cognito is the
// production one; it is the same contract web Google sign-in uses.
type Sellers interface {
	ResolveUserIDByEmail(ctx context.Context, email string) (string, error)
	AccountEnabled(ctx context.Context, userID string) (bool, error)
	ValidateSocial(ctx context.Context, userID, provider, subject string) error
}

// Google and Apple issuers and key sets, fixed so boot needs no discovery.
const (
	googleIssuer = "https://accounts.google.com"
	googleJWKS   = "https://www.googleapis.com/oauth2/v3/certs"
	appleIssuer  = "https://appleid.apple.com"
	appleJWKS    = "https://appleid.apple.com/auth/keys"
)

// oidcVerifier is the production IDTokenVerifier.
type oidcVerifier struct {
	v         *gooidc.IDTokenVerifier
	audiences []string
	// altIssuer: Google also signs tokens with the bare host as issuer.
	altIssuer string
}

// NewGoogleVerifier accepts tokens whose audience is one of clientIDs (the
// web client id the native SDK requests tokens for, plus the iOS and
// Android ids so either platform's configuration works).
func NewGoogleVerifier(ctx context.Context, clientIDs []string) IDTokenVerifier {
	return newOIDCVerifier(ctx, googleIssuer, googleJWKS, clientIDs, "accounts.google.com")
}

// NewAppleVerifier accepts tokens whose audience is one of the app's
// bundle ids.
func NewAppleVerifier(ctx context.Context, bundleIDs []string) IDTokenVerifier {
	return newOIDCVerifier(ctx, appleIssuer, appleJWKS, bundleIDs, "")
}

func newOIDCVerifier(ctx context.Context, issuer, jwks string, audiences []string, altIssuer string) *oidcVerifier {
	hc := &http.Client{Timeout: 10 * time.Second}
	ks := gooidc.NewRemoteKeySet(gooidc.ClientContext(ctx, hc), jwks)
	return &oidcVerifier{
		// The audience and issuer are checked below: go-oidc takes one of each.
		v:         gooidc.NewVerifier(issuer, ks, &gooidc.Config{SkipClientIDCheck: true, SkipIssuerCheck: altIssuer != ""}),
		audiences: audiences,
		altIssuer: altIssuer,
	}
}

func (o *oidcVerifier) Verify(ctx context.Context, raw string) (*SocialClaims, error) {
	if len(o.audiences) == 0 {
		return nil, errors.New("no audiences configured")
	}
	idt, err := o.v.Verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	if o.altIssuer != "" && idt.Issuer != googleIssuer && idt.Issuer != o.altIssuer {
		return nil, fmt.Errorf("unexpected issuer %q", idt.Issuer)
	}
	if !slices.ContainsFunc(idt.Audience, func(a string) bool { return slices.Contains(o.audiences, a) }) {
		return nil, errors.New("audience not accepted")
	}
	var cl struct {
		Email string `json:"email"`
		// Apple sends "true" as a string; Google sends a boolean.
		EmailVerified any `json:"email_verified"`
	}
	if err := idt.Claims(&cl); err != nil {
		return nil, err
	}
	verified := cl.EmailVerified == true || cl.EmailVerified == "true"
	return &SocialClaims{Subject: idt.Subject, Email: cl.Email, EmailVerified: verified, Nonce: idt.Nonce}, nil
}

type socialRequest struct {
	IDToken string `json:"id_token"`
	// Apple only: the raw nonce whose SHA-256 (hex) the app put on the
	// request, so a token lifted from another app's flow is refused.
	Nonce string `json:"nonce"`
}

func (h *Handler) google(c *gin.Context) { h.social(c, "google", h.cfg.Google) }
func (h *Handler) apple(c *gin.Context)  { h.social(c, "apple", h.cfg.Apple) }

// social signs a seller in with a native Google or Apple identity token.
// Like web Google sign-in it only finds existing sellers by verified email;
// it never creates one.
func (h *Handler) social(c *gin.Context, provider string, v IDTokenVerifier) {
	if v == nil || h.cfg.Sellers == nil {
		abort(c, http.StatusServiceUnavailable, "provider_unavailable", "This sign-in option isn't available yet. Use your email and password.")
		return
	}
	var req socialRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.IDToken) == "" {
		abort(c, http.StatusBadRequest, "invalid_request", "id_token is required")
		return
	}
	if provider == "apple" && req.Nonce == "" {
		abort(c, http.StatusBadRequest, "invalid_request", "nonce is required")
		return
	}
	ctx := c.Request.Context()
	failMsg := "Couldn't sign you in with " + displayName(provider) + ". Try again."

	claims, err := v.Verify(ctx, req.IDToken)
	if err != nil {
		h.cfg.Logger.Warn("mobile social: token refused", "provider", provider, "err", err)
		abort(c, http.StatusUnauthorized, provider+"_failed", failMsg)
		return
	}
	if provider == "apple" {
		sum := sha256.Sum256([]byte(req.Nonce))
		if claims.Nonce != hex.EncodeToString(sum[:]) {
			abort(c, http.StatusUnauthorized, provider+"_failed", failMsg)
			return
		}
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if !claims.EmailVerified || email == "" {
		abort(c, http.StatusUnauthorized, "email_not_verified", "Your "+displayName(provider)+" email isn't verified.")
		return
	}

	noAccount := "No mark8ly account uses this " + displayName(provider) + " email. Sign in with your password instead."
	if provider == "apple" && strings.HasSuffix(email, "@privaterelay.appleid.com") {
		noAccount = "Apple hid your email, so we can't find your account. Share your email with mark8ly or sign in with your password."
	}
	uid, err := h.cfg.Sellers.ResolveUserIDByEmail(ctx, email)
	switch {
	case errors.Is(err, idperr.ErrUserNotFound):
		abort(c, http.StatusUnauthorized, "no_account", noAccount)
		return
	case err != nil:
		h.cfg.Logger.Error("mobile social: resolve seller", "provider", provider, "err", err)
		abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
		return
	}
	// Social sign-in bypasses Cognito, so a disabled account must be refused
	// here. Unreachable fails closed.
	enabled, err := h.cfg.Sellers.AccountEnabled(ctx, uid)
	switch {
	case errors.Is(err, idperr.ErrUserNotFound):
		abort(c, http.StatusUnauthorized, "no_account", noAccount)
		return
	case err != nil:
		h.cfg.Logger.Error("mobile social: account status", "provider", provider, "err", err, "user_id", uid)
		abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
		return
	case !enabled:
		abort(c, http.StatusForbidden, "account_disabled", "This account is disabled.")
		return
	}
	if err := h.cfg.Sellers.ValidateSocial(ctx, uid, provider, claims.Subject); err != nil {
		status := http.StatusBadGateway
		code := "auth_unavailable"
		if errors.Is(err, idperr.ErrInvalidCredentials) {
			status = http.StatusUnauthorized
			code = "social_identity_mismatch"
		}
		abort(c, status, code, failMsg)
		return
	}
	h.finish(c, uid, email, provider+"_mobile", "")
}

func displayName(provider string) string {
	if provider == "apple" {
		return "Apple"
	}
	return "Google"
}

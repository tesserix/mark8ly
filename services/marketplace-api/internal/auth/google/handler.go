// Package google is "Continue with Google" on the Cognito stack. The admin
// and storefront servers call these internal routes; the client secret, the
// code exchange and the id_token check stay in marketplace-api.
//
//	POST /auth/google/start     both engines: sealed state + Google URL
//	POST /auth/google/callback  admin engine: seller session, or shopper handoff code
//	POST /auth/google/redeem    storefront engine: handoff code -> {uid, email}
//
// Google returns to one fixed admin route (GOOGLE_REDIRECT_URL); a shopper is
// handed on to their store with a 30-second single-use code.
package google

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"

	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/session/internalauth"
	"github.com/mark8ly/marketplace-api/internal/auth/signin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/geoip"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

const (
	stateTTL   = 10 * time.Minute
	handoffTTL = 30 * time.Second
)

// SellerResolver maps a verified email to an existing seller's user id
// (idperr.ErrUserNotFound when there is none) and says whether that seller's
// Cognito account is enabled. *identity.Cognito is the production one.
type SellerResolver interface {
	ResolveUserIDByEmail(ctx context.Context, email string) (string, error)
	AccountEnabled(ctx context.Context, userID string) (bool, error)
	ValidateGoogle(ctx context.Context, userID, subject string) error
	ValidateSocial(ctx context.Context, userID, provider, subject string) error
	LinkGoogleOnly(ctx context.Context, userID, email, subject string) error
}

// ShopperAccounts finds or creates the shopper-pool account for an email.
// *customer.Accounts is the production one.
type ShopperAccounts interface {
	EnsureShopper(ctx context.Context, email string) (sub string, err error)
}

// Config holds the handler's dependencies. The seller and shopper parts are
// needed only by the callback; the storefront engine leaves them nil.
type Config struct {
	Provider Provider
	// Key is SESSION_ENCRYPT_KEY; the state and handoff keys derive from it.
	Key string
	// RedirectURL is GOOGLE_REDIRECT_URL on admin.<base>; <base> bounds return_to.
	RedirectURL    string
	InternalSecret string

	Sessions *session.Manager
	Sellers  SellerResolver
	Tenants  signin.TenantLister
	Complete signin.Completer
	Shoppers ShopperAccounts
	Replay   ReplayStore

	Logger *slog.Logger
	Now    func() time.Time
}

// Handler serves the /auth/google routes.
type Handler struct {
	cfg            Config
	state, handoff *sealer
	scheme, base   string
}

// NewHandler validates cfg and builds the handler.
func NewHandler(cfg Config) (*Handler, error) {
	if cfg.Provider == nil {
		return nil, errors.New("google: no provider")
	}
	u, err := url.Parse(cfg.RedirectURL)
	if err != nil || u.Host == "" || !strings.HasPrefix(u.Host, "admin.") {
		return nil, fmt.Errorf("google: redirect URL must be on admin.<base>")
	}
	if host := u.Hostname(); u.Scheme != "https" &&
		(u.Scheme != "http" || (host != "localhost" && host != "127.0.0.1" && !strings.HasSuffix(host, ".localhost"))) {
		return nil, fmt.Errorf("google: redirect URL must be https (http only on localhost)")
	}
	st, err := newSealer(cfg.Key, stateInfo)
	if err != nil {
		return nil, err
	}
	ho, err := newSealer(cfg.Key, handoffInfo)
	if err != nil {
		return nil, err
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Handler{cfg: cfg, state: st, handoff: ho, scheme: u.Scheme, base: strings.TrimPrefix(u.Host, "admin.")}, nil
}

// RegisterStart mounts POST /google/start on the /auth group.
func (h *Handler) RegisterStart(r *gin.RouterGroup) {
	r.POST("/google/start", h.requireInternal, h.start)
}

// RegisterCallback mounts POST /google/callback (admin engine).
func (h *Handler) RegisterCallback(r *gin.RouterGroup) {
	r.POST("/google/callback", h.requireInternal, h.callback)
}

// RegisterRedeem mounts POST /google/redeem (storefront engine).
func (h *Handler) RegisterRedeem(r *gin.RouterGroup) {
	r.POST("/google/redeem", h.requireInternal, h.redeem)
}

func (h *Handler) requireInternal(c *gin.Context) {
	if h.cfg.InternalSecret == "" {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "not_configured"})
		return
	}
	if !internalauth.Equal(c.GetHeader(internalauth.Header), h.cfg.InternalSecret) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
	}
}

// fail answers an error; store_slug lets the admin callback send a shopper
// back to their store.
func fail(c *gin.Context, status int, code, storeSlug string) {
	body := gin.H{"error": code}
	if storeSlug != "" {
		body["store_slug"] = storeSlug
	}
	c.JSON(status, body)
}

var slugRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

type startRequest struct {
	Kind      string `json:"kind"`
	StoreSlug string `json:"store_slug"`
	ReturnTo  string `json:"return_to"`
}

func (h *Handler) start(c *gin.Context) {
	var req startRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_request", "")
		return
	}
	switch req.Kind {
	case "seller_link":
		if h.linkSession(c) == nil {
			return
		}
		req.StoreSlug = ""
		u, _ := url.Parse(h.returnTo("seller", "", req.ReturnTo))
		u.Path = "/settings/security"
		u.RawQuery = ""
		u.Fragment = ""
		req.ReturnTo = u.String()
	case "seller":
		req.StoreSlug = ""
	case "shopper":
		if !slugRE.MatchString(req.StoreSlug) {
			fail(c, http.StatusBadRequest, "invalid_request", "")
			return
		}
	default:
		fail(c, http.StatusBadRequest, "invalid_request", "")
		return
	}
	binding := randomToken(32)
	st := state{
		Kind:         req.Kind,
		StoreSlug:    req.StoreSlug,
		ReturnTo:     h.returnTo(req.Kind, req.StoreSlug, req.ReturnTo),
		Nonce:        randomToken(16),
		CodeVerifier: oauth2.GenerateVerifier(),
		BindingHash:  hashBinding(binding),
		Exp:          h.cfg.Now().Add(stateTTL).Unix(),
	}
	if req.Kind == "seller_link" {
		current := h.linkSession(c)
		if current == nil {
			return
		}
		st.LinkUID = current.UID
		st.SessionBinding = linkSessionBinding(current)
		st.JTI = randomToken(16)
	}
	sealed, err := h.state.seal(st)
	if err != nil {
		h.cfg.Logger.Error("google: seal state", "err", err)
		fail(c, http.StatusInternalServerError, "internal_error", "")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"auth_url": h.cfg.Provider.AuthCodeURL(sealed, st.Nonce, st.CodeVerifier),
		"binding":  binding,
	}})
}

// returnTo keeps raw only when it is on a host this kind of login may land
// on: admin.<base> or <slug>-admin.<base> for a seller, the store's own host
// for a shopper. Anything else is that kind's default page.
func (h *Handler) returnTo(kind, slug, raw string) string {
	def := h.scheme + "://admin." + h.base + "/"
	if kind == "shopper" {
		def = h.scheme + "://" + slug + "." + h.base + "/"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != h.scheme || u.User != nil {
		return def
	}
	ok := false
	if kind == "shopper" {
		ok = u.Host == slug+"."+h.base
	} else {
		prefix, isTenant := strings.CutSuffix(u.Host, "-admin."+h.base)
		ok = u.Host == "admin."+h.base || (isTenant && slugRE.MatchString(prefix))
	}
	if !ok {
		return def
	}
	return u.String()
}

type callbackRequest struct {
	Cancelled bool   `json:"cancelled,omitempty"`
	Code      string `json:"code"`
	State     string `json:"state"`
	Binding   string `json:"binding"`
}

func (h *Handler) callback(c *gin.Context) {
	var req callbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_request", "")
		return
	}
	var st state
	if err := h.state.open(req.State, &st); err != nil || st.expired(h.cfg.Now()) ||
		subtle.ConstantTimeCompare([]byte(hashBinding(req.Binding)), []byte(st.BindingHash)) != 1 || req.Binding == "" {
		fail(c, http.StatusBadRequest, "invalid_state", "")
		return
	}
	if req.Cancelled {
		if st.Kind == "seller_link" {
			if h.boundLinkSession(c, st) == nil {
				return
			}
			c.JSON(http.StatusOK, gin.H{"data": gin.H{"kind": "link_cancelled", "return_to": st.ReturnTo}})
			return
		}
		fail(c, http.StatusUnauthorized, "google_failed", st.StoreSlug)
		return
	}
	ctx := c.Request.Context()
	claims, err := h.cfg.Provider.Exchange(ctx, req.Code, st.CodeVerifier, st.Nonce)
	if err != nil {
		h.cfg.Logger.Warn("google: code exchange failed", "err", err, "kind", st.Kind)
		fail(c, http.StatusUnauthorized, "google_failed", st.StoreSlug)
		return
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if !claims.EmailVerified || email == "" {
		fail(c, http.StatusUnauthorized, "email_not_verified", st.StoreSlug)
		return
	}
	if st.Kind == "seller_link" {
		h.link(c, st, email, claims.Subject)
		return
	}
	if st.Kind == "shopper" {
		h.shopper(c, st, email)
		return
	}
	h.seller(c, st, email, claims.Subject)
}

// seller finishes exactly as POST /auth/login does after the password check.
func (h *Handler) seller(c *gin.Context, st state, email, subject string) {
	if h.cfg.Sellers == nil || h.cfg.Complete == nil {
		fail(c, http.StatusServiceUnavailable, "unavailable", "")
		return
	}
	ctx := c.Request.Context()
	userID, err := h.cfg.Sellers.ResolveUserIDByEmail(ctx, email)
	switch {
	case errors.Is(err, idperr.ErrUserNotFound):
		fail(c, http.StatusUnauthorized, "no_account", "")
		return
	case err != nil:
		h.cfg.Logger.Error("google: resolve seller", "err", err)
		fail(c, http.StatusServiceUnavailable, "unavailable", "")
		return
	}
	// A password login is refused by Cognito for a disabled account; Google
	// bypasses Cognito, so ask it. Unreachable fails closed.
	enabled, err := h.cfg.Sellers.AccountEnabled(ctx, userID)
	switch {
	case errors.Is(err, idperr.ErrUserNotFound):
		fail(c, http.StatusUnauthorized, "no_account", "")
		return
	case err != nil:
		h.cfg.Logger.Error("google: seller account status", "err", err, "user_id", userID)
		fail(c, http.StatusServiceUnavailable, "unavailable", "")
		return
	case !enabled:
		fail(c, http.StatusForbidden, "account_disabled", "")
		return
	}
	if err := h.cfg.Sellers.ValidateGoogle(ctx, userID, subject); err != nil {
		status := http.StatusServiceUnavailable
		code := "unavailable"
		if errors.Is(err, idperr.ErrInvalidCredentials) {
			status = http.StatusUnauthorized
			code = "google_identity_mismatch"
		}
		fail(c, status, code, "")
		return
	}
	var tenantID string
	if h.cfg.Tenants != nil {
		// shortcut: the first tenant, as /auth/login does without
		// workspace_tenant; the admin's tenant picker handles the rest.
		tenants, err := h.cfg.Tenants.ListMemberTenants(ctx, userID)
		if err != nil {
			h.cfg.Logger.Error("google: list member tenants", "err", err, "user_id", userID)
			fail(c, http.StatusServiceUnavailable, "unavailable", "")
			return
		}
		if len(tenants) > 0 {
			tenantID = tenants[0]
		}
	}
	if tenantID == "" {
		fail(c, http.StatusForbidden, "not_member", "")
		return
	}
	ua := c.Request.UserAgent()
	res, err := h.cfg.Complete.CompleteForProvider(ctx, c.Writer, autologin.LoginContext{
		UID:       userID,
		Email:     email,
		TenantID:  tenantID,
		UserAgent: ua,
		IPAddress: c.ClientIP(),
		Device:    signin.DeviceFromUA(ua),
		Country:   geoip.CountryFromHeaders(c.Request.Header),
		Provider:  "google",
	})
	switch {
	case errors.Is(err, autologin.ErrNotMember):
		fail(c, http.StatusForbidden, "not_member", "")
		return
	case err != nil:
		h.cfg.Logger.Error("google: post-identity gauntlet failed", "err", err, "user_id", userID)
		fail(c, http.StatusInternalServerError, "internal_error", "")
		return
	}
	data := gin.H{"uid": res.UID, "email": res.Email, "tenant_id": res.TenantID, "kind": "seller", "return_to": st.ReturnTo}
	if res.MFARequired || res.EmailOTPRequired {
		data["mfa_required"] = res.MFARequired
		data["email_otp_required"] = res.EmailOTPRequired
	}
	c.JSON(http.StatusOK, gin.H{"data": data})
}

func (h *Handler) shopper(c *gin.Context, st state, email string) {
	if h.cfg.Shoppers == nil {
		fail(c, http.StatusServiceUnavailable, "unavailable", st.StoreSlug)
		return
	}
	sub, err := h.cfg.Shoppers.EnsureShopper(c.Request.Context(), email)
	if err != nil {
		h.cfg.Logger.Error("google: ensure shopper account", "err", err)
		fail(c, http.StatusServiceUnavailable, "unavailable", st.StoreSlug)
		return
	}
	code, err := h.handoff.seal(handoff{
		JTI:         randomToken(16),
		UID:         sub,
		Email:       email,
		StoreSlug:   st.StoreSlug,
		BindingHash: st.BindingHash,
		Exp:         h.cfg.Now().Add(handoffTTL).Unix(),
	})
	if err != nil {
		h.cfg.Logger.Error("google: seal handoff", "err", err)
		fail(c, http.StatusInternalServerError, "internal_error", st.StoreSlug)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"kind": "shopper", "store_slug": st.StoreSlug, "return_to": st.ReturnTo, "handoff_code": code,
	}})
}

type redeemRequest struct {
	HandoffCode string `json:"handoff_code"`
	StoreSlug   string `json:"store_slug"`
	Binding     string `json:"binding"`
}

func (h *Handler) redeem(c *gin.Context) {
	var req redeemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_request", "")
		return
	}
	var ho handoff
	if err := h.handoff.open(req.HandoffCode, &ho); err != nil || ho.StoreSlug != req.StoreSlug ||
		h.cfg.Now().Unix() > ho.Exp || ho.JTI == "" || req.Binding == "" ||
		subtle.ConstantTimeCompare([]byte(hashBinding(req.Binding)), []byte(ho.BindingHash)) != 1 {
		// Checked before the claim, so a wrong-browser attempt does not burn the code.
		fail(c, http.StatusBadRequest, "invalid_code", "")
		return
	}
	if h.cfg.Replay == nil {
		fail(c, http.StatusServiceUnavailable, "unavailable", "")
		return
	}
	first, err := h.cfg.Replay.Claim(c.Request.Context(), ho.JTI, time.Unix(ho.Exp, 0))
	if err != nil {
		h.cfg.Logger.Error("google: claim handoff code", "err", err)
		fail(c, http.StatusServiceUnavailable, "unavailable", "")
		return
	}
	if !first {
		fail(c, http.StatusBadRequest, "invalid_code", "")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"uid": ho.UID, "email": ho.Email}})
}

package mobileauth

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/signin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/deviceguard"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/emailotp"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/geoip"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usermfa"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usersessions"
	"github.com/mark8ly/marketplace-api/internal/platform/identity"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
	"github.com/mark8ly/marketplace-api/internal/teamproxy"
)

// Password is the seller pool: password check and reset. *identity.Cognito.
type Password interface {
	SignIn(ctx context.Context, email, password string) (userID, mappedEmail string, err error)
	SendPasswordResetCode(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, email, code, newPassword string) error
}

// PasskeyRemover removes every passkey of the account with this email and
// revokes the sessions they started.
type PasskeyRemover interface {
	RemoveAllForEmail(ctx context.Context, email string) (int, error)
}

// Completer runs the post-identity gauntlet. *autologin.Service.
type Completer interface {
	CompleteForProvider(ctx context.Context, w http.ResponseWriter, lc autologin.LoginContext) (*autologin.Result, error)
}

// Tenants lists the tenants a user belongs to, with names and roles, for
// the app's store switcher. *teamproxy.Client.
type Tenants interface {
	ListMyTenants(ctx context.Context, uid string) ([]teamproxy.TenantMembership, error)
}

// EmailOTP is the new-device emailed code. *loginotp.Gate.
type EmailOTP interface {
	IssueChallenge(ctx context.Context, email, ip string) error
	Verify(ctx context.Context, email, code string) error
}

// MFA verifies an authenticator-app code. *usermfa.Service.
type MFA interface {
	Verify(ctx context.Context, userID, code string) error
}

// Registry is the user_sessions table. *usersessions.Repository.
type Registry interface {
	Create(ctx context.Context, p usersessions.CreateParams) (string, error)
	IsActive(ctx context.Context, id, userID string) (bool, error)
	Touch(ctx context.Context, id string) error
	Revoke(ctx context.Context, id, userID string) error
	CreatedAt(ctx context.Context, id, userID string) (time.Time, error)
}

// Config holds the Handler's dependencies. EmailOTP may be nil (the
// gauntlet then never asks for a code, so no pending email challenge can
// exist); the rest are required.
type Config struct {
	Password Password
	Complete Completer
	Tenants  Tenants
	EmailOTP EmailOTP
	MFA      MFA
	Registry Registry
	// Passkeys, when set, clears the account's passkeys after a password reset.
	Passkeys PasskeyRemover
	// Sellers, Google and Apple back native social sign-in; a nil verifier
	// answers that route with provider_unavailable.
	Sellers  Sellers
	Google   IDTokenVerifier
	Apple    IDTokenVerifier
	Sessions *session.Manager
	Codec    *Codec
	Logger   *slog.Logger
	// Passkey backs passkey sign-in and setup; an empty RPID leaves those routes unmounted.
	Passkey PasskeyConfig
}

// Handler serves the mobile sign-in routes.
type Handler struct{ cfg Config }

// New returns a Handler.
func New(cfg Config) *Handler {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &Handler{cfg: cfg}
}

// Register mounts the routes on g, which the caller has already put behind
// a per-IP rate limit (these are the unauthenticated, brute-forceable
// surfaces of the mobile API).
func (h *Handler) Register(g *gin.RouterGroup) {
	g.POST("/login", h.login)
	g.POST("/otp/verify", h.verifyOTP)
	g.POST("/otp/resend", h.resendOTP)
	g.POST("/totp/verify", h.verifyTOTP)
	g.POST("/refresh", h.refresh)
	g.POST("/logout", h.logout)
	g.POST("/password/forgot", h.forgotPassword)
	g.POST("/password/reset", h.resetPassword)
	g.POST("/google", h.google)
	g.POST("/apple", h.apple)
	if h.cfg.Passkey.RPID != "" {
		g.POST("/passkey/login/begin", h.passkeyLoginBegin)
		g.POST("/passkey/login/finish", h.passkeyLoginFinish)
	}
}

var errNoRows = sql.ErrNoRows

const unavailableMsg = "Sign-in is temporarily unavailable. Try again shortly."

func abort(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": code, "message": msg})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// login checks the password, then runs the web's gauntlet. A step-up
// (authenticator or new-device code) is a successful answer carrying a
// pending_token, not an error.
func (h *Handler) login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Email) == "" || req.Password == "" {
		abort(c, http.StatusBadRequest, "invalid_request", "email and password are required")
		return
	}
	ctx := c.Request.Context()

	uid, email, err := h.cfg.Password.SignIn(ctx, req.Email, req.Password)
	if err != nil {
		h.signInError(c, err)
		return
	}
	h.finish(c, uid, email, "cognito_mobile", "")
}

// finish runs everything after the identity is proven: store lookup, the
// web sign-in gauntlet, then either a pending step-up token or app tokens.
// Password, Google, Apple and passkey sign-in all end here so they cannot
// diverge. passkeyID is the passkey used, "" for the others.
func (h *Handler) finish(c *gin.Context, uid, email, provider, passkeyID string) {
	ctx := c.Request.Context()
	tenants, err := h.cfg.Tenants.ListMyTenants(ctx, uid)
	if err != nil {
		h.cfg.Logger.Error("mobile login: tenant lookup failed", "err", err, "user_id", uid)
		abort(c, http.StatusBadGateway, "platform_unavailable", "could not look up your stores")
		return
	}
	if len(tenants) == 0 {
		abort(c, http.StatusNotFound, "no_store", "We couldn't find a store for this account. Did you finish onboarding?")
		return
	}
	tenantID := tenants[0].TenantID

	// The gauntlet writes its outcome as cookies, which a phone has no use
	// for: capture them and hand the pending state back as a token instead.
	rec := httptest.NewRecorder()
	ua := c.Request.UserAgent()
	res, err := h.cfg.Complete.CompleteForProvider(ctx, rec, autologin.LoginContext{
		UID:       uid,
		Email:     email,
		TenantID:  tenantID,
		UserAgent: ua,
		IPAddress: c.ClientIP(),
		Device:    signin.DeviceFromUA(ua),
		Country:   geoip.CountryFromHeaders(c.Request.Header),
		Provider:  provider,
		PasskeyID: passkeyID,
	})
	switch {
	case errors.Is(err, autologin.ErrNotMember):
		abort(c, http.StatusForbidden, "forbidden", "This account has no access to that store.")
		return
	case err != nil:
		h.cfg.Logger.Error("mobile login: gauntlet failed", "err", err, "user_id", uid)
		abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
		return
	}

	data := gin.H{
		"uid":                res.UID,
		"email":              res.Email,
		"tenant_id":          res.TenantID,
		"tenants":            tenants,
		"email_otp_required": res.EmailOTPRequired,
		"mfa_required":       res.MFARequired,
		"totp_required":      res.MFARequired,
	}
	if res.MFARequired || res.EmailOTPRequired {
		pending := pendingFrom(rec)
		if pending == "" {
			h.cfg.Logger.Error("mobile login: step-up without a pending cookie", "user_id", uid)
			abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
			return
		}
		data["pending_token"] = pending
		c.JSON(http.StatusOK, gin.H{"data": data})
		return
	}

	toks, err := h.cfg.Codec.Mint(Identity{UID: res.UID, Email: res.Email, TenantID: res.TenantID, SessionID: res.RegistrySessionID})
	if err != nil {
		h.cfg.Logger.Error("mobile login: mint", "err", err, "user_id", uid)
		abort(c, http.StatusInternalServerError, "session_mint_failed", unavailableMsg)
		return
	}
	putTokens(data, toks)
	c.JSON(http.StatusOK, gin.H{"data": data})
}

// signInError maps the identity provider's refusals. Anything unmapped is
// an outage, never a 401: a merchant typing a correct password during an
// outage would otherwise retry forever.
func (h *Handler) signInError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, idperr.ErrInvalidCredentials), errors.Is(err, identity.ErrNotLinked):
		if errors.Is(err, identity.ErrNotLinked) {
			h.cfg.Logger.Warn("mobile login: password accepted for an account with no auth_identities row")
		}
		abort(c, http.StatusUnauthorized, "invalid_credentials", "Couldn't sign you in. Check your details and try again.")
	case errors.Is(err, idperr.ErrPasswordResetRequired):
		abort(c, http.StatusForbidden, "reset_required", "Reset your password to continue. We'll email you a code.")
	case errors.Is(err, idperr.ErrNotConfirmed):
		abort(c, http.StatusForbidden, "not_confirmed", "Confirm your email address before signing in.")
	case errors.Is(err, idperr.ErrTooManyAttempts):
		abort(c, http.StatusTooManyRequests, "too_many_attempts", "Too many attempts. Wait a few minutes and try again.")
	default:
		h.cfg.Logger.Error("mobile login: identity provider failed", "err", err)
		abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
	}
}

func pendingFrom(rec *httptest.ResponseRecorder) string {
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == session.PendingCookieName && ck.Value != "" {
			return ck.Value
		}
	}
	return ""
}

func putTokens(data gin.H, t Tokens) {
	data["access_token"] = t.Access
	data["refresh_token"] = t.Refresh
	data["token_type"] = "Bearer"
	data["expires_in"] = t.ExpiresIn
}

type codeRequest struct {
	PendingToken string `json:"pending_token"`
	Code         string `json:"code"`
}

// openPending reads a step-up token of the given kind, writing the error
// response and returning nil when it is missing, forged, expired or of the
// other kind. Those cases answer alike so a caller cannot tell them apart.
func (h *Handler) openPending(c *gin.Context, token, kind, code string) *session.Pending {
	p, err := h.cfg.Sessions.OpenPending(token)
	if err != nil || p == nil || p.Kind != kind || p.UID == "" {
		abort(c, http.StatusUnauthorized, code, "This sign-in attempt has expired. Sign in again.")
		return nil
	}
	return p
}

func (h *Handler) verifyOTP(c *gin.Context) {
	var req codeRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.PendingToken == "" || strings.TrimSpace(req.Code) == "" {
		abort(c, http.StatusBadRequest, "invalid_request", "pending_token and code are required")
		return
	}
	if h.cfg.EmailOTP == nil {
		abort(c, http.StatusUnauthorized, "invalid_challenge", "This sign-in attempt has expired. Sign in again.")
		return
	}
	p := h.openPending(c, req.PendingToken, session.PendingKindEmailOTP, "invalid_challenge")
	if p == nil {
		return
	}
	// Checked against the sealed address, never one from the body: that
	// binding stops a code minted for one account completing another's.
	if err := h.cfg.EmailOTP.Verify(c.Request.Context(), p.Email, strings.TrimSpace(req.Code)); err != nil {
		switch {
		case errors.Is(err, emailotp.ErrRateLimited), errors.Is(err, emailotp.ErrTooManyAttempts):
			abort(c, http.StatusTooManyRequests, "too_many_attempts", "Too many wrong codes. Sign in again to get a new one.")
		case errors.Is(err, emailotp.ErrInvalidCode), errors.Is(err, emailotp.ErrExpired),
			errors.Is(err, emailotp.ErrAlreadyUsed), errors.Is(err, emailotp.ErrNoChallenge):
			abort(c, http.StatusUnauthorized, "invalid_code", "That code isn't right, or it has expired. Request a new one.")
		default:
			h.cfg.Logger.Error("mobile otp verify", "err", err, "user_id", p.UID)
			abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
		}
		return
	}
	h.complete(c, p, p.Fingerprint, p.Device, p.IPAddress)
}

func (h *Handler) resendOTP(c *gin.Context) {
	var req struct {
		PendingToken string `json:"pending_token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.PendingToken == "" {
		abort(c, http.StatusBadRequest, "invalid_request", "pending_token is required")
		return
	}
	if h.cfg.EmailOTP == nil {
		abort(c, http.StatusUnauthorized, "invalid_challenge", "This sign-in attempt has expired. Sign in again.")
		return
	}
	p := h.openPending(c, req.PendingToken, session.PendingKindEmailOTP, "invalid_challenge")
	if p == nil {
		return
	}
	if err := h.cfg.EmailOTP.IssueChallenge(c.Request.Context(), p.Email, c.ClientIP()); err != nil {
		if errors.Is(err, emailotp.ErrRateLimited) {
			abort(c, http.StatusTooManyRequests, "rate_limited", "You've requested too many codes. Try again in a few minutes.")
			return
		}
		h.cfg.Logger.Error("mobile otp resend", "err", err, "user_id", p.UID)
		abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
		return
	}
	// A fresh code needs a fresh challenge window, or a correct code would
	// arrive against a challenge about to expire.
	fresh := *p
	fresh.ExpiresAt = time.Time{}
	token, err := h.cfg.Sessions.SealPending(fresh)
	if err != nil {
		abort(c, http.StatusInternalServerError, "internal_error", unavailableMsg)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"sent": true, "pending_token": token}})
}

func (h *Handler) verifyTOTP(c *gin.Context) {
	var req codeRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.PendingToken == "" || strings.TrimSpace(req.Code) == "" {
		abort(c, http.StatusBadRequest, "invalid_request", "pending_token and code are required")
		return
	}
	p := h.openPending(c, req.PendingToken, session.PendingKindTOTP, "invalid_totp")
	if p == nil {
		return
	}
	if err := h.cfg.MFA.Verify(c.Request.Context(), p.UID, strings.TrimSpace(req.Code)); err != nil {
		if errors.Is(err, usermfa.ErrLocked) {
			abort(c, http.StatusTooManyRequests, "too_many_attempts", "Too many wrong codes. Wait 15 minutes and sign in again.")
			return
		}
		abort(c, http.StatusUnauthorized, "invalid_totp", "That code isn't right, or it has expired. Try the next one from your authenticator app.")
		return
	}
	// The TOTP pending state carries no device context (the gauntlet stops
	// before reading it), so record this request's.
	ua := c.Request.UserAgent()
	h.complete(c, p, deviceguard.Fingerprint(ua), signin.DeviceFromUA(ua), c.ClientIP())
}

// complete writes the registry row for a finished step-up and answers with
// tokens. A failed registry write does not block the merchant (they proved
// both factors); their tokens are then not bound to a row and refresh
// cannot be revoked from the web, which the log line records.
func (h *Handler) complete(c *gin.Context, p *session.Pending, fingerprint, device, ip string) {
	ctx := c.Request.Context()
	if device == "" {
		device = signin.DeviceFromUA(c.Request.UserAgent())
	}
	sid, err := h.cfg.Registry.Create(ctx, usersessions.CreateParams{
		UserID:      p.UID,
		TenantID:    p.TenantID,
		Device:      device,
		IPAddress:   ip,
		UserAgent:   c.Request.UserAgent(),
		Fingerprint: fingerprint,
	})
	if err != nil {
		h.cfg.Logger.Warn("mobile sign-in: session registry write failed", "err", err, "user_id", p.UID)
	}
	toks, err := h.cfg.Codec.Mint(Identity{UID: p.UID, Email: p.Email, TenantID: p.TenantID, SessionID: sid})
	if err != nil {
		abort(c, http.StatusInternalServerError, "session_mint_failed", unavailableMsg)
		return
	}
	data := gin.H{"uid": p.UID, "email": p.Email, "tenant_id": p.TenantID}
	if tenants, err := h.cfg.Tenants.ListMyTenants(ctx, p.UID); err == nil {
		data["tenants"] = tenants
	}
	putTokens(data, toks)
	c.JSON(http.StatusOK, gin.H{"data": data})
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// refresh swaps a live refresh token for a new pair. The registry row must
// still be active: revoking the session on the web ends the phone's sign-in
// at its next refresh.
func (h *Handler) refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.RefreshToken == "" {
		abort(c, http.StatusBadRequest, "invalid_request", "refresh_token is required")
		return
	}
	s, err := h.cfg.Codec.Open(req.RefreshToken, KindRefresh)
	if err != nil {
		abort(c, http.StatusUnauthorized, "invalid_refresh", "Your session has ended. Sign in again.")
		return
	}
	ctx := c.Request.Context()
	if s.SessionID != "" {
		ok, err := h.cfg.Registry.IsActive(ctx, s.SessionID, s.UID)
		if err != nil {
			h.cfg.Logger.Error("mobile refresh: registry check", "err", err, "user_id", s.UID)
			abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
			return
		}
		if !ok {
			abort(c, http.StatusUnauthorized, "invalid_refresh", "Your session has ended. Sign in again.")
			return
		}
		_ = h.cfg.Registry.Touch(ctx, s.SessionID)
	}
	toks, err := h.cfg.Codec.Mint(Identity{UID: s.UID, Email: s.Email, TenantID: s.TenantID, SessionID: s.SessionID})
	if err != nil {
		abort(c, http.StatusInternalServerError, "session_mint_failed", unavailableMsg)
		return
	}
	data := gin.H{}
	putTokens(data, toks)
	c.JSON(http.StatusOK, gin.H{"data": data})
}

// logout revokes the registry row the refresh token is bound to. Always
// 200: signing out of an already-ended session is not an error, and the
// app clears its tokens either way.
func (h *Handler) logout(c *gin.Context) {
	var req refreshRequest
	_ = c.ShouldBindJSON(&req)
	if s, err := h.cfg.Codec.Open(req.RefreshToken, KindRefresh); err == nil && s.SessionID != "" {
		if err := h.cfg.Registry.Revoke(c.Request.Context(), s.SessionID, s.UID); err != nil && !errors.Is(err, errNoRows) {
			h.cfg.Logger.Warn("mobile logout: revoke", "err", err, "user_id", s.UID)
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"logged_out": true}})
}

// forgotPassword has Cognito email a reset code. It answers the same
// whether or not the address has an account, so it cannot be used to find
// out who is a seller.
func (h *Handler) forgotPassword(c *gin.Context) {
	var req struct {
		Email string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Email) == "" {
		abort(c, http.StatusBadRequest, "invalid_request", "email is required")
		return
	}
	err := h.cfg.Password.SendPasswordResetCode(c.Request.Context(), req.Email)
	switch {
	case err == nil, errors.Is(err, idperr.ErrUserNotFound), errors.Is(err, idperr.ErrNotConfirmed):
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"sent": true}})
	case errors.Is(err, idperr.ErrTooManyAttempts):
		abort(c, http.StatusTooManyRequests, "rate_limited", "Too many requests. Try again in a few minutes.")
	default:
		h.cfg.Logger.Error("mobile password forgot", "err", err)
		abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
	}
}

func (h *Handler) resetPassword(c *gin.Context) {
	var req struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.Code) == "" || req.Password == "" {
		abort(c, http.StatusBadRequest, "invalid_request", "email, code and password are required")
		return
	}
	err := h.cfg.Password.ResetPassword(c.Request.Context(), req.Email, req.Code, req.Password)
	switch {
	case err == nil:
		// The reset has succeeded; a failure here is logged, never returned.
		if h.cfg.Passkeys != nil {
			if _, rerr := h.cfg.Passkeys.RemoveAllForEmail(context.WithoutCancel(c.Request.Context()), strings.TrimSpace(strings.ToLower(req.Email))); rerr != nil {
				h.cfg.Logger.Error("mobile password reset: remove passkeys", "err", rerr)
			}
		}
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"reset": true}})
	case errors.Is(err, idperr.ErrInvalidOobCode), errors.Is(err, idperr.ErrUserNotFound):
		abort(c, http.StatusBadRequest, "invalid_code", "That code isn't right, or it has expired. Request a new one.")
	case errors.Is(err, idperr.ErrWeakPassword):
		abort(c, http.StatusBadRequest, "weak_password", "Use at least 12 characters with upper and lower case letters, a number and a symbol.")
	case errors.Is(err, idperr.ErrTooManyAttempts):
		abort(c, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Try again in a few minutes.")
	default:
		h.cfg.Logger.Error("mobile password reset", "err", err)
		abort(c, http.StatusBadGateway, "auth_unavailable", unavailableMsg)
	}
}

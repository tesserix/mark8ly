package mobileauth

// Passkey sign-in and setup for the app. The ceremony's origin comes from the
// app's platform, never from the request: iOS presents https://<rpID>, Android
// its signing certificate's apk-key-hash.
//
//	POST /mobile/admin/auth/passkey/login/begin    {platform}                         -> {challenge_id, options}
//	POST /mobile/admin/auth/passkey/login/finish   {challenge_id, credential}         -> the /login token body
//	GET  /mobile/admin/me/passkeys/eligibility                                        -> {eligible}
//	POST /mobile/admin/me/passkeys/register/begin  {platform}                         -> {challenge_id, options}
//	POST /mobile/admin/me/passkeys/register/finish {challenge_id, credential, name?}  -> {id, name}

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/auth/passkey"
	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

// PasskeyConfig holds the passkey routes' dependencies.
type PasskeyConfig struct {
	// RPID is WEBAUTHN_RP_ID; empty leaves every passkey route unmounted (404).
	RPID              string
	AndroidCertSHA256 []string
	Ceremonies        passkey.CeremonyRunner
	Store             passkey.CredentialStore
	// IsDemo reports a DEMO_LOGIN_EMAILS account; those cannot add passkeys.
	IsDemo   func(email string) bool
	Notifier passkey.Notifier
	Audit    passkey.Auditor
}

const passkeyFailMsg = "Couldn't sign you in with that passkey. Try again or use your password."

var passkeyMsgs = map[string]string{
	"invalid_request":           "Something was missing from the request. Try again.",
	"invalid_name":              "Use up to 60 letters, numbers or symbols for the name.",
	"invalid_credentials":       passkeyFailMsg,
	"account_disabled":          "This account is disabled.",
	"not_allowed":               "Passkeys can't be added to this account.",
	"reauthentication_required": "Sign in again to add a passkey.",
	"limit_reached":             "You have the most passkeys allowed. Remove one first.",
	"already_registered":        "This device already has a passkey for your account.",
	"challenge_expired":         "That took too long. Try again.",
	"verification_failed":       "The passkey couldn't be verified. Try again.",
	"origin_not_allowed":        "Passkeys aren't available in this build of the app.",
	"internal_error":            unavailableMsg,
	"auth_unavailable":          unavailableMsg,
	"unauthorized":              "Your session has ended. Sign in again.",
}

func passkeyAbort(c *gin.Context, status int, code string) {
	abort(c, status, code, passkeyMsgs[code])
}

// RegisterMe mounts the signed-in passkey routes on g, which the caller has
// already put behind bearer auth; nothing when passkeys are off.
func (h *Handler) RegisterMe(g *gin.RouterGroup) {
	if h.cfg.Passkey.RPID == "" {
		return
	}
	g.GET("/passkeys/eligibility", h.passkeyEligibility)
	g.POST("/passkeys/register/begin", h.passkeyRegisterBegin)
	g.POST("/passkeys/register/finish", h.passkeyRegisterFinish)
}

// nativeOrigin reads {platform} and answers 400 when it names no app platform.
func (h *Handler) nativeOrigin(c *gin.Context) (string, bool) {
	var req struct {
		Platform string `json:"platform"`
	}
	_ = c.ShouldBindJSON(&req)
	origin, ok := passkey.NativeOrigin(h.cfg.Passkey.RPID, req.Platform, h.cfg.Passkey.AndroidCertSHA256)
	if !ok {
		passkeyAbort(c, http.StatusBadRequest, "invalid_request")
	}
	return origin, ok
}

// ceremonyOK maps a ceremony error as the web handler does; true when err is nil.
func (h *Handler) ceremonyOK(c *gin.Context, err error, op string) bool {
	if err == nil {
		return true
	}
	status, code := passkey.CeremonyError(err)
	if status == http.StatusInternalServerError {
		h.cfg.Logger.Error("mobile passkey: "+op, "err", err)
	}
	passkeyAbort(c, status, code)
	return false
}

func (h *Handler) passkeyLoginBegin(c *gin.Context) {
	origin, ok := h.nativeOrigin(c)
	if !ok {
		return
	}
	id, opts, err := h.cfg.Passkey.Ceremonies.BeginLogin(c.Request.Context(), origin)
	if !h.ceremonyOK(c, err, "begin login") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"challenge_id": id, "options": opts}})
}

type passkeyFinishRequest struct {
	ChallengeID string          `json:"challenge_id"`
	Credential  json.RawMessage `json:"credential"`
	Name        string          `json:"name"`
}

// passkeyLoginFinish verifies the assertion, refuses a disabled account as
// social sign-in does, then ends in finish with the passkey named, so the
// gauntlet skips the second step.
func (h *Handler) passkeyLoginFinish(c *gin.Context) {
	var req passkeyFinishRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ChallengeID == "" || len(req.Credential) == 0 {
		passkeyAbort(c, http.StatusBadRequest, "invalid_request")
		return
	}
	ctx := c.Request.Context()
	cred, err := h.cfg.Passkey.Ceremonies.FinishLogin(ctx, req.ChallengeID, req.Credential)
	switch {
	// One body for every refusal, so it says nothing about which credentials exist.
	case errors.Is(err, passkey.ErrNotFound), errors.Is(err, passkey.ErrVerificationFailed), errors.Is(err, passkey.ErrSignCountRegressed):
		passkeyAbort(c, http.StatusUnauthorized, "invalid_credentials")
		return
	case !h.ceremonyOK(c, err, "finish login"):
		return
	}
	uid := cred.UserID
	// A passkey bypasses Cognito, so a disabled account is refused here. Unreachable fails closed.
	enabled, err := h.cfg.Sellers.AccountEnabled(ctx, uid)
	switch {
	case errors.Is(err, idperr.ErrUserNotFound):
		passkeyAbort(c, http.StatusUnauthorized, "invalid_credentials")
		return
	case err != nil:
		h.cfg.Logger.Error("mobile passkey: account status", "err", err, "user_id", uid)
		passkeyAbort(c, http.StatusBadGateway, "auth_unavailable")
		return
	case !enabled:
		passkeyAbort(c, http.StatusForbidden, "account_disabled")
		return
	}
	email, err := h.cfg.Passkey.Store.EmailForUser(ctx, uid)
	switch {
	case errors.Is(err, passkey.ErrNotFound):
		passkeyAbort(c, http.StatusUnauthorized, "invalid_credentials")
		return
	case err != nil:
		h.cfg.Logger.Error("mobile passkey: resolve email", "err", err, "user_id", uid)
		passkeyAbort(c, http.StatusBadGateway, "auth_unavailable")
		return
	}
	h.finish(c, uid, email, autologin.ProviderPasskey, cred.ID)
}

// signedIn reads the access token bearer auth has already accepted.
func (h *Handler) signedIn(c *gin.Context) *session.Session {
	token, _ := auth.BearerToken(c)
	s, err := h.cfg.Codec.Open(token, KindAccess)
	if err != nil {
		passkeyAbort(c, http.StatusUnauthorized, "unauthorized")
		return nil
	}
	return s
}

// passkeyEligibility tells the app whether to offer a passkey at all, so a
// demo account never sees an offer that can only be refused.
func (h *Handler) passkeyEligibility(c *gin.Context) {
	s := h.signedIn(c)
	if s == nil {
		return
	}
	demo := h.cfg.Passkey.IsDemo != nil && h.cfg.Passkey.IsDemo(s.Email)
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"eligible": !demo}})
}

func (h *Handler) passkeyRegisterBegin(c *gin.Context) {
	s := h.signedIn(c)
	if s == nil {
		return
	}
	origin, ok := h.nativeOrigin(c)
	if !ok {
		return
	}
	if h.cfg.Passkey.IsDemo != nil && h.cfg.Passkey.IsDemo(s.Email) {
		passkeyAbort(c, http.StatusForbidden, "not_allowed")
		return
	}
	ctx := c.Request.Context()
	recent, err := passkey.SignedInRecently(ctx, h.cfg.Registry, s.SessionID, s.UID, time.Now())
	switch {
	case err != nil:
		h.cfg.Logger.Error("mobile passkey: session sign-in time", "err", err, "user_id", s.UID)
		passkeyAbort(c, http.StatusInternalServerError, "internal_error")
		return
	case !recent:
		passkeyAbort(c, http.StatusForbidden, "reauthentication_required")
		return
	}
	existing, err := h.cfg.Passkey.Store.ListForUser(ctx, s.UID)
	if !h.ceremonyOK(c, err, "list") {
		return
	}
	if len(existing) >= passkey.MaxPerUser {
		passkeyAbort(c, http.StatusConflict, "limit_reached")
		return
	}
	id, opts, err := h.cfg.Passkey.Ceremonies.BeginRegister(ctx, origin, passkey.User{ID: s.UID, Email: s.Email}, existing)
	if !h.ceremonyOK(c, err, "begin register") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"challenge_id": id, "options": opts}})
}

// passkeyRegisterFinish needs no second recent-sign-in check: its challenge
// exists only because begin passed one, and expires within minutes.
func (h *Handler) passkeyRegisterFinish(c *gin.Context) {
	s := h.signedIn(c)
	if s == nil {
		return
	}
	var req passkeyFinishRequest
	_ = c.ShouldBindJSON(&req)
	if req.ChallengeID == "" || len(req.Credential) == 0 {
		passkeyAbort(c, http.StatusBadRequest, "invalid_request")
		return
	}
	// No name is fine: the ceremony names the passkey after its provider.
	name, ok := passkey.ValidName(req.Name)
	if !ok && name != "" {
		passkeyAbort(c, http.StatusBadRequest, "invalid_name")
		return
	}
	cred, err := h.cfg.Passkey.Ceremonies.FinishRegister(c.Request.Context(), req.ChallengeID, s.UID, req.Credential, name)
	if !h.ceremonyOK(c, err, "finish register") {
		return
	}
	passkey.Announce{Notifier: h.cfg.Passkey.Notifier, Audit: h.cfg.Passkey.Audit, Logger: h.cfg.Logger}.
		Added(c, passkey.Actor{UserID: s.UID, Email: s.Email, TenantID: s.TenantID}, cred, time.Now())
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"id": cred.ID, "name": cred.Name}})
}

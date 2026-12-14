package passkey

// Web routes for passkey sign-in and management, on the /auth group. Every
// route requires the X-Internal-Auth secret: the admin server calls them and
// forwards the admin page's origin.
//
//	POST   /passkey/login/begin      {origin}                          -> {challenge_id, options}
//	POST   /passkey/login/finish     {challenge_id, credential, device} -> the /auth/login body + cookies
//	GET    /passkeys                                                    -> {eligible, passkeys}
//	POST   /passkeys/register/begin  {origin}                          -> {challenge_id, options}
//	POST   /passkeys/register/finish {challenge_id, credential, name?} -> {id, name}
//	PATCH  /passkeys/:id             {name}                            -> 204
//	DELETE /passkeys/:id                                               -> 204

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/session/internalauth"
	"github.com/mark8ly/marketplace-api/internal/auth/signin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/geoip"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
	"github.com/mark8ly/marketplace-api/internal/platform/notification"
)

// RecentSignIn is how fresh the session's sign-in must be to add a passkey.
const RecentSignIn = 15 * time.Minute

const maxNameLen = 60

// ValidName trims plain spaces from s and reports whether it is 1 to 60 printable runes. Names
// reach the "passkey added" email and the audit log, so control and format
// characters (a forged line, a bidi override) are refused; plain space is the
// only whitespace allowed.
func ValidName(s string) (string, bool) {
	// Only spaces: TrimSpace would quietly drop a leading newline and accept the rest.
	s = strings.Trim(s, " ")
	if s == "" || utf8.RuneCountInString(s) > maxNameLen {
		return s, false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return s, false
		}
	}
	return s, true
}

// CeremonyRunner is *Ceremonies.
type CeremonyRunner interface {
	BeginLogin(ctx context.Context, origin string) (string, json.RawMessage, error)
	FinishLogin(ctx context.Context, challengeID string, credential json.RawMessage) (Credential, error)
	BeginRegister(ctx context.Context, origin string, u User, existing []Credential) (string, json.RawMessage, error)
	FinishRegister(ctx context.Context, challengeID, userID string, credential json.RawMessage, name string) (Credential, error)
}

// CredentialStore is the part of *Store the handler uses.
type CredentialStore interface {
	ListForUser(ctx context.Context, userID string) ([]Credential, error)
	Rename(ctx context.Context, userID, id, name string) error
	Remove(ctx context.Context, userID, id string) error
	EmailForUser(ctx context.Context, userID string) (string, error)
}

// SessionRegistry is the part of *usersessions.Repository the handler uses.
type SessionRegistry interface {
	SessionCreator
	RevokeByPasskey(ctx context.Context, userID, passkeyID string) (int64, error)
}

// AccountChecker says whether a seller's account is enabled (*identity.Cognito).
type AccountChecker interface {
	AccountEnabled(ctx context.Context, userID string) (bool, error)
}

// Notifier sends the "passkey added" email (*notify.Client).
type Notifier interface {
	NotifyPasskeyAdded(ctx context.Context, to string, v notification.PasskeyAddedVars) error
}

// Auditor is *audit.Client.
type Auditor interface{ EmitAsync(audit.Event) }

// HandlerConfig holds the handler's dependencies.
type HandlerConfig struct {
	// RPID is WEBAUTHN_RP_ID; empty turns every passkey route off (404).
	RPID           string
	InternalSecret string
	Sessions       *session.Manager
	Ceremonies     CeremonyRunner
	Store          CredentialStore
	Registry       SessionRegistry
	Sellers        AccountChecker
	Tenants        signin.TenantLister
	Complete       signin.Completer
	// IsDemo reports a DEMO_LOGIN_EMAILS account; those cannot add passkeys.
	IsDemo   func(email string) bool
	Notifier Notifier
	Audit    Auditor
	Logger   *slog.Logger
	Now      func() time.Time
}

// Handler serves the passkey routes.
type Handler struct{ cfg HandlerConfig }

// NewHandler builds the handler.
func NewHandler(cfg HandlerConfig) *Handler {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.IsDemo == nil {
		cfg.IsDemo = func(string) bool { return false }
	}
	return &Handler{cfg: cfg}
}

// Register mounts the routes on the /auth group; nothing when passkeys are off.
func (h *Handler) Register(r *gin.RouterGroup) {
	if h.cfg.RPID == "" {
		return
	}
	g := r.Group("", h.requireInternal)
	// No per-IP limit: the admin server calls these, so every seller would share its one address (the mobile routes, called by phones, keep theirs).
	g.POST("/passkey/login/begin", h.loginBegin)
	g.POST("/passkey/login/finish", h.loginFinish)
	g.GET("/passkeys", h.list)
	g.POST("/passkeys/register/begin", h.registerBegin)
	g.POST("/passkeys/register/finish", h.registerFinish)
	g.PATCH("/passkeys/:id", h.rename)
	g.DELETE("/passkeys/:id", h.remove)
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

func fail(c *gin.Context, status int, code string) { c.JSON(status, gin.H{"error": code}) }

type originRequest struct {
	Origin string `json:"origin"`
}

// webOrigin reads {origin} and refuses anything but an admin page: the
// native apps' origins are for the mobile routes only.
func (h *Handler) webOrigin(c *gin.Context) (string, bool) {
	var req originRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Origin == "" {
		fail(c, http.StatusBadRequest, "invalid_request")
		return "", false
	}
	if !AllowedWebOrigin(h.cfg.RPID, req.Origin) {
		fail(c, http.StatusBadRequest, "origin_not_allowed")
		return "", false
	}
	return req.Origin, true
}

func (h *Handler) loginBegin(c *gin.Context) {
	origin, ok := h.webOrigin(c)
	if !ok {
		return
	}
	id, opts, err := h.cfg.Ceremonies.BeginLogin(c.Request.Context(), origin)
	if !h.ok(c, err, "begin login") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"challenge_id": id, "options": opts}})
}

type loginFinishRequest struct {
	ChallengeID string          `json:"challenge_id"`
	Credential  json.RawMessage `json:"credential"`
	Device      string          `json:"device"`
}

// loginFinish verifies the assertion, then finishes as the Google path does:
// account enabled, email and tenant resolved, then the shared gauntlet.
func (h *Handler) loginFinish(c *gin.Context) {
	var req loginFinishRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ChallengeID == "" || len(req.Credential) == 0 {
		fail(c, http.StatusBadRequest, "invalid_request")
		return
	}
	ctx := c.Request.Context()
	cred, err := h.cfg.Ceremonies.FinishLogin(ctx, req.ChallengeID, req.Credential)
	switch {
	// One body for every refusal, so it says nothing about which credentials exist.
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrVerificationFailed), errors.Is(err, ErrSignCountRegressed):
		fail(c, http.StatusUnauthorized, "invalid_credentials")
		return
	case !h.ok(c, err, "finish login"):
		return
	}
	userID := cred.UserID
	enabled, err := h.cfg.Sellers.AccountEnabled(ctx, userID)
	switch {
	case errors.Is(err, idperr.ErrUserNotFound):
		fail(c, http.StatusUnauthorized, "invalid_credentials")
		return
	case err != nil:
		h.cfg.Logger.Error("passkey: seller account status", "err", err, "user_id", userID)
		fail(c, http.StatusServiceUnavailable, "unavailable")
		return
	case !enabled:
		fail(c, http.StatusForbidden, "account_disabled")
		return
	}
	email, err := h.cfg.Store.EmailForUser(ctx, userID)
	switch {
	case errors.Is(err, ErrNotFound):
		fail(c, http.StatusUnauthorized, "invalid_credentials")
		return
	case err != nil:
		h.cfg.Logger.Error("passkey: resolve email", "err", err, "user_id", userID)
		fail(c, http.StatusServiceUnavailable, "unavailable")
		return
	}
	var tenantID string
	if h.cfg.Tenants != nil {
		// shortcut: the first tenant, as /auth/login does without
		// workspace_tenant; the admin's tenant picker handles the rest.
		tenants, err := h.cfg.Tenants.ListMemberTenants(ctx, userID)
		if err != nil {
			h.cfg.Logger.Error("passkey: list member tenants", "err", err, "user_id", userID)
			fail(c, http.StatusInternalServerError, "internal_error")
			return
		}
		if len(tenants) > 0 {
			tenantID = tenants[0]
		}
	}
	if tenantID == "" {
		fail(c, http.StatusForbidden, "forbidden")
		return
	}
	ua := c.Request.UserAgent()
	device, ok := ValidName(req.Device)
	if !ok {
		device = signin.DeviceFromUA(ua)
	}
	res, err := h.cfg.Complete.CompleteForProvider(ctx, c.Writer, autologin.LoginContext{
		UID:       userID,
		Email:     email,
		TenantID:  tenantID,
		UserAgent: ua,
		IPAddress: c.ClientIP(),
		Device:    device,
		Country:   geoip.CountryFromHeaders(c.Request.Header),
		Provider:  autologin.ProviderPasskey,
		PasskeyID: cred.ID,
	})
	switch {
	case errors.Is(err, autologin.ErrNotMember):
		fail(c, http.StatusForbidden, "forbidden")
		return
	case errors.Is(err, autologin.ErrSessionRecordFail):
		h.cfg.Logger.Error("passkey: session not recorded", "err", err, "user_id", userID)
		fail(c, http.StatusServiceUnavailable, "unavailable")
		return
	case err != nil:
		h.cfg.Logger.Error("passkey: post-identity gauntlet failed", "err", err, "user_id", userID)
		fail(c, http.StatusInternalServerError, "internal_error")
		return
	}
	// The /auth/login success body.
	data := gin.H{"uid": res.UID, "email": res.Email, "tenant_id": res.TenantID}
	if res.MFARequired || res.EmailOTPRequired {
		data["mfa_required"] = res.MFARequired
		data["email_otp_required"] = res.EmailOTPRequired
	}
	c.JSON(http.StatusOK, gin.H{"data": data})
}

// ok maps a ceremony error to its response; true when err is nil.
func (h *Handler) ok(c *gin.Context, err error, op string) bool {
	if err == nil {
		return true
	}
	status, code := CeremonyError(err)
	if status == http.StatusInternalServerError {
		h.cfg.Logger.Error("passkey: "+op, "err", err)
	}
	fail(c, status, code)
	return false
}

// CeremonyError is the status and error code for a non-nil ceremony or
// store error, never the library's text; anything unmapped is 500 internal_error.
func CeremonyError(err error) (int, string) {
	switch {
	case errors.Is(err, ErrOriginNotAllowed):
		return http.StatusBadRequest, "origin_not_allowed"
	case errors.Is(err, ErrNotFound):
		return http.StatusBadRequest, "challenge_expired"
	case errors.Is(err, ErrVerificationFailed):
		return http.StatusBadRequest, "verification_failed"
	case errors.Is(err, ErrAlreadyRegistered):
		return http.StatusConflict, "already_registered"
	case errors.Is(err, ErrLimitReached):
		return http.StatusConflict, "limit_reached"
	}
	return http.StatusInternalServerError, "internal_error"
}

// session reads the cookie session, answering 401 when there is none.
func (h *Handler) session(c *gin.Context) *session.Session {
	s, err := h.cfg.Sessions.Read(c.Request)
	if err != nil || s == nil || s.UID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "no_session"})
		return nil
	}
	return s
}

type passkeyRow struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func (h *Handler) list(c *gin.Context) {
	s := h.session(c)
	if s == nil {
		return
	}
	creds, err := h.cfg.Store.ListForUser(c.Request.Context(), s.UID)
	if !h.ok(c, err, "list") {
		return
	}
	rows := make([]passkeyRow, len(creds))
	for i, cr := range creds {
		rows[i] = passkeyRow{ID: cr.ID, Name: cr.Name, CreatedAt: cr.CreatedAt, LastUsedAt: cr.LastUsedAt}
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"eligible": !h.cfg.IsDemo(s.Email), "passkeys": rows}})
}

func (h *Handler) registerBegin(c *gin.Context) {
	s := h.session(c)
	if s == nil {
		return
	}
	origin, ok := h.webOrigin(c)
	if !ok {
		return
	}
	if h.cfg.IsDemo(s.Email) {
		fail(c, http.StatusForbidden, "not_allowed")
		return
	}
	ctx := c.Request.Context()
	if !h.recentSignIn(c, s) {
		return
	}
	existing, err := h.cfg.Store.ListForUser(ctx, s.UID)
	if !h.ok(c, err, "list") {
		return
	}
	if len(existing) >= MaxPerUser {
		fail(c, http.StatusConflict, "limit_reached")
		return
	}
	id, opts, err := h.cfg.Ceremonies.BeginRegister(ctx, origin, User{ID: s.UID, Email: s.Email}, existing)
	if !h.ok(c, err, "begin register") {
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"challenge_id": id, "options": opts}})
}

// recentSignIn answers 403 reauthentication_required unless the cookie names
// a live registry session created within RecentSignIn.
func (h *Handler) recentSignIn(c *gin.Context, s *session.Session) bool {
	ok, err := SignedInRecently(c.Request.Context(), h.cfg.Registry, s.SessionID, s.UID, h.cfg.Now())
	switch {
	case err != nil:
		h.cfg.Logger.Error("passkey: session sign-in time", "err", err, "user_id", s.UID)
		fail(c, http.StatusInternalServerError, "internal_error")
	case !ok:
		fail(c, http.StatusForbidden, "reauthentication_required")
	}
	return err == nil && ok
}

// SessionCreator is the part of *usersessions.Repository SignedInRecently reads.
type SessionCreator interface {
	CreatedAt(ctx context.Context, id, userID string) (time.Time, error)
}

// SignedInRecently reports whether registry session sessionID of userID was
// created within RecentSignIn of now. No session id, or a missing or revoked
// row, is false with no error.
func SignedInRecently(ctx context.Context, reg SessionCreator, sessionID, userID string, now time.Time) (bool, error) {
	if sessionID == "" {
		return false, nil
	}
	at, err := reg.CreatedAt(ctx, sessionID, userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, err
	}
	return now.Sub(at) <= RecentSignIn, nil
}

type registerFinishRequest struct {
	ChallengeID string          `json:"challenge_id"`
	Credential  json.RawMessage `json:"credential"`
	Name        string          `json:"name"`
}

func (h *Handler) registerFinish(c *gin.Context) {
	s := h.session(c)
	if s == nil {
		return
	}
	var req registerFinishRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ChallengeID == "" || len(req.Credential) == 0 {
		fail(c, http.StatusBadRequest, "invalid_request")
		return
	}
	// No name is fine: the ceremony names the passkey after its provider.
	name, ok := ValidName(req.Name)
	if !ok && name != "" {
		fail(c, http.StatusBadRequest, "invalid_name")
		return
	}
	cred, err := h.cfg.Ceremonies.FinishRegister(c.Request.Context(), req.ChallengeID, s.UID, req.Credential, name)
	if !h.ok(c, err, "finish register") {
		return
	}
	Announce{Notifier: h.cfg.Notifier, Audit: h.cfg.Audit, Logger: h.cfg.Logger}.
		Added(c, actorOf(s), cred, h.cfg.Now())
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"id": cred.ID, "name": cred.Name}})
}

type renameRequest struct {
	Name string `json:"name"`
}

func (h *Handler) rename(c *gin.Context) {
	s := h.session(c)
	if s == nil {
		return
	}
	id, ok := h.passkeyID(c)
	if !ok {
		return
	}
	var req renameRequest
	_ = c.ShouldBindJSON(&req)
	name, ok := ValidName(req.Name)
	if !ok {
		fail(c, http.StatusBadRequest, "invalid_name")
		return
	}
	if !h.found(c, h.cfg.Store.Rename(c.Request.Context(), s.UID, id, name), "rename") {
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) remove(c *gin.Context) {
	s := h.session(c)
	if s == nil {
		return
	}
	id, ok := h.passkeyID(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	// Revoke first: once the passkey row is gone its sessions can no longer be found by it.
	n, err := h.cfg.Registry.RevokeByPasskey(ctx, s.UID, id)
	if err != nil {
		h.cfg.Logger.Error("passkey: revoke sessions", "err", err, "user_id", s.UID)
		fail(c, http.StatusInternalServerError, "internal_error")
		return
	}
	if !h.found(c, h.cfg.Store.Remove(ctx, s.UID, id), "remove") {
		return
	}
	emit(c, h.cfg.Audit, actorOf(s), "user.passkey_removed", id, map[string]any{"sessions_revoked": n})
	c.Status(http.StatusNoContent)
}

// passkeyID reads :id; anything but a UUID is someone else's (404).
func (h *Handler) passkeyID(c *gin.Context) (string, bool) {
	id := c.Param("id")
	if _, err := uuid.Parse(id); err != nil {
		fail(c, http.StatusNotFound, "not_found")
		return "", false
	}
	return id, true
}

// found maps a store write: ErrNotFound (missing or another user's) is 404.
func (h *Handler) found(c *gin.Context, err error, op string) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, ErrNotFound):
		fail(c, http.StatusNotFound, "not_found")
	default:
		h.cfg.Logger.Error("passkey: "+op, "err", err)
		fail(c, http.StatusInternalServerError, "internal_error")
	}
	return false
}

// Actor is the signed-in user a passkey event is about.
type Actor struct{ UserID, Email, TenantID, StoreID string }

func actorOf(s *session.Session) Actor {
	return Actor{UserID: s.UID, Email: s.Email, TenantID: s.TenantID, StoreID: s.StoreID}
}

// Announce records a newly added passkey for the web and the app alike.
type Announce struct {
	Notifier Notifier
	Audit    Auditor
	Logger   *slog.Logger
}

// Added emits user.passkey_added and sends the "passkey added" email to the
// actor. A failed send is logged, never returned: the passkey is stored.
func (a Announce) Added(c *gin.Context, who Actor, cred Credential, now time.Time) {
	emit(c, a.Audit, who, "user.passkey_added", cred.ID, nil)
	if err := a.Notifier.NotifyPasskeyAdded(c.Request.Context(), who.Email, notification.PasskeyAddedVars{
		Device: cred.Name,
		At:     now.UTC().Format("2 Jan 2006 at 15:04 MST"),
	}); err != nil {
		// No address in the log.
		a.Logger.Warn("passkey: added email not sent", "err", err, "user_id", who.UserID)
	}
}

func emit(c *gin.Context, au Auditor, who Actor, action, id string, meta map[string]any) {
	if au == nil {
		return
	}
	au.EmitAsync(audit.Event{
		TenantID:     who.TenantID,
		StoreID:      who.StoreID,
		Action:       action,
		ResourceType: "passkey",
		ResourceID:   id,
		ActorType:    "user",
		ActorUserID:  who.UserID,
		ActorEmail:   who.Email,
		IPAddress:    c.ClientIP(),
		UserAgent:    c.Request.UserAgent(),
		Metadata:     meta,
	})
}

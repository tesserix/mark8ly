package session

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usermfa"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/usersessions"
)

// FGAChecker is the subset of the authz.Client interface that the
// session handler needs for Phase P's switch-tenant endpoint. Kept
// narrow so we can fake it in tests without pulling in the whole
// OpenFGA SDK.
type FGAChecker interface {
	CheckMembership(ctx context.Context, userID, tenantID string) (bool, error)
}

// MFAVerifier is the narrow interface /auth/mfa-challenge needs from
// the usermfa service. Accepts a TOTP code and returns nil on match.
type MFAVerifier interface {
	Verify(ctx context.Context, userID, code string) error
}

// SessionRegistry is the user_sessions table. *usersessions.Repository.
type SessionRegistry interface {
	Create(ctx context.Context, p usersessions.CreateParams) (string, error)
	IsActive(ctx context.Context, id, userID string) (bool, error)
	ListForUser(ctx context.Context, userID string) ([]usersessions.Session, error)
	Revoke(ctx context.Context, id, userID string) error
	RevokeAllForUser(ctx context.Context, userID string) error
}

// Handler is the HTTP layer for session introspection and logout. Lives
// in the same package as Manager because these routes are the only two
// callers of Read/Clear outside the autologin mint path.
type Handler struct {
	mgr      *Manager
	fga      FGAChecker // nil makes switch-tenant answer 503
	registry SessionRegistry
	mfa      MFAVerifier
	audit    *audit.Client // optional — emits user.signed_out / user.mfa_completed
	logger   *slog.Logger

	// Sign-in-method lookup behind /auth/me/providers. Provider-agnostic
	// by design: the handler never learns which identity provider answers.
	providers LinkedProvidersResolver
}

// NewHandler constructs a Handler over the given Manager.
//
// fga may be nil only where switch-tenant is unused: without it the
// endpoint fails closed with 503 rather than allowing any target id.
// registry and logger are optional — when nil, the active-sessions UI
// simply shows no sessions.
func NewHandler(mgr *Manager, fga FGAChecker) *Handler {
	return &Handler{mgr: mgr, fga: fga}
}

// WithRegistry wires the user_sessions registry + logger. Nil-safe:
// the list/revoke endpoints return empty / no-op when registry is nil.
func (h *Handler) WithRegistry(r SessionRegistry, logger *slog.Logger) *Handler {
	h.registry = r
	h.logger = logger
	return h
}

// WithMFA wires the TOTP verifier. When nil, /auth/mfa-challenge
// returns 501 — safe default for deployments that skip MFA setup.
func (h *Handler) WithMFA(v MFAVerifier) *Handler {
	h.mfa = v
	return h
}

// WithAudit attaches the cross-service audit client. Nil-safe — when
// unset, login/logout events are not posted to marketplace-api.
func (h *Handler) WithAudit(c *audit.Client) *Handler {
	h.audit = c
	return h
}

// WithLinkedProviders wires the sign-in-method lookup behind
// GET /auth/me/providers, the merchant admin's security page.
//
// Optional, and unset means that endpoint answers 503 rather than an
// empty list — for the reason InternalUsersHandler.WithLinkedProviders
// spells out: an empty "Linked sign-in methods" list reads to the
// merchant as "my Google link was removed", so a deployment that cannot
// answer must say so instead of answering wrongly.
func (h *Handler) WithLinkedProviders(r LinkedProvidersResolver) *Handler {
	h.providers = r
	return h
}

// Register mounts the session routes onto the given gin.RouterGroup.
//
//	GET  /auth/session          — returns { user_id, email, tenant_id }
//	POST /auth/logout           — clears the session cookie
//	POST /auth/switch-tenant    — re-mints the cookie with a new tenant_id
//	GET  /api/v1/sessions       — list active sessions for the current user
//	DELETE /api/v1/sessions/:id — revoke a single session row
//
// The cookie IS the session for auth purposes; the list/revoke endpoints
// read/write the side-registry used by the admin "Active sessions" UI.
func (h *Handler) Register(r *gin.RouterGroup) {
	r.GET("/session", h.getSession)
	r.POST("/logout", h.logout)
	r.POST("/switch-tenant", h.switchTenant)
	r.POST("/switch-store", h.switchStore)
	r.POST("/mfa-challenge", h.mfaChallenge)
	r.GET("/me/providers", h.getMyProviders) // Phase 3: linked auth providers
}

// RegisterAPI mounts the /api/v1 subset of session routes. Kept separate
// from Register so main.go can pick the mount path per route group.
func (h *Handler) RegisterAPI(r *gin.RouterGroup) {
	r.GET("/sessions", h.listSessions)
	r.DELETE("/sessions/:id", h.revokeSession)
}

// sessionResponse is the JSON shape handed back to authenticated
// callers. Mirrors the public subset of Session — no internal-only
// fields (issued_at, expires_at) bleed through.
type sessionResponse struct {
	UserID   string `json:"user_id"`
	Email    string `json:"email"`
	TenantID string `json:"tenant_id"`
	StoreID  string `json:"store_id,omitempty"`
	// SessionID lets the admin carry the registry row across the
	// custom-domain handoff, so that cookie stays revocable too.
	SessionID string `json:"session_id,omitempty"`
}

// getSession reads the session cookie and returns its payload. The
// canonical "am I logged in?" probe used by downstream apps (admin,
// storefront) before rendering any authenticated surface.
func (h *Handler) getSession(c *gin.Context) {
	s, err := h.mgr.Read(c.Request)
	if err != nil {
		// Tampered or expired cookies are both "please log in again."
		if errors.Is(err, ErrInvalidSession) || errors.Is(err, ErrExpiredSession) {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error":   "invalid_session",
				"message": "session cookie is invalid or expired",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "failed to read session",
		})
		return
	}
	if s != nil && s.SessionID != "" && h.registry != nil {
		// Cookies minted before they carried a SessionID skip this and
		// are accepted as before, so a deploy does not sign everyone out.
		active, err := h.registry.IsActive(c.Request.Context(), s.SessionID, s.UID)
		switch {
		case err != nil:
			// Fail open: sign-in availability must not hinge on this lookup.
			if h.logger != nil {
				h.logger.Error("session: registry check failed", "err", err)
			}
		case !active:
			// Revoked from the session list (or by removing a passkey).
			// A custom admin host's cookie was minted on that host.
			if host := requestHost(c); IsAdminCustomHost(host) {
				h.mgr.ClearWithDomain(c.Writer, host)
			} else {
				h.mgr.Clear(c.Writer)
			}
			s = nil
		}
	}
	if s == nil {
		// No cookie on the request at all. Distinct from an invalid one
		// so the client can tell "never logged in" from "session died."
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "no_session",
			"message": "no session cookie on request",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": sessionResponse{
			UserID:    s.UID,
			Email:     s.Email,
			TenantID:  s.TenantID,
			StoreID:   s.StoreID,
			SessionID: s.SessionID,
		},
	})
}

// requestHost is the host the browser addressed, port stripped. Only used
// to pick a cookie Domain to clear, so a spoofed value can do no harm.
func requestHost(c *gin.Context) string {
	host := c.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(host)
}

// mfaChallengeRequest is the body shape for POST /auth/mfa-challenge.
type mfaChallengeRequest struct {
	Code string `json:"code" binding:"required"`
}

// mfaChallenge completes a two-factor login. The client reaches this
// endpoint after /auth/auto-login has replied with mfa_required=true
// and set the m8_mfa_pending cookie. We read that pending state, run
// the TOTP verify, and on success mint the real session cookie while
// clearing the pending one.
func (h *Handler) mfaChallenge(c *gin.Context) {
	if h.mfa == nil {
		c.JSON(http.StatusNotImplemented, gin.H{
			"error":   "not_implemented",
			"message": "MFA is not configured on this deployment",
		})
		return
	}

	pending, err := h.mgr.ReadPending(c.Request)
	switch {
	case errors.Is(err, ErrExpiredSession):
		h.mgr.ClearPending(c.Writer)
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "pending_expired",
			"message": "your sign-in took too long — please start again",
		})
		return
	case errors.Is(err, ErrInvalidSession):
		h.mgr.ClearPending(c.Writer)
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "invalid_pending",
			"message": "sign-in state is invalid — please start again",
		})
		return
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "failed to read pending sign-in",
		})
		return
	}
	if pending == nil || pending.Kind != PendingKindTOTP {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "no_pending",
			"message": "no sign-in is in progress",
		})
		return
	}

	var req mfaChallengeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_body",
			"message": "code is required",
		})
		return
	}

	if err := h.mfa.Verify(c.Request.Context(), pending.UID, req.Code); err != nil {
		if errors.Is(err, usermfa.ErrLocked) {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error":   "too_many_attempts",
				"message": "too many wrong codes — wait 15 minutes and sign in again",
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_code",
			"message": "that code is not valid — please try again",
		})
		return
	}

	// Best-effort, before the cookie so the cookie can carry the row id
	// and be revoked from the session list. A failed write still signs
	// the user in, just with a cookie that names no row.
	var sid string
	if h.registry != nil {
		id, err := h.registry.Create(c.Request.Context(), usersessions.CreateParams{
			UserID:    pending.UID,
			TenantID:  pending.TenantID,
			Device:    "Browser",
			IPAddress: c.ClientIP(),
			UserAgent: c.Request.UserAgent(),
		})
		if err != nil && h.logger != nil {
			h.logger.Warn("mfa-challenge: session registry write failed", "err", err, "user_id", pending.UID)
		}
		sid = id
	}

	if err := h.mgr.Mint(c.Writer, Session{
		UID:       pending.UID,
		Email:     pending.Email,
		TenantID:  pending.TenantID,
		SessionID: sid,
	}); err != nil {
		if h.logger != nil {
			h.logger.Error("mfa-challenge: mint", "err", err, "user_id", pending.UID)
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "session_mint_failed",
			"message": "failed to complete sign-in",
		})
		return
	}
	h.mgr.ClearPending(c.Writer)

	h.audit.EmitAsync(audit.Event{
		TenantID:     pending.TenantID,
		Action:       "user.signed_in",
		ResourceType: "user",
		ResourceID:   pending.UID,
		ActorType:    "user",
		ActorUserID:  pending.UID,
		ActorEmail:   pending.Email,
		IPAddress:    c.ClientIP(),
		UserAgent:    c.Request.UserAgent(),
		Metadata:     map[string]any{"method": "mfa_challenge"},
	})

	c.JSON(http.StatusOK, gin.H{
		"data": sessionResponse{
			UserID:   pending.UID,
			Email:    pending.Email,
			TenantID: pending.TenantID,
		},
	})
}

// logout clears the session cookie and revokes every active registry
// row for the user. Always returns 200 — logging out when you're
// already logged out is not an error.
func (h *Handler) logout(c *gin.Context) {
	// Read the session BEFORE clearing so the audit row carries the
	// real actor identity (user_id, email, tenant) rather than an
	// anonymous "someone hit /logout" entry.
	var (
		existingUID, existingEmail, existingTenant string
	)
	if existing, err := h.mgr.Read(c.Request); err == nil && existing != nil {
		existingUID = existing.UID
		existingEmail = existing.Email
		existingTenant = existing.TenantID

		// Best-effort registry revoke uses the same read.
		if h.registry != nil {
			if err := h.registry.RevokeAllForUser(c.Request.Context(), existing.UID); err != nil && h.logger != nil {
				h.logger.Warn("usersessions: revoke-all on logout failed", "err", err, "user_id", existing.UID)
			}
		}
	}
	h.mgr.Clear(c.Writer)

	if existingTenant != "" {
		h.audit.EmitAsync(audit.Event{
			TenantID:     existingTenant,
			Action:       "user.signed_out",
			ResourceType: "user",
			ResourceID:   existingUID,
			ActorType:    "user",
			ActorUserID:  existingUID,
			ActorEmail:   existingEmail,
			IPAddress:    c.ClientIP(),
			UserAgent:    c.Request.UserAgent(),
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": gin.H{"logged_out": true}})
}

// sessionRow is the wire shape for a single session in the list response.
// Field names match AccountSession in apps/admin/lib/api/settings-tier2-api.ts.
type sessionRow struct {
	ID         string `json:"id"`
	Device     string `json:"device"`
	IPAddress  string `json:"ip_address"`
	LastActive string `json:"last_active"`
	Current    bool   `json:"current"`
}

// listSessions handles GET /api/v1/sessions — returns every non-revoked
// session row for the requesting user. User is identified by the
// X-User-Id header forwarded by marketplace-api (which itself extracts
// it from the session cookie).
func (h *Handler) listSessions(c *gin.Context) {
	userID := c.GetHeader("X-User-Id")
	if userID == "" {
		// Fall back to the cookie for direct auth-bff calls.
		if s, err := h.mgr.Read(c.Request); err == nil && s != nil {
			userID = s.UID
		}
	}
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "no_session",
			"message": "no user context on request",
		})
		return
	}
	if h.registry == nil {
		c.JSON(http.StatusOK, gin.H{"data": []sessionRow{}})
		return
	}

	rows, err := h.registry.ListForUser(c.Request.Context(), userID)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("usersessions: list failed", "err", err, "user_id", userID)
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "failed to list sessions",
		})
		return
	}

	out := make([]sessionRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, sessionRow{
			ID:         r.ID,
			Device:     r.Device,
			IPAddress:  r.IPAddress,
			LastActive: r.LastActiveAt.UTC().Format(time.RFC3339),
			// "Current" marker deferred: needs session_id inside the
			// JWT cookie payload to correlate registry row → request.
			Current: false,
		})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

// revokeSession handles DELETE /api/v1/sessions/:id — marks one row
// revoked. User scoping is enforced inside the repository.
func (h *Handler) revokeSession(c *gin.Context) {
	userID := c.GetHeader("X-User-Id")
	if userID == "" {
		if s, err := h.mgr.Read(c.Request); err == nil && s != nil {
			userID = s.UID
		}
	}
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "no_session",
			"message": "no user context on request",
		})
		return
	}
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_id",
			"message": "session id is required",
		})
		return
	}
	if h.registry == nil {
		c.Status(http.StatusNoContent)
		return
	}
	err := h.registry.Revoke(c.Request.Context(), id, userID)
	switch {
	case err == nil:
		c.Status(http.StatusNoContent)
	case errors.Is(err, usersessions.ErrNotOwned):
		c.JSON(http.StatusForbidden, gin.H{
			"error":   "forbidden",
			"message": "session does not belong to the current user",
		})
	default:
		if h.logger != nil {
			h.logger.Error("usersessions: revoke failed", "err", err, "user_id", userID, "session_id", id)
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "internal_error",
			"message": "failed to revoke session",
		})
	}
}

// switchTenantRequest is the body shape for POST /auth/switch-tenant.
type switchTenantRequest struct {
	TenantID string `json:"tenant_id"`
}

// switchTenant re-mints the session cookie against a different tenant.
//
// Phase P: the admin app calls this from the tenant switcher dropdown
// and from the accept-invite flow to move the user onto a newly
// joined tenant. The flow is:
//
//  1. Read and validate the existing session cookie.
//  2. Verify the user has an FGA `member` relation on the target tenant.
//     (Fails closed: no cookie → 401; not a member → 403.)
//  3. Mint a new session with the same uid/email but the new tenant_id,
//     preserving the original ExpiresAt so switching doesn't silently
//     extend the user's session window.
//
// The cookie is re-set in-place via Mint, which Set-Cookies the browser.
func (h *Handler) switchTenant(c *gin.Context) {
	existing, err := h.mgr.Read(c.Request)
	if err != nil || existing == nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "invalid_session",
			"message": "no active session",
		})
		return
	}

	var req switchTenantRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.TenantID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_body",
			"message": "tenant_id is required",
		})
		return
	}

	// Authorize the switch against OpenFGA. The `member` relation is
	// the derived union over all four roles, so any non-empty role on
	// the target tenant passes.
	if h.fga == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":   "authz_unavailable",
			"message": "authorization is unavailable",
		})
		return
	}
	allowed, err := h.fga.CheckMembership(c.Request.Context(), existing.UID, req.TenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "authz_check_failed",
			"message": "authorization check failed",
		})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{
			"error":   "forbidden",
			"message": "you do not have access to this tenant",
		})
		return
	}

	// Mint the new session. Preserve ExpiresAt so a user bouncing
	// between tenants every minute doesn't get a perpetually
	// refreshed cookie. StoreID is deliberately cleared: store ids
	// are tenant-scoped, so switching tenants resets "current
	// store" and the admin resolves a new default on next render.
	now := time.Now()
	next := Session{
		UID:         existing.UID,
		Email:       existing.Email,
		TenantID:    req.TenantID,
		IssuedAt:    now,
		ExpiresAt:   existing.ExpiresAt,
		AuthContext: existing.AuthContext,
		SessionID:   existing.SessionID,
	}
	if err := h.mgr.Mint(c.Writer, next); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "session_mint_failed",
			"message": "failed to issue new session",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": sessionResponse{
			UserID:   next.UID,
			Email:    next.Email,
			TenantID: next.TenantID,
		},
	})
}

// switchStoreRequest is the body shape for POST /auth/switch-store.
type switchStoreRequest struct {
	StoreID string `json:"store_id"`
}

// switchStore re-mints the session cookie with a different store id
// under the same tenant. Does not run an FGA check: store access is
// derived from tenant membership via the Phase Q DSL
// (`member from parent` on the store type). Any user with a tenant
// role automatically has access to every store under that tenant.
// Phase R will add a real Check against `can_view_store` when
// per-store role grants exist.
func (h *Handler) switchStore(c *gin.Context) {
	existing, err := h.mgr.Read(c.Request)
	if err != nil || existing == nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "invalid_session",
			"message": "no active session",
		})
		return
	}

	var req switchStoreRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.StoreID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_body",
			"message": "store_id is required",
		})
		return
	}

	now := time.Now()
	next := Session{
		UID:         existing.UID,
		Email:       existing.Email,
		TenantID:    existing.TenantID,
		StoreID:     req.StoreID,
		IssuedAt:    now,
		ExpiresAt:   existing.ExpiresAt,
		AuthContext: existing.AuthContext,
		SessionID:   existing.SessionID,
	}
	if err := h.mgr.Mint(c.Writer, next); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "session_mint_failed",
			"message": "failed to issue new session",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": sessionResponse{
			UserID:   next.UID,
			Email:    next.Email,
			TenantID: next.TenantID,
			StoreID:  next.StoreID,
		},
	})
}

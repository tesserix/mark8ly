// Package signin is seller sign-in in marketplace-api: POST /auth/login
// checks the password with the identity provider (Cognito) and runs the
// post-identity gauntlet in autologin. Its subpackages are the port of
// services/auth-bff's sign-in packages.
package signin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/session/internalauth"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/autologin"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/geoip"
	"github.com/mark8ly/marketplace-api/internal/platform/identity"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

// Authenticator checks an email and password and returns the mark8ly user
// id and email. *identity.Cognito is the production one.
type Authenticator interface {
	SignIn(ctx context.Context, email, password string) (userID, mappedEmail string, err error)
}

// Completer runs the post-identity gauntlet. *autologin.Service is the
// production one.
type Completer interface {
	CompleteForProvider(ctx context.Context, w http.ResponseWriter, lc autologin.LoginContext) (*autologin.Result, error)
}

// TenantLister lists the tenants a user belongs to.
type TenantLister interface {
	ListMemberTenants(ctx context.Context, userID string) ([]string, error)
}

// LoginConfig holds LoginHandler's dependencies.
type LoginConfig struct {
	Auth     Authenticator
	Complete Completer
	// Tenants picks the tenant when the request names none. Optional; when
	// nil such a request is refused.
	Tenants TenantLister
	// InternalSecret gates the route: it answers whether a password is
	// right, so only the admin server may call it. Empty fails closed.
	InternalSecret string
	Logger         *slog.Logger
}

// LoginHandler serves POST /auth/login.
type LoginHandler struct{ cfg LoginConfig }

// NewLoginHandler constructs a LoginHandler.
func NewLoginHandler(cfg LoginConfig) *LoginHandler {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &LoginHandler{cfg: cfg}
}

// Register mounts POST /login on the /auth group.
func (h *LoginHandler) Register(r *gin.RouterGroup) {
	r.POST("/login", h.login)
}

type loginRequest struct {
	Email           string `json:"email"`
	Password        string `json:"password"`
	WorkspaceTenant string `json:"workspace_tenant"`
}

// signInErrors maps the identity provider's refusals onto the codes the
// admin login page shows a message for. An unmapped account answers like a
// wrong password: it has no mark8ly user to sign in as.
var signInErrors = []struct {
	err    error
	status int
	code   string
}{
	{idperr.ErrInvalidCredentials, http.StatusUnauthorized, "invalid_credentials"},
	{identity.ErrNotLinked, http.StatusUnauthorized, "invalid_credentials"},
	{idperr.ErrNotConfirmed, http.StatusForbidden, "not_confirmed"},
	{idperr.ErrPasswordResetRequired, http.StatusForbidden, "reset_required"},
	{idperr.ErrTooManyAttempts, http.StatusTooManyRequests, "too_many_attempts"},
}

func (h *LoginHandler) login(c *gin.Context) {
	if h.cfg.InternalSecret == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "not_configured"})
		return
	}
	if !internalauth.Equal(c.GetHeader(internalauth.Header), h.cfg.InternalSecret) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Email) == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	ctx := c.Request.Context()

	userID, email, err := h.cfg.Auth.SignIn(ctx, req.Email, req.Password)
	if err != nil {
		for _, e := range signInErrors {
			if errors.Is(err, e.err) {
				if errors.Is(err, identity.ErrNotLinked) {
					h.cfg.Logger.Warn("signin: password accepted for an account with no auth_identities row")
				}
				c.JSON(e.status, gin.H{"error": e.code})
				return
			}
		}
		h.cfg.Logger.Error("signin: identity provider failed", "err", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "unavailable"})
		return
	}

	tenantID := strings.TrimSpace(req.WorkspaceTenant)
	if tenantID == "" && h.cfg.Tenants != nil {
		// shortcut: the first tenant by id when the caller names none; the
		// admin resolves and passes workspace_tenant for multi-tenant users.
		tenants, err := h.cfg.Tenants.ListMemberTenants(ctx, userID)
		if err != nil {
			h.cfg.Logger.Error("signin: list member tenants", "err", err, "user_id", userID)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
			return
		}
		if len(tenants) > 0 {
			tenantID = tenants[0]
		}
	}
	if tenantID == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	ua := c.Request.UserAgent()
	res, err := h.cfg.Complete.CompleteForProvider(ctx, c.Writer, autologin.LoginContext{
		UID:       userID,
		Email:     email,
		TenantID:  tenantID,
		UserAgent: ua,
		IPAddress: c.ClientIP(),
		Device:    deviceFromUA(ua),
		Country:   geoip.CountryFromHeaders(c.Request.Header),
	})
	switch {
	case errors.Is(err, autologin.ErrNotMember):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	case err != nil:
		h.cfg.Logger.Error("signin: post-identity gauntlet failed", "err", err, "user_id", userID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
		return
	}

	data := gin.H{"uid": res.UID, "email": res.Email, "tenant_id": res.TenantID}
	// A step-up is still owed: only the pending cookie was set.
	if res.MFARequired || res.EmailOTPRequired {
		data["mfa_required"] = res.MFARequired
		data["email_otp_required"] = res.EmailOTPRequired
	}
	c.JSON(http.StatusOK, gin.H{"data": data})
}

// deviceFromUA is the short device label the sessions UI shows, the same
// heuristic auth-bff's login used.
func deviceFromUA(ua string) string {
	ua = strings.ToLower(ua)
	switch {
	case ua == "":
		return "Unknown device"
	case strings.Contains(ua, "iphone"):
		return "iPhone"
	case strings.Contains(ua, "ipad"):
		return "iPad"
	case strings.Contains(ua, "android"):
		return "Android"
	case strings.Contains(ua, "mac os x"), strings.Contains(ua, "macintosh"):
		return "Mac"
	case strings.Contains(ua, "windows"):
		return "Windows"
	case strings.Contains(ua, "linux"):
		return "Linux"
	default:
		return "Browser"
	}
}

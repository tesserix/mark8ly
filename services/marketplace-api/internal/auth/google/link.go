package google

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/platform/identity"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

func (h *Handler) linkSession(c *gin.Context) *session.Session {
	if h.cfg.Sessions == nil {
		fail(c, http.StatusServiceUnavailable, "unavailable", "")
		return nil
	}
	current, err := h.cfg.Sessions.Read(c.Request)
	if err != nil || current == nil || current.Email == "" {
		fail(c, http.StatusUnauthorized, "no_session", "")
		return nil
	}
	age := h.cfg.Now().Sub(current.IssuedAt)
	if age < 0 || age > 15*time.Minute {
		fail(c, http.StatusUnauthorized, "reauthentication_required", "")
		return nil
	}
	return current
}

func (h *Handler) boundLinkSession(c *gin.Context, st state) *session.Session {
	current := h.linkSession(c)
	if current == nil {
		return nil
	}
	if st.LinkUID == "" || st.LinkUID != current.UID || st.SessionBinding == "" ||
		subtle.ConstantTimeCompare([]byte(st.SessionBinding), []byte(linkSessionBinding(current))) != 1 {
		failLink(c, http.StatusUnauthorized, "invalid_state", st.ReturnTo)
		return nil
	}
	return current
}

func (h *Handler) link(c *gin.Context, st state, email, subject string) {
	current := h.boundLinkSession(c, st)
	if current == nil {
		return
	}
	if h.cfg.Sellers == nil || h.cfg.Replay == nil {
		failLink(c, http.StatusServiceUnavailable, "unavailable", st.ReturnTo)
		return
	}
	ctx := c.Request.Context()
	uid, err := h.cfg.Sellers.ResolveUserIDByEmail(ctx, email)
	if errors.Is(err, idperr.ErrUserNotFound) || err == nil && (uid != current.UID || !strings.EqualFold(email, strings.TrimSpace(current.Email))) || subject == "" {
		failLink(c, http.StatusConflict, "google_identity_mismatch", st.ReturnTo)
		return
	}
	if err != nil {
		failLink(c, http.StatusServiceUnavailable, "unavailable", st.ReturnTo)
		return
	}
	if st.JTI == "" {
		failLink(c, http.StatusBadRequest, "invalid_state", st.ReturnTo)
		return
	}
	first, err := h.cfg.Replay.Claim(ctx, "link-"+st.JTI, time.Unix(st.Exp, 0))
	if err != nil {
		failLink(c, http.StatusServiceUnavailable, "unavailable", st.ReturnTo)
		return
	}
	if !first {
		failLink(c, http.StatusBadRequest, "invalid_state", st.ReturnTo)
		return
	}
	if err := h.cfg.Sellers.LinkGoogleOnly(ctx, current.UID, email, subject); err != nil {
		code := "unavailable"
		if errors.Is(err, identity.ErrGoogleCleanupPending) {
			code = "google_link_incomplete"
		}
		status := http.StatusServiceUnavailable
		if errors.Is(err, identity.ErrLinkConflict) || errors.Is(err, idperr.ErrInvalidCredentials) {
			code = "google_identity_mismatch"
			status = http.StatusConflict
		}
		h.cfg.Logger.Warn("Google-only conversion incomplete", "user_id", current.UID, "code", code)
		failLink(c, status, code, st.ReturnTo)
		return
	}
	h.cfg.Logger.Info("seller Google-only sign-in enabled", "user_id", current.UID)
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"kind": "linked", "return_to": st.ReturnTo}})
}

func linkSessionBinding(s *session.Session) string {
	raw, _ := json.Marshal(s)
	return hashBinding(string(raw))
}

func failLink(c *gin.Context, status int, code, returnTo string) {
	c.JSON(status, gin.H{"error": code, "link_return_to": returnTo})
}

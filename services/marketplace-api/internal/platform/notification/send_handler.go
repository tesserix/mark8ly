package notification

// send_handler.go — the general-purpose internal send endpoint.
//
//	POST /internal/notifications/send
//	Body: { "key": "login_otp", "to": "...", "tenant_id": "...", "vars": {...} }
//
// Distinct from /internal/templates/:key/test, which exists for an
// operator validating copy against their own inbox. This one is the
// production path other services call — currently auth-bff, for the
// sign-in code and the new-device alert.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const deliveryTimeout = 30 * time.Second

// Send renders key for to with vars and delivers it: the send endpoint's
// work, for in-process callers (sign-in codes and new-device alerts).
func (h *Handler) Send(ctx context.Context, key, to string, vars any) error {
	ctx, cancel := context.WithTimeout(ctx, deliveryTimeout)
	defer cancel()
	msg, err := h.Loader.Render(ctx, key, to, h.From, "", vars)
	if err != nil {
		return fmt.Errorf("notification: render %s: %w", key, err)
	}
	return h.Sender.Send(ctx, msg)
}

type sendBody struct {
	Key      string          `json:"key"`
	To       string          `json:"to"`
	TenantID string          `json:"tenant_id"`
	Vars     json.RawMessage `json:"vars"`
}

func (h *Handler) send(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), deliveryTimeout)
	defer cancel()
	var body sendBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "message": err.Error()})
		return
	}
	if body.Key == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing_key", "message": "template key is required"})
		return
	}
	if body.To == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing_to", "message": "to address is required"})
		return
	}

	// An unknown key fails here rather than rendering an empty email.
	vars, err := decodeVars(body.Key, body.Vars)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_vars", "message": err.Error()})
		return
	}

	msg, err := h.Loader.Render(ctx, body.Key, body.To, h.From, body.TenantID, vars)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "render_failed", "message": "email template could not be rendered"})
		return
	}
	if err := h.Sender.Send(ctx, msg); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "send_failed", "message": "email delivery is unavailable; please try again later"})
		return
	}

	// Deliberately no echo of key vars — a one-time code must not reach
	// a response body that an intermediary might log.
	c.JSON(http.StatusOK, gin.H{"sent": true, "key": body.Key})
}

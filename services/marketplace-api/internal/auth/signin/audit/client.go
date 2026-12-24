// Package audit records sign-in audit events through marketplace-api's
// /internal/audit-events ingest handler, called in-process: the handler
// already resolves the default store and records the end user's IP and
// user agent, so this package hands it the same body auth-bff used to post.
//
// All public methods are fire-and-forget: callers spin them off in a
// goroutine and never wait for the result. A failed audit POST must
// never break a login or logout flow — auth is on the critical path,
// audit logging is not.
package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/mark8ly/marketplace-api/pkg/bgwork"
)

// Path is where the ingest handler is mounted on the handler New is given.
const Path = "/internal/audit-events"

// Client hands audit events to the ingest handler. A nil handler disables
// the client (every method becomes a no-op).
type Client struct {
	ingest http.Handler
	logger *slog.Logger
}

// New constructs a Client over ingest, which serves POST Path.
func New(ingest http.Handler, logger *slog.Logger) *Client {
	return &Client{ingest: ingest, logger: logger}
}

// Event mirrors the wire shape of marketplace-api's auditEventRequest.
// store_id is intentionally optional — marketplace-api falls back to the
// tenant's first active store when omitted, which is the common case for
// auth events that don't naturally carry a store scope.
type Event struct {
	TenantID     string         `json:"tenant_id"`
	StoreID      string         `json:"store_id,omitempty"`
	Action       string         `json:"action"`
	ResourceType string         `json:"resource_type"`
	ResourceID   string         `json:"resource_id,omitempty"`
	Status       string         `json:"status,omitempty"`
	Severity     string         `json:"severity,omitempty"`
	ActorType    string         `json:"actor_type,omitempty"`
	ActorUserID  string         `json:"actor_user_id,omitempty"`
	ActorEmail   string         `json:"actor_email,omitempty"`
	IPAddress    string         `json:"ip_address,omitempty"`
	UserAgent    string         `json:"user_agent,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
}

// Emit records a single event. Synchronous; spin off in a goroutine if the
// caller is on a request path. Returns no error — failures are logged.
func (c *Client) Emit(ctx context.Context, ev Event) {
	if c == nil || c.ingest == nil {
		return
	}
	if ev.TenantID == "" || ev.Action == "" || ev.ResourceType == "" {
		c.logger.Warn("audit.Client.Emit: missing required fields",
			"tenant_id", ev.TenantID, "action", ev.Action, "resource_type", ev.ResourceType)
		return
	}

	body, err := json.Marshal(ev)
	if err != nil {
		c.logger.Warn("audit.Client.Emit: marshal failed", "err", err)
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, Path, bytes.NewReader(body))
	if err != nil {
		c.logger.Warn("audit.Client.Emit: build request failed", "err", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	w := &statusWriter{header: http.Header{}}
	c.ingest.ServeHTTP(w, req)
	if w.status >= 400 {
		c.logger.Warn("audit.Client.Emit: ingest rejected event",
			"status", w.status, "action", ev.Action)
	}
}

// statusWriter keeps only the status the ingest handler answers with.
type statusWriter struct {
	header http.Header
	status int
}

func (w *statusWriter) Header() http.Header { return w.header }
func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return len(b), nil
}
func (w *statusWriter) WriteHeader(status int) { w.status = status }

// EmitAsync wraps Emit in a fresh background context + goroutine so the
// calling request never waits. Use this from HTTP handlers.
func (c *Client) EmitAsync(ev Event) {
	if c == nil || c.ingest == nil {
		return
	}
	bgwork.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c.Emit(ctx, ev)
	})
}

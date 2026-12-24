// Package analytics sends server-side product events to PostHog. Events carry
// ids only (tenant, store), never personal data, matching the web apps.
package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/mark8ly/marketplace-api/pkg/bgwork"
)

// Client posts events to PostHog's capture endpoint. A zero Client (no key)
// sends nothing, so local runs and stages without analytics are unaffected.
type Client struct {
	key, endpoint, environment string
	http                       *http.Client
	logger                     *slog.Logger
}

// New returns a client for host (e.g. https://eu.i.posthog.com); nil when key or host is empty.
func New(key, host, environment string, logger *slog.Logger) *Client {
	if key == "" || host == "" {
		return nil
	}
	return &Client{
		key:         key,
		endpoint:    strings.TrimRight(host, "/") + "/i/v0/e/",
		environment: environment,
		http:        &http.Client{Timeout: 3 * time.Second},
		logger:      logger,
	}
}

// Capture sends one event for a tenant, grouped by tenant and store as the
// admin's events are. Best effort and asynchronous: analytics never slows or
// fails the request that triggered it. Nil-safe.
// shortcut: a goroutine per event, no batching or retry; fine at order volume, batch if it grows.
func (c *Client) Capture(event, tenantID, storeID string, props map[string]any) {
	if c == nil || tenantID == "" {
		return
	}
	properties := map[string]any{"tenant_id": tenantID, "store_id": storeID}
	for k, v := range props {
		properties[k] = v
	}
	groups := map[string]string{"tenant": tenantID}
	if storeID != "" {
		groups["store"] = storeID
	}
	properties["$groups"] = groups
	if c.environment != "" {
		properties["environment"] = c.environment
	}
	body, err := json.Marshal(map[string]any{
		"api_key":     c.key,
		"event":       event,
		"distinct_id": tenantID,
		"properties":  properties,
		"timestamp":   time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return
	}
	bgwork.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			if c.logger != nil {
				c.logger.Warn("analytics capture failed", "event", event, "err", err.Error())
			}
			return
		}
		resp.Body.Close()
	})
}

package shipping

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
)

const shippitHookBase = "https://admin.dev.mark8ly.com/webhooks/shippit/"
const ShippitHookHeader = "X-Mark8ly-Shippit"

type shippitHeader struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
type shippitHook struct {
	ID           string          `json:"publishable_id,omitempty"`
	URL          string          `json:"webhook_url"`
	Enabled      bool            `json:"enabled"`
	HideAddress  bool            `json:"hide_delivery_address"`
	HideReceiver bool            `json:"hide_receiver_details"`
	States       []string        `json:"enabled_states"`
	Headers      []shippitHeader `json:"headers"`
}

// A write-only custom header authenticates the connection. It is not a body signature.
// Re-read tracking from Shippit before accepting any delivery status.
func (c *ShippitCarrier) webhookToken(cfg CarrierConfig) string {
	mac := hmac.New(sha256.New, []byte(c.apiKey))
	mac.Write([]byte("mark8ly/shippit/staging/webhook/v1"))
	for _, id := range []string{cfg.TenantID.String(), cfg.StoreID.String(), cfg.WarehouseID.String(), cfg.ID.String()} {
		mac.Write([]byte(id))
	}
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (c *ShippitCarrier) ValidWebhook(cfg CarrierConfig, token string) bool {
	return cfg.WarehouseID != nil && hmac.Equal([]byte(c.webhookToken(cfg)), []byte(token))
}

// EnsureWebhook never changes another subscription and never blindly retries a POST.
func (c *ShippitCarrier) EnsureWebhook(ctx context.Context, cfg CarrierConfig) error {
	const path = "/merchants/webhooks"
	invalid := errors.New("shippit: webhook needs review")
	if cfg.WarehouseID == nil {
		return invalid
	}
	want := shippitHook{
		URL: shippitHookBase + cfg.ID.String(), Enabled: true, HideAddress: true, HideReceiver: true,
		States:  []string{"ready_for_pickup", "in_transit", "with_driver", "delivery_attempted", "delivery_failed", "damaged", "lost", "returned_to_sender", "completed", "cancelled"},
		Headers: []shippitHeader{{Key: ShippitHookHeader, Value: c.webhookToken(cfg)}},
	}
	matches := func(h shippitHook) bool {
		if h.ID == "" || h.URL != want.URL || !h.Enabled || !h.HideAddress || !h.HideReceiver || len(h.Headers) != 1 || !strings.EqualFold(h.Headers[0].Key, ShippitHookHeader) {
			return false
		}
		for _, state := range want.States {
			if !slices.Contains(h.States, state) {
				return false
			}
		}
		return true
	}
	data, err := c.rawRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	var list struct {
		Hooks []shippitHook `json:"webhooks"`
	}
	if json.Unmarshal(data, &list) != nil || list.Hooks == nil {
		return invalid
	}
	found := false
	for _, h := range list.Hooks {
		if !strings.HasPrefix(h.URL, shippitHookBase) {
			continue
		}
		if found || !matches(h) {
			return invalid
		}
		found = true
	}
	if found {
		return nil
	}
	if len(list.Hooks) >= 6 {
		return invalid
	}
	data, err = c.rawRequest(ctx, http.MethodPost, path, want)
	if err != nil {
		return err
	}
	var out struct {
		Hook shippitHook `json:"webhook"`
	}
	if json.Unmarshal(data, &out) != nil || !matches(out.Hook) {
		return invalid
	}
	return nil
}

package shipping

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestShippitWebhookRegistration(t *testing.T) {
	cfg := CarrierConfig{ID: uuid.New(), StoreID: uuid.New(), TenantID: uuid.New(), WarehouseID: ptrUUIDForHook(uuid.New())}
	hooks := []shippitHook{}
	creates := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/merchants/webhooks" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Method == "GET" {
			json.NewEncoder(w).Encode(map[string]any{"webhooks": hooks})
			return
		}
		creates++
		var hook shippitHook
		if json.NewDecoder(r.Body).Decode(&hook) != nil || !hook.HideAddress || !hook.HideReceiver || !hook.Enabled || len(hook.States) == 0 || len(hook.Headers) != 1 {
			t.Error("missing privacy or authentication fields")
			w.WriteHeader(400)
			return
		}
		hook.ID = "twhs_example"
		hooks = append(hooks, hook)
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{"webhook": hook})
	}))
	defer srv.Close()
	c, err := NewShippitCarrier("synthetic-key", "test", nil)
	require.NoError(t, err)
	c.baseURL = srv.URL
	require.NoError(t, c.EnsureWebhook(t.Context(), cfg))
	token := hooks[0].Headers[0].Value
	require.NotContains(t, token, "synthetic-key")
	require.True(t, c.ValidWebhook(cfg, token))
	for _, field := range []string{"warehouse", "store", "tenant", "connection"} {
		other := cfg
		switch field {
		case "warehouse":
			other.WarehouseID = ptrUUIDForHook(uuid.New())
		case "tenant":
			other.TenantID = uuid.New()
		case "store":
			other.StoreID = uuid.New()
		case "connection":
			other.ID = uuid.New()
		}
		require.False(t, c.ValidWebhook(other, token))
	}
	hooks[0].Headers[0].Value = "*****"
	require.NoError(t, c.EnsureWebhook(t.Context(), cfg))
	hooks[0].HideAddress = false
	require.Error(t, c.EnsureWebhook(t.Context(), cfg))
	cfg.ID = uuid.New()
	require.Error(t, c.EnsureWebhook(t.Context(), cfg))
	hooks = make([]shippitHook, 6)
	require.Error(t, c.EnsureWebhook(t.Context(), cfg))
	require.Equal(t, 1, creates)
}
func ptrUUIDForHook(id uuid.UUID) *uuid.UUID { return &id }

//go:build integration

package admin_test

import (
	"context"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
	"net/http"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/shippingconnect"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/require"
)

type stationBroker struct{ calls int }

func (b *stationBroker) Connect(context.Context, shippingconnect.Input) shippingconnect.Output {
	b.calls++
	return shippingconnect.Output{Status: "ready"}
}

func TestStripeSandboxSaveReferencesOnly(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	broker := &stationBroker{}
	h := connectHandler(t, db, newFakeStripeOAuth(t)).WithSecretStore(shippingconnect.NewSandboxStore(nil, nil, broker))
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/stripe", `{"api_key":"rk_test_synthetic","mode":"test","is_active":true,"webhook_secret":"whsec_synthetic"}`)
	require.Equal(t, 200, w.Code)
	require.NotContains(t, w.Body.String(), "synthetic")
	require.NotContains(t, w.Body.String(), "ssm://")
	require.Equal(t, 2, broker.calls)
	var cfg admin.PaymentGatewayConfig
	require.NoError(t, db.Where("store_id=?", storeID).First(&cfg).Error)
	for _, ref := range []string{cfg.APIKeyEncrypted, cfg.WebhookSecretEncrypted} {
		require.Contains(t, ref, "ssm:///mark8ly/development/tenants/"+cfg.TenantID.String()+"/payment/"+storeID+"/stripe/test/")
	}
}

//go:build integration

package admin_test

import (
	"context"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/push"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
	"github.com/mark8ly/marketplace-api/internal/notification"
	"github.com/mark8ly/marketplace-api/internal/payment/stripewebhook"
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
	h := connectHandler(t, db, newFakeStripeOAuth(t)).WithSecretStore(shippingconnect.NewStripeStore(nil, nil, broker, carriersecrets.Development))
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

func TestStripeAutoProvisionBeforeActivation(t *testing.T) {
	db := testdb.NewDB(t, "merchant_push_outbox", "notifications", "payment_gateway_configs", "stores")
	broker := &stationBroker{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(401)
			return
		}
		switch r.Method {
		case "GET":
			w.Write([]byte(`{"data":[]}`))
		case "POST":
			w.Write([]byte(`{"id":"we_example","secret":"whsec_synthetic"}`))
		default:
			w.WriteHeader(405)
		}
	}))
	defer server.Close()
	provisioner := stripewebhook.New().WithAPIBase(server.URL)
	h := connectHandler(t, db, newFakeStripeOAuth(t)).WithSecretStore(shippingconnect.NewStripeStore(nil, nil, broker, carriersecrets.Development)).WithStripeWebhookProvisioner(provisioner, "https://api.example.test")
	h.WithSetupNotifications(notification.NewService(notification.ServiceConfig{DB: db, Repo: notification.NewRepository(), Pusher: push.NewOutboxPublisher(db, nil)}))
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	save := func() *httptest.ResponseRecorder {
		return doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/stripe", `{"api_key":"rk_test_synthetic","mode":"test","is_active":true}`)
	}
	w := save()
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "created")
	require.NotContains(t, w.Body.String(), "synthetic")
	require.NotContains(t, w.Body.String(), "ssm://")
	require.Equal(t, 2, broker.calls)
	var before, after admin.PaymentGatewayConfig
	require.NoError(t, db.Where("store_id=?", storeID).First(&before).Error)
	require.True(t, before.IsActive)
	require.Contains(t, before.WebhookSecretEncrypted, "/webhook_secret")
	server.Close()
	w = save()
	require.Equal(t, 502, w.Code)
	require.NoError(t, db.Where("store_id=?", storeID).First(&after).Error)
	require.Equal(t, before.APIKeyEncrypted, after.APIKeyEncrypted)
	require.Equal(t, before.WebhookSecretEncrypted, after.WebhookSecretEncrypted)

	var notices []notification.Notification
	require.NoError(t, db.Where("store_id=?", storeID).Order("created_at").Find(&notices).Error)
	require.Len(t, notices, 2)
	var queued int64
	require.NoError(t, db.Raw("SELECT count(*) FROM merchant_push_outbox p JOIN notifications n ON n.id=p.id AND n.store_id=p.store_id WHERE p.store_id=? AND p.sent_at IS NULL", storeID).Scan(&queued).Error)
	require.EqualValues(t, 2, queued)
	require.Equal(t, "Stripe settings saved", notices[0].Title)
	require.Equal(t, "Stripe setup needs attention", notices[1].Title)
	for _, notice := range notices {
		require.Equal(t, before.TenantID, notice.TenantID)
		require.Nil(t, notice.RecipientUserID)
		require.NotContains(t, *notice.Message, "synthetic")
		require.NotContains(t, *notice.Message, "ssm://")
	}
}

func TestStripeWrongModeRejectedBeforeProvisioning(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	broker := &stationBroker{}
	h := connectHandler(t, db, newFakeStripeOAuth(t)).WithSecretStore(shippingconnect.NewStripeStore(nil, nil, broker, carriersecrets.Production))
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	for _, body := range []string{
		`{"api_key":"rk_test_fixture","mode":"test","is_active":true}`,
		`{"api_key":"pk_live_fixture","mode":"live","is_active":true}`,
		`{"api_key":"sk_live_fixture","mode":"live","is_active":true,"webhook_secret":"wrong"}`,
	} {
		w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/stripe", body)
		require.Equal(t, 400, w.Code)
		require.NotContains(t, w.Body.String(), "fixture")
		require.Zero(t, broker.calls)
	}
}

type unavailableQueue struct{}

func (unavailableQueue) PublishPush(context.Context, uuid.UUID, string, string, string, string) {}
func (unavailableQueue) EnqueuePush(context.Context, *gorm.DB, uuid.UUID, uuid.UUID, string, string, string, string) error {
	return context.DeadlineExceeded
}

func TestStripeQueueFailureRollsBackSettingsAndInbox(t *testing.T) {
	db := testdb.NewDB(t, "notifications", "payment_gateway_configs", "stores")
	h := connectHandler(t, db, newFakeStripeOAuth(t)).WithSecretStore(shippingconnect.NewStripeStore(nil, nil, &stationBroker{}, carriersecrets.Development))
	h.WithSetupNotifications(notification.NewService(notification.ServiceConfig{DB: db, Repo: notification.NewRepository(), Pusher: unavailableQueue{}}))
	e, storeID, _ := paymentRouterIn(t, db, h, "AU", "AUD")
	w := doPaymentJSON(t, e, http.MethodPut, "/admin/stores/"+storeID+"/settings/payments/stripe", `{"api_key":"rk_test_fixture","webhook_secret":"whsec_fixture","mode":"test","is_active":true}`)
	require.Equal(t, 500, w.Code)
	for _, table := range []string{"payment_gateway_configs", "notifications"} {
		var count int64
		require.NoError(t, db.Table(table).Where("store_id=?", storeID).Count(&count).Error)
		require.Zero(t, count)
	}
}

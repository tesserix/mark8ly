package admin

import (
	"context"
	"gorm.io/gorm"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/notification"
)

type setupNotifications struct{ service *notification.Service }

func (h *PaymentSettingsHandler) WithSetupNotifications(s *notification.Service) *PaymentSettingsHandler {
	h.notices.service = s
	return h
}

func (h *ShippingSettingsHandler) WithSetupNotifications(s *notification.Service) *ShippingSettingsHandler {
	h.notices.service = s
	return h
}

// Only fixed text goes to the staff inbox and device banners. Never forward
// a provider error, a customer identifier, or a credential reference.
func (n setupNotifications) write(ctx context.Context, tx *gorm.DB, tenant, store uuid.UUID, provider string, active, success bool) error {
	if n.service == nil {
		return nil
	}
	section := "Payments"
	if provider == "ShipStation" {
		section = "Shipping"
	}
	title := provider + " settings saved"
	message := "The connection is paused. Review Settings → " + section + "."
	if active {
		message = "The connection is active. Review Settings → " + section + "."
	}
	if !success {
		title = provider + " setup needs attention"
		message = "The change was not saved. Review Settings → " + section + " before retrying."
	}
	return n.service.CreateSystemAlertTx(ctx, tx, &notification.Notification{TenantID: tenant, StoreID: store, Type: notification.TypeSystemAlert, Title: title, Message: &message})
}

// A failed attempt has no successful configuration transaction to join.
// Record the failure in its own short transaction, including its push.
func (n setupNotifications) failed(ctx context.Context, db *gorm.DB, tenant, store uuid.UUID, provider string) {
	if n.service == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return n.write(ctx, tx, tenant, store, provider, false, false)
	})
	if err != nil {
		slog.Warn("integration setup notice unavailable", "provider", provider, "store_id", store)
	}
}

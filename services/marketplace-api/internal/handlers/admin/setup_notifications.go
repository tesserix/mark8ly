package admin

import (
	"context"
	"log/slog"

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
func (n setupNotifications) saved(ctx context.Context, tenant, store uuid.UUID, provider string, active, success bool) {
	if n.service == nil {
		return
	}
	section := "Payments"
	if provider == "ShipStation" {
		section = "Shipping"
	}
	title := provider + " settings saved"
	message := "The connection is paused. Review Settings → " + section + "."
	if active {
		message = "The connection is active. Verify checkout in Settings → " + section + "."
	}
	if !success {
		title = provider + " setup needs attention"
		message = "The change was not saved. Review Settings → " + section + " before retrying."
	}
	err := n.service.Create(ctx, &notification.Notification{TenantID: tenant, StoreID: store, Type: notification.TypeSystemAlert, Title: title, Message: &message})
	if err != nil {
		slog.Warn("integration setup notice unavailable", "provider", provider, "store_id", store)
	}
}

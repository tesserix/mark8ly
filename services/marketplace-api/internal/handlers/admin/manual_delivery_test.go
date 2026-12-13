package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestManualDeliveryBlocksAutomationBeforeAnyCredentialOrProviderAccess(t *testing.T) {
	h := (&ShipmentsHandler{}).WithManualDelivery(true)
	for name, handler := range map[string]gin.HandlerFunc{"create": h.Create, "pickup": h.SchedulePickup, "download": h.DownloadLabel, "email": h.EmailLabel, "refresh": h.RefreshTracking} {
		t.Run(name, func(t *testing.T) {
			out := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(out)
			ctx.Request = httptest.NewRequest("POST", "/shipping", nil)
			handler(ctx)
			require.Equal(t, 409, out.Code)
			require.Contains(t, out.Body.String(), "automated_delivery_disabled")
			require.NotContains(t, out.Body.String(), "ShipEngine")
		})
	}
}

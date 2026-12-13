package public

import (
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManualDeliveryRejectsProviderUpdatesBeforeReadingCredentials(t *testing.T) {
	h := (&DelhiveryWebhookHandler{}).WithManualDelivery(true)
	out := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(out)
	c.Request = httptest.NewRequest("POST", "/webhooks/shipping/delhivery", strings.NewReader(`{"Status":"Delivered"}`))
	h.Handle(c)
	require.Equal(t, 503, out.Code)
	require.Contains(t, out.Body.String(), "automated_delivery_disabled")
}

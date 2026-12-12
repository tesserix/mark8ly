package notification

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type deadlineSender struct{ sawDeadline bool }

func (s *deadlineSender) Send(ctx context.Context, _ Email) error {
	deadline, ok := ctx.Deadline()
	s.sawDeadline = ok && time.Until(deadline) > 0 && time.Until(deadline) <= 30*time.Second
	return errors.New("private-provider-response alice@example.test credential=private-key")
}

func TestNotificationEndpointsBoundDeliveryAndHideProviderPayload(t *testing.T) {
	for _, path := range []string{"/internal/notifications/send", "/internal/templates/login_otp/test"} {
		t.Run(path, func(t *testing.T) {
			sender := &deadlineSender{}
			r := newTestRouter(NewLoader(nil), sender)
			req := httptest.NewRequest("POST", path, strings.NewReader(`{"key":"login_otp","to":"alice@example.test","vars":{"Code":"123456"}}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != 502 {
				t.Fatalf("status=%d want 502", rec.Code)
			}
			if !sender.sawDeadline {
				t.Error("delivery has no bounded deadline")
			}
			for _, private := range []string{"private-provider-response", "alice@example.test", "private-key", "123456"} {
				if strings.Contains(rec.Body.String(), private) {
					t.Error("error response disclosed provider or personal payload")
				}
			}
		})
	}
}

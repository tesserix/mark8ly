package cancel_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/cancel"
)

func adapterAgainst(t *testing.T, h http.HandlerFunc) *cancel.StripeAdapter {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)
	return &cancel.StripeAdapter{C: c}
}

// #1436: a subscription Stripe no longer has is already cancelled.
func TestStripeAdapter_ResourceMissingIsGone(t *testing.T) {
	a := adapterAgainst(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error","code":"resource_missing"}}`))
	})
	_, err := a.CancelAtPeriodEnd(context.Background(), "sub_test_aaaa")
	require.ErrorIs(t, err, cancel.ErrStripeSubscriptionGone)
}

// Stripe refuses to update a canceled subscription; reading it back says so.
func TestStripeAdapter_CanceledStatusIsGone(t *testing.T) {
	a := adapterAgainst(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"sub_test_aaaa","status":"canceled"}`))
	})
	_, err := a.CancelAtPeriodEnd(context.Background(), "sub_test_aaaa")
	require.ErrorIs(t, err, cancel.ErrStripeSubscriptionGone)
}

// An outage is not a cancellation.
func TestStripeAdapter_OutageIsNotGone(t *testing.T) {
	a := adapterAgainst(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error"}}`))
	})
	_, err := a.CancelAtPeriodEnd(context.Background(), "sub_test_aaaa")
	require.Error(t, err)
	require.NotErrorIs(t, err, cancel.ErrStripeSubscriptionGone)
}

type apiErrCanceller struct{ failingCanceller }

func (*apiErrCanceller) CancelAtPeriodEnd(context.Context, string) (cancel.StripeState, error) {
	return cancel.StripeState{}, &billingstripe.APIError{HTTPStatus: 400, Type: "invalid_request_error", Code: "parameter_invalid", RequestID: "req_test_aaaa"}
}

// The 503 path logs what Stripe said (sanitised: type, code, status, request id).
func TestCancel_LogsTheStripeErrorOnRefusal(t *testing.T) {
	var buf bytes.Buffer
	sub := billedSub(subscription.StatusActive)
	svc := cancel.NewService(nil, &stubRepo{sub: sub}, nil, slog.New(slog.NewJSONHandler(&buf, nil))).
		WithStripe(&apiErrCanceller{})

	_, err := svc.Cancel(context.Background(), inputFor(sub))

	require.ErrorIs(t, err, cancel.ErrStripeUnavailable)
	require.Contains(t, buf.String(), `"stripe_code":"parameter_invalid"`)
	require.Contains(t, buf.String(), `"stripe_request_id":"req_test_aaaa"`)
}

// GET .../subscription/save-offer answers the terms; without a promo row the
// offer is unavailable and carries no terms.
func TestHandler_SaveOffer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sub := billedSub(subscription.StatusActive)
	h := cancel.NewHandler(cancel.NewService(nil, &stubRepo{sub: sub}, nil, slog.Default()), slog.Default())
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("tenant_id", sub.TenantID.String()); c.Next() })
	r.GET("/admin/stores/:storeId/subscription/save-offer", h.SaveOffer)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/stores/"+sub.StoreID.String()+"/subscription/save-offer", nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"available":false}`, w.Body.String())
}

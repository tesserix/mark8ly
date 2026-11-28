//go:build integration

package storefront

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/giftcard"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

type stubGiftGateway struct{}

func (stubGiftGateway) ProviderName() string { return "stripe" }
func (stubGiftGateway) CreateCheckoutSession(context.Context, giftcard.CheckoutSessionInput) (*giftcard.CheckoutSessionOutput, error) {
	return &giftcard.CheckoutSessionOutput{ID: "cs_test", URL: "https://pay.example/cs_test"}, nil
}

type stubGiftResolver struct{}

func (stubGiftResolver) ResolveCheckoutGateway(context.Context, uuid.UUID, string) (giftcard.CheckoutCapableGateway, error) {
	return stubGiftGateway{}, nil
}

// A huge-exponent amount parses cheaply but hangs the service's zero
// comparison; the public purchase endpoint must refuse it first.
func TestGiftCardPurchase_RefusesAbsurdAmountQuickly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.NewDB(t, append([]string{"gift_cards"}, splitOriginTables...)...)
	store := seedSplitOriginStore(t, db)
	svc := giftcard.NewService(db, giftcard.NewRepository(), nil).WithGatewayResolver(stubGiftResolver{})
	h := NewGiftCardStorefrontHandler(svc, nil)
	e := gin.New()
	e.Use(func(c *gin.Context) { c.Set("store", store); c.Next() })
	e.POST("/purchase", h.Purchase)

	body := func(amount string) map[string]any {
		return map[string]any{
			"amount": amount, "recipient_email": "to@example.com", "purchaser_email": "from@example.com",
			"success_url": "/gift-cards/thanks", "cancel_url": "/gift-cards",
		}
	}

	for _, bad := range []string{"1e999999999", "-5", "1000000000.01"} {
		start := time.Now()
		rec := ownPost(t, e, "/purchase", body(bad))
		require.Less(t, time.Since(start), time.Second, bad)
		require.Equal(t, http.StatusBadRequest, rec.Code, bad+": "+rec.Body.String())
		require.Contains(t, rec.Body.String(), "out of range", bad)
	}

	rec := ownPost(t, e, "/purchase", body("50.00"))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "https://pay.example/cs_test")
}

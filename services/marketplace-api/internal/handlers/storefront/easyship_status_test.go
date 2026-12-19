package storefront

import (
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/stretchr/testify/require"
	"testing"
)

type unusedEasyshipSecrets struct{ carriersecrets.Store }

func TestEasyshipStatusSkipsIneligibleOrdersBeforeAccess(t *testing.T) {
	store := &stores.Store{ID: uuid.NewString(), TenantID: uuid.NewString()}
	provider, service := "easyship", "service"
	base := order.Order{StoreID: uuid.MustParse(store.ID), TenantID: uuid.MustParse(store.TenantID), PaymentStatus: "paid", Status: "confirmed", ShippingService: &service, ShippingCarrier: &provider}
	h := (&OrderDetailHandler{}).WithEasyshipStatus(unusedEasyshipSecrets{}, true)
	require.Empty(t, h.easyshipUpdate(t.Context(), store, &base))
	h.WithEasyshipStatus(unusedEasyshipSecrets{}, false)
	for _, alter := range []func(*order.Order){
		func(o *order.Order) { o.StoreID = uuid.New() },
		func(o *order.Order) { o.TenantID = uuid.New() },
		func(o *order.Order) { o.PaymentStatus = "pending" },
		func(o *order.Order) { o.Status = "cancelled" },
		func(o *order.Order) { own := "own"; o.ShippingCarrier = &own },
		func(o *order.Order) { o.ShippingService = nil },
	} {
		o := base
		alter(&o)
		require.Empty(t, h.easyshipUpdate(t.Context(), store, &o))
	}
}

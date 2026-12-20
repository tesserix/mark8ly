package storefront

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/billing/gate"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

// OrdersGateSource resolves whether a store may take orders.
type OrdersGateSource interface {
	Gate(ctx context.Context, tenantID, storeID uuid.UUID) (gate.Gate, error)
}

var ordersRefusal = gate.Refusal{
	Status: http.StatusForbidden,
	Body: func(*gin.Context, gate.Gate) any {
		return gin.H{
			"error":   "store_not_accepting_orders",
			"message": "This store isn't accepting orders right now. You can keep browsing and fill your cart — please check back soon.",
		}
	},
}

// RequireOrdersOpen refuses order-creating storefront routes while the store's
// subscription is read-only. Browsing and cart building stay open.
func RequireOrdersOpen(src OrdersGateSource, logger *slog.Logger) gin.HandlerFunc {
	if src == nil {
		return func(c *gin.Context) { c.Next() }
	}
	return gate.Guard(storefrontResolver(src), ordersRefusal, nil, logger)
}

func storefrontResolver(src OrdersGateSource) gate.Resolver {
	return func(c *gin.Context) (gate.Gate, bool, error) {
		st, ok := c.Get("store")
		store, isStore := st.(*stores.Store)
		if !ok || !isStore || store == nil {
			return gate.Gate{}, false, nil
		}
		tenantID, terr := uuid.Parse(store.TenantID)
		storeID, serr := uuid.Parse(store.ID)
		if terr != nil || serr != nil {
			return gate.Gate{}, false, nil
		}
		g, err := src.Gate(c.Request.Context(), tenantID, storeID)
		return g, err == nil, err
	}
}

// OrdersStatus tells the storefront whether to warn shoppers before checkout.
// It reports only the yes/no — billing detail is the merchant's business. Any
// doubt (no store, lookup error, unwired gate) reads as open, like the guard.
func OrdersStatus(src OrdersGateSource, logger *slog.Logger) gin.HandlerFunc {
	resolve := func(*gin.Context) (gate.Gate, bool, error) { return gate.Gate{AcceptsOrders: true}, false, nil }
	if src != nil {
		resolve = storefrontResolver(src)
	}
	return func(c *gin.Context) {
		accepts := true
		g, ok, err := resolve(c)
		switch {
		case err != nil && logger != nil:
			logger.Error("orders status lookup failed; reporting open", "err", err)
		case err == nil && ok:
			accepts = g.AcceptsOrders
		}
		c.JSON(http.StatusOK, gin.H{"accepts_orders": accepts})
	}
}

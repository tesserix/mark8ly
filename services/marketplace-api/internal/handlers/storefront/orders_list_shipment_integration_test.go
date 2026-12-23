//go:build integration

package storefront_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/handlers/storefront"
)

// The account list carries the latest shipment's status, so a delivered order
// isn't listed as "Confirmed".
func TestListOrders_CarriesShipmentStatus(t *testing.T) {
	env := setupCancelAutoRefundEnv(t)
	me := seedCancelAutoRefundCustomer(t, env.db, env.store)
	shipped := seedCancelAutoRefundOrder(t, env.db, env.store, me, cancelAutoRefundOrderOpts{})
	waiting := seedCancelAutoRefundOrder(t, env.db, env.store, me, cancelAutoRefundOrderOpts{})
	seedCancelAutoRefundShipment(t, env.db, env.store, shipped.ID)
	if err := env.db.Exec("UPDATE shipments SET status = 'delivered' WHERE order_id = ?", shipped.ID).Error; err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("store", env.store)
		c.Set(storefront.CustomerProfileKey, me)
		c.Next()
	})
	r.GET("/orders", env.handler.ListOrders)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/orders", nil))
	var body struct {
		Data []struct {
			ID             string  `json:"id"`
			ShipmentStatus *string `json:"shipment_status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	got := map[string]*string{}
	for _, o := range body.Data {
		got[o.ID] = o.ShipmentStatus
	}
	if s := got[shipped.ID.String()]; s == nil || *s != "delivered" {
		t.Errorf("shipped order shipment_status = %v, want delivered", s)
	}
	if s := got[waiting.ID.String()]; s != nil {
		t.Errorf("unshipped order shipment_status = %v, want none", *s)
	}
}

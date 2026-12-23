//go:build integration

package storefront_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/handlers/storefront"
)

// A shopper who checked out as a guest and later signs in sees that order in
// their account, but never a guest order placed with someone else's email.
func TestListOrders_IncludesOwnGuestOrders(t *testing.T) {
	env := setupCancelAutoRefundEnv(t)
	me := seedCancelAutoRefundCustomer(t, env.db, env.store)
	other := seedCancelAutoRefundCustomer(t, env.db, env.store)

	mine := seedCancelAutoRefundOrder(t, env.db, env.store, me, cancelAutoRefundOrderOpts{})
	guest := seedCancelAutoRefundOrder(t, env.db, env.store, me, cancelAutoRefundOrderOpts{})
	theirs := seedCancelAutoRefundOrder(t, env.db, env.store, other, cancelAutoRefundOrderOpts{})
	strangersGuest := seedCancelAutoRefundOrder(t, env.db, env.store, other, cancelAutoRefundOrderOpts{})
	// Guest checkouts: no account on the order, just the email typed at checkout.
	if err := env.db.Exec("UPDATE orders SET customer_id = NULL, customer_email = upper(customer_email) WHERE id = ?", guest.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Exec("UPDATE orders SET customer_id = NULL WHERE id = ?", strangersGuest.ID).Error; err != nil {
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
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []struct{ ID string } `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, o := range body.Data {
		got[o.ID] = true
	}
	for name, id := range map[string]uuid.UUID{"own": mine.ID, "own guest": guest.ID} {
		if !got[id.String()] {
			t.Errorf("%s order missing from the list", name)
		}
	}
	for name, id := range map[string]uuid.UUID{"another account's": theirs.ID, "another email's guest": strangersGuest.ID} {
		if got[id.String()] {
			t.Errorf("%s order must not be listed", name)
		}
	}
}

//go:build integration

package storefront_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/inventory"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

func holdsURL(store *stores.Store) string {
	return "/api/v1/storefront/stores/" + store.Slug + "/cart/holds"
}

func holdBody(variantID string, qty int) map[string]any {
	return map[string]any{
		"items": []map[string]any{{"variant_id": variantID, "quantity": qty}},
	}
}

// cartCookie extracts the cart token cookie from a response, or "" if absent.
func cartCookie(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == "mp_cart" {
			return c.Value
		}
	}
	return ""
}

func doRequestWithCart(t *testing.T, r http.Handler, method, path string, body any, cart string) *httptest.ResponseRecorder {
	t.Helper()
	var br io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		br = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, br)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cart != "" {
		req.AddCookie(&http.Cookie{Name: "mp_cart", Value: cart})
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func availableNow(t *testing.T, db *gorm.DB, variantID string) int {
	t.Helper()
	n, err := inventory.Available(t.Context(), db, variantID, inventory.DefaultLocationID)
	if err != nil {
		t.Fatalf("Available: %v", err)
	}
	return n
}

func TestCartHolds_ReserveSetsCookieAndReducesAvailability(t *testing.T) {
	r, db, store := setupCheckoutRouter(t)
	variantID := seedStockedVariant(t, db, store, 5)

	w := doRequest(t, r, http.MethodPost, holdsURL(store), holdBody(variantID, 2))
	if w.Code != http.StatusOK {
		t.Fatalf("hold: status %d body=%s", w.Code, w.Body.String())
	}
	if cartCookie(w) == "" {
		t.Fatal("no mp_cart cookie set")
	}

	var resp struct {
		ExpiresAt string `json:"expires_at"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.ExpiresAt == "" {
		t.Fatal("expires_at missing from hold response")
	}

	if got := availableNow(t, db, variantID); got != 3 {
		t.Fatalf("available after holding 2 of 5 = %d, want 3", got)
	}
}

func TestCartHolds_ReserveIsIdempotentForTheSameCart(t *testing.T) {
	r, db, store := setupCheckoutRouter(t)
	variantID := seedStockedVariant(t, db, store, 5)

	w := doRequest(t, r, http.MethodPost, holdsURL(store), holdBody(variantID, 2))
	cart := cartCookie(w)

	for range 2 {
		w := doRequestWithCart(t, r, http.MethodPost, holdsURL(store), holdBody(variantID, 2), cart)
		if w.Code != http.StatusOK {
			t.Fatalf("repeat hold: status %d body=%s", w.Code, w.Body.String())
		}
	}

	if got := availableNow(t, db, variantID); got != 3 {
		t.Fatalf("available after three identical holds = %d, want 3", got)
	}
}

func TestCartHolds_ReserveRefusesWhenAnotherCartHoldsTheStock(t *testing.T) {
	r, db, store := setupCheckoutRouter(t)
	variantID := seedStockedVariant(t, db, store, 1)

	first := doRequest(t, r, http.MethodPost, holdsURL(store), holdBody(variantID, 1))
	if first.Code != http.StatusOK {
		t.Fatalf("first hold: status %d body=%s", first.Code, first.Body.String())
	}

	second := doRequest(t, r, http.MethodPost, holdsURL(store), holdBody(variantID, 1))
	if second.Code != http.StatusConflict {
		t.Fatalf("second hold: status %d, want 409; body=%s", second.Code, second.Body.String())
	}
}

// A multi-line hold is all-or-nothing: a short line must not leave the other
// lines reserved.
func TestCartHolds_ReserveIsAllOrNothing(t *testing.T) {
	r, db, store := setupCheckoutRouter(t)
	plenty := seedStockedVariant(t, db, store, 5)
	scarce := seedStockedVariant(t, db, store, 1)

	body := map[string]any{"items": []map[string]any{
		{"variant_id": plenty, "quantity": 1},
		{"variant_id": scarce, "quantity": 4},
	}}

	w := doRequest(t, r, http.MethodPost, holdsURL(store), body)
	if w.Code != http.StatusConflict {
		t.Fatalf("partial hold: status %d, want 409; body=%s", w.Code, w.Body.String())
	}
	if got := availableNow(t, db, plenty); got != 5 {
		t.Fatalf("available for the plentiful line = %d, want 5 (rolled back)", got)
	}
}

func TestCartHolds_ReleaseReturnsStock(t *testing.T) {
	r, db, store := setupCheckoutRouter(t)
	variantID := seedStockedVariant(t, db, store, 5)

	w := doRequest(t, r, http.MethodPost, holdsURL(store), holdBody(variantID, 4))
	cart := cartCookie(w)

	del := doRequestWithCart(t, r, http.MethodDelete, holdsURL(store), nil, cart)
	if del.Code != http.StatusNoContent {
		t.Fatalf("release: status %d body=%s", del.Code, del.Body.String())
	}
	if got := availableNow(t, db, variantID); got != 5 {
		t.Fatalf("available after release = %d, want 5", got)
	}
}

func TestCartHolds_ReleaseWithoutACartIsNoContent(t *testing.T) {
	r, _, store := setupCheckoutRouter(t)

	w := doRequest(t, r, http.MethodDelete, holdsURL(store), nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("release without a cart: status %d, want 204", w.Code)
	}
}

// The whole point of the hold: the cart that reserved the last unit is the one
// that gets to buy it, and its own hold does not block its checkout.
func TestCartHolds_HoldingCartCanCheckoutTheLastUnit(t *testing.T) {
	r, db, store := setupCheckoutRouter(t)
	variantID := seedStockedVariant(t, db, store, 1)

	held := doRequest(t, r, http.MethodPost, holdsURL(store), holdBody(variantID, 1))
	cart := cartCookie(held)

	// A rival cart cannot take the unit while the hold is live.
	rival := doRequest(t, r, http.MethodPost, holdsURL(store), holdBody(variantID, 1))
	if rival.Code != http.StatusConflict {
		t.Fatalf("rival hold: status %d, want 409", rival.Code)
	}

	w := doRequestWithCart(t, r, http.MethodPost,
		"/api/v1/storefront/stores/"+store.Slug+"/checkout",
		checkoutBody(variantID, 1, "30.00"), cart)
	if w.Code != http.StatusCreated {
		t.Fatalf("checkout by the holding cart: status %d body=%s", w.Code, w.Body.String())
	}

	if got := stockOnHand(t, db, variantID); got != 0 {
		t.Fatalf("on-hand after the held checkout = %d, want 0", got)
	}

	// The hold is consumed, not left behind blocking future sales.
	var live int64
	if err := db.Raw(`SELECT count(*) FROM stock_holds WHERE cart_token = ? AND committed_at IS NULL`,
		cart).Scan(&live).Error; err != nil {
		t.Fatalf("count holds: %v", err)
	}
	if live != 0 {
		t.Fatalf("live holds after checkout = %d, want 0", live)
	}
}

func TestCartHolds_RejectsAnUnknownVariant(t *testing.T) {
	r, _, store := setupCheckoutRouter(t)

	w := doRequest(t, r, http.MethodPost, holdsURL(store), holdBody(uuid.NewString(), 1))
	if w.Code != http.StatusConflict {
		t.Fatalf("hold on an unknown variant: status %d, want 409; body=%s", w.Code, w.Body.String())
	}
}

func TestCartHolds_RejectsANonPositiveQuantity(t *testing.T) {
	r, db, store := setupCheckoutRouter(t)
	variantID := seedStockedVariant(t, db, store, 5)

	w := doRequest(t, r, http.MethodPost, holdsURL(store), holdBody(variantID, 0))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("hold of 0 units: status %d, want 400; body=%s", w.Code, w.Body.String())
	}
}

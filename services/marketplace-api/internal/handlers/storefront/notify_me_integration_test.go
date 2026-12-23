//go:build integration

package storefront_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/email"
	"github.com/mark8ly/marketplace-api/internal/giftcard"
	"github.com/mark8ly/marketplace-api/internal/handlers/storefront"
	"github.com/mark8ly/marketplace-api/internal/notifyme"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// notifyFixture is one published product with a sold-out and an in-stock
// variant, plus a variant of another product in the same store.
type notifyFixture struct {
	db           *gorm.DB
	store        *stores.Store
	productID    string
	handle       string
	soldOut      string
	inStock      string
	otherVariant string
	warehouse    string
}

func newNotifyFixture(t *testing.T) notifyFixture {
	t.Helper()
	db := testdb.NewTx(t)
	tenantID, storeID := uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	var slug string
	require.NoError(t, db.Raw(`SELECT slug FROM stores WHERE id = ?`, storeID).Row().Scan(&slug))
	f := notifyFixture{
		db:    db,
		store: &stores.Store{ID: storeID.String(), TenantID: tenantID.String(), Slug: slug, Name: "Test Store"},
	}
	f.warehouse = ensureTestWarehouse(t, db, f.store.TenantID, f.store.ID)
	f.productID, f.handle = f.seedProduct(t, "Linen Shirt")
	f.soldOut = f.seedVariant(t, f.productID, 0, "L")
	f.inStock = f.seedVariant(t, f.productID, 4, "M")
	other, _ := f.seedProduct(t, "Other Thing")
	f.otherVariant = f.seedVariant(t, other, 0, "")
	return f
}

func (f notifyFixture) seedProduct(t *testing.T, title string) (id, handle string) {
	t.Helper()
	id, handle = uuid.NewString(), "p-"+uuid.NewString()[:8]
	require.NoError(t, f.db.Exec(
		`INSERT INTO products (id, tenant_id, store_id, title, handle, status, vendor_id, published_at)
		 VALUES (?, ?, ?, ?, ?, 'active', ?, now() - interval '1 hour')`,
		id, f.store.TenantID, f.store.ID, title, handle, uuid.NewString()).Error)
	return id, handle
}

// seedVariant adds a variant with qty in stock; size, when set, becomes a
// "Size" option value on it.
func (f notifyFixture) seedVariant(t *testing.T, productID string, qty int, size string) string {
	t.Helper()
	id := uuid.NewString()
	require.NoError(t, f.db.Exec(
		`INSERT INTO product_variants (id, product_id, store_id, sku, price, currency_code)
		 VALUES (?, ?, ?, ?, 25.00, 'EUR')`, id, productID, f.store.ID, "SKU-"+uuid.NewString()[:8]).Error)
	require.NoError(t, f.db.Exec(
		`INSERT INTO variant_stock (variant_id, location_id, quantity, updated_at) VALUES (?, ?, ?, now())`,
		id, f.warehouse, qty).Error)
	if size != "" {
		var optID string
		if err := f.db.Raw(`SELECT id::text FROM product_options WHERE product_id = ? AND name = 'Size'`, productID).Row().Scan(&optID); err != nil {
			optID = uuid.NewString()
			require.NoError(t, f.db.Exec(`INSERT INTO product_options (id, product_id, name) VALUES (?, ?, 'Size')`, optID, productID).Error)
		}
		valID := uuid.NewString()
		require.NoError(t, f.db.Exec(`INSERT INTO product_option_values (id, option_id, value) VALUES (?, ?, ?)`, valID, optID, size).Error)
		require.NoError(t, f.db.Exec(`INSERT INTO variant_option_values (variant_id, option_value_id) VALUES (?, ?)`, id, valID).Error)
	}
	return id
}

func (f notifyFixture) setStock(t *testing.T, variantID string, qty int) {
	t.Helper()
	require.NoError(t, f.db.Exec(`UPDATE variant_stock SET quantity = ? WHERE variant_id = ?`, qty, variantID).Error)
}

func (f notifyFixture) subscribe(t *testing.T, body string) (int, string) {
	t.Helper()
	h := storefront.NewNotifyMeHandler(notifyme.NewRepository(f.db), product.NewRepository(f.db), slog.New(slog.NewTextHandler(io.Discard, nil)))
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "handle", Value: f.handle}}
	c.Set("store", f.store)
	h.SubscribeWeb(c)
	return w.Code, w.Body.String()
}

func (f notifyFixture) pending(t *testing.T) int64 {
	t.Helper()
	var n int64
	require.NoError(t, f.db.Raw(
		`SELECT count(*) FROM product_notify_subscriptions WHERE store_id = ? AND notified_at IS NULL`, f.store.ID).Scan(&n).Error)
	return n
}

func TestIntegration_NotifyMeSubscribe(t *testing.T) {
	f := newNotifyFixture(t)

	code, body := f.subscribe(t, `{"email":"shopper@example.com","variant_id":"`+f.soldOut+`"}`)
	require.Equal(t, http.StatusOK, code, body)
	require.JSONEq(t, `{"subscribed":true}`, body)

	var row notifyme.ProductNotifySubscription
	require.NoError(t, f.db.First(&row, "store_id = ?", f.store.ID).Error)
	require.Equal(t, "shopper@example.com", row.Email)
	require.Nil(t, row.CustomerID, "a guest signup carries no customer")
	require.NotNil(t, row.VariantID)
	require.Equal(t, f.soldOut, row.VariantID.String())
	require.Equal(t, notifyme.TypeBackInStock, row.NotifyType)

	t.Run("a repeat, in any case, is the same signup", func(t *testing.T) {
		code, body := f.subscribe(t, `{"email":"Shopper@Example.com","variant_id":"`+f.soldOut+`"}`)
		require.Equal(t, http.StatusOK, code, body)
		require.JSONEq(t, `{"subscribed":true}`, body)
		require.EqualValues(t, 1, f.pending(t))
	})

	t.Run("an in-stock variant is refused", func(t *testing.T) {
		code, body := f.subscribe(t, `{"email":"shopper@example.com","variant_id":"`+f.inStock+`"}`)
		require.Equal(t, http.StatusUnprocessableEntity, code)
		require.Contains(t, body, "This is in stock — you can order it now.")
	})

	t.Run("another product's variant is refused", func(t *testing.T) {
		code, body := f.subscribe(t, `{"email":"shopper@example.com","variant_id":"`+f.otherVariant+`"}`)
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body, "That option isn't available for this product.")
	})

	t.Run("a bad email is refused", func(t *testing.T) {
		for _, bad := range []string{"", "not-an-email", "a@b", "Name <x@example.com>", "x@example.com\nBcc: y@example.com"} {
			code, body := f.subscribe(t, `{"email":`+jsonString(bad)+`,"variant_id":"`+f.soldOut+`"}`)
			require.Equal(t, http.StatusBadRequest, code, bad)
			require.Contains(t, body, "Enter a valid email address.", bad)
		}
	})

	t.Run("several variants need one chosen", func(t *testing.T) {
		code, body := f.subscribe(t, `{"email":"shopper@example.com"}`)
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body, "Choose an option first.")
	})

	require.EqualValues(t, 1, f.pending(t), "no refused call stored anything")
}

func jsonString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}

// fakeSender records what would have been sent.
type fakeSender struct {
	sent []email.Message
	fail error
}

func (s *fakeSender) Send(_ context.Context, m email.Message) error {
	if s.fail != nil {
		return s.fail
	}
	s.sent = append(s.sent, m)
	return nil
}

type fixedTheme struct{}

func (fixedTheme) LoadTheme(context.Context, uuid.UUID) (giftcard.GiftCardEmailTheme, string, error) {
	return giftcard.GiftCardEmailTheme{StoreName: "Test Store", StoreSlug: "test-store"}, "https://shop.example.com", nil
}

func TestIntegration_BackInStockSweep(t *testing.T) {
	f := newNotifyFixture(t)
	code, body := f.subscribe(t, `{"email":"shopper@example.com","variant_id":"`+f.soldOut+`"}`)
	require.Equal(t, http.StatusOK, code, body)

	sender := &fakeSender{}
	sweep := notifyme.NewSweeper(f.db, sender, "noreply@example.com", fixedTheme{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	n, err := sweep.Run(ctx)
	require.NoError(t, err)
	require.Zero(t, n, "still sold out: nothing is sent")
	require.Empty(t, sender.sent)

	f.setStock(t, f.soldOut, 3)
	n, err = sweep.Run(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Len(t, sender.sent, 1)
	msg := sender.sent[0]
	require.Equal(t, "shopper@example.com", msg.To)
	require.Equal(t, "Linen Shirt is back in stock", msg.Subject)
	require.Contains(t, msg.HTMLBody, "Size: L")
	require.Contains(t, msg.HTMLBody, "25.00 EUR")
	require.Contains(t, msg.HTMLBody, "https://shop.example.com/products/"+f.handle)
	require.Contains(t, msg.TextBody, "We won't email you about it again.")
	require.Zero(t, f.pending(t), "the signup is marked notified")

	n, err = sweep.Run(ctx)
	require.NoError(t, err)
	require.Zero(t, n, "a second sweep sends nothing")
	require.Len(t, sender.sent, 1)
}

func TestIntegration_BackInStockSweep_SkipsUnpublishedProduct(t *testing.T) {
	f := newNotifyFixture(t)
	code, body := f.subscribe(t, `{"email":"shopper@example.com","variant_id":"`+f.soldOut+`"}`)
	require.Equal(t, http.StatusOK, code, body)
	require.NoError(t, f.db.Exec(`UPDATE products SET status = 'draft' WHERE id = ?`, f.productID).Error)
	f.setStock(t, f.soldOut, 3)

	sender := &fakeSender{}
	n, err := notifyme.NewSweeper(f.db, sender, "noreply@example.com", fixedTheme{}, slog.New(slog.NewTextHandler(io.Discard, nil))).Run(context.Background())
	require.NoError(t, err)
	require.Zero(t, n)
	require.Empty(t, sender.sent)
	require.EqualValues(t, 1, f.pending(t), "kept for when the product is published again")
}

func TestIntegration_BackInStockSweep_SendFailureStaysPending(t *testing.T) {
	f := newNotifyFixture(t)
	code, body := f.subscribe(t, `{"email":"shopper@example.com","variant_id":"`+f.soldOut+`"}`)
	require.Equal(t, http.StatusOK, code, body)
	f.setStock(t, f.soldOut, 3)

	sender := &fakeSender{fail: errors.New("provider down")}
	sweep := notifyme.NewSweeper(f.db, sender, "noreply@example.com", fixedTheme{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	n, err := sweep.Run(context.Background())
	require.NoError(t, err)
	require.Zero(t, n)
	require.EqualValues(t, 1, f.pending(t), "a failed send is retried next run")

	sender.fail = nil
	n, err = sweep.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, n)
}

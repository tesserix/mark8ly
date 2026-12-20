package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/internal/subscription/keepstore"
)

type fakeKeepStore struct {
	out keepstore.Output
	err error
	got *keepstore.Input
}

func (f *fakeKeepStore) Start(_ context.Context, in keepstore.Input) (keepstore.Output, error) {
	f.got = &in
	return f.out, f.err
}

func postKeepStore(t *testing.T, fake *fakeKeepStore, body any) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("tenant_id", "11111111-1111-1111-1111-111111111111")
		c.Set("user_email", "owner@example.test")
		c.Next()
	})
	r.POST("/admin/stores/:storeId/subscription/keep-store", admin.NewKeepStoreHandler(fake, testAdminOrigin, nil).Start)

	raw, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost,
		"/admin/stores/33333333-3333-3333-3333-333333333333/subscription/keep-store", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// testAdminOrigin stands in for ADMIN_BASE_URL_TEMPLATE resolved with the slug.
func testAdminOrigin(context.Context, uuid.UUID, uuid.UUID) string {
	return "https://admin.example.test"
}

func keepStoreBody(period string) map[string]any {
	return map[string]any{
		"period":      period,
		"success_url": "https://admin.example.test/settings/billing?keep_store=done",
		"cancel_url":  "https://admin.example.test/settings/billing",
	}
}

func TestKeepStore_Valid_ReturnsURLAndKind(t *testing.T) {
	fake := &fakeKeepStore{out: keepstore.Output{URL: "https://checkout.test/aaaa", Kind: "checkout"}}
	w := postKeepStore(t, fake, keepStoreBody("annual"))

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "https://checkout.test/aaaa", resp["url"])
	assert.Equal(t, "checkout", resp["kind"])

	require.NotNil(t, fake.got)
	assert.Equal(t, subscription.PeriodAnnual, fake.got.Period)
	assert.Equal(t, "owner@example.test", fake.got.Email)
	assert.Equal(t, "33333333-3333-3333-3333-333333333333", fake.got.StoreID.String())
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", fake.got.TenantID.String())
	assert.Equal(t, "https://admin.example.test/settings/billing", fake.got.CancelURL)
	assert.False(t, fake.got.Now.IsZero())
}

func TestKeepStore_BadPeriod_400(t *testing.T) {
	fake := &fakeKeepStore{}
	w := postKeepStore(t, fake, keepStoreBody("weekly"))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Nil(t, fake.got)
}

func TestKeepStore_CurrencyMissing_409(t *testing.T) {
	w := postKeepStore(t, &fakeKeepStore{err: keepstore.ErrBillingCurrencyMissing}, keepStoreBody("monthly"))
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"billing_currency_missing"`)
}

func TestKeepStore_NotEligible_409(t *testing.T) {
	w := postKeepStore(t, &fakeKeepStore{err: keepstore.ErrNotEligible}, keepStoreBody("monthly"))
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"not_eligible"`)
}

// #1436: no price in the store's currency is refused, never billed in USD.
func TestKeepStore_RestoreFirst_409(t *testing.T) {
	w := postKeepStore(t, &fakeKeepStore{err: keepstore.ErrRestoreFirst}, keepStoreBody("monthly"))
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"restore_first"`)
	assert.Contains(t, w.Body.String(), "restore your subscription")
}

func TestKeepStore_CurrencyNotAvailable_409(t *testing.T) {
	err := fmt.Errorf("keepstore: resolve price: %w", billingstripe.ErrCurrencyNotAvailable)
	w := postKeepStore(t, &fakeKeepStore{err: err}, keepStoreBody("monthly"))
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"currency_not_available"`)
	assert.Contains(t, w.Body.String(), `"message":`, "the admin toast shows the server's message")
}

// #1436: Stripe redirects the merchant to these URLs, so only the store's own
// admin origin is accepted.
func TestKeepStore_RejectsURLsOffTheAdminOrigin(t *testing.T) {
	for name, urls := range map[string][2]string{
		"other host":    {"https://evil.example.test/settings/billing", "https://admin.example.test/settings/billing"},
		"cancel host":   {"https://admin.example.test/settings/billing", "https://evil.example.test/"},
		"http":          {"http://admin.example.test/settings/billing", "https://admin.example.test/settings/billing"},
		"lookalike":     {"https://admin.example.test.evil.test/x", "https://admin.example.test/x"},
		"userinfo":      {"https://admin.example.test@evil.test/x", "https://admin.example.test/x"},
		"relative":      {"/settings/billing", "https://admin.example.test/x"},
		"javascript":    {"javascript:alert(1)", "https://admin.example.test/x"},
		"protocol-rel.": {"//evil.example.test/x", "https://admin.example.test/x"},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeKeepStore{}
			w := postKeepStore(t, fake, map[string]any{"period": "monthly", "success_url": urls[0], "cancel_url": urls[1]})
			assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			assert.Nil(t, fake.got, "the service must not be reached")
		})
	}
}

//go:build integration

package admin_test

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func TestTenantCredentialUpdateScope(t *testing.T) {
	db := testdb.NewDB(t, "payment_gateway_configs", "stores")
	key := make([]byte, 32)
	rand.Read(key)
	enc, err := crypto.NewAESEncryptor(key)
	if err != nil {
		t.Fatal(err)
	}
	h := newPaymentHandler(t, db, carriersecrets.NewInlineStore(enc))
	a, storeA, tenantA := paymentRouter(t, db, h)
	b, storeB, tenantB := paymentRouter(t, db, h)
	if tenantA == tenantB {
		t.Fatal("expected distinct tenant fixtures")
	}
	path := func(store string) string { return "/admin/stores/" + store + "/settings/payments/razorpay" }
	body := func(secret string) string {
		raw, _ := json.Marshal(map[string]any{"api_key": "rzp_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:14], "secret_key": secret, "mode": "test", "is_active": true})
		return string(raw)
	}
	first, second := strings.ReplaceAll(uuid.NewString(), "-", "")[:24], strings.ReplaceAll(uuid.NewString(), "-", "")[:24]
	for _, save := range []struct {
		handler       *gin.Engine
		store, secret string
	}{{a, storeA, first}, {b, storeB, second}, {a, storeA, second}} {
		w := doPaymentJSON(t, save.handler, http.MethodPut, path(save.store), body(save.secret))
		if w.Code >= 300 || strings.Contains(w.Body.String(), save.secret) {
			t.Fatalf("save or redaction failed: HTTP %d", w.Code)
		}
	}
	beforeA, beforeB := loadPaymentRow(t, db, storeA), loadPaymentRow(t, db, storeB)
	if beforeA.SecretKeyEncrypted == beforeB.SecretKeyEncrypted {
		t.Fatal("ciphertexts reused")
	}
	for _, row := range []paymentRow{beforeA, beforeB} {
		plain, e := enc.Decrypt(row.SecretKeyEncrypted)
		if e != nil || plain != second || !strings.HasPrefix(row.APIKeyEncrypted, "aes:") {
			t.Fatal("incorrect encrypted credential")
		}
	}
	if w := doPaymentJSON(t, a, http.MethodPut, path(storeB), body(first)); w.Code < 400 {
		t.Fatal("accepted a different store in the route")
	}
	if loadPaymentRow(t, db, storeA) != beforeA || loadPaymentRow(t, db, storeB) != beforeB {
		t.Fatal("cross-store request mutated a credential")
	}
	// A stale credential row with a different owner must never be updated.
	if err := db.Exec("UPDATE payment_gateway_configs SET tenant_id=? WHERE store_id=?", tenantB, storeA).Error; err != nil {
		t.Fatal(err)
	}
	if w := doPaymentJSON(t, a, http.MethodPut, path(storeA), body(first)); w.Code < 400 {
		t.Fatal("overwrote another tenant's row")
	}
	if loadPaymentRow(t, db, storeA) != beforeA {
		t.Fatal("foreign credential mutated")
	}
}

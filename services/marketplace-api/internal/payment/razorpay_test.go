package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestRazorpayRefund_SendsIdempotencyHeaderAndNotes(t *testing.T) {
	var gotKey string
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Refund-Idempotency")
		var readErr error
		// Swallowing this made a read failure look like an assertion failure
		// on the body below (#169). t.Errorf is safe from a handler
		// goroutine; t.Fatalf is not.
		if body, readErr = io.ReadAll(r.Body); readErr != nil {
			t.Errorf("read request body: %v", readErr)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"rfnd_1","status":"processed","amount":5000}`))
	}))
	defer srv.Close()

	g := NewRazorpayGateway("key", "secret", "test")
	g.baseURL = srv.URL

	_, err := g.RefundPayment(context.Background(), RefundInput{
		ProviderPaymentID: "pay_1",
		Amount:            decimal.NewFromInt(50),
		CurrencyCode:      "INR",
		Reason:            "cancelled",
		IdempotencyKey:    "refund_ord9_cancel",
	})
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if gotKey != "refund_ord9_cancel" {
		t.Fatalf("X-Refund-Idempotency header = %q, want %q", gotKey, "refund_ord9_cancel")
	}
	if !strings.Contains(string(body), `"reason":"cancelled"`) {
		t.Fatalf("reason not in notes: %s", body)
	}
}

func TestRazorpayVerifyWebhook_SetsProviderPaymentID(t *testing.T) {
	secret := "secret"
	payload := []byte(`{"event":"payment.captured","payload":{"payment":{"entity":{"id":"pay_123","order_id":"order_9","amount":5000,"currency":"INR","method":"upi","notes":{"order_id":"11111111-1111-1111-1111-111111111111"}}}}}`)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	signature := hex.EncodeToString(mac.Sum(nil))

	g := NewRazorpayGateway("key", secret, "test")

	evt, err := g.VerifyWebhook(context.Background(), payload, signature)
	if err != nil {
		t.Fatalf("verify webhook: %v", err)
	}
	if evt.ProviderPaymentID != "pay_123" {
		t.Fatalf("ProviderPaymentID = %q, want %q", evt.ProviderPaymentID, "pay_123")
	}
}

func TestRazorpayCheckKeys_OK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		if r.Method != http.MethodGet || r.URL.Path != "/v1/payments" || r.URL.Query().Get("count") != "1" ||
			user != "rzp_test_aaaaaaaaaaaaaa" || pass != "ssssssssssssssssssssssss" {
			t.Errorf("unexpected request %s %s user=%s", r.Method, r.URL, user)
		}
		w.Write([]byte(`{"entity":"collection","count":0,"items":[]}`))
	}))
	defer srv.Close()
	g := NewRazorpayGateway("rzp_test_aaaaaaaaaaaaaa", "ssssssssssssssssssssssss", "test")
	g.baseURL = srv.URL
	if err := g.CheckKeys(context.Background()); err != nil {
		t.Fatalf("CheckKeys = %v", err)
	}
}

func TestRazorpayCheckKeys_Rejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	g := NewRazorpayGateway("rzp_test_aaaaaaaaaaaaaa", "wrong", "test")
	g.baseURL = srv.URL
	if err := g.CheckKeys(context.Background()); !errors.Is(err, ErrKeysRejected) {
		t.Fatalf("CheckKeys = %v, want ErrKeysRejected", err)
	}
}

func TestRazorpayCheckKeys_Unavailable(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer down.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer slow.Close()
	for _, url := range []string{down.URL, slow.URL} {
		g := NewRazorpayGateway("rzp_test_aaaaaaaaaaaaaa", "ssssssssssssssssssssssss", "test")
		g.baseURL = url
		g.client.Timeout = 50 * time.Millisecond
		if err := g.CheckKeys(context.Background()); !errors.Is(err, ErrProviderUnavailable) {
			t.Fatalf("%s: CheckKeys = %v, want ErrProviderUnavailable", url, err)
		}
	}
}

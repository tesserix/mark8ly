package payment

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/shopspring/decimal"
)

type seenRequest struct {
	path, account, user, body string
}

// recordingStripe answers every call with a minimal success body and keeps
// what each request carried.
func recordingStripe(t *testing.T) (*httptest.Server, func() []seenRequest) {
	t.Helper()
	var mu sync.Mutex
	var seen []seenRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, _ := r.BasicAuth()
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, seenRequest{r.URL.Path, r.Header.Get("Stripe-Account"), user, string(b)})
		mu.Unlock()
		_, _ = w.Write([]byte(`{"id":"x_1","status":"succeeded","client_secret":"cs","url":"https://checkout.stripe.test/x"}`))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []seenRequest { mu.Lock(); defer mu.Unlock(); return append([]seenRequest(nil), seen...) }
}

func exerciseAll(t *testing.T, g *StripeGateway) {
	t.Helper()
	ctx := context.Background()
	amt := decimal.NewFromInt(25)
	_, _ = g.CreateIntent(ctx, CreateIntentInput{OrderID: "o1", Amount: amt, CurrencyCode: "AUD"})
	_, _ = g.CreateCheckoutSession(ctx, CreateCheckoutSessionInput{ReferenceID: "o1", Amount: amt, CurrencyCode: "AUD", SuccessURL: "https://s", CancelURL: "https://c"})
	_, _ = g.CapturePayment(ctx, "pi_1")
	_, _ = g.RefundPayment(ctx, RefundInput{ProviderPaymentID: "pi_1", Amount: amt, CurrencyCode: "AUD", IdempotencyKey: "r1"})
}

func TestStripeConnect_SendsAccountHeaderOnEveryCall(t *testing.T) {
	srv, seen := recordingStripe(t)
	g := NewStripeConnectGateway("sk_test_platform", "acct_123", "test")
	g.baseURL = srv.URL
	exerciseAll(t, g)
	got := seen()
	if len(got) != 4 {
		t.Fatalf("calls = %d, want 4", len(got))
	}
	for _, r := range got {
		if r.account != "acct_123" || r.user != "sk_test_platform" {
			t.Errorf("%s: Stripe-Account=%q auth=%q", r.path, r.account, r.user)
		}
	}
}

// Mark8ly takes no cut of sales: no request may carry an application fee or
// move money to another account.
func TestStripeConnect_NeverSendsApplicationFee(t *testing.T) {
	srv, seen := recordingStripe(t)
	g := NewStripeConnectGateway("sk_test_platform", "acct_123", "test")
	g.baseURL = srv.URL
	exerciseAll(t, g)
	for _, r := range seen() {
		for _, banned := range []string{"application_fee", "transfer_data", "on_behalf_of"} {
			if strings.Contains(r.body, banned) {
				t.Errorf("%s sent %s: %s", r.path, banned, r.body)
			}
		}
	}
}

func TestStripeKeyGateway_SendsNoAccountHeader(t *testing.T) {
	srv, seen := recordingStripe(t)
	g := NewStripeGateway("sk_test_seller", "", "test")
	g.baseURL = srv.URL
	exerciseAll(t, g)
	for _, r := range seen() {
		if r.account != "" || r.user != "sk_test_seller" {
			t.Errorf("%s: Stripe-Account=%q auth=%q", r.path, r.account, r.user)
		}
	}
}

// Wallets and local methods show where Stripe supports them, on the
// PaymentIntent path as on hosted Checkout.
func TestStripeCreateIntent_AutomaticPaymentMethods(t *testing.T) {
	srv, seen := recordingStripe(t)
	g := NewStripeGateway("sk_test_seller", "", "test")
	g.baseURL = srv.URL
	_, _ = g.CreateIntent(context.Background(), CreateIntentInput{OrderID: "o1", Amount: decimal.NewFromInt(10), CurrencyCode: "AUD"})
	body := seen()[0].body
	if !strings.Contains(body, "automatic_payment_methods%5Benabled%5D=true") || strings.Contains(body, "payment_method_types") {
		t.Fatalf("intent form = %s", body)
	}
}

func TestNewGatewayForConfig_PicksConnectForStripeAccount(t *testing.T) {
	g, err := NewGatewayForConfig("stripe", "", "", "live", "acct_9", "sk_live_platform")
	if err != nil {
		t.Fatal(err)
	}
	if sg := g.(*StripeGateway); sg.accountID != "acct_9" || sg.apiKey != "sk_live_platform" {
		t.Fatalf("got account=%q key=%q", sg.accountID, sg.apiKey)
	}
	g, _ = NewGatewayForConfig("stripe", "sk_live_seller", "", "live", "", "sk_live_platform")
	if sg := g.(*StripeGateway); sg.accountID != "" || sg.apiKey != "sk_live_seller" {
		t.Fatalf("key row got account=%q key=%q", sg.accountID, sg.apiKey)
	}
	if _, err := NewGatewayForConfig("stripe", "", "", "live", "acct_9", ""); err == nil {
		t.Fatal("a Connect row without the platform key must not build a gateway")
	}
}

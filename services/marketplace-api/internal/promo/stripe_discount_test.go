package promo_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	billingstripe "github.com/mark8ly/marketplace-api/internal/billing/stripe"
	"github.com/mark8ly/marketplace-api/internal/promo"
)

// fakeStripeSub serves one subscription whose discounts array is `discounts`
// (raw JSON) and counts update POSTs. Local httptest only, no network.
func fakeStripeSub(t *testing.T, subID, discounts string) (*billingstripe.Client, *int) {
	t.Helper()
	posts := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/subscriptions/"+subID {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Method == http.MethodPost {
			*posts++
		}
		_, _ = fmt.Fprintf(w, `{"id":%q,"status":"active","discounts":%s}`, subID, discounts)
	}))
	t.Cleanup(srv.Close)
	c := billingstripe.New("sk_test_x")
	c.SetBaseURLForTesting(srv.URL)
	return c, posts
}

// A "once" coupon is stored as one month locally, but Stripe applies it to
// the next invoice whenever that is. The Stripe subscription is the record
// of what is still discounted, so a discount already there refuses another.
func TestApplyPromo_RefusedWhenStripeAlreadyCarriesADiscount(t *testing.T) {
	c, posts := fakeStripeSub(t, "sub_1",
		`[{"object":"discount","id":"di_1","coupon":{"id":"co_once","object":"coupon","valid":true}}]`)
	repo := &stubRepo{code: winBackRow()}
	svc := promo.NewService(nil, repo, c, nil)
	in := validateInput()
	in.StripeSubscriptionID = "sub_1"

	out, err := svc.ApplyPromo(context.Background(), in)
	if !errors.Is(err, promo.ErrInvalidOrExpired) {
		t.Fatalf("err = %v, want ErrInvalidOrExpired", err)
	}
	if out.RejectReason != promo.RejectReasonDiscountAlreadyActive {
		t.Errorf("RejectReason = %q, want %q", out.RejectReason, promo.RejectReasonDiscountAlreadyActive)
	}
	if *posts != 0 || repo.writeCalls != 0 {
		t.Errorf("refused apply wrote: %d stripe updates, %d rows", *posts, repo.writeCalls)
	}
}

func TestApplyPromo_AttachesWhenStripeCarriesNoDiscount(t *testing.T) {
	c, posts := fakeStripeSub(t, "sub_1", `[]`)
	repo := &stubRepo{code: winBackRow()}
	svc := promo.NewService(nil, repo, c, nil)
	in := validateInput()
	in.StripeSubscriptionID = "sub_1"

	if _, err := svc.ApplyPromo(context.Background(), in); err != nil {
		t.Fatalf("ApplyPromo: %v", err)
	}
	if *posts != 1 {
		t.Errorf("stripe updates = %d, want 1", *posts)
	}
}

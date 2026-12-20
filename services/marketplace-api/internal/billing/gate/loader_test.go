package gate_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/mark8ly/marketplace-api/internal/billing/gate"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

type fakeReader struct {
	sub   *subscription.StoreSubscription
	err   error
	calls int
}

func (f *fakeReader) GetByStoreID(context.Context, uuid.UUID, uuid.UUID) (*subscription.StoreSubscription, error) {
	f.calls++
	return f.sub, f.err
}

func TestLoader_CachesWithinTTLAndRefreshesAfter(t *testing.T) {
	clock := now
	r := &fakeReader{sub: &subscription.StoreSubscription{Status: subscription.StatusExpired}}
	l := gate.NewLoader(r, 30*time.Second, func() time.Time { return clock })
	tenant, store := uuid.New(), uuid.New()

	g, err := l.Gate(context.Background(), tenant, store)
	if err != nil || g.AcceptsOrders {
		t.Fatalf("expired store must not accept orders, got %+v err %v", g, err)
	}
	r.sub = &subscription.StoreSubscription{Status: subscription.StatusActive}
	clock = clock.Add(10 * time.Second)
	if g, _ = l.Gate(context.Background(), tenant, store); g.AcceptsOrders || r.calls != 1 {
		t.Fatalf("within ttl the cached verdict stands, calls=%d gate=%+v", r.calls, g)
	}
	clock = clock.Add(30 * time.Second)
	if g, _ = l.Gate(context.Background(), tenant, store); !g.AcceptsOrders || r.calls != 2 {
		t.Fatalf("after ttl a paid store must reopen, calls=%d gate=%+v", r.calls, g)
	}
}

func TestLoader_MissingSubscriptionIsOpenAndErrorsAreNotCached(t *testing.T) {
	r := &fakeReader{sub: nil, err: apperrors.NotFound("subscription")}
	l := gate.NewLoader(r, time.Minute, func() time.Time { return now })
	if g, err := l.Gate(context.Background(), uuid.New(), uuid.New()); err != nil || !g.AcceptsOrders {
		t.Fatalf("a store with no subscription row is not gated, got %+v err %v", g, err)
	}

	boom := errors.New("db down")
	r = &fakeReader{err: boom}
	l = gate.NewLoader(r, time.Minute, func() time.Time { return now })
	tenant, store := uuid.New(), uuid.New()
	if _, err := l.Gate(context.Background(), tenant, store); !errors.Is(err, boom) {
		t.Fatalf("lookup failure must surface, got %v", err)
	}
	l.Gate(context.Background(), tenant, store)
	if r.calls != 2 {
		t.Fatalf("a failure must not be cached, calls=%d", r.calls)
	}
}

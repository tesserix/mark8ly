package gate

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/billing/trial"
	"github.com/mark8ly/marketplace-api/internal/subscription"
	"github.com/mark8ly/marketplace-api/pkg/apperrors"
)

// SubscriptionReader is the read the loader needs from the subscription store.
type SubscriptionReader interface {
	GetByStoreID(ctx context.Context, tenantID, storeID uuid.UUID) (*subscription.StoreSubscription, error)
}

// Loader resolves a store's Gate per request with a short TTL cache, so the
// storefront hot path does not hit Postgres on every call. A paid-up store
// reopens within one TTL of the subscription turning active.
type Loader struct {
	reader SubscriptionReader
	ttl    time.Duration
	clock  func() time.Time

	mu    sync.Mutex
	cache map[uuid.UUID]cached
}

type cached struct {
	gate    Gate
	expires time.Time
}

func NewLoader(r SubscriptionReader, ttl time.Duration, clock func() time.Time) *Loader {
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &Loader{reader: r, ttl: ttl, clock: clock, cache: map[uuid.UUID]cached{}}
}

// Gate returns the store's gate. A store with no subscription row is not
// gated. Lookup errors are returned uncached so the caller picks the failure mode.
func (l *Loader) Gate(ctx context.Context, tenantID, storeID uuid.UUID) (Gate, error) {
	now := l.clock()
	l.mu.Lock()
	if c, ok := l.cache[storeID]; ok && now.Before(c.expires) {
		l.mu.Unlock()
		return c.gate, nil
	}
	l.mu.Unlock()

	sub, err := l.reader.GetByStoreID(ctx, tenantID, storeID)
	if err != nil {
		var ae *apperrors.Error
		if errors.As(err, &ae) && ae.Code == apperrors.CodeNotFound {
			return Gate{Phase: PhaseOK, AcceptsOrders: true}, nil
		}
		return Gate{}, err
	}
	g := Compute(sub.Status, trial.EndsAt(*sub), sub.HasDefaultPaymentMethod, now)

	l.mu.Lock()
	l.cache[storeID] = cached{gate: g, expires: now.Add(l.ttl)}
	l.mu.Unlock()
	return g, nil
}

// RepoReader adapts the subscription repository to SubscriptionReader.
type RepoReader struct {
	DB   *gorm.DB
	Repo subscription.Repository
}

func (r RepoReader) GetByStoreID(ctx context.Context, tenantID, storeID uuid.UUID) (*subscription.StoreSubscription, error) {
	return r.Repo.GetByStoreID(ctx, r.DB, tenantID, storeID)
}

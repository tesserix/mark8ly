package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

// State contains pseudonymous quota state only; Expires is a DynamoDB TTL.
type State struct {
	Version string  `json:"version"`
	Tokens  float64 `json:"tokens"`
	Last    int64   `json:"last"`
	Events  []int64 `json:"events,omitempty"`
	Expires int64   `json:"expires"`
}

// Store must implement strongly consistent reads and atomic version-conditional writes.
type Store interface {
	Load(context.Context, string) (State, error)
	Save(context.Context, string, string, State) (bool, error)
}

type Shared struct {
	store Store
	now   func() time.Time
}

func NewShared(store Store) *Shared { return &Shared{store: store, now: time.Now} }

var shared atomic.Pointer[Shared]

// InstallShared is called once at startup, before constructing any HTTP engines.
func InstallShared(limiter *Shared) { shared.Store(limiter) }

var errQuotaUnavailable = errors.New("quota store unavailable")

const quotaDeadline = 300 * time.Millisecond

func (s *Shared) update(ctx context.Context, scope, identity string, transition func(State, time.Time) (State, bool, time.Duration)) (bool, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, quotaDeadline)
	defer cancel()
	digest := sha256.Sum256([]byte(scope + "\x00" + identity))
	key := hex.EncodeToString(digest[:])
	for range 16 {
		if ctx.Err() != nil {
			return false, time.Second, errQuotaUnavailable
		}
		old, err := s.store.Load(ctx, key)
		if err != nil {
			return false, time.Second, errQuotaUnavailable
		}
		now := s.now()
		current := old
		if current.Expires <= now.Unix() {
			current = State{}
		}
		next, allowed, retry := transition(current, now)
		if !allowed {
			return false, retry, nil
		}
		next.Version = uuid.NewString()
		saved, err := s.store.Save(ctx, key, old.Version, next)
		if err != nil {
			return false, time.Second, errQuotaUnavailable
		}
		if saved {
			return true, 0, nil
		}
	}
	return false, time.Second, errQuotaUnavailable
}

func (s *Shared) Token(ctx context.Context, scope, identity string, rps float64, burst int) (bool, time.Duration, error) {
	if rps <= 0 || math.IsNaN(rps) || math.IsInf(rps, 0) || burst < 1 {
		return false, time.Second, errQuotaUnavailable
	}
	return s.update(ctx, "token:"+scope, identity, func(state State, now time.Time) (State, bool, time.Duration) {
		tokens := float64(burst)
		if state.Version != "" {
			tokens = math.Min(float64(burst), state.Tokens+math.Max(0, float64(now.UnixMilli()-state.Last)/1000)*rps)
		}
		if tokens < 1 {
			return state, false, time.Duration(math.Ceil((1-tokens)/rps*1000)) * time.Millisecond
		}
		state.Tokens = tokens - 1
		state.Last = max(state.Last, now.UnixMilli())
		state.Expires = time.UnixMilli(state.Last).Add(max(time.Minute, time.Duration(math.Ceil(float64(burst)/rps))*time.Second)).Unix() + 1
		return state, true, 0
	})
}

func (s *Shared) Window(ctx context.Context, scope, identity string, duration time.Duration, limit int) (bool, time.Duration, error) {
	if duration <= 0 || limit < 1 {
		return false, time.Second, errQuotaUnavailable
	}
	return s.update(ctx, "window:"+scope, identity, func(state State, now time.Time) (State, bool, time.Duration) {
		cutoff := now.Add(-duration).UnixMilli()
		fresh := make([]int64, 0, len(state.Events)+1)
		for _, timestamp := range state.Events {
			if timestamp > cutoff {
				fresh = append(fresh, timestamp)
			}
		}
		if len(fresh) >= limit {
			return state, false, time.UnixMilli(fresh[0]).Add(duration).Sub(now)
		}
		state.Events = append(fresh, now.UnixMilli())
		state.Expires = now.Add(duration).Unix() + 1
		return state, true, 0
	})
}

// SharedToken returns a negative wait when the local development fallback is needed.
func SharedToken(ctx context.Context, scope, identity string, rps float64, burst int) (bool, time.Duration, error) {
	if limiter := shared.Load(); limiter != nil {
		return limiter.Token(ctx, scope, identity, rps, burst)
	}
	return false, -1, nil
}

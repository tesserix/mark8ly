package ratelimit

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Window enforces a shared sliding window with a bounded local development fallback.
type Window struct {
	mu        sync.Mutex
	attempts  map[string][]time.Time
	duration  time.Duration
	limit     int
	nextSweep time.Time
	scope     string
}

func NewWindow(duration time.Duration, limit int, scopes ...string) *Window {
	scope := fmt.Sprintf("%s:%d", duration, limit)
	if len(scopes) > 0 {
		scope = scopes[0]
	}
	if duration <= 0 || limit < 1 {
		return &Window{}
	}
	return &Window{attempts: make(map[string][]time.Time), duration: duration, limit: limit, scope: scope, nextSweep: time.Now().Add(min(time.Minute, duration))}
}

func (w *Window) Allow(key string) bool { return w.AllowContext(context.Background(), key) }

func (w *Window) AllowContext(ctx context.Context, key string) bool {
	if limiter := shared.Load(); limiter != nil {
		allowed, _, err := limiter.Window(ctx, w.scope, key, w.duration, w.limit)
		return allowed && err == nil
	}

	if w.limit < 1 || w.duration <= 0 {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-w.duration)
	if !now.Before(w.nextSweep) {
		for key, times := range w.attempts {
			if len(times) == 0 || !times[len(times)-1].After(cutoff) {
				delete(w.attempts, key)
			}
		}
		w.nextSweep = now.Add(min(time.Minute, w.duration))
	}
	times, exists := w.attempts[key]
	if !exists && len(w.attempts) >= maxBuckets {
		return false
	}
	first := 0
	for first < len(times) && !times[first].After(cutoff) {
		first++
	}
	times = times[first:]
	if len(times) >= w.limit {
		w.attempts[key] = times
		return false
	}
	w.attempts[key] = append(times, now)
	return true
}

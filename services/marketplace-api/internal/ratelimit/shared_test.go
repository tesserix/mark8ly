package ratelimit

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memoryStore struct {
	mu   sync.Mutex
	rows map[string]State
	fail bool
}

func (s *memoryStore) Load(_ context.Context, key string) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return State{}, errors.New("private backend failure")
	}
	return s.rows[key], nil
}
func (s *memoryStore) Save(_ context.Context, key, version string, next State) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rows[key].Version != version {
		return false, nil
	}
	s.rows[key] = next
	return true, nil
}
func TestSharedQuotaIsAtomicAcrossReplicas(t *testing.T) {
	store := &memoryStore{rows: map[string]State{}}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			lim := NewShared(store)
			lim.now = func() time.Time { return time.Unix(100, 0) }
			ok, _, _ := lim.Token(context.Background(), "login", "203.0.113.1", 0.01, 5)
			if ok {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 5 {
		t.Fatalf("accepted %d, want 5", accepted.Load())
	}
	for key, state := range store.rows {
		if len(key) != 64 || state.Expires <= 100 {
			t.Fatalf("unsafe key/TTL: %s", key)
		}
	}
}
func TestSharedQuotaScopesRefillAndLimitReduction(t *testing.T) {
	store := &memoryStore{rows: map[string]State{}}
	lim := NewShared(store)
	now := time.Unix(100, 0)
	lim.now = func() time.Time { return now }
	ctx := context.Background()
	for range 5 {
		ok, _, err := lim.Token(ctx, "api-key", "synthetic", 1, 5)
		if !ok || err != nil {
			t.Fatal("initial burst denied")
		}
	}
	if ok, wait, _ := lim.Token(ctx, "api-key", "synthetic", 1, 5); ok || wait != time.Second {
		t.Fatal("quota not exhausted")
	}
	if ok, _, _ := lim.Token(ctx, "other", "synthetic", 1, 5); !ok {
		t.Fatal("scope collision")
	}
	now = now.Add(2 * time.Second)
	if ok, _, _ := lim.Token(ctx, "api-key", "synthetic", 1, 1); !ok {
		t.Fatal("refill missing")
	}
	if ok, _, _ := lim.Token(ctx, "api-key", "synthetic", 1, 1); ok {
		t.Fatal("reduction not immediate")
	}
	store.fail = true
	if ok, _, err := lim.Token(ctx, "other", "synthetic", 1, 5); ok || err == nil {
		t.Fatal("backend failure failed open")
	}
}
func TestSharedSlidingWindowDoesNotRefillEarly(t *testing.T) {
	store := &memoryStore{rows: map[string]State{}}
	lim := NewShared(store)
	now := time.Unix(100, 0)
	lim.now = func() time.Time { return now }
	ctx := context.Background()
	for range 2 {
		if ok, _, _ := lim.Window(ctx, "journal", "synthetic", time.Minute, 2); !ok {
			t.Fatal("initial request denied")
		}
	}
	now = now.Add(30 * time.Second)
	if ok, wait, _ := lim.Window(ctx, "journal", "synthetic", time.Minute, 2); ok || wait != 30*time.Second {
		t.Fatal("window refilled early")
	}
	now = now.Add(30 * time.Second)
	if ok, _, _ := lim.Window(ctx, "journal", "synthetic", time.Minute, 2); !ok {
		t.Fatal("window failed to expire")
	}
}

func TestMiddlewareUsesSharedQuotaAcrossRoutersAndFailsClosed(t *testing.T) {
	store := &memoryStore{rows: map[string]State{}}
	InstallShared(NewShared(store))
	t.Cleanup(func() { InstallShared(nil) })
	newRouter := func() *gin.Engine {
		r := gin.New()
		r.SetTrustedProxies(nil)
		r.Use(PerIP(0.001, 2))
		r.GET("/synthetic", func(c *gin.Context) { c.Status(200) })
		return r
	}
	a, b := newRouter(), newRouter()
	request := func(r *gin.Engine) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/synthetic", nil)
		req.RemoteAddr = "203.0.113.1:5000"
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		return res
	}
	if request(a).Code != 200 || request(b).Code != 200 {
		t.Fatal("initial burst denied")
	}
	denied := request(a)
	if denied.Code != 429 || denied.Header().Get("Retry-After") == "" {
		t.Fatal("replicas do not share quota")
	}
	store.mu.Lock()
	store.fail = true
	store.mu.Unlock()
	failed := request(b)
	if failed.Code != 503 || strings.Contains(failed.Body.String(), "private") {
		t.Fatal("store failure not safely denied")
	}
}

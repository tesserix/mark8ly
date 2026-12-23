package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type fakeStore struct {
	r       row
	found   bool
	loadErr error
	saves   int
	loads   int
}

func (f *fakeStore) load(ctx context.Context) (row, bool, error) {
	f.loads++
	if err := ctx.Err(); err != nil {
		return row{}, false, err
	}
	return f.r, f.found, f.loadErr
}

func (f *fakeStore) save(_ context.Context, r row) error {
	f.saves++
	f.r, f.found = r, true
	return nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func on(surfaces, message, endsAt string) string {
	msg := "null"
	if message != "" {
		msg = `"` + message + `"`
	}
	ends := "null"
	if endsAt != "" {
		ends = `"` + endsAt + `"`
	}
	return `{"success":true,"data":{"maintenance":{"active":true,"surfaces":[` + surfaces +
		`],"message":` + msg + `,"ends_at":` + ends + `,"updated_at":"2026-12-24T12:01:07Z"}},"timestamp":"2026-12-24T12:01:30Z","request_id":"r"}`
}

const off = `{"success":true,"data":{"maintenance":{"active":false,"surfaces":[],"message":null,"ends_at":null,"updated_at":"2026-12-24T15:30:00Z"}},"timestamp":"t"}`

// stub serves body with status, and records what it was asked.
func stub(t *testing.T, status int, body string) (*httptest.Server, *http.Request) {
	t.Helper()
	var got http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func poll(t *testing.T, fs *fakeStore, status int, body string) {
	t.Helper()
	srv, req := stub(t, status, body)
	p := newPoller(srv.URL+"/v1/maintenance", srv.Client(), fs, nil, (&clock{t0}).now)
	p.PollOnce(context.Background())
	if req.URL.RawQuery != "" || req.Header.Get("Authorization") != "" {
		t.Fatalf("poller sent query %q / Authorization %q; the contract allows neither",
			req.URL.RawQuery, req.Header.Get("Authorization"))
	}
}

func TestPollerStoresEachSurface(t *testing.T) {
	for _, tc := range []struct {
		name, surfaces string
		want           []string
	}{
		{"storefront", `"storefront"`, []string{Storefront}},
		{"admin", `"admin"`, []string{Admin}},
		{"onboarding", `"onboarding"`, []string{Onboarding}},
		{"all three", `"storefront","admin","onboarding"`, []string{Storefront, Admin, Onboarding}},
		{"unknown ignored", `"admin","mobile"`, []string{Admin}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := &fakeStore{}
			poll(t, fs, 200, on(tc.surfaces, "Back at two.", "2026-12-24T14:00:00Z"))
			s := fs.r.State
			if !s.Active || strings.Join(s.Surfaces, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("stored %+v, want active %v", s, tc.want)
			}
			if s.DisplayMessage() != "Back at two." || s.EndsAt == nil || !fs.r.CheckedAt.Equal(t0) {
				t.Fatalf("stored %+v checked %v", s, fs.r.CheckedAt)
			}
			for _, sf := range []string{Storefront, Admin, Onboarding} {
				if s.Blocks(sf) != strings.Contains(tc.surfaces, `"`+sf+`"`) {
					t.Fatalf("Blocks(%s) wrong for %s", sf, tc.surfaces)
				}
			}
		})
	}
}

func TestPollerOffNullMessageAndOnlyUnknownSurfaces(t *testing.T) {
	fs := &fakeStore{}
	poll(t, fs, 200, off)
	if fs.saves != 1 || fs.r.Active || fs.r.Blocks(Admin) {
		t.Fatalf("off stored as %+v", fs.r)
	}

	fs = &fakeStore{}
	poll(t, fs, 200, on(`"admin"`, "", ""))
	if fs.r.Message != nil || fs.r.DisplayMessage() != DefaultMessage {
		t.Fatalf("null message: %+v", fs.r)
	}

	fs = &fakeStore{}
	poll(t, fs, 200, on(`"mobile"`, "x", ""))
	if fs.r.Active {
		t.Fatal("active with no known surface must be stored as open")
	}
}

func TestPollerPastEndsAtStaysOn(t *testing.T) {
	fs := &fakeStore{}
	poll(t, fs, 200, on(`"storefront"`, "", "2020-01-01T00:00:00Z"))
	r := newReader(fs, nil, (&clock{t0}).now)
	if !r.Blocks(context.Background(), Storefront) {
		t.Fatal("a past ends_at must not end maintenance")
	}
}

func TestPollerErrorsKeepLastGoodState(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"400", 400, `{"success":false,"error":{"code":"bad_request"}}`},
		{"403", 403, `{"success":false,"error":{"code":"forbidden"}}`},
		{"500", 500, `{"success":false,"error":{"code":"internal"}}`},
		{"malformed", 200, `{"success":true,"data":`},
		{"success false", 200, `{"success":false,"data":{"maintenance":{"active":false}}}`},
		{"no maintenance", 200, `{"success":true,"data":{}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := &fakeStore{}
			poll(t, fs, 200, on(`"admin"`, "", ""))
			poll(t, fs, tc.status, tc.body)
			if fs.saves != 1 || !fs.r.Blocks(Admin) {
				t.Fatalf("error overwrote the last good state: saves=%d %+v", fs.saves, fs.r)
			}
		})
	}
}

func TestPollerTimeoutKeepsLastGoodState(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	fs := &fakeStore{}
	poll(t, fs, 200, on(`"storefront"`, "", ""))
	client := srv.Client()
	client.Timeout = 50 * time.Millisecond
	newPoller(srv.URL, client, fs, nil, time.Now).PollOnce(context.Background())
	if fs.saves != 1 || !fs.r.Blocks(Storefront) {
		t.Fatalf("timeout overwrote the last good state: %+v", fs.r)
	}
}

func TestPollerLogsAFailureOnce(t *testing.T) {
	srv, _ := stub(t, 500, "{}")
	var buf strings.Builder
	p := newPoller(srv.URL, srv.Client(), &fakeStore{}, slogTo(&buf), time.Now)
	for range 3 {
		p.PollOnce(context.Background())
	}
	if n := strings.Count(buf.String(), "poll failed"); n != 1 {
		t.Fatalf("logged %d warnings for one persisting failure:\n%s", n, buf.String())
	}
}

func TestReaderFailsOpen(t *testing.T) {
	ctx := context.Background()
	c := &clock{t0}
	fresh := row{State: State{Active: true, Surfaces: []string{Admin}}, CheckedAt: t0}

	if newReader(&fakeStore{}, nil, c.now).Blocks(ctx, Admin) {
		t.Fatal("no row must read as open")
	}
	if newReader(&fakeStore{r: fresh, found: true, loadErr: errors.New("db down")}, nil, c.now).Blocks(ctx, Admin) {
		t.Fatal("a database error must read as open")
	}
	if !newReader(&fakeStore{r: fresh, found: true}, nil, c.now).Blocks(ctx, Admin) {
		t.Fatal("a fresh row must block")
	}
	stale := fresh
	stale.CheckedAt = t0.Add(-91 * time.Second)
	if newReader(&fakeStore{r: stale, found: true}, nil, c.now).Blocks(ctx, Admin) {
		t.Fatal("a row checked more than 90s ago must read as open")
	}
	var nilReader *Reader
	if nilReader.Blocks(ctx, Admin) {
		t.Fatal("a nil reader must read as open")
	}
}

func TestReaderCachesForAtMost30s(t *testing.T) {
	ctx := context.Background()
	c := &clock{t0}
	fs := &fakeStore{r: row{State: State{Active: true, Surfaces: []string{Admin}}, CheckedAt: t0}, found: true}
	r := newReader(fs, nil, c.now)
	r.Current(ctx)
	fs.r = row{State: State{Surfaces: []string{}}, CheckedAt: t0.Add(20 * time.Second)}
	c.t = t0.Add(29 * time.Second)
	if !r.Blocks(ctx, Admin) || fs.loads != 1 {
		t.Fatalf("within 30s the cached state should serve (loads=%d)", fs.loads)
	}
	c.t = t0.Add(30 * time.Second)
	if r.Blocks(ctx, Admin) || fs.loads != 2 {
		t.Fatalf("after 30s the reader must reload (loads=%d)", fs.loads)
	}
}

func TestReaderCachedRowStillGoesStale(t *testing.T) {
	ctx := context.Background()
	c := &clock{t0}
	fs := &fakeStore{r: row{State: State{Active: true, Surfaces: []string{Admin}}, CheckedAt: t0.Add(-80 * time.Second)}, found: true}
	r := newReader(fs, nil, c.now)
	if !r.Blocks(ctx, Admin) {
		t.Fatal("80s old is still fresh")
	}
	c.t = t0.Add(15 * time.Second) // cached, but now 95s old
	if r.Blocks(ctx, Admin) {
		t.Fatal("a cached row older than 90s must read as open")
	}
}

func TestEndsAtNeverEndsMaintenance(t *testing.T) {
	past := t0.Add(-time.Hour)
	fs := &fakeStore{r: row{State: State{Active: true, Surfaces: []string{Storefront}, EndsAt: &past}, CheckedAt: t0}, found: true}
	if !newReader(fs, nil, (&clock{t0}).now).Blocks(context.Background(), Storefront) {
		t.Fatal("ends_at in the past must not reopen the surface")
	}
}

// --- gin middleware -------------------------------------------------------

func readerWith(surfaces ...string) *Reader {
	msg := "Back at two."
	return newReader(&fakeStore{r: row{State: State{Active: len(surfaces) > 0, Surfaces: surfaces, Message: &msg}, CheckedAt: t0}, found: true},
		nil, (&clock{t0}).now)
}

func do(e *gin.Engine, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

func TestGuardRefusesWith503Envelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.POST("/checkout", readerWith(Storefront).Guard(Storefront), func(c *gin.Context) { c.Status(201) })
	w := do(e, "POST", "/checkout")
	if w.Code != 503 || w.Header().Get("Retry-After") != "120" {
		t.Fatalf("got %d Retry-After=%q", w.Code, w.Header().Get("Retry-After"))
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["error"] != "maintenance" || body["message"] != "Back at two." {
		t.Fatalf("body %s", w.Body.String())
	}

	e = gin.New()
	e.POST("/checkout", readerWith(Admin).Guard(Storefront), func(c *gin.Context) { c.Status(201) })
	if w := do(e, "POST", "/checkout"); w.Code != 201 {
		t.Fatalf("another surface's maintenance must not block: %d", w.Code)
	}
}

func TestGuardWritesLetsReadsAndExemptRoutesThrough(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	g := e.Group("", readerWith(Admin).GuardWrites(Admin, "POST /login"))
	ok := func(c *gin.Context) { c.Status(200) }
	g.GET("/products", ok)
	g.POST("/products", ok)
	g.DELETE("/products/:id", ok)
	g.POST("/login", ok)
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/products", 200}, {"POST", "/products", 503}, {"DELETE", "/products/1", 503}, {"POST", "/login", 200},
	} {
		if w := do(e, tc.method, tc.path); w.Code != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, w.Code, tc.want)
		}
	}
}

func TestHandlerHidesTimestampsAndCaches(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.GET("/m", readerWith(Storefront).Handler())
	w := do(e, "GET", "/m")
	if w.Header().Get("Cache-Control") != "public, max-age=15" {
		t.Fatalf("cache-control %q", w.Header().Get("Cache-Control"))
	}
	if strings.Contains(w.Body.String(), "checked_at") || strings.Contains(w.Body.String(), "updated_at") {
		t.Fatalf("leaks timestamps: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"active":true`) {
		t.Fatalf("body %s", w.Body.String())
	}
	e = gin.New()
	e.GET("/m", readerWith().Handler())
	if body := do(e, "GET", "/m").Body.String(); body != `{"active":false,"ends_at":null,"message":null,"surfaces":[]}` {
		t.Fatalf("off body %s", body)
	}
}

func slogTo(b *strings.Builder) *slog.Logger { return slog.New(slog.NewTextHandler(b, nil)) }

func TestReaderIgnoresTheRequestsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fs := &fakeStore{r: row{State: State{Active: true, Surfaces: []string{Admin}}, CheckedAt: t0}, found: true}
	r := newReader(fs, nil, (&clock{t0}).now)
	if !r.Blocks(ctx, Admin) {
		t.Fatal("a cancelled request must not read (and cache) open")
	}
	if !r.Blocks(context.Background(), Admin) {
		t.Fatal("the cached state must be the real one")
	}
}

type slowStore struct{ fakeStore }

func (s *slowStore) load(ctx context.Context) (row, bool, error) {
	<-ctx.Done() // never answers; only the reader's own timeout ends it
	return row{}, false, ctx.Err()
}

func TestReaderBoundsASlowLoad(t *testing.T) {
	start := time.Now()
	if newReader(&slowStore{}, nil, time.Now).Blocks(context.Background(), Admin) {
		t.Fatal("a load that times out must read as open")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("load took %v; it must be bounded at about 1s", d)
	}
}

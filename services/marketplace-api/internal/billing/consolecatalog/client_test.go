package consolecatalog_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/billing/consolecatalog"
)

// fakeConsole serves a catalog endpoint, counting calls and recording the
// last request so the tests can assert what was sent.
type fakeConsole struct {
	lastReq      *http.Request
	catalogCalls int32
	etag         string
	body         consolecatalog.Catalog
	catalogState func(w http.ResponseWriter, r *http.Request) bool // return true if handled
}

func (f *fakeConsole) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/plan-catalog", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&f.catalogCalls, 1)
		f.lastReq = r
		if f.catalogState != nil && f.catalogState(w, r) {
			return
		}
		if r.Header.Get("If-None-Match") == f.etag && f.etag != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", f.etag)
		_ = json.NewEncoder(w).Encode(f.body)
	})
	return mux
}

func newFake(t *testing.T) (*fakeConsole, *consolecatalog.Client) {
	t.Helper()
	f := &fakeConsole{
		etag: `"rev-1"`,
		body: consolecatalog.Catalog{Mode: "test", RevisionID: "rev-1", Prices: []consolecatalog.Price{
			{LookupKey: "k", Currency: "usd", UnitAmountMinor: 1900, Tier: "developed"},
		}},
	}
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	c := consolecatalog.NewClient(consolecatalog.Config{
		CatalogURL: srv.URL + "/api/v1/plan-catalog",
		Mode:       "test",
	}, nil)
	return f, c
}

// The function URL reads Authorization as the SigV4 signature, which the
// transport adds; the client itself must never send a Bearer.
func TestClient_SendsNoAuthorizationAndAsksForTheMode(t *testing.T) {
	f, c := newFake(t)
	got, err := c.Fetch(context.Background())
	require.NoError(t, err)
	require.Equal(t, "rev-1", got.RevisionID)
	require.Len(t, got.Prices, 1)
	require.Empty(t, f.lastReq.Header.Get("Authorization"))
	require.Equal(t, "test", f.lastReq.URL.Query().Get("mode"))
}

func TestConfig_ConfiguredNeedsOnlyTheURL(t *testing.T) {
	require.True(t, consolecatalog.Config{CatalogURL: "https://x/v1/plan-catalog"}.Configured())
	require.False(t, consolecatalog.Config{}.Configured())
}

// The real body platform-api serves, copied verbatim from its handler tests.
func TestClient_DecodesPlatformAPIBody(t *testing.T) {
	raw, err := os.ReadFile("testdata/platform-api-plan-catalog.json")
	require.NoError(t, err)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(raw)
	}))
	t.Cleanup(srv.Close)

	got, err := consolecatalog.NewClient(consolecatalog.Config{CatalogURL: srv.URL, Mode: "test"}, nil).
		Fetch(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, got.Prices)
	var want consolecatalog.Catalog
	require.NoError(t, json.Unmarshal(raw, &want))
	require.Equal(t, want.Prices[0], got.Prices[0])
	require.NotEmpty(t, got.Prices[0].LookupKey)
	require.NotZero(t, got.Prices[0].UnitAmountMinor)
}

// The endpoint serves Cache-Control: no-cache with an ETag, so a caller that
// already holds the current revision should pay only the round trip. A 304
// carries no body — treating it as an empty catalog would be catastrophic.
func TestClient_A304ReturnsTheLastKnownCatalogNotAnEmptyOne(t *testing.T) {
	_, c := newFake(t)
	first, err := c.Fetch(context.Background())
	require.NoError(t, err)
	require.Len(t, first.Prices, 1)

	second, err := c.Fetch(context.Background())
	require.NoError(t, err)
	require.Len(t, second.Prices, 1, "a 304 must yield the retained catalog, never an empty one")
	require.Equal(t, "rev-1", second.RevisionID)
}

func TestClient_UpstreamFailureIsAnError(t *testing.T) {
	f, c := newFake(t)
	f.catalogState = func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}
	_, err := c.Fetch(context.Background())
	require.Error(t, err, "the cache layer decides how to degrade; the client must not hide a failure")
	require.ErrorIs(t, err, consolecatalog.ErrUnavailable)
	// The logger keeps only an error's type, so the status must travel as a number.
	require.Equal(t, http.StatusServiceUnavailable, consolecatalog.HTTPStatus(err))
	require.Equal(t, 0, consolecatalog.HTTPStatus(context.Canceled))
}

// A 404 means the mode has never been published. The console returns it
// deliberately rather than an empty 200, because caching "the catalog is
// empty" is worse than caching nothing: it would let this service price
// nothing at all, silently.
func TestClient_UnpublishedModeIsADistinctError(t *testing.T) {
	f, c := newFake(t)
	f.catalogState = func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(http.StatusNotFound)
		return true
	}
	_, err := c.Fetch(context.Background())
	require.ErrorIs(t, err, consolecatalog.ErrNotPublished)
}

func TestClient_RespectsContextCancellation(t *testing.T) {
	_, c := newFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.Fetch(ctx)
	require.Error(t, err)
}

var _ = time.Second

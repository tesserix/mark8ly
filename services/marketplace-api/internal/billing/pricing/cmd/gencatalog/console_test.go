package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/billing/consolecatalog"
)

// fixturePath is a recorded plan-catalog response: the 42 rows the live
// endpoint serves, in the shape tesserix-home#427 fixed. Using a file rather
// than the network keeps these tests offline and deterministic — the live
// comparison is a deliberate manual run, described in this command's doc
// comment.
const fixturePath = "testdata/console_catalog.json"

// committedCatalogData is the file -source=console is expected to reproduce.
var committedCatalogData = filepath.Join("..", "..", "catalog_data.go")

// recordedRequest is what a fixture server saw. The requests are asserted,
// not just the returned catalog: a client that fetched the wrong mode, or
// sent an unwanted Authorization header, would still hand back a
// well-formed catalog in a test whose stub answered regardless.
type recordedRequest struct {
	method string
	path   string
	query  string
	header http.Header
}

type fixtureServer struct {
	*httptest.Server
	mu       sync.Mutex
	catalog  []recordedRequest
	response []byte
}

// newFixtureServer serves the given catalog body from /api/v1/plan-catalog, recording every request.
func newFixtureServer(t *testing.T, body []byte) *fixtureServer {
	t.Helper()
	fs := &fixtureServer{response: body}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/plan-catalog", func(w http.ResponseWriter, r *http.Request) {
		fs.record(&fs.catalog, r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fs.response)
	})
	fs.Server = httptest.NewServer(mux)
	t.Cleanup(fs.Close)
	return fs
}

func (fs *fixtureServer) record(into *[]recordedRequest, r *http.Request) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	*into = append(*into, recordedRequest{
		method: r.Method,
		path:   r.URL.Path,
		query:  r.URL.RawQuery,
		header: r.Header.Clone(),
	})
}

func (fs *fixtureServer) requests() []recordedRequest {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return append([]recordedRequest{}, fs.catalog...)
}

func fixtureConfig(base string) consolecatalog.Config {
	return consolecatalog.Config{
		CatalogURL: base + "/api/v1/plan-catalog",
		Mode:       "test",
	}
}

func readFixture(t *testing.T) consolecatalog.Catalog {
	t.Helper()
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("reading %s: %v", fixturePath, err)
	}
	var catalog consolecatalog.Catalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatalf("decoding %s: %v", fixturePath, err)
	}
	if len(catalog.Prices) != 42 {
		t.Fatalf("%s holds %d prices, want the 42 a complete catalog has", fixturePath, len(catalog.Prices))
	}
	return catalog
}

func serve(t *testing.T, catalog consolecatalog.Catalog) *fixtureServer {
	t.Helper()
	body, err := json.Marshal(catalog)
	if err != nil {
		t.Fatalf("encoding fixture catalog: %v", err)
	}
	return newFixtureServer(t, body)
}

// TestGenerateFromConsoleReproducesCommittedFile is the offline half of this
// task's proof: a well-formed console payload, read through the real client,
// renders catalog_data.go byte for byte.
func TestGenerateFromConsoleReproducesCommittedFile(t *testing.T) {
	fs := serve(t, readFixture(t))

	got, err := generateFromConsole(context.Background(), newConsoleClient(fixtureConfig(fs.URL)))
	if err != nil {
		t.Fatalf("generateFromConsole: %v", err)
	}

	want, err := os.ReadFile(committedCatalogData)
	if err != nil {
		t.Fatalf("reading %s: %v", committedCatalogData, err)
	}
	if got != string(want) {
		t.Fatalf("console-sourced generation (%d bytes) does not match the committed catalog_data.go (%d bytes)",
			len(got), len(want))
	}
}

// TestGenerateFromConsoleAsksForTheRightThing asserts the requests, not the
// answer. A stub that replies to anything makes a wrong mode, a missing
// or unwanted Authorization header invisible — and this
// estate shipped a broken Stripe write for 18 days behind exactly that gap.
func TestGenerateFromConsoleAsksForTheRightThing(t *testing.T) {
	fs := serve(t, readFixture(t))

	if _, err := generateFromConsole(context.Background(), newConsoleClient(fixtureConfig(fs.URL))); err != nil {
		t.Fatalf("generateFromConsole: %v", err)
	}
	catalogReqs := fs.requests()

	if len(catalogReqs) != 1 {
		t.Fatalf("catalog endpoint saw %d requests, want exactly 1", len(catalogReqs))
	}
	cat := catalogReqs[0]
	if cat.method != http.MethodGet {
		t.Errorf("catalog request method = %s, want GET", cat.method)
	}
	if cat.path != "/api/v1/plan-catalog" {
		t.Errorf("catalog path = %q, want /api/v1/plan-catalog", cat.path)
	}
	if cat.query != "mode=test" {
		t.Errorf("catalog query = %q, want mode=test — reading the wrong mode would regenerate this file from the wrong prices", cat.query)
	}
	// The function URL reads Authorization as the SigV4 signature, which the
	// transport adds; the client itself must never send a Bearer.
	if auth := cat.header.Get("Authorization"); auth != "" {
		t.Errorf("catalog Authorization = %q, want none from the client", auth)
	}
}

// TestGenerateFromConsoleRefusesUnreachableConsole is the refusal that
// matters most. catalog_data.go is the fail-open fallback the serving path
// drops to when the console is down, so a console outage must fail the
// generation rather than rewrite the fallback with whatever it managed to
// read.
func TestGenerateFromConsoleRefusesUnreachableConsole(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"catalog endpoint 500", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) }},
		{"catalog endpoint 503", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}},
		{"catalog endpoint 200 with no prices", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"mode":"test","prices":[]}`))
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()

			out, err := generateFromConsole(context.Background(), newConsoleClient(fixtureConfig(srv.URL)))
			if err == nil {
				t.Fatalf("generation succeeded against an unavailable console and produced %d bytes", len(out))
			}
			if out != "" {
				t.Fatalf("generation failed but emitted %d bytes; the fallback must be left untouched", len(out))
			}
		})
	}

	t.Run("no server at all", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL
		srv.Close() // nothing is listening any more

		out, err := generateFromConsole(context.Background(), newConsoleClient(fixtureConfig(url)))
		if err == nil {
			t.Fatalf("generation succeeded with nothing listening and produced %d bytes", len(out))
		}
		if out != "" {
			t.Fatalf("generation failed but emitted %d bytes", len(out))
		}
	})
}

// TestGenerateFromConsoleRefusesIncompletePayload separates "the console
// answered" from "the console answered fully". A 200 carrying most of the
// catalog is the case a status-code check waves through, and it is precisely
// the one that would quietly shrink the fallback.
func TestGenerateFromConsoleRefusesIncompletePayload(t *testing.T) {
	full := readFixture(t)

	short := full
	short.Prices = append([]consolecatalog.Price{}, full.Prices[:len(full.Prices)-1]...)
	dropped := full.Prices[len(full.Prices)-1]

	fs := serve(t, short)
	out, err := generateFromConsole(context.Background(), newConsoleClient(fixtureConfig(fs.URL)))
	if err == nil {
		t.Fatalf("generation accepted a payload one price short and produced %d bytes", len(out))
	}
	if out != "" {
		t.Fatalf("generation failed but emitted %d bytes; a partial catalog must never be written", len(out))
	}
	want := dropped.Tier + "/" + dropped.Plan + "/" + dropped.Period + "/" + dropped.Currency
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not name the missing amount (%s)", err, want)
	}
}

package consolecatalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// ErrUnavailable signals platform-api could not be reached or answered 5xx.
// Callers must never treat it as an empty catalog: "we could not ask" and
// "there are no prices" are different answers, and conflating them would
// leave this service pricing nothing at all.
var ErrUnavailable = errors.New("consolecatalog: console unavailable")

// ErrNotPublished signals the mode has never been published (404).
//
// platform-api returns 404 rather than 200 with an empty list precisely so
// this case cannot be mistaken for a legitimate priced state — see the
// route's own reasoning in tesserix-home#427.
var ErrNotPublished = errors.New("consolecatalog: mode has never been published")

// maxBody caps what we will read from platform-api.
const maxBody = 4 << 20

// Config is everything needed to read one mode's catalog from Tesserix
// platform-api, which serves the console-published catalog.
type Config struct {
	CatalogURL string
	Mode       string
	// Transport signs requests (SigV4 against the platform-api function URL).
	// Nil means the default transport, which is what tests use.
	Transport http.RoundTripper
}

// Configured reports whether enough is set to attempt a read. An
// unconfigured client is a supported state — the caller falls back to the
// compiled catalog — so this is a question, not a validation error.
func (c Config) Configured() bool {
	return c.CatalogURL != ""
}

// Client reads one mode's catalog from Tesserix platform-api.
//
// It holds the last successful response and its ETag so a 304 can be
// answered from memory. That retention is not an optimisation: a 304 has no
// body, and returning an empty catalog for one would be the worst possible
// failure this package could have.
type Client struct {
	cfg    Config
	http   *http.Client
	logger *slog.Logger

	mu        sync.Mutex
	etag      string
	lastGood  Catalog
	haveCatal bool
}

func NewClient(cfg Config, logger *slog.Logger) *Client {
	return &Client{
		cfg:    cfg,
		http:   &http.Client{Timeout: 10 * time.Second, Transport: cfg.Transport},
		logger: logger,
	}
}

// Fetch returns platform-api's current catalog for the configured mode.
//
// It returns an error rather than degrading: how to degrade is the cache
// layer's decision, and a client that hid failures would make the fail-open
// behaviour untestable and invisible in logs.
func (c *Client) Fetch(ctx context.Context) (Catalog, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.CatalogURL+"?mode="+url.QueryEscape(c.cfg.Mode), nil)
	if err != nil {
		return Catalog{}, fmt.Errorf("consolecatalog: build request: %w", err)
	}

	c.mu.Lock()
	etag, lastGood, have := c.etag, c.lastGood, c.haveCatal
	c.mu.Unlock()
	if etag != "" && have {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return Catalog{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _, _ = io.Copy(io.Discard, resp.Body); _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusNotModified:
		if !have {
			// A 304 without a retained body should be impossible — we only
			// send If-None-Match when we hold one — but returning an empty
			// catalog here would be silent mispricing, so refuse instead.
			return Catalog{}, fmt.Errorf("%w: 304 with no retained catalog", ErrUnavailable)
		}
		return lastGood, nil
	case resp.StatusCode == http.StatusNotFound:
		return Catalog{}, ErrNotPublished
	case resp.StatusCode != http.StatusOK:
		return Catalog{}, &statusError{status: resp.StatusCode}
	}

	var out Catalog
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&out); err != nil {
		return Catalog{}, fmt.Errorf("consolecatalog: decode: %w", err)
	}
	if len(out.Prices) == 0 {
		// platform-api answers 404 for an unpublished mode, so a 200 with no
		// prices is a contract violation rather than a state to cache.
		return Catalog{}, fmt.Errorf("%w: 200 with an empty price list", ErrUnavailable)
	}

	c.mu.Lock()
	c.etag = resp.Header.Get("ETag")
	c.lastGood, c.haveCatal = out, true
	c.mu.Unlock()
	return out, nil
}

// statusError is a non-200 answer from the console. It is ErrUnavailable,
// and carries the status as a number because the logger keeps only an
// error's type (pkg/logger/redact.go).
type statusError struct{ status int }

func (e *statusError) Error() string { return fmt.Sprintf("%v: status %d", ErrUnavailable, e.status) }
func (e *statusError) Unwrap() error { return ErrUnavailable }

// HTTPStatus is the console's HTTP status behind err, or 0 when the request
// never got an answer.
func HTTPStatus(err error) int {
	var se *statusError
	if errors.As(err, &se) {
		return se.status
	}
	return 0
}

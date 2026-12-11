package consolepromo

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
//
// It must never be treated as an empty catalog: "we could not ask" and
// "there are no promo codes" are different answers, and conflating them here
// would expire every console-sourced code in the table on the first network
// blip.
var ErrUnavailable = errors.New("consolepromo: console unavailable")

// ErrNotPublished signals the mode has never been published (404). Like
// ErrUnavailable it is not an empty catalog, and for the same reason.
var ErrNotPublished = errors.New("consolepromo: mode has never been published")

// maxBody caps what we will read from platform-api.
const maxBody = 4 << 20

// Config is everything needed to read one mode's promo catalog.
//
// The catalog is read from Tesserix platform-api (which serves the
// console-published promo catalog) with the same SigV4-signed transport the
// plan catalog uses: platform-api's function URL authorises by IAM, so there
// is no credential here beyond the process's own AWS role.
type Config struct {
	CatalogURL string
	Mode       string
	// Transport signs requests; nil means the default transport (tests).
	Transport http.RoundTripper
}

// Configured reports whether enough is set to attempt a read.
//
// An unconfigured client is a SUPPORTED state, not an error: no URL means no
// ingest, the service starts exactly as it did before this existed, and any
// rows a previous ingest wrote stay valid. This mirrors
// consolecatalog.Config.Configured deliberately — enabling and disabling the
// ingest is a config change with no second code path.
func (c Config) Configured() bool {
	return c.CatalogURL != ""
}

// Fetcher is the platform-api read the Syncer needs. Narrow on purpose: it is
// what lets the sync logic be tested without a network.
type Fetcher interface {
	Fetch(ctx context.Context) (Catalog, error)
}

// Client reads one mode's promo catalog from Tesserix platform-api.
//
// It retains the last successful body and its ETag so a 304 can be answered
// from memory. That retention is not an optimisation: a 304 carries no body,
// and answering one with an empty catalog would expire every code.
type Client struct {
	cfg    Config
	http   *http.Client
	logger *slog.Logger

	mu       sync.Mutex
	etag     string
	lastGood Catalog
	haveCat  bool
}

// NewClient builds a Client. It performs no I/O.
func NewClient(cfg Config, logger *slog.Logger) *Client {
	return &Client{
		cfg:    cfg,
		http:   &http.Client{Timeout: 10 * time.Second, Transport: cfg.Transport},
		logger: logger,
	}
}

// Fetch returns platform-api's current promo catalog for the configured mode.
//
// It returns an error rather than degrading; how to degrade is the caller's
// decision, and here the caller's degradation is simply "change nothing",
// which is the safest possible response to an unreadable catalog.
//
// # One deliberate difference from consolecatalog.Client
//
// A 200 carrying zero codes is ACCEPTED here, where consolecatalog treats it
// as a contract violation. The reasoning differs because the data differs: a
// mode with no prices cannot sell anything, so an empty price list is
// necessarily a bug; a mode with no promo codes is an ordinary state that
// every deployment starts in and returns to whenever the last campaign ends.
// Refusing it would make "no campaigns running" indistinguishable from an
// outage.
func (c *Client) Fetch(ctx context.Context) (Catalog, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.cfg.CatalogURL+"?mode="+url.QueryEscape(c.cfg.Mode), nil)
	if err != nil {
		return Catalog{}, fmt.Errorf("consolepromo: build request: %w", err)
	}

	c.mu.Lock()
	etag, lastGood, have := c.etag, c.lastGood, c.haveCat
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
			// Impossible by construction — If-None-Match is only sent when a
			// body is held — but answering with an empty catalog would
			// expire every code, so refuse instead.
			return Catalog{}, fmt.Errorf("%w: 304 with no retained catalog", ErrUnavailable)
		}
		return lastGood, nil
	case resp.StatusCode == http.StatusNotFound:
		return Catalog{}, ErrNotPublished
	case resp.StatusCode != http.StatusOK:
		return Catalog{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}

	var out Catalog
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&out); err != nil {
		return Catalog{}, fmt.Errorf("consolepromo: decode: %w", err)
	}

	c.mu.Lock()
	c.etag = resp.Header.Get("ETag")
	c.lastGood, c.haveCat = out, true
	c.mu.Unlock()
	return out, nil
}

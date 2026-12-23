package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"gorm.io/gorm"
)

// PollInterval is how often the poller asks platform-api.
const PollInterval = 30 * time.Second

// Poller copies platform-api's maintenance state into platform_maintenance.
// Run exactly one, in the backend task.
type Poller struct {
	url    string
	client *http.Client
	store  store
	log    *slog.Logger
	now    func() time.Time

	lastErr string // the failure last logged, so a persisting one logs once
	last    string // the state last logged, so only changes log
}

// NewPoller polls url (platform-api's /v1/maintenance, no query string) with
// a client whose transport signs the request (internal/awssign).
func NewPoller(url string, transport http.RoundTripper, db *gorm.DB, log *slog.Logger) *Poller {
	return newPoller(url, &http.Client{Transport: transport, Timeout: 3 * time.Second}, dbStore{db}, log, time.Now)
}

func newPoller(url string, client *http.Client, s store, log *slog.Logger, now func() time.Time) *Poller {
	if log == nil {
		log = slog.Default()
	}
	return &Poller{url: url, client: client, store: s, log: log, now: now}
}

// Run polls now and then every interval until ctx ends.
func (p *Poller) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		p.PollOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// PollOnce fetches and stores the state. A failure leaves the stored state as
// it was (readers fail open once it is 90 seconds old) and is logged only when
// it differs from the previous outcome, never on every poll.
func (p *Poller) PollOnce(ctx context.Context) {
	s, updatedAt, err := p.fetch(ctx)
	if err == nil {
		err = p.store.save(ctx, row{State: s, UpdatedAt: updatedAt, CheckedAt: p.now()})
		if err != nil {
			err = fmt.Errorf("save: %w", err)
		}
	}
	switch {
	case err != nil && errKind(err) != p.lastErr:
		p.lastErr = errKind(err)
		p.log.Warn("maintenance: poll failed; keeping the last good state", "err", err)
	case err == nil && p.lastErr != "":
		p.lastErr = ""
		p.log.Info("maintenance: poll recovered", "active", s.Active, "surfaces", s.Surfaces)
	}
	if now := fmt.Sprint(s.Active, s.Surfaces); err == nil && now != p.last {
		p.last = now
		p.log.Info("maintenance: state", "active", s.Active, "surfaces", s.Surfaces)
	}
}

// errKind groups failures so a flapping network error (whose text carries
// addresses and ports) still logs once.
func errKind(err error) string {
	var ue *url.Error
	switch {
	case errors.As(err, &ue) && ue.Timeout():
		return "timeout"
	case errors.As(err, &ue):
		return "network"
	}
	return err.Error()
}

type envelope struct {
	Success bool `json:"success"`
	Data    *struct {
		Maintenance *struct {
			Active    bool       `json:"active"`
			Surfaces  []string   `json:"surfaces"`
			Message   *string    `json:"message"`
			EndsAt    *time.Time `json:"ends_at"`
			UpdatedAt *time.Time `json:"updated_at"`
		} `json:"maintenance"`
	} `json:"data"`
}

func (p *Poller) fetch(ctx context.Context) (State, *time.Time, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return State{}, nil, err
	}
	res, err := p.client.Do(req)
	if err != nil {
		return State{}, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return State{}, nil, fmt.Errorf("status %d", res.StatusCode)
	}
	var env envelope
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&env); err != nil {
		return State{}, nil, fmt.Errorf("decode: %w", err)
	}
	if !env.Success || env.Data == nil || env.Data.Maintenance == nil {
		return State{}, nil, errNoMaintenance
	}
	m := env.Data.Maintenance
	var surfaces []string
	for _, s := range m.Surfaces {
		if (s == Storefront || s == Admin || s == Onboarding) && !slices.Contains(surfaces, s) {
			surfaces = append(surfaces, s)
		}
	}
	if !m.Active || len(surfaces) == 0 {
		// Off, or on with nothing mark8ly knows how to close: open.
		return State{Surfaces: []string{}}, m.UpdatedAt, nil
	}
	return State{Active: true, Surfaces: surfaces, Message: m.Message, EndsAt: m.EndsAt}, m.UpdatedAt, nil
}

// Package maintenance is mark8ly's side of Tesserix maintenance mode (#1576).
//
// One poller, in the backend task, asks platform-api's GET /v1/maintenance
// every 30 seconds and stores the answer in platform_maintenance. Every API
// process reads that row through a Reader (cached for at most 30 seconds) and
// refuses the writes of a closed surface with 503. Everything fails open: no
// row, a database error or a row older than 90 seconds means "not in
// maintenance", because a stuck switch must never close the shops.
package maintenance

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// The surfaces platform-api can close.
const (
	Storefront = "storefront"
	Admin      = "admin"
	Onboarding = "onboarding"
)

// DefaultMessage is shown when the operator left the message empty.
const DefaultMessage = "We're doing some planned maintenance and will be back soon."

const (
	cacheTTL   = 30 * time.Second
	staleAfter = 90 * time.Second
	warnEvery  = time.Minute
)

// State is the maintenance switch as mark8ly applies it.
type State struct {
	Active   bool
	Surfaces []string
	Message  *string
	EndsAt   *time.Time
}

// Blocks reports whether surface is closed. EndsAt never matters: it is a
// display hint, and maintenance lasts until platform-api says it is off.
func (s State) Blocks(surface string) bool {
	return s.Active && slices.Contains(s.Surfaces, surface)
}

// DisplayMessage is the operator's message, or DefaultMessage when there is none.
func (s State) DisplayMessage() string {
	if s.Message != nil && *s.Message != "" {
		return *s.Message
	}
	return DefaultMessage
}

// row is platform_maintenance's single row.
type row struct {
	State
	UpdatedAt *time.Time
	CheckedAt time.Time
}

// store is the table, behind an interface so the poller and reader can be
// tested without Postgres.
type store interface {
	load(ctx context.Context) (row, bool, error)
	save(ctx context.Context, r row) error
}

type dbStore struct{ db *gorm.DB }

type dbRow struct {
	Active    bool
	Surfaces  pq.StringArray `gorm:"type:text[]"`
	Message   *string
	EndsAt    *time.Time
	UpdatedAt *time.Time
	CheckedAt time.Time
}

func (s dbStore) load(ctx context.Context) (row, bool, error) {
	var r dbRow
	err := s.db.WithContext(ctx).Raw(`SELECT active, surfaces, message, ends_at, updated_at, checked_at
		FROM platform_maintenance WHERE id = 1`).Scan(&r).Error
	if err != nil {
		return row{}, false, err
	}
	if r.CheckedAt.IsZero() {
		return row{}, false, nil
	}
	return row{State: State{Active: r.Active, Surfaces: r.Surfaces, Message: r.Message, EndsAt: r.EndsAt},
		UpdatedAt: r.UpdatedAt, CheckedAt: r.CheckedAt}, true, nil
}

func (s dbStore) save(ctx context.Context, r row) error {
	surfaces := r.Surfaces
	if surfaces == nil {
		surfaces = []string{}
	}
	return s.db.WithContext(ctx).Exec(`INSERT INTO platform_maintenance
		(id, active, surfaces, message, ends_at, updated_at, checked_at)
		VALUES (1, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET active = EXCLUDED.active, surfaces = EXCLUDED.surfaces,
			message = EXCLUDED.message, ends_at = EXCLUDED.ends_at,
			updated_at = EXCLUDED.updated_at, checked_at = EXCLUDED.checked_at`,
		r.Active, pq.StringArray(surfaces), r.Message, r.EndsAt, r.UpdatedAt, r.CheckedAt).Error
}

// Reader serves the stored state to request paths. A nil or zero *Reader is
// valid and always open, so wiring can skip it without a branch.
type Reader struct {
	store store
	log   *slog.Logger
	now   func() time.Time

	mu       sync.Mutex
	cached   row
	found    bool
	cachedAt time.Time
	lastWarn time.Time
}

// NewReader reads platform_maintenance through db.
func NewReader(db *gorm.DB, log *slog.Logger) *Reader {
	return newReader(dbStore{db}, log, time.Now)
}

func newReader(s store, log *slog.Logger, now func() time.Time) *Reader {
	if log == nil {
		log = slog.Default()
	}
	return &Reader{store: s, log: log, now: now}
}

// Current returns the state to apply now; any doubt reads as open.
func (r *Reader) Current(ctx context.Context) State {
	if r == nil || r.store == nil {
		return State{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	if r.cachedAt.IsZero() || now.Sub(r.cachedAt) >= cacheTTL {
		// Not the request's own context: a cancelled request must not cache
		// "open" for everyone, and a slow load must not hold the lock long.
		lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		got, found, err := r.store.load(lctx)
		cancel()
		r.cachedAt = now
		if err != nil {
			r.cached, r.found = row{}, false
			r.warn(now, "maintenance: state unreadable, treating as open", "err", err)
		} else {
			r.cached, r.found = got, found
		}
	}
	if !r.found {
		return State{}
	}
	if age := now.Sub(r.cached.CheckedAt); age > staleAfter {
		r.warn(now, "maintenance: state is stale, treating as open", "checked_at", r.cached.CheckedAt, "age", age.String())
		return State{}
	}
	return r.cached.State
}

// Blocks reports whether surface is closed right now.
func (r *Reader) Blocks(ctx context.Context, surface string) bool {
	return r.Current(ctx).Blocks(surface)
}

func (r *Reader) warn(now time.Time, msg string, args ...any) {
	if now.Sub(r.lastWarn) < warnEvery {
		return
	}
	r.lastWarn = now
	r.log.Warn(msg, args...)
}

// Refuse writes the 503 every closed write path answers.
func Refuse(c *gin.Context, s State) {
	c.Header("Retry-After", "120")
	c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
		"error":   "maintenance",
		"message": s.DisplayMessage(),
		"ends_at": s.EndsAt,
	})
}

// Guard refuses every request it runs on while surface is closed.
func (r *Reader) Guard(surface string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := r.Current(c.Request.Context()); s.Blocks(surface) {
			Refuse(c, s)
			return
		}
		c.Next()
	}
}

// GuardWrites refuses mutating requests while surface is closed. Reads pass,
// and so does any route whose "METHOD /full/path" pattern is in exempt.
func (r *Reader) GuardWrites(surface string, exempt ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		if slices.Contains(exempt, c.Request.Method+" "+c.FullPath()) {
			c.Next()
			return
		}
		if s := r.Current(c.Request.Context()); s.Blocks(surface) {
			Refuse(c, s)
			return
		}
		c.Next()
	}
}

// Handler serves the public state for the Next.js apps.
func (r *Reader) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		s := r.Current(c.Request.Context())
		c.Header("Cache-Control", "public, max-age=15")
		if !s.Active || len(s.Surfaces) == 0 {
			c.JSON(http.StatusOK, gin.H{"active": false, "surfaces": []string{}, "message": nil, "ends_at": nil})
			return
		}
		c.JSON(http.StatusOK, gin.H{"active": true, "surfaces": s.Surfaces, "message": s.DisplayMessage(), "ends_at": s.EndsAt})
	}
}

var errNoMaintenance = errors.New("response has no data.maintenance")

// Static returns a Reader that always serves s, for tests of the routes that
// use one.
func Static(s State) *Reader { return newReader(staticStore{s}, nil, time.Now) }

type staticStore struct{ s State }

func (f staticStore) load(context.Context) (row, bool, error) {
	return row{State: f.s, CheckedAt: time.Now()}, true, nil
}

func (staticStore) save(context.Context, row) error { return nil }

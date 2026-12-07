package google

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// ReplayStore claims a handoff code's jti exactly once.
type ReplayStore interface {
	// Claim records jti and reports whether this was the first claim.
	Claim(ctx context.Context, jti string, expiresAt time.Time) (bool, error)
}

// PostgresReplay is the google_handoff_codes-backed ReplayStore.
type PostgresReplay struct{ db *sql.DB }

// NewPostgresReplay wraps the marketplace connection.
func NewPostgresReplay(db *sql.DB) *PostgresReplay { return &PostgresReplay{db: db} }

// Claim implements ReplayStore. Rows long past expiry are swept on the way.
func (p *PostgresReplay) Claim(ctx context.Context, jti string, expiresAt time.Time) (bool, error) {
	if _, err := p.db.ExecContext(ctx, `DELETE FROM public.google_handoff_codes WHERE expires_at < now() - interval '1 hour'`); err != nil {
		return false, fmt.Errorf("google: sweep handoff codes: %w", err)
	}
	res, err := p.db.ExecContext(ctx,
		`INSERT INTO public.google_handoff_codes (jti, expires_at) VALUES ($1, $2) ON CONFLICT (jti) DO NOTHING`,
		jti, expiresAt)
	if err != nil {
		return false, fmt.Errorf("google: claim handoff code: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

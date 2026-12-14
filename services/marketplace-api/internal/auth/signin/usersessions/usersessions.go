// Package usersessions is the auth-bff registry of active user
// sessions. One row per successful autologin mint. Powers the admin
// "Active sessions" UI (GET /api/v1/sessions, DELETE /api/v1/sessions/:id).
//
// Storage is a Postgres table (see migrations/0002_user_sessions.up.sql).
// The session JWT cookie itself stays the source of truth for auth —
// this table is a side-registry for the UI and for targeted revocation.
package usersessions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Session is a single row in user_sessions.
type Session struct {
	ID           string
	UserID       string
	TenantID     string
	Device       string
	IPAddress    string
	UserAgent    string
	LastActiveAt time.Time
	CreatedAt    time.Time
	RevokedAt    *time.Time
}

// Repository encapsulates DB access for the user_sessions table.
type Repository struct {
	db *sql.DB
}

// NewRepository constructs a Repository. db must be non-nil.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// CreateParams are the fields captured at login time.
type CreateParams struct {
	UserID    string
	TenantID  string
	Device    string
	IPAddress string
	UserAgent string
	// Fingerprint is the deviceguard hash of the user agent. Recording
	// it here is what makes the next login from this device recognised.
	Fingerprint string
	// PasskeyID is the passkey that started this session; empty → NULL.
	// Removing that passkey revokes the sessions it started.
	PasskeyID string
}

// Create inserts a new session row and returns the generated ID.
func (r *Repository) Create(ctx context.Context, p CreateParams) (string, error) {
	if r == nil || r.db == nil {
		return "", nil // no-op if registry is not wired
	}
	id := uuid.NewString()
	const q = `
		INSERT INTO user_sessions (id, user_id, tenant_id, device, ip_address, user_agent, fingerprint, passkey_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, '')::uuid)
	`
	if _, err := r.db.ExecContext(ctx, q, id, p.UserID, p.TenantID, p.Device, p.IPAddress, p.UserAgent, p.Fingerprint, p.PasskeyID); err != nil {
		return "", fmt.Errorf("usersessions: create: %w", err)
	}
	return id, nil
}

// Touch updates last_active_at for a session. Silently succeeds if the
// row doesn't exist — session lookup via ID happens at the JWT layer,
// so a missing row here just means the session was minted before the
// registry existed.
func (r *Repository) Touch(ctx context.Context, id string) error {
	if r == nil || r.db == nil {
		return nil
	}
	const q = `UPDATE user_sessions SET last_active_at = NOW() WHERE id = $1 AND revoked_at IS NULL`
	_, err := r.db.ExecContext(ctx, q, id)
	if err != nil {
		return fmt.Errorf("usersessions: touch: %w", err)
	}
	return nil
}

// startedByLivePasskey holds unless the row names a passkey that has since
// been removed: a passkey sign-in that finished while its passkey was being
// removed must not leave a live session behind. Schema-qualified so it works
// on both the marketplace and platform connections.
const startedByLivePasskey = `(passkey_id IS NULL OR EXISTS (SELECT 1 FROM public.passkeys p WHERE p.id = user_sessions.passkey_id))`

// IsActive reports whether the session row exists, belongs to userID, has
// not been revoked and was not started by a since-removed passkey. Mobile refresh calls it so that revoking a phone in
// the web's session list ends that phone's sign-in.
func (r *Repository) IsActive(ctx context.Context, id, userID string) (bool, error) {
	if r == nil || r.db == nil {
		return true, nil
	}
	var ok bool
	const q = `SELECT EXISTS(SELECT 1 FROM public.user_sessions WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL AND ` + startedByLivePasskey + `)`
	if err := r.db.QueryRowContext(ctx, q, id, userID).Scan(&ok); err != nil {
		return false, fmt.Errorf("usersessions: is active: %w", err)
	}
	return ok, nil
}

// CreatedAt is when the session's full sign-in happened: the row is written
// once per sign-in and never re-stamped (switching tenant or store keeps the
// row). Returns sql.ErrNoRows when the row is missing, revoked, not userID's
// or started by a since-removed passkey.
func (r *Repository) CreatedAt(ctx context.Context, id, userID string) (time.Time, error) {
	if r == nil || r.db == nil {
		return time.Time{}, sql.ErrNoRows
	}
	var at time.Time
	const q = `SELECT created_at FROM public.user_sessions WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL AND ` + startedByLivePasskey
	if err := r.db.QueryRowContext(ctx, q, id, userID).Scan(&at); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, err
		}
		return time.Time{}, fmt.Errorf("usersessions: created at: %w", err)
	}
	return at, nil
}

// ListForUser returns every non-revoked session for the user, newest first.
func (r *Repository) ListForUser(ctx context.Context, userID string) ([]Session, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	const q = `
		SELECT id, user_id, tenant_id, device, ip_address, user_agent, last_active_at, created_at, revoked_at
		FROM user_sessions
		WHERE user_id = $1 AND revoked_at IS NULL
		ORDER BY last_active_at DESC
	`
	rows, err := r.db.QueryContext(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("usersessions: list: %w", err)
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var s Session
		if err := rows.Scan(&s.ID, &s.UserID, &s.TenantID, &s.Device, &s.IPAddress, &s.UserAgent, &s.LastActiveAt, &s.CreatedAt, &s.RevokedAt); err != nil {
			return nil, fmt.Errorf("usersessions: scan: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("usersessions: rows: %w", err)
	}
	return out, nil
}

// ErrNotOwned is returned when a Revoke target belongs to a different user.
var ErrNotOwned = errors.New("usersessions: session does not belong to user")

// Revoke marks a single session revoked. Must match user_id — a user can
// only revoke their own sessions. Returns ErrNotOwned if the row exists
// but belongs to someone else, sql.ErrNoRows if it doesn't exist.
func (r *Repository) Revoke(ctx context.Context, id, userID string) error {
	if r == nil || r.db == nil {
		return nil
	}
	const q = `
		UPDATE user_sessions
		SET revoked_at = NOW()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL
	`
	res, err := r.db.ExecContext(ctx, q, id, userID)
	if err != nil {
		return fmt.Errorf("usersessions: revoke: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("usersessions: rows affected: %w", err)
	}
	if n == 0 {
		// Distinguish "doesn't belong to user" from "already revoked / missing"
		var existsForOtherUser bool
		_ = r.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM user_sessions WHERE id = $1 AND user_id <> $2)`,
			id, userID,
		).Scan(&existsForOtherUser)
		if existsForOtherUser {
			return ErrNotOwned
		}
		return sql.ErrNoRows
	}
	return nil
}

// RevokeAllForUser marks every active session for the user as revoked.
// Used by logout and by the delete-account flow.
func (r *Repository) RevokeAllForUser(ctx context.Context, userID string) error {
	if r == nil || r.db == nil {
		return nil
	}
	const q = `UPDATE user_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`
	if _, err := r.db.ExecContext(ctx, q, userID); err != nil {
		return fmt.Errorf("usersessions: revoke all: %w", err)
	}
	return nil
}

// RevokeByPasskey revokes every active session of userID that passkeyID
// started, and returns how many it revoked. Used when a passkey is removed.
func (r *Repository) RevokeByPasskey(ctx context.Context, userID, passkeyID string) (int64, error) {
	if r == nil || r.db == nil {
		return 0, nil
	}
	const q = `UPDATE public.user_sessions SET revoked_at = NOW() WHERE user_id = $1 AND passkey_id = $2::uuid AND revoked_at IS NULL`
	res, err := r.db.ExecContext(ctx, q, userID, passkeyID)
	if err != nil {
		return 0, fmt.Errorf("usersessions: revoke by passkey: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("usersessions: rows affected: %w", err)
	}
	return n, nil
}

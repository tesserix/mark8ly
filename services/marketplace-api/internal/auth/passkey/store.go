// Package passkey stores WebAuthn credentials and their single-use challenges.
package passkey

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
)

const (
	// MaxPerUser caps registered passkeys per user.
	MaxPerUser = 10
	// ChallengeTTL is how long a ceremony challenge stays valid.
	ChallengeTTL = 5 * time.Minute

	KindRegister = "register"
	KindLogin    = "login"
)

var (
	ErrNotFound     = errors.New("passkey: not found")
	ErrLimitReached = errors.New("passkey: limit reached")
)

type Credential struct {
	ID, UserID, Name                string
	CredentialID, PublicKey, AAGUID []byte
	SignCount                       uint32
	Transports                      []string
	CreatedAt                       time.Time
	LastUsedAt                      *time.Time
}

type Challenge struct {
	ID, Kind, UserID, Origin string
	SessionData              []byte
	ExpiresAt                time.Time
}

type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

const cols = `id, user_id, credential_id, public_key, sign_count, aaguid, transports, name, created_at, last_used_at`

func scan(r interface{ Scan(...any) error }) (Credential, error) {
	var c Credential
	var sc int64
	err := r.Scan(&c.ID, &c.UserID, &c.CredentialID, &c.PublicKey, &sc, &c.AAGUID, pq.Array(&c.Transports), &c.Name, &c.CreatedAt, &c.LastUsedAt)
	c.SignCount = uint32(sc)
	return c, err
}

// Add inserts c and returns its id, or ErrLimitReached at MaxPerUser.
func (s *Store) Add(ctx context.Context, c Credential) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	// Serialise concurrent adds for one user so the count check cannot race.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "passkeys:"+c.UserID); err != nil {
		return "", err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM passkeys WHERE user_id = $1`, c.UserID).Scan(&n); err != nil {
		return "", err
	}
	if n >= MaxPerUser {
		return "", ErrLimitReached
	}
	tr := c.Transports
	if tr == nil {
		tr = []string{}
	}
	var id string
	err = tx.QueryRowContext(ctx,
		`INSERT INTO passkeys (user_id, credential_id, public_key, sign_count, aaguid, transports, name)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		c.UserID, c.CredentialID, c.PublicKey, int64(c.SignCount), c.AAGUID, pq.Array(tr), c.Name).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func (s *Store) ListForUser(ctx context.Context, userID string) ([]Credential, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cols+` FROM passkeys WHERE user_id = $1 ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Credential
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) ByCredentialID(ctx context.Context, credentialID []byte) (Credential, error) {
	c, err := scan(s.db.QueryRowContext(ctx, `SELECT `+cols+` FROM passkeys WHERE credential_id = $1`, credentialID))
	if errors.Is(err, sql.ErrNoRows) {
		return Credential{}, ErrNotFound
	}
	return c, err
}

func (s *Store) Touch(ctx context.Context, id string, signCount uint32, at time.Time) error {
	return one(s.db.ExecContext(ctx, `UPDATE passkeys SET sign_count = $2, last_used_at = $3 WHERE id = $1`, id, int64(signCount), at))
}

func (s *Store) Rename(ctx context.Context, userID, id, name string) error {
	return one(s.db.ExecContext(ctx, `UPDATE passkeys SET name = $3 WHERE id = $1 AND user_id = $2`, id, userID, name))
}

func (s *Store) Remove(ctx context.Context, userID, id string) error {
	return one(s.db.ExecContext(ctx, `DELETE FROM passkeys WHERE id = $1 AND user_id = $2`, id, userID))
}

func (s *Store) RemoveAllForUser(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `DELETE FROM passkeys WHERE user_id = $1 RETURNING id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) UserIDForEmail(ctx context.Context, email string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM auth_identities WHERE lower(email) = lower($1) LIMIT 1`, email).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Store) PutChallenge(ctx context.Context, ch Challenge) (string, error) {
	var uid any
	if ch.UserID != "" {
		uid = ch.UserID
	}
	var id string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO passkey_challenges (kind, user_id, origin, session_data, expires_at) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		ch.Kind, uid, ch.Origin, ch.SessionData, ch.ExpiresAt).Scan(&id)
	return id, err
}

// TakeChallenge atomically consumes a live challenge; anything else is ErrNotFound.
func (s *Store) TakeChallenge(ctx context.Context, id, kind string, now time.Time) (Challenge, error) {
	var ch Challenge
	var uid sql.NullString
	err := s.db.QueryRowContext(ctx,
		`UPDATE passkey_challenges SET used_at = $3
		 WHERE id = $1 AND kind = $2 AND used_at IS NULL AND expires_at > $3
		 RETURNING id, kind, user_id, origin, session_data, expires_at`, id, kind, now).
		Scan(&ch.ID, &ch.Kind, &uid, &ch.Origin, &ch.SessionData, &ch.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Challenge{}, ErrNotFound
	}
	ch.UserID = uid.String
	return ch, err
}

func one(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

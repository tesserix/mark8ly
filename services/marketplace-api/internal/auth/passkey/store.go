// Package passkey stores WebAuthn credentials and their single-use challenges.
package passkey

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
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
	// ErrAlreadyRegistered: the credential id is already stored (for any user).
	ErrAlreadyRegistered = errors.New("passkey: credential already registered")
)

type Credential struct {
	ID, UserID, Name                string
	CredentialID, PublicKey, AAGUID []byte
	SignCount                       uint32
	BackupEligible, BackupState     bool
	Transports                      []string
	CreatedAt                       time.Time
	LastUsedAt                      *time.Time
}

type Challenge struct {
	ID, Kind, UserID, Origin string
	SessionData              []byte
	ExpiresAt                time.Time
}

type Store struct {
	db *sql.DB
	// sellerPool is the seller Cognito pool id: passkeys are for sellers only.
	sellerPool string
}

func NewStore(db *sql.DB, sellerPool string) *Store { return &Store{db: db, sellerPool: sellerPool} }

const cols = `id, user_id, credential_id, public_key, sign_count, aaguid, transports, name, created_at, last_used_at, backup_eligible, backup_state`

func scan(r interface{ Scan(...any) error }) (Credential, error) {
	var c Credential
	var sc int64
	err := r.Scan(&c.ID, &c.UserID, &c.CredentialID, &c.PublicKey, &sc, &c.AAGUID, pq.Array(&c.Transports), &c.Name, &c.CreatedAt, &c.LastUsedAt, &c.BackupEligible, &c.BackupState)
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
	// ON CONFLICT keeps the duplicate check driver-independent: no row back means already registered.
	err = tx.QueryRowContext(ctx,
		`INSERT INTO passkeys (user_id, credential_id, public_key, sign_count, aaguid, transports, name, backup_eligible, backup_state)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT (credential_id) DO NOTHING RETURNING id`,
		c.UserID, c.CredentialID, c.PublicKey, int64(c.SignCount), c.AAGUID, pq.Array(tr), c.Name, c.BackupEligible, c.BackupState).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrAlreadyRegistered
	}
	if err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func (s *Store) ListForUser(ctx context.Context, userID string) ([]Credential, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cols+` FROM public.passkeys WHERE user_id = $1 ORDER BY created_at DESC, id`, userID)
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

// Touch records a sign-in. Backup state may change between uses; eligibility never does.
func (s *Store) Touch(ctx context.Context, id string, signCount uint32, backupState bool, at time.Time) error {
	return one(s.db.ExecContext(ctx, `UPDATE passkeys SET sign_count = $2, backup_state = $3, last_used_at = $4 WHERE id = $1`, id, int64(signCount), backupState, at))
}

func (s *Store) Rename(ctx context.Context, userID, id, name string) error {
	return one(s.db.ExecContext(ctx, `UPDATE passkeys SET name = $3 WHERE id = $1 AND user_id = $2`, id, userID, name))
}

func (s *Store) Remove(ctx context.Context, userID, id string) error {
	return one(s.db.ExecContext(ctx, `DELETE FROM passkeys WHERE id = $1 AND user_id = $2`, id, userID))
}

func (s *Store) RemoveAllForUser(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `DELETE FROM public.passkeys WHERE user_id = $1 RETURNING id`, userID)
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

// UserIDForEmailInPool is the user whose sign-in email is email within one
// Cognito pool, so a shopper with the same email is never matched.
func (s *Store) UserIDForEmailInPool(ctx context.Context, pool, email string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM public.auth_identities WHERE pool = $1 AND lower(email) = lower($2)`, pool, email).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// EmailForUser is the sign-in email auth_identities holds for userID in the
// seller pool.
func (s *Store) EmailForUser(ctx context.Context, userID string) (string, error) {
	var email string
	err := s.db.QueryRowContext(ctx, `SELECT email FROM public.auth_identities WHERE pool = $1 AND user_id = $2 ORDER BY created_at LIMIT 1`, s.sellerPool, userID).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return email, err
}

func (s *Store) PutChallenge(ctx context.Context, ch Challenge) (string, error) {
	var uid any
	if ch.UserID != "" {
		uid = ch.UserID
	}
	// Begin is unauthenticated, so every write also clears long-dead rows
	// (on the expires_at index). Best-effort: a failed purge never fails a begin.
	_, _ = s.db.ExecContext(ctx, `DELETE FROM passkey_challenges WHERE expires_at < now() - interval '1 hour'`)
	var id string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO passkey_challenges (kind, user_id, origin, session_data, expires_at) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		ch.Kind, uid, ch.Origin, ch.SessionData, ch.ExpiresAt).Scan(&id)
	return id, err
}

// TakeChallenge atomically consumes a live challenge; anything else is ErrNotFound.
func (s *Store) TakeChallenge(ctx context.Context, id, kind string, now time.Time) (Challenge, error) {
	// Client-supplied id: a malformed one is simply not found, never a database error.
	u, err := uuid.Parse(id)
	if err != nil {
		return Challenge{}, ErrNotFound
	}
	var ch Challenge
	var uid sql.NullString
	// The canonical form: uuid.Parse also accepts urn:uuid: and braces, which Postgres refuses.
	err = s.db.QueryRowContext(ctx,
		`UPDATE passkey_challenges SET used_at = $3
		 WHERE id = $1 AND kind = $2 AND used_at IS NULL AND expires_at > $3
		 RETURNING id, kind, user_id, origin, session_data, expires_at`, u.String(), kind, now).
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

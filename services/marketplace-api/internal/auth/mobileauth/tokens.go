// Package mobileauth is the merchant app's sign-in on the Cognito seller
// pool: the public /api/v1/mobile/admin/auth/* routes and the bearer-token
// verifier for the rest of the mobile admin group.
//
// The phone never talks to Cognito. It sends the password here, the API
// checks it with identity.Cognito, runs the same post-identity gauntlet the
// web sign-in runs (roles, authenticator code, new-device email code,
// session registry, audit), and answers with a mark8ly access token and
// refresh token. The wire shape is the one the app already speaks
// (packages/mobile-shared/auth), so the app's sign-in screens work against
// either backend.
package mobileauth

import (
	"context"
	"errors"
	"time"

	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/auth/session"
)

// Token kinds, carried in session.Session.AuthContext. A bearer must be an
// access token and a refresh call must carry a refresh token, so neither can
// stand in for the other, and a web session cookie (AuthContext "" or
// "staff") is neither.
const (
	KindAccess  = "mobile"
	KindRefresh = "mobile_refresh"
)

// Lifetimes. The access token is short because it is checked without a
// database read; the refresh token is long so a merchant is not signed out
// of their phone every week, and is checked against the session registry
// on every use, so a revoke takes effect within one access lifetime.
const (
	AccessTTL  = time.Hour
	RefreshTTL = 60 * 24 * time.Hour
)

// Tokens is a minted pair.
type Tokens struct {
	Access    string
	Refresh   string
	ExpiresIn int // seconds until Access expires
}

// Identity is who a token pair is for.
type Identity struct {
	UID       string
	Email     string
	TenantID  string
	SessionID string // user_sessions row; "" when the registry write failed
}

// Codec mints and opens mobile tokens with the session Manager's AES-GCM key.
type Codec struct {
	sessions *session.Manager
	now      func() time.Time
}

// NewCodec returns a Codec on the given session manager.
func NewCodec(m *session.Manager) *Codec { return &Codec{sessions: m, now: time.Now} }

// Mint returns a fresh access and refresh token for id.
func (c *Codec) Mint(id Identity) (Tokens, error) {
	now := c.now()
	base := session.Session{UID: id.UID, Email: id.Email, TenantID: id.TenantID, SessionID: id.SessionID, IssuedAt: now}

	access := base
	access.AuthContext = KindAccess
	access.ExpiresAt = now.Add(AccessTTL)
	a, err := c.sessions.EncodeSession(access)
	if err != nil {
		return Tokens{}, err
	}

	refresh := base
	refresh.AuthContext = KindRefresh
	refresh.ExpiresAt = now.Add(RefreshTTL)
	r, err := c.sessions.EncodeSession(refresh)
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{Access: a, Refresh: r, ExpiresIn: int(AccessTTL.Seconds())}, nil
}

// ErrWrongKind is a valid, unexpired token of the other kind.
var ErrWrongKind = errors.New("mobileauth: wrong token kind")

// Open decodes a token and checks its kind.
func (c *Codec) Open(token, kind string) (*session.Session, error) {
	s, err := c.sessions.Decode(token)
	if err != nil {
		return nil, err
	}
	if s.AuthContext != kind || s.UID == "" {
		return nil, ErrWrongKind
	}
	return s, nil
}

// Verifier is the auth.TokenVerifier for the mobile admin group: it accepts
// mobile access tokens only.
type Verifier struct{ codec *Codec }

// NewVerifier returns a Verifier.
func NewVerifier(c *Codec) *Verifier { return &Verifier{codec: c} }

var _ auth.TokenVerifier = (*Verifier)(nil)

// Verify implements auth.TokenVerifier. The tenant is deliberately left
// empty: tenancy on the mobile group comes only from TenantFromRequest's
// role check on X-Acting-Tenant-Id (see auth.TokenClaims).
func (v *Verifier) Verify(_ context.Context, token string) (*auth.TokenClaims, error) {
	s, err := v.codec.Open(token, KindAccess)
	if err != nil {
		return nil, auth.ErrInvalidToken
	}
	return &auth.TokenClaims{UserID: s.UID}, nil
}

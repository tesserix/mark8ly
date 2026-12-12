package identity

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

// ErrGoogleCleanupPending means Google is persisted and app password access is denied,
// but Cognito credential cleanup needs a verified retry.
var ErrGoogleCleanupPending = errors.New("google credential cleanup pending")

type googleLink struct {
	Subject         string
	PasswordRemoved bool
}

type googleLinks interface {
	get(context.Context, string, string) (googleLink, error)
	bind(context.Context, string, string, string, string) error
	removedPassword(context.Context, string, string) error
	passwordAllowed(context.Context, string, string) (bool, error)
}

// SignInMethods is the persisted sign-in policy, including incomplete provider cleanup.
type SignInMethods struct {
	Google, Password, PasswordRemovalPending bool
}

// SignInMethods reports the methods this account can actually use.
func (c *Cognito) SignInMethods(ctx context.Context, userID string) (SignInMethods, error) {
	link, err := c.links.get(ctx, c.poolID, userID)
	if err != nil {
		return SignInMethods{}, err
	}
	return SignInMethods{Google: link.Subject != "", Password: link.Subject == "", PasswordRemovalPending: link.Subject != "" && !link.PasswordRemoved}, nil
}

func (c *Cognito) passwordAllowed(ctx context.Context, email string) (bool, error) {
	allowed, err := c.links.passwordAllowed(ctx, c.poolID, strings.TrimSpace(email))
	if err != nil {
		return false, fmt.Errorf("read sign-in policy: %w", idperr.ErrUnavailable)
	}
	return allowed, nil
}

// ValidateGoogle refuses a different Google identity after an account is bound.
func (c *Cognito) ValidateGoogle(ctx context.Context, userID, subject string) error {
	return c.ValidateSocial(ctx, userID, "google", subject)
}

// ValidateSocial enforces Google-only access for native social sign-in too.
func (c *Cognito) ValidateSocial(ctx context.Context, userID, provider, subject string) error {
	if subject == "" {
		return idperr.ErrInvalidCredentials
	}
	link, err := c.links.get(ctx, c.poolID, userID)
	if err != nil {
		return fmt.Errorf("read Google identity: %w", idperr.ErrUnavailable)
	}
	if link.Subject != "" && (provider != "google" || link.Subject != subject) {
		return idperr.ErrInvalidCredentials
	}
	return nil
}

// LinkGoogleOnly first persists the verified Google identity and disables app
// password/reset access. Cognito has no delete-password operation: replace the
// old credential with an undisclosed random value. If cleanup fails, Google
// access remains usable, password access stays denied, and retry finishes it.
func (c *Cognito) LinkGoogleOnly(ctx context.Context, userID, email, subject string) (err error) {
	if strings.TrimSpace(subject) == "" {
		return idperr.ErrInvalidCredentials
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	enabled, err := c.AccountEnabled(ctx, userID)
	if err != nil {
		return err
	}
	if !enabled {
		return idperr.ErrInvalidCredentials
	}
	if err := c.links.bind(ctx, c.poolID, userID, strings.TrimSpace(email), subject); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("%w: %w", ErrGoogleCleanupPending, err)
		}
	}()
	link, err := c.links.get(ctx, c.poolID, userID)
	if err != nil {
		return err
	}
	if link.PasswordRemoved {
		return nil
	}
	sub, err := c.ids.subByUserID(ctx, c.poolID, userID)
	if err != nil {
		return err
	}
	if sub == "" {
		return idperr.ErrUserNotFound
	}
	raw := make([]byte, 48)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Errorf("generate replacement credential: %w", idperr.ErrUnavailable)
	}
	prefix := []byte{'A' + raw[0]%26, 'a' + raw[1]%26, '0' + raw[2]%10, '!'}
	password := string(prefix) + base64.RawURLEncoding.EncodeToString(raw)
	if _, err := c.api.AdminSetUserPassword(ctx, &cip.AdminSetUserPasswordInput{UserPoolId: aws.String(c.poolID), Username: aws.String(sub), Password: &password, Permanent: true}); err != nil {
		return fmt.Errorf("google linked; credential cleanup pending: %w", idperr.ErrUnavailable)
	}
	return c.links.removedPassword(ctx, c.poolID, userID)
}

type sqlGoogleLinks struct{ db *sql.DB }

func (s sqlGoogleLinks) get(ctx context.Context, pool, userID string) (googleLink, error) {
	var link googleLink
	err := s.db.QueryRowContext(ctx, `SELECT g.google_subject, g.password_removed_at IS NOT NULL
 FROM public.seller_google_links g JOIN public.auth_identities a USING(cognito_sub)
 WHERE a.pool=$1 AND a.user_id=$2`, pool, userID).Scan(&link.Subject, &link.PasswordRemoved)
	if errors.Is(err, sql.ErrNoRows) {
		return googleLink{}, nil
	}
	return link, err
}
func (s sqlGoogleLinks) bind(ctx context.Context, pool, userID, email, subject string) error {
	result, err := s.db.ExecContext(ctx, `INSERT INTO public.seller_google_links(cognito_sub,google_subject)
 SELECT cognito_sub,$4 FROM public.auth_identities WHERE pool=$1 AND user_id=$2 AND lower(email)=lower($3)
 ON CONFLICT DO NOTHING`, pool, userID, email, subject)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var valid bool
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.seller_google_links g JOIN public.auth_identities a USING(cognito_sub)
 WHERE a.pool=$1 AND a.user_id=$2 AND lower(a.email)=lower($3) AND g.google_subject=$4)`, pool, userID, email, subject).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return ErrLinkConflict
	}
	return nil
}
func (s sqlGoogleLinks) removedPassword(ctx context.Context, pool, userID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE public.seller_google_links g SET password_removed_at=now(),updated_at=now()
 FROM public.auth_identities a WHERE a.cognito_sub=g.cognito_sub AND a.pool=$1 AND a.user_id=$2`, pool, userID)
	return err
}
func (s sqlGoogleLinks) passwordAllowed(ctx context.Context, pool, email string) (bool, error) {
	var blocked bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.seller_google_links g JOIN public.auth_identities a USING(cognito_sub)
 WHERE a.pool=$1 AND lower(a.email)=lower($2))`, pool, email).Scan(&blocked)
	return !blocked, err
}

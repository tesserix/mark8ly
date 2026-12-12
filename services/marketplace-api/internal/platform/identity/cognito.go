package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"

	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
	"github.com/mark8ly/marketplace-api/internal/platform/zitadeladmin"
)

// CognitoAPI is the part of *cognitoidentityprovider.Client Cognito uses.
type CognitoAPI interface {
	AdminCreateUser(ctx context.Context, in *cip.AdminCreateUserInput, optFns ...func(*cip.Options)) (*cip.AdminCreateUserOutput, error)
	AdminGetUser(ctx context.Context, in *cip.AdminGetUserInput, optFns ...func(*cip.Options)) (*cip.AdminGetUserOutput, error)
	AdminSetUserPassword(ctx context.Context, in *cip.AdminSetUserPasswordInput, optFns ...func(*cip.Options)) (*cip.AdminSetUserPasswordOutput, error)
	AdminDeleteUser(ctx context.Context, in *cip.AdminDeleteUserInput, optFns ...func(*cip.Options)) (*cip.AdminDeleteUserOutput, error)
	ForgotPassword(ctx context.Context, in *cip.ForgotPasswordInput, optFns ...func(*cip.Options)) (*cip.ForgotPasswordOutput, error)
	ConfirmForgotPassword(ctx context.Context, in *cip.ConfirmForgotPasswordInput, optFns ...func(*cip.Options)) (*cip.ConfirmForgotPasswordOutput, error)
	InitiateAuth(ctx context.Context, in *cip.InitiateAuthInput, optFns ...func(*cip.Options)) (*cip.InitiateAuthOutput, error)
}

// ErrNotLinked means Cognito accepted the password but the account maps to
// no mark8ly user, so it must not get a session.
var ErrNotLinked = errors.New("cognito: account is not linked to a mark8ly user")

// Cognito is the Provider for one Cognito user pool (the seller pool). Users
// are created with their email as the username. Every account is recorded in
// public.auth_identities, which maps its sub to the mark8ly user id: the sub
// itself for an account created here, the old id for a migrated one.
//
// The app client must have no client secret (ForgotPassword is called without
// a SECRET_HASH).
type Cognito struct {
	api      CognitoAPI
	ids      identities
	links    googleLinks
	poolID   string
	clientID string
}

var _ Provider = (*Cognito)(nil)

// NewCognito builds the Cognito provider. db is the platform connection.
func NewCognito(api CognitoAPI, db *sql.DB, poolID, clientID string) *Cognito {
	return &Cognito{api: api, ids: sqlIdentities{db}, links: sqlGoogleLinks{db}, poolID: poolID, clientID: clientID}
}

// ProvisionStaff returns the mapped id for an email that already has one.
// Otherwise it creates the account (no Cognito email: onboarding and
// invitations have already proven the address), sets its password, and maps
// it (see ensureAccount for retries and accounts that already exist).
func (c *Cognito) ProvisionStaff(ctx context.Context, email, first, last, password string) (string, error) {
	email = strings.TrimSpace(email)
	if id, err := c.ids.userIDByEmail(ctx, c.poolID, email); err != nil || id != "" {
		return id, err
	}

	attrs := []types.AttributeType{}
	if first != "" {
		attrs = append(attrs, types.AttributeType{Name: aws.String("given_name"), Value: aws.String(first)})
	}
	if last != "" {
		attrs = append(attrs, types.AttributeType{Name: aws.String("family_name"), Value: aws.String(last)})
	}
	sub, err := c.ensureAccount(ctx, email, password, attrs)
	if err != nil {
		return "", err
	}

	if err := c.ids.insert(ctx, sub, c.poolID, sub, email); err != nil {
		return "", err
	}
	// Re-read: a concurrent provision of the same email may have mapped it first.
	id, err := c.ids.userIDByEmail(ctx, c.poolID, email)
	if err == nil && id == "" {
		// The insert hit the sub key: this Cognito account is mapped under
		// another email. Never hand back an empty user id.
		return "", fmt.Errorf("cognito: account is mapped under a different email: %w", idperr.ErrUnavailable)
	}
	return id, err
}

// ensureAccount creates the Cognito account for email (verified, no Cognito
// email) with password set permanently, and returns its sub. A previous
// attempt that created the account but failed on the password is finished
// rather than refused; an account that already has its own password keeps it.
func (c *Cognito) ensureAccount(ctx context.Context, email, password string, extra []types.AttributeType) (string, error) {
	attrs := append([]types.AttributeType{
		{Name: aws.String("email"), Value: aws.String(email)},
		{Name: aws.String("email_verified"), Value: aws.String("true")},
	}, extra...)
	var sub string
	needsPassword := true
	created, err := c.api.AdminCreateUser(ctx, &cip.AdminCreateUserInput{
		UserPoolId:     &c.poolID,
		Username:       &email,
		MessageAction:  types.MessageActionTypeSuppress,
		UserAttributes: attrs,
	})
	var exists *types.UsernameExistsException
	switch {
	case err == nil:
		sub = attribute(created.User.Attributes, "sub")
	case errors.As(err, &exists):
		got, gerr := c.api.AdminGetUser(ctx, &cip.AdminGetUserInput{UserPoolId: &c.poolID, Username: &email})
		if gerr != nil {
			return "", MapCognitoError(gerr)
		}
		sub = attribute(got.UserAttributes, "sub")
		needsPassword = got.UserStatus == types.UserStatusTypeForceChangePassword
	default:
		return "", MapCognitoError(err)
	}
	if sub == "" {
		return "", fmt.Errorf("cognito: account for email has no sub: %w", idperr.ErrUnavailable)
	}

	if needsPassword {
		if _, err := c.api.AdminSetUserPassword(ctx, &cip.AdminSetUserPasswordInput{
			UserPoolId: &c.poolID,
			Username:   &email,
			Password:   &password,
			Permanent:  true,
		}); err != nil {
			return "", MapCognitoError(err)
		}
	}
	return sub, nil
}

// ErrLinkConflict means the email or the user id is already linked to
// something else in the pool.
var ErrLinkConflict = errors.New("cognito: already linked elsewhere")

// LinkExisting gives the existing mark8ly user userID a sign-in account for
// email, mapped to userID rather than to the new sub (moving users off
// Zitadel). password is set permanently, so the account is never left in
// FORCE_CHANGE_PASSWORD, where Cognito refuses ForgotPassword. Idempotent: an
// existing account or mapping for this email and user is reused. The email
// mapped to another user, or the user mapped under another email or account,
// is ErrLinkConflict.
func (c *Cognito) LinkExisting(ctx context.Context, email, userID, password string) error {
	email = strings.TrimSpace(email)
	id, err := c.ids.userIDByEmail(ctx, c.poolID, email)
	if err != nil {
		return err
	}
	if id != "" && id != userID {
		return fmt.Errorf("email is linked to another user: %w", ErrLinkConflict)
	}
	if id == "" {
		// One login per user: DeleteAccount removes only one mapping.
		if mapped, err := c.ids.subByUserID(ctx, c.poolID, userID); err != nil {
			return err
		} else if mapped != "" {
			return fmt.Errorf("user is linked under another email: %w", ErrLinkConflict)
		}
	}
	sub, err := c.ensureAccount(ctx, email, password, nil)
	if err != nil {
		return err
	}
	if err := c.ids.insert(ctx, sub, c.poolID, userID, email); err != nil {
		return err
	}
	// The insert is a no-op when the sub is already mapped: make sure it is ours.
	if id, _, err := c.ids.userBySub(ctx, c.poolID, sub); err != nil {
		return err
	} else if id != userID {
		return fmt.Errorf("account is linked to another user: %w", ErrLinkConflict)
	}
	return nil
}

// ResolveUserIDByEmail answers from auth_identities.
func (c *Cognito) ResolveUserIDByEmail(ctx context.Context, email string) (string, error) {
	id, err := c.ids.userIDByEmail(ctx, c.poolID, strings.TrimSpace(email))
	if err == nil && id == "" {
		return "", idperr.ErrUserNotFound
	}
	return id, err
}

// AccountEnabled reports whether the Cognito account mapped to userID is
// enabled. idperr.ErrUserNotFound when there is no mapping or no account.
// Cognito accepts the sub as the username.
func (c *Cognito) AccountEnabled(ctx context.Context, userID string) (bool, error) {
	sub, err := c.ids.subByUserID(ctx, c.poolID, userID)
	if err != nil {
		return false, err
	}
	if sub == "" {
		return false, idperr.ErrUserNotFound
	}
	out, err := c.api.AdminGetUser(ctx, &cip.AdminGetUserInput{UserPoolId: &c.poolID, Username: &sub})
	if err != nil {
		return false, MapCognitoError(err)
	}
	return out.Enabled, nil
}

// SendPasswordResetCode has Cognito email the user a reset code.
func (c *Cognito) SendPasswordResetCode(ctx context.Context, email string) error {
	email = strings.TrimSpace(email)
	if allowed, err := c.passwordAllowed(ctx, email); err != nil {
		return err
	} else if !allowed {
		return idperr.ErrUserNotFound
	}
	_, err := c.api.ForgotPassword(ctx, &cip.ForgotPasswordInput{ClientId: &c.clientID, Username: &email})
	return MapCognitoError(err)
}

// ResetPassword redeems the emailed code.
func (c *Cognito) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	email, code = strings.TrimSpace(email), strings.TrimSpace(code)
	if allowed, err := c.passwordAllowed(ctx, email); err != nil {
		return err
	} else if !allowed {
		return idperr.ErrInvalidOobCode
	}
	_, err := c.api.ConfirmForgotPassword(ctx, &cip.ConfirmForgotPasswordInput{
		ClientId:         &c.clientID,
		Username:         &email,
		ConfirmationCode: &code,
		Password:         &newPassword,
	})
	return MapCognitoError(err)
}

// DeleteAccount deletes the Cognito user mapped to userID, then the mapping.
// Cognito accepts the sub as the username.
func (c *Cognito) DeleteAccount(ctx context.Context, userID string) error {
	sub, err := c.ids.subByUserID(ctx, c.poolID, userID)
	if err != nil || sub == "" {
		return err
	}
	_, err = c.api.AdminDeleteUser(ctx, &cip.AdminDeleteUserInput{UserPoolId: &c.poolID, Username: &sub})
	if err != nil && !errors.Is(MapCognitoError(err), idperr.ErrUserNotFound) {
		return MapCognitoError(err)
	}
	return c.ids.delete(ctx, sub)
}

// SignIn checks email and password with Cognito (USER_PASSWORD_AUTH) and
// returns the mark8ly user id and email auth_identities holds for the
// account's sub. Failures are idperr's sign-in sentinels; an account with
// no mapping is ErrNotLinked.
func (c *Cognito) SignIn(ctx context.Context, email, password string) (userID, mappedEmail string, err error) {
	email = strings.TrimSpace(email)
	if allowed, err := c.passwordAllowed(ctx, email); err != nil {
		return "", "", err
	} else if !allowed {
		return "", "", idperr.ErrInvalidCredentials
	}
	out, err := c.api.InitiateAuth(ctx, &cip.InitiateAuthInput{
		ClientId:       &c.clientID,
		AuthFlow:       types.AuthFlowTypeUserPasswordAuth,
		AuthParameters: map[string]string{"USERNAME": email, "PASSWORD": password},
	})
	if err != nil {
		return "", "", MapSignInError(err)
	}
	if out.AuthenticationResult == nil {
		if out.ChallengeName == types.ChallengeNameTypeNewPasswordRequired {
			return "", "", fmt.Errorf("cognito: %w", idperr.ErrPasswordResetRequired)
		}
		return "", "", fmt.Errorf("cognito: unexpected challenge %s: %w", out.ChallengeName, idperr.ErrUnavailable)
	}
	got, err := c.api.AdminGetUser(ctx, &cip.AdminGetUserInput{UserPoolId: &c.poolID, Username: &email})
	if err != nil {
		return "", "", MapCognitoError(err)
	}
	sub := attribute(got.UserAttributes, "sub")
	if sub == "" {
		return "", "", fmt.Errorf("cognito: account has no sub: %w", idperr.ErrUnavailable)
	}
	userID, mappedEmail, err = c.ids.userBySub(ctx, c.poolID, sub)
	if err == nil && userID == "" {
		return "", "", ErrNotLinked
	}
	if err == nil {
		if allowed, e := c.passwordAllowed(ctx, email); e != nil {
			return "", "", e
		} else if !allowed {
			return "", "", idperr.ErrInvalidCredentials
		}
	}
	return userID, mappedEmail, err
}

// MapSignInError classifies an InitiateAuth failure. Cognito reports a
// locked-out account as NotAuthorizedException with this message only.
func MapSignInError(err error) error {
	var (
		notAuth     *types.NotAuthorizedException
		notFound    *types.UserNotFoundException
		unconfirmed *types.UserNotConfirmedException
		reset       *types.PasswordResetRequiredException
	)
	switch {
	case errors.As(err, &notAuth):
		if strings.Contains(strings.ToLower(notAuth.ErrorMessage()), "attempts exceeded") {
			return fmt.Errorf("cognito: %w", idperr.ErrTooManyAttempts)
		}
		return fmt.Errorf("cognito: %w", idperr.ErrInvalidCredentials)
	case errors.As(err, &notFound):
		return fmt.Errorf("cognito: %w", idperr.ErrInvalidCredentials)
	case errors.As(err, &unconfirmed):
		return fmt.Errorf("cognito: %w", idperr.ErrNotConfirmed)
	case errors.As(err, &reset):
		return fmt.Errorf("cognito: %w", idperr.ErrPasswordResetRequired)
	}
	return MapCognitoError(err)
}

func attribute(attrs []types.AttributeType, name string) string {
	for _, a := range attrs {
		if aws.ToString(a.Name) == name {
			return aws.ToString(a.Value)
		}
	}
	return ""
}

// cognitoPasswordRules maps InvalidPasswordException message fragments to the
// rule password_policy.go names. Cognito has no per-rule error codes.
var cognitoPasswordRules = []struct{ fragment, rule string }{
	{"not long enough", zitadeladmin.RuleTooShort},
	{"uppercase", zitadeladmin.RuleNoUppercase},
	{"lowercase", zitadeladmin.RuleNoLowercase},
	{"numeric", zitadeladmin.RuleNoNumber},
	{"symbol", zitadeladmin.RuleNoSymbol},
}

// MapCognitoError classifies a Cognito failure into idperr's sentinels.
func MapCognitoError(err error) error {
	if err == nil {
		return nil
	}
	var (
		notFound     *types.UserNotFoundException
		mismatch     *types.CodeMismatchException
		expired      *types.ExpiredCodeException
		weak         *types.InvalidPasswordException
		limit        *types.LimitExceededException
		tooMany      *types.TooManyRequestsException
		tooManyTries *types.TooManyFailedAttemptsException
	)
	switch {
	case errors.As(err, &notFound):
		return fmt.Errorf("cognito: %w", idperr.ErrUserNotFound)
	case errors.As(err, &mismatch), errors.As(err, &expired):
		return fmt.Errorf("cognito: %w", idperr.ErrInvalidOobCode)
	case errors.As(err, &limit), errors.As(err, &tooMany), errors.As(err, &tooManyTries):
		return fmt.Errorf("cognito: %w", idperr.ErrTooManyAttempts)
	case errors.As(err, &weak):
		// The message names the broken rule and never contains the password.
		cause := fmt.Errorf("cognito: %w: %s", idperr.ErrWeakPassword, weak.ErrorMessage())
		msg := strings.ToLower(weak.ErrorMessage())
		for _, r := range cognitoPasswordRules {
			if strings.Contains(msg, r.fragment) {
				return zitadeladmin.NewPasswordPolicyError(r.rule, "InvalidPasswordException", cause)
			}
		}
		return cause
	}
	return fmt.Errorf("cognito: %w", err)
}

// identities is public.auth_identities.
type identities interface {
	// userIDByEmail returns "" when the email is not mapped.
	userIDByEmail(ctx context.Context, pool, email string) (string, error)
	// userBySub returns "" when the sub is not mapped in pool.
	userBySub(ctx context.Context, pool, sub string) (userID, email string, err error)
	// subByUserID returns "" when the user id is not mapped.
	subByUserID(ctx context.Context, pool, userID string) (string, error)
	// insert does nothing when the sub or the email is already mapped.
	insert(ctx context.Context, sub, pool, userID, email string) error
	delete(ctx context.Context, sub string) error
}

// sqlIdentities qualifies the table: the platform connection runs with
// search_path=platform and auth_identities is in public.
type sqlIdentities struct{ db *sql.DB }

func (s sqlIdentities) one(ctx context.Context, query string, args ...any) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s sqlIdentities) userIDByEmail(ctx context.Context, pool, email string) (string, error) {
	return s.one(ctx, `SELECT user_id FROM public.auth_identities WHERE pool = $1 AND lower(email) = lower($2)`, pool, email)
}

func (s sqlIdentities) userBySub(ctx context.Context, pool, sub string) (string, string, error) {
	var userID, email string
	err := s.db.QueryRowContext(ctx, `SELECT user_id, email FROM public.auth_identities WHERE cognito_sub = $1 AND pool = $2`, sub, pool).Scan(&userID, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return userID, email, err
}

func (s sqlIdentities) subByUserID(ctx context.Context, pool, userID string) (string, error) {
	return s.one(ctx, `SELECT cognito_sub FROM public.auth_identities WHERE pool = $1 AND user_id = $2 LIMIT 1`, pool, userID)
}

func (s sqlIdentities) insert(ctx context.Context, sub, pool, userID, email string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO public.auth_identities (cognito_sub, pool, user_id, email)
		VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, sub, pool, userID, email)
	return err
}

func (s sqlIdentities) delete(ctx context.Context, sub string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM public.auth_identities WHERE cognito_sub = $1`, sub)
	return err
}

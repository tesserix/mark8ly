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
}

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
	poolID   string
	clientID string
}

var _ Provider = (*Cognito)(nil)

// NewCognito builds the Cognito provider. db is the platform connection.
func NewCognito(api CognitoAPI, db *sql.DB, poolID, clientID string) *Cognito {
	return &Cognito{api: api, ids: sqlIdentities{db}, poolID: poolID, clientID: clientID}
}

// ProvisionStaff returns the mapped id for an email that already has one.
// Otherwise it creates the account (no Cognito email: onboarding and
// invitations have already proven the address), sets its password, and maps
// it. A previous attempt that created the account but failed on the password
// is finished rather than refused; an unmapped account that already has its
// own password is mapped and keeps it.
func (c *Cognito) ProvisionStaff(ctx context.Context, email, first, last, password string) (string, error) {
	email = strings.TrimSpace(email)
	if id, err := c.ids.userIDByEmail(ctx, c.poolID, email); err != nil || id != "" {
		return id, err
	}

	attrs := []types.AttributeType{
		{Name: aws.String("email"), Value: aws.String(email)},
		{Name: aws.String("email_verified"), Value: aws.String("true")},
	}
	if first != "" {
		attrs = append(attrs, types.AttributeType{Name: aws.String("given_name"), Value: aws.String(first)})
	}
	if last != "" {
		attrs = append(attrs, types.AttributeType{Name: aws.String("family_name"), Value: aws.String(last)})
	}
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
			return "", mapCognitoError(gerr)
		}
		sub = attribute(got.UserAttributes, "sub")
		needsPassword = got.UserStatus == types.UserStatusTypeForceChangePassword
	default:
		return "", mapCognitoError(err)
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
			return "", mapCognitoError(err)
		}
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

// ResolveUserIDByEmail answers from auth_identities.
func (c *Cognito) ResolveUserIDByEmail(ctx context.Context, email string) (string, error) {
	id, err := c.ids.userIDByEmail(ctx, c.poolID, strings.TrimSpace(email))
	if err == nil && id == "" {
		return "", idperr.ErrUserNotFound
	}
	return id, err
}

// SendPasswordResetCode has Cognito email the user a reset code.
func (c *Cognito) SendPasswordResetCode(ctx context.Context, email string) error {
	email = strings.TrimSpace(email)
	_, err := c.api.ForgotPassword(ctx, &cip.ForgotPasswordInput{ClientId: &c.clientID, Username: &email})
	return mapCognitoError(err)
}

// ResetPassword redeems the emailed code.
func (c *Cognito) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	email, code = strings.TrimSpace(email), strings.TrimSpace(code)
	_, err := c.api.ConfirmForgotPassword(ctx, &cip.ConfirmForgotPasswordInput{
		ClientId:         &c.clientID,
		Username:         &email,
		ConfirmationCode: &code,
		Password:         &newPassword,
	})
	return mapCognitoError(err)
}

// DeleteAccount deletes the Cognito user mapped to userID, then the mapping.
// Cognito accepts the sub as the username.
func (c *Cognito) DeleteAccount(ctx context.Context, userID string) error {
	sub, err := c.ids.subByUserID(ctx, c.poolID, userID)
	if err != nil || sub == "" {
		return err
	}
	_, err = c.api.AdminDeleteUser(ctx, &cip.AdminDeleteUserInput{UserPoolId: &c.poolID, Username: &sub})
	if err != nil && !errors.Is(mapCognitoError(err), idperr.ErrUserNotFound) {
		return mapCognitoError(err)
	}
	return c.ids.delete(ctx, sub)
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

// mapCognitoError classifies a Cognito failure into idperr's sentinels.
func mapCognitoError(err error) error {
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

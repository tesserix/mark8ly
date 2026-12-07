package customer

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

// ErrAccountDisabled: the shopper account exists but is disabled.
var ErrAccountDisabled = errors.New("customer: account disabled")

// AccountsAPI is the part of the Cognito client Accounts uses.
type AccountsAPI interface {
	AdminGetUser(ctx context.Context, in *cip.AdminGetUserInput, optFns ...func(*cip.Options)) (*cip.AdminGetUserOutput, error)
	AdminCreateUser(ctx context.Context, in *cip.AdminCreateUserInput, optFns ...func(*cip.Options)) (*cip.AdminCreateUserOutput, error)
	AdminDeleteUser(ctx context.Context, in *cip.AdminDeleteUserInput, optFns ...func(*cip.Options)) (*cip.AdminDeleteUserOutput, error)
}

// Accounts finds or creates shopper-pool accounts for an email an outside
// provider (Google) has already verified.
type Accounts struct {
	api    AccountsAPI
	poolID string
}

// NewAccounts builds Accounts over the shoppers pool.
func NewAccounts(api AccountsAPI, poolID string) *Accounts {
	return &Accounts{api: api, poolID: poolID}
}

// EnsureShopper returns the sub of the shopper account for email, creating
// it (email verified, no Cognito email) when there is none. An UNCONFIRMED
// account from an abandoned password sign-up has no proven owner and is
// replaced, as register does.
func (a *Accounts) EnsureShopper(ctx context.Context, email string) (string, error) {
	got, err := a.api.AdminGetUser(ctx, &cip.AdminGetUserInput{UserPoolId: &a.poolID, Username: &email})
	var notFound *types.UserNotFoundException
	switch {
	case errors.As(err, &notFound):
	case err != nil:
		return "", fmt.Errorf("customer: get user: %w", err)
	case !got.Enabled:
		return "", ErrAccountDisabled
	case got.UserStatus != types.UserStatusTypeUnconfirmed:
		if sub := subOf(got.UserAttributes); sub != "" {
			return sub, nil
		}
		return "", errors.New("customer: account has no sub")
	default:
		if _, err := a.api.AdminDeleteUser(ctx, &cip.AdminDeleteUserInput{UserPoolId: &a.poolID, Username: &email}); err != nil {
			return "", fmt.Errorf("customer: delete unconfirmed user: %w", err)
		}
	}
	out, err := a.api.AdminCreateUser(ctx, &cip.AdminCreateUserInput{
		UserPoolId:    &a.poolID,
		Username:      &email,
		MessageAction: types.MessageActionTypeSuppress,
		UserAttributes: []types.AttributeType{
			{Name: aws.String("email"), Value: aws.String(email)},
			{Name: aws.String("email_verified"), Value: aws.String("true")},
		},
	})
	if err != nil {
		return "", fmt.Errorf("customer: create user: %w", err)
	}
	if out.User == nil || subOf(out.User.Attributes) == "" {
		return "", errors.New("customer: created user has no sub")
	}
	return subOf(out.User.Attributes), nil
}

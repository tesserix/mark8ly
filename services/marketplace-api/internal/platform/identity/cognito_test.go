package identity

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"

	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
	"github.com/mark8ly/marketplace-api/internal/platform/zitadeladmin"
)

const (
	testPool   = "ap-south-1_pool"
	testClient = "client-id"
)

// fakeCognito records every call and answers from a tiny in-memory pool.
type fakeCognito struct {
	users map[string]*fakeUser // by username (email)
	calls []string

	setPasswordErr error
	confirmErr     error
	initiateErr    error
	nextSub        string
}

type fakeUser struct {
	sub, password string
	status        types.UserStatusType
	attrs         []types.AttributeType
	messageAction types.MessageActionType
	disabled      bool
}

func newFakeCognito() *fakeCognito {
	return &fakeCognito{users: map[string]*fakeUser{}, nextSub: "sub-new"}
}

func (f *fakeCognito) userBySub(sub string) (string, *fakeUser) {
	for name, u := range f.users {
		if u.sub == sub {
			return name, u
		}
	}
	return "", nil
}

func (f *fakeCognito) AdminCreateUser(_ context.Context, in *cip.AdminCreateUserInput, _ ...func(*cip.Options)) (*cip.AdminCreateUserOutput, error) {
	f.calls = append(f.calls, "AdminCreateUser")
	if *in.UserPoolId != testPool {
		return nil, errors.New("wrong pool")
	}
	if _, ok := f.users[*in.Username]; ok {
		return nil, &types.UsernameExistsException{}
	}
	u := &fakeUser{sub: f.nextSub, status: types.UserStatusTypeForceChangePassword, attrs: in.UserAttributes, messageAction: in.MessageAction}
	f.users[*in.Username] = u
	sub := u.sub
	return &cip.AdminCreateUserOutput{User: &types.UserType{
		Attributes: append([]types.AttributeType{{Name: aws.String("sub"), Value: &sub}}, in.UserAttributes...),
	}}, nil
}

func (f *fakeCognito) AdminGetUser(_ context.Context, in *cip.AdminGetUserInput, _ ...func(*cip.Options)) (*cip.AdminGetUserOutput, error) {
	f.calls = append(f.calls, "AdminGetUser")
	u, ok := f.users[*in.Username]
	if !ok {
		// Cognito also accepts the sub as the username.
		if _, u = f.userBySub(*in.Username); u == nil {
			return nil, &types.UserNotFoundException{}
		}
	}
	sub := u.sub
	return &cip.AdminGetUserOutput{UserStatus: u.status, Enabled: !u.disabled, UserAttributes: []types.AttributeType{{Name: aws.String("sub"), Value: &sub}}}, nil
}

func (f *fakeCognito) AdminSetUserPassword(_ context.Context, in *cip.AdminSetUserPasswordInput, _ ...func(*cip.Options)) (*cip.AdminSetUserPasswordOutput, error) {
	f.calls = append(f.calls, "AdminSetUserPassword")
	if f.setPasswordErr != nil {
		return nil, f.setPasswordErr
	}
	if !in.Permanent {
		return nil, errors.New("password must be permanent")
	}
	u := f.users[*in.Username]
	if u == nil {
		_, u = f.userBySub(*in.Username)
	}
	u.password, u.status = *in.Password, types.UserStatusTypeConfirmed
	return &cip.AdminSetUserPasswordOutput{}, nil
}

func (f *fakeCognito) AdminDeleteUser(_ context.Context, in *cip.AdminDeleteUserInput, _ ...func(*cip.Options)) (*cip.AdminDeleteUserOutput, error) {
	f.calls = append(f.calls, "AdminDeleteUser")
	name, u := f.userBySub(*in.Username)
	if u == nil {
		return nil, &types.UserNotFoundException{}
	}
	delete(f.users, name)
	return &cip.AdminDeleteUserOutput{}, nil
}

func (f *fakeCognito) ForgotPassword(_ context.Context, in *cip.ForgotPasswordInput, _ ...func(*cip.Options)) (*cip.ForgotPasswordOutput, error) {
	f.calls = append(f.calls, "ForgotPassword")
	if *in.ClientId != testClient {
		return nil, errors.New("wrong client")
	}
	return &cip.ForgotPasswordOutput{}, nil
}

func (f *fakeCognito) ConfirmForgotPassword(_ context.Context, in *cip.ConfirmForgotPasswordInput, _ ...func(*cip.Options)) (*cip.ConfirmForgotPasswordOutput, error) {
	f.calls = append(f.calls, "ConfirmForgotPassword")
	if f.confirmErr != nil {
		return nil, f.confirmErr
	}
	f.users[*in.Username].password = *in.Password
	return &cip.ConfirmForgotPasswordOutput{}, nil
}

func (f *fakeCognito) InitiateAuth(_ context.Context, in *cip.InitiateAuthInput, _ ...func(*cip.Options)) (*cip.InitiateAuthOutput, error) {
	f.calls = append(f.calls, "InitiateAuth")
	if *in.ClientId != testClient || in.AuthFlow != types.AuthFlowTypeUserPasswordAuth {
		return nil, errors.New("wrong client or flow")
	}
	if f.initiateErr != nil {
		return nil, f.initiateErr
	}
	u, ok := f.users[in.AuthParameters["USERNAME"]]
	if !ok || u.password != in.AuthParameters["PASSWORD"] {
		return nil, &types.NotAuthorizedException{}
	}
	if u.status == types.UserStatusTypeForceChangePassword {
		return &cip.InitiateAuthOutput{ChallengeName: types.ChallengeNameTypeNewPasswordRequired}, nil
	}
	return &cip.InitiateAuthOutput{AuthenticationResult: &types.AuthenticationResultType{IdToken: aws.String("id")}}, nil
}

// fakeIdentities is auth_identities in memory, with the same conflict rules.
type fakeIdentities struct{ rows []identityRow }

type identityRow struct{ sub, pool, userID, email string }

func (f *fakeIdentities) userIDByEmail(_ context.Context, pool, email string) (string, error) {
	for _, r := range f.rows {
		if r.pool == pool && strings.EqualFold(r.email, email) {
			return r.userID, nil
		}
	}
	return "", nil
}

func (f *fakeIdentities) subByUserID(_ context.Context, pool, userID string) (string, error) {
	for _, r := range f.rows {
		if r.pool == pool && r.userID == userID {
			return r.sub, nil
		}
	}
	return "", nil
}

func (f *fakeIdentities) userBySub(_ context.Context, pool, sub string) (string, string, error) {
	for _, r := range f.rows {
		if r.pool == pool && r.sub == sub {
			return r.userID, r.email, nil
		}
	}
	return "", "", nil
}

func (f *fakeIdentities) insert(ctx context.Context, sub, pool, userID, email string) error {
	if id, _ := f.userIDByEmail(ctx, pool, email); id != "" {
		return nil
	}
	for _, r := range f.rows {
		if r.sub == sub {
			return nil
		}
	}
	f.rows = append(f.rows, identityRow{sub, pool, userID, email})
	return nil
}

func (f *fakeIdentities) delete(_ context.Context, sub string) error {
	for i, r := range f.rows {
		if r.sub == sub {
			f.rows = append(f.rows[:i], f.rows[i+1:]...)
			return nil
		}
	}
	return nil
}

func newTestCognito() (*Cognito, *fakeCognito, *fakeIdentities) {
	api, ids := newFakeCognito(), &fakeIdentities{}
	return &Cognito{api: api, ids: ids, links: &memoryGoogleLinks{}, poolID: testPool, clientID: testClient}, api, ids
}

func attr(attrs []types.AttributeType, name string) string {
	for _, a := range attrs {
		if *a.Name == name {
			return *a.Value
		}
	}
	return ""
}

func TestProvisionStaff_NewUser(t *testing.T) {
	c, api, ids := newTestCognito()

	id, err := c.ProvisionStaff(context.Background(), "Owner@Example.com", "Ada", "Lovelace", "Str0ng!Passw0rd")
	if err != nil {
		t.Fatal(err)
	}
	if id != "sub-new" {
		t.Fatalf("user id = %q, want the new sub", id)
	}
	u := api.users["Owner@Example.com"]
	if u.messageAction != types.MessageActionTypeSuppress {
		t.Errorf("MessageAction = %q, want SUPPRESS", u.messageAction)
	}
	if attr(u.attrs, "email_verified") != "true" || attr(u.attrs, "email") != "Owner@Example.com" {
		t.Errorf("attributes = %+v, want email + email_verified=true", u.attrs)
	}
	if u.password != "Str0ng!Passw0rd" || u.status != types.UserStatusTypeConfirmed {
		t.Errorf("password not set permanently: %+v", u)
	}
	if len(ids.rows) != 1 || ids.rows[0] != (identityRow{"sub-new", testPool, "sub-new", "Owner@Example.com"}) {
		t.Errorf("auth_identities = %+v", ids.rows)
	}
}

func TestProvisionStaff_ExistingEmailReturnsMappedID(t *testing.T) {
	c, api, ids := newTestCognito()
	ids.rows = []identityRow{{"sub-old", testPool, "zitadel-123", "owner@example.com"}}

	id, err := c.ProvisionStaff(context.Background(), "OWNER@example.com", "", "", "whatever")
	if err != nil {
		t.Fatal(err)
	}
	if id != "zitadel-123" {
		t.Fatalf("user id = %q, want the mapped id", id)
	}
	if len(api.calls) != 0 {
		t.Fatalf("Cognito calls = %v, want none", api.calls)
	}
}

func TestProvisionStaff_WeakPasswordMapsToPolicyError(t *testing.T) {
	c, api, ids := newTestCognito()
	api.setPasswordErr = &types.InvalidPasswordException{Message: aws.String("Password did not conform with policy: Password not long enough")}

	_, err := c.ProvisionStaff(context.Background(), "a@example.com", "", "", "short")
	if !errors.Is(err, zitadeladmin.ErrPasswordTooShort) || !errors.Is(err, idperr.ErrWeakPassword) {
		t.Fatalf("err = %v, want ErrPasswordTooShort and idperr.ErrWeakPassword", err)
	}
	var v interface {
		PasswordPolicyRule() (string, string)
	}
	if !errors.As(err, &v) {
		t.Fatalf("err = %v, want the PasswordPolicyRule shape onboarding/invitation branch on", err)
	}
	if rule, _ := v.PasswordPolicyRule(); rule != zitadeladmin.RuleTooShort {
		t.Fatalf("rule = %q", rule)
	}
	if len(ids.rows) != 0 {
		t.Fatalf("auth_identities = %+v, want nothing mapped", ids.rows)
	}

	// The retry with a stronger password finishes the account the first
	// attempt created, instead of failing on UsernameExists.
	api.setPasswordErr = nil
	id, err := c.ProvisionStaff(context.Background(), "a@example.com", "", "", "Str0ng!Passw0rd")
	if err != nil || id != "sub-new" {
		t.Fatalf("retry = %q, %v", id, err)
	}
	if api.users["a@example.com"].password != "Str0ng!Passw0rd" {
		t.Fatal("retry did not set the password")
	}
}

func TestProvisionStaff_UnmappedConfirmedUserKeepsPassword(t *testing.T) {
	c, api, ids := newTestCognito()
	api.users["b@example.com"] = &fakeUser{sub: "sub-b", password: "theirs", status: types.UserStatusTypeConfirmed}

	id, err := c.ProvisionStaff(context.Background(), "b@example.com", "", "", "Str0ng!Passw0rd")
	if err != nil || id != "sub-b" {
		t.Fatalf("got %q, %v", id, err)
	}
	if api.users["b@example.com"].password != "theirs" {
		t.Fatal("an existing confirmed account's password was overwritten")
	}
	if len(ids.rows) != 1 || ids.rows[0].sub != "sub-b" {
		t.Fatalf("auth_identities = %+v", ids.rows)
	}
}

func TestPasswordPolicyRules(t *testing.T) {
	for msg, want := range map[string]error{
		"Password did not conform with policy: Password must have uppercase characters": zitadeladmin.ErrPasswordNoUppercase,
		"Password did not conform with policy: Password must have lowercase characters": zitadeladmin.ErrPasswordNoLowercase,
		"Password did not conform with policy: Password must have numeric characters":   zitadeladmin.ErrPasswordNoNumber,
		"Password did not conform with policy: Password must have symbol characters":    zitadeladmin.ErrPasswordNoSymbol,
	} {
		err := MapCognitoError(&types.InvalidPasswordException{Message: aws.String(msg)})
		if !errors.Is(err, want) {
			t.Errorf("%q -> %v, want %v", msg, err, want)
		}
	}
	if err := MapCognitoError(&types.InvalidPasswordException{Message: aws.String("something new")}); !errors.Is(err, idperr.ErrWeakPassword) {
		t.Errorf("unknown policy message -> %v, want idperr.ErrWeakPassword", err)
	}
}

func TestResetPassword_HappyPath(t *testing.T) {
	c, api, _ := newTestCognito()
	api.users["a@example.com"] = &fakeUser{sub: "sub-a", password: "old"}

	if err := c.SendPasswordResetCode(context.Background(), "a@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := c.ResetPassword(context.Background(), "a@example.com", "123456", "N3w!Password"); err != nil {
		t.Fatal(err)
	}
	if api.users["a@example.com"].password != "N3w!Password" {
		t.Fatal("password not reset")
	}
}

func TestResetPassword_WrongCode(t *testing.T) {
	for _, cause := range []error{&types.CodeMismatchException{}, &types.ExpiredCodeException{}} {
		c, api, _ := newTestCognito()
		api.users["a@example.com"] = &fakeUser{sub: "sub-a"}
		api.confirmErr = cause

		err := c.ResetPassword(context.Background(), "a@example.com", "000000", "N3w!Password")
		if !errors.Is(err, idperr.ErrInvalidOobCode) {
			t.Errorf("%T -> %v, want idperr.ErrInvalidOobCode", cause, err)
		}
	}
}

func TestSendPasswordResetCode_UnknownUserIsNotFound(t *testing.T) {
	err := MapCognitoError(&types.UserNotFoundException{})
	if !errors.Is(err, idperr.ErrUserNotFound) {
		t.Fatalf("err = %v", err)
	}
	if err := MapCognitoError(&types.LimitExceededException{}); !errors.Is(err, idperr.ErrTooManyAttempts) {
		t.Fatalf("LimitExceeded -> %v", err)
	}
}

func TestDeleteAccount_RemovesCognitoUserAndMapping(t *testing.T) {
	c, api, ids := newTestCognito()
	api.users["a@example.com"] = &fakeUser{sub: "sub-a"}
	ids.rows = []identityRow{{"sub-a", testPool, "zitadel-123", "a@example.com"}}

	if err := c.DeleteAccount(context.Background(), "zitadel-123"); err != nil {
		t.Fatal(err)
	}
	if _, ok := api.users["a@example.com"]; ok {
		t.Fatal("Cognito user still exists")
	}
	if len(ids.rows) != 0 {
		t.Fatalf("auth_identities = %+v, want the row gone", ids.rows)
	}

	// Idempotent: a second delete, and one for a user Cognito already lost.
	if err := c.DeleteAccount(context.Background(), "zitadel-123"); err != nil {
		t.Fatalf("second delete: %v", err)
	}
	ids.rows = []identityRow{{"sub-gone", testPool, "u-gone", "gone@example.com"}}
	if err := c.DeleteAccount(context.Background(), "u-gone"); err != nil || len(ids.rows) != 0 {
		t.Fatalf("delete of a user missing from Cognito: %v, rows %+v", err, ids.rows)
	}
}

func TestResolveUserIDByEmail(t *testing.T) {
	c, _, ids := newTestCognito()
	ids.rows = []identityRow{{"sub-a", testPool, "u-a", "a@example.com"}}
	if id, err := c.ResolveUserIDByEmail(context.Background(), "A@example.com"); err != nil || id != "u-a" {
		t.Fatalf("got %q, %v", id, err)
	}
	if _, err := c.ResolveUserIDByEmail(context.Background(), "x@example.com"); !errors.Is(err, idperr.ErrUserNotFound) {
		t.Fatalf("unknown email -> %v", err)
	}
}

// The sub is already mapped under another email (the account's email changed
// outside mark8ly): the insert is a no-op and there is no id for this email.
// That must be an error, never ("", nil), or callers write roles for user "".
func TestProvisionStaff_SubMappedUnderOtherEmailFails(t *testing.T) {
	c, api, ids := newTestCognito()
	api.users["new@example.com"] = &fakeUser{sub: "sub-x", status: types.UserStatusTypeConfirmed}
	ids.rows = []identityRow{{"sub-x", testPool, "u-x", "old@example.com"}}

	id, err := c.ProvisionStaff(context.Background(), "new@example.com", "", "", "Str0ng!Passw0rd")
	if err == nil || id != "" {
		t.Fatalf("got %q, %v; want an error and no id", id, err)
	}
	if !errors.Is(err, idperr.ErrUnavailable) {
		t.Fatalf("err = %v, want idperr.ErrUnavailable", err)
	}
}

func TestSignIn_ReturnsTheMappedUser(t *testing.T) {
	c, api, ids := newTestCognito()
	api.users["owner@example.com"] = &fakeUser{sub: "sub-a", password: "pw", status: types.UserStatusTypeConfirmed}
	ids.rows = []identityRow{{"sub-a", testPool, "zitadel-123", "Owner@Example.com"}}

	id, email, err := c.SignIn(context.Background(), " owner@example.com ", "pw")
	if err != nil || id != "zitadel-123" || email != "Owner@Example.com" {
		t.Fatalf("got %q, %q, %v", id, email, err)
	}
}

// A Cognito account with no auth_identities row (signed up elsewhere, or
// the mapping was lost) must never resolve to a mark8ly user.
func TestSignIn_UnmappedSubIsNotLinked(t *testing.T) {
	c, api, ids := newTestCognito()
	api.users["stray@example.com"] = &fakeUser{sub: "sub-stray", password: "pw", status: types.UserStatusTypeConfirmed}
	ids.rows = []identityRow{{"sub-stray", "other-pool", "u-other", "stray@example.com"}}

	id, _, err := c.SignIn(context.Background(), "stray@example.com", "pw")
	if !errors.Is(err, ErrNotLinked) || id != "" {
		t.Fatalf("got %q, %v; want ErrNotLinked", id, err)
	}
}

func TestSignIn_MapsCognitoErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"wrong password", &types.NotAuthorizedException{}, idperr.ErrInvalidCredentials},
		{"unknown user", &types.UserNotFoundException{}, idperr.ErrInvalidCredentials},
		{"unconfirmed", &types.UserNotConfirmedException{}, idperr.ErrNotConfirmed},
		{"reset required", &types.PasswordResetRequiredException{}, idperr.ErrPasswordResetRequired},
		{"throttled", &types.TooManyRequestsException{}, idperr.ErrTooManyAttempts},
		{"locked out", &types.NotAuthorizedException{Message: aws.String("Password attempts exceeded")}, idperr.ErrTooManyAttempts},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, api, _ := newTestCognito()
			api.initiateErr = tc.err
			if _, _, err := c.SignIn(context.Background(), "a@example.com", "pw"); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

// An account created by an operator still owes its first password: Cognito
// answers with a challenge, which is a reset, not a sign-in.
func TestSignIn_NewPasswordChallengeIsResetRequired(t *testing.T) {
	c, api, _ := newTestCognito()
	api.users["new@example.com"] = &fakeUser{sub: "sub-n", password: "temp", status: types.UserStatusTypeForceChangePassword}
	if _, _, err := c.SignIn(context.Background(), "new@example.com", "temp"); !errors.Is(err, idperr.ErrPasswordResetRequired) {
		t.Fatalf("err = %v, want ErrPasswordResetRequired", err)
	}
}

func TestLinkExisting_CreatesVerifiedAccountWithPermanentPasswordMappedToOldID(t *testing.T) {
	c, api, ids := newTestCognito()

	if err := c.LinkExisting(context.Background(), " Owner@Example.com ", "zitadel-123", "Rand0m!Passw0rd"); err != nil {
		t.Fatal(err)
	}
	u := api.users["Owner@Example.com"]
	if u == nil || u.messageAction != types.MessageActionTypeSuppress || attr(u.attrs, "email_verified") != "true" {
		t.Fatalf("account = %+v, want a suppressed, verified account", u)
	}
	// CONFIRMED, not FORCE_CHANGE_PASSWORD: Cognito refuses ForgotPassword there.
	if u.status != types.UserStatusTypeConfirmed || u.password != "Rand0m!Passw0rd" {
		t.Fatalf("password not set permanently: %+v", u)
	}
	want := identityRow{"sub-new", testPool, "zitadel-123", "Owner@Example.com"}
	if len(ids.rows) != 1 || ids.rows[0] != want {
		t.Fatalf("auth_identities = %+v, want %+v", ids.rows, want)
	}

	// A rerun reuses the account and mapping and keeps the password.
	api.calls = nil
	if err := c.LinkExisting(context.Background(), "owner@example.com", "zitadel-123", "Other!Passw0rd1"); err != nil {
		t.Fatalf("rerun: %v", err)
	}
	if len(ids.rows) != 1 || u.password != "Rand0m!Passw0rd" {
		t.Fatalf("rerun changed state: rows %+v, password reset: %v", ids.rows, u.password != "Rand0m!Passw0rd")
	}
}

func TestLinkExisting_FinishesAccountLeftInForceChangePassword(t *testing.T) {
	c, api, ids := newTestCognito()
	api.users["a@example.com"] = &fakeUser{sub: "sub-a", status: types.UserStatusTypeForceChangePassword}

	if err := c.LinkExisting(context.Background(), "a@example.com", "u-a", "Rand0m!Passw0rd"); err != nil {
		t.Fatal(err)
	}
	if api.users["a@example.com"].status != types.UserStatusTypeConfirmed {
		t.Fatal("account left in FORCE_CHANGE_PASSWORD")
	}
	if len(ids.rows) != 1 || ids.rows[0].sub != "sub-a" || ids.rows[0].userID != "u-a" {
		t.Fatalf("auth_identities = %+v", ids.rows)
	}
}

func TestLinkExisting_Conflicts(t *testing.T) {
	for name, rows := range map[string][]identityRow{
		"email mapped to another user":  {{"sub-x", testPool, "u-other", "a@example.com"}},
		"user mapped under other email": {{"sub-x", testPool, "u-a", "old@example.com"}},
	} {
		t.Run(name, func(t *testing.T) {
			c, api, ids := newTestCognito()
			ids.rows = rows
			err := c.LinkExisting(context.Background(), "a@example.com", "u-a", "Rand0m!Passw0rd")
			if !errors.Is(err, ErrLinkConflict) {
				t.Fatalf("err = %v, want ErrLinkConflict", err)
			}
			if len(api.users) != 0 || len(ids.rows) != 1 {
				t.Fatalf("conflict changed state: users %v, rows %+v", api.users, ids.rows)
			}
		})
	}

	// The Cognito account already exists and its sub is mapped to someone else.
	c, api, ids := newTestCognito()
	api.users["a@example.com"] = &fakeUser{sub: "sub-x", status: types.UserStatusTypeConfirmed}
	ids.rows = []identityRow{{"sub-x", testPool, "u-other", "renamed@example.com"}}
	if err := c.LinkExisting(context.Background(), "a@example.com", "u-a", "Rand0m!Passw0rd"); !errors.Is(err, ErrLinkConflict) {
		t.Fatalf("sub mapped elsewhere: err = %v, want ErrLinkConflict", err)
	}
}

// Google sign-in asks Cognito, not only auth_identities, whether a seller may
// sign in: a disabled account is refused.
func TestAccountEnabled(t *testing.T) {
	c, api, ids := newTestCognito()
	ids.rows = []identityRow{{"sub-a", testPool, "u-a", "a@example.com"}, {"sub-b", testPool, "u-b", "b@example.com"}}
	api.users["a@example.com"] = &fakeUser{sub: "sub-a", status: types.UserStatusTypeConfirmed}
	api.users["b@example.com"] = &fakeUser{sub: "sub-b", status: types.UserStatusTypeConfirmed, disabled: true}
	ctx := context.Background()
	if ok, err := c.AccountEnabled(ctx, "u-a"); err != nil || !ok {
		t.Fatalf("enabled: %v %v", ok, err)
	}
	if ok, err := c.AccountEnabled(ctx, "u-b"); err != nil || ok {
		t.Fatalf("disabled: %v %v", ok, err)
	}
	if _, err := c.AccountEnabled(ctx, "u-none"); !errors.Is(err, idperr.ErrUserNotFound) {
		t.Fatalf("unmapped: %v", err)
	}
	ids.rows = append(ids.rows, identityRow{"sub-gone", testPool, "u-gone", "gone@example.com"})
	if _, err := c.AccountEnabled(ctx, "u-gone"); !errors.Is(err, idperr.ErrUserNotFound) {
		t.Fatalf("deleted in cognito: %v", err)
	}
}

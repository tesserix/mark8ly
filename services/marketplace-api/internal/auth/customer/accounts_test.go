package customer

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

// createdUser records how AdminCreateUser was called.
type createdUser struct {
	username      string
	action        types.MessageActionType
	emailVerified string
}

type accountsFake struct {
	*fakeCognito
	created  []createdUser
	setPw    []*cip.AdminSetUserPasswordInput
	setPwErr error
}

func (f *accountsFake) AdminSetUserPassword(_ context.Context, in *cip.AdminSetUserPasswordInput, _ ...func(*cip.Options)) (*cip.AdminSetUserPasswordOutput, error) {
	f.setPw = append(f.setPw, in)
	if f.setPwErr != nil {
		return nil, f.setPwErr
	}
	f.users[*in.Username].status = types.UserStatusTypeConfirmed
	return &cip.AdminSetUserPasswordOutput{}, nil
}

func (f *accountsFake) AdminCreateUser(_ context.Context, in *cip.AdminCreateUserInput, _ ...func(*cip.Options)) (*cip.AdminCreateUserOutput, error) {
	if *in.UserPoolId != testPool {
		return nil, &types.ResourceNotFoundException{}
	}
	if _, ok := f.users[*in.Username]; ok {
		return nil, &types.UsernameExistsException{}
	}
	c := createdUser{username: *in.Username, action: in.MessageAction}
	for _, a := range in.UserAttributes {
		if aws.ToString(a.Name) == "email_verified" {
			c.emailVerified = aws.ToString(a.Value)
		}
	}
	f.created = append(f.created, c)
	sub := "new-" + f.nextSub
	f.users[*in.Username] = &fakeUser{sub: sub, status: types.UserStatusTypeForceChangePassword}
	return &cip.AdminCreateUserOutput{User: &types.UserType{
		Attributes: []types.AttributeType{{Name: aws.String("sub"), Value: aws.String(sub)}},
	}}, nil
}

func TestEnsureShopperExisting(t *testing.T) {
	f := &accountsFake{fakeCognito: newFake()}
	f.users["a@example.com"] = &fakeUser{sub: "sub-a", status: types.UserStatusTypeConfirmed}
	sub, err := NewAccounts(f, testPool).EnsureShopper(context.Background(), "a@example.com")
	if err != nil || sub != "sub-a" || len(f.created) != 0 || len(f.deleted) != 0 {
		t.Fatalf("sub %q err %v created %v deleted %v", sub, err, f.created, f.deleted)
	}
}

func TestEnsureShopperCreatesVerifiedSilently(t *testing.T) {
	f := &accountsFake{fakeCognito: newFake()}
	sub, err := NewAccounts(f, testPool).EnsureShopper(context.Background(), "new@example.com")
	if err != nil || sub != "new-sub-1" {
		t.Fatalf("sub %q err %v", sub, err)
	}
	if len(f.created) != 1 || f.created[0].action != types.MessageActionTypeSuppress || f.created[0].emailVerified != "true" {
		t.Fatalf("created %+v", f.created)
	}
	if len(f.setPw) != 1 || !f.setPw[0].Permanent || len(aws.ToString(f.setPw[0].Password)) < 32 {
		t.Fatalf("set password %+v", f.setPw)
	}
	if f.users["new@example.com"].status != types.UserStatusTypeConfirmed {
		t.Fatal("created shopper not confirmed")
	}
}

func TestEnsureShopperDeletesUserWhenSetPasswordFails(t *testing.T) {
	f := &accountsFake{fakeCognito: newFake(), setPwErr: &types.InvalidPasswordException{}}
	_, err := NewAccounts(f, testPool).EnsureShopper(context.Background(), "new@example.com")
	if err == nil {
		t.Fatal("set-password failure not reported")
	}
	if _, ok := f.users["new@example.com"]; ok || len(f.deleted) != 1 {
		t.Fatalf("half-made account left: deleted %v", f.deleted)
	}
}

func TestEnsureShopperReplacesUnconfirmed(t *testing.T) {
	f := &accountsFake{fakeCognito: newFake()}
	f.users["squat@example.com"] = &fakeUser{sub: "old", status: types.UserStatusTypeUnconfirmed}
	sub, err := NewAccounts(f, testPool).EnsureShopper(context.Background(), "squat@example.com")
	if err != nil || sub == "old" || len(f.deleted) != 1 || len(f.created) != 1 {
		t.Fatalf("sub %q err %v created %v deleted %v", sub, err, f.created, f.deleted)
	}
}

func TestEnsureShopperRefusesDisabled(t *testing.T) {
	f := &accountsFake{fakeCognito: newFake()}
	f.users["off@example.com"] = &fakeUser{sub: "sub-off", status: types.UserStatusTypeConfirmed, disabled: true}
	_, err := NewAccounts(f, testPool).EnsureShopper(context.Background(), "off@example.com")
	if !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("err = %v", err)
	}
}

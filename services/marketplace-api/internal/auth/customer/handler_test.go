package customer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/gin-gonic/gin"
)

const (
	testPool   = "ap-south-1_shoppers"
	testClient = "shopper-client"
	testSecret = "internal-secret"
)

type fakeUser struct {
	sub, password, code string
	status              types.UserStatusType
	disabled            bool
}

// fakeCognito is a tiny shopper pool. Codes are always "123456".
type fakeCognito struct {
	users     map[string]*fakeUser // by email
	nextSub   string
	sent      []string            // emails a code was sent to
	meta      []map[string]string // ClientMetadata of each SignUp/ForgotPassword
	deleted   []string
	signUpErr error // when set, SignUp fails with it
}

func newFake() *fakeCognito { return &fakeCognito{users: map[string]*fakeUser{}, nextSub: "sub-1"} }

func (f *fakeCognito) SignUp(_ context.Context, in *cip.SignUpInput, _ ...func(*cip.Options)) (*cip.SignUpOutput, error) {
	if *in.ClientId != testClient {
		return nil, &types.ResourceNotFoundException{}
	}
	if f.signUpErr != nil {
		return nil, f.signUpErr
	}
	if _, ok := f.users[*in.Username]; ok {
		return nil, &types.UsernameExistsException{}
	}
	if len(*in.Password) < 8 {
		return nil, &types.InvalidPasswordException{Message: strPtr("Password not long enough")}
	}
	f.meta = append(f.meta, in.ClientMetadata)
	f.users[*in.Username] = &fakeUser{sub: f.nextSub, password: *in.Password, code: "123456", status: types.UserStatusTypeUnconfirmed}
	f.sent = append(f.sent, *in.Username)
	sub := f.nextSub
	return &cip.SignUpOutput{UserSub: &sub}, nil
}

func (f *fakeCognito) ConfirmSignUp(_ context.Context, in *cip.ConfirmSignUpInput, _ ...func(*cip.Options)) (*cip.ConfirmSignUpOutput, error) {
	u, ok := f.users[*in.Username]
	if !ok {
		return nil, &types.UserNotFoundException{}
	}
	if *in.ConfirmationCode != u.code {
		return nil, &types.CodeMismatchException{}
	}
	u.status = types.UserStatusTypeConfirmed
	return &cip.ConfirmSignUpOutput{}, nil
}

func (f *fakeCognito) InitiateAuth(_ context.Context, in *cip.InitiateAuthInput, _ ...func(*cip.Options)) (*cip.InitiateAuthOutput, error) {
	email := in.AuthParameters["USERNAME"]
	u, ok := f.users[email]
	if !ok || u.password != in.AuthParameters["PASSWORD"] {
		return nil, &types.NotAuthorizedException{Message: strPtr("Incorrect username or password.")}
	}
	if u.status == types.UserStatusTypeUnconfirmed {
		return nil, &types.UserNotConfirmedException{}
	}
	tok := fakeIDToken(map[string]any{"sub": u.sub, "email": email})
	return &cip.InitiateAuthOutput{AuthenticationResult: &types.AuthenticationResultType{IdToken: &tok}}, nil
}

func (f *fakeCognito) ForgotPassword(_ context.Context, in *cip.ForgotPasswordInput, _ ...func(*cip.Options)) (*cip.ForgotPasswordOutput, error) {
	f.meta = append(f.meta, in.ClientMetadata)
	if _, ok := f.users[*in.Username]; !ok {
		return nil, &types.UserNotFoundException{}
	}
	f.sent = append(f.sent, *in.Username)
	return &cip.ForgotPasswordOutput{}, nil
}

func (f *fakeCognito) ConfirmForgotPassword(_ context.Context, in *cip.ConfirmForgotPasswordInput, _ ...func(*cip.Options)) (*cip.ConfirmForgotPasswordOutput, error) {
	u, ok := f.users[*in.Username]
	if !ok {
		return nil, &types.UserNotFoundException{}
	}
	if *in.ConfirmationCode != u.code {
		return nil, &types.CodeMismatchException{}
	}
	u.password = *in.Password
	return &cip.ConfirmForgotPasswordOutput{}, nil
}

func (f *fakeCognito) AdminGetUser(_ context.Context, in *cip.AdminGetUserInput, _ ...func(*cip.Options)) (*cip.AdminGetUserOutput, error) {
	u, ok := f.users[*in.Username]
	if !ok || *in.UserPoolId != testPool {
		return nil, &types.UserNotFoundException{}
	}
	sub := u.sub
	return &cip.AdminGetUserOutput{UserStatus: u.status, Enabled: !u.disabled, UserAttributes: []types.AttributeType{{Name: strPtr("sub"), Value: &sub}}}, nil
}

func (f *fakeCognito) AdminDeleteUser(_ context.Context, in *cip.AdminDeleteUserInput, _ ...func(*cip.Options)) (*cip.AdminDeleteUserOutput, error) {
	delete(f.users, *in.Username)
	f.deleted = append(f.deleted, *in.Username)
	return &cip.AdminDeleteUserOutput{}, nil
}

func strPtr(s string) *string { return &s }

// fakeIDToken is an unsigned JWT with the given claims.
func fakeIDToken(claims map[string]any) string {
	b, _ := json.Marshal(claims)
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"none"}`)) + "." + enc(b) + ".sig"
}

func router(f *fakeCognito, secret string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(f, testPool, testClient, secret, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(r.Group("/auth"))
	return r
}

func post(t *testing.T, r *gin.Engine, path string, body any, secret string) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/auth/customer/"+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("X-Internal-Auth", secret)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func errCode(body map[string]any) string { s, _ := body["error"].(string); return s }

func TestRegisterVerifyLogin(t *testing.T) {
	f := newFake()
	r := router(f, testSecret)

	code, body := post(t, r, "register", map[string]string{"email": "Shopper@example.com ", "password": "longenough1"}, testSecret)
	if code != http.StatusOK {
		t.Fatalf("register: %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["uid"] != "sub-1" || data["email"] != "shopper@example.com" {
		t.Fatalf("register data = %v", data)
	}
	if len(f.sent) != 1 || f.sent[0] != "shopper@example.com" {
		t.Fatalf("verification code sent to %v", f.sent)
	}

	// Unconfirmed: the password is right but the email is not proven.
	code, body = post(t, r, "login", map[string]string{"login_name": "shopper@example.com", "password": "longenough1"}, testSecret)
	if code != http.StatusUnauthorized || errCode(body) != "not_confirmed" {
		t.Fatalf("unconfirmed login: %d %v", code, body)
	}

	code, body = post(t, r, "verify-email", map[string]string{"uid": "sub-1", "email": "shopper@example.com", "code": "000000"}, testSecret)
	if code != http.StatusBadRequest || errCode(body) != "invalid_verification_code" {
		t.Fatalf("wrong code: %d %v", code, body)
	}
	code, body = post(t, r, "verify-email", map[string]string{"uid": "sub-1", "email": "shopper@example.com", "code": "123456"}, testSecret)
	if code != http.StatusOK {
		t.Fatalf("verify: %d %v", code, body)
	}

	code, body = post(t, r, "login", map[string]string{"login_name": "shopper@example.com", "password": "longenough1"}, testSecret)
	if code != http.StatusOK {
		t.Fatalf("login: %d %v", code, body)
	}
	data = body["data"].(map[string]any)
	if data["uid"] != "sub-1" || data["email"] != "shopper@example.com" {
		t.Fatalf("login data = %v", data)
	}

	code, body = post(t, r, "login", map[string]string{"login_name": "shopper@example.com", "password": "wrong-password"}, testSecret)
	if code != http.StatusUnauthorized || errCode(body) != "invalid_credentials" {
		t.Fatalf("wrong password: %d %v", code, body)
	}
	code, body = post(t, r, "login", map[string]string{"login_name": "nobody@example.com", "password": "wrong-password"}, testSecret)
	if code != http.StatusUnauthorized || errCode(body) != "invalid_credentials" {
		t.Fatalf("unknown user must answer like a wrong password: %d %v", code, body)
	}
}

func TestRegisterOverExistingAccount(t *testing.T) {
	f := newFake()
	r := router(f, testSecret)
	f.users["squat@example.com"] = &fakeUser{sub: "old", password: "attacker-pw", code: "999999", status: types.UserStatusTypeUnconfirmed}
	f.users["taken@example.com"] = &fakeUser{sub: "owner", password: "owner-pw", status: types.UserStatusTypeConfirmed}

	// An unconfirmed account has no proven owner: it is replaced.
	code, body := post(t, r, "register", map[string]string{"email": "squat@example.com", "password": "longenough1"}, testSecret)
	if code != http.StatusOK || f.users["squat@example.com"].sub != "sub-1" {
		t.Fatalf("re-register over unconfirmed: %d %v", code, body)
	}
	if len(f.deleted) != 1 {
		t.Fatalf("deleted = %v", f.deleted)
	}

	code, body = post(t, r, "register", map[string]string{"email": "taken@example.com", "password": "longenough1"}, testSecret)
	if code != http.StatusConflict || errCode(body) != "email_taken" || f.users["taken@example.com"].sub != "owner" {
		t.Fatalf("register over confirmed: %d %v", code, body)
	}

	code, body = post(t, r, "register", map[string]string{"email": "weak@example.com", "password": "short"}, testSecret)
	if code != http.StatusBadRequest || errCode(body) != "weak_password" {
		t.Fatalf("weak password: %d %v", code, body)
	}
}

func TestForgotAndReset(t *testing.T) {
	f := newFake()
	r := router(f, testSecret)
	f.users["s@example.com"] = &fakeUser{sub: "s", password: "old-password", code: "123456", status: types.UserStatusTypeConfirmed}

	// No account: same answer, so the form cannot enumerate shoppers.
	if code, body := post(t, r, "forgot", map[string]string{"email": "nobody@example.com"}, testSecret); code != http.StatusOK {
		t.Fatalf("forgot unknown: %d %v", code, body)
	}
	if code, body := post(t, r, "forgot", map[string]string{"email": "s@example.com"}, testSecret); code != http.StatusOK || len(f.sent) != 1 {
		t.Fatalf("forgot: %d %v sent=%v", code, body, f.sent)
	}

	code, body := post(t, r, "reset", map[string]string{"email": "s@example.com", "code": "000000", "new_password": "new-password1"}, testSecret)
	if code != http.StatusBadRequest || errCode(body) != "invalid_code" {
		t.Fatalf("reset wrong code: %d %v", code, body)
	}
	code, body = post(t, r, "reset", map[string]string{"email": "s@example.com", "code": "123456", "new_password": "new-password1"}, testSecret)
	if code != http.StatusOK || f.users["s@example.com"].password != "new-password1" {
		t.Fatalf("reset: %d %v", code, body)
	}
}

func TestInternalSecretRequired(t *testing.T) {
	r := router(newFake(), testSecret)
	for _, path := range []string{"login", "register", "verify-email", "forgot", "reset"} {
		if code, _ := post(t, r, path, map[string]string{}, ""); code != http.StatusUnauthorized {
			t.Errorf("%s without secret: %d, want 401", path, code)
		}
		if code, _ := post(t, r, path, map[string]string{}, "wrong"); code != http.StatusUnauthorized {
			t.Errorf("%s with wrong secret: %d, want 401", path, code)
		}
	}
	// An unconfigured secret fails closed.
	if code, _ := post(t, router(newFake(), ""), "login", map[string]string{}, ""); code != http.StatusServiceUnavailable {
		t.Errorf("empty secret: %d, want 503", code)
	}
}

// TestVerifyEmailBindsTheRegisteredAccount: the owner registers, an attacker
// re-registers the same unconfirmed email with their own password (which
// replaces the owner's account), and the owner then enters the emailed code
// in their own tab. The code must not confirm the attacker's account.
func TestVerifyEmailBindsTheRegisteredAccount(t *testing.T) {
	f := newFake()
	r := router(f, testSecret)

	if code, body := post(t, r, "register", map[string]string{"email": "owner@example.com", "password": "owner-password"}, testSecret); code != http.StatusOK {
		t.Fatalf("owner register: %d %v", code, body)
	}
	f.nextSub = "sub-attacker"
	if code, body := post(t, r, "register", map[string]string{"email": "owner@example.com", "password": "attacker-password"}, testSecret); code != http.StatusOK {
		t.Fatalf("attacker register: %d %v", code, body)
	}

	// The owner's tab still holds uid sub-1.
	code, body := post(t, r, "verify-email", map[string]string{"uid": "sub-1", "email": "owner@example.com", "code": "123456"}, testSecret)
	if code != http.StatusBadRequest || errCode(body) != "invalid_verification_code" {
		t.Fatalf("verify with a replaced uid: %d %v", code, body)
	}
	if f.users["owner@example.com"].status != types.UserStatusTypeUnconfirmed {
		t.Fatal("the attacker's account was confirmed by the owner's code")
	}
	if code, body := post(t, r, "login", map[string]string{"login_name": "owner@example.com", "password": "attacker-password"}, testSecret); code != http.StatusUnauthorized || errCode(body) != "not_confirmed" {
		t.Fatalf("attacker login: %d %v", code, body)
	}

	// A verify without a uid is refused before Cognito is asked.
	if code, _ := post(t, r, "verify-email", map[string]string{"email": "owner@example.com", "code": "123456"}, testSecret); code != http.StatusBadRequest {
		t.Fatalf("verify without uid: %d", code)
	}
}

// TestStoreNameReachesTheEmail: the CustomMessage trigger brands the code
// email with the store's name, which Cognito hands it from ClientMetadata.
func TestStoreNameReachesTheEmail(t *testing.T) {
	f := newFake()
	r := router(f, testSecret)

	post(t, r, "register", map[string]string{"email": "a@example.com", "password": "longenough1", "store_name": " The Bondi Store "}, testSecret)
	post(t, r, "forgot", map[string]string{"email": "a@example.com", "store_name": "The Bondi Store"}, testSecret)
	post(t, r, "forgot", map[string]string{"email": "a@example.com"}, testSecret)

	if len(f.meta) != 3 {
		t.Fatalf("calls = %d, want 3", len(f.meta))
	}
	for i, want := range []string{"The Bondi Store", "The Bondi Store"} {
		if got := f.meta[i]["store_name"]; got != want {
			t.Errorf("call %d store_name = %q, want %q", i, got, want)
		}
	}
	if f.meta[2] != nil {
		t.Errorf("no store name: ClientMetadata = %v, want nil", f.meta[2])
	}
}

// When the code email can't be sent, by Cognito or by our CustomEmailSender
// trigger (reported as a Lambda error), the shopper is told to try again.
func TestRegisterEmailDeliveryFailures(t *testing.T) {
	for name, err := range map[string]error{
		"cognito delivery": &types.CodeDeliveryFailureException{},
		"trigger rejected": &types.UserLambdaValidationException{},
		"trigger crashed":  &types.UnexpectedLambdaException{},
		"trigger reply":    &types.InvalidLambdaResponseException{},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			f.signUpErr = err
			code, body := post(t, router(f, testSecret), "register", map[string]string{"email": "new@example.com", "password": "longenough1"}, testSecret)
			if code != http.StatusServiceUnavailable || errCode(body) != "verification_email_failed" {
				t.Fatalf("got %d %v", code, body)
			}
		})
	}
	f := newFake()
	f.signUpErr = &types.InternalErrorException{}
	if code, body := post(t, router(f, testSecret), "register", map[string]string{"email": "new@example.com", "password": "longenough1"}, testSecret); errCode(body) != "unavailable" {
		t.Fatalf("other errors stay unavailable: %d %v", code, body)
	}
}

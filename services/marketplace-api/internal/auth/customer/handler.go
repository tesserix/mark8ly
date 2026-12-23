// Package customer is storefront shopper sign-in on the Cognito shoppers
// pool: POST /auth/customer/{login,register,verify-email,forgot,reset}.
//
// Like auth-bff's customer handler it only verifies and returns {uid, email};
// the storefront mints its own store-scoped mp_customer_session after a
// membership check. The shopper uid is the Cognito sub.
package customer

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/aws/smithy-go"
	"log/slog"
	"net/http"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/auth/session/internalauth"
	"github.com/mark8ly/marketplace-api/internal/platform/identity"
	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
)

// CognitoAPI is the part of *cognitoidentityprovider.Client the handler uses.
// AdminGetUser/AdminDeleteUser only clear an unconfirmed account squatting on
// an email that someone is registering.
type CognitoAPI interface {
	SignUp(ctx context.Context, in *cip.SignUpInput, optFns ...func(*cip.Options)) (*cip.SignUpOutput, error)
	ConfirmSignUp(ctx context.Context, in *cip.ConfirmSignUpInput, optFns ...func(*cip.Options)) (*cip.ConfirmSignUpOutput, error)
	InitiateAuth(ctx context.Context, in *cip.InitiateAuthInput, optFns ...func(*cip.Options)) (*cip.InitiateAuthOutput, error)
	ForgotPassword(ctx context.Context, in *cip.ForgotPasswordInput, optFns ...func(*cip.Options)) (*cip.ForgotPasswordOutput, error)
	ConfirmForgotPassword(ctx context.Context, in *cip.ConfirmForgotPasswordInput, optFns ...func(*cip.Options)) (*cip.ConfirmForgotPasswordOutput, error)
	AdminGetUser(ctx context.Context, in *cip.AdminGetUserInput, optFns ...func(*cip.Options)) (*cip.AdminGetUserOutput, error)
	AdminDeleteUser(ctx context.Context, in *cip.AdminDeleteUserInput, optFns ...func(*cip.Options)) (*cip.AdminDeleteUserOutput, error)
}

// Handler serves the shopper routes. The app client has no secret, so no
// SECRET_HASH is sent; the username is the email.
type Handler struct {
	api            CognitoAPI
	poolID         string
	clientID       string
	internalSecret string
	log            *slog.Logger
}

// NewHandler builds the handler. internalSecret gates every route: login
// answers whether a password is right, so only the storefront server may
// call it. Empty fails closed.
func NewHandler(api CognitoAPI, poolID, clientID, internalSecret string, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{api: api, poolID: poolID, clientID: clientID, internalSecret: internalSecret, log: log}
}

// Register mounts the routes under /customer on the /auth group.
func (h *Handler) Register(r *gin.RouterGroup) {
	g := r.Group("/customer", h.requireInternal)
	g.POST("/login", h.login)
	g.POST("/register", h.register)
	g.POST("/verify-email", h.verifyEmail)
	g.POST("/forgot", h.forgot)
	g.POST("/reset", h.reset)
}

func (h *Handler) requireInternal(c *gin.Context) {
	if h.internalSecret == "" {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "not_configured"})
		return
	}
	if !internalauth.Equal(c.GetHeader(internalauth.Header), h.internalSecret) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
	}
}

type request struct {
	UID         string `json:"uid"`
	Email       string `json:"email"`
	LoginName   string `json:"login_name"`
	Password    string `json:"password"`
	GivenName   string `json:"given_name"`
	FamilyName  string `json:"family_name"`
	Code        string `json:"code"`
	NewPassword string `json:"new_password"`
	// StoreName brands the Cognito code email (CustomMessage trigger).
	StoreName string `json:"store_name"`
}

// bind decodes the body and normalises the email the way the storefront
// does (trim, lower case). required names the fields that must be non-empty.
func bind(c *gin.Context, required ...func(*request) string) (*request, bool) {
	var req request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return nil, false
	}
	if req.Email == "" {
		req.Email = req.LoginName
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Code = strings.TrimSpace(req.Code)
	req.UID = strings.TrimSpace(req.UID)
	for _, f := range required {
		if f(&req) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
			return nil, false
		}
	}
	return &req, true
}

func email(r *request) string       { return r.Email }
func password(r *request) string    { return r.Password }
func code(r *request) string        { return r.Code }
func uid(r *request) string         { return r.UID }
func newPassword(r *request) string { return r.NewPassword }

// clientMetadata hands the store name to the CustomMessage trigger; nil without one.
func clientMetadata(r *request) map[string]string {
	if n := strings.TrimSpace(r.StoreName); n != "" {
		return map[string]string{"store_name": n}
	}
	return nil
}

// outcome is the answer for one idperr sentinel.
type outcome struct {
	err    error
	status int
	code   string
}

// fail answers an idperr-classified error. Unknown errors are 503: the
// storefront tells "auth is down" apart from a refusal.
func (h *Handler) fail(c *gin.Context, op string, err error, known ...outcome) {
	for _, o := range known {
		if errors.Is(err, o.err) {
			c.JSON(o.status, gin.H{"error": o.code})
			return
		}
	}
	if errors.Is(err, idperr.ErrTooManyAttempts) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too_many_attempts"})
		return
	}
	// The error text can hold personal data and is redacted; its AWS code (e.g.
	// UserLambdaValidationException) is what tells failures apart.
	h.log.Error("customer auth: cognito call failed", "op", op, "aws_error_code", awsErrorCode(err), "err", err)
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "unavailable"})
}

// login checks the password. A wrong password and an unknown email answer
// the same, or the public storefront becomes an account-enumeration oracle.
func (h *Handler) login(c *gin.Context) {
	req, ok := bind(c, email, password)
	if !ok {
		return
	}
	out, err := h.api.InitiateAuth(c.Request.Context(), &cip.InitiateAuthInput{
		ClientId:       &h.clientID,
		AuthFlow:       types.AuthFlowTypeUserPasswordAuth,
		AuthParameters: map[string]string{"USERNAME": req.Email, "PASSWORD": req.Password},
	})
	if err != nil {
		h.fail(c, "login", identity.MapSignInError(err),
			outcome{idperr.ErrInvalidCredentials, http.StatusUnauthorized, "invalid_credentials"},
			outcome{idperr.ErrNotConfirmed, http.StatusUnauthorized, "not_confirmed"},
			outcome{idperr.ErrPasswordResetRequired, http.StatusForbidden, "reset_required"},
		)
		return
	}
	if out.AuthenticationResult == nil {
		h.log.Error("customer auth: unexpected challenge", "challenge", out.ChallengeName)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "unavailable"})
		return
	}
	sub, mail, err := idTokenSubject(aws.ToString(out.AuthenticationResult.IdToken))
	if err != nil {
		h.log.Error("customer auth: unreadable id token", "err", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"uid": sub, "email": mail}})
}

// idTokenSubject reads sub and email from the ID token InitiateAuth just
// returned. The token came straight from Cognito over TLS on this call, so
// its signature is not re-checked.
func idTokenSubject(tok string) (sub, email string, err error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return "", "", errors.New("id token is not a JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", err
	}
	var claims struct{ Sub, Email string }
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", "", err
	}
	if claims.Sub == "" || claims.Email == "" {
		return "", "", errors.New("id token has no sub or email")
	}
	return claims.Sub, claims.Email, nil
}

// register signs up an unconfirmed account; Cognito emails the code.
func (h *Handler) register(c *gin.Context) {
	req, ok := bind(c, email, password)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	out, err := h.signUp(ctx, req)
	var exists *types.UsernameExistsException
	if errors.As(err, &exists) {
		// An unconfirmed account has no proven owner and would lock the
		// real owner out of this email for good: replace it (auth-bff did
		// the same). A confirmed one is taken.
		got, gerr := h.api.AdminGetUser(ctx, &cip.AdminGetUserInput{UserPoolId: &h.poolID, Username: &req.Email})
		switch {
		case gerr != nil:
			err = gerr
		case got.UserStatus != types.UserStatusTypeUnconfirmed:
			c.JSON(http.StatusConflict, gin.H{"error": "email_taken"})
			return
		default:
			if _, err = h.api.AdminDeleteUser(ctx, &cip.AdminDeleteUserInput{UserPoolId: &h.poolID, Username: &req.Email}); err == nil {
				out, err = h.signUp(ctx, req)
			}
		}
	}
	if err != nil {
		if isEmailDeliveryFailure(err) {
			// The account stays unconfirmed; registering again replaces it.
			h.log.Error("customer auth: verification email failed", "aws_error_code", awsErrorCode(err), "err", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "verification_email_failed"})
			return
		}
		h.fail(c, "register", identity.MapCognitoError(err),
			outcome{idperr.ErrWeakPassword, http.StatusBadRequest, "weak_password"},
		)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"uid": aws.ToString(out.UserSub), "email": req.Email}})
}

func (h *Handler) signUp(ctx context.Context, req *request) (*cip.SignUpOutput, error) {
	attrs := []types.AttributeType{{Name: aws.String("email"), Value: aws.String(req.Email)}}
	if n := strings.TrimSpace(req.GivenName); n != "" {
		attrs = append(attrs, types.AttributeType{Name: aws.String("given_name"), Value: aws.String(n)})
	}
	if n := strings.TrimSpace(req.FamilyName); n != "" {
		attrs = append(attrs, types.AttributeType{Name: aws.String("family_name"), Value: aws.String(n)})
	}
	return h.api.SignUp(ctx, &cip.SignUpInput{
		ClientId:       &h.clientID,
		Username:       &req.Email,
		Password:       &req.Password,
		UserAttributes: attrs,
		ClientMetadata: clientMetadata(req),
	})
}

// verifyEmail confirms the sign-up with the emailed code. Cognito confirms
// by username (the email), so the account behind the email must still be the
// one register returned uid for: register replaces an unconfirmed account,
// and without this check the owner's code would confirm an account someone
// else re-registered with their own password. A mismatch answers like a
// wrong code.
func (h *Handler) verifyEmail(c *gin.Context) {
	req, ok := bind(c, uid, email, code)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	got, err := h.api.AdminGetUser(ctx, &cip.AdminGetUserInput{UserPoolId: &h.poolID, Username: &req.Email})
	if err == nil && subOf(got.UserAttributes) != req.UID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_verification_code"})
		return
	}
	if err == nil {
		_, err = h.api.ConfirmSignUp(ctx, &cip.ConfirmSignUpInput{
			ClientId:         &h.clientID,
			Username:         &req.Email,
			ConfirmationCode: &req.Code,
		})
	}
	if err != nil {
		h.fail(c, "verify-email", identity.MapCognitoError(err),
			outcome{idperr.ErrInvalidOobCode, http.StatusBadRequest, "invalid_verification_code"},
			outcome{idperr.ErrUserNotFound, http.StatusBadRequest, "invalid_verification_code"},
		)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"verified": true}})
}

// forgot has Cognito email a reset code. It answers the same whether or not
// the account exists.
func (h *Handler) forgot(c *gin.Context) {
	req, ok := bind(c, email)
	if !ok {
		return
	}
	_, err := h.api.ForgotPassword(c.Request.Context(), &cip.ForgotPasswordInput{
		ClientId:       &h.clientID,
		Username:       &req.Email,
		ClientMetadata: clientMetadata(req),
	})
	// An unconfirmed account has no verified email to send to: also silent.
	var unverified *types.InvalidParameterException
	if err != nil && !errors.Is(identity.MapCognitoError(err), idperr.ErrUserNotFound) && !errors.As(err, &unverified) {
		h.fail(c, "forgot", identity.MapCognitoError(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"sent": true}})
}

// reset redeems the emailed code and sets the new password.
func (h *Handler) reset(c *gin.Context) {
	req, ok := bind(c, email, code, newPassword)
	if !ok {
		return
	}
	_, err := h.api.ConfirmForgotPassword(c.Request.Context(), &cip.ConfirmForgotPasswordInput{
		ClientId:         &h.clientID,
		Username:         &req.Email,
		ConfirmationCode: &req.Code,
		Password:         &req.NewPassword,
	})
	if err != nil {
		h.fail(c, "reset", identity.MapCognitoError(err),
			outcome{idperr.ErrInvalidOobCode, http.StatusBadRequest, "invalid_code"},
			outcome{idperr.ErrUserNotFound, http.StatusBadRequest, "invalid_code"},
			outcome{idperr.ErrWeakPassword, http.StatusBadRequest, "weak_password"},
		)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"reset": true}})
}

func subOf(attrs []types.AttributeType) string {
	for _, a := range attrs {
		if aws.ToString(a.Name) == "sub" {
			return aws.ToString(a.Value)
		}
	}
	return ""
}

// isEmailDeliveryFailure: the code email could not be sent, either by
// Cognito itself or by our CustomEmailSender trigger (which Cognito
// reports as a Lambda error). Retrying genuinely works.
func isEmailDeliveryFailure(err error) bool {
	var (
		delivery   *types.CodeDeliveryFailureException
		lambdaVal  *types.UserLambdaValidationException
		lambdaFail *types.UnexpectedLambdaException
		lambdaResp *types.InvalidLambdaResponseException
	)
	return errors.As(err, &delivery) || errors.As(err, &lambdaVal) ||
		errors.As(err, &lambdaFail) || errors.As(err, &lambdaResp)
}

// awsErrorCode is the AWS error code, or "" for a non-AWS error.
func awsErrorCode(err error) string {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		return apiErr.ErrorCode()
	}
	return ""
}

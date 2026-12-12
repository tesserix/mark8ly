package platformauth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/platformauth"
)

const (
	platformAPIRole = "arn:aws:iam::916521377677:role/tesserix-platform-api"
	consoleClient   = "console-client"
	operatorSub     = "6f1c2e4a-operator"
)

// issuer is an in-test Cognito pool: an RSA key served as a JWKS at
// <URL>/.well-known/jwks.json, and a minter for its access tokens.
type issuer struct {
	URL string
	key *rsa.PrivateKey
}

func newIssuer(t *testing.T) *issuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	iss := &issuer{key: key}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"},
		}})
	}))
	t.Cleanup(srv.Close)
	iss.URL = srv.URL
	return iss
}

type claims map[string]any

// accessClaims are a valid console access token's claims.
func (i *issuer) accessClaims(caps ...string) claims {
	return claims{
		"iss":          i.URL,
		"sub":          operatorSub,
		"token_use":    "access",
		"client_id":    consoleClient,
		"capabilities": caps,
		"exp":          time.Now().Add(time.Hour).Unix(),
		"iat":          time.Now().Unix(),
	}
}

func (i *issuer) mint(t *testing.T, c claims) string {
	t.Helper()
	return mintWith(t, i.key, c)
}

func mintWith(t *testing.T, key *rsa.PrivateKey, c claims) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"))
	require.NoError(t, err)
	raw, err := jwt.Signed(signer).Claims(map[string]any(c)).Serialize()
	require.NoError(t, err)
	return raw
}

func newIAMAuth(t *testing.T, iss *issuer) *platformauth.IAMAuth {
	t.Helper()
	a, err := platformauth.NewIAMAuth(context.Background(), platformauth.IAMConfig{
		CallerRoleARN: platformAPIRole,
		Issuer:        iss.URL,
		ClientID:      consoleClient,
		MachineGETs:   platformauth.DefaultMachineGETs,
	})
	require.NoError(t, err)
	return a
}

// newIAMRouter mounts the surface the way production does: under
// MountPrefix, so the machine allowlist is matched after the prefix.
func newIAMRouter(t *testing.T, secret string, iam *platformauth.IAMAuth) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	g := r.Group(platformauth.MountPrefix, platformauth.RequirePlatformAuth(platformauth.AuthConfig{
		Secret:     secret,
		NonceStore: newMemNonces(),
		Now:        func() time.Time { return fixedNow },
		IAM:        iam,
	}))
	echo := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"operator":   c.GetString(platformauth.CtxOperatorID),
			"capability": c.GetString(platformauth.CtxCapability),
		})
	}
	g.GET("/admin/billing/entitlements", echo)
	g.POST("/admin/billing/entitlements", echo)
	g.GET("/admin/tenants", echo)
	g.POST("/admin/tenants/:id/suspend", echo)
	g.GET("/admin/break-glass", echo)
	g.GET("/admin/ping", echo)
	return r
}

func requestContext(accountID, userArn string) string {
	b, _ := json.Marshal(map[string]any{"authorizer": map[string]any{"iam": map[string]any{
		"accountId": accountID, "userArn": userArn,
	}}})
	return string(b)
}

var platformAPICaller = requestContext("916521377677",
	"arn:aws:sts::916521377677:assumed-role/tesserix-platform-api/federation-session")

func iamRequest(method, path, reqCtx, token, capability string) *http.Request {
	req := httptest.NewRequest(method, platformauth.MountPrefix+path, nil)
	req.Header.Set(platformauth.HeaderRequestContext, reqCtx)
	if token != "" {
		req.Header.Set(platformauth.HeaderOperatorToken, token)
	}
	if capability != "" {
		req.Header.Set(platformauth.HeaderCapability, capability)
	}
	return req
}

func serve(r *gin.Engine, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func identity(t *testing.T, rec *httptest.ResponseRecorder) (operator, capability string) {
	t.Helper()
	var body struct{ Operator, Capability string }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Operator, body.Capability
}

func TestPlatformAPIRoleWithValidTokenIsAnOperator(t *testing.T) {
	iss := newIssuer(t)
	r := newIAMRouter(t, "", newIAMAuth(t, iss))
	token := iss.mint(t, iss.accessClaims("platform", "billing", "rotate-credentials"))

	for _, tc := range []struct{ method, path, capability string }{
		{http.MethodGet, "/admin/tenants", "platform"},
		{http.MethodPost, "/admin/tenants/t1/suspend", "platform"},
		// A read declared in RequiredReadCapabilities is still enforced.
		{http.MethodGet, "/admin/break-glass", "rotate-credentials"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := serve(r, iamRequest(tc.method, tc.path, platformAPICaller, token, tc.capability))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			op, capability := identity(t, rec)
			require.Equal(t, operatorSub, op)
			require.Equal(t, tc.capability, capability)
		})
	}
}

func TestIAMBranchKeepsPerRouteEnforcement(t *testing.T) {
	iss := newIssuer(t)
	r := newIAMRouter(t, "", newIAMAuth(t, iss))
	token := iss.mint(t, iss.accessClaims("platform"))

	// A write without a capability is refused exactly as on the HMAC branch.
	rec := serve(r, iamRequest(http.MethodPost, "/admin/tenants/t1/suspend", platformAPICaller, token, ""))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "capability_required", errorCode(t, rec))

	// Break-glass needs rotate-credentials, even with a capability the token holds.
	rec = serve(r, iamRequest(http.MethodGet, "/admin/break-glass", platformAPICaller, token, "platform"))
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "capability_insufficient", errorCode(t, rec))
}

func TestOtherIAMRolesAreRefused(t *testing.T) {
	iss := newIssuer(t)
	r := newIAMRouter(t, testSecret, newIAMAuth(t, iss))
	token := iss.mint(t, iss.accessClaims("platform"))

	for name, rc := range map[string]string{
		"mark8ly admin server role": requestContext("838547582458",
			"arn:aws:sts::838547582458:assumed-role/mark8ly-production-admin/s"),
		"same role name in another account": requestContext("111111111111",
			"arn:aws:sts::111111111111:assumed-role/tesserix-platform-api/s"),
		"account disagrees with the ARN": requestContext("838547582458",
			"arn:aws:sts::916521377677:assumed-role/tesserix-platform-api/s"),
		"IAM user, not a role":    requestContext("916521377677", "arn:aws:iam::916521377677:user/tesserix-platform-api"),
		"role ARN, not a session": requestContext("916521377677", platformAPIRole),
		"no IAM authorizer":       `{"authorizer":{}}`,
		"unreadable":              `not json`,
	} {
		t.Run(name, func(t *testing.T) {
			for _, tok := range []string{token, ""} {
				rec := serve(r, iamRequest(http.MethodGet, "/admin/billing/entitlements", rc, tok, "platform"))
				require.Equal(t, http.StatusUnauthorized, rec.Code)
				require.Equal(t, "unauthenticated", errorCode(t, rec))
			}
		})
	}
}

func TestCapabilityNotInTokenIsRefused(t *testing.T) {
	iss := newIssuer(t)
	r := newIAMRouter(t, "", newIAMAuth(t, iss))

	noCaps := iss.accessClaims()
	delete(noCaps, "capabilities")
	malformed := iss.accessClaims()
	malformed["capabilities"] = "delete-tenant" // a string, not an array

	for name, c := range map[string]claims{
		"claim lacks it":  iss.accessClaims("platform", "billing"),
		"no claim":        noCaps,
		"malformed claim": malformed,
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(r, iamRequest(http.MethodPost, "/admin/tenants/t1/suspend",
				platformAPICaller, iss.mint(t, c), "delete-tenant"))
			require.Equal(t, http.StatusForbidden, rec.Code)
			require.Equal(t, "capability_insufficient", errorCode(t, rec))
		})
	}
}

func TestIdTokenOrOtherClientIsRefused(t *testing.T) {
	iss := newIssuer(t)
	other := newIssuer(t)
	r := newIAMRouter(t, "", newIAMAuth(t, iss))

	with := func(k string, v any) claims {
		c := iss.accessClaims("platform")
		c[k] = v
		return c
	}
	for name, tok := range map[string]string{
		"id token":            iss.mint(t, with("token_use", "id")),
		"other client":        iss.mint(t, with("client_id", "other")),
		"other pool's issuer": iss.mint(t, with("iss", other.URL)),
		"signed by other key": mintWith(t, other.key, iss.accessClaims("platform")),
		"no subject":          iss.mint(t, with("sub", "")),
		"not a JWT":           "not-a-token",
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(r, iamRequest(http.MethodGet, "/admin/tenants", platformAPICaller, tok, "platform"))
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Equal(t, "unauthenticated", errorCode(t, rec))
		})
	}
}

func TestExpiredTokenIsRefused(t *testing.T) {
	iss := newIssuer(t)
	r := newIAMRouter(t, "", newIAMAuth(t, iss))
	c := iss.accessClaims("platform")
	c["exp"] = time.Now().Add(-time.Minute).Unix()

	rec := serve(r, iamRequest(http.MethodGet, "/admin/tenants", platformAPICaller, iss.mint(t, c), "platform"))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "unauthenticated", errorCode(t, rec))
}

func TestNoTokenOnlyOnAllowlistedGET(t *testing.T) {
	iss := newIssuer(t)
	r := newIAMRouter(t, "", newIAMAuth(t, iss))

	rec := serve(r, iamRequest(http.MethodGet, "/admin/billing/entitlements", platformAPICaller, "", "billing"))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	op, capability := identity(t, rec)
	require.Equal(t, "service:tesserix-platform-api", op)
	require.Equal(t, "billing", capability)

	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/admin/billing/entitlements"},
		{http.MethodGet, "/admin/tenants"},
		{http.MethodPost, "/admin/tenants/t1/suspend"},
		{http.MethodGet, "/admin/break-glass"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := serve(r, iamRequest(tc.method, tc.path, platformAPICaller, "", "platform"))
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Equal(t, "unauthenticated", errorCode(t, rec))
		})
	}
}

func TestHMACPathUnchangedWhenIAMAuthIsNil(t *testing.T) {
	iss := newIssuer(t)
	token := iss.mint(t, iss.accessClaims("platform"))

	// IAM off: the request-context header is ignored, HMAC decides.
	r := newIAMRouter(t, testSecret, nil)
	signed := signedRequest(t, http.MethodGet, platformauth.MountPrefix+"/admin/ping", nil)
	signed.Header.Set(platformauth.HeaderRequestContext, platformAPICaller)
	rec := serve(r, signed)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	op, capability := identity(t, rec)
	require.Equal(t, "op_7f3a", op)
	require.Equal(t, "audit.read", capability)

	rec = serve(r, iamRequest(http.MethodGet, "/admin/billing/entitlements", platformAPICaller, token, "platform"))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "unauthenticated", errorCode(t, rec))

	// IAM off and no secret: 503 as before, header or not.
	r = newIAMRouter(t, "", nil)
	rec = serve(r, iamRequest(http.MethodGet, "/admin/billing/entitlements", platformAPICaller, token, "platform"))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "not_configured", errorCode(t, rec))

	// IAM on with a secret: a request without the header still takes HMAC.
	r = newIAMRouter(t, testSecret, newIAMAuth(t, iss))
	rec = serve(r, signedRequest(t, http.MethodGet, platformauth.MountPrefix+"/admin/ping", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

// Decision 5: configuring IAM must not open the HMAC-less path.
func TestIAMConfiguredWithoutSecretRefusesNonIAMRequests(t *testing.T) {
	iss := newIssuer(t)
	r := newIAMRouter(t, "", newIAMAuth(t, iss))
	token := iss.mint(t, iss.accessClaims("platform"))

	unsigned := httptest.NewRequest(http.MethodGet, platformauth.MountPrefix+"/admin/billing/entitlements", nil)
	unsigned.Header.Set(platformauth.HeaderOperatorToken, token)
	for name, req := range map[string]*http.Request{
		"no request context, token only": unsigned,
		"HMAC-signed":                    signedRequest(t, http.MethodGet, platformauth.MountPrefix+"/admin/ping", nil),
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(r, req)
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Equal(t, "unauthenticated", errorCode(t, rec))
		})
	}
}

func TestNewIAMAuthValidatesConfig(t *testing.T) {
	good := platformauth.IAMConfig{
		CallerRoleARN: platformAPIRole,
		// Unreachable: construction must not touch the network.
		Issuer:      "http://127.0.0.1:1/pool",
		ClientID:    consoleClient,
		MachineGETs: platformauth.DefaultMachineGETs,
	}
	_, err := platformauth.NewIAMAuth(context.Background(), good)
	require.NoError(t, err)

	for name, mutate := range map[string]func(*platformauth.IAMConfig){
		"pathed role": func(c *platformauth.IAMConfig) {
			c.CallerRoleARN = "arn:aws:iam::916521377677:role/path/tesserix-platform-api"
		},
		"assumed-role ARN": func(c *platformauth.IAMConfig) {
			c.CallerRoleARN = "arn:aws:sts::916521377677:assumed-role/tesserix-platform-api/s"
		},
		"no issuer":     func(c *platformauth.IAMConfig) { c.Issuer = "" },
		"no client":     func(c *platformauth.IAMConfig) { c.ClientID = "" },
		"machine write": func(c *platformauth.IAMConfig) { c.MachineGETs = []string{"POST /admin/billing/entitlements"} },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := good
			mutate(&cfg)
			_, err := platformauth.NewIAMAuth(context.Background(), cfg)
			require.Error(t, err)
		})
	}
}

func TestIAMAuthFromEnv(t *testing.T) {
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "mark8ly-production-marketplace-admin")
	t.Setenv(platformauth.EnvFederationRoleARN, "")
	t.Setenv(platformauth.EnvCognitoIssuer, "")
	t.Setenv(platformauth.EnvCognitoClientID, "")
	a, err := platformauth.IAMAuthFromEnv(context.Background())
	require.NoError(t, err)
	require.Nil(t, a, "unset role leaves the IAM branch off")

	t.Setenv(platformauth.EnvFederationRoleARN, platformAPIRole)
	_, err = platformauth.IAMAuthFromEnv(context.Background())
	require.Error(t, err, "role without Cognito config must fail startup")

	t.Setenv(platformauth.EnvCognitoIssuer, "http://127.0.0.1:1/pool")
	_, err = platformauth.IAMAuthFromEnv(context.Background())
	require.Error(t, err, "role without the client id must fail startup")

	t.Setenv(platformauth.EnvCognitoClientID, consoleClient+"\n")
	a, err = platformauth.IAMAuthFromEnv(context.Background())
	require.NoError(t, err)
	require.NotNil(t, a)
}

// The same image serves these mounts over plain HTTP in the VPC (ECS backend
// task), where anyone can set the request-context header: outside Lambda a
// fully configured env must fail startup, not enable the IAM branch.
func TestIAMAuthFromEnvRefusesOutsideLambda(t *testing.T) {
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")
	t.Setenv(platformauth.EnvFederationRoleARN, platformAPIRole)
	t.Setenv(platformauth.EnvCognitoIssuer, "http://127.0.0.1:1/pool")
	t.Setenv(platformauth.EnvCognitoClientID, consoleClient)
	a, err := platformauth.IAMAuthFromEnv(context.Background())
	require.Error(t, err)
	require.Nil(t, a)
}

package platformauth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/platformauth"
	"github.com/mark8ly/platformauth/platformauthtest"
)

const (
	platformAPIRole = platformauthtest.CallerRoleARN
	consoleClient   = platformauthtest.ClientID
	operatorSub     = "6f1c2e4a-operator"
)

type claims = map[string]any

// newIAMRouter mounts the surface the way production does: under
// MountPrefix, so the machine allowlist is matched after the prefix.
func newIAMRouter(t *testing.T, iam *platformauth.IAMAuth) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	g := r.Group(platformauth.MountPrefix, platformauth.RequirePlatformAuth(platformauth.AuthConfig{IAM: iam}))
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

var (
	requestContext    = platformauthtest.RequestContext
	platformAPICaller = platformauthtest.CallerContext
)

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
	iss := platformauthtest.New()
	r := newIAMRouter(t, iss.IAM)
	token := iss.Mint(iss.AccessClaims(operatorSub, "platform", "billing", "rotate-credentials"))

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
	iss := platformauthtest.New()
	r := newIAMRouter(t, iss.IAM)
	token := iss.Mint(iss.AccessClaims(operatorSub, "platform"))

	// A write without a capability is refused.
	rec := serve(r, iamRequest(http.MethodPost, "/admin/tenants/t1/suspend", platformAPICaller, token, ""))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "capability_required", errorCode(t, rec))

	// Break-glass needs rotate-credentials, even with a capability the token holds.
	rec = serve(r, iamRequest(http.MethodGet, "/admin/break-glass", platformAPICaller, token, "platform"))
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "capability_insufficient", errorCode(t, rec))
}

func TestOtherIAMRolesAreRefused(t *testing.T) {
	iss := platformauthtest.New()
	r := newIAMRouter(t, iss.IAM)
	token := iss.Mint(iss.AccessClaims(operatorSub, "platform"))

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
	iss := platformauthtest.New()
	r := newIAMRouter(t, iss.IAM)

	noCaps := iss.AccessClaims(operatorSub)
	delete(noCaps, "capabilities")
	malformed := iss.AccessClaims(operatorSub)
	malformed["capabilities"] = "delete-tenant" // a string, not an array

	for name, c := range map[string]claims{
		"claim lacks it":  iss.AccessClaims(operatorSub, "platform", "billing"),
		"no claim":        noCaps,
		"malformed claim": malformed,
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(r, iamRequest(http.MethodPost, "/admin/tenants/t1/suspend",
				platformAPICaller, iss.Mint(c), "delete-tenant"))
			require.Equal(t, http.StatusForbidden, rec.Code)
			require.Equal(t, "capability_insufficient", errorCode(t, rec))
		})
	}
}

func TestIdTokenOrOtherClientIsRefused(t *testing.T) {
	iss := platformauthtest.New()
	other := platformauthtest.New()
	r := newIAMRouter(t, iss.IAM)

	with := func(k string, v any) claims {
		c := iss.AccessClaims(operatorSub, "platform")
		c[k] = v
		return c
	}
	for name, tok := range map[string]string{
		"id token":            iss.Mint(with("token_use", "id")),
		"other client":        iss.Mint(with("client_id", "other")),
		"other pool's issuer": iss.Mint(with("iss", other.URL)),
		"signed by other key": other.Mint(iss.AccessClaims(operatorSub, "platform")),
		"no subject":          iss.Mint(with("sub", "")),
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
	iss := platformauthtest.New()
	r := newIAMRouter(t, iss.IAM)
	c := iss.AccessClaims(operatorSub, "platform")
	c["exp"] = time.Now().Add(-time.Minute).Unix()

	rec := serve(r, iamRequest(http.MethodGet, "/admin/tenants", platformAPICaller, iss.Mint(c), "platform"))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "unauthenticated", errorCode(t, rec))
}

func TestNoTokenOnlyOnAllowlistedGET(t *testing.T) {
	iss := platformauthtest.New()
	r := newIAMRouter(t, iss.IAM)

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

// No IAMAuth: the surface is inert, whatever the request carries.
func TestUnconfiguredSurfaceFailsClosed(t *testing.T) {
	iss := platformauthtest.New()
	token := iss.Mint(iss.AccessClaims(operatorSub, "platform"))
	r := newIAMRouter(t, nil)

	for name, req := range map[string]*http.Request{
		"bare":          httptest.NewRequest(http.MethodGet, platformauth.MountPrefix+"/admin/ping", nil),
		"IAM-authentic": iamRequest(http.MethodGet, "/admin/billing/entitlements", platformAPICaller, token, "platform"),
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(r, req)
			require.Equal(t, http.StatusServiceUnavailable, rec.Code)
			require.Equal(t, "not_configured", errorCode(t, rec))
		})
	}
}

// A request that did not come through the function URL carries no request
// context; a forwarded token alone must not authenticate it.
func TestRequestWithoutRequestContextIsRefused(t *testing.T) {
	iss := platformauthtest.New()
	r := newIAMRouter(t, iss.IAM)

	req := httptest.NewRequest(http.MethodGet, platformauth.MountPrefix+"/admin/billing/entitlements", nil)
	req.Header.Set(platformauth.HeaderOperatorToken, iss.Mint(iss.AccessClaims(operatorSub, "platform")))
	rec := serve(r, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "unauthenticated", errorCode(t, rec))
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

func TestDevelopmentOnboardingIsolation(t *testing.T) {
	iss := platformauthtest.New()
	iam := iss.IAM.OnboardingOnly()
	r := newIAMRouter(t, iam)
	g := r.Group(platformauth.MountPrefix, platformauth.RequirePlatformAuth(platformauth.AuthConfig{IAM: iam}))
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	g.GET("/admin/onboarding-requests", ok)
	g.GET("/admin/onboarding-requests/ai-usage", ok)
	g.GET("/admin/onboarding-requests/:id/files/:fileId/download", ok)
	g.POST("/admin/onboarding-requests/:id/status", ok)
	g.POST("/admin/onboarding-requests/:id/ai-runs", ok)
	for _, tc := range []struct {
		method, path, cap string
		roles             []string
		allowed           bool
	}{
		{"GET", "/admin/onboarding-requests", "support", []string{"support"}, false},
		{"GET", "/admin/onboarding-requests", "support", []string{"platform", "support"}, true},
		{"GET", "/admin/onboarding-requests/ai-usage", "support", []string{"platform", "support"}, true},
		{"GET", "/admin/onboarding-requests/ai-usage", "support", []string{"support"}, false},
		{"GET", "/admin/tenants", "platform", []string{"platform", "support"}, false},
		{"POST", "/admin/onboarding-requests/x/status", "support", []string{"platform", "support"}, false},
		{"GET", "/admin/onboarding-requests/x/files/y/download", "respond", []string{"platform", "respond"}, true},
		{"POST", "/admin/onboarding-requests/x/status", "respond", []string{"platform", "respond"}, true},
		{"POST", "/admin/onboarding-requests/x/ai-runs", "respond", []string{"platform", "respond"}, true},
		{"POST", "/admin/onboarding-requests/x/ai-runs", "support", []string{"platform", "support"}, false},
	} {
		token := iss.Mint(iss.AccessClaims(operatorSub, tc.roles...))
		rec := serve(r, iamRequest(tc.method, tc.path, platformAPICaller, token, tc.cap))
		require.Equal(t, tc.allowed, rec.Code == http.StatusOK, tc.path)
	}
}

func TestDevelopmentFederationRequiresDedicatedLambdaScope(t *testing.T) {
	t.Setenv("DEV_ASSISTANCE", "1")
	t.Setenv(platformauth.EnvFederationRoleARN, "")
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")
	_, err := platformauth.IAMAuthFromEnv(context.Background())
	require.Error(t, err)
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "mark8ly-development-MarketplaceAdminFunction-fixture")
	a, err := platformauth.IAMAuthFromEnv(context.Background())
	require.NoError(t, err)
	require.NotNil(t, a)
	t.Setenv(platformauth.EnvFederationRoleARN, platformAPIRole)
	_, err = platformauth.IAMAuthFromEnv(context.Background())
	require.Error(t, err)
}

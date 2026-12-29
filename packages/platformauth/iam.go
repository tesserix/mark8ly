package platformauth

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
)

// IAM caller identity: Tesserix platform-api calls this surface over SigV4 to
// mark8ly's IAM-only MarketplaceAdmin function URL, forwarding the console
// operator's Cognito access token. Mirrors tesserix-home platform-auth/iam.go.
//
// SECURITY: the request-context header is trusted ONLY while all of these hold:
//
//	(a) the function URL's auth type is AWS_IAM (Lambda verifies the SigV4
//	    signature before invoking) and the Lambda Web Adapter builds the header
//	    from the invoke event;
//	(b) every lambda:InvokeFunction permission on this function — in its
//	    resource policy AND in mark8ly's own roles' identity policies — is
//	    conditioned on lambda:InvokedViaFunctionUrl = true. A URL caller needs
//	    both lambda:InvokeFunctionUrl and lambda:InvokeFunction, so a principal
//	    with an unconditioned InvokeFunction can call the Invoke API directly
//	    with a hand-made function-URL event claiming ANY authorizer.iam.userArn,
//	    platform-api's included, which the adapter turns into this header;
//	(c) the function has no other event source or resource-policy grant.
//
// The real trust condition is that the request arrived through the AWS_IAM
// function URL via the Lambda Web Adapter. Any other path to the same mounts
// lets a client forge the header and become platform-api: a non-IAM front
// (CloudFront, API Gateway, a public URL), or the same image served over
// plain HTTP inside the VPC (the ECS backend task on :8087, which every
// mark8ly Lambda calls without SigV4). IAMAuthFromEnv therefore refuses to
// enable IAM auth outside Lambda (AWS_LAMBDA_FUNCTION_NAME unset), so
// a role ARN leaking into a shared env fails startup instead of opening it.

// Request headers.
const (
	// HeaderRequestContext is set by the Lambda Web Adapter to the invoke
	// event's requestContext, as JSON.
	HeaderRequestContext = "x-amzn-request-context"
	// HeaderOperatorToken carries the operator's Cognito access token.
	HeaderOperatorToken = "x-operator-token"
	// HeaderCapability names the capability the request exercises; the
	// operator token's capabilities claim must hold it.
	HeaderCapability = "X-Platform-Capability"
)

// MachineOperator is the operator recorded for a token-less MachineGETs call.
const MachineOperator = "service:tesserix-platform-api"

// DefaultMachineGETs is the production allowlist of reads platform-api may
// make with no operator (the nightly ParityCheck), keyed as
// CapabilityKey(method, route template after MountPrefix).
var DefaultMachineGETs = []string{"GET /admin/billing/entitlements"}

// Env names read by IAMAuthFromEnv.
const (
	EnvFederationRoleARN = "PLATFORM_FEDERATION_ROLE_ARN"
	EnvCognitoIssuer     = "PLATFORM_COGNITO_ISSUER"
	EnvCognitoClientID   = "PLATFORM_COGNITO_CLIENT_ID"
)

// IAMConfig configures NewIAMAuth.
type IAMConfig struct {
	// CallerRoleARN is platform-api's role, arn:aws:iam::<acct>:role/<name>
	// (no path: an assumed-role ARN omits it, so a pathed one never matches).
	CallerRoleARN string
	// Issuer is the staff Cognito pool's issuer URL.
	Issuer string
	// ClientID is the console app client the access token must carry.
	ClientID string
	// MachineGETs lists "GET /path" route templates (after MountPrefix)
	// platform-api may call without an operator token.
	MachineGETs []string
}

// IAMAuth identifies platform-api and the operator it acts for.
type IAMAuth struct {
	onboardingOnly bool
	callerRoleARN  string
	clientID       string
	verifier       *oidc.IDTokenVerifier
	machineGETs    []string
}

var (
	roleARNPattern        = regexp.MustCompile(`^arn:(aws|aws-cn|aws-us-gov):iam::(\d{12}):role/([\w+=,.@-]+)$`)
	assumedRoleARNPattern = regexp.MustCompile(`^arn:(aws|aws-cn|aws-us-gov):sts::(\d{12}):assumed-role/([\w+=,.@-]+)/[^/]+$`)
)

// NewIAMAuth validates cfg. It makes no network call: go-oidc fetches
// <issuer>/.well-known/jwks.json on first use and on an unknown kid.
func NewIAMAuth(ctx context.Context, cfg IAMConfig) (*IAMAuth, error) {
	if !roleARNPattern.MatchString(cfg.CallerRoleARN) {
		return nil, fmt.Errorf("platformauth: caller role %q is not a role ARN (arn:aws:iam::<account>:role/<name>, no path)", cfg.CallerRoleARN)
	}
	if cfg.Issuer == "" || cfg.ClientID == "" {
		return nil, errors.New("platformauth: IAM caller identity needs the Cognito issuer and client id")
	}
	for _, m := range cfg.MachineGETs {
		if !strings.HasPrefix(m, http.MethodGet+" /") {
			return nil, fmt.Errorf("platformauth: machine route %q is not a GET", m)
		}
	}
	// Token `iss` never has a trailing slash; the verifier compares exactly.
	issuer := strings.TrimSuffix(cfg.Issuer, "/")
	keys := oidc.NewRemoteKeySet(ctx, issuer+"/.well-known/jwks.json")
	return &IAMAuth{
		callerRoleARN: cfg.CallerRoleARN,
		clientID:      cfg.ClientID,
		verifier: oidc.NewVerifier(issuer, keys, &oidc.Config{
			SupportedSigningAlgs: []string{oidc.RS256},
			SkipClientIDCheck:    true, // access tokens have no `aud`; client_id is checked in verifyOperator
		}),
		machineGETs: cfg.MachineGETs,
	}, nil
}

// These public identifiers are shared with SST to keep the Lambda environment
// below 4 KiB. This does not include credentials or key material.
//
//go:embed console-identity.json
var consoleIdentity []byte

// IAMAuthFromEnv builds the IAMAuth from PLATFORM_FEDERATION_ROLE_ARN,
// PLATFORM_COGNITO_ISSUER and PLATFORM_COGNITO_CLIENT_ID. An unset role
// returns (nil, nil): the surface is not configured and refuses everything. A role without both Cognito
// values is an error, so a half-configured deploy fails at startup, and so
// is a role set outside Lambda: see the SECURITY comment above.
func IAMAuthFromEnv(ctx context.Context) (*IAMAuth, error) {
	role := strings.TrimSpace(os.Getenv(EnvFederationRoleARN))
	if os.Getenv("DEV_ASSISTANCE") == "1" {
		if role != "" || !strings.HasPrefix(os.Getenv("AWS_LAMBDA_FUNCTION_NAME"), "mark8ly-development-MarketplaceAdminFunction-") {
			return nil, errors.New("platformauth: development assistance requires an isolated development admin Lambda")
		}
		var pins struct{ CallerRoleARN, Issuer, ClientID string }
		if err := json.Unmarshal(consoleIdentity, &pins); err != nil {
			return nil, err
		}
		iam, err := NewIAMAuth(ctx, IAMConfig{CallerRoleARN: pins.CallerRoleARN, Issuer: pins.Issuer, ClientID: pins.ClientID})
		if err != nil {
			return nil, err
		}
		return iam.OnboardingOnly(), nil
	}
	if role == "" {
		return nil, nil
	}
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") == "" {
		return nil, fmt.Errorf("platformauth: %s is set outside Lambda; the IAM request context is only trustworthy behind the AWS_IAM function URL", EnvFederationRoleARN)
	}
	return NewIAMAuth(ctx, IAMConfig{
		CallerRoleARN: role,
		Issuer:        strings.TrimSpace(os.Getenv(EnvCognitoIssuer)),
		ClientID:      strings.TrimSpace(os.Getenv(EnvCognitoClientID)),
		MachineGETs:   DefaultMachineGETs,
	})
}

// OnboardingOnly restricts development federation to human operators working
// on the marketplace assistance queue. Other platform surfaces remain closed.
func (a IAMAuth) OnboardingOnly() *IAMAuth {
	a.onboardingOnly = true
	a.machineGETs = nil
	return &a
}

func onboardingCapability(method, path string) string {
	switch CapabilityKey(method, path) {
	case "GET " + MountPrefix + "/admin/onboarding-requests", "GET " + MountPrefix + "/admin/onboarding-requests/:id",
		"GET " + MountPrefix + "/admin/onboarding-requests/ai-usage":
		return "support"
	case "GET " + MountPrefix + "/admin/onboarding-requests/:id/files/:fileId/download", "POST " + MountPrefix + "/admin/onboarding-requests/:id/status",
		"POST " + MountPrefix + "/admin/onboarding-requests/:id/ai-runs":
		return "respond"
	}
	return ""
}

// identify authenticates an IAM request and returns the operator and
// capability to enforce. On failure it has already aborted the request.
func (a *IAMAuth) identify(c *gin.Context, requestContext string, logger *slog.Logger) (operator, capability string, ok bool) {
	role, err := callerRole(requestContext)
	if err != nil || role != a.callerRoleARN {
		// mark8ly's own admin and storefront servers call this same function
		// URL over IAM; only platform-api's exact role reaches this surface.
		reject(c, logger, "IAM caller is not the platform-api role")
		return "", "", false
	}
	capability = c.GetHeader(HeaderCapability)
	if len(capability) > maxIdentityLen {
		reject(c, logger, "capability exceeds max length")
		return "", "", false
	}

	raw := strings.TrimSpace(c.GetHeader(HeaderOperatorToken))
	if raw == "" {
		if !slices.Contains(a.machineGETs, CapabilityKey(c.Request.Method, strings.TrimPrefix(c.FullPath(), MountPrefix))) {
			reject(c, logger, "no operator token on a route outside the machine allowlist")
			return "", "", false
		}
		return MachineOperator, capability, true
	}

	sub, caps, err := a.verifyOperator(c.Request.Context(), raw)
	if err != nil {
		reject(c, logger, "operator token: "+err.Error())
		return "", "", false
	}
	if a.onboardingOnly && (capability == "" || capability != onboardingCapability(c.Request.Method, c.FullPath()) || !slices.Contains(caps, "platform")) {
		abort(c, http.StatusForbidden, "capability_insufficient", "development assistance access required")
		return "", "", false
	}
	// The header names what the caller asks for; the token bounds it, so a
	// forwarded token can never claim more than the operator holds.
	if capability != "" && !slices.Contains(caps, capability) {
		abort(c, http.StatusForbidden, "capability_insufficient",
			"the presented capability does not authorize this request")
		return "", "", false
	}
	return sub, capability, true
}

// callerRole maps the request-context JSON to the caller's role ARN,
// rebuilt from the assumed-role ARN.
func callerRole(requestContext string) (string, error) {
	var rc struct {
		Authorizer struct {
			IAM struct {
				AccountID string `json:"accountId"`
				UserArn   string `json:"userArn"`
			} `json:"iam"`
		} `json:"authorizer"`
	}
	if err := json.Unmarshal([]byte(requestContext), &rc); err != nil {
		return "", errors.New("unreadable request context")
	}
	iam := rc.Authorizer.IAM
	m := assumedRoleARNPattern.FindStringSubmatch(iam.UserArn)
	if m == nil {
		return "", errors.New("caller is not an assumed role")
	}
	if iam.AccountID != m[2] {
		return "", errors.New("account does not match the caller ARN")
	}
	return "arn:" + m[1] + ":iam::" + m[2] + ":role/" + m[3], nil
}

// verifyOperator checks signature, issuer and expiry, then token_use and
// client_id, and returns `sub` and the `capabilities` claim.
func (a *IAMAuth) verifyOperator(ctx context.Context, raw string) (string, []string, error) {
	token, err := a.verifier.Verify(ctx, raw)
	if err != nil {
		return "", nil, err
	}
	var claims struct {
		TokenUse     string          `json:"token_use"`
		ClientID     string          `json:"client_id"`
		Capabilities json.RawMessage `json:"capabilities"`
	}
	if err := token.Claims(&claims); err != nil {
		return "", nil, err
	}
	if claims.TokenUse != "access" {
		return "", nil, fmt.Errorf("token_use %q, want access", claims.TokenUse)
	}
	if claims.ClientID != a.clientID {
		return "", nil, errors.New("client_id is not the console client")
	}
	if token.Subject == "" || len(token.Subject) > maxIdentityLen {
		return "", nil, errors.New("subject missing or too long")
	}
	// A malformed capabilities claim yields none: deny, don't fail.
	var caps []string
	_ = json.Unmarshal(claims.Capabilities, &caps)
	return token.Subject, caps, nil
}

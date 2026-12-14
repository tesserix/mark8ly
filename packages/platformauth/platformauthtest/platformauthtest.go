// Package platformauthtest authenticates test requests to a
// RequirePlatformAuth surface the way production does: as platform-api's IAM
// role, carrying an operator's Cognito access token.
//
// A Pool is an in-process Cognito pool: an RSA key served as a JWKS by an
// httptest server, and an IAMAuth built by the production NewIAMAuth against
// it. Nothing here bypasses verification, and IAMAuthFromEnv is untouched.
package platformauthtest

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/mark8ly/platformauth"
)

const (
	// CallerRoleARN is the platform-api role every Pool trusts.
	CallerRoleARN = "arn:aws:iam::916521377677:role/tesserix-platform-api"
	// ClientID is the console app client every Pool's tokens carry.
	ClientID = "console-client"
)

// CallerContext is the request-context header Lambda builds for a
// platform-api call through the function URL.
var CallerContext = RequestContext("916521377677",
	"arn:aws:sts::916521377677:assumed-role/tesserix-platform-api/federation-session")

// RequestContext builds a request-context header for an IAM caller.
func RequestContext(accountID, userArn string) string {
	b, _ := json.Marshal(map[string]any{"authorizer": map[string]any{"iam": map[string]any{
		"accountId": accountID, "userArn": userArn,
	}}})
	return string(b)
}

// Pool is an in-test staff Cognito pool and the IAMAuth that trusts it.
type Pool struct {
	URL string
	IAM *platformauth.IAMAuth
	key *rsa.PrivateKey
}

// New starts a Pool. Its JWKS server lives until the test binary exits, so a
// Pool can be a package-level var shared by every test in a package. It
// panics on setup failure: there is no *testing.T to report to.
func New() *Pool {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"},
		}})
	}))
	iam, err := platformauth.NewIAMAuth(context.Background(), platformauth.IAMConfig{
		CallerRoleARN: CallerRoleARN,
		Issuer:        srv.URL,
		ClientID:      ClientID,
		MachineGETs:   platformauth.DefaultMachineGETs,
	})
	if err != nil {
		panic(err)
	}
	return &Pool{URL: srv.URL, IAM: iam, key: key}
}

// AuthConfig is an AuthConfig with this pool's IAMAuth and nothing else set.
func (p *Pool) AuthConfig() platformauth.AuthConfig {
	return platformauth.AuthConfig{IAM: p.IAM}
}

// AccessClaims are a valid console access token's claims for operator.
func (p *Pool) AccessClaims(operator string, capabilities ...string) map[string]any {
	return map[string]any{
		"iss":          p.URL,
		"sub":          operator,
		"token_use":    "access",
		"client_id":    ClientID,
		"capabilities": capabilities,
		"exp":          time.Now().Add(time.Hour).Unix(),
		"iat":          time.Now().Unix(),
	}
}

// Mint signs claims with this pool's key.
func (p *Pool) Mint(claims map[string]any) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: p.key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"))
	if err != nil {
		panic(err)
	}
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		panic(err)
	}
	return raw
}

// Authenticate decorates req as platform-api calling for operator with
// capability, and returns it. An empty operator sends no token (a machine
// call, admitted only on platformauth.DefaultMachineGETs); an empty
// capability sends no capability header, and the token holds none.
func (p *Pool) Authenticate(req *http.Request, operator, capability string) *http.Request {
	req.Header.Set(platformauth.HeaderRequestContext, CallerContext)
	if operator != "" {
		var caps []string
		if capability != "" {
			caps = []string{capability}
		}
		req.Header.Set(platformauth.HeaderOperatorToken, p.Mint(p.AccessClaims(operator, caps...)))
	}
	if capability != "" {
		req.Header.Set(platformauth.HeaderCapability, capability)
	}
	return req
}

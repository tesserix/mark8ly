package platformadmin_test

// Shared authenticated-request test fixtures for handler and route tests
// that go through RequirePlatformAuth.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mark8ly/platformauth/platformauthtest"
)

// testPool is the Cognito pool every authedRequest is signed by; testIAM is
// the IAMAuth that trusts it, for Deps.IAM and AuthConfig.IAM.
var (
	testPool = platformauthtest.New()
	testIAM  = testPool.IAM
)

// caller is who an authedRequest claims to be.
type caller struct{ operator, capability string }

type reqOpt func(*caller)

// withoutOperator sends no operator token: a machine call, which the IAM
// layer admits only on platformauth.DefaultMachineGETs.
func withoutOperator(in *caller)   { in.operator = "" }
func withoutCapability(in *caller) { in.capability = "" }

// withCapability overrides the presented capability value.
func withCapability(v string) reqOpt {
	return func(in *caller) { in.capability = v }
}

// authedRequest is platform-api calling for operator op_7f3a with
// capability audit.read, unless opts say otherwise.
func authedRequest(t *testing.T, method, target string, body []byte, opts ...reqOpt) *http.Request {
	t.Helper()
	in := caller{operator: "op_7f3a", capability: "audit.read"}
	for _, o := range opts {
		o(&in)
	}
	return testPool.Authenticate(httptest.NewRequest(method, target, bytes.NewReader(body)), in.operator, in.capability)
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Error
}

package platformauth_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/platformauth"
	"github.com/mark8ly/platformauth/platformauthtest"
)

// pool is the Cognito pool every request in this file is authenticated
// against, and newRouter's IAMAuth trusts.
var pool = platformauthtest.New()

func newRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(platformauth.RequirePlatformAuth(pool.AuthConfig()))
	r.GET("/admin/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"operator":   c.GetString("platform_operator_id"),
			"capability": c.GetString("platform_capability"),
		})
	})
	r.POST("/admin/ping", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	return r
}

// caller is who an authedRequest claims to be.
type caller struct{ operator, capability string }

type reqOpt func(*caller)

func withoutCapability(in *caller) { in.capability = "" }

// withCapability overrides the presented capability value.
func withCapability(v string) reqOpt {
	return func(in *caller) { in.capability = v }
}

// authedRequest is an authentic platform-api call for operator op_7f3a with
// capability audit.read, unless opts say otherwise.
func authedRequest(t *testing.T, method, target string, body []byte, opts ...reqOpt) *http.Request {
	t.Helper()
	in := caller{operator: "op_7f3a", capability: "audit.read"}
	for _, o := range opts {
		o(&in)
	}
	return pool.Authenticate(httptest.NewRequest(method, target, bytes.NewReader(body)), in.operator, in.capability)
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Error
}

// Cell: authentic read -> allowed, context populated.
func TestValidReadIsAllowed(t *testing.T) {
	r := newRouter(t)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/admin/ping", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "op_7f3a")
	require.Contains(t, rec.Body.String(), "audit.read")
}

// Cell: write without capability -> refused. Never inferred from the route.
func TestWriteWithoutCapabilityIsRefused(t *testing.T) {
	r := newRouter(t)
	body := []byte(`{"x":1}`)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodPost, "/admin/ping", body, withoutCapability))

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "capability_required", errorCode(t, rec))
}

// The method write-enforcement classifies is upper-cased first: gin's
// router happens to 404 a lowercase method before reaching a real handler,
// but that safety must not be the only thing standing between a lowercase
// write and being treated as a read.
func TestLowercaseWriteMethodStillRequiresCapability(t *testing.T) {
	r := newRouter(t)
	body := []byte(`{"x":1}`)
	req := authedRequest(t, "post", "/admin/ping", body, withoutCapability)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "capability_required", errorCode(t, rec))
}

// Fix round 1, item 4: operator/capability are bounded at 256 bytes so a
// buggy or compromised gateway cannot write unbounded junk into the audit
// trail this surface exists to produce. Rejected through the SAME opaque
// unauthenticated path as every other failure here — no new oracle.
func TestOversizedOperatorIsRefused(t *testing.T) {
	r := newRouter(t)
	tooLong := strings.Repeat("a", 257)

	req := authedRequest(t, http.MethodGet, "/admin/ping", nil, func(in *caller) {
		in.operator = tooLong
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "unauthenticated", errorCode(t, rec))
}

// Every 401 this middleware can produce — no request context, another IAM
// role, an oversized identity field, a forged token — must be byte-for-byte
// the same response body: distinguishing them tells an attacker which half
// of the check they passed.
func TestAllUnauthenticatedBodiesAreByteIdentical(t *testing.T) {
	r := newRouter(t)
	serve := func(req *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
		return rec
	}

	missing := serve(httptest.NewRequest(http.MethodGet, "/admin/ping", nil))

	otherRole := authedRequest(t, http.MethodGet, "/admin/ping", nil)
	otherRole.Header.Set(platformauth.HeaderRequestContext, platformauthtest.RequestContext("838547582458",
		"arn:aws:sts::838547582458:assumed-role/mark8ly-production-admin/s"))

	oversized := authedRequest(t, http.MethodGet, "/admin/ping", nil, func(in *caller) {
		in.operator = strings.Repeat("a", 257)
	})

	forged := authedRequest(t, http.MethodGet, "/admin/ping", nil)
	forged.Header.Set(platformauth.HeaderOperatorToken, platformauthtest.New().Mint(pool.AccessClaims("op_7f3a", "audit.read")))

	for _, req := range []*http.Request{otherRole, oversized, forged} {
		require.Equal(t, missing.Body.String(), serve(req).Body.String())
	}
}

// Capability PRESENCE is enforced; capability VALUE is not — pending #333.
// This test pins BOTH halves so the enforcement matrix cannot drift
// silently in either direction:
//
//   - the declared switch is off, and
//   - with it off, an arbitrary capability string admits a write.
//
// MUTATION: flip CapabilityValueChecked to true in middleware.go and the
// second half fails — with 403 capability_route_undeclared here, since
// "/admin/ping" is this test's own throwaway route and was never declared
// in RequiredWriteCapabilities (a real mounted write route with a matching
// declared-but-empty entry would instead fail with capability_insufficient,
// since "not.a.real.capability" != ""). Either way the write stops being
// admitted — which is the point. The constant is a real switch wired to
// the real check, not a marker; a future #333 implementer flips it and
// fills in RequiredWriteCapabilities' values rather than writing the gate
// from scratch.
func TestWriteCapabilityValueIsRecordedButNotEnforced(t *testing.T) {
	require.False(t, platformauth.CapabilityValueChecked,
		"value enforcement is off pending #333; if this is now on, the second half of this test and the note in middleware.go both need updating")

	r := newRouter(t)
	body := []byte(`{"x":1}`)

	// A capability nobody has ever defined, on an otherwise authentic
	// write. It is admitted, and the value is carried through to the audit
	// context rather than checked against anything.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodPost, "/admin/ping", body,
		withCapability("not.a.real.capability")))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// And the read path reports the value it recorded, unmodified.
	readRec := httptest.NewRecorder()
	r.ServeHTTP(readRec, authedRequest(t, http.MethodGet, "/admin/ping", nil,
		withCapability("not.a.real.capability")))
	require.Equal(t, http.StatusOK, readRec.Code)
	require.Contains(t, readRec.Body.String(), `"capability":"not.a.real.capability"`)
}

// boolPtr is a tiny helper for AuthConfig.CapabilityChecked, which is a
// *bool specifically so its zero value (nil) is distinguishable from an
// explicit false — see AuthConfig's doc comment in middleware.go.
func boolPtr(b bool) *bool { return &b }

// newRouterWithCapabilityConfig is newRouter's counterpart for the tests
// below: it lets a test override AuthConfig.CapabilityChecked and
// RequiredCapabilities, which newRouter deliberately does not expose —
// every other test in this file exercises the shipped, switch-off state.
// A nil checked argument leaves CapabilityChecked unset, exactly as every
// production caller (Register, cmd/marketplace-api/main.go) does.
func newRouterWithCapabilityConfig(t *testing.T, checked *bool, required map[string]string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	r := gin.New()
	cfg := pool.AuthConfig()
	cfg.CapabilityChecked = checked
	cfg.RequiredCapabilities = required
	r.Use(platformauth.RequirePlatformAuth(cfg))
	r.POST("/admin/ping", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	return r
}

// TestAuthConfigCapabilityCheckedNilDefaultsToProductionOff proves the
// thing #364 requires above everything else: leaving CapabilityChecked
// unset — what every production caller does — behaves EXACTLY like the
// shipped CapabilityValueChecked=false constant, not like some other
// default. If this ever starts failing, either the fallback in
// RequirePlatformAuth broke or CapabilityValueChecked itself changed; both
// are shipping-blocking for #364.
func TestAuthConfigCapabilityCheckedNilDefaultsToProductionOff(t *testing.T) {
	require.False(t, platformauth.CapabilityValueChecked,
		"production default must be off; #364 must not flip this")

	r := newRouterWithCapabilityConfig(t, nil, nil)
	body := []byte(`{"x":1}`)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodPost, "/admin/ping", body,
		withCapability("literally.anything")))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

// TestCapabilityCheckedOnAdmitsMatchingCapability: switch ON, presented
// capability equals the declared required value -> admitted.
func TestCapabilityCheckedOnAdmitsMatchingCapability(t *testing.T) {
	required := map[string]string{
		platformauth.CapabilityKey(http.MethodPost, "/admin/ping"): "billing.trial.extend",
	}
	r := newRouterWithCapabilityConfig(t, boolPtr(true), required)
	body := []byte(`{"x":1}`)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodPost, "/admin/ping", body,
		withCapability("billing.trial.extend")))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

// TestCapabilityCheckedOnRefusesMismatchedCapability: switch ON,
// presented capability differs from the declared required value -> 403
// capability_insufficient. This is the "your capability is wrong" cell —
// distinguishable from the "this route declared nothing" cell below.
func TestCapabilityCheckedOnRefusesMismatchedCapability(t *testing.T) {
	required := map[string]string{
		platformauth.CapabilityKey(http.MethodPost, "/admin/ping"): "billing.trial.extend",
	}
	r := newRouterWithCapabilityConfig(t, boolPtr(true), required)
	body := []byte(`{"x":1}`)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodPost, "/admin/ping", body,
		withCapability("something.else")))
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "capability_insufficient", errorCode(t, rec))
}

// TestCapabilityCheckedOnFailsClosedForUndeclaredRoute: switch ON, the
// write route has NO entry in the lookup at all -> refused with a code
// distinguishable from a capability mismatch. A missing declaration is a
// mark8ly bug (nothing to fix on the caller's side by presenting a
// different capability); a mismatch is a caller bug. Conflating them would
// send whoever is debugging a production refusal to the wrong place.
func TestCapabilityCheckedOnFailsClosedForUndeclaredRoute(t *testing.T) {
	r := newRouterWithCapabilityConfig(t, boolPtr(true), map[string]string{})
	body := []byte(`{"x":1}`)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodPost, "/admin/ping", body,
		withCapability("anything")))
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "capability_route_undeclared", errorCode(t, rec))
	require.NotEqual(t, "capability_insufficient", errorCode(t, rec))
}

// newRouterWithReadCapabilityConfig is newRouter's counterpart for the read
// gate: it lets a test override AuthConfig.RequiredReadCaps, which newRouter
// deliberately does not expose. A nil required argument leaves
// RequiredReadCaps unset, exactly as every production caller does, and the
// route is mounted with the SAME GET method every read on this surface uses.
func newRouterWithReadCapabilityConfig(t *testing.T, required map[string]string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	r := gin.New()
	cfg := pool.AuthConfig()
	cfg.RequiredReadCaps = required
	r.Use(platformauth.RequirePlatformAuth(cfg))
	r.GET("/admin/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"operator":   c.GetString("platform_operator_id"),
			"capability": c.GetString("platform_capability"),
		})
	})
	return r
}

// TestDeclaredReadWithExactCapabilityIsAdmitted: a read route declared in
// RequiredReadCaps, presented with an operator and the exact required
// capability, is admitted.
func TestDeclaredReadWithExactCapabilityIsAdmitted(t *testing.T) {
	required := map[string]string{
		platformauth.CapabilityKey(http.MethodGet, "/admin/ping"): "rotate-credentials",
	}
	r := newRouterWithReadCapabilityConfig(t, required)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/admin/ping", nil,
		withCapability("rotate-credentials")))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

// TestDeclaredReadWithWrongCapabilityIsRefused: the same declared route,
// presented with "platform" — the value the console's audit module
// actually sends today — is refused. Exact string equality, no
// implication between capabilities (#275).
func TestDeclaredReadWithWrongCapabilityIsRefused(t *testing.T) {
	required := map[string]string{
		platformauth.CapabilityKey(http.MethodGet, "/admin/ping"): "rotate-credentials",
	}
	r := newRouterWithReadCapabilityConfig(t, required)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/admin/ping", nil,
		withCapability("platform")))
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "capability_insufficient", errorCode(t, rec))
}

// TestDeclaredReadWithNoCapabilityHeaderIsRefused: the declared route,
// presented with an operator but no capability header at all, is refused
// 401 capability_required — not silently admitted.
func TestDeclaredReadWithNoCapabilityHeaderIsRefused(t *testing.T) {
	required := map[string]string{
		platformauth.CapabilityKey(http.MethodGet, "/admin/ping"): "rotate-credentials",
	}
	r := newRouterWithReadCapabilityConfig(t, required)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/admin/ping", nil, withoutCapability))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "capability_required", errorCode(t, rec))
}

// TestUndeclaredReadRouteWithNoCapabilityAtAllStillSucceeds is the
// load-bearing assertion of this task: a read route that is ABSENT from
// RequiredReadCapabilities — every shipped read on this surface today,
// including /admin/audit-logs, /admin/health, and both billing reads — must
// keep working with no capability header whatsoever. This
// is the regression that would take down four routes already live in
// production if the read gate's undeclared branch ever changed to fail
// closed instead of proceeding.
func TestUndeclaredReadRouteWithNoCapabilityAtAllStillSucceeds(t *testing.T) {
	// Empty map, not nil: proves an explicitly-empty read map — the
	// production shape before break-glass's own entry is considered —
	// still lets an undeclared route straight through.
	r := newRouterWithReadCapabilityConfig(t, map[string]string{})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/admin/ping", nil, withoutCapability))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

// TestRequiredReadCapabilitiesHasExactlyTheBreakGlassEntry pins the
// production map's shape: exactly one entry, keyed on the break-glass GET
// route's full template, requiring "rotate-credentials". A second entry
// appearing here without a corresponding update to this test is exactly
// the kind of silent scope creep #364's write-map coverage test guards
// against on the write side.
func TestRequiredReadCapabilitiesHasExactlyTheBreakGlassEntry(t *testing.T) {
	require.Len(t, platformauth.RequiredReadCapabilities, 1)

	key := platformauth.CapabilityKey(http.MethodGet, "/api/v1/platform/admin/break-glass")
	required, declared := platformauth.RequiredReadCapabilities[key]
	require.True(t, declared, "break-glass GET route must be declared in RequiredReadCapabilities")
	require.Equal(t, "rotate-credentials", required)
}

// TestAuthConfigRequiredReadCapsNilDefaultsToProductionMap mirrors
// TestAuthConfigCapabilityCheckedNilDefaultsToProductionOff: leaving
// RequiredReadCaps unset — what every production caller does — must behave
// exactly like falling back to the real RequiredReadCapabilities map, so a
// request against the real break-glass route template is gated even though
// this test never set RequiredReadCaps itself.
func TestAuthConfigRequiredReadCapsNilDefaultsToProductionMap(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(platformauth.RequirePlatformAuth(pool.AuthConfig()))
	r.GET("/api/v1/platform/admin/break-glass", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// No capability at all against the real, undeclared-in-test-but-real
	// production route: refused, because RequiredReadCapabilities really
	// does declare it even though this test passed nothing for
	// RequiredReadCaps.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/break-glass", nil,
		withoutCapability))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "capability_required", errorCode(t, rec))

	// And the exact required value admits it.
	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, authedRequest(t, http.MethodGet, "/api/v1/platform/admin/break-glass", nil,
		withCapability("rotate-credentials")))
	require.Equal(t, http.StatusOK, okRec.Code, okRec.Body.String())
}

package platformadmin_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/platform/platformadmin"
	"github.com/mark8ly/platformauth"
	"github.com/mark8ly/platformauth/platformauthtest"
)

// testPool is the Cognito pool authedRequest signs with; its IAMAuth is what
// the routers below trust.
var testPool = platformauthtest.New()

func newTestRouter(t *testing.T, iam *platformauth.IAMAuth) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	r := gin.New()
	platformadmin.Register(r.Group(platformadmin.MountPrefix), platformadmin.Deps{IAM: iam})
	return r
}

// authedRequest builds an authentic platform-api request for an operator,
// so tests can prove the positive path (not just rejections) actually works
// end to end.
func authedRequest(method, path string) *http.Request {
	return testPool.Authenticate(httptest.NewRequest(method, path, nil), "op_7f3a", "")
}

// TestNegativeControl is the acceptance criterion from #720: a made-up
// path under the same prefix must answer 404 (proving the router itself
// has no route there, as expected) while the REAL route, hit
// unauthenticated, answers 401 — not 404. Both landing on 404 would mean this surface was
// never mounted at all, which is indistinguishable from success in a
// smoke test that only asserts "not 200" — the exact silent failure #720
// names. Driven through router.ServeHTTP on the real router, not a
// GET-on-a-POST-route 405-vs-404 probe: HandleMethodNotAllowed defaults to
// false in every service here, so an unmatched method 404s whether or not
// the route is mounted, and would not distinguish the two cases.
func TestNegativeControl(t *testing.T) {
	r := newTestRouter(t, testPool.IAM)

	t.Run("real route unauthenticated answers 401, not 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, platformadmin.MountPrefix+"/admin/health", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusUnauthorized, w.Code,
			"the real, mounted route must reject an unauthenticated request with 401")
	})

	// mark8ly#720 Task 5: the same proof, extended to the email-template
	// GET this task adds. This subtest uses its own router — built with
	// EmailTemplates/EmailTemplateRegistry wired via
	// emailTemplatesTestRouter (email_templates_test.go) — because plain
	// r above has neither, so the route wouldn't mount at all and this
	// would 404 for the wrong reason (unmounted, not unauthenticated),
	// which is exactly the ambiguity this whole test exists to rule out.
	t.Run("email templates route unauthenticated answers 401, not 404", func(t *testing.T) {
		er := emailTemplatesTestRouter(t, testPool.IAM)
		req := httptest.NewRequest(http.MethodGet, platformadmin.MountPrefix+"/admin/email-templates", nil)
		w := httptest.NewRecorder()
		er.ServeHTTP(w, req)

		require.Equal(t, http.StatusUnauthorized, w.Code,
			"the email-templates route must reject an unauthenticated request with 401")
	})

	t.Run("made-up path under the same prefix answers 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, platformadmin.MountPrefix+"/admin/this-route-does-not-exist", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusNotFound, w.Code,
			"an unmounted path must 404 — if this were also 401 the middleware would be swallowing routing")
	})
}

// TestAuthenticatedRequestReachesHandler proves the positive path: an
// authentic request actually reaches the health handler and gets a 200, not
// just that unauthenticated requests get rejected. Without this, a
// middleware bug that rejects EVERY request would still pass
// TestNegativeControl.
func TestAuthenticatedRequestReachesHandler(t *testing.T) {
	r := newTestRouter(t, testPool.IAM)

	req := authedRequest(http.MethodGet, platformadmin.MountPrefix+"/admin/health")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, "an authentic request must reach the handler: %s", w.Body.String())
}

// TestNotConfigured_MissingIAMAnswers503 matches marketplace-api's
// fail-closed posture: no IAMAuth leaves the surface mounted but inert
// rather than open, so it refuses every request instead of accepting any.
func TestNotConfigured_MissingIAMAnswers503(t *testing.T) {
	r := newTestRouter(t, nil)

	req := httptest.NewRequest(http.MethodGet, platformadmin.MountPrefix+"/admin/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusServiceUnavailable, w.Code)
}

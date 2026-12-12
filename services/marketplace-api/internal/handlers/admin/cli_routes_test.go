package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/authz"
)

func TestCLIContextUsesVerifiedIdentityAndCurrentMembership(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fga := authz.NewFakeClient()
	fga.Grant("gip-user", authz.RoleStaff, "tenant-a")
	verifier := &auth.FakeVerifier{UserID: "gip-user", TenantID: "tenant-a"}
	r := gin.New()
	RegisterCLIContext(r.Group("/api/v1"), verifier, authz.NewMiddleware(fga, nil))
	request := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/v1/cli/context", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("X-User-Id", "attacker")
		req.Header.Set("X-Tenant-Id", "tenant-b")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if w := request(""); w.Code != 401 {
		t.Fatalf("missing token: %d", w.Code)
	}
	w := request("valid")
	var response struct {
		Data struct {
			UserID   string `json:"user_id"`
			TenantID string `json:"tenant_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || response.Data.UserID != "gip-user" || response.Data.TenantID != "tenant-a" {
		t.Fatalf("context: %d %s", w.Code, w.Body.String())
	}
	fga.Revoke("gip-user", "tenant-a")
	if w := request("valid"); w.Code != 404 {
		t.Fatalf("revoked membership: %d", w.Code)
	}
	verifier.TenantID = ""
	if w := request("valid"); w.Code != 404 {
		t.Fatalf("claimless token: %d", w.Code)
	}
	verifier.Err = errors.New("expired")
	if w := request("expired"); w.Code != 401 {
		t.Fatalf("expired token: %d", w.Code)
	}
}

func TestCLIContextDisabledWithoutVerifier(t *testing.T) {
	r := gin.New()
	RegisterCLIContext(r.Group("/api/v1"), nil, nil)
	if len(r.Routes()) != 0 {
		t.Fatal("CLI route enabled without verifier")
	}
}

type unavailableCLIAuthz struct{ *authz.FakeClient }

func (unavailableCLIAuthz) Check(context.Context, string, string, string) (bool, error) {
	return false, errors.New("authorization dependency unavailable")
}

func TestCLIContextFailsClosedForViewerAndAuthorizationOutage(t *testing.T) {
	for _, tc := range []struct {
		name   string
		client authz.Client
		status int
	}{
		{"viewer", func() authz.Client {
			f := authz.NewFakeClient()
			f.Grant("user-a", authz.RoleViewer, "tenant-a")
			return f
		}(), 404},
		{"outage", unavailableCLIAuthz{authz.NewFakeClient()}, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			RegisterCLIContext(r.Group("/api/v1"), &auth.FakeVerifier{UserID: "user-a", TenantID: "tenant-a"}, authz.NewMiddleware(tc.client, nil))
			req := httptest.NewRequest("GET", "/api/v1/cli/context", nil)
			req.Header.Set("Authorization", "Bearer synthetic-token")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.status || strings.Contains(w.Body.String(), "tenant-a") {
				t.Fatalf("did not fail closed: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

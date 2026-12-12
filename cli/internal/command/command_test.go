package command

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoginVerifiesIdentityAndExplicitStoreBeforeSaving(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-token" {
			t.Error("missing bearer")
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/cli/context":
			_, _ = w.Write([]byte(`{"data":{"user_id":"gip-user","tenant_id":"tenant-a","auth_method":"cli_session"}}`))
		case "/api/cli/stores":
			_, _ = w.Write([]byte(`{"data":[{"id":"store-a","name":"Test Store","slug":"test-store","status":"active"}]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	dir := filepath.Join(t.TempDir(), "credentials")
	var out, errs bytes.Buffer
	code := runJSON(context.Background(), []string{"auth", "login", "--token-stdin", "--api-url", server.URL, "--store", "test-store"}, strings.NewReader("synthetic-token\n"), &out, &errs, dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if strings.Contains(out.String(), "synthetic-token") {
		t.Fatal("credential leaked")
	}
	var result map[string]any
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["tenant_id"] != "tenant-a" || result["user_id"] != "gip-user" {
		t.Fatalf("wrong context: %s", out.String())
	}
	info, err := os.Stat(filepath.Join(dir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("credential mode %o", info.Mode().Perm())
	}
}

func TestLoginFailureNeverCreatesOrOverwritesCredentials(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		contextStatus int
		stores        string
		exit          int
	}{
		{"expired", 401, `{"data":[]}`, 3},
		{"membership denied", 404, `{"data":[]}`, 5},
		{"foreign store", 200, `{"data":[{"id":"store-b","slug":"other"}]}`, 5},
		{"empty store list", 200, `{"data":[]}`, 5},
		{"malformed store list", 200, `{"data":null}`, 1},
		{"rate limited", 429, `{"data":[]}`, 9},
		{"dependency failure", 503, `{"data":[]}`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/cli/context" {
					w.WriteHeader(tc.contextStatus)
					_, _ = w.Write([]byte(`{"data":{"user_id":"user-a","tenant_id":"tenant-a","auth_method":"cli_session"},"token":"synthetic-secret"}`))
					return
				}
				_, _ = w.Write([]byte(tc.stores))
			}))
			defer server.Close()
			dir := filepath.Join(t.TempDir(), "credentials")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			original := []byte("previous-session-unchanged")
			if err := os.WriteFile(filepath.Join(dir, "session.json"), original, 0600); err != nil {
				t.Fatal(err)
			}
			var out, errs bytes.Buffer
			code := runJSON(context.Background(), []string{"auth", "login", "--token-stdin", "--api-url", server.URL, "--store", "wanted"}, strings.NewReader("synthetic-secret"), &out, &errs, dir)
			if code != tc.exit {
				t.Fatalf("exit %d, want %d: %s", code, tc.exit, errs.String())
			}
			after, err := os.ReadFile(filepath.Join(dir, "session.json"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, original) {
				t.Fatal("failed login changed session")
			}
			if out.Len() != 0 || strings.Contains(errs.String(), "synthetic-secret") {
				t.Fatalf("unsafe error output: %s %s", out.String(), errs.String())
			}
		})
	}
}

func TestCommandsRecheckAuthorityAndSelectStoresExplicitly(t *testing.T) {
	t.Parallel()
	allowed := true
	tenant := "tenant-a"
	var requestedPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/cli/context":
			if !allowed {
				w.WriteHeader(404)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"user_id": "user-a", "tenant_id": tenant, "auth_method": "cli_session"}})
		case "/api/cli/stores":
			_, _ = w.Write([]byte(`{"data":[{"id":"store-a","slug":"first","name":"First"},{"id":"store-b","slug":"second","name":"Second"}]}`))
		default:
			requestedPath = r.URL.RequestURI()
			_, _ = w.Write([]byte(`{"data":[{"id":"product-a"}]}`))
		}
	}))
	defer server.Close()
	dir := filepath.Join(t.TempDir(), "credentials")
	call := func(args []string, input string) (int, string, string) {
		t.Helper()
		var out, errs bytes.Buffer
		code := runJSON(context.Background(), args, strings.NewReader(input), &out, &errs, dir)
		return code, out.String(), errs.String()
	}
	if code, _, err := call([]string{"auth", "login", "--api-url", server.URL, "--token-stdin", "--store", "first"}, "synthetic-token"); code != 0 {
		t.Fatal(err)
	}
	if code, _, err := call([]string{"stores", "use", "--store", "second"}, ""); code != 0 {
		t.Fatal(err)
	}
	if code, out, err := call([]string{"auth", "status"}, ""); code != 0 || !strings.Contains(out, `"id":"store-b"`) {
		t.Fatalf("status %d %s %s", code, out, err)
	}
	if code, out, err := call([]string{"api", "get", "--path", "products?limit=2"}, ""); code != 0 || !strings.Contains(out, "product-a") {
		t.Fatalf("read %d %s %s", code, out, err)
	}
	if requestedPath != "/api/cli/stores/store-b/products?limit=2" {
		t.Fatalf("wrong scope: %s", requestedPath)
	}
	tenant = "tenant-b"
	if code, _, _ := call([]string{"auth", "status"}, ""); code != 4 {
		t.Fatalf("changed tenant exit %d", code)
	}
	tenant = "tenant-a"
	allowed = false
	requestedPath = ""
	if code, _, _ := call([]string{"api", "get", "--path", "products"}, ""); code != 5 {
		t.Fatalf("revoked membership exit %d", code)
	}
	if requestedPath != "" {
		t.Fatal("read executed after revocation")
	}
	if code, out, err := call([]string{"auth", "logout"}, ""); code != 0 || !strings.Contains(out, `"remote_revoked":false`) {
		t.Fatalf("logout %d %s %s", code, out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "session.json")); !os.IsNotExist(err) {
		t.Fatal("credential remained after logout")
	}
}

func TestLoginRefusesRedirectsAndInsecureOrigins(t *testing.T) {
	t.Parallel()
	leaked := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = true }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer redirect.Close()
	for _, tc := range []struct {
		origin string
		exit   int
	}{{redirect.URL, 1}, {"http://api.example.test", 2}, {"https://api.example.test/path", 2}, {"https://user:password@api.example.test", 2}} {
		var out, errs bytes.Buffer
		code := runJSON(context.Background(), []string{"auth", "login", "--token-stdin", "--api-url", tc.origin, "--store", "store-a"}, strings.NewReader("synthetic-token"), &out, &errs, filepath.Join(t.TempDir(), "credentials"))
		if code != tc.exit {
			t.Fatalf("exit %d want %d: %s", code, tc.exit, errs.String())
		}
	}
	if leaked {
		t.Fatal("followed redirect with credential")
	}
}

func TestReadPathsCannotEscapeSelectedStore(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"../products", "%2e%2e/products", "products/%252e%252e", "https://other.test/products", "//other.test", "/products", "products/../orders", "products%2f..%2forders", "products#fragment", "products?tenant_id=foreign", "account", "products\\..\\orders"} {
		if _, err := readPath(path); err == nil {
			t.Errorf("accepted unsafe path %q", path)
		}
	}
	if got, err := readPath("products?search=blue+shirt&limit=20"); err != nil || got != "products?search=blue+shirt&limit=20" {
		t.Fatalf("valid query: %s %v", got, err)
	}
}

func TestCredentialsRejectPublicPermissionsAndSymlinks(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"public directory", "public file", "symlink file", "symlink directory"} {
		t.Run(kind, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "credentials")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "session.json")
			switch kind {
			case "public directory":
				if err := os.Chmod(dir, 0755); err != nil {
					t.Fatal(err)
				}
			case "public file":
				if err := os.WriteFile(file, []byte(`{}`), 0644); err != nil {
					t.Fatal(err)
				}
			case "symlink file":
				if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), file); err != nil {
					t.Fatal(err)
				}
			case "symlink directory":
				link := filepath.Join(t.TempDir(), "link")
				if err := os.Symlink(dir, link); err != nil {
					t.Fatal(err)
				}
				dir = link
			}
			var out, errs bytes.Buffer
			code := runJSON(context.Background(), []string{"auth", "status"}, strings.NewReader(""), &out, &errs, dir)
			if code != 1 || !strings.Contains(errs.String(), "credential_storage") {
				t.Fatalf("unsafe storage accepted: %d %s", code, errs.String())
			}
		})
	}
}

func TestCustomAdminDomainMustMatchAuthorizedStoreIDAndSlug(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, storeID string
		exit          int
	}{{"matching store", "store-a", 0}, {"foreign store with same slug", "store-b", 4}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/cli/context":
					_, _ = w.Write([]byte(`{"data":{"user_id":"user-a","tenant_id":"tenant-a","auth_method":"cli_session"}}`))
				case "/api/cli/stores":
					_, _ = w.Write([]byte(`{"data":[{"id":"store-a","slug":"my-store","name":"My Store"}]}`))
				case "/api/cli/resolve-domain":
					if r.URL.Query().Get("domain") != "merchant.example" {
						t.Errorf("unexpected domain %s", r.URL.RawQuery)
					}
					_ = json.NewEncoder(w).Encode(map[string]string{"slug": "my-store", "store_id": tc.storeID})
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			var out, errs bytes.Buffer
			dir := filepath.Join(t.TempDir(), "credentials")
			code := runJSON(context.Background(), []string{"auth", "login", "--token-stdin", "--api-url", server.URL, "--store", "my-store", "--admin-url", "https://admin.merchant.example"}, strings.NewReader("synthetic-token"), &out, &errs, dir)
			if code != tc.exit {
				t.Fatalf("exit %d, want %d: %s %s", code, tc.exit, out.String(), errs.String())
			}
		})
	}
}

func TestDiscoverListsVerifiedStoresWithoutPersistingToken(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-token" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/api/cli/context" {
			_, _ = w.Write([]byte(`{"data":{"user_id":"user-a","tenant_id":"tenant-a","auth_method":"cli_session"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"store-a","slug":"my-store","name":"My Store"}]}`))
	}))
	defer server.Close()
	var out, errs bytes.Buffer
	dir := filepath.Join(t.TempDir(), "credentials")
	code := runJSON(context.Background(), []string{"auth", "discover", "--token-stdin", "--api-url", server.URL}, strings.NewReader("synthetic-token"), &out, &errs, dir)
	if code != 0 || !strings.Contains(out.String(), `"slug":"my-store"`) || !strings.Contains(out.String(), `"tenant_id":"tenant-a"`) {
		t.Fatalf("discover %d %s %s", code, out.String(), errs.String())
	}
	if strings.Contains(out.String(), "synthetic-token") {
		t.Fatal("discovery leaked token")
	}
	if _, err := os.Stat(filepath.Join(dir, "session.json")); !os.IsNotExist(err) {
		t.Fatal("discovery persisted credentials")
	}
}

func TestPlatformAdminURLMatchesAuthorizedWearYourArtStore(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, adminURL, slug string
		exit                 int
	}{
		{"matching admin site", "https://wear-your-art-admin.mark8ly.com/", "wear-your-art", 0},
		{"different admin site", "https://another-store-admin.mark8ly.com/", "wear-your-art", 4},
		{"store not authorized", "https://wear-your-art-admin.mark8ly.com/", "another-store", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/cli/context":
					if err := json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"user_id": "synthetic-user", "tenant_id": "synthetic-tenant", "auth_method": "cli_session"}}); err != nil {
						t.Errorf("write identity fixture: %v", err)
					}
				case "/api/cli/stores":
					if err := json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "synthetic-store", "name": "Synthetic Store", "slug": tc.slug, "status": "active"}}}); err != nil {
						t.Errorf("write stores fixture: %v", err)
					}
				default:
					t.Errorf("unexpected API request %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			var out, errs bytes.Buffer
			dir := filepath.Join(t.TempDir(), "credentials")
			code := runJSON(t.Context(), []string{"auth", "login", "--token-stdin", "--api-url", server.URL, "--store", "wear-your-art", "--admin-url", tc.adminURL}, strings.NewReader("synthetic-token"), &out, &errs, dir)
			if code != tc.exit {
				t.Fatalf("exit %d, expected %d: %s %s", code, tc.exit, out.String(), errs.String())
			}
			if tc.exit == 0 {
				var result map[string]any
				if err := json.Unmarshal(out.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if result["admin_url"] != "https://wear-your-art-admin.mark8ly.com" || result["store"].(map[string]any)["slug"] != "wear-your-art" {
					t.Fatalf("incorrect admin context: %v", result)
				}
			} else if _, err := os.Stat(filepath.Join(dir, "session.json")); !os.IsNotExist(err) {
				t.Fatal("rejected store/admin mapping persisted credentials")
			}
		})
	}
}

func TestSimpleLoginDerivesStoreFromAdminURL(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/cli/context":
			if err := json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"user_id": "user-a", "tenant_id": "tenant-a", "auth_method": "cli_session"}}); err != nil {
				t.Error(err)
			}
		case "/api/cli/stores":
			if err := json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "store-a", "name": "Wear Your Art", "slug": "wear-your-art", "status": "active"}}}); err != nil {
				t.Error(err)
			}
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	dir := filepath.Join(t.TempDir(), "credentials")
	call := func(args ...string) map[string]any {
		t.Helper()
		var out, errs bytes.Buffer
		code := runJSON(t.Context(), args, strings.NewReader("synthetic-token"), &out, &errs, dir)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, errs.String())
		}
		var result map[string]any
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	result := call("login", "https://wear-your-art-admin.mark8ly.com/", "--token-stdin", "--api-url", server.URL)
	if result["store"].(map[string]any)["slug"] != "wear-your-art" || result["admin_url"] != "https://wear-your-art-admin.mark8ly.com" {
		t.Fatalf("incorrect inferred context %v", result)
	}
	if result := call("status"); result["tenant_id"] != "tenant-a" {
		t.Fatalf("incorrect status %v", result)
	}
	if result := call("stores"); len(result["stores"].([]any)) != 1 {
		t.Fatal("incorrect store list")
	}
	call("use", "wear-your-art")
	call("logout")
}

func TestAdminURLSelectsOnlyKnownEnvironmentDefaults(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ url, slug, api string }{
		{"wear-your-art-admin.mark8ly.com/", "wear-your-art", "https://admin.mark8ly.com"},
		{"https://wear-your-art-admin.dev.mark8ly.com", "wear-your-art", "https://admin.dev.mark8ly.com"},
		{"https://wear-your-art-admin.mark8ly.dev", "wear-your-art", "https://admin.mark8ly.dev"},
		{"https://wear-your-art-admin-uat.mark8ly.com", "wear-your-art", ""},
		{"https://admin.merchant.example", "", ""},
	} {
		got, err := targetFromAdminURL(tc.url)
		if err != nil || got.slug != tc.slug || got.api != tc.api {
			t.Fatalf("target for %s: %+v, %v", tc.url, got, err)
		}
	}
	for _, raw := range []string{"https://attacker.example", "https://wear-your-art-admin.mark8ly.com.evil.example", "https://admin.mark8ly.com", "https://wear-your-art-admin.mark8ly.com/dashboard", "http://wear-your-art-admin.mark8ly.com", "https://user:password@wear-your-art-admin.mark8ly.com", "https://a.b-admin.mark8ly.com", "https://wear-your-art-admin.mark8ly.com:443"} {
		if _, err := targetFromAdminURL(raw); err == nil {
			t.Errorf("accepted invalid admin URL %s", raw)
		}
	}
}

func TestDiscoveryWithoutTerminalRequiresExplicitTokenInput(t *testing.T) {
	t.Parallel()
	var out, errs bytes.Buffer
	code := runJSON(t.Context(), []string{"auth", "discover"}, strings.NewReader(""), &out, &errs, filepath.Join(t.TempDir(), "credentials"))
	if code != 2 || !strings.Contains(errs.String(), `"code":"token_required"`) {
		t.Fatalf("unexpected noninteractive login: %d %s", code, errs.String())
	}
}

func TestDevelopmentLoginPreservesTheAuthorizedStoreAdminURL(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/cli/context":
			_, _ = w.Write([]byte(`{"data":{"user_id":"user-a","tenant_id":"tenant-a","auth_method":"cli_session"}}`))
		case "/api/cli/stores":
			_, _ = w.Write([]byte(`{"data":[{"id":"store-a","slug":"wear-your-art","name":"Wear Your Art"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	var out, errs bytes.Buffer
	code := runJSON(t.Context(), []string{"login", "https://wear-your-art-admin.dev.mark8ly.com", "--token-stdin", "--api-url", server.URL}, strings.NewReader("synthetic-grant"), &out, &errs, filepath.Join(t.TempDir(), "credentials"))
	if code != 0 {
		t.Fatalf("development login failed: %d %s", code, errs.String())
	}
	if !strings.Contains(out.String(), `"admin_url":"https://wear-your-art-admin.dev.mark8ly.com"`) {
		t.Fatalf("incorrect admin URL: %s", out.String())
	}
}

func runJSON(ctx context.Context, args []string, in io.Reader, out, errs io.Writer, dir string) int {
	return Run(ctx, append([]string{"--json"}, args...), in, out, errs, dir)
}

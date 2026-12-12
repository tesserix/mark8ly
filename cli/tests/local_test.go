package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLocalBinaryJourney(t *testing.T) {
	binary := cliBinary(t)
	dir := filepath.Join(t.TempDir(), "credentials")
	const token = "local-fixture-credential"
	invoke := func(wantExit int, input string, args ...string) map[string]any {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, append([]string{"--json"}, args...)...)
		cmd.Env = append(os.Environ(), "MARK8LY_CONFIG_DIR="+dir)
		cmd.Stdin = strings.NewReader(input)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		runErr := cmd.Run()
		code := 0
		if runErr != nil {
			var exit *exec.ExitError
			if !errors.As(runErr, &exit) {
				t.Fatalf("run CLI %s: %v", strings.Join(args, " "), runErr)
			}
			code = exit.ExitCode()
		}
		if bytes.Contains(stdout.Bytes(), []byte(token)) || bytes.Contains(stderr.Bytes(), []byte(token)) {
			t.Fatal("CLI exposed a credential in output")
		}
		if code != wantExit {
			t.Fatalf("%s: exit %d, expected %d; stdout=%s stderr=%s", strings.Join(args, " "), code, wantExit, &stdout, &stderr)
		}
		output := stdout.Bytes()
		if wantExit == 0 {
			if stderr.Len() != 0 {
				t.Fatalf("success wrote stderr: %s", &stderr)
			}
		} else {
			if stdout.Len() != 0 {
				t.Fatalf("failure wrote stdout: %s", &stdout)
			}
			output = stderr.Bytes()
		}
		var result map[string]any
		if err := json.Unmarshal(output, &result); err != nil {
			t.Fatalf("%s: output is not JSON: %v", args[0], err)
		}
		return result
	}
	requireError := func(result map[string]any, code string) {
		t.Helper()
		failure, ok := result["error"].(map[string]any)
		if !ok || failure["code"] != code {
			t.Fatalf("expected error %s, got %v", code, result)
		}
	}

	var mu sync.Mutex
	state := struct {
		tenant                    string
		contextStatus, readStatus int
		hideSecond                bool
		reads                     int
	}{tenant: "tenant-local", contextStatus: 200, readStatus: 200}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(status int, body any) {
			w.WriteHeader(status)
			if err := json.NewEncoder(w).Encode(body); err != nil {
				t.Errorf("write fixture response: %v", err)
			}
		}
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer "+token {
			send(401, map[string]any{"error": "unauthorized"})
			return
		}
		for _, header := range []string{"X-User-Id", "X-Tenant-Id", "X-Internal-Auth"} {
			if r.Header.Get(header) != "" {
				t.Errorf("CLI sent trusted identity header %s", header)
			}
		}
		switch r.URL.Path {
		case "/api/cli/context":
			send(state.contextStatus, map[string]any{"data": map[string]any{"user_id": "local-user", "tenant_id": state.tenant, "auth_method": "cli_session"}})
		case "/api/cli/stores":
			stores := []map[string]string{{"id": "store-first", "name": "Local First", "slug": "local-first", "status": "active"}}
			if !state.hideSecond {
				stores = append(stores, map[string]string{"id": "store-second", "name": "Local Second", "slug": "local-second", "status": "active"})
			}
			send(200, map[string]any{"data": stores})
		case "/api/cli/resolve-domain":
			if r.URL.Query().Get("domain") != "merchant.example" {
				send(404, map[string]string{"error": "not_found"})
				return
			}
			send(200, map[string]string{"store_id": "store-first", "slug": "local-first"})
		case "/api/cli/stores/store-second/products":
			state.reads++
			if r.URL.Query().Get("limit") != "2" {
				t.Error("query parameters were not preserved")
			}
			if state.readStatus != 200 {
				send(state.readStatus, map[string]string{"error": "provider_error", "credential": token})
				return
			}
			send(200, map[string]any{"data": []map[string]string{{"id": "product-local", "name": "Local Product"}}})
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
			send(404, map[string]string{"error": "not_found"})
		}
	}))
	defer server.Close()

	if result := invoke(0, "", "help"); result["name"] != "mark8ly" {
		t.Fatalf("unexpected help %v", result)
	}
	requireError(invoke(3, "", "auth", "status"), "not_logged_in")
	discovered := invoke(0, token, "auth", "discover", "--token-stdin", "--api-url", server.URL)
	if discovered["tenant_id"] != "tenant-local" || len(discovered["stores"].([]any)) != 2 {
		t.Fatalf("incorrect discovery: %v", discovered)
	}
	if _, err := os.Stat(filepath.Join(dir, "session.json")); !os.IsNotExist(err) {
		t.Fatal("discovery persisted credentials")
	}
	requireError(invoke(5, token, "auth", "login", "--token-stdin", "--api-url", server.URL, "--store", "foreign-store"), "store_not_found")
	loggedIn := invoke(0, token, "login", "https://admin.merchant.example", "--token-stdin", "--api-url", server.URL)
	if loggedIn["tenant_id"] != "tenant-local" || loggedIn["admin_url"] != "https://admin.merchant.example" {
		t.Fatalf("wrong login context: %v", loggedIn)
	}
	for path, mode := range map[string]os.FileMode{dir: 0700, filepath.Join(dir, "session.json"): 0600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != mode {
			t.Fatalf("credential permissions: %o, expected %o", info.Mode().Perm(), mode)
		}
	}
	stored, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(stored, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["token"] != token || saved["api_url"] != server.URL {
		t.Fatal("login did not persist the expected local credential")
	}
	if result := invoke(0, "", "status"); result["store"].(map[string]any)["id"] != "store-first" {
		t.Fatalf("wrong active store %v", result)
	}
	if result := invoke(0, "", "stores"); len(result["stores"].([]any)) != 2 {
		t.Fatal("store list incomplete")
	}
	invoke(0, "", "use", "local-second")
	result := invoke(0, "", "get", "products?limit=2")
	if result["store_id"] != "store-second" || result["response"].(map[string]any)["data"].([]any)[0].(map[string]any)["id"] != "product-local" {
		t.Fatalf("incorrect scoped read: %v", result)
	}
	requireError(invoke(2, "", "get", "../products"), "invalid_path")
	requireError(invoke(2, "", "get", "products?tenant_id=foreign"), "invalid_path")
	for _, tc := range []struct {
		status, exit int
		code         string
	}{{401, 3, "unauthorized"}, {402, 8, "subscription_inactive"}, {403, 4, "forbidden"}, {404, 5, "not_found"}, {409, 7, "conflict"}, {429, 9, "rate_limited"}, {500, 1, "api_error"}} {
		mu.Lock()
		state.readStatus = tc.status
		mu.Unlock()
		requireError(invoke(tc.exit, "", "get", "products?limit=2"), tc.code)
	}
	mu.Lock()
	state.tenant = "foreign-tenant"
	reads := state.reads
	mu.Unlock()
	requireError(invoke(4, "", "get", "products?limit=2"), "context_changed")
	mu.Lock()
	if state.reads != reads {
		t.Error("read reached foreign tenant")
	}
	state.tenant = "tenant-local"
	state.contextStatus = 404
	mu.Unlock()
	requireError(invoke(5, "", "auth", "status"), "not_found")
	mu.Lock()
	state.contextStatus = 401
	mu.Unlock()
	requireError(invoke(3, "", "auth", "status"), "unauthorized")
	mu.Lock()
	state.contextStatus = 200
	state.hideSecond = true
	mu.Unlock()
	requireError(invoke(5, "", "auth", "status"), "store_unavailable")
	if result := invoke(0, "", "stores"); len(result["stores"].([]any)) != 1 {
		t.Fatal("unavailable store still listed")
	}
	invoke(0, "", "use", "local-first")
	server.Close()
	requireError(invoke(6, "", "auth", "status"), "network_error")
	if result := invoke(0, "", "logout"); result["logged_out"] != true || result["remote_revoked"] != false {
		t.Fatalf("incorrect logout result: %v", result)
	}
	if _, err := os.Stat(filepath.Join(dir, "session.json")); !os.IsNotExist(err) {
		t.Fatal("logout retained credentials")
	}
	invoke(0, "", "logout")
	requireError(invoke(3, "", "auth", "status"), "not_logged_in")
	t.Log("compiled-binary journey passed: discovery, login, custom domain, storage, store switching, scoped reads, API errors, tenant/membership/expiry/store rejection, network failure and logout")
}

func cliBinary(t *testing.T) string {
	t.Helper()
	binary := os.Getenv("MARK8LY_CLI_BINARY")
	if binary == "" {
		binary = filepath.Join(t.TempDir(), "mark8ly")
		build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "../cmd/mark8ly")
		build.Env = append(os.Environ(), "GOWORK=off")
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build CLI: %v\n%s", err, output)
		}
	}
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}

	return binary
}

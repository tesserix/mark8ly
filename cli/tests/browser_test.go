package tests

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalBrowserLoginReceivesWebCryptoTokenAutomatically(t *testing.T) {
	binary := cliBinary(t)
	const token = "synthetic-browser-token"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("CLI did not use browser-delivered token")
			w.WriteHeader(401)
			return
		}
		var body any
		switch r.URL.Path {
		case "/api/cli/context":
			body = map[string]any{"data": map[string]string{"user_id": "user-a", "tenant_id": "tenant-a", "auth_method": "cli_session"}}
		case "/api/cli/stores":
			body = map[string]any{"data": []map[string]string{{"id": "store-a", "name": "Wear Your Art", "slug": "wear-your-art", "status": "active"}}}
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		if err := json.NewEncoder(w).Encode(body); err != nil {
			t.Error(err)
		}
	}))
	defer api.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "credentials")
	cmd := exec.CommandContext(ctx, binary, "--json", "login", "https://wear-your-art-admin.mark8ly.com", "--api-url", api.URL, "--login-origin", api.URL, "--no-browser")
	cmd.Env = append(os.Environ(), "MARK8LY_CONFIG_DIR="+dir)
	var output bytes.Buffer
	cmd.Stdout = &output
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			if err := cmd.Process.Kill(); err != nil {
				t.Log("CLI process already exited")
			}
			if err := cmd.Wait(); err != nil {
				t.Log("closed incomplete CLI process")
			}
		}
	})
	scanner := bufio.NewScanner(stderr)
	var launch string
	var progress strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		progress.WriteString(line)
		if strings.HasPrefix(line, api.URL+"/cli/login?") {
			launch = line
			break
		}
	}
	if launch == "" {
		t.Fatalf("CLI did not expose browser sign-in URL: %s", progress.String())
	}
	parsed, err := url.Parse(launch)
	if err != nil {
		t.Fatal(err)
	}
	request := map[string]string{"callback": "http://127.0.0.1:" + parsed.Query().Get("callback") + "/callback", "state": parsed.Query().Get("state"), "key": parsed.Query().Get("key"), "admin": parsed.Query().Get("admin"), "loginOrigin": api.URL}
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	cryptoModule, err := filepath.Abs("../../apps/admin/lib/auth/cli-browser-crypto.ts")
	if err != nil {
		t.Fatal(err)
	}
	const script = `import {readFileSync} from 'node:fs';import {pathToFileURL} from 'node:url';const {sealCLIToken}=await import(pathToFileURL(process.argv[1]).href);const request=JSON.parse(readFileSync(0,'utf8'));const payload=await sealCLIToken(request,'synthetic-browser-token');const response=await fetch(request.callback,{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded',Origin:request.loginOrigin},body:new URLSearchParams({state:request.state,payload:JSON.stringify(payload)})});if(!response.ok)throw new Error('callback rejected: '+response.status);`
	browser := exec.CommandContext(ctx, "node", "--input-type=module", "-e", script, cryptoModule)
	browser.Stdin = bytes.NewReader(data)
	if log, err := browser.CombinedOutput(); err != nil {
		t.Fatalf("browser WebCrypto handoff: %v %s", err, log)
	}
	rest, err := io.ReadAll(stderr)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("browser login: %v %s", err, rest)
	}
	if strings.Contains(output.String()+progress.String()+string(rest), token) {
		t.Fatal("browser token appeared in CLI output")
	}
	var result map[string]any
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["tenant_id"] != "tenant-a" || result["store"].(map[string]any)["slug"] != "wear-your-art" {
		t.Fatalf("incorrect authorized context: %v", result)
	}
	if _, err := os.Stat(filepath.Join(dir, "session.json")); err != nil {
		t.Fatal("browser login did not persist its validated session")
	}
	t.Log("compiled CLI received the token automatically using the actual TypeScript WebCrypto handoff; no token stdin or terminal prompt")
}

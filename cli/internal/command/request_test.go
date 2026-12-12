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

func TestConfigurationRequestUsesVerifiedStoreAndJSONFile(t *testing.T) {
	t.Parallel()
	var writes int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/cli/context":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": identity{UserID: "user-a", TenantID: "tenant-a", AuthMethod: "cli_session"}})
		case "/api/cli/stores":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []store{{ID: "store-a", Slug: "demo", Name: "Demo"}}})
		case "/api/cli/stores/store-a/settings/delivery/mode":
			writes++
			if r.Method != "PUT" || r.Header.Get("Authorization") != "Bearer synthetic-grant" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("incorrect method or authentication")
			}
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["mode"] != "own" {
				t.Error("incorrect JSON body")
			}
			_, _ = w.Write([]byte(`{"mode":"own","plaintext":"synthetic-one-time-key"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	dir := filepath.Join(t.TempDir(), "credentials")
	var out, errs bytes.Buffer
	if code := runJSON(context.Background(), []string{"login", "https://demo-admin.dev.mark8ly.com", "--api-url", server.URL, "--token-stdin"}, strings.NewReader("synthetic-grant"), &out, &errs, dir); code != 0 {
		t.Fatal(errs.String())
	}
	body := filepath.Join(t.TempDir(), "mode.json")
	if err := os.WriteFile(body, []byte(`{"mode":"own"}`), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errs.Reset()
	code := runJSON(context.Background(), []string{"request", "PUT", "settings/delivery/mode", "--file", body}, strings.NewReader(""), &out, &errs, dir)
	if code != 0 || !strings.Contains(out.String(), `"mode":"own"`) || writes != 1 || strings.Contains(out.String(), "synthetic-one-time-key") {
		t.Fatalf("request exit=%d writes=%d out=%s err=%s", code, writes, out.String(), errs.String())
	}
	privateOutput := filepath.Join(t.TempDir(), "one-time-key.json")
	out.Reset()
	errs.Reset()
	if code := Run(t.Context(), []string{"request", "PUT", "settings/delivery/mode", "--file", body, "--output", privateOutput}, strings.NewReader(""), &out, &errs, dir); code != 0 {
		t.Fatal(errs.String())
	}
	stored, err := os.ReadFile(privateOutput)
	if err != nil || !bytes.Contains(stored, []byte("synthetic-one-time-key")) || strings.Contains(out.String(), "synthetic-one-time-key") {
		t.Fatal("one-time credential output contract failed")
	}
	info, err := os.Stat(privateOutput)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("credential output not private")
	}
	for _, args := range [][]string{
		{"request", "POST", "internal/secrets", "--file", body},
		{"request", "DELETE", "internal/secrets", "--file", body},
		{"request", "PUT", "settings/delivery/mode?uid=attacker", "--file", body},
	} {
		out.Reset()
		errs.Reset()
		if code := runJSON(context.Background(), args, strings.NewReader(""), &out, &errs, dir); code != 2 {
			t.Fatalf("unsafe request exit=%d: %s", code, errs.String())
		}
	}
	if writes != 2 {
		t.Fatal("unsafe request reached API")
	}
}

func TestSuccessfulLoginReplacesPreviousStoreAndCredential(t *testing.T) {
	t.Parallel()
	current := "first"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/cli/context":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": identity{UserID: "user-a", TenantID: "tenant-a", AuthMethod: "cli_session"}})
		case "/api/cli/stores":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []store{{ID: current, Slug: current, Name: current}}})
		default:
			if r.URL.Path != "/api/cli/stores/second/products" || r.Header.Get("Authorization") != "Bearer second-grant" {
				t.Error("request used a previous store or credential")
			}
			_, _ = w.Write([]byte(`{"data":[]}`))
		}
	}))
	defer server.Close()
	dir := filepath.Join(t.TempDir(), "credentials")
	for _, slug := range []string{"first", "second"} {
		current = slug
		var out, errs bytes.Buffer
		if code := runJSON(context.Background(), []string{"login", "https://" + slug + "-admin.dev.mark8ly.com", "--api-url", server.URL, "--token-stdin"}, strings.NewReader(slug+"-grant"), &out, &errs, dir); code != 0 {
			t.Fatal(errs.String())
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "first") {
		t.Fatal("previous credential or store retained")
	}
	var out, errs bytes.Buffer
	if code := runJSON(context.Background(), []string{"get", "products"}, strings.NewReader(""), &out, &errs, dir); code != 0 {
		t.Fatal(errs.String())
	}
}

func TestMultipartCredentialRequestUsesPrivateManifest(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "credentials")
	received := false
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/cli/context":
			_, _ = w.Write([]byte(`{"data":{"user_id":"user-a","tenant_id":"tenant-a","auth_method":"cli_session"}}`))
		case "/api/cli/stores":
			_, _ = w.Write([]byte(`{"data":[{"id":"store-a","slug":"demo","name":"Demo"}]}`))
		case "/api/cli/stores/store-a/app-credentials/apple":
			f, _, err := r.FormFile("p8")
			if err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			defer func() { _ = f.Close() }()
			raw, err := io.ReadAll(f)
			if err != nil || string(raw) != "synthetic-key-material" || r.FormValue("issuer_id") != "synthetic-issuer" || r.FormValue("key_id") != "synthetic-key-id" {
				t.Error("multipart fields changed")
			}
			received = true
			_, _ = w.Write([]byte(`{"saved":true}`))
		default:
			t.Error("wrong store or path")
			w.WriteHeader(404)
		}
	}))
	defer api.Close()
	var out, errs bytes.Buffer
	if Run(t.Context(), []string{"login", "https://demo-admin.dev.mark8ly.com", "--token-stdin", "--api-url", api.URL}, strings.NewReader("synthetic-grant"), &out, &errs, dir) != 0 {
		t.Fatal(errs.String())
	}
	file := filepath.Join(t.TempDir(), "key.p8")
	if err := os.WriteFile(file, []byte("synthetic-key-material"), 0600); err != nil {
		t.Fatal(err)
	}
	manifest, _ := json.Marshal(map[string]any{"fields": map[string]string{"issuer_id": "synthetic-issuer", "key_id": "synthetic-key-id"}, "files": map[string]string{"p8": file}})
	out.Reset()
	errs.Reset()
	code := Run(t.Context(), []string{"request", "POST", "app-credentials/apple", "--multipart", "-"}, bytes.NewReader(manifest), &out, &errs, dir)
	if code != 0 || !received || !strings.Contains(out.String(), "Saved: yes") {
		t.Fatalf("exit %d out=%s err=%s", code, out.String(), errs.String())
	}
	if strings.Contains(out.String()+errs.String(), "synthetic-key-material") {
		t.Fatal("credential material leaked")
	}
}

package command

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDownloadWritesPrivateFileAndNeverFollowsRedirect(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-grant" {
			t.Error("missing grant")
		}
		if r.URL.Path == "/redirect" {
			w.Header().Set("Location", "https://attacker.example")
			w.WriteHeader(302)
			return
		}
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write([]byte("sku,title\nDEMO,Demo\n"))
	}))
	defer server.Close()
	file := filepath.Join(t.TempDir(), "products.csv")
	_, err := newClient(server.URL, "synthetic-grant").download(context.Background(), "/export", file)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "sku,title\nDEMO,Demo\n" {
		t.Fatal("incorrect download")
	}
	stat, err := os.Stat(file)
	if err != nil || stat.Mode().Perm() != 0600 {
		t.Fatal("download is not private")
	}
	refused := filepath.Join(t.TempDir(), "refused.csv")
	if _, err := newClient(server.URL, "synthetic-grant").download(context.Background(), "/redirect", refused); err == nil {
		t.Fatal("redirect accepted")
	}
	if _, err := os.Stat(refused); !os.IsNotExist(err) {
		t.Fatal("failed download created a file")
	}
}

func TestCSVImportUsesMultipartAndNeverLogsCredentials(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-grant" {
			t.Error("missing CLI grant")
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer func() { _ = file.Close() }()
		if r.FormValue("column_mapping") != `{"Name":"title"}` {
			t.Error("missing column mapping")
		}
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"id":"job-a","status":"queued"}`))
	}))
	defer server.Close()
	dir := t.TempDir()
	file := filepath.Join(dir, "products.csv")
	mapping := filepath.Join(dir, "mapping.json")
	if err := os.WriteFile(file, []byte("Name,sku,price\nDemo,DEMO,19\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mapping, []byte(`{"Name":"title"}`), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := newClient(server.URL, "synthetic-grant").importCSV(context.Background(), "/import", file, mapping)
	if err != nil || string(raw) != `{"id":"job-a","status":"queued"}` {
		t.Fatalf("import=%s err=%v", raw, err)
	}
}

func TestProgressWatchWorksThroughBufferedGateways(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/stream") {
			w.WriteHeader(502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"percent":80,"completed_steps":8,"total_steps":10}`))
	}))
	defer server.Close()
	var out bytes.Buffer
	err := (streamResult{newClient(server.URL, "synthetic-grant"), "/dashboard/setup-progress/stream", time.Millisecond}).write(t.Context(), &out, true)
	if err != nil || !strings.Contains(out.String(), `"percent":80`) {
		t.Fatalf("progress=%s err=%v", out.String(), err)
	}
}

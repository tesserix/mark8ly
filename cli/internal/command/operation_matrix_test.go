package command

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This exercises the public command boundary, not backend business validation.
func TestEveryRegisteredOperationUsesTheActiveStoreTransport(t *testing.T) {
	var schemas map[string]struct {
		Fields []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(inputSchemaJSON, &schemas); err != nil {
		t.Fatal(err)
	}
	for _, op := range operations() {
		t.Run(op.Method+" "+op.Path, func(t *testing.T) {
			path := strings.Split(op.Path, "/")
			for i, p := range path {
				if strings.HasPrefix(p, ":") {
					path[i] = "fixture-" + strings.TrimPrefix(p, ":")
				}
			}
			relative := strings.Join(path, "/")
			query := url.Values{}
			for _, f := range schemas[op.Query].Fields {
				query.Add(f.Name, "fixture value + &")
			}
			if len(query) > 0 {
				relative += "?" + query.Encode()
			}
			body := map[string]any{}
			for _, f := range schemas[op.Input].Fields {
				body[f.Name] = "fixture-" + f.Name
			}
			if op.Path == "products/:id/copy" {
				body["target_store_id"] = "store-b"
			}
			payload, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Header.Get("Authorization") != "Bearer synthetic-matrix" {
					t.Error("wrong credential")
				}
				switch r.URL.Path {
				case "/api/cli/context":
					_, _ = io.WriteString(w, `{"data":{"user_id":"user-a","tenant_id":"tenant-a","auth_method":"cli_session"}}`)
				case "/api/cli/stores":
					_, _ = io.WriteString(w, `{"data":[{"id":"store-a","slug":"demo","name":"Demo"}]}`)
				default:
					calls++
					expected := "/api/cli/stores/store-a/" + strings.Join(path, "/")
					if op.Transport == "stream" {
						expected = "/api/cli/stores/store-a/dashboard/setup-progress"
					}
					if r.URL.Path != expected || r.Method != op.Method {
						t.Errorf("got %s %s, want %s %s", r.Method, r.URL.Path, op.Method, expected)
					}
					if r.URL.RawQuery != query.Encode() {
						t.Errorf("query changed: %s", r.URL.RawQuery)
					}
					if op.Transport == "multipart" {
						fileField := "file"
						if op.Path != "csv-imports" {
							for _, field := range schemas[op.Input].Fields {
								if field.Type == "file" {
									fileField = field.Name
								} else if r.FormValue(field.Name) != "fixture-"+field.Name {
									t.Errorf("multipart text field changed: %s", field.Name)
								}
							}
						}
						f, _, e := r.FormFile(fileField)
						if e != nil {
							t.Error(e)
						} else {
							defer func() {
								if err := f.Close(); err != nil {
									t.Error(err)
								}
							}()
							b, _ := io.ReadAll(f)
							if string(b) != "title,sku\nDemo,DEMO\n" {
								t.Error("CSV changed")
							}
						}
					} else if op.Method != "GET" {
						b, _ := io.ReadAll(r.Body)
						if string(b) != string(payload) {
							t.Errorf("body changed: %s", b)
						}
					}
					if op.Transport == "download" {
						w.Header().Set("Content-Type", "text/csv")
						_, _ = io.WriteString(w, "id,title\nfixture,Demo\n")
						return
					}
					_, _ = io.WriteString(w, `{"id":"fixture","percent":90,"completed_steps":9,"total_steps":10}`)
				}
			}))
			defer server.Close()
			dir := filepath.Join(t.TempDir(), "credentials")
			var out, errs bytes.Buffer
			if code := Run(t.Context(), []string{"login", "https://demo-admin.dev.mark8ly.com", "--api-url", server.URL, "--token-stdin"}, strings.NewReader("synthetic-matrix"), &out, &errs, dir); code != 0 {
				t.Fatal(errs.String())
			}
			args := []string{"request", op.Method, relative}
			want := 0
			switch op.Transport {
			case "download":
				args = []string{"download", relative, "--output", filepath.Join(t.TempDir(), "result.csv")}
			case "multipart":
				file := filepath.Join(t.TempDir(), "products.csv")
				if err := os.WriteFile(file, []byte("title,sku\nDemo,DEMO\n"), 0600); err != nil {
					t.Fatal(err)
				}
				if op.Path == "csv-imports" {
					args = []string{"import-products", file}
				} else {
					fields, files := map[string]string{}, map[string]string{}
					for _, field := range schemas[op.Input].Fields {
						if field.Type == "file" {
							files[field.Name] = file
						} else {
							fields[field.Name] = "fixture-" + field.Name
						}
					}
					payload, err = json.Marshal(map[string]any{"fields": fields, "files": files})
					if err != nil {
						t.Fatal(err)
					}
					args = []string{"request", "POST", relative, "--multipart", "-"}
				}
			case "stream":
				args = []string{"stream", relative, "--duration", "1ns"}
			case "websocket":
				want = 2
			}
			if op.Method != "GET" && op.Transport != "multipart" {
				args = append(args, "--file", "-")
			}
			if strings.HasSuffix(op.Path, "/upload-url") {
				want = 2
			}
			out.Reset()
			errs.Reset()
			code := Run(t.Context(), args, bytes.NewReader(payload), &out, &errs, dir)
			if code != want {
				t.Fatalf("exit=%d want=%d out=%s err=%s", code, want, out.String(), errs.String())
			}
			if want == 0 && calls != 1 {
				t.Fatalf("operation dispatched %d times", calls)
			}
			if want != 0 && calls != 0 {
				t.Fatal("unsupported raw transport reached API")
			}
			if want == 0 && !strings.Contains(out.String(), "fixture") && op.Transport != "multipart" && op.Transport != "download" && op.Transport != "stream" {
				t.Fatalf("response missing: %s", out.String())
			}
		})
	}
}

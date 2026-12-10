package command

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBrowserSupportRejectsMissingDeploymentsBeforeLogin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name           string
		page, api      int
		protocol, code string
	}{
		{"ready", 200, 401, "1", ""},
		{"old admin", 404, 404, "", "browser_login_unavailable"},
		{"missing API", 200, 404, "1", "cli_api_unavailable"},
		{"incompatible page", 200, 401, "2", "browser_login_unavailable"},
		{"redirect refused", 307, 401, "", "browser_login_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" {
					t.Error("support probe sent credentials or login state")
				}
				switch r.URL.Path {
				case "/cli/login":
					w.Header().Set("X-Mark8ly-CLI-Protocol", tc.protocol)
					if tc.page == 307 {
						w.Header().Set("Location", "https://attacker.example")
					}
					w.WriteHeader(tc.page)
				case "/api/cli/context":
					w.WriteHeader(tc.api)
				default:
					t.Errorf("unexpected probe %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			err := checkBrowserSupport(t.Context(), server.URL, server.URL)
			if tc.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var detail *failure
			if !errors.As(err, &detail) || detail.Code != tc.code || detail.exit != 5 {
				t.Fatalf("support error: %v", err)
			}
		})
	}
}

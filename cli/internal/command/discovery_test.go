package command

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestDiscoveryNeedsNoLoginAndExplainsWriteParameters(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"version"}, {"--version"}, {"request", "--help"}, {"upload", "--help"}, {"schema", "settings/delivery/options"}} {
		var out, errs bytes.Buffer
		code := runJSON(context.Background(), args, strings.NewReader(""), &out, &errs, t.TempDir())
		if code != 0 || !json.Valid(out.Bytes()) {
			t.Fatalf("%v: exit=%d out=%s err=%s", args, code, out.String(), errs.String())
		}
		if args[0] == "schema" && (!strings.Contains(out.String(), "free_shipping_min") || !strings.Contains(out.String(), "PUT")) {
			t.Fatal("missing operation parameters")
		}
		if args[0] == "version" && !strings.Contains(out.String(), "protocol") {
			t.Fatal("missing version protocol")
		}
	}
}

func TestSchemaIncludesDirectHandlerQueryParameters(t *testing.T) {
	t.Parallel()
	var out, errs bytes.Buffer
	code := runJSON(t.Context(), []string{"schema", "subscription/change-plan/preflight"}, strings.NewReader(""), &out, &errs, t.TempDir())
	if code != 0 {
		t.Fatalf("exit=%d err=%s", code, errs.String())
	}
	for _, name := range []string{"target_plan", "target_period", "requested_currency"} {
		if !strings.Contains(out.String(), `"name":"`+name+`"`) {
			t.Fatalf("missing %s in schema: %s", name, out.String())
		}
	}
}

func TestSourceBuildReportsDevelopmentVersionWithProtocolOne(t *testing.T) {
	t.Parallel()
	var out, errs bytes.Buffer
	code := runJSON(t.Context(), []string{"version"}, strings.NewReader(""), &out, &errs, t.TempDir())
	var got struct {
		Version  string `json:"version"`
		Protocol int    `json:"protocol"`
	}
	if code != 0 || json.Unmarshal(out.Bytes(), &got) != nil {
		t.Fatalf("exit=%d err=%s", code, errs.String())
	}
	if got.Version != "1.0.0-dev" || got.Protocol != 1 {
		t.Fatalf("version=%q protocol=%d", got.Version, got.Protocol)
	}
}

func TestSchemaIncludesQueryParametersParsedBySharedHelpers(t *testing.T) {
	for _, tc := range []struct {
		path   string
		fields []string
	}{
		{"audit-logs", []string{"date_from", "date_to", "user", "action", "resource_type", "severity", "search", "page", "page_size"}},
		{"dashboard/metrics/sales", []string{"range"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			var out, errs bytes.Buffer
			if code := runJSON(t.Context(), []string{"schema", tc.path}, strings.NewReader(""), &out, &errs, t.TempDir()); code != 0 {
				t.Fatal(errs.String())
			}
			for _, field := range tc.fields {
				if !strings.Contains(out.String(), `"name":"`+field+`"`) {
					t.Errorf("missing helper parameter %s", field)
				}
			}
		})
	}
}

func TestSchemaIncludesStoreRoutesMountedByRegistrationHelpers(t *testing.T) {
	for _, resource := range []string{"tax/submit", "tax/attestation", "api-keys", "api-keys/fixture/rotate", "app-credentials/apple", "app-credentials/google", "subscription/add-on/white-label-app"} {
		t.Run(resource, func(t *testing.T) {
			var out, errs bytes.Buffer
			if code := runJSON(t.Context(), []string{"schema", resource}, strings.NewReader(""), &out, &errs, t.TempDir()); code != 0 {
				t.Fatalf("mounted store API missing: %s", errs.String())
			}
		})
	}
}

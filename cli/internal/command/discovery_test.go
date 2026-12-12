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
		code := Run(context.Background(), args, strings.NewReader(""), &out, &errs, t.TempDir())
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
	code := Run(t.Context(), []string{"schema", "subscription/change-plan/preflight"}, strings.NewReader(""), &out, &errs, t.TempDir())
	if code != 0 {
		t.Fatalf("exit=%d err=%s", code, errs.String())
	}
	for _, name := range []string{"target_plan", "target_period", "requested_currency"} {
		if !strings.Contains(out.String(), `"name":"`+name+`"`) {
			t.Fatalf("missing %s in schema: %s", name, out.String())
		}
	}
}

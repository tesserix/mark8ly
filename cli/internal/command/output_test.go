package command

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestTerminalDefaultsAreReadableAndJSONIsExplicit(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"help"}, "COMMANDS", 0},
		{[]string{"--version"}, "mark8ly/1.0.0-dev", 0},
		{[]string{"request", "--help"}, "USAGE", 0},
		{[]string{"schema", "subscription/change-plan/preflight"}, "target_plan", 0},
		{[]string{"helop"}, "Did you mean", 2},
	} {
		t.Run(strings.Join(tc.args, "/"), func(t *testing.T) {
			var out, errs bytes.Buffer
			code := Run(t.Context(), tc.args, strings.NewReader(""), &out, &errs, t.TempDir())
			output := out.String() + errs.String()
			if code != tc.code || !strings.Contains(output, tc.want) || json.Valid([]byte(output)) {
				t.Fatalf("exit=%d output=%s", code, output)
			}
		})
	}
	var out, errs bytes.Buffer
	if code := Run(t.Context(), []string{"version", "--json"}, strings.NewReader(""), &out, &errs, t.TempDir()); code != 0 || !json.Valid(out.Bytes()) {
		t.Fatalf("JSON mode exit=%d out=%s err=%s", code, out.String(), errs.String())
	}
}
func TestReadableListsPreserveIdentifiersAndEscapeTerminalControls(t *testing.T) {
	var out bytes.Buffer
	result := map[string]any{"response": map[string]any{"data": []any{map[string]any{"id": "product-123", "title": "Demo \x1b]52;bad\a mug", "status": "active"}}}}
	if err := writeOutput(&out, result, false, []string{"get", "products"}); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "ID") || !strings.Contains(text, "TITLE") || !strings.Contains(text, "product-123") || strings.ContainsAny(text, "\x1b\a") || strings.Contains(text, `{"`) {
		t.Fatal(text)
	}
}

func TestReadableSchemaReportsConfigurationPermissionForWrites(t *testing.T) {
	var out, errs bytes.Buffer
	if code := Run(t.Context(), []string{"schema", "products"}, strings.NewReader(""), &out, &errs, t.TempDir()); code != 0 {
		t.Fatal(errs.String())
	}
	for _, line := range strings.Split(out.String(), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 2 && fields[0] == "POST" && fields[1] == "products" {
			if fields[2] != "configure" {
				t.Fatalf("incorrect write permission: %s", line)
			}
			return
		}
	}
	t.Fatal("product creation operation missing")
}

func TestHelpListsPrivateOutputFlagAndRejectsIgnoredUploadFlags(t *testing.T) {
	var out, errs bytes.Buffer
	if code := Run(t.Context(), []string{"help", "request"}, strings.NewReader(""), &out, &errs, t.TempDir()); code != 0 {
		t.Fatal(errs.String())
	}
	if !strings.Contains(out.String(), "--output  ") || !strings.Contains(out.String(), "private response") {
		t.Fatalf("missing output flag description: %s", out.String())
	}
	out.Reset()
	errs.Reset()
	if code := Run(t.Context(), []string{"upload", "image.png", "--product", "fixture", "--output", "ignored.json"}, strings.NewReader(""), &out, &errs, filepath.Join(t.TempDir(), "credentials")); code != 2 {
		t.Fatalf("ignored upload flag was accepted: exit=%d %s", code, errs.String())
	}
}

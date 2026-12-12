package tests

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCompiledDiscoveryAndUsageWorkWithoutCredentials(t *testing.T) {
	binary := cliBinary(t)
	for _, tc := range []struct {
		args []string
		exit int
	}{
		{[]string{"help"}, 0}, {[]string{"--help"}, 0}, {[]string{"help", "request"}, 0}, {[]string{"request", "--help"}, 0},
		{[]string{"upload", "--help"}, 0}, {[]string{"login", "--help"}, 0}, {[]string{"schema", "products"}, 0},
		{[]string{"schema", "settings/delivery/options"}, 0}, {[]string{"version"}, 0}, {[]string{"--version"}, 0},
		{[]string{"version", "unexpected"}, 2}, {[]string{"schema", "unknown-resource"}, 2}, {[]string{"request", "PUT"}, 2},
	} {
		t.Run(tc.args[0]+"/"+filepath.Join(tc.args...), func(t *testing.T) {
			cmd := exec.CommandContext(context.Background(), binary, append([]string{"--json"}, tc.args...)...)
			cmd.Env = append(os.Environ(), "MARK8LY_CONFIG_DIR="+filepath.Join(t.TempDir(), "credentials"))
			out, err := cmd.CombinedOutput()
			code := 0
			if err != nil {
				if exit, ok := err.(*exec.ExitError); ok {
					code = exit.ExitCode()
				} else {
					t.Fatal(err)
				}
			}
			if code != tc.exit || !json.Valid(out) {
				t.Fatalf("exit=%d want=%d output=%s", code, tc.exit, out)
			}
		})
	}
}

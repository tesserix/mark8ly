package main

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/mark8ly/cli/internal/command"
)

func main() {
	dir := os.Getenv("MARK8LY_CONFIG_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			_, _ = os.Stderr.WriteString("{\"error\":{\"code\":\"credential_storage\",\"message\":\"cannot locate user configuration directory\"}}\n")
			os.Exit(1)
		}
		dir = filepath.Join(base, "mark8ly")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	code := command.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, dir)
	cancel()
	os.Exit(code)
}

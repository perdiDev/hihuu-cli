package main

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"syscall"

	"github.com/perdidev/hihuu-cli/internal/cli"
)

// Build metadata can be overridden at build time via:
//
//	go build -ldflags "-X main.version=0.1.0 -X main.commit=abc1234 -X main.buildDate=2026-12-29T00:00:00Z" ./cmd/hihuu
var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

func main() {
	os.Exit(run())
}

func hasJSONFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--json" || arg == "-json" {
			return true
		}
	}
	return false
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	args := os.Args[1:]
	jsonMode := hasJSONFlag(args)

	app, err := cli.NewApp(version)
	if err != nil {
		if jsonMode {
			_ = json.NewEncoder(os.Stderr).Encode(map[string]string{"error": err.Error()})
		} else {
			_, _ = os.Stderr.WriteString(cli.FormatError(err))
		}
		return 1
	}
	app.Commit = commit
	app.BuildDate = buildDate

	if err := app.Run(ctx, args); err != nil {
		if cli.IsAlreadyRendered(err) {
			return 1
		}
		if jsonMode {
			_ = json.NewEncoder(os.Stderr).Encode(map[string]string{"error": err.Error()})
			return 1
		}
		_, _ = os.Stderr.WriteString(cli.FormatError(err))
		return 1
	}
	return 0
}

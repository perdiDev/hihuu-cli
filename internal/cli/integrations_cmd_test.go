package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/config"
)

func TestIntegrationsCommands(t *testing.T) {
	enabled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/integrations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"integrations": []map[string]any{
					{"userId": "u1", "provider": "google_tasks", "enabled": enabled, "updatedAt": 100},
					{"userId": "u1", "provider": "google_calendar", "enabled": false, "updatedAt": 100},
				},
			})
		case "/v1/integrations/google_tasks":
			var body struct {
				Enabled bool `json:"enabled"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			enabled = body.Enabled
			_ = json.NewEncoder(w).Encode(map[string]any{
				"integration": map[string]any{
					"userId": "u1", "provider": "google_tasks", "enabled": enabled, "updatedAt": 101,
				},
			})
		case "/v1/integrations/google_tasks/sync":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"provider": "google_tasks", "synced": enabled, "reason": "integration_disabled", "pulled": 2, "deleted": 1, "syncedAt": 200,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfgStore := &config.Store{Dir: filepath.Join(t.TempDir(), "hihuu")}
	if err := cfgStore.SaveConfig(config.Config{APIURL: srv.URL}); err != nil {
		t.Fatalf("save config: %v", err)
	}
	if err := cfgStore.SaveCredentials(config.Credentials{SessionToken: "hhu_test"}); err != nil {
		t.Fatalf("save creds: %v", err)
	}

	var stdout, stderr bytes.Buffer
	app := &App{
		Version: "test",
		Stdout:  &stdout,
		Stderr:  &stderr,
		Store:   cfgStore,
		NewClient: func(baseURL, token string) *client.Client {
			return client.New(baseURL, client.WithToken(token))
		},
	}

	ctx := context.Background()

	// list
	if err := app.Run(ctx, []string{"integrations", "list"}); err != nil {
		t.Fatalf("integrations list failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "google_tasks") || !strings.Contains(stdout.String(), "disabled") {
		t.Fatalf("unexpected list output: %s", stdout.String())
	}

	// enable
	stdout.Reset()
	if err := app.Run(ctx, []string{"integrations", "enable", "google_tasks"}); err != nil {
		t.Fatalf("integrations enable failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "Enabled google_tasks") {
		t.Fatalf("unexpected enable output: %s", stdout.String())
	}

	// sync
	stdout.Reset()
	if err := app.Run(ctx, []string{"integrations", "sync", "google_tasks"}); err != nil {
		t.Fatalf("integrations sync failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "+2 updated, -1 deleted") {
		t.Fatalf("unexpected sync output: %s", stdout.String())
	}

	// disable
	stdout.Reset()
	if err := app.Run(ctx, []string{"integrations", "disable", "google_tasks"}); err != nil {
		t.Fatalf("integrations disable failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "remains intact") {
		t.Fatalf("unexpected disable output: %s", stdout.String())
	}
}

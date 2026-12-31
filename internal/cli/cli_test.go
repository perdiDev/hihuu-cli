package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/perdidev/hihuu-cli/internal/cli"
	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/config"
	"github.com/perdidev/hihuu-cli/internal/model"
)

func newTestApp(t *testing.T, apiURL string) (*cli.App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	store := &config.Store{Dir: filepath.Join(t.TempDir(), "hihuu")}
	if apiURL != "" {
		if err := store.SaveConfig(config.Config{APIURL: apiURL}); err != nil {
			t.Fatalf("save config: %v", err)
		}
	}
	var stdout, stderr bytes.Buffer
	app := &cli.App{
		Version: "0.1.0-test",
		Stdout:  &stdout,
		Stderr:  &stderr,
		Store:   store,
		NewClient: func(baseURL, token string) *client.Client {
			return client.New(baseURL, client.WithToken(token))
		},
	}
	return app, &stdout, &stderr
}

func TestCLIHealthAndConfig(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			_ = json.NewEncoder(w).Encode(model.HealthResponse{
				Status:    "ok",
				Service:   "hihuu-backend",
				Timestamp: 1700000000,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	app, stdout, _ := newTestApp(t, srv.URL)
	ctx := context.Background()

	if err := app.Run(ctx, []string{"config", "set", "--device-name", "TestBox", "--google-client-id", "cid-1"}); err != nil {
		t.Fatalf("config set failed: %v", err)
	}
	stdout.Reset()

	if err := app.Run(ctx, []string{"--json", "health"}); err != nil {
		t.Fatalf("health failed: %v", err)
	}
	if !strings.Contains(stdout.String(), `"status": "ok"`) {
		t.Fatalf("unexpected health output: %s", stdout.String())
	}
}

func TestCLIBackupValidateInspectAndPull(t *testing.T) {
	sample := `{"app":"hihuu","version":3,"notes":[{"id":"n1","title":"CLI Note","is_pinned":1}],"focusSessions":[]}`
	hash := model.SHA256Hex([]byte(sample))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/backups" && r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(model.BackupResponse{
				BackupMeta: model.BackupMeta{
					Version:    3,
					NotesCount: 1,
					SizeBytes:  len(sample),
					SHA256:     hash,
					UpdatedAt:  1700000000,
				},
				Payload: sample,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	app, stdout, _ := newTestApp(t, srv.URL)
	if err := app.Store.SaveCredentials(config.Credentials{SessionToken: "hhu_test"}); err != nil {
		t.Fatalf("save creds: %v", err)
	}

	outFile := filepath.Join(t.TempDir(), "pulled.json")
	ctx := context.Background()
	if err := app.Run(ctx, []string{"backup", "pull", "--output", outFile}); err != nil {
		t.Fatalf("backup pull failed: %v", err)
	}
	if _, err := os.Stat(outFile); err != nil {
		t.Fatalf("expected pulled file to exist: %v", err)
	}

	stdout.Reset()
	if err := app.Run(ctx, []string{"backup", "validate", outFile}); err != nil {
		t.Fatalf("backup validate failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "Valid Hihuu backup v3") {
		t.Fatalf("unexpected validate output: %s", stdout.String())
	}

	stdout.Reset()
	if err := app.Run(ctx, []string{"backup", "inspect", outFile}); err != nil {
		t.Fatalf("backup inspect failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "CLI Note [pinned]") {
		t.Fatalf("unexpected inspect output: %s", stdout.String())
	}

	// Safety guard on backup delete without --yes.
	if err := app.Run(ctx, []string{"backup", "delete"}); err == nil {
		t.Fatalf("expected backup delete without --yes to fail")
	}
}

package cli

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

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/config"
)

func TestBackupExportCommand(t *testing.T) {
	var gotPath string
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":1,"exportedAt":1767000000,"counts":{"taskLists":1,"tasks":2,"calendars":0,"calendarEvents":0},"taskLists":[{"id":"l1","title":"Work"}],"tasks":[{"id":"t1","title":"One"}]}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	cfgStore := &config.Store{Dir: dir}
	if err := cfgStore.SaveCredentials(config.Credentials{
		SessionToken: "sess-test-token",
		UserID:       "user-1",
	}); err != nil {
		t.Fatalf("SaveCredentials: %v", err)
	}

	var stdout, stderr bytes.Buffer
	app := &App{
		Version: "test",
		Stdout:  &stdout,
		Stderr:  &stderr,
		Store:   cfgStore,
		NewClient: func(_, token string) *client.Client {
			return client.New(srv.URL, client.WithToken(token))
		},
	}

	if err := app.Run(context.Background(), []string{"backup", "export"}); err != nil {
		t.Fatalf("backup export stdout: %v (stderr: %s)", err, stderr.String())
	}
	if gotPath != "/v1/backups/workspace" {
		t.Fatalf("expected path /v1/backups/workspace, got %s", gotPath)
	}
	if gotAuth != "Bearer sess-test-token" {
		t.Fatalf("expected Bearer auth header, got %q", gotAuth)
	}
	var parsed map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("stdout not valid JSON: %v\n%s", err, stdout.String())
	}
	if parsed["version"] != float64(1) {
		t.Fatalf("expected version 1, got %v", parsed["version"])
	}

	// Test --output file mode
	outFile := filepath.Join(dir, "workspace.json")
	stdout.Reset()
	if err := app.Run(context.Background(), []string{"backup", "export", "--output", outFile}); err != nil {
		t.Fatalf("backup export --output: %v", err)
	}
	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	if !strings.Contains(string(data), `"Work"`) {
		t.Fatalf("output file missing expected content: %s", string(data))
	}
}

func TestBackupRestoreWorkspaceCommand(t *testing.T) {
	var gotMethod string
	var gotPath string
	var gotAuth string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"restored":{"taskLists":1,"tasks":1,"calendars":1,"calendarEvents":1,"notes":2,"journalEntries":3,"journalTemplates":4,"habits":1,"habitLogs":5,"focusSessions":6}}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	cfgStore := &config.Store{Dir: dir}
	if err := cfgStore.SaveCredentials(config.Credentials{
		SessionToken: "sess-restore-token",
		UserID:       "user-1",
	}); err != nil {
		t.Fatalf("SaveCredentials: %v", err)
	}

	backupFile := filepath.Join(dir, "workspace.json")
	payload := `{"taskLists":[{"id":"l1","title":"Work"}],"tasks":[{"id":"t1","taskListId":"l1","title":"Task 1"}],"calendars":[{"id":"c1","summary":"Main"}],"calendarEvents":[{"id":"e1","calendarId":"c1","title":"Sync","startAt":"2026-12-30T10:00:00Z","endAt":"2026-12-30T11:00:00Z"}]}`
	if err := os.WriteFile(backupFile, []byte(payload), 0o600); err != nil {
		t.Fatalf("write backup file: %v", err)
	}

	var stdout, stderr bytes.Buffer
	app := &App{
		Version: "test",
		Stdout:  &stdout,
		Stderr:  &stderr,
		Store:   cfgStore,
		NewClient: func(_, token string) *client.Client {
			return client.New(srv.URL, client.WithToken(token))
		},
	}

	// Refuse without --yes
	if err := app.Run(context.Background(), []string{"backup", "restore", backupFile}); err == nil {
		t.Fatal("expected error when --yes is omitted")
	}
	if gotPath != "" {
		t.Fatalf("server should not be called without --yes, got path %s", gotPath)
	}

	// Execute with --yes
	if err := app.Run(context.Background(), []string{"backup", "restore", backupFile, "--yes"}); err != nil {
		t.Fatalf("backup restore: %v (stderr: %s)", err, stderr.String())
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("expected POST, got %s", gotMethod)
	}
	if gotPath != "/v1/backups/workspace/restore" {
		t.Fatalf("expected /v1/backups/workspace/restore, got %s", gotPath)
	}
	if gotAuth != "Bearer sess-restore-token" {
		t.Fatalf("expected Bearer auth header, got %q", gotAuth)
	}
	if _, ok := gotBody["taskLists"]; !ok {
		t.Fatalf("expected taskLists in request body, got %v", gotBody)
	}
	if !strings.Contains(stdout.String(), "1 task lists, 1 tasks, 1 calendars, 1 calendar events, 2 notes, 3 journals, 4 journal templates, 1 habits, 5 habit logs, 6 focus sessions") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}

	// Execute with --json output
	stdout.Reset()
	if err := app.Run(context.Background(), []string{"--json", "backup", "restore", backupFile, "--yes"}); err != nil {
		t.Fatalf("backup restore --json: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("--json stdout not valid JSON: %v\n%s", err, stdout.String())
	}
	if parsed["ok"] != true {
		t.Fatalf("expected ok=true, got %v", parsed["ok"])
	}
}

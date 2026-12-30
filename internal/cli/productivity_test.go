package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/perdidev/hihuu-cli/internal/cli"
	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/config"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func newFullTestApp(t *testing.T, apiURL string, fixedNow time.Time) (*cli.App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	tmp := t.TempDir()
	cfgStore := &config.Store{Dir: filepath.Join(tmp, "config")}
	if apiURL != "" {
		if err := cfgStore.SaveConfig(config.Config{APIURL: apiURL}); err != nil {
			t.Fatalf("save config: %v", err)
		}
	}
	dataStore := &store.LocalStore{Dir: filepath.Join(tmp, "data")}
	var stdout, stderr bytes.Buffer
	app := &cli.App{
		Version:      "0.2.0-test",
		Stdout:       &stdout,
		Stderr:       &stderr,
		Store:        cfgStore,
		Data:         dataStore,
		Now:          func() time.Time { return fixedNow },
		TickInterval: time.Millisecond,
		OpenEditor: func(initial string) (string, error) {
			return initial + "\nedited-body", nil
		},
		NewClient: func(baseURL, token string) *client.Client {
			return client.New(baseURL, client.WithToken(token))
		},
	}
	return app, &stdout, &stderr
}

func TestSyncLifecycleAndConflictDetection(t *testing.T) {
	var mu sync.Mutex
	cloudPayload := `{"app":"hihuu","version":3,"notes":[{"id":"n-cloud","title":"From Cloud","is_pinned":0}],"focusSessions":[]}`
	cloudUpdatedAt := int64(1700000000)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		hash := model.SHA256Hex([]byte(cloudPayload))
		meta := model.BackupMeta{
			Version:    3,
			NotesCount: 1,
			SizeBytes:  len(cloudPayload),
			SHA256:     hash,
			UpdatedAt:  cloudUpdatedAt,
		}

		switch {
		case r.URL.Path == "/v1/backups/meta" && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(model.BackupMetaResponse{Exists: true, Backup: &meta})
		case r.URL.Path == "/v1/backups" && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(model.BackupResponse{BackupMeta: meta, Payload: cloudPayload})
		case r.URL.Path == "/v1/backups" && r.Method == http.MethodPut:
			var req model.UploadBackupRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			cloudPayload = req.Payload
			cloudUpdatedAt++
			newMeta := model.BackupMeta{
				Version:       req.Version,
				NotesCount:    req.NotesCount,
				HabitsCount:   req.HabitsCount,
				JournalsCount: req.JournalsCount,
				SizeBytes:     len(cloudPayload),
				SHA256:        model.SHA256Hex([]byte(cloudPayload)),
				UpdatedAt:     cloudUpdatedAt,
			}
			_ = json.NewEncoder(w).Encode(model.UploadBackupResponse{OK: true, Backup: newMeta})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newFullTestApp(t, srv.URL, now)
	if err := app.Store.SaveCredentials(config.Credentials{SessionToken: "hhu_sync", UserID: "u1"}); err != nil {
		t.Fatalf("save creds: %v", err)
	}
	ctx := context.Background()

	// 1. Initial status: remote_only
	if err := app.Run(ctx, []string{"--json", "sync", "status"}); err != nil {
		t.Fatalf("sync status: %v", err)
	}
	if !strings.Contains(stdout.String(), `"state": "remote_only"`) {
		t.Fatalf("expected remote_only, got: %s", stdout.String())
	}

	// 2. Pull cloud backup -> in_sync
	stdout.Reset()
	if err := app.Run(ctx, []string{"sync", "pull"}); err != nil {
		t.Fatalf("sync pull: %v", err)
	}
	stdout.Reset()
	if err := app.Run(ctx, []string{"--json", "sync", "status"}); err != nil {
		t.Fatalf("sync status after pull: %v", err)
	}
	if !strings.Contains(stdout.String(), `"state": "in_sync"`) {
		t.Fatalf("expected in_sync, got: %s", stdout.String())
	}

	// 3. Edit locally -> local_ahead; pull without --force must fail
	if err := app.Run(ctx, []string{"note", "add", "--title", "Local Note", "--content", "body"}); err != nil {
		t.Fatalf("note add: %v", err)
	}
	if err := app.Run(ctx, []string{"sync", "pull"}); err == nil {
		t.Fatalf("expected sync pull on dirty local store without --force to fail")
	}

	// 4. Simulate remote change -> diverged; push without --force must fail
	mu.Lock()
	cloudPayload = `{"app":"hihuu","version":3,"notes":[{"id":"n-cloud-2","title":"Remote Edit"}],"focusSessions":[]}`
	cloudUpdatedAt++
	mu.Unlock()

	if err := app.Run(ctx, []string{"sync", "push"}); err == nil {
		t.Fatalf("expected sync push on diverged remote without --force to fail")
	}

	// 5. Push with --force succeeds -> in_sync
	stdout.Reset()
	if err := app.Run(ctx, []string{"sync", "push", "--force"}); err != nil {
		t.Fatalf("sync push --force: %v", err)
	}
	stdout.Reset()
	if err := app.Run(ctx, []string{"--json", "sync", "status"}); err != nil {
		t.Fatalf("sync status after push: %v", err)
	}
	if !strings.Contains(stdout.String(), `"state": "in_sync"`) {
		t.Fatalf("expected in_sync after force push, got: %s", stdout.String())
	}
}

func TestNoteCRUDAndChecklist(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newFullTestApp(t, "", now)
	ctx := context.Background()

	// Add note with checklist & tags
	if err := app.Run(ctx, []string{"--json", "note", "add", "--title", "Sprint Plan", "--tags", "work,go", "--checklist", "Write store;Write tests", "--pinned"}); err != nil {
		t.Fatalf("note add: %v", err)
	}
	var created model.Note
	if err := json.Unmarshal(stdout.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal note: %v", err)
	}
	shortID := store.ShortID(created.ID)

	// Toggle checklist item #1
	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "check", shortID, "1"}); err != nil {
		t.Fatalf("note check: %v", err)
	}
	if !strings.Contains(stdout.String(), "[x] Write store") {
		t.Fatalf("unexpected check output: %s", stdout.String())
	}

	// Edit with --editor
	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "edit", shortID, "--editor"}); err != nil {
		t.Fatalf("note edit: %v", err)
	}

	// Show note
	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "show", shortID}); err != nil {
		t.Fatalf("note show: %v", err)
	}
	if !strings.Contains(stdout.String(), "edited-body") || !strings.Contains(stdout.String(), "[x] Write store") {
		t.Fatalf("unexpected note show output: %s", stdout.String())
	}

	// Archive and verify hidden from default list
	if err := app.Run(ctx, []string{"note", "archive", shortID}); err != nil {
		t.Fatalf("note archive: %v", err)
	}
	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "list"}); err != nil {
		t.Fatalf("note list: %v", err)
	}
	if !strings.Contains(stdout.String(), "No notes found.") {
		t.Fatalf("expected archived note hidden, got: %s", stdout.String())
	}

	// Delete (soft trash)
	if err := app.Run(ctx, []string{"note", "delete", shortID}); err != nil {
		t.Fatalf("note delete: %v", err)
	}
	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "list", "--trashed"}); err != nil {
		t.Fatalf("note list --trashed: %v", err)
	}
	if !strings.Contains(stdout.String(), "Sprint Plan") {
		t.Fatalf("expected trashed note in --trashed list, got: %s", stdout.String())
	}
}

func TestHabitCRUDCheckAndStreak(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newFullTestApp(t, "", now)
	ctx := context.Background()

	if err := app.Run(ctx, []string{"--json", "habit", "add", "--title", "Drink Water", "--target", "2", "--unit", "liters"}); err != nil {
		t.Fatalf("habit add: %v", err)
	}
	var h model.Habit
	if err := json.Unmarshal(stdout.Bytes(), &h); err != nil {
		t.Fatalf("unmarshal habit: %v", err)
	}
	shortID := store.ShortID(h.ID)

	// Check yesterday (completed)
	if err := app.Run(ctx, []string{"habit", "check", shortID, "--date", "2026-12-28", "--count", "2"}); err != nil {
		t.Fatalf("habit check yesterday: %v", err)
	}

	// Check today twice (step 1 each -> reaches target 2 -> streak 2)
	if err := app.Run(ctx, []string{"habit", "check", shortID}); err != nil {
		t.Fatalf("habit check 1: %v", err)
	}
	stdout.Reset()
	if err := app.Run(ctx, []string{"habit", "check", shortID}); err != nil {
		t.Fatalf("habit check 2: %v", err)
	}
	if !strings.Contains(stdout.String(), "2/2 (completed, streak 2)") {
		t.Fatalf("unexpected habit check output: %s", stdout.String())
	}

	// Uncheck today
	stdout.Reset()
	if err := app.Run(ctx, []string{"habit", "uncheck", shortID}); err != nil {
		t.Fatalf("habit uncheck: %v", err)
	}
	if !strings.Contains(stdout.String(), "Unchecked") {
		t.Fatalf("unexpected uncheck output: %s", stdout.String())
	}

	// Delete without --yes fails
	if err := app.Run(ctx, []string{"habit", "delete", shortID}); err == nil {
		t.Fatalf("expected habit delete without --yes to fail")
	}
	if err := app.Run(ctx, []string{"habit", "delete", shortID, "--yes"}); err != nil {
		t.Fatalf("habit delete --yes: %v", err)
	}
}

func TestFocusStartLogListAndStats(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newFullTestApp(t, "", now)
	ctx := context.Background()

	// Fast 1-minute countdown (60ms with TickInterval = 1ms)
	if err := app.Run(ctx, []string{"focus", "start", "--minutes", "1", "--task", "Deep Work"}); err != nil {
		t.Fatalf("focus start: %v", err)
	}
	if !strings.Contains(stdout.String(), "Saved focus session") {
		t.Fatalf("unexpected focus start output: %s", stdout.String())
	}

	// Manual log
	if err := app.Run(ctx, []string{"focus", "log", "--minutes", "25", "--mode", "focus", "--task", "Code Review"}); err != nil {
		t.Fatalf("focus log: %v", err)
	}

	// Stats
	stdout.Reset()
	if err := app.Run(ctx, []string{"--json", "focus", "stats", "--days", "7"}); err != nil {
		t.Fatalf("focus stats: %v", err)
	}
	if !strings.Contains(stdout.String(), `"focusMinutes": 26`) {
		t.Fatalf("unexpected focus stats output: %s", stdout.String())
	}
}

func TestJournalTodayAddShowAndTemplates(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newFullTestApp(t, "", now)
	ctx := context.Background()

	// Seed a journal template in local store
	p, _ := app.Data.Load()
	p.JournalTemplates = append(p.JournalTemplates, model.JournalTemplate{
		ID:          "tmpl-daily-1",
		Name:        "Daily Reflection",
		Sections:    model.JSONString[[]model.JournalPromptSection]{Value: []model.JournalPromptSection{{ID: "s1", Title: "Wins"}}},
		DefaultTags: model.JSONString[[]string]{Value: []string{"reflection"}},
		CreatedAt:   model.FlexTime{Time: now},
		UpdatedAt:   model.FlexTime{Time: now},
	})
	if _, _, err := app.Data.Save(p, now); err != nil {
		t.Fatalf("seed template: %v", err)
	}

	// List templates
	if err := app.Run(ctx, []string{"journal", "templates"}); err != nil {
		t.Fatalf("journal templates: %v", err)
	}
	if !strings.Contains(stdout.String(), "Daily Reflection") {
		t.Fatalf("expected template in output: %s", stdout.String())
	}

	// Create today's entry using template
	stdout.Reset()
	if err := app.Run(ctx, []string{"journal", "today", "--title", "Good Day", "--content", "Shipped CLI", "--mood", "great", "--template", "Daily Reflection"}); err != nil {
		t.Fatalf("journal today create: %v", err)
	}

	// Show by date
	stdout.Reset()
	if err := app.Run(ctx, []string{"journal", "show", "2026-12-29"}); err != nil {
		t.Fatalf("journal show by date: %v", err)
	}
	if !strings.Contains(stdout.String(), "Shipped CLI") || !strings.Contains(stdout.String(), "Daily Reflection") {
		t.Fatalf("unexpected journal show output: %s", stdout.String())
	}

	// Update today's entry mood
	stdout.Reset()
	if err := app.Run(ctx, []string{"journal", "today", "--mood", "good"}); err != nil {
		t.Fatalf("journal today update: %v", err)
	}
	if !strings.Contains(stdout.String(), "Updated today's journal entry") {
		t.Fatalf("unexpected journal today update output: %s", stdout.String())
	}
}

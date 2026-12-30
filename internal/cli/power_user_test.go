package cli_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/perdidev/hihuu-cli/internal/config"
	"github.com/perdidev/hihuu-cli/internal/model"
)

func TestTodayDashboardAndCrossSearch(t *testing.T) {
	now := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	app, stdout, _ := newFullTestApp(t, "", now)
	ctx := context.Background()

	// Seed note, habit, focus, journal
	if err := app.Run(ctx, []string{"note", "add", "--title", "Release Checklist", "--content", "Verify golang build", "--tags", "dev,release", "--pinned"}); err != nil {
		t.Fatalf("note add: %v", err)
	}
	if err := app.Run(ctx, []string{"habit", "add", "--title", "Morning Run", "--description", "5km easy pace"}); err != nil {
		t.Fatalf("habit add: %v", err)
	}
	if err := app.Run(ctx, []string{"focus", "log", "--minutes", "25", "--task", "Golang CLI"}); err != nil {
		t.Fatalf("focus log: %v", err)
	}
	if err := app.Run(ctx, []string{"journal", "today", "--title", "Great Progress", "--content", "Finished golang CLI features", "--mood", "great", "--tags", "dev"}); err != nil {
		t.Fatalf("journal today: %v", err)
	}

	// Today dashboard
	stdout.Reset()
	if err := app.Run(ctx, []string{"today"}); err != nil {
		t.Fatalf("today: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "Habits") || !strings.Contains(out, "(0/1)") || !strings.Contains(out, "Today: 1 sessions (25 min)") || !strings.Contains(out, "Release Checklist") || !strings.Contains(out, "Great Progress") {
		t.Fatalf("unexpected today output:\n%s", out)
	}

	// Cross-search for "golang" -> matches note and journal
	stdout.Reset()
	if err := app.Run(ctx, []string{"--json", "search", "--tag", "dev", "golang"}); err != nil {
		t.Fatalf("search: %v", err)
	}
	var hits []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &hits); err != nil {
		t.Fatalf("unmarshal search hits: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("expected 2 search hits, got %d: %s", len(hits), stdout.String())
	}

	// Search filtered by mood
	stdout.Reset()
	if err := app.Run(ctx, []string{"search", "--mood", "great"}); err != nil {
		t.Fatalf("search mood: %v", err)
	}
	if !strings.Contains(stdout.String(), "Great Progress") {
		t.Fatalf("expected journal hit for mood=great, got: %s", stdout.String())
	}
}

func TestBackupDiffFilesAndExportMarkdown(t *testing.T) {
	now := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	app, stdout, _ := newFullTestApp(t, "", now)
	ctx := context.Background()

	// File-to-file diff
	tmp := t.TempDir()
	baseFile := filepath.Join(tmp, "base.json")
	targetFile := filepath.Join(tmp, "target.json")
	baseJSON := `{"app":"hihuu","version":3,"notes":[{"id":"n1","title":"Old"},{"id":"n2","title":"Removed"}],"focusSessions":[]}`
	targetJSON := `{"app":"hihuu","version":3,"notes":[{"id":"n1","title":"Updated"},{"id":"n3","title":"Added"}],"focusSessions":[]}`
	if err := os.WriteFile(baseFile, []byte(baseJSON), 0o600); err != nil {
		t.Fatalf("write base: %v", err)
	}
	if err := os.WriteFile(targetFile, []byte(targetJSON), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}

	if err := app.Run(ctx, []string{"--json", "backup", "diff", baseFile, targetFile}); err != nil {
		t.Fatalf("backup diff: %v", err)
	}
	if !strings.Contains(stdout.String(), `"totalChanges": 3`) {
		t.Fatalf("expected 3 total changes, got: %s", stdout.String())
	}

	// Export Markdown
	if err := app.Run(ctx, []string{"note", "add", "--title", "My Note", "--content", "Hello world", "--checklist", "Item A;Item B", "--tags", "go"}); err != nil {
		t.Fatalf("note add: %v", err)
	}
	if err := app.Run(ctx, []string{"journal", "today", "--title", "Daily Entry", "--content", "Feeling good", "--mood", "good"}); err != nil {
		t.Fatalf("journal today: %v", err)
	}

	exportDir := filepath.Join(tmp, "md-export")
	stdout.Reset()
	if err := app.Run(ctx, []string{"export", "md", "--output", exportDir}); err != nil {
		t.Fatalf("export md: %v", err)
	}
	if !strings.Contains(stdout.String(), "Exported 1 notes and 1 journals") {
		t.Fatalf("unexpected export output: %s", stdout.String())
	}

	noteFiles, err := filepath.Glob(filepath.Join(exportDir, "notes", "*.md"))
	if err != nil || len(noteFiles) != 1 {
		t.Fatalf("expected 1 exported note markdown file, got %v (err=%v)", noteFiles, err)
	}
	noteContent, err := os.ReadFile(noteFiles[0])
	if err != nil {
		t.Fatalf("read exported note: %v", err)
	}
	if !strings.Contains(string(noteContent), "title: \"My Note\"") || !strings.Contains(string(noteContent), "- [ ] Item A") {
		t.Fatalf("unexpected note markdown:\n%s", string(noteContent))
	}
}

func TestAuthProfileGoogleTokenAndCompletion(t *testing.T) {
	nick := "Perdi"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/auth/me" && r.Method == http.MethodPatch:
			var req model.UpdateProfileRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"user": model.UserProfile{
					ID:       "u1",
					Email:    "dev@hihuu.app",
					Nickname: req.Nickname,
				},
			})
		case r.URL.Path == "/v1/auth/google/token" && r.Method == http.MethodPost:
			_ = json.NewEncoder(w).Encode(model.GoogleAccessTokenResponse{
				AccessToken:   "ya29.test",
				ExpiresAt:     1800000000,
				GrantedScopes: []string{"openid", "email"},
				Cached:        true,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	app, stdout, _ := newFullTestApp(t, srv.URL, now)
	if err := app.Store.SaveCredentials(config.Credentials{SessionToken: "hhu_tok"}); err != nil {
		t.Fatalf("save creds: %v", err)
	}
	ctx := context.Background()

	if err := app.Run(ctx, []string{"auth", "profile", "--nickname", nick}); err != nil {
		t.Fatalf("auth profile: %v", err)
	}
	if !strings.Contains(stdout.String(), "Nickname") || !strings.Contains(stdout.String(), "Perdi") {
		t.Fatalf("unexpected auth profile output: %s", stdout.String())
	}

	stdout.Reset()
	if err := app.Run(ctx, []string{"auth", "google-token", "--force-refresh"}); err != nil {
		t.Fatalf("auth google-token: %v", err)
	}
	if !strings.Contains(stdout.String(), "Access Token: ya29.test") {
		t.Fatalf("unexpected google-token output: %s", stdout.String())
	}

	for _, sh := range []string{"bash", "zsh", "fish"} {
		stdout.Reset()
		if err := app.Run(ctx, []string{"completion", sh}); err != nil {
			t.Fatalf("completion %s: %v", sh, err)
		}
		if !strings.Contains(stdout.String(), "hihuu") {
			t.Fatalf("unexpected completion output for %s", sh)
		}
	}
}

func TestBackupRestoreAndVersion(t *testing.T) {
	now := time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)
	snapPayload := &model.BackupPayload{
		App:        model.BackupAppID,
		Version:    model.BackupFormatVersion,
		ExportedAt: model.FlexTime{Time: now},
		Notes: []model.Note{
			{ID: "n-snap-1", Title: "Restored Note", Content: "From snapshot", CreatedAt: model.FlexTime{Time: now}, UpdatedAt: model.FlexTime{Time: now}},
		},
	}
	snapRaw, err := snapPayload.Marshal(false)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	snapSHA := model.SHA256Hex(snapRaw)

	uploadedCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/backups/history/snap-123" && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(model.BackupResponse{
				Payload: string(snapRaw),
				BackupMeta: model.BackupMeta{
					Version:   model.BackupFormatVersion,
					SHA256:    snapSHA,
					SizeBytes: len(snapRaw),
					UpdatedAt: now.Unix(),
				},
			})
		case r.URL.Path == "/v1/backups/history/snap-corrupt" && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(model.BackupResponse{
				Payload: string(snapRaw),
				BackupMeta: model.BackupMeta{
					Version:   model.BackupFormatVersion,
					SHA256:    "0000000000000000000000000000000000000000000000000000000000000000",
					SizeBytes: len(snapRaw),
					UpdatedAt: now.Unix(),
				},
			})
		case r.URL.Path == "/v1/backups" && r.Method == http.MethodPut:
			uploadedCount++
			_ = json.NewEncoder(w).Encode(model.UploadBackupResponse{
				OK: true,
				Backup: model.BackupMeta{
					Version:    model.BackupFormatVersion,
					NotesCount: 1,
					SizeBytes:  len(snapRaw),
					SHA256:     snapSHA,
					UpdatedAt:  now.Unix(),
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	app, stdout, _ := newFullTestApp(t, srv.URL, now)
	app.Commit = "abc1234"
	app.BuildDate = "2026-12-29T15:00:00Z"
	if err := app.Store.SaveCredentials(config.Credentials{SessionToken: "hhu_tok"}); err != nil {
		t.Fatalf("save creds: %v", err)
	}
	ctx := context.Background()

	// 1. Version with build metadata
	if err := app.Run(ctx, []string{"version"}); err != nil {
		t.Fatalf("version: %v", err)
	}
	if !strings.Contains(stdout.String(), "commit abc1234") {
		t.Fatalf("expected commit in version output, got: %s", stdout.String())
	}

	// 2. Restore refused without --yes
	if err := app.Run(ctx, []string{"backup", "restore", "snap-123"}); err == nil {
		t.Fatalf("expected error without --yes")
	}

	// 3. Restore fails on SHA-256 mismatch
	if err := app.Run(ctx, []string{"backup", "restore", "snap-corrupt", "--yes"}); err == nil || !strings.Contains(err.Error(), "integrity check failed") {
		t.Fatalf("expected integrity error, got: %v", err)
	}

	// 4. Restore with --yes and --sync-local succeeds and updates local store
	stdout.Reset()
	if err := app.Run(ctx, []string{"backup", "restore", "snap-123", "--yes", "--sync-local"}); err != nil {
		t.Fatalf("backup restore: %v", err)
	}
	if uploadedCount != 1 {
		t.Fatalf("expected 1 upload, got %d", uploadedCount)
	}
	if !strings.Contains(stdout.String(), "Restored snapshot snap-123") || !strings.Contains(stdout.String(), "Local working copy updated") {
		t.Fatalf("unexpected restore output: %s", stdout.String())
	}
	loaded, err := app.Data.Load()
	if err != nil {
		t.Fatalf("load local store: %v", err)
	}
	if len(loaded.Notes) != 1 || loaded.Notes[0].Title != "Restored Note" {
		t.Fatalf("unexpected local store notes after --sync-local: %+v", loaded.Notes)
	}
	dirty, _, _, err := app.Data.IsDirty()
	if err != nil || dirty {
		t.Fatalf("expected clean local store after --sync-local, dirty=%v err=%v", dirty, err)
	}
}

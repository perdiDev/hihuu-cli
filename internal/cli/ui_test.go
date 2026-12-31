package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/config"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func newUITestApp(t *testing.T, apiURL string, now time.Time) (*App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	cfgStore := &config.Store{Dir: filepath.Join(dir, "cfg")}
	if apiURL != "" {
		if err := cfgStore.SaveConfig(config.Config{APIURL: apiURL}); err != nil {
			t.Fatalf("save config: %v", err)
		}
	}
	nonInteractive := false
	var stdout, stderr bytes.Buffer
	app := &App{
		Version:     "test",
		Stdout:      &stdout,
		Stderr:      &stderr,
		Interactive: &nonInteractive,
		Store:       cfgStore,
		Data:        &store.LocalStore{Dir: filepath.Join(dir, "data")},
		Now:         func() time.Time { return now },
		NewClient: func(baseURL, token string) *client.Client {
			return client.New(baseURL, client.WithToken(token))
		},
	}
	return app, &stdout, &stderr
}

func TestHealthCardOnlineAndAuthHint(t *testing.T) {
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

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	app, stdout, _ := newUITestApp(t, srv.URL, now)

	if err := app.Run(context.Background(), []string{"health"}); err != nil {
		t.Fatalf("health failed: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{"Backend Health", "ONLINE", "hihuu-backend", "not logged in", "hihuu auth login"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in health output:\n%s", want, out)
		}
	}
}

func TestHealthCardOffline(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	app, _, stderr := newUITestApp(t, "http://127.0.0.1:1", now)

	err := app.Run(context.Background(), []string{"health"})
	if err == nil {
		t.Fatal("expected offline health check to fail")
	}
	if !IsAlreadyRendered(err) {
		t.Fatalf("expected ErrAlreadyRendered, got %T: %v", err, err)
	}
	out := stderr.String()
	for _, want := range []string{"OFFLINE", "hihuu config show", "How to fix"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in offline health output:\n%s", want, out)
		}
	}
}

func TestAuthStatusNotLoggedInCard(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	app, stdout, _ := newUITestApp(t, "https://example.workers.dev", now)

	if err := app.Run(context.Background(), []string{"auth", "status"}); err != nil {
		t.Fatalf("auth status should render helpful card without error when non-json: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{"NOT LOGGED IN", "not logged in", "hihuu auth login", "hihuu auth login --device"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in auth status output:\n%s", want, out)
		}
	}

	// JSON mode should still return an error for scripting.
	if err := app.Run(context.Background(), []string{"--json", "auth", "status"}); err == nil {
		t.Fatal("expected --json auth status to return error when not authenticated")
	}
}

func TestAuthStatusAuthenticatedCardAndSuggestions(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/me" {
			_ = json.NewEncoder(w).Encode(model.MeResponse{
				User:                model.UserProfile{ID: "u1", Email: "dev@hihuu.app"},
				Session:             model.SessionInfo{ID: "s1", ClientType: "cli", ExpiresAt: now.Add(48 * time.Hour).Unix()},
				HasGoogleConnection: false,
				GrantedScopes:       []string{},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	app, stdout, _ := newUITestApp(t, srv.URL, now)
	if err := app.Store.SaveCredentials(config.Credentials{SessionToken: "hhu_test", Email: "dev@hihuu.app"}); err != nil {
		t.Fatalf("save creds: %v", err)
	}

	if err := app.Run(context.Background(), []string{"auth", "status"}); err != nil {
		t.Fatalf("auth status failed: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{"EXPIRING SOON", "dev@hihuu.app", "Not connected", "hihuu auth login", "hihuu auth profile --nickname"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in auth status output:\n%s", want, out)
		}
	}
}

func TestAuthStatusExpiredSessionCard(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
	}))
	defer srv.Close()

	app, stdout, _ := newUITestApp(t, srv.URL, now)
	if err := app.Store.SaveCredentials(config.Credentials{SessionToken: "hhu_expired"}); err != nil {
		t.Fatalf("save creds: %v", err)
	}

	err := app.Run(context.Background(), []string{"auth", "status"})
	if !IsAlreadyRendered(err) {
		t.Fatalf("expected ErrAlreadyRendered, got %v", err)
	}
	out := stdout.String()
	for _, want := range []string{"EXPIRED", "invalid or has expired", "hihuu auth login"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in expired auth status output:\n%s", want, out)
		}
	}
}

func TestConfigShowCard(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	app, stdout, _ := newUITestApp(t, "https://api.hihuu.app", now)

	if err := app.Run(context.Background(), []string{"config", "show"}); err != nil {
		t.Fatalf("config show failed: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{"Configuration", "https://api.hihuu.app", "hihuu config set"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in config show output:\n%s", want, out)
		}
	}
}

func TestFormatErrorDiagnostics(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want []string
	}{
		{
			name: "not authenticated",
			err:  errors.New("not authenticated: run `hihuu auth login`"),
			want: []string{"Not Logged In", "hihuu auth login", "How to fix"},
		},
		{
			name: "unauthorized",
			err:  &model.APIError{StatusCode: 401, Message: "invalid session"},
			want: []string{"Session Expired", "401", "hihuu auth login"},
		},
		{
			name: "network unreachable",
			err:  errors.New("dial tcp 127.0.0.1:1: connect: connection refused"),
			want: []string{"Backend Unreachable", "OFFLINE", "hihuu config show"},
		},
		{
			name: "sync conflict",
			err:  errors.New("local store has unsynced changes"),
			want: []string{"Sync Conflict Detected", "hihuu sync status"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := FormatError(tc.err)
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Fatalf("expected %q in formatted error:\n%s", w, out)
				}
			}
		})
	}
}

func TestInteractivePromptModels(t *testing.T) {
	// selectModel navigation and selection
	sm := newSelectModel("Pick login method", []selectOption{
		{Value: "browser", Label: "Browser"},
		{Value: "device", Label: "Device code"},
	})
	m, _ := sm.Update(tea.KeyMsg{Type: tea.KeyDown})
	sm = m.(selectModel)
	if sm.cursor != 1 {
		t.Fatalf("expected cursor 1, got %d", sm.cursor)
	}
	m, _ = sm.Update(tea.KeyMsg{Type: tea.KeyEnter})
	sm = m.(selectModel)
	if !sm.done || sm.options[sm.cursor].Value != "device" {
		t.Fatalf("expected device selected, got done=%v cursor=%d", sm.done, sm.cursor)
	}
	if !strings.Contains(sm.View(), "Device code") {
		t.Fatalf("unexpected select summary view: %s", sm.View())
	}

	// confirmModel toggle and confirm
	cm := newConfirmModel("Update nickname?", false)
	m, _ = cm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	cm = m.(confirmModel)
	if !cm.done || !cm.yes {
		t.Fatalf("expected yes=true done=true, got yes=%v done=%v", cm.yes, cm.done)
	}

	// textModel masked view hides raw token
	tm := newTextModel("Session token", "hhu_...", "", true)
	tm.input.SetValue("hhu_secret123")
	m, _ = tm.Update(tea.KeyMsg{Type: tea.KeyEnter})
	tm = m.(textModel)
	if strings.Contains(tm.View(), "hhu_secret123") {
		t.Fatalf("expected masked text view to hide raw token: %s", tm.View())
	}
}

func TestHelpRendering(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	app, _, stderr := newUITestApp(t, "https://api.hihuu.app", now)

	if err := app.Run(context.Background(), []string{}); err != nil {
		t.Fatalf("root help failed: %v", err)
	}
	rootOut := stderr.String()
	for _, want := range []string{"HIHUU", "DAILY & PRODUCTIVITY", "SYNC & DATA", "ACCOUNT & SYSTEM", "EXAMPLES", "hihuu tui"} {
		if !strings.Contains(rootOut, want) {
			t.Fatalf("expected %q in root help:\n%s", want, rootOut)
		}
	}

	stderr.Reset()
	if err := app.Run(context.Background(), []string{"note"}); err != nil {
		t.Fatalf("note help failed: %v", err)
	}
	noteOut := stderr.String()
	for _, want := range []string{"HIHUU", "SUBCOMMANDS", "list", "show <id>", "EXAMPLES", "hihuu note <subcommand> --help"} {
		if !strings.Contains(noteOut, want) {
			t.Fatalf("expected %q in note help:\n%s", want, noteOut)
		}
	}
}

func TestSelectModelScrolling(t *testing.T) {
	opts := make([]selectOption, 15)
	for i := range opts {
		opts[i] = selectOption{Value: fmt.Sprintf("v-%d", i), Label: fmt.Sprintf("Item %d", i+1)}
	}
	sm := newSelectModel("Pick an item", opts)
	view := sm.View()
	if !strings.Contains(view, "↓ 3 more") {
		t.Fatalf("expected scroll down indicator in view:\n%s", view)
	}
	m, _ := sm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	sm = m.(selectModel)
	if sm.cursor != 14 {
		t.Fatalf("expected G to jump to last item (14), got %d", sm.cursor)
	}
	view = sm.View()
	if !strings.Contains(view, "↑ 3 more") {
		t.Fatalf("expected scroll up indicator at bottom:\n%s", view)
	}
	m, _ = sm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	sm = m.(selectModel)
	if sm.cursor != 0 {
		t.Fatalf("expected g to jump to first item (0), got %d", sm.cursor)
	}
}

func TestStyledListsRendering(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newUITestApp(t, "", now)
	ctx := context.Background()

	// Seed note, habit, and journal
	if err := app.Run(ctx, []string{"note", "add", "--title", "Release Plan", "--tags", "work,go", "--checklist", "Tests;Build", "--pinned"}); err != nil {
		t.Fatalf("note add: %v", err)
	}
	if err := app.Run(ctx, []string{"habit", "add", "--title", "Read Book", "--target", "20", "--unit", "pages"}); err != nil {
		t.Fatalf("habit add: %v", err)
	}
	if err := app.Run(ctx, []string{"journal", "today", "--title", "Shipped v2", "--content", "Great progress", "--mood", "great", "--tags", "dev"}); err != nil {
		t.Fatalf("journal today: %v", err)
	}

	// Styled note list
	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "list"}); err != nil {
		t.Fatalf("note list: %v", err)
	}
	noteOut := stdout.String()
	for _, want := range []string{"ID", "PIN", "TITLE", "★", "Release Plan", "[0/2]", "#work", "#go", "──"} {
		if !strings.Contains(noteOut, want) {
			t.Fatalf("expected %q in styled note list:\n%s", want, noteOut)
		}
	}

	// Styled habit list
	stdout.Reset()
	if err := app.Run(ctx, []string{"habit", "list"}); err != nil {
		t.Fatalf("habit list: %v", err)
	}
	habitOut := stdout.String()
	for _, want := range []string{"STATUS (2026-12-31)", "PROGRESS", "STREAK", "Read Book", "0/20 pages"} {
		if !strings.Contains(habitOut, want) {
			t.Fatalf("expected %q in styled habit list:\n%s", want, habitOut)
		}
	}

	// Styled journal list
	stdout.Reset()
	if err := app.Run(ctx, []string{"journal", "list"}); err != nil {
		t.Fatalf("journal list: %v", err)
	}
	jOut := stdout.String()
	for _, want := range []string{"DATE", "MOOD", "2026-12-31", "great", "Shipped v2", "#dev"} {
		if !strings.Contains(jOut, want) {
			t.Fatalf("expected %q in styled journal list:\n%s", want, jOut)
		}
	}

	// Overdue & today due formatting
	if got := formatDueStyled("2026-12-20", "", "2026-12-31", false); !strings.Contains(got, "overdue") {
		t.Fatalf("expected overdue marker, got %q", got)
	}
	if got := formatDueStyled("2026-12-31", "15:00", "2026-12-31", false); !strings.Contains(got, "today") {
		t.Fatalf("expected today marker, got %q", got)
	}
}

func TestInteractivePickersForCLICommands(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newUITestApp(t, "", now)
	ctx := context.Background()

	// Seed data
	if err := app.Run(ctx, []string{"note", "add", "--title", "Picker Note", "--content", "Body text", "--checklist", "First item;Second item"}); err != nil {
		t.Fatalf("note add: %v", err)
	}
	if err := app.Run(ctx, []string{"habit", "add", "--title", "Morning Run", "--target", "1"}); err != nil {
		t.Fatalf("habit add: %v", err)
	}
	if err := app.Run(ctx, []string{"journal", "today", "--title", "Year End", "--content", "Done", "--mood", "good"}); err != nil {
		t.Fatalf("journal today: %v", err)
	}

	// Non-interactive mode must still error when <id> is omitted
	if err := app.Run(ctx, []string{"note", "show"}); err == nil {
		t.Fatal("expected non-interactive note show without id to fail")
	}
	if err := app.Run(ctx, []string{"habit", "check"}); err == nil {
		t.Fatal("expected non-interactive habit check without id to fail")
	}

	// Enable interactive mode with deterministic picker & confirm hooks
	interactive := true
	app.Interactive = &interactive
	app.promptSelectFn = func(_ string, options []selectOption) (string, error) {
		return options[0].Value, nil
	}
	app.promptConfirmFn = func(_ string, _ bool) (bool, error) {
		return true, nil
	}

	// 1. note show without <id>
	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "show"}); err != nil {
		t.Fatalf("interactive note show: %v", err)
	}
	if !strings.Contains(stdout.String(), "Picker Note") || !strings.Contains(stdout.String(), "Body text") {
		t.Fatalf("unexpected interactive note show output:\n%s", stdout.String())
	}

	// 2. note check without <id> or <item-number>
	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "check"}); err != nil {
		t.Fatalf("interactive note check: %v", err)
	}
	if !strings.Contains(stdout.String(), "[x] First item") {
		t.Fatalf("unexpected interactive note check output:\n%s", stdout.String())
	}

	// 3. habit check without <id>
	stdout.Reset()
	if err := app.Run(ctx, []string{"habit", "check"}); err != nil {
		t.Fatalf("interactive habit check: %v", err)
	}
	if !strings.Contains(stdout.String(), `Checked "Morning Run"`) {
		t.Fatalf("unexpected interactive habit check output:\n%s", stdout.String())
	}

	// 4. journal show without <id>
	stdout.Reset()
	if err := app.Run(ctx, []string{"journal", "show"}); err != nil {
		t.Fatalf("interactive journal show: %v", err)
	}
	if !strings.Contains(stdout.String(), "Year End") {
		t.Fatalf("unexpected interactive journal show output:\n%s", stdout.String())
	}

	// 5. habit delete without <id> or --yes uses picker + confirm
	stdout.Reset()
	if err := app.Run(ctx, []string{"habit", "delete"}); err != nil {
		t.Fatalf("interactive habit delete: %v", err)
	}
	if !strings.Contains(stdout.String(), "Deleted habit") {
		t.Fatalf("unexpected interactive habit delete output:\n%s", stdout.String())
	}
}

func TestAutoSyncConfigAndOfflineToOnlineMerge(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)

	// 1. Verify config set --auto-sync=true and config show
	app, stdout, _ := newUITestApp(t, "https://api.hihuu.app", now)
	ctx := context.Background()
	if err := app.Run(ctx, []string{"config", "set", "--auto-sync=true"}); err != nil {
		t.Fatalf("config set --auto-sync=true: %v", err)
	}
	if !strings.Contains(stdout.String(), "Auto Sync") || !strings.Contains(stdout.String(), "enabled") {
		t.Fatalf("expected Auto Sync enabled in config output:\n%s", stdout.String())
	}
	cfg, err := app.Store.LoadConfig()
	if err != nil || !cfg.AutoSync {
		t.Fatalf("expected persisted AutoSync=true, got cfg=%+v err=%v", cfg, err)
	}

	// 2. Verify mergeBackupPayloads keeps unique offline & cloud items and newest edit
	older := now.Add(-1 * time.Hour)
	newer := now
	local := &model.BackupPayload{
		App:     model.BackupAppID,
		Version: model.BackupFormatVersion,
		Notes: []model.Note{
			{ID: "n-local", Title: "Offline Note", UpdatedAt: model.FlexTime{Time: newer}},
			{ID: "n-shared", Title: "Local Newer", UpdatedAt: model.FlexTime{Time: newer}},
		},
	}
	remote := &model.BackupPayload{
		App:     model.BackupAppID,
		Version: model.BackupFormatVersion,
		Notes: []model.Note{
			{ID: "n-cloud", Title: "Cloud Note", UpdatedAt: model.FlexTime{Time: older}},
			{ID: "n-shared", Title: "Cloud Older", UpdatedAt: model.FlexTime{Time: older}},
		},
	}
	merged := mergeBackupPayloads(local, remote, now)
	if len(merged.Notes) != 3 {
		t.Fatalf("expected 3 merged notes, got %d", len(merged.Notes))
	}
	foundShared := ""
	for _, n := range merged.Notes {
		if n.ID == "n-shared" {
			foundShared = n.Title
		}
	}
	if foundShared != "Local Newer" {
		t.Fatalf("expected newest edit to win for n-shared, got %q", foundShared)
	}

	// 3. Verify reconcilePostLoginSync merges offline data with cloud backup when user chooses "merge"
	cloudPayload := `{"app":"hihuu","version":3,"notes":[{"id":"n-cloud","title":"From Cloud","updatedAt":"2026-12-30T08:00:00Z"}],"focusSessions":[]}`
	uploadedPayload := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hash := model.SHA256Hex([]byte(cloudPayload))
		meta := model.BackupMeta{Version: 3, NotesCount: 1, SizeBytes: len(cloudPayload), SHA256: hash, UpdatedAt: now.Unix()}
		switch {
		case r.URL.Path == "/v1/backups/meta" && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(model.BackupMetaResponse{Exists: true, Backup: &meta})
		case r.URL.Path == "/v1/backups" && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(model.BackupResponse{BackupMeta: meta, Payload: cloudPayload})
		case r.URL.Path == "/v1/backups" && r.Method == http.MethodPut:
			var req model.UploadBackupRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			uploadedPayload = req.Payload
			cloudPayload = req.Payload
			newMeta := model.BackupMeta{Version: req.Version, NotesCount: req.NotesCount, SizeBytes: len(cloudPayload), SHA256: model.SHA256Hex([]byte(cloudPayload)), UpdatedAt: now.Unix() + 1}
			_ = json.NewEncoder(w).Encode(model.UploadBackupResponse{OK: true, Backup: newMeta})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	app2, _, _ := newUITestApp(t, srv.URL, now)
	if err := app2.Store.SaveCredentials(config.Credentials{SessionToken: "hhu_tok", UserID: "u1"}); err != nil {
		t.Fatalf("save creds: %v", err)
	}
	if err := app2.Run(ctx, []string{"note", "add", "--title", "My Offline Note"}); err != nil {
		t.Fatalf("seed offline note: %v", err)
	}
	interactive := true
	app2.Interactive = &interactive
	app2.promptSelectFn = func(_ string, _ []selectOption) (string, error) {
		return "merge", nil
	}

	if err := app2.reconcilePostLoginSync(ctx, globalOpts{}, app2.Data); err != nil {
		t.Fatalf("reconcilePostLoginSync merge: %v", err)
	}
	if !strings.Contains(uploadedPayload, "From Cloud") || !strings.Contains(uploadedPayload, "My Offline Note") {
		t.Fatalf("expected merged upload to contain both notes, got:\n%s", uploadedPayload)
	}
}

func TestCompletionScriptsIncludeNewFlags(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newUITestApp(t, "", now)
	ctx := context.Background()

	for _, shell := range []string{"bash", "zsh", "fish"} {
		stdout.Reset()
		if err := app.Run(ctx, []string{"completion", shell}); err != nil {
			t.Fatalf("completion %s failed: %v", shell, err)
		}
		out := stdout.String()
		wants := []string{"integrations", "--offline", "todos", "--auto-sync"}
		if shell == "fish" {
			wants = []string{"integrations", "-l offline", "todos", "-l auto-sync"}
		}
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Fatalf("expected %q in %s completion script", want, shell)
			}
		}
	}
}

func TestStyledSearchFocusAndExportHelp(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	app, stdout, stderr := newUITestApp(t, "", now)
	ctx := context.Background()

	if err := app.Run(ctx, []string{"note", "add", "--title", "Release Checklist", "--content", "Verify CLI polish"}); err != nil {
		t.Fatalf("note add: %v", err)
	}
	if err := app.Run(ctx, []string{"focus", "log", "--minutes", "25", "--task", "CLI polish"}); err != nil {
		t.Fatalf("focus log: %v", err)
	}

	// Styled search output
	stdout.Reset()
	if err := app.Run(ctx, []string{"search", "polish"}); err != nil {
		t.Fatalf("search: %v", err)
	}
	searchOut := stdout.String()
	for _, want := range []string{"TYPE", "TITLE", "SNIPPET", "NOTE", "Release Checklist", "polish", "──"} {
		if !strings.Contains(searchOut, want) {
			t.Fatalf("expected %q in styled search output:\n%s", want, searchOut)
		}
	}

	// Styled focus list output
	stdout.Reset()
	if err := app.Run(ctx, []string{"focus", "list"}); err != nil {
		t.Fatalf("focus list: %v", err)
	}
	focusListOut := stdout.String()
	for _, want := range []string{"MODE", "MINUTES", "TASK", "25m", "CLI polish", "──"} {
		if !strings.Contains(focusListOut, want) {
			t.Fatalf("expected %q in styled focus list output:\n%s", want, focusListOut)
		}
	}

	// Styled focus stats card
	stdout.Reset()
	if err := app.Run(ctx, []string{"focus", "stats"}); err != nil {
		t.Fatalf("focus stats: %v", err)
	}
	focusStatsOut := stdout.String()
	for _, want := range []string{"Focus Stats", "LAST 7 DAYS", "Focus Sessions", "25 min"} {
		if !strings.Contains(focusStatsOut, want) {
			t.Fatalf("expected %q in styled focus stats output:\n%s", want, focusStatsOut)
		}
	}

	// Styled export --help
	stderr.Reset()
	if err := app.Run(ctx, []string{"export", "--help"}); err != nil {
		t.Fatalf("export --help: %v", err)
	}
	exportHelp := stderr.String()
	for _, want := range []string{"HIHUU", "FORMATS", "--output", "EXAMPLES"} {
		if !strings.Contains(exportHelp, want) {
			t.Fatalf("expected %q in styled export help:\n%s", want, exportHelp)
		}
	}
}

func TestQuickCapturePositionalAndInteractive(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newUITestApp(t, "", now)
	ctx := context.Background()

	// Positional note add
	if err := app.Run(ctx, []string{"note", "add", "Quick Note Idea", "--tags", "idea"}); err != nil {
		t.Fatalf("positional note add: %v", err)
	}
	if !strings.Contains(stdout.String(), "Quick Note Idea") {
		t.Fatalf("expected positional note title in output: %s", stdout.String())
	}

	// Positional habit add
	stdout.Reset()
	if err := app.Run(ctx, []string{"habit", "add", "Drink Water", "--target", "8", "--unit", "cups"}); err != nil {
		t.Fatalf("positional habit add: %v", err)
	}
	if !strings.Contains(stdout.String(), "Drink Water") {
		t.Fatalf("expected positional habit title in output: %s", stdout.String())
	}

	// Interactive prompt fallback when title omitted
	interactive := true
	app.Interactive = &interactive
	app.promptTextFn = func(title, _, _ string, _ bool) (string, error) {
		if strings.Contains(title, "Note") {
			return "Prompted Note", nil
		}
		return "Prompted Habit", nil
	}

	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "add"}); err != nil {
		t.Fatalf("interactive note add: %v", err)
	}
	if !strings.Contains(stdout.String(), "Prompted Note") {
		t.Fatalf("expected prompted note title in output: %s", stdout.String())
	}

	stdout.Reset()
	if err := app.Run(ctx, []string{"habit", "add"}); err != nil {
		t.Fatalf("interactive habit add: %v", err)
	}
	if !strings.Contains(stdout.String(), "Prompted Habit") {
		t.Fatalf("expected prompted habit title in output: %s", stdout.String())
	}
}

func TestDoctorAndRemainingStyledCLI(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	app, stdout, stderr := newUITestApp(t, "", now)
	ctx := context.Background()

	// Seed local store
	if err := app.Run(ctx, []string{"note", "add", "Doctor Check Note"}); err != nil {
		t.Fatalf("note add: %v", err)
	}

	// hihuu doctor --offline
	stdout.Reset()
	if err := app.Run(ctx, []string{"doctor", "--offline"}); err != nil {
		t.Fatalf("doctor --offline: %v", err)
	}
	docOut := stdout.String()
	for _, want := range []string{"Hihuu Doctor", "CLI", "Config", "Local Store", "skipped (--offline)"} {
		if !strings.Contains(docOut, want) {
			t.Fatalf("expected %q in doctor output:\n%s", want, docOut)
		}
	}

	// hihuu --json doctor --offline
	stdout.Reset()
	if err := app.Run(ctx, []string{"--json", "doctor", "--offline"}); err != nil {
		t.Fatalf("json doctor --offline: %v", err)
	}
	if !strings.Contains(stdout.String(), `"checks"`) {
		t.Fatalf("expected JSON checks in doctor output: %s", stdout.String())
	}

	// Styled help for today and tui
	stderr.Reset()
	if err := app.Run(ctx, []string{"today", "--help"}); err != nil {
		t.Fatalf("today --help: %v", err)
	}
	for _, want := range []string{"HIHUU", "--no-todos", "--date"} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("expected %q in today --help:\n%s", want, stderr.String())
		}
	}

	stderr.Reset()
	if err := app.Run(ctx, []string{"tui", "--help"}); err != nil {
		t.Fatalf("tui --help: %v", err)
	}
	for _, want := range []string{"HIHUU", "--tab", "--offline"} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("expected %q in tui --help:\n%s", want, stderr.String())
		}
	}
}

func TestStdinPipingUpdateCheckAndCalendarHelp(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	app, stdout, stderr := newUITestApp(t, "", now)
	ctx := context.Background()

	// Stdin piping into note add
	app.Stdin = strings.NewReader("Piped meeting notes line 1\nline 2\n")
	if err := app.Run(ctx, []string{"note", "add", "Piped Note"}); err != nil {
		t.Fatalf("piped note add: %v", err)
	}
	p, err := app.Data.Load()
	if err != nil || len(p.Notes) != 1 || !strings.Contains(p.Notes[0].Content, "Piped meeting notes") {
		t.Fatalf("expected piped note content saved, got %+v (err=%v)", p.Notes, err)
	}

	// Stdin piping into journal today
	app.Stdin = strings.NewReader("Piped journal reflection")
	if err := app.Run(ctx, []string{"journal", "today", "--title", "Piped Day"}); err != nil {
		t.Fatalf("piped journal today: %v", err)
	}
	p, _ = app.Data.Load()
	if len(p.Journals) != 1 || p.Journals[0].Content != "Piped journal reflection" {
		t.Fatalf("expected piped journal content saved, got %+v", p.Journals)
	}

	// hihuu update against mock GitHub Releases endpoint
	relSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v9.9.9",
			"html_url": "https://github.com/perdidev/hihuu-cli/releases/tag/v9.9.9",
		})
	}))
	defer relSrv.Close()
	app.Version = "v0.1.0"
	app.ReleaseAPIURL = relSrv.URL

	stdout.Reset()
	if err := app.Run(ctx, []string{"update"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	for _, want := range []string{"UPDATE AVAILABLE", "v0.1.0", "v9.9.9", "go install"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected %q in update output:\n%s", want, stdout.String())
		}
	}

	// hihuu version --check delegates to update check
	stdout.Reset()
	if err := app.Run(ctx, []string{"version", "--check"}); err != nil {
		t.Fatalf("version --check: %v", err)
	}
	if !strings.Contains(stdout.String(), "v9.9.9") {
		t.Fatalf("expected v9.9.9 in version --check output:\n%s", stdout.String())
	}

	// Styled cal --help
	stderr.Reset()
	if err := app.Run(ctx, []string{"cal", "--help"}); err != nil {
		t.Fatalf("cal --help: %v", err)
	}
	for _, want := range []string{"HIHUU", "today", "week", "--days"} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("expected %q in cal --help:\n%s", want, stderr.String())
		}
	}
}

func TestReviewImportRestoreAndDesktopNotify(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	app, stdout, _ := newUITestApp(t, "", now)
	ctx := context.Background()

	// Seed habit + check-in + focus + journal
	if err := app.Run(ctx, []string{"habit", "add", "Walk 5k"}); err != nil {
		t.Fatalf("habit add: %v", err)
	}
	p, _ := app.Data.Load()
	if err := app.Run(ctx, []string{"habit", "check", p.Habits[0].ID}); err != nil {
		t.Fatalf("habit check: %v", err)
	}
	if err := app.Run(ctx, []string{"focus", "log", "--minutes", "30", "--task", "Deep Work"}); err != nil {
		t.Fatalf("focus log: %v", err)
	}
	if err := app.Run(ctx, []string{"journal", "today", "--title", "Good Day", "--content", "Finished sprint", "--mood", "great"}); err != nil {
		t.Fatalf("journal today: %v", err)
	}

	// hihuu review
	stdout.Reset()
	if err := app.Run(ctx, []string{"review"}); err != nil {
		t.Fatalf("review: %v", err)
	}
	for _, want := range []string{"Productivity Review", "Habits", "Focus", "30m", "Daily trend", "great:1"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("expected %q in review output:\n%s", want, stdout.String())
		}
	}

	// hihuu import md (Obsidian-style note + dated journal)
	vaultDir := t.TempDir()
	noteMD := "---\ntitle: Architecture Notes\ntags: [go, cli]\npinned: true\n---\nDesign overview\n- [ ] Write docs\n- [x] Ship binary\n"
	journalMD := "---\ndate: 2026-12-25\nmood: good\n---\n# Holiday Reflection\nRelaxing day.\n"
	if err := os.WriteFile(filepath.Join(vaultDir, "arch.md"), []byte(noteMD), 0o600); err != nil {
		t.Fatalf("write note md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(vaultDir, "2026-12-25.md"), []byte(journalMD), 0o600); err != nil {
		t.Fatalf("write journal md: %v", err)
	}

	stdout.Reset()
	if err := app.Run(ctx, []string{"import", "md", vaultDir, "--tag", "obsidian"}); err != nil {
		t.Fatalf("import md: %v", err)
	}
	if !strings.Contains(stdout.String(), "Markdown Import") {
		t.Fatalf("unexpected import output:\n%s", stdout.String())
	}
	p, _ = app.Data.Load()
	if len(p.Notes) != 1 || p.Notes[0].Title != "Architecture Notes" || len(p.Notes[0].Checklist.Value) != 2 {
		t.Fatalf("unexpected imported note: %+v", p.Notes)
	}
	if len(p.Journals) != 2 {
		t.Fatalf("expected 2 journals after import, got %d", len(p.Journals))
	}

	// Trash & restore note
	noteID := p.Notes[0].ID
	if err := app.Run(ctx, []string{"note", "delete", noteID}); err != nil {
		t.Fatalf("note delete: %v", err)
	}
	stdout.Reset()
	if err := app.Run(ctx, []string{"note", "restore", noteID}); err != nil {
		t.Fatalf("note restore: %v", err)
	}
	if !strings.Contains(stdout.String(), "Restored note") {
		t.Fatalf("unexpected note restore output: %s", stdout.String())
	}

	// Desktop notification hook on focus start
	var notifTitle, notifBody string
	origNotify := desktopNotifyFn
	desktopNotifyFn = func(title, body string) {
		notifTitle = title
		notifBody = body
	}
	defer func() { desktopNotifyFn = origNotify }()
	app.TickInterval = time.Millisecond
	if err := app.Run(ctx, []string{"focus", "start", "--minutes", "1", "--task", "Ship v1", "--no-save"}); err != nil {
		t.Fatalf("focus start: %v", err)
	}
	if notifTitle != "Hihuu Focus Complete" || !strings.Contains(notifBody, "Ship v1") {
		t.Fatalf("expected desktop notification fired, got title=%q body=%q", notifTitle, notifBody)
	}
}

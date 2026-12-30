package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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

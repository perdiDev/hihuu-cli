package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/config"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func TestSyncPullAndPushNativeFocusSessions(t *testing.T) {
	var pushedSessions int
	now := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	deletedAt := now.Unix()
	taskTitle := "Deep work"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/notes":
			_ = json.NewEncoder(w).Encode(map[string]any{"notes": []any{}, "serverTime": now.Unix()})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/journals":
			_ = json.NewEncoder(w).Encode(map[string]any{"entries": []any{}, "serverTime": now.Unix()})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habits":
			_ = json.NewEncoder(w).Encode(map[string]any{"habits": []any{}, "serverTime": now.Unix()})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habit-logs":
			_ = json.NewEncoder(w).Encode(map[string]any{"logs": []any{}, "serverTime": now.Unix()})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/journal-templates":
			_ = json.NewEncoder(w).Encode(map[string]any{"templates": []any{}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/focus-sessions":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sessions": []map[string]any{
					{
						"id":              "focus-new",
						"taskTitle":       taskTitle,
						"durationMinutes": 25,
						"mode":            "focus",
						"completedAt":     now.Format(time.RFC3339),
						"createdAt":       now.Unix(),
						"updatedAt":       now.Unix(),
					},
					{
						"id":              "focus-del",
						"durationMinutes": 15,
						"mode":            "focus",
						"completedAt":     now.Format(time.RFC3339),
						"deletedAt":       deletedAt,
						"createdAt":       now.Unix(),
						"updatedAt":       now.Unix(),
					},
				},
				"serverTime": now.Unix(),
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/focus-sessions":
			pushedSessions++
			_ = json.NewEncoder(w).Encode(map[string]any{"session": map[string]any{"id": "focus-new"}})
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	ds := &store.LocalStore{Dir: filepath.Join(dir, "hihuu")}
	initial := &model.BackupPayload{
		App:     model.BackupAppID,
		Version: model.BackupFormatVersion,
		FocusSessions: []model.FocusSession{
			{ID: "focus-del", DurationMinutes: 15, Mode: model.FocusModeFocus, CompletedAt: model.FlexTime{Time: now}},
		},
	}
	if _, _, err := ds.Save(initial, now); err != nil {
		t.Fatalf("save initial store: %v", err)
	}

	cfgStore := &config.Store{Dir: dir}
	if err := cfgStore.SaveCredentials(config.Credentials{
		SessionToken: "hhu_test_token",
		UserID:       "user-1",
	}); err != nil {
		t.Fatalf("save credentials: %v", err)
	}

	var stdout, stderr bytes.Buffer
	app := &App{
		Version: "test",
		Stdout:  &stdout,
		Stderr:  &stderr,
		Store:   cfgStore,
		Now:     func() time.Time { return now },
		NewClient: func(baseURL, token string) *client.Client {
			return client.New(srv.URL, client.WithToken(token))
		},
	}

	if err := app.Run(context.Background(), []string{"sync", "pull", "--native"}); err != nil {
		t.Fatalf("sync pull --native failed: %v stderr=%s", err, stderr.String())
	}

	loaded, err := ds.Load()
	if err != nil {
		t.Fatalf("load store: %v", err)
	}
	if len(loaded.FocusSessions) != 1 || loaded.FocusSessions[0].ID != "focus-new" {
		t.Fatalf("expected only focus-new after tombstone delete, got %+v", loaded.FocusSessions)
	}

	stdout.Reset()
	stderr.Reset()
	if err := app.Run(context.Background(), []string{"sync", "push", "--native"}); err != nil {
		t.Fatalf("sync push --native failed: %v stderr=%s", err, stderr.String())
	}
	if pushedSessions != 1 {
		t.Fatalf("expected 1 pushed focus session, got %d", pushedSessions)
	}
}

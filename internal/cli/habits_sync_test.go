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

func TestSyncPullAndPushNativeHabits(t *testing.T) {
	var pushedHabits, pushedLogs int
	now := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	deletedAt := now.Unix()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habits":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"habits": []map[string]any{
					{
						"id":          "hab-new",
						"title":       "Drink Water",
						"targetCount": 8,
						"stepSize":    1,
						"unit":        "cups",
						"createdAt":   now.Unix(),
						"updatedAt":   now.Unix(),
					},
					{
						"id":        "hab-del",
						"deletedAt": deletedAt,
						"createdAt": now.Unix(),
						"updatedAt": now.Unix(),
					},
				},
				"serverTime": now.Unix(),
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habit-logs":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"logs": []map[string]any{
					{
						"id":             "hab-new_2026-12-30",
						"habitId":        "hab-new",
						"dateKey":        "2026-12-30",
						"completedCount": 8,
						"isCompleted":    true,
						"note":           "Hydrated",
					},
				},
				"serverTime": now.Unix(),
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/notes":
			_ = json.NewEncoder(w).Encode(map[string]any{"notes": []any{}, "serverTime": now.Unix()})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/journals":
			_ = json.NewEncoder(w).Encode(map[string]any{"entries": []any{}, "serverTime": now.Unix()})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/journal-templates":
			_ = json.NewEncoder(w).Encode(map[string]any{"templates": []any{}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/focus-sessions":
			_ = json.NewEncoder(w).Encode(map[string]any{"sessions": []any{}, "serverTime": now.Unix()})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/habits/hab-new":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "NOT_FOUND", "message": "not found"}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/habits":
			pushedHabits++
			_ = json.NewEncoder(w).Encode(map[string]any{"habit": map[string]any{"id": "hab-new"}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/habit-logs":
			pushedLogs++
			_ = json.NewEncoder(w).Encode(map[string]any{"log": map[string]any{"id": "hab-new_2026-12-30"}})
		default:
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
		Habits: []model.Habit{
			{ID: "hab-del", Title: "Old Habit", TargetCount: 1, StepSize: 1},
		},
		HabitLogs: []model.HabitLog{
			{ID: "hab-del_2026-12-29", HabitID: "hab-del", DateKey: "2026-12-29", CompletedCount: 1, IsCompleted: true},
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
		t.Fatalf("load store after pull: %v", err)
	}
	if len(loaded.Habits) != 1 || loaded.Habits[0].ID != "hab-new" {
		t.Fatalf("expected only hab-new after pull, got %+v", loaded.Habits)
	}
	if len(loaded.HabitLogs) != 1 || loaded.HabitLogs[0].ID != "hab-new_2026-12-30" {
		t.Fatalf("expected only hab-new log after pull (cascade delete), got %+v", loaded.HabitLogs)
	}

	if err := app.Run(context.Background(), []string{"sync", "push", "--native"}); err != nil {
		t.Fatalf("sync push --native failed: %v stderr=%s", err, stderr.String())
	}
	if pushedHabits != 1 || pushedLogs != 1 {
		t.Fatalf("expected 1 pushed habit and 1 pushed log, got habits=%d logs=%d", pushedHabits, pushedLogs)
	}
}

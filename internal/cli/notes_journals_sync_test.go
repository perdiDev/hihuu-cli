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

func TestSyncPullAndPushNative(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1_767_000_100, 0).UTC()
	deletedAt := int64(1_767_000_050)

	var pushedNotes, pushedJournals int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/notes":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"serverTime": now.Unix(),
				"notes": []map[string]any{
					{"id": "n-remote", "title": "Remote Note", "content": "Hello", "color": "sage", "updatedAt": now.Unix(), "createdAt": now.Unix()},
					{"id": "n-old", "title": "Deleted", "deletedAt": deletedAt, "updatedAt": deletedAt},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/journals":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"serverTime": now.Unix(),
				"entries": []map[string]any{
					{"id": "j-remote", "dateKey": "2026-12-30", "title": "Remote Journal", "mood": "great", "updatedAt": now.Unix(), "createdAt": now.Unix()},
				},
			})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/notes/n-remote":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "not found"}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/notes":
			pushedNotes++
			_ = json.NewEncoder(w).Encode(map[string]any{"note": map[string]any{"id": "n-remote", "version": 1}})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/journals/j-remote":
			pushedJournals++
			_ = json.NewEncoder(w).Encode(map[string]any{"entry": map[string]any{"id": "j-remote", "version": 2}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habits":
			_ = json.NewEncoder(w).Encode(map[string]any{"habits": []any{}, "serverTime": now.Unix()})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habit-logs":
			_ = json.NewEncoder(w).Encode(map[string]any{"logs": []any{}, "serverTime": now.Unix()})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/journal-templates":
			_ = json.NewEncoder(w).Encode(map[string]any{"templates": []any{}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/focus-sessions":
			_ = json.NewEncoder(w).Encode(map[string]any{"sessions": []any{}, "serverTime": now.Unix()})
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfgStore := &config.Store{Dir: dir}
	if err := cfgStore.SaveCredentials(config.Credentials{
		SessionToken: "hhu_test_native",
		UserID:       "user-1",
	}); err != nil {
		t.Fatalf("save credentials: %v", err)
	}

	t.Setenv("XDG_DATA_HOME", dir)
	ds := &store.LocalStore{Dir: filepath.Join(dir, "hihuu")}
	seed := &model.BackupPayload{
		App:     model.BackupAppID,
		Version: model.BackupFormatVersion,
		Notes: []model.Note{
			{ID: "n-old", Title: "Will be deleted", UpdatedAt: model.FlexTime{Time: now.Add(-time.Hour)}},
		},
	}
	if _, _, err := ds.Save(seed, now); err != nil {
		t.Fatalf("seed store: %v", err)
	}

	var out, errBuf bytes.Buffer
	app := &App{
		Version: "test",
		Stdout:  &out,
		Stderr:  &errBuf,
		Store:   cfgStore,
		Now:     func() time.Time { return now },
		NewClient: func(baseURL, token string) *client.Client {
			return client.New(srv.URL, client.WithToken(token))
		},
	}

	if err := app.Run(context.Background(), []string{"sync", "pull", "--native"}); err != nil {
		t.Fatalf("sync pull --native failed: %v (stderr=%s)", err, errBuf.String())
	}

	loaded, err := ds.Load()
	if err != nil {
		t.Fatalf("load store after pull: %v", err)
	}
	if len(loaded.Notes) != 1 || loaded.Notes[0].ID != "n-remote" {
		t.Fatalf("expected only n-remote after tombstone delete, got %+v", loaded.Notes)
	}
	if len(loaded.Journals) != 1 || loaded.Journals[0].ID != "j-remote" || loaded.Journals[0].Mood != model.JournalMoodGreat {
		t.Fatalf("unexpected journals after pull: %+v", loaded.Journals)
	}

	out.Reset()
	errBuf.Reset()
	if err := app.Run(context.Background(), []string{"sync", "push", "--native"}); err != nil {
		t.Fatalf("sync push --native failed: %v (stderr=%s)", err, errBuf.String())
	}
	if pushedNotes != 1 || pushedJournals != 1 {
		t.Fatalf("expected 1 note created via fallback POST and 1 journal patched, got notes=%d journals=%d", pushedNotes, pushedJournals)
	}
}

func TestSyncPullNativePersistsUpdatedSinceCursors(t *testing.T) {
	dir := t.TempDir()
	const (
		noteTS     = int64(1_767_000_111)
		journalTS  = int64(1_767_000_222)
		templateTS = int64(1_767_000_333)
		habitTS    = int64(1_767_000_444)
		logTS      = int64(1_767_000_555)
		focusTS    = int64(1_767_000_666)
	)

	seenSince := map[string][]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		seenSince[r.URL.Path] = append(seenSince[r.URL.Path], r.URL.Query().Get("updatedSince"))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/notes":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"serverTime": noteTS,
				"notes": []map[string]any{
					{"id": "n-1", "title": "Note", "updatedAt": noteTS, "createdAt": noteTS},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/journals":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"serverTime": journalTS,
				"entries": []map[string]any{
					{"id": "j-1", "dateKey": "2026-12-30", "title": "Journal", "updatedAt": journalTS, "createdAt": journalTS},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/journal-templates":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"templates": []map[string]any{
					{"id": "tpl-1", "name": "Template", "updatedAt": templateTS, "createdAt": templateTS},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habits":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"serverTime": habitTS,
				"habits": []map[string]any{
					{"id": "h-1", "title": "Habit", "targetCount": 1, "stepSize": 1, "updatedAt": habitTS, "createdAt": habitTS},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habit-logs":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"serverTime": logTS,
				"logs": []map[string]any{
					{"id": "h-1_2026-12-30", "habitId": "h-1", "dateKey": "2026-12-30", "completedCount": 1, "isCompleted": true, "updatedAt": logTS, "createdAt": logTS},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/focus-sessions":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"serverTime": focusTS,
				"sessions": []map[string]any{
					{"id": "f-1", "durationMinutes": 25, "mode": "focus", "completedAt": "2026-12-30T10:00:00Z", "updatedAt": focusTS, "createdAt": focusTS},
				},
			})
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfgStore := &config.Store{Dir: dir}
	if err := cfgStore.SaveCredentials(config.Credentials{
		SessionToken: "hhu_test_cursors",
		UserID:       "user-1",
	}); err != nil {
		t.Fatalf("save credentials: %v", err)
	}

	t.Setenv("XDG_DATA_HOME", dir)
	ds := &store.LocalStore{Dir: filepath.Join(dir, "hihuu")}

	var out, errBuf bytes.Buffer
	app := &App{
		Version: "test",
		Stdout:  &out,
		Stderr:  &errBuf,
		Store:   cfgStore,
		Now:     func() time.Time { return time.Unix(focusTS, 0).UTC() },
		NewClient: func(baseURL, token string) *client.Client {
			return client.New(srv.URL, client.WithToken(token))
		},
	}

	if err := app.Run(context.Background(), []string{"sync", "pull", "--native"}); err != nil {
		t.Fatalf("first pull failed: %v (stderr=%s)", err, errBuf.String())
	}

	state, err := ds.LoadSyncState()
	if err != nil {
		t.Fatalf("load sync state: %v", err)
	}
	if state.Native.NotesUpdatedSince != noteTS ||
		state.Native.JournalsUpdatedSince != journalTS ||
		state.Native.JournalTemplatesUpdatedSince != templateTS ||
		state.Native.HabitsUpdatedSince != habitTS ||
		state.Native.HabitLogsUpdatedSince != logTS ||
		state.Native.FocusSessionsUpdatedSince != focusTS {
		t.Fatalf("unexpected persisted NativeCursors: %+v", state.Native)
	}

	out.Reset()
	errBuf.Reset()
	if err := app.Run(context.Background(), []string{"sync", "pull", "--native"}); err != nil {
		t.Fatalf("second pull failed: %v (stderr=%s)", err, errBuf.String())
	}

	want := map[string][2]string{
		"/v1/notes":             {"", "1767000111"},
		"/v1/journals":          {"", "1767000222"},
		"/v1/journal-templates": {"", "1767000333"},
		"/v1/habits":            {"", "1767000444"},
		"/v1/habit-logs":        {"", "1767000555"},
		"/v1/focus-sessions":    {"", "1767000666"},
	}
	for path, exp := range want {
		got := seenSince[path]
		if len(got) != 2 || got[0] != exp[0] || got[1] != exp[1] {
			t.Errorf("%s updatedSince mismatch: got %v, want [%q %q]", path, got, exp[0], exp[1])
		}
	}
}

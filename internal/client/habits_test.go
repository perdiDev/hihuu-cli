package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHabitsAndLogsClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hhu_test_token" {
			t.Fatalf("expected bearer token, got %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habits":
			_ = json.NewEncoder(w).Encode(BackendHabitsResponse{
				Habits:     []BackendHabit{{ID: "hab-1", Title: "Read", TargetCount: 20, StepSize: 5}},
				ServerTime: 1767000100,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/habits":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"habit": BackendHabit{ID: "hab-2", Title: "Meditate", TargetCount: 1, StepSize: 1},
			})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/habits/hab-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"habit": BackendHabit{ID: "hab-1", Title: "Read 30m", TargetCount: 30, StepSize: 5},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/habit-logs":
			_ = json.NewEncoder(w).Encode(BackendHabitLogsResponse{
				Logs:       []BackendHabitLog{{ID: "hab-1_2026-12-30", HabitID: "hab-1", DateKey: "2026-12-30", IsCompleted: true}},
				ServerTime: 1767000100,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/habit-logs":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"log": BackendHabitLog{ID: "hab-1_2026-12-30", HabitID: "hab-1", DateKey: "2026-12-30", CompletedCount: 20, IsCompleted: true},
			})
		case r.Method == http.MethodDelete && (r.URL.Path == "/v1/habits/hab-1" || r.URL.Path == "/v1/habit-logs/hab-1_2026-12-30"):
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := New(srv.URL, WithToken("hhu_test_token"))
	ctx := context.Background()

	habits, err := c.ListBackendHabits(ctx, ListHabitsOptions{IncludeDeleted: true})
	if err != nil || len(habits.Habits) != 1 || habits.Habits[0].ID != "hab-1" {
		t.Fatalf("unexpected ListBackendHabits result: %+v err=%v", habits, err)
	}
	created, err := c.CreateBackendHabit(ctx, map[string]any{"title": "Meditate"})
	if err != nil || created.ID != "hab-2" {
		t.Fatalf("unexpected CreateBackendHabit result: %+v err=%v", created, err)
	}
	updated, err := c.UpdateBackendHabit(ctx, "hab-1", map[string]any{"title": "Read 30m"})
	if err != nil || updated.Title != "Read 30m" {
		t.Fatalf("unexpected UpdateBackendHabit result: %+v err=%v", updated, err)
	}
	logs, err := c.ListBackendHabitLogs(ctx, ListHabitLogsOptions{HabitID: "hab-1", IncludeDeleted: true})
	if err != nil || len(logs.Logs) != 1 {
		t.Fatalf("unexpected ListBackendHabitLogs result: %+v err=%v", logs, err)
	}
	upsertedLog, err := c.UpsertBackendHabitLog(ctx, map[string]any{"habitId": "hab-1", "dateKey": "2026-12-30"})
	if err != nil || !upsertedLog.IsCompleted {
		t.Fatalf("unexpected UpsertBackendHabitLog result: %+v err=%v", upsertedLog, err)
	}
	if err := c.DeleteBackendHabitLog(ctx, "hab-1_2026-12-30"); err != nil {
		t.Fatalf("DeleteBackendHabitLog failed: %v", err)
	}
	if err := c.DeleteBackendHabit(ctx, "hab-1"); err != nil {
		t.Fatalf("DeleteBackendHabit failed: %v", err)
	}
}

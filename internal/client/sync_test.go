package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebSocketURL(t *testing.T) {
	cHTTPS := New("https://api.hihuu.app/")
	got, err := cHTTPS.WebSocketURL()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "wss://api.hihuu.app/v1/realtime" {
		t.Fatalf("got %q, want wss://api.hihuu.app/v1/realtime", got)
	}

	cHTTP := New("http://127.0.0.1:8787")
	got, err = cHTTP.WebSocketURL()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "ws://127.0.0.1:8787/v1/realtime" {
		t.Fatalf("got %q, want ws://127.0.0.1:8787/v1/realtime", got)
	}
}

func TestWorkspaceAndIntegrationEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hhu_test" {
			t.Errorf("missing bearer auth header on %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/integrations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"integrations": []map[string]any{
					{"userId": "u1", "provider": "google_tasks", "enabled": false, "updatedAt": 100},
				},
			})
		case "/v1/integrations/google_tasks":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"integration": map[string]any{
					"userId": "u1", "provider": "google_tasks", "enabled": true, "updatedAt": 101,
				},
			})
		case "/v1/integrations/google_tasks/sync":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"provider": "google_tasks", "synced": true, "pulled": 3, "deleted": 0, "syncedAt": 200,
			})
		case "/v1/tasks/lists":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"lists": []map[string]any{{"id": "list-1", "title": "My Tasks", "version": 1}},
			})
		case "/v1/tasks":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tasks": []map[string]any{{"id": "t1", "taskListId": "list-1", "title": "Buy milk", "status": "todo", "isCompleted": false}},
			})
		case "/v1/calendar/calendars":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"calendars": []map[string]any{{"id": "primary", "summary": "Personal", "isPrimary": true}},
			})
		case "/v1/calendar/events":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"events": []map[string]any{{"id": "e1", "calendarId": "primary", "title": "Standup"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := New(srv.URL, WithToken("hhu_test"))
	ctx := context.Background()

	ints, err := c.ListIntegrations(ctx)
	if err != nil || len(ints) != 1 || ints[0].Provider != "google_tasks" {
		t.Fatalf("ListIntegrations failed: ints=%v err=%v", ints, err)
	}
	updated, err := c.SetIntegrationEnabled(ctx, "google_tasks", true)
	if err != nil || !updated.Enabled {
		t.Fatalf("SetIntegrationEnabled failed: updated=%+v err=%v", updated, err)
	}
	res, err := c.SyncIntegration(ctx, "google_tasks", false)
	if err != nil || !res.Synced || res.Pulled != 3 {
		t.Fatalf("SyncIntegration failed: res=%+v err=%v", res, err)
	}
	lists, err := c.ListBackendTaskLists(ctx)
	if err != nil || len(lists) != 1 || lists[0].Title != "My Tasks" {
		t.Fatalf("ListBackendTaskLists failed: lists=%+v err=%v", lists, err)
	}
	tasks, err := c.ListBackendTasks(ctx, "list-1", false)
	if err != nil || len(tasks) != 1 || tasks[0].Title != "Buy milk" {
		t.Fatalf("ListBackendTasks failed: tasks=%+v err=%v", tasks, err)
	}
	cals, err := c.ListBackendCalendars(ctx)
	if err != nil || len(cals) != 1 || !cals[0].IsPrimary {
		t.Fatalf("ListBackendCalendars failed: cals=%+v err=%v", cals, err)
	}
	events, err := c.ListBackendCalendarEvents(ctx, "primary", "", "")
	if err != nil || len(events) != 1 || events[0].Title != "Standup" {
		t.Fatalf("ListBackendCalendarEvents failed: events=%+v err=%v", events, err)
	}
}

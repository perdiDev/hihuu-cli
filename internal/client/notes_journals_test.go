package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNotesAndJournalsClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hhu_test_token" {
			t.Errorf("missing auth header: %q", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/notes":
			if r.URL.Query().Get("updatedSince") != "100" || r.URL.Query().Get("includeDeleted") != "true" {
				t.Errorf("unexpected notes query: %s", r.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"serverTime": 200,
				"notes": []map[string]any{
					{"id": "n-1", "title": "Hello", "content": "World", "version": 2},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/notes":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"note": map[string]any{"id": "n-2", "title": "Created", "version": 1},
			})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/notes/n-2":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"note": map[string]any{"id": "n-2", "title": "Updated", "version": 2},
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/notes/n-2":
			if r.URL.Query().Get("expectedVersion") != "2" {
				t.Errorf("unexpected delete query: %s", r.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/journals":
			if r.URL.Query().Get("dateFrom") != "2026-12-01" || r.URL.Query().Get("dateTo") != "2026-12-31" {
				t.Errorf("unexpected journals query: %s", r.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"serverTime": 200,
				"entries": []map[string]any{
					{"id": "j-1", "dateKey": "2026-12-30", "title": "Today", "mood": "great", "version": 1},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/journals":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"entry": map[string]any{"id": "j-2", "dateKey": "2026-12-30", "title": "New", "version": 1},
			})
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(srv.URL, WithToken("hhu_test_token"))
	ctx := context.Background()

	since := int64(100)
	notesRes, err := c.ListBackendNotes(ctx, ListNotesOptions{UpdatedSince: &since, IncludeDeleted: true})
	if err != nil {
		t.Fatalf("ListBackendNotes failed: %v", err)
	}
	if len(notesRes.Notes) != 1 || notesRes.Notes[0].Title != "Hello" || notesRes.ServerTime != 200 {
		t.Fatalf("unexpected notes response: %+v", notesRes)
	}

	created, err := c.CreateBackendNote(ctx, map[string]any{"title": "Created"})
	if err != nil || created.ID != "n-2" {
		t.Fatalf("CreateBackendNote failed: %+v err=%v", created, err)
	}
	updated, err := c.UpdateBackendNote(ctx, "n-2", map[string]any{"title": "Updated", "expectedVersion": 1})
	if err != nil || updated.Title != "Updated" || updated.Version != 2 {
		t.Fatalf("UpdateBackendNote failed: %+v err=%v", updated, err)
	}
	ver := 2
	if err := c.DeleteBackendNote(ctx, "n-2", &ver); err != nil {
		t.Fatalf("DeleteBackendNote failed: %v", err)
	}

	journalsRes, err := c.ListBackendJournals(ctx, ListJournalsOptions{
		DateFrom: "2026-12-01",
		DateTo:   "2026-12-31",
	})
	if err != nil {
		t.Fatalf("ListBackendJournals failed: %v", err)
	}
	if len(journalsRes.Entries) != 1 || journalsRes.Entries[0].Mood != "great" {
		t.Fatalf("unexpected journals response: %+v", journalsRes)
	}

	entry, err := c.CreateBackendJournal(ctx, map[string]any{"dateKey": "2026-12-30", "title": "New"})
	if err != nil || entry.ID != "j-2" {
		t.Fatalf("CreateBackendJournal failed: %+v err=%v", entry, err)
	}
}

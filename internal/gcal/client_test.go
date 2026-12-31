package gcal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestListEventsParsesTimedAndAllDay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-123" {
			t.Fatalf("unexpected auth header: %q", r.Header.Get("Authorization"))
		}
		if r.URL.Path != "/calendars/primary/events" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{
				{
					"id":       "ev-1",
					"summary":  "Sprint Standup",
					"location": "Meet",
					"status":   "confirmed",
					"start":    map[string]string{"dateTime": "2026-12-31T09:00:00Z"},
					"end":      map[string]string{"dateTime": "2026-12-31T09:30:00Z"},
				},
				{
					"id":      "ev-2",
					"summary": "New Year's Eve",
					"status":  "confirmed",
					"start":   map[string]string{"date": "2026-12-31"},
					"end":     map[string]string{"date": "2027-01-01"},
				},
				{
					"id":      "ev-cancelled",
					"summary": "Cancelled Sync",
					"status":  "cancelled",
					"start":   map[string]string{"dateTime": "2026-12-31T11:00:00Z"},
				},
			},
		})
	}))
	defer srv.Close()

	c := New("tok-123", WithBaseURL(srv.URL))
	start := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	events, err := c.ListEvents(context.Background(), "primary", start, end)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 non-cancelled events, got %d", len(events))
	}
	if events[0].Summary != "Sprint Standup" || events[0].AllDay {
		t.Fatalf("unexpected first event: %+v", events[0])
	}
	if events[1].Summary != "New Year's Eve" || !events[1].AllDay || events[1].DateKey != "2026-12-31" {
		t.Fatalf("unexpected second event: %+v", events[1])
	}
}

package model_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/perdidev/hihuu-cli/internal/model"
)

func TestParseAndRoundTripHihuuAppBackupV3(t *testing.T) {
	// Representative payload matching hihuu-app's BackupService.exportBackupJson output.
	raw := []byte(`{
		"app": "hihuu",
		"version": 3,
		"exportedAt": "2026-12-29T21:00:00.123456",
		"notes": [
			{
				"id": "note-1",
				"user_id": "u1",
				"title": "CLI Design",
				"content": "Use Go for hihuu-cli",
				"checklist_json": "[{\"id\":\"c1\",\"text\":\"Models\",\"isDone\":true}]",
				"tags_json": "[\"go\",\"cli\"]",
				"color": "sage",
				"is_pinned": 1,
				"is_archived": 0,
				"is_trashed": 0,
				"is_locked": 0,
				"created_at": "2026-12-29T10:00:00.000",
				"updated_at": "2026-12-29T11:30:00Z"
			}
		],
		"focusSessions": [
			{
				"id": "fs-1",
				"user_id": "u1",
				"task_id": "task-1",
				"task_title": "Ship models",
				"duration_minutes": 25,
				"mode": "focus",
				"completed_at": "2026-12-29T12:00:00.000"
			}
		],
		"habits": [
			{
				"id": "hab-1",
				"user_id": "u1",
				"title": "Drink Water",
				"description": "Stay hydrated",
				"icon_key": "water",
				"color_hex": "#4F7CAC",
				"habit_type": "build",
				"frequency": "specificDays",
				"target_days_json": "[1,2,3,4,5]",
				"target_count": 2000,
				"unit": "ml",
				"step_size": 250,
				"category": "Health",
				"focus_duration_minutes": 0,
				"weekly_target": 0,
				"reminder_time": "09:00",
				"time_of_day": "morning",
				"is_archived": 0,
				"sort_order": 0,
				"created_at": "2026-12-01T07:00:00.000",
				"updated_at": "2026-12-29T07:00:00.000"
			}
		],
		"habitLogs": [
			{
				"id": "log-1",
				"habit_id": "hab-1",
				"user_id": "u1",
				"date_key": "2026-12-29",
				"completed_count": 1000,
				"is_completed": 0,
				"is_skipped": 0,
				"completed_at": null,
				"note": "halfway"
			}
		],
		"journalTemplates": [
			{
				"id": "tpl-1",
				"user_id": "u1",
				"name": "Refleksi Harian",
				"description": "Daily",
				"icon_key": "today",
				"color_hex": "#10B981",
				"sections_json": "[{\"id\":\"s1\",\"title\":\"Highlight\",\"hint\":\"...\"}]",
				"default_tags_json": "[\"harian\"]",
				"is_default": 1,
				"sort_order": 0,
				"created_at": "2026-12-01T00:00:00.000",
				"updated_at": "2026-12-01T00:00:00.000"
			}
		],
		"journals": [
			{
				"id": "j-1",
				"user_id": "u1",
				"date_key": "2026-12-29",
				"template_id": "tpl-1",
				"template_name": "Refleksi Harian",
				"title": "Good Day",
				"content": "Productive session",
				"sections_json": "[{\"id\":\"s1\",\"title\":\"Highlight\",\"hint\":\"...\",\"answer\":\"Built CLI models\"}]",
				"mood": "great",
				"tags_json": "[\"harian\"]",
				"color": "sky",
				"is_pinned": 1,
				"is_locked": 0,
				"is_trashed": 0,
				"created_at": "2026-12-29T20:00:00.000",
				"updated_at": "2026-12-29T20:30:00.000"
			}
		]
	}`)

	p, err := model.ParseBackup(raw)
	if err != nil {
		t.Fatalf("ParseBackup failed: %v", err)
	}
	if p.Notes[0].IsPinned != true {
		t.Fatalf("expected note.IsPinned=true")
	}
	if len(p.Notes[0].Checklist.Value) != 1 || !p.Notes[0].Checklist.Value[0].IsDone {
		t.Fatalf("unexpected checklist: %+v", p.Notes[0].Checklist.Value)
	}
	if len(p.Habits[0].TargetDays.Value) != 5 {
		t.Fatalf("unexpected habit target days: %+v", p.Habits[0].TargetDays.Value)
	}
	if p.JournalTemplates[0].IsDefault != true {
		t.Fatalf("expected template.IsDefault=true")
	}
	if p.Journals[0].Sections.Value[0].Answer != "Built CLI models" {
		t.Fatalf("unexpected journal section answer: %+v", p.Journals[0].Sections.Value)
	}

	req, err := model.NewUploadBackupRequest(p)
	if err != nil {
		t.Fatalf("NewUploadBackupRequest failed: %v", err)
	}
	if req.NotesCount != 1 || req.FocusSessionsCount != 1 || req.HabitsCount != 1 || req.JournalsCount != 1 {
		t.Fatalf("unexpected counts in upload request: %+v", req)
	}
	// Ensure IntBool and JSONString round-trip back to SQLite-compatible format.
	if !strings.Contains(req.Payload, `"is_pinned":1`) {
		t.Fatalf("expected is_pinned serialized as integer 1, got: %s", req.Payload)
	}
	if !strings.Contains(req.Payload, `"tags_json":"[\"go\",\"cli\"]"`) {
		t.Fatalf("expected tags_json serialized as JSON-encoded string, got: %s", req.Payload)
	}

	// Re-parse the re-serialized payload.
	if _, err := model.ParseBackup([]byte(req.Payload)); err != nil {
		t.Fatalf("round-trip ParseBackup failed: %v", err)
	}
}

func TestValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{
			name: "wrong app",
			raw:  `{"app":"other","version":3,"notes":[],"focusSessions":[]}`,
		},
		{
			name: "unsupported version",
			raw:  `{"app":"hihuu","version":99,"notes":[],"focusSessions":[]}`,
		},
		{
			name: "invalid note color",
			raw:  `{"app":"hihuu","version":3,"notes":[{"id":"n1","color":"neon"}],"focusSessions":[]}`,
		},
		{
			name: "invalid focus duration",
			raw:  `{"app":"hihuu","version":3,"notes":[],"focusSessions":[{"id":"f1","duration_minutes":0,"mode":"focus"}]}`,
		},
		{
			name: "invalid habit target day",
			raw:  `{"app":"hihuu","version":3,"notes":[],"focusSessions":[],"habits":[{"id":"h1","title":"X","target_count":1,"step_size":1,"target_days_json":"[8]"}]}`,
		},
		{
			name: "invalid habit log date_key",
			raw:  `{"app":"hihuu","version":3,"notes":[],"focusSessions":[],"habitLogs":[{"id":"l1","habit_id":"h1","date_key":"2026-13-40"}]}`,
		},
		{
			name: "invalid journal mood",
			raw:  `{"app":"hihuu","version":3,"notes":[],"focusSessions":[],"journals":[{"id":"j1","date_key":"2026-12-29","mood":"angry"}]}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := model.ParseBackup([]byte(tc.raw)); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}
}

func TestOversizedPayloadRejected(t *testing.T) {
	oversized := make([]byte, model.MaxBackupPayloadBytes+1)
	if _, err := model.ParseBackup(oversized); err == nil {
		t.Fatalf("expected error for oversized payload")
	}
}

func TestNoteDisplayTitle(t *testing.T) {
	n := model.Note{Title: "  My Note  ", Content: "Body"}
	if got := n.DisplayTitle(); got != "My Note" {
		t.Fatalf("got %q, want %q", got, "My Note")
	}
	n = model.Note{Content: "\n  First line\nSecond line"}
	if got := n.DisplayTitle(); got != "First line" {
		t.Fatalf("got %q, want %q", got, "First line")
	}
	n = model.Note{Checklist: model.JSONString[[]model.NoteChecklistItem]{Value: []model.NoteChecklistItem{{ID: "1", Text: "x"}}}}
	if got := n.DisplayTitle(); got != "Checklist" {
		t.Fatalf("got %q, want %q", got, "Checklist")
	}
	n = model.Note{}
	if got := n.DisplayTitle(); got != "Untitled note" {
		t.Fatalf("got %q, want %q", got, "Untitled note")
	}
}

func TestAuthModelsJSON(t *testing.T) {
	req := model.GoogleAuthRequest{
		ServerAuthCode: "code-123",
		RedirectURI:    "http://127.0.0.1:8085/callback",
		ClientType:     model.ClientTypeCLI,
		DeviceName:     "dev-laptop",
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if !strings.Contains(string(b), `"clientType":"cli"`) {
		t.Fatalf("expected clientType=cli, got %s", b)
	}
}

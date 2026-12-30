package model

import (
	"testing"
)

func TestParseAndComposeTaskNotesRoundTrip(t *testing.T) {
	in := TaskItem{
		Priority:            TaskPriorityHigh,
		Status:              TaskStatusInProgress,
		IsStarred:           true,
		RemindBeforeMinutes: 30,
		DueTime:             "14:30",
		RecurrenceRaw:       "every 1 week on Mon,Wed,Fri",
		Notes:               "Prepare slides for demo",
	}

	raw := ComposeTaskNotes(in)
	wantRaw := "[P1] [Status:doing] [S] [W:30]\n[Time:14.30]\n[Occurent:every 1 week on Mon,Wed,Fri]\nPrepare slides for demo"
	if raw != wantRaw {
		t.Fatalf("ComposeTaskNotes() =\n%q\nwant:\n%q", raw, wantRaw)
	}

	parsed := ParseTaskNotes(raw)
	if parsed.Priority != TaskPriorityHigh {
		t.Errorf("Priority = %v, want high", parsed.Priority)
	}
	if !parsed.HasStatus || parsed.Status != TaskStatusInProgress {
		t.Errorf("Status = (%v, %v), want (true, inProgress)", parsed.HasStatus, parsed.Status)
	}
	if !parsed.IsStarred || parsed.RemindBeforeMinutes != 30 {
		t.Errorf("Starred/Window = (%v, %d), want (true, 30)", parsed.IsStarred, parsed.RemindBeforeMinutes)
	}
	if parsed.DueTime != "14:30" {
		t.Errorf("DueTime = %q, want 14:30", parsed.DueTime)
	}
	if parsed.RecurrenceRaw != "every 1 week on Mon,Wed,Fri" {
		t.Errorf("RecurrenceRaw = %q", parsed.RecurrenceRaw)
	}
	if parsed.CleanNotes != "Prepare slides for demo" {
		t.Errorf("CleanNotes = %q", parsed.CleanNotes)
	}
}

func TestParseLegacyTaskTags(t *testing.T) {
	raw := "[P2] [T:09:15] [R:1,3,5] Standup meeting"
	parsed := ParseTaskNotes(raw)
	if parsed.Priority != TaskPriorityMedium {
		t.Errorf("Priority = %v, want medium", parsed.Priority)
	}
	if parsed.DueTime != "09:15" {
		t.Errorf("DueTime = %q, want 09:15", parsed.DueTime)
	}
	if parsed.RecurrenceRaw != "legacy:1,3,5" {
		t.Errorf("RecurrenceRaw = %q, want legacy:1,3,5", parsed.RecurrenceRaw)
	}
	if parsed.CleanNotes != "Standup meeting" {
		t.Errorf("CleanNotes = %q, want Standup meeting", parsed.CleanNotes)
	}
}

func TestBuildTaskHierarchy(t *testing.T) {
	flat := []TaskItem{
		{ID: "done", Title: "Done task", IsCompleted: true, Priority: TaskPriorityHigh},
		{ID: "low", Title: "Low task", Priority: TaskPriorityLow, Position: "2"},
		{ID: "high", Title: "High task", Priority: TaskPriorityHigh, Due: "2026-12-30", Position: "1"},
		{ID: "sub2", Title: "Sub 2", Parent: "high", Position: "2"},
		{ID: "sub1", Title: "Sub 1", Parent: "high", Position: "1"},
	}

	got := BuildTaskHierarchy(flat)
	if len(got) != 3 {
		t.Fatalf("len(roots) = %d, want 3", len(got))
	}
	if got[0].ID != "high" || got[1].ID != "low" || got[2].ID != "done" {
		t.Fatalf("order = [%s, %s, %s], want [high, low, done]", got[0].ID, got[1].ID, got[2].ID)
	}
	if len(got[0].Subtasks) != 2 || got[0].Subtasks[0].ID != "sub1" || got[0].Subtasks[1].ID != "sub2" {
		t.Fatalf("subtasks = %+v, want [sub1, sub2]", got[0].Subtasks)
	}
}

func TestNormalizeTaskTimeAndDue(t *testing.T) {
	if got, err := NormalizeTaskTime("09.05"); err != nil || got != "09:05" {
		t.Fatalf("NormalizeTaskTime(09.05) = (%q, %v)", got, err)
	}
	if _, err := NormalizeTaskTime("25:00"); err == nil {
		t.Fatal("expected error for invalid time")
	}
	due, err := FormatTaskDueRFC3339("2026-12-30")
	if err != nil || due != "2026-12-30T00:00:00Z" {
		t.Fatalf("FormatTaskDueRFC3339 = (%q, %v)", due, err)
	}
	if ExtractDateKey(due) != "2026-12-30" {
		t.Fatalf("ExtractDateKey(%q) != 2026-12-30", due)
	}
}

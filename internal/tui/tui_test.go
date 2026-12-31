package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func keyMsg(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func typeText(m Model, s string) Model {
	for _, r := range s {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	return m
}

func newTestModel(t *testing.T) (Model, *store.LocalStore) {
	t.Helper()
	ds := &store.LocalStore{Dir: t.TempDir()}
	now := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	m, err := NewModel(Options{
		Store:   ds,
		Version: "test",
		UserID:  "u1",
		Now:     func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	return next.(Model), ds
}

func TestParseTab(t *testing.T) {
	cases := map[string]Tab{
		"":        TabToday,
		"today":   TabToday,
		"notes":   TabNotes,
		"habits":  TabHabits,
		"focus":   TabFocus,
		"journal": TabJournal,
	}
	for in, want := range cases {
		got, err := ParseTab(in)
		if err != nil || got != want {
			t.Fatalf("ParseTab(%q) = (%v, %v), want %v", in, got, err, want)
		}
	}
	if _, err := ParseTab("invalid"); err == nil {
		t.Fatalf("expected error for invalid tab")
	}
}

func TestTabNavigationAndHelpOverlay(t *testing.T) {
	m, _ := newTestModel(t)

	for i, key := range []string{"1", "2", "3", "4", "5"} {
		next, _ := m.Update(keyMsg(key))
		m = next.(Model)
		if m.activeTab != Tab(i) {
			t.Fatalf("key %s: activeTab = %v, want %v", key, m.activeTab, Tab(i))
		}
		v := m.View()
		if !strings.Contains(v, "HIHUU") {
			t.Fatalf("View() missing header on tab %v", m.activeTab)
		}
	}

	// Help toggle
	next, _ := m.Update(keyMsg("?"))
	m = next.(Model)
	if !m.showHelp || !strings.Contains(m.View(), "Keyboard Shortcuts") {
		t.Fatalf("expected help overlay to open")
	}
	next, _ = m.Update(keyMsg("esc"))
	m = next.(Model)
	if m.showHelp {
		t.Fatalf("expected help overlay to close")
	}
}

func TestNotesWorkflow(t *testing.T) {
	m, ds := newTestModel(t)

	// Switch to Notes tab
	next, _ := m.Update(keyMsg("2"))
	m = next.(Model)

	// Open Add Note modal, enter title + body, submit
	next, _ = m.Update(keyMsg("n"))
	m = next.(Model)
	m = typeText(m, "Sprint Notes")
	next, _ = m.Update(keyMsg("tab"))
	m = next.(Model)
	m = typeText(m, "Ship interactive TUI")
	next, _ = m.Update(keyMsg("enter"))
	m = next.(Model)

	if len(m.visibleNotes()) != 1 || m.visibleNotes()[0].Title != "Sprint Notes" {
		t.Fatalf("expected 1 note after add, got %+v", m.visibleNotes())
	}

	// Pin note
	next, _ = m.Update(keyMsg("p"))
	m = next.(Model)
	if !bool(m.visibleNotes()[0].IsPinned) {
		t.Fatalf("expected note to be pinned")
	}

	// Filter non-matching then clear
	next, _ = m.Update(keyMsg("/"))
	m = next.(Model)
	m = typeText(m, "nomatch")
	next, _ = m.Update(keyMsg("enter"))
	m = next.(Model)
	if len(m.visibleNotes()) != 0 {
		t.Fatalf("expected 0 notes after filter")
	}
	next, _ = m.Update(keyMsg("esc"))
	m = next.(Model)
	if len(m.visibleNotes()) != 1 {
		t.Fatalf("expected 1 note after clearing filter")
	}

	// Delete (move to trash)
	next, _ = m.Update(keyMsg("d"))
	m = next.(Model)
	if len(m.visibleNotes()) != 0 {
		t.Fatalf("expected 0 visible notes after trash")
	}

	// Verify persisted to disk
	p, err := ds.Load()
	if err != nil || len(p.Notes) != 1 || !bool(p.Notes[0].IsTrashed) {
		t.Fatalf("unexpected persisted notes: %+v err=%v", p.Notes, err)
	}
}

func TestHabitsAndJournalWorkflow(t *testing.T) {
	m, ds := newTestModel(t)

	// Habits tab -> add habit -> check-in -> undo
	next, _ := m.Update(keyMsg("3"))
	m = next.(Model)
	next, _ = m.Update(keyMsg("n"))
	m = next.(Model)
	m = typeText(m, "Drink Water")
	next, _ = m.Update(keyMsg("enter"))
	m = next.(Model)

	if len(m.visibleHabits()) != 1 {
		t.Fatalf("expected 1 habit")
	}
	next, _ = m.Update(keyMsg(" "))
	m = next.(Model)
	if len(m.payload.HabitLogs) != 1 || !bool(m.payload.HabitLogs[0].IsCompleted) {
		t.Fatalf("expected completed habit log, got %+v", m.payload.HabitLogs)
	}
	next, _ = m.Update(keyMsg("u"))
	m = next.(Model)
	if len(m.payload.HabitLogs) != 0 {
		t.Fatalf("expected habit log removed on undo")
	}

	// Journal tab -> add entry
	next, _ = m.Update(keyMsg("5"))
	m = next.(Model)
	next, _ = m.Update(keyMsg("n"))
	m = next.(Model)
	m = typeText(m, "Evening Reflection")
	next, _ = m.Update(keyMsg("tab"))
	m = next.(Model)
	m = typeText(m, "Productive day")
	next, _ = m.Update(keyMsg("enter"))
	m = next.(Model)

	p, err := ds.Load()
	if err != nil || len(p.Journals) != 1 || p.Journals[0].Title != "Evening Reflection" {
		t.Fatalf("unexpected persisted journals: %+v err=%v", p.Journals, err)
	}
}

func TestFocusTimerWorkflow(t *testing.T) {
	m, ds := newTestModel(t)

	// Switch to Focus tab
	next, _ := m.Update(keyMsg("4"))
	m = next.(Model)

	// Switch mode focus -> shortBreak (5m)
	next, _ = m.Update(keyMsg("m"))
	m = next.(Model)
	if m.focusMode != model.FocusModeShortBreak || m.focusMinutes != 5 {
		t.Fatalf("expected shortBreak 5m, got %s %dm", m.focusMode, m.focusMinutes)
	}

	// Start timer, simulate final tick -> auto-saves session
	m.focusRemaining = 1
	next, cmd := m.Update(keyMsg(" "))
	m = next.(Model)
	if !m.focusRunning || cmd == nil {
		t.Fatalf("expected timer running with tick cmd")
	}

	next, _ = m.Update(focusTickMsg(time.Now()))
	m = next.(Model)
	if m.focusRunning {
		t.Fatalf("expected timer stopped on completion")
	}

	p, err := ds.Load()
	if err != nil || len(p.FocusSessions) != 1 || p.FocusSessions[0].DurationMinutes != 5 {
		t.Fatalf("expected 1 saved 5m focus session, got %+v err=%v", p.FocusSessions, err)
	}
}

func TestFooterPinnedToBottom(t *testing.T) {
	m, _ := newTestModel(t)
	const targetHeight = 40
	next, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: targetHeight})
	m = next.(Model)

	assertPinned := func(label string, view string) {
		t.Helper()
		lines := strings.Split(view, "\n")
		if len(lines) != targetHeight {
			t.Fatalf("%s: got %d lines, want %d", label, len(lines), targetHeight)
		}
		if !strings.Contains(lines[len(lines)-1], "q: quit") {
			t.Fatalf("%s: expected footer on last line, got %q", label, lines[len(lines)-1])
		}
	}

	for _, key := range []string{"1", "2", "3", "4", "5"} {
		next, _ = m.Update(keyMsg(key))
		m = next.(Model)
		assertPinned("tab "+key, m.View())
	}

	// Help overlay
	next, _ = m.Update(keyMsg("?"))
	m = next.(Model)
	assertPinned("help overlay", m.View())
	next, _ = m.Update(keyMsg("esc"))
	m = next.(Model)

	// Modal overlay
	next, _ = m.Update(keyMsg("2"))
	m = next.(Model)
	next, _ = m.Update(keyMsg("n"))
	m = next.(Model)
	assertPinned("modal overlay", m.View())
}

package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/perdidev/hihuu-cli/internal/gcal"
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
	case "ctrl+w":
		return tea.KeyMsg{Type: tea.KeyCtrlW}
	case "ctrl+d":
		return tea.KeyMsg{Type: tea.KeyCtrlD}
	case "ctrl+u":
		return tea.KeyMsg{Type: tea.KeyCtrlU}
	case "ctrl+f":
		return tea.KeyMsg{Type: tea.KeyCtrlF}
	case "ctrl+b":
		return tea.KeyMsg{Type: tea.KeyCtrlB}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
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

func sendKeys(m Model, keys ...string) Model {
	for _, k := range keys {
		next, _ := m.Update(keyMsg(k))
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

	for i := 0; i < len(tabNames); i++ {
		m = sendKeys(m, fmt.Sprintf("%d", i+1), "g", "t")
		if m.activeTab != Tab(i) {
			t.Fatalf("%dgt: activeTab = %v, want %v", i+1, m.activeTab, Tab(i))
		}
		v := m.View()
		if !strings.Contains(v, "HIHUU") {
			t.Fatalf("View() missing header on tab %v", m.activeTab)
		}
	}

	// gt / gT cycling
	m = sendKeys(m, "g", "t")
	if m.activeTab != TabToday {
		t.Fatalf("gt wrap: got %v, want TabToday", m.activeTab)
	}
	m = sendKeys(m, "g", "T")
	if m.activeTab != TabJournal {
		t.Fatalf("gT wrap: got %v, want TabJournal", m.activeTab)
	}

	// Help toggle & scroll
	m = sendKeys(m, "?")
	if !m.showHelp || !strings.Contains(m.View(), "Keyboard Shortcuts") {
		t.Fatalf("expected help overlay to open")
	}
	m = sendKeys(m, "3", "j")
	if m.helpScroll != 3 {
		t.Fatalf("expected helpScroll=3, got %d", m.helpScroll)
	}
	m = sendKeys(m, "g", "g")
	if m.helpScroll != 0 {
		t.Fatalf("expected helpScroll=0 after gg, got %d", m.helpScroll)
	}
	m = sendKeys(m, "esc")
	if m.showHelp {
		t.Fatalf("expected help overlay to close")
	}
}

func TestNotesWorkflow(t *testing.T) {
	m, ds := newTestModel(t)

	// Switch to Notes tab via 5gt
	m = sendKeys(m, "5", "g", "t")

	// Open Add Note modal with 'o', enter title + body, submit
	m = sendKeys(m, "o")
	if m.mode != modeInsert {
		t.Fatalf("expected INSERT mode in modal, got %v", m.mode)
	}
	m = typeText(m, "Sprint Notes")
	m = sendKeys(m, "tab")
	m = typeText(m, "Ship interactive TUI")
	m = sendKeys(m, "enter")

	if len(m.visibleNotes()) != 1 || m.visibleNotes()[0].Title != "Sprint Notes" {
		t.Fatalf("expected 1 note after add, got %+v", m.visibleNotes())
	}

	// Edit note with 'e'
	m = sendKeys(m, "e")
	m = sendKeys(m, "ctrl+u")
	m = typeText(m, "Sprint Notes v2")
	m = sendKeys(m, "enter")
	if m.visibleNotes()[0].Title != "Sprint Notes v2" {
		t.Fatalf("expected edited title, got %q", m.visibleNotes()[0].Title)
	}

	// Yank note with yy
	m = sendKeys(m, "y", "y")
	if !strings.Contains(m.yankRegister, "Sprint Notes v2") {
		t.Fatalf("expected yank register populated, got %q", m.yankRegister)
	}

	// Pin note
	m = sendKeys(m, "p")
	if !bool(m.visibleNotes()[0].IsPinned) {
		t.Fatalf("expected note to be pinned")
	}

	// Inline search '/' non-matching then clear with Esc
	m = sendKeys(m, "/")
	if m.mode != modeSearch {
		t.Fatalf("expected SEARCH mode, got %v", m.mode)
	}
	m = typeText(m, "nomatch")
	m = sendKeys(m, "enter")
	if len(m.visibleNotes()) != 0 {
		t.Fatalf("expected 0 notes after filter")
	}
	m = sendKeys(m, "esc")
	if len(m.visibleNotes()) != 1 {
		t.Fatalf("expected 1 note after clearing filter")
	}

	// Delete (move to trash) with dd, then undo with u, then dd again
	m = sendKeys(m, "d", "d")
	if len(m.visibleNotes()) != 0 {
		t.Fatalf("expected 0 visible notes after dd")
	}
	m = sendKeys(m, "u")
	if len(m.visibleNotes()) != 1 {
		t.Fatalf("expected note restored after u")
	}
	m = sendKeys(m, "d", "d")
	if len(m.visibleNotes()) != 0 {
		t.Fatalf("expected 0 visible notes after second dd")
	}

	// Verify persisted to disk
	p, err := ds.Load()
	if err != nil || len(p.Notes) != 1 || !bool(p.Notes[0].IsTrashed) {
		t.Fatalf("unexpected persisted notes: %+v err=%v", p.Notes, err)
	}
}

func TestHabitsAndJournalWorkflow(t *testing.T) {
	m, ds := newTestModel(t)

	// Habits tab via :3 -> add habit with 'o' -> check-in with 'x' -> undo with 'u'
	m = sendKeys(m, ":")
	m = typeText(m, "3")
	m = sendKeys(m, "enter")
	if m.activeTab != TabHabits {
		t.Fatalf("expected TabHabits after :3, got %v", m.activeTab)
	}

	m = sendKeys(m, "o")
	m = typeText(m, "Drink Water")
	m = sendKeys(m, "enter")

	if len(m.visibleHabits()) != 1 {
		t.Fatalf("expected 1 habit")
	}
	m = sendKeys(m, "x")
	if len(m.payload.HabitLogs) != 1 || !bool(m.payload.HabitLogs[0].IsCompleted) {
		t.Fatalf("expected completed habit log, got %+v", m.payload.HabitLogs)
	}
	m = sendKeys(m, "u")
	if len(m.payload.HabitLogs) != 0 {
		t.Fatalf("expected habit log removed on undo")
	}

	// Journal tab via :tab journal -> add entry with 'o'
	m = sendKeys(m, ":")
	m = typeText(m, "tab journal")
	m = sendKeys(m, "enter")
	if m.activeTab != TabJournal {
		t.Fatalf("expected TabJournal, got %v", m.activeTab)
	}

	m = sendKeys(m, "o")
	m = typeText(m, "Evening Reflection")
	m = sendKeys(m, "tab")
	m = typeText(m, "Productive day")
	m = sendKeys(m, "enter")

	p, err := ds.Load()
	if err != nil || len(p.Journals) != 1 || p.Journals[0].Title != "Evening Reflection" {
		t.Fatalf("unexpected persisted journals: %+v err=%v", p.Journals, err)
	}
}

func TestFocusTimerWorkflow(t *testing.T) {
	m, ds := newTestModel(t)

	// Switch to Focus tab via 4gt
	m = sendKeys(m, "4", "g", "t")

	// Count prefix with + (e.g. 2+ adds 10m -> 35m)
	m = sendKeys(m, "2", "+")
	if m.focusMinutes != 35 {
		t.Fatalf("expected 35m after 2+, got %dm", m.focusMinutes)
	}

	// Switch mode focus -> shortBreak (5m)
	m = sendKeys(m, "m")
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

func TestVimMotionsSearchAndSplits(t *testing.T) {
	m, _ := newTestModel(t)
	now := m.now().UTC()

	for i := 0; i < 6; i++ {
		m.payload.Notes = append(m.payload.Notes, model.Note{
			ID:        fmt.Sprintf("n-%d", i),
			Title:     fmt.Sprintf("Topic %d", i),
			Content:   "line1\nline2\nline3\nline4\nline5",
			CreatedAt: model.FlexTime{Time: now.Add(time.Duration(i) * time.Minute)},
			UpdatedAt: model.FlexTime{Time: now.Add(time.Duration(i) * time.Minute)},
		})
	}

	m = sendKeys(m, "5", "g", "t")

	// Count prefix motion: 3j -> cursor 3, 2k -> cursor 1, G -> cursor 5, gg -> cursor 0, 4G -> cursor 3
	m = sendKeys(m, "3", "j")
	if m.noteCursor != 3 {
		t.Fatalf("3j: got cursor %d, want 3", m.noteCursor)
	}
	m = sendKeys(m, "2", "k")
	if m.noteCursor != 1 {
		t.Fatalf("2k: got cursor %d, want 1", m.noteCursor)
	}
	m = sendKeys(m, "G")
	if m.noteCursor != 5 {
		t.Fatalf("G: got cursor %d, want 5", m.noteCursor)
	}
	m = sendKeys(m, "g", "g")
	if m.noteCursor != 0 {
		t.Fatalf("gg: got cursor %d, want 0", m.noteCursor)
	}
	m = sendKeys(m, "4", "G")
	if m.noteCursor != 3 {
		t.Fatalf("4G: got cursor %d, want 3", m.noteCursor)
	}

	// Split pane navigation: Ctrl+w l -> detail pane, 2j scrolls detail, Ctrl+w w -> back to list
	m = sendKeys(m, "ctrl+w", "l")
	if m.activePane != paneDetail {
		t.Fatalf("expected paneDetail after Ctrl+w l")
	}
	m = sendKeys(m, "2", "j")
	if m.detailScroll != 2 {
		t.Fatalf("expected detailScroll=2, got %d", m.detailScroll)
	}
	m = sendKeys(m, "ctrl+w", "w")
	if m.activePane != paneList {
		t.Fatalf("expected paneList after Ctrl+w w")
	}

	// Search with / then n / N cycling and :noh clearing
	m = sendKeys(m, "/")
	m = typeText(m, "Topic")
	m = sendKeys(m, "enter")
	if m.noteCursor != 0 {
		t.Fatalf("expected cursor reset to 0 after search")
	}
	m = sendKeys(m, "n")
	if m.noteCursor != 1 {
		t.Fatalf("n: got cursor %d, want 1", m.noteCursor)
	}
	m = sendKeys(m, "2", "n")
	if m.noteCursor != 3 {
		t.Fatalf("2n: got cursor %d, want 3", m.noteCursor)
	}
	m = sendKeys(m, "N")
	if m.noteCursor != 2 {
		t.Fatalf("N: got cursor %d, want 2", m.noteCursor)
	}
	m = sendKeys(m, ":")
	m = typeText(m, "noh")
	m = sendKeys(m, "enter")
	if m.filter != "" {
		t.Fatalf("expected filter cleared after :noh, got %q", m.filter)
	}
}

func TestFooterPinnedToBottom(t *testing.T) {
	m, _ := newTestModel(t)
	const targetHeight = 40
	next, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: targetHeight})
	m = next.(Model)

	assertPinned := func(label string, view string, substr string) {
		t.Helper()
		lines := strings.Split(view, "\n")
		if len(lines) != targetHeight {
			t.Fatalf("%s: got %d lines, want %d", label, len(lines), targetHeight)
		}
		if !strings.Contains(lines[len(lines)-1], substr) {
			t.Fatalf("%s: expected %q on last line, got %q", label, substr, lines[len(lines)-1])
		}
	}

	for i := 1; i <= len(tabNames); i++ {
		m = sendKeys(m, fmt.Sprintf("%d", i), "g", "t")
		assertPinned(fmt.Sprintf("tab %d", i), m.View(), "NORMAL")
	}

	// Command bar pinned at bottom
	m = sendKeys(m, ":")
	assertPinned("command bar", m.View(), "COMMAND")
	m = sendKeys(m, "esc")

	// Search bar pinned at bottom
	m = sendKeys(m, "5", "g", "t", "/")
	assertPinned("search bar", m.View(), "SEARCH")
	m = sendKeys(m, "esc")

	// Help overlay pinned at bottom
	m = sendKeys(m, "?")
	assertPinned("help overlay", m.View(), "NORMAL")
	m = sendKeys(m, "esc")

	// Modal overlay pinned at bottom
	m = sendKeys(m, "5", "g", "t", "o")
	assertPinned("modal overlay", m.View(), "INSERT")
}

func TestHeaderAuthBadge(t *testing.T) {
	ds := &store.LocalStore{Dir: t.TempDir()}
	now := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)

	offlineModel, err := NewModel(Options{
		Store:         ds,
		Version:       "test",
		Authenticated: false,
		Now:           func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewModel offline: %v", err)
	}
	if !strings.Contains(offlineModel.View(), "Offline") {
		t.Fatalf("expected Offline badge when not authenticated, got:\n%s", offlineModel.View())
	}

	onlineModel, err := NewModel(Options{
		Store:         ds,
		Version:       "test",
		Authenticated: true,
		Now:           func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewModel online: %v", err)
	}
	if !strings.Contains(onlineModel.View(), "Synced") {
		t.Fatalf("expected Synced badge when authenticated, got:\n%s", onlineModel.View())
	}
}

func TestNotesInteractiveChecklistAndSyncLoginTodos(t *testing.T) {
	ds := &store.LocalStore{Dir: t.TempDir()}
	now := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)

	pushed := false
	pulled := false
	toggledTodoID := ""

	m, err := NewModel(Options{
		Store:         ds,
		Version:       "test",
		UserID:        "u1",
		Authenticated: true,
		Now:           func() time.Time { return now },
		OnSyncPush: func(_ context.Context) error {
			pushed = true
			return nil
		},
		OnSyncPull: func(_ context.Context) error {
			pulled = true
			return nil
		},
		OnLoadTodos: func(_ context.Context) ([]model.TaskItem, string, error) {
			return []model.TaskItem{
				{ID: "t1", TaskListID: "l1", Title: "Ship TUI Todos", Priority: model.TaskPriorityHigh},
			}, "l1", nil
		},
		OnToggleTodo: func(_ context.Context, listID, taskID string, completed bool) error {
			toggledTodoID = taskID
			return nil
		},
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	m = next.(Model)

	// 1. Note checklist interactive toggle in detail pane
	m.payload.Notes = append(m.payload.Notes, model.Note{
		ID:    "n-check",
		Title: "Release Checklist",
		Checklist: model.JSONString[[]model.NoteChecklistItem]{
			Value: []model.NoteChecklistItem{
				{ID: "c1", Text: "Run tests", IsDone: false},
				{ID: "c2", Text: "Tag release", IsDone: false},
			},
		},
		CreatedAt: model.FlexTime{Time: now},
		UpdatedAt: model.FlexTime{Time: now},
	})
	m = sendKeys(m, "5", "g", "t", "ctrl+w", "l", "j", "x")
	if !m.payload.Notes[0].Checklist.Value[1].IsDone {
		t.Fatalf("expected second checklist item toggled done")
	}

	// 2. Manual :sync command
	m = sendKeys(m, ":")
	m = typeText(m, "sync")
	next, cmd := m.Update(keyMsg("enter"))
	m = next.(Model)
	if !m.syncing || cmd == nil {
		t.Fatalf("expected syncing state and cmd on :sync")
	}
	msg := cmd()
	next, _ = m.Update(msg)
	m = next.(Model)
	if m.syncing || !pushed || !pulled {
		t.Fatalf("expected push=%v pull=%v and syncing=false, got syncing=%v", pushed, pulled, m.syncing)
	}

	// 3. Todos tab (2gt) load & toggle
	m = sendKeys(m, "2", "g")
	next, cmd = m.Update(keyMsg("t"))
	m = next.(Model)
	if m.activeTab != TabTodos || cmd == nil {
		t.Fatalf("expected TabTodos with load cmd")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if len(m.visibleTodos()) != 1 || m.visibleTodos()[0].Title != "Ship TUI Todos" {
		t.Fatalf("expected loaded todo, got %+v", m.visibleTodos())
	}
	next, cmd = m.Update(keyMsg("x"))
	m = next.(Model)
	if cmd == nil {
		t.Fatalf("expected toggle todo cmd")
	}
	_ = cmd()
	if toggledTodoID != "t1" || !m.visibleTodos()[0].IsCompleted {
		t.Fatalf("expected todo t1 toggled completed")
	}

	// 4. :login sets wantLogin
	m = sendKeys(m, ":")
	m = typeText(m, "login")
	next, _ = m.Update(keyMsg("enter"))
	m = next.(Model)
	if !m.wantLogin {
		t.Fatalf("expected wantLogin=true after :login")
	}
}

func TestAutoSyncDebouncedPush(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	ds := &store.LocalStore{Dir: dir}
	p := store.EmptyPayload(now)
	p.Notes = []model.Note{
		{ID: "n-1", Title: "Draft", Content: "Hello", CreatedAt: model.FlexTime{Time: now}, UpdatedAt: model.FlexTime{Time: now}},
	}
	if _, _, err := ds.Save(p, now); err != nil {
		t.Fatalf("seed store: %v", err)
	}

	pushed := 0
	m, err := NewModel(Options{
		Store:         ds,
		Version:       "test",
		Authenticated: true,
		AutoSync:      true,
		InitialTab:    TabNotes,
		Now:           func() time.Time { return now },
		OnSyncPush: func(_ context.Context) error {
			pushed++
			return nil
		},
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}

	// Pinning a note saves locally and schedules an auto-sync tick
	m2, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	m = m2.(Model)
	if cmd == nil {
		t.Fatal("expected debounced auto-sync tick command after edit")
	}
	seq := m.autoSyncSeq
	if seq != 1 {
		t.Fatalf("expected autoSyncSeq=1, got %d", seq)
	}

	// Stale tick should be ignored
	m2, staleCmd := m.Update(autoSyncTickMsg{seq: seq - 1})
	m = m2.(Model)
	if staleCmd != nil || m.syncing {
		t.Fatal("expected stale autoSyncTickMsg to be ignored")
	}

	// Matching tick starts background auto-sync push
	m2, pushCmd := m.Update(autoSyncTickMsg{seq: seq})
	m = m2.(Model)
	if !m.syncing || pushCmd == nil {
		t.Fatal("expected matching autoSyncTickMsg to start auto-sync push")
	}
	msg := pushCmd()
	m2, _ = m.Update(msg)
	m = m2.(Model)
	if pushed != 1 {
		t.Fatalf("expected 1 auto-sync push, got %d", pushed)
	}
	if !strings.Contains(m.statusMsg, "Auto-synced") {
		t.Fatalf("unexpected status after auto-sync: %q", m.statusMsg)
	}
}

func TestTodayTodosSummaryAndTodosEnhancements(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	ds := &store.LocalStore{Dir: dir}
	if _, _, err := ds.Save(store.EmptyPayload(now), now); err != nil {
		t.Fatalf("seed store: %v", err)
	}

	lists := []model.TaskList{
		{ID: "list-work", Title: "Work"},
		{ID: "list-home", Title: "Personal"},
	}
	workItems := []model.TaskItem{
		{ID: "t-1", TaskListID: "list-work", Title: "Ship release", Priority: model.TaskPriorityNone, Due: "2026-12-30"},
		{ID: "t-2", TaskListID: "list-work", Title: "Write changelog", Priority: model.TaskPriorityMedium, Due: "2026-12-31"},
	}
	homeItems := []model.TaskItem{
		{ID: "t-3", TaskListID: "list-home", Title: "Buy coffee", Priority: model.TaskPriorityLow},
	}

	var updatedItems []model.TaskItem
	focusCompleted := 0

	m, err := NewModel(Options{
		Store:         ds,
		Version:       "test",
		Authenticated: true,
		InitialTab:    TabToday,
		Now:           func() time.Time { return now },
		OnLoadTaskLists: func(_ context.Context) ([]model.TaskList, error) {
			return lists, nil
		},
		OnLoadTodos: func(_ context.Context) ([]model.TaskItem, string, error) {
			return workItems, "list-work", nil
		},
		OnLoadTodosForList: func(_ context.Context, listID string) ([]model.TaskItem, error) {
			if listID == "list-home" {
				return homeItems, nil
			}
			return workItems, nil
		},
		OnUpdateTodo: func(_ context.Context, item model.TaskItem) error {
			updatedItems = append(updatedItems, item)
			return nil
		},
		OnFocusComplete: func(_ model.FocusTimerMode, _ int) {
			focusCompleted++
		},
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}

	// Simulate loaded task lists + todos
	m2, _ := m.Update(taskListsLoadedMsg{lists: lists})
	m = m2.(Model)
	m2, _ = m.Update(todosLoadedMsg{items: workItems, listID: "list-work"})
	m = m2.(Model)

	// Today view should show Todos summary with overdue & due today
	todayView := m.View()
	for _, want := range []string{"Todos (2 pending)", "1 overdue", "1 due today", "Ship release"} {
		if !strings.Contains(todayView, want) {
			t.Fatalf("expected %q in Today view:\n%s", want, todayView)
		}
	}

	// Switch to Todos tab
	m.activeTab = TabTodos
	todosView := m.View()
	if !strings.Contains(todosView, "Todos — Work (2) [1/2]") {
		t.Fatalf("expected list switcher header in Todos view:\n%s", todosView)
	}

	// Cycle priority with 'p' on first visible item (Write changelog is medium -> high)
	m2, prioCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	m = m2.(Model)
	if prioCmd == nil {
		t.Fatal("expected updateTodoCmd on 'p'")
	}
	_ = prioCmd()
	if len(updatedItems) != 1 || updatedItems[0].Priority != model.TaskPriorityHigh {
		t.Fatalf("expected priority cycled to high, got %+v", updatedItems)
	}

	// Open edit modal with 'e', update title, save with Enter
	m2, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	m = m2.(Model)
	if m.modal != modalEditTodo {
		t.Fatalf("expected modalEditTodo, got %v", m.modal)
	}
	m.titleInput.SetValue("Write full changelog")
	m2, editCmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = m2.(Model)
	if editCmd == nil {
		t.Fatal("expected updateTodoCmd on modalEditTodo submit")
	}
	_ = editCmd()
	if len(updatedItems) != 2 || updatedItems[1].Title != "Write full changelog" {
		t.Fatalf("expected edited todo title saved, got %+v", updatedItems)
	}

	// Switch task list with 'L'
	m2, switchCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'L'}})
	m = m2.(Model)
	if switchCmd == nil || m.todoListID != "list-home" || m.todoListTitle != "Personal" {
		t.Fatalf("expected switch to Personal list, got id=%q title=%q", m.todoListID, m.todoListTitle)
	}
	m2, _ = m.Update(switchCmd())
	m = m2.(Model)
	if !strings.Contains(m.View(), "Buy coffee") {
		t.Fatalf("expected Personal list items after switch:\n%s", m.View())
	}

	// Focus timer completion triggers OnFocusComplete callback
	m.focusRunning = true
	m.focusRemaining = 1
	m2, _ = m.Update(focusTickMsg(now))
	m = m2.(Model)
	if focusCompleted != 1 {
		t.Fatalf("expected OnFocusComplete called once, got %d", focusCompleted)
	}
}

func TestTodayInteractiveHabitCheckInAndTodoDueShortcuts(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	ds := &store.LocalStore{Dir: dir}
	p := store.EmptyPayload(now)
	p.Habits = []model.Habit{
		{ID: "h-1", Title: "Morning Stretch", TargetCount: 1, StepSize: 1, SortOrder: 1},
		{ID: "h-2", Title: "Read 15m", TargetCount: 1, StepSize: 1, SortOrder: 2},
	}
	if _, _, err := ds.Save(p, now); err != nil {
		t.Fatalf("seed store: %v", err)
	}

	var savedTodos []model.TaskItem
	m, err := NewModel(Options{
		Store:         ds,
		Version:       "test",
		Authenticated: true,
		InitialTab:    TabToday,
		Now:           func() time.Time { return now },
		OnUpdateTodo: func(_ context.Context, item model.TaskItem) error {
			savedTodos = append(savedTodos, item)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}

	// Move down to 2nd habit on Today and check-in with Space
	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = m2.(Model)
	if m.habitCursor != 1 {
		t.Fatalf("expected habitCursor=1 on Today, got %d", m.habitCursor)
	}
	m2, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = m2.(Model)
	idx := store.FindHabitLog(m.payload.HabitLogs, "h-2", "2026-12-31")
	if idx == -1 || !bool(m.payload.HabitLogs[idx].IsCompleted) {
		t.Fatalf("expected h-2 checked in from Today tab")
	}

	// Switch to Todos tab and test 't' (today), 't' (toggle clear), and 'T' (tomorrow)
	m.activeTab = TabTodos
	m.todoListID = "list-1"
	m.todos = []model.TaskItem{
		{ID: "td-1", TaskListID: "list-1", Title: "Prepare demo"},
	}

	m2, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	m = m2.(Model)
	if cmd == nil {
		t.Fatal("expected updateTodoCmd for 't'")
	}
	_ = cmd()
	if len(savedTodos) != 1 || savedTodos[0].Due != "2026-12-31" {
		t.Fatalf("expected due set to today 2026-12-31, got %+v", savedTodos)
	}

	// Pressing 't' again toggles due date off
	m2, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	m = m2.(Model)
	_ = cmd()
	if len(savedTodos) != 2 || savedTodos[1].Due != "" {
		t.Fatalf("expected due cleared on second 't', got %+v", savedTodos)
	}

	// Pressing 'T' sets due to tomorrow
	m2, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	m = m2.(Model)
	_ = cmd()
	if len(savedTodos) != 3 || savedTodos[2].Due != "2027-01-01" {
		t.Fatalf("expected due set to tomorrow 2027-01-01, got %+v", savedTodos)
	}
}

func TestFocusBoundTodoClipboardAndCalendarAgenda(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	ds := &store.LocalStore{Dir: dir}
	if _, _, err := ds.Save(store.EmptyPayload(now), now); err != nil {
		t.Fatalf("seed store: %v", err)
	}

	var copied string
	origCopy := clipboardCopyFn
	clipboardCopyFn = func(s string) bool {
		copied = s
		return true
	}
	defer func() { clipboardCopyFn = origCopy }()

	m, err := NewModel(Options{
		Store:         ds,
		Version:       "test",
		Authenticated: true,
		InitialTab:    TabToday,
		Now:           func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}

	// Calendar events appear on Today view
	m2, _ := m.Update(calendarEventsLoadedMsg{events: []gcal.Event{
		{ID: "e1", Summary: "Design Review", Start: now.Add(time.Hour), DateKey: "2026-12-31"},
	}})
	m = m2.(Model)
	if !strings.Contains(m.View(), "Design Review") {
		t.Fatalf("expected Calendar agenda on Today view:\n%s", m.View())
	}

	// Todos: yy copies to OS clipboard, 'f' launches Focus bound to that Todo
	m.activeTab = TabTodos
	m.todoListID = "list-1"
	m.todos = []model.TaskItem{
		{ID: "td-1", TaskListID: "list-1", Title: "Refactor auth", Notes: "Check tokens"},
	}

	m2, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = m2.(Model)
	m2, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = m2.(Model)
	if !strings.Contains(copied, "Refactor auth") || !strings.Contains(m.statusMsg, "copied to clipboard") {
		t.Fatalf("expected yy to copy to clipboard, got copied=%q status=%q", copied, m.statusMsg)
	}

	m2, tickCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	m = m2.(Model)
	if m.activeTab != TabFocus || !m.focusRunning || m.focusTaskTitle != "Refactor auth" || tickCmd == nil {
		t.Fatalf("expected 'f' to start Focus on todo, got tab=%v running=%v task=%q", m.activeTab, m.focusRunning, m.focusTaskTitle)
	}

	// Press 's' to save focus session and verify TaskTitle was persisted
	m2, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = m2.(Model)
	if len(m.payload.FocusSessions) != 1 || m.payload.FocusSessions[0].TaskTitle == nil || *m.payload.FocusSessions[0].TaskTitle != "Refactor auth" {
		t.Fatalf("expected FocusSession TaskTitle persisted, got %+v", m.payload.FocusSessions)
	}

	// Press 't' on Focus tab to edit task label via modalFocusTask
	m2, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	m = m2.(Model)
	if m.modal != modalFocusTask {
		t.Fatalf("expected modalFocusTask, got %v", m.modal)
	}
	m.titleInput.SetValue("Write docs")
	m2, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = m2.(Model)
	if m.focusTaskTitle != "Write docs" {
		t.Fatalf("expected focusTaskTitle updated to 'Write docs', got %q", m.focusTaskTitle)
	}
}

func TestCommandPaletteAndMouseNavigation(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	ds := &store.LocalStore{Dir: dir}
	p := store.EmptyPayload(now)
	p.Notes = []model.Note{
		{ID: "n-1", Title: "Alpha Spec", Content: "Specs", CreatedAt: model.FlexTime{Time: now}, UpdatedAt: model.FlexTime{Time: now}},
		{ID: "n-2", Title: "Quantum Notes", Content: "Physics", CreatedAt: model.FlexTime{Time: now}, UpdatedAt: model.FlexTime{Time: now}},
	}
	if _, _, err := ds.Save(p, now); err != nil {
		t.Fatalf("seed store: %v", err)
	}

	m, err := NewModel(Options{
		Store:      ds,
		Version:    "test",
		InitialTab: TabToday,
		Now:        func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}

	// Open Command Palette via Ctrl+p, fuzzy search "qntm", press Enter -> jumps to Notes tab on Quantum Notes
	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	m = m2.(Model)
	if m.modal != modalPalette {
		t.Fatalf("expected modalPalette on Ctrl+p, got %v", m.modal)
	}
	m.titleInput.SetValue("qntm")
	m2, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = m2.(Model)
	if m.modal != modalNone || m.activeTab != TabNotes {
		t.Fatalf("expected jump to TabNotes from palette, got modal=%v tab=%v", m.modal, m.activeTab)
	}
	notes := m.visibleNotes()
	if notes[m.noteCursor].ID != "n-2" {
		t.Fatalf("expected Quantum Notes selected, got %q", notes[m.noteCursor].ID)
	}

	// Mouse click on header row (Y=0) switches to TabTodos
	m2, _ = m.Update(tea.MouseMsg{X: 20, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = m2.(Model)
	if m.activeTab != TabTodos {
		t.Fatalf("expected mouse click on 2:Todos header to switch tab, got %v", m.activeTab)
	}

	// Mouse wheel down scrolls Notes list
	m.activeTab = TabNotes
	m.noteCursor = 0
	m2, _ = m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	m = m2.(Model)
	if m.noteCursor != 1 {
		t.Fatalf("expected mouse wheel down to move noteCursor to 1, got %d", m.noteCursor)
	}
}

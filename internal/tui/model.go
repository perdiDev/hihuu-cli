// Package tui implements the interactive terminal UI for hihuu-cli using
// Bubble Tea, Bubbles, and Lipgloss.
package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

// Tab identifies one of the main TUI views.
type Tab int

const (
	TabToday Tab = iota
	TabNotes
	TabHabits
	TabFocus
	TabJournal
)

var tabNames = []string{"Today", "Notes", "Habits", "Focus", "Journal"}

// ParseTab parses a CLI flag value into a Tab.
func ParseTab(s string) (Tab, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "today":
		return TabToday, nil
	case "note", "notes":
		return TabNotes, nil
	case "habit", "habits":
		return TabHabits, nil
	case "focus", "timer":
		return TabFocus, nil
	case "journal", "journals":
		return TabJournal, nil
	default:
		return TabToday, fmt.Errorf("unknown tab %q (expected today|notes|habits|focus|journal)", s)
	}
}

type modalKind int

const (
	modalNone modalKind = iota
	modalAddNote
	modalAddHabit
	modalAddJournal
	modalFilter
)

type focusTickMsg time.Time

type realtimeEventMsg client.RealtimeEvent
type realtimeConnectedMsg bool
type realtimeSyncedMsg struct {
	eventType string
	err       error
}

// Options configures a TUI session.
type Options struct {
	Store          *store.LocalStore
	Version        string
	UserID         string
	InitialTab     Tab
	Now            func() time.Time
	Realtime       *client.RealtimeListener
	OnRealtimeSync func(ctx context.Context, eventType string) error
}

// Model is the root Bubble Tea model for hihuu-cli.
type Model struct {
	store   *store.LocalStore
	version string
	userID  string
	nowFn   func() time.Time

	payload *model.BackupPayload
	dirty   bool

	width  int
	height int

	activeTab Tab
	showHelp  bool

	// Per-tab cursors
	noteCursor    int
	habitCursor   int
	journalCursor int

	// Filter string (applies to Notes & Journal)
	filter string

	// Focus timer state
	focusMode      model.FocusTimerMode
	focusMinutes   int
	focusRemaining int // seconds
	focusRunning   bool

	// Modal state
	modal       modalKind
	modalFocus  int // 0 = title, 1 = body
	titleInput  textinput.Model
	bodyInput   textinput.Model
	filterInput textinput.Model

	// Status banner message
	statusMsg string
	statusErr bool

	// Optional realtime WebSocket listener
	realtime       *client.RealtimeListener
	realtimeLive   bool
	onRealtimeSync func(ctx context.Context, eventType string) error
}

// NewModel constructs an initialized TUI model from local store data.
func NewModel(opts Options) (Model, error) {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	payload, err := opts.Store.Load()
	if err != nil {
		return Model{}, err
	}
	dirty, _, _, err := opts.Store.IsDirty()
	if err != nil {
		dirty = false
	}

	ti := textinput.New()
	ti.Placeholder = "Title..."
	ti.CharLimit = 120
	ti.Width = 44

	bi := textinput.New()
	bi.Placeholder = "Content (optional)..."
	bi.CharLimit = 500
	bi.Width = 44

	fi := textinput.New()
	fi.Placeholder = "Filter keyword..."
	fi.CharLimit = 80
	fi.Width = 36

	m := Model{
		store:          opts.Store,
		version:        opts.Version,
		userID:         opts.UserID,
		nowFn:          nowFn,
		payload:        payload,
		dirty:          dirty,
		width:          100,
		height:         30,
		activeTab:      opts.InitialTab,
		focusMode:      model.FocusModeFocus,
		focusMinutes:   25,
		focusRemaining: 25 * 60,
		titleInput:     ti,
		bodyInput:      bi,
		filterInput:    fi,
		realtime:       opts.Realtime,
		onRealtimeSync: opts.OnRealtimeSync,
	}
	return m, nil
}

// Run launches the interactive full-screen Bubble Tea program.
func Run(opts Options) error {
	m, err := NewModel(opts)
	if err != nil {
		return err
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}

func (m Model) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	if m.realtime == nil {
		return nil
	}
	return tea.Batch(
		waitRealtimeEventCmd(m.realtime),
		waitRealtimeConnCmd(m.realtime),
	)
}

func waitRealtimeEventCmd(l *client.RealtimeListener) tea.Cmd {
	return func() tea.Msg {
		evt, ok := <-l.Events
		if !ok {
			return nil
		}
		return realtimeEventMsg(evt)
	}
}

func waitRealtimeConnCmd(l *client.RealtimeListener) tea.Cmd {
	return func() tea.Msg {
		connected, ok := <-l.Connected
		if !ok {
			return nil
		}
		return realtimeConnectedMsg(connected)
	}
}

func shouldPullOnRealtimeEvent(eventType string) bool {
	switch eventType {
	case "notes.updated",
		"journals.updated",
		"journal_templates.updated",
		"habits.updated",
		"focus.updated",
		"tasks.updated",
		"calendar.updated":
		return true
	default:
		return false
	}
}

func runRealtimeSyncCmd(fn func(ctx context.Context, eventType string) error, eventType string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := fn(ctx, eventType)
		return realtimeSyncedMsg{eventType: eventType, err: err}
	}
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case realtimeConnectedMsg:
		m.realtimeLive = bool(msg)
		if m.realtimeLive {
			m.setStatus("Realtime connected", false)
		}
		if m.realtime != nil {
			return m, waitRealtimeConnCmd(m.realtime)
		}
		return m, nil

	case realtimeEventMsg:
		var cmds []tea.Cmd
		if m.realtime != nil {
			cmds = append(cmds, waitRealtimeEventCmd(m.realtime))
		}
		if m.onRealtimeSync != nil && shouldPullOnRealtimeEvent(msg.Type) {
			m.setStatus(fmt.Sprintf("Syncing: %s...", msg.Type), false)
			cmds = append(cmds, runRealtimeSyncCmd(m.onRealtimeSync, msg.Type))
		} else {
			m.reload()
			m.setStatus(fmt.Sprintf("Live update: %s", msg.Type), false)
		}
		return m, tea.Batch(cmds...)

	case realtimeSyncedMsg:
		if msg.err != nil {
			m.setStatus(fmt.Sprintf("Sync failed (%s): %v", msg.eventType, msg.err), true)
			return m, nil
		}
		m.reload()
		m.setStatus(fmt.Sprintf("Live synced: %s", msg.eventType), false)
		return m, nil

	case focusTickMsg:
		if !m.focusRunning {
			return m, nil
		}
		if m.focusRemaining > 1 {
			m.focusRemaining--
			return m, tickFocusCmd()
		}
		// Completed!
		m.focusRemaining = 0
		m.focusRunning = false
		m.recordFocusSession()
		return m, nil

	case tea.KeyMsg:
		// Global force-quit
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.modal != modalNone {
			return m.updateModal(msg)
		}
		if m.showHelp {
			switch msg.String() {
			case "?", "esc", "q", "enter":
				m.showHelp = false
			}
			return m, nil
		}
		return m.updateNormal(msg)
	}
	return m, nil
}

func tickFocusCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return focusTickMsg(t)
	})
}

func (m Model) updateNormal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "?":
		m.showHelp = true
		return m, nil
	case "1":
		m.activeTab = TabToday
		return m, nil
	case "2":
		m.activeTab = TabNotes
		return m, nil
	case "3":
		m.activeTab = TabHabits
		return m, nil
	case "4":
		m.activeTab = TabFocus
		return m, nil
	case "5":
		m.activeTab = TabJournal
		return m, nil
	case "tab", "l", "right":
		m.activeTab = Tab((int(m.activeTab) + 1) % len(tabNames))
		return m, nil
	case "shift+tab", "h", "left":
		m.activeTab = Tab((int(m.activeTab) - 1 + len(tabNames)) % len(tabNames))
		return m, nil
	case "R":
		m.reload()
		return m, nil
	case "/":
		if m.activeTab == TabNotes || m.activeTab == TabJournal {
			m.modal = modalFilter
			m.filterInput.SetValue(m.filter)
			m.filterInput.Focus()
			return m, textinput.Blink
		}
	case "esc":
		if m.filter != "" {
			m.filter = ""
			m.noteCursor = 0
			m.journalCursor = 0
			m.setStatus("Filter cleared", false)
		}
		return m, nil
	}

	switch m.activeTab {
	case TabNotes:
		return m.updateNotes(msg)
	case TabHabits:
		return m.updateHabits(msg)
	case TabFocus:
		return m.updateFocus(msg)
	case TabJournal:
		return m.updateJournal(msg)
	}
	return m, nil
}

func (m Model) updateNotes(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	notes := m.visibleNotes()
	switch msg.String() {
	case "j", "down":
		if m.noteCursor < len(notes)-1 {
			m.noteCursor++
		}
	case "k", "up":
		if m.noteCursor > 0 {
			m.noteCursor--
		}
	case "n":
		m.openTwoFieldModal(modalAddNote, "Note title...", "Note content (optional)...")
		return m, textinput.Blink
	case "p":
		if len(notes) > 0 && m.noteCursor < len(notes) {
			id := notes[m.noteCursor].ID
			for i := range m.payload.Notes {
				if m.payload.Notes[i].ID == id {
					m.payload.Notes[i].IsPinned = !m.payload.Notes[i].IsPinned
					m.payload.Notes[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					state := "unpinned"
					if m.payload.Notes[i].IsPinned {
						state = "pinned"
					}
					m.saveAndNotify(fmt.Sprintf("Note %s", state))
					break
				}
			}
		}
	case "d":
		if len(notes) > 0 && m.noteCursor < len(notes) {
			id := notes[m.noteCursor].ID
			for i := range m.payload.Notes {
				if m.payload.Notes[i].ID == id {
					m.payload.Notes[i].IsTrashed = true
					m.payload.Notes[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					m.saveAndNotify("Note moved to trash")
					if m.noteCursor > 0 && m.noteCursor >= len(m.visibleNotes()) {
						m.noteCursor--
					}
					break
				}
			}
		}
	}
	return m, nil
}

func (m Model) updateHabits(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	habits := m.visibleHabits()
	switch msg.String() {
	case "j", "down":
		if m.habitCursor < len(habits)-1 {
			m.habitCursor++
		}
	case "k", "up":
		if m.habitCursor > 0 {
			m.habitCursor--
		}
	case "n":
		m.openSingleFieldModal(modalAddHabit, "Habit title...")
		return m, textinput.Blink
	case " ", "enter":
		if len(habits) > 0 && m.habitCursor < len(habits) {
			m.checkInHabit(habits[m.habitCursor])
		}
	case "u":
		if len(habits) > 0 && m.habitCursor < len(habits) {
			m.uncheckHabit(habits[m.habitCursor])
		}
	}
	return m, nil
}

func (m Model) updateFocus(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case " ", "enter":
		if m.focusRunning {
			m.focusRunning = false
			m.setStatus("Focus timer paused", false)
			return m, nil
		}
		if m.focusRemaining <= 0 {
			m.focusRemaining = m.focusMinutes * 60
		}
		m.focusRunning = true
		m.setStatus("Focus timer running", false)
		return m, tickFocusCmd()
	case "r":
		m.focusRunning = false
		m.focusRemaining = m.focusMinutes * 60
		m.setStatus("Timer reset", false)
	case "m":
		if !m.focusRunning {
			switch m.focusMode {
			case model.FocusModeFocus:
				m.focusMode = model.FocusModeShortBreak
				m.focusMinutes = 5
			case model.FocusModeShortBreak:
				m.focusMode = model.FocusModeLongBreak
				m.focusMinutes = 15
			default:
				m.focusMode = model.FocusModeFocus
				m.focusMinutes = 25
			}
			m.focusRemaining = m.focusMinutes * 60
			m.setStatus(fmt.Sprintf("Mode switched to %s (%dm)", m.focusMode, m.focusMinutes), false)
		}
	case "+", "=":
		if !m.focusRunning && m.focusMinutes < 180 {
			m.focusMinutes += 5
			m.focusRemaining = m.focusMinutes * 60
		}
	case "-", "_":
		if !m.focusRunning && m.focusMinutes > 5 {
			m.focusMinutes -= 5
			m.focusRemaining = m.focusMinutes * 60
		}
	case "s":
		m.focusRunning = false
		m.recordFocusSession()
	}
	return m, nil
}

func (m Model) updateJournal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	entries := m.visibleJournals()
	switch msg.String() {
	case "j", "down":
		if m.journalCursor < len(entries)-1 {
			m.journalCursor++
		}
	case "k", "up":
		if m.journalCursor > 0 {
			m.journalCursor--
		}
	case "n":
		m.openTwoFieldModal(modalAddJournal, "Journal title...", "Write your reflection...")
		return m, textinput.Blink
	case "d":
		if len(entries) > 0 && m.journalCursor < len(entries) {
			id := entries[m.journalCursor].ID
			for i := range m.payload.Journals {
				if m.payload.Journals[i].ID == id {
					m.payload.Journals[i].IsTrashed = true
					m.payload.Journals[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					m.saveAndNotify("Journal moved to trash")
					if m.journalCursor > 0 && m.journalCursor >= len(m.visibleJournals()) {
						m.journalCursor--
					}
					break
				}
			}
		}
	}
	return m, nil
}

func (m *Model) openSingleFieldModal(kind modalKind, placeholder string) {
	m.modal = kind
	m.modalFocus = 0
	m.titleInput.SetValue("")
	m.titleInput.Placeholder = placeholder
	m.titleInput.Focus()
	m.bodyInput.Blur()
}

func (m *Model) openTwoFieldModal(kind modalKind, titlePH, bodyPH string) {
	m.modal = kind
	m.modalFocus = 0
	m.titleInput.SetValue("")
	m.titleInput.Placeholder = titlePH
	m.bodyInput.SetValue("")
	m.bodyInput.Placeholder = bodyPH
	m.titleInput.Focus()
	m.bodyInput.Blur()
}

func (m Model) updateModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.modal = modalNone
		m.titleInput.Blur()
		m.bodyInput.Blur()
		m.filterInput.Blur()
		return m, nil

	case "tab", "shift+tab":
		if m.modal == modalAddNote || m.modal == modalAddJournal {
			if m.modalFocus == 0 {
				m.modalFocus = 1
				m.titleInput.Blur()
				m.bodyInput.Focus()
			} else {
				m.modalFocus = 0
				m.bodyInput.Blur()
				m.titleInput.Focus()
			}
			return m, textinput.Blink
		}

	case "enter":
		switch m.modal {
		case modalFilter:
			m.filter = strings.TrimSpace(m.filterInput.Value())
			m.noteCursor = 0
			m.journalCursor = 0
			m.modal = modalNone
			m.filterInput.Blur()
			if m.filter != "" {
				m.setStatus(fmt.Sprintf("Filtered by %q", m.filter), false)
			} else {
				m.setStatus("Filter cleared", false)
			}
			return m, nil

		case modalAddHabit:
			title := strings.TrimSpace(m.titleInput.Value())
			if title == "" {
				m.setStatus("Habit title cannot be empty", true)
				return m, nil
			}
			id, err := store.NewID()
			if err != nil {
				m.setStatus("Generate ID failed: "+err.Error(), true)
				return m, nil
			}
			now := m.now().UTC()
			h := model.Habit{
				ID:          id,
				UserID:      m.userID,
				Title:       title,
				HabitType:   model.HabitTypeBuild,
				Frequency:   model.HabitFrequencyDaily,
				TargetDays:  model.JSONString[[]int]{Value: []int{}},
				TargetCount: 1,
				StepSize:    1,
				TimeOfDay:   model.HabitTimeAnytime,
				CreatedAt:   model.FlexTime{Time: now},
				UpdatedAt:   model.FlexTime{Time: now},
			}
			m.payload.Habits = append(m.payload.Habits, h)
			m.modal = modalNone
			m.titleInput.Blur()
			m.saveAndNotify(fmt.Sprintf("Added habit %q", title))
			return m, nil

		case modalAddNote:
			if m.modalFocus == 0 && strings.TrimSpace(m.titleInput.Value()) != "" && m.bodyInput.Value() == "" {
				// Allow quick submit on Enter from title, or Tab for content.
				title := strings.TrimSpace(m.titleInput.Value())
				m.createNote(title, "")
				return m, nil
			}
			title := strings.TrimSpace(m.titleInput.Value())
			body := strings.TrimSpace(m.bodyInput.Value())
			if title == "" && body == "" {
				m.setStatus("Note title or content is required", true)
				return m, nil
			}
			m.createNote(title, body)
			return m, nil

		case modalAddJournal:
			title := strings.TrimSpace(m.titleInput.Value())
			body := strings.TrimSpace(m.bodyInput.Value())
			if title == "" && body == "" {
				m.setStatus("Journal title or content is required", true)
				return m, nil
			}
			id, err := store.NewID()
			if err != nil {
				m.setStatus("Generate ID failed: "+err.Error(), true)
				return m, nil
			}
			now := m.now()
			j := model.JournalEntry{
				ID:        id,
				UserID:    m.userID,
				DateKey:   store.DateKey(now),
				Title:     title,
				Content:   body,
				CreatedAt: model.FlexTime{Time: now.UTC()},
				UpdatedAt: model.FlexTime{Time: now.UTC()},
			}
			m.payload.Journals = append(m.payload.Journals, j)
			m.modal = modalNone
			m.titleInput.Blur()
			m.bodyInput.Blur()
			m.saveAndNotify("Added journal entry")
			return m, nil
		}
	}

	var cmd tea.Cmd
	switch m.modal {
	case modalFilter:
		m.filterInput, cmd = m.filterInput.Update(msg)
	case modalAddHabit:
		m.titleInput, cmd = m.titleInput.Update(msg)
	case modalAddNote, modalAddJournal:
		if m.modalFocus == 0 {
			m.titleInput, cmd = m.titleInput.Update(msg)
		} else {
			m.bodyInput, cmd = m.bodyInput.Update(msg)
		}
	}
	return m, cmd
}

func (m *Model) createNote(title, body string) {
	id, err := store.NewID()
	if err != nil {
		m.setStatus("Generate ID failed: "+err.Error(), true)
		return
	}
	now := m.now().UTC()
	n := model.Note{
		ID:        id,
		UserID:    m.userID,
		Title:     title,
		Content:   body,
		CreatedAt: model.FlexTime{Time: now},
		UpdatedAt: model.FlexTime{Time: now},
	}
	m.payload.Notes = append(m.payload.Notes, n)
	m.modal = modalNone
	m.titleInput.Blur()
	m.bodyInput.Blur()
	m.saveAndNotify(fmt.Sprintf("Added note %q", n.DisplayTitle()))
}

func (m *Model) checkInHabit(h model.Habit) {
	now := m.now()
	dk := store.DateKey(now)
	target := h.TargetCount
	if target < 1 {
		target = 1
	}
	step := h.StepSize
	if step < 1 {
		step = 1
	}
	nowFT := model.FlexTime{Time: now.UTC()}

	idx := store.FindHabitLog(m.payload.HabitLogs, h.ID, dk)
	if idx == -1 {
		id, err := store.NewID()
		if err != nil {
			m.setStatus("Generate ID failed: "+err.Error(), true)
			return
		}
		val := step
		done := val >= target
		m.payload.HabitLogs = append(m.payload.HabitLogs, model.HabitLog{
			ID:             id,
			HabitID:        h.ID,
			UserID:         m.userID,
			DateKey:        dk,
			CompletedCount: val,
			IsCompleted:    model.IntBool(done),
			CompletedAt:    &nowFT,
		})
	} else {
		log := &m.payload.HabitLogs[idx]
		if bool(log.IsCompleted) && target == 1 {
			// Toggle off for simple daily habits
			log.CompletedCount = 0
			log.IsCompleted = false
			log.CompletedAt = nil
			m.saveAndNotify(fmt.Sprintf("Unchecked %q", h.Title))
			return
		}
		log.CompletedCount += step
		if log.CompletedCount >= target {
			log.IsCompleted = true
		}
		log.CompletedAt = &nowFT
	}
	m.saveAndNotify(fmt.Sprintf("Checked in %q", h.Title))
}

func (m *Model) uncheckHabit(h model.Habit) {
	dk := store.DateKey(m.now())
	idx := store.FindHabitLog(m.payload.HabitLogs, h.ID, dk)
	if idx == -1 {
		m.setStatus("No check-in today to undo", false)
		return
	}
	m.payload.HabitLogs = slices.Delete(m.payload.HabitLogs, idx, idx+1)
	m.saveAndNotify(fmt.Sprintf("Cleared today's check-in for %q", h.Title))
}

func (m *Model) recordFocusSession() {
	id, err := store.NewID()
	if err != nil {
		m.setStatus("Generate ID failed: "+err.Error(), true)
		return
	}
	now := m.now().UTC()
	sess := model.FocusSession{
		ID:              id,
		UserID:          m.userID,
		Mode:            m.focusMode,
		DurationMinutes: m.focusMinutes,
		CompletedAt:     model.FlexTime{Time: now},
	}
	m.payload.FocusSessions = append(m.payload.FocusSessions, sess)
	m.focusRemaining = m.focusMinutes * 60
	m.saveAndNotify(fmt.Sprintf("Saved %dm %s session", m.focusMinutes, m.focusMode))
}

func (m *Model) saveAndNotify(msg string) {
	if _, _, err := m.store.Save(m.payload, m.now().UTC()); err != nil {
		m.setStatus("Save failed: "+err.Error(), true)
		return
	}
	dirty, _, _, err := m.store.IsDirty()
	if err == nil {
		m.dirty = dirty
	}
	m.setStatus(msg, false)
}

func (m *Model) reload() {
	p, err := m.store.Load()
	if err != nil {
		m.setStatus("Reload failed: "+err.Error(), true)
		return
	}
	m.payload = p
	dirty, _, _, err := m.store.IsDirty()
	if err == nil {
		m.dirty = dirty
	}
	m.setStatus("Reloaded local store", false)
}

func (m *Model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusErr = isErr
}

// --- Filtered & sorted view selectors ---

func (m Model) visibleNotes() []model.Note {
	q := strings.ToLower(m.filter)
	out := make([]model.Note, 0, len(m.payload.Notes))
	for _, n := range m.payload.Notes {
		if bool(n.IsTrashed) || bool(n.IsArchived) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(n.Title + " " + n.Content + " " + strings.Join(n.Tags.Value, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b model.Note) int {
		if bool(a.IsPinned) != bool(b.IsPinned) {
			if bool(a.IsPinned) {
				return -1
			}
			return 1
		}
		if a.UpdatedAt.Time.After(b.UpdatedAt.Time) {
			return -1
		}
		if a.UpdatedAt.Time.Before(b.UpdatedAt.Time) {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func (m Model) visibleHabits() []model.Habit {
	out := make([]model.Habit, 0, len(m.payload.Habits))
	for _, h := range m.payload.Habits {
		if bool(h.IsArchived) {
			continue
		}
		out = append(out, h)
	}
	slices.SortFunc(out, func(a, b model.Habit) int {
		if a.SortOrder != b.SortOrder {
			if a.SortOrder < b.SortOrder {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return out
}

func (m Model) visibleJournals() []model.JournalEntry {
	q := strings.ToLower(m.filter)
	out := make([]model.JournalEntry, 0, len(m.payload.Journals))
	for _, j := range m.payload.Journals {
		if bool(j.IsTrashed) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(j.DateKey + " " + j.Title + " " + j.Content + " " + string(j.Mood))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, j)
	}
	slices.SortFunc(out, func(a, b model.JournalEntry) int {
		if a.DateKey != b.DateKey {
			return strings.Compare(b.DateKey, a.DateKey)
		}
		if a.UpdatedAt.Time.After(b.UpdatedAt.Time) {
			return -1
		}
		return 1
	})
	return out
}

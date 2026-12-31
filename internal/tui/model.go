// Package tui implements the interactive terminal UI for hihuu-cli using
// Bubble Tea, Bubbles, and Lipgloss.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/gcal"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

// ErrRequestLogin is returned by Run when the user invokes :login from inside the TUI.
var ErrRequestLogin = errors.New("tui requested login")

// Tab identifies one of the main TUI views.
type Tab int

const (
	TabToday Tab = iota
	TabTodos
	TabHabits
	TabFocus
	TabNotes
	TabJournal
)

var tabNames = []string{"Today", "Todos", "Habits", "Focus", "Notes", "Journal"}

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
	case "todo", "todos", "task", "tasks":
		return TabTodos, nil
	default:
		return TabToday, fmt.Errorf("unknown tab %q (expected today|todos|habits|focus|notes|journal)", s)
	}
}

type modalKind int

const (
	modalNone modalKind = iota
	modalAddNote
	modalEditNote
	modalAddHabit
	modalEditHabit
	modalAddJournal
	modalEditJournal
	modalAddTodo
	modalEditTodo
	modalFocusTask
	modalPalette
)

type focusTickMsg time.Time

type realtimeEventMsg client.RealtimeEvent
type realtimeConnectedMsg bool
type realtimeSyncedMsg struct {
	eventType string
	err       error
}

type manualSyncDoneMsg struct {
	action string
	err    error
}

type autoSyncTickMsg struct {
	seq int
}

type editorFinishedMsg struct {
	kind    string
	id      string
	tmpPath string
	editor  string
	err     error
}

type taskListsLoadedMsg struct {
	lists []model.TaskList
	err   error
}

type todosLoadedMsg struct {
	items  []model.TaskItem
	listID string
	err    error
}

type calendarEventsLoadedMsg struct {
	events []gcal.Event
	err    error
}

type todoActionMsg struct {
	status string
	err    error
	reload bool
}

// Options configures a TUI session.
type Options struct {
	Store          *store.LocalStore
	Version        string
	UserID         string
	Authenticated  bool
	AutoSync       bool
	InitialTab     Tab
	Now            func() time.Time
	Realtime       *client.RealtimeListener
	OnRealtimeSync func(ctx context.Context, eventType string) error
	OnSyncPush     func(ctx context.Context) error
	OnSyncPull     func(ctx context.Context) error
	OnLoadTodos        func(ctx context.Context) ([]model.TaskItem, string, error)
	OnLoadTaskLists    func(ctx context.Context) ([]model.TaskList, error)
	OnLoadTodosForList func(ctx context.Context, listID string) ([]model.TaskItem, error)
	OnAddTodo          func(ctx context.Context, listID, title, notes string) (*model.TaskItem, error)
	OnUpdateTodo       func(ctx context.Context, item model.TaskItem) error
	OnToggleTodo       func(ctx context.Context, listID, taskID string, completed bool) error
	OnDeleteTodo       func(ctx context.Context, listID, taskID string) error
	OnLoadCalendarEvents func(ctx context.Context) ([]gcal.Event, error)
	OnFocusComplete      func(mode model.FocusTimerMode, minutes int)
}

// Model is the root Bubble Tea model for hihuu-cli.
type Model struct {
	store   *store.LocalStore
	version string
	userID  string
	nowFn   func() time.Time

	payload       *model.BackupPayload
	dirty         bool
	authenticated   bool
	autoSync        bool
	autoSyncSeq     int
	pendingAutoSync bool
	syncing         bool
	wantLogin       bool

	width  int
	height int

	activeTab  Tab
	showHelp   bool
	helpScroll int

	// Neovim state
	mode            vimMode
	pendingKey      string
	countBuf        string
	activePane      paneFocus
	detailScroll    int
	noteCheckCursor int
	cmdInput        textinput.Model
	lastSearch      string
	yankRegister    string
	undoStack       []undoEntry

	// Per-tab cursors
	noteCursor    int
	habitCursor   int
	journalCursor int
	todoCursor    int

	// Calendar agenda state (Today)
	calendarEvents []gcal.Event

	// Todos state (Google Tasks)
	todoLists     []model.TaskList
	todoListIdx   int
	todoListTitle string
	todos         []model.TaskItem
	todoListID    string
	todosLoading  bool
	todosLoaded   bool
	todosErr      string

	// Filter string (applies to Notes, Habits, Journal & Todos)
	filter string

	// Focus timer state
	focusMode      model.FocusTimerMode
	focusMinutes   int
	focusRemaining int // seconds
	focusRunning   bool
	focusTaskTitle string

	// Modal state
	modal         modalKind
	modalFocus    int // 0 = title, 1 = body
	paletteCursor int
	editingID     string
	titleInput    textinput.Model
	bodyInput     textinput.Model

	// Status banner message
	statusMsg string
	statusErr bool

	// Optional realtime WebSocket listener & async callbacks
	realtime       *client.RealtimeListener
	realtimeLive   bool
	onRealtimeSync func(ctx context.Context, eventType string) error
	onSyncPush     func(ctx context.Context) error
	onSyncPull     func(ctx context.Context) error
	onLoadTodos        func(ctx context.Context) ([]model.TaskItem, string, error)
	onLoadTaskLists    func(ctx context.Context) ([]model.TaskList, error)
	onLoadTodosForList func(ctx context.Context, listID string) ([]model.TaskItem, error)
	onAddTodo          func(ctx context.Context, listID, title, notes string) (*model.TaskItem, error)
	onUpdateTodo       func(ctx context.Context, item model.TaskItem) error
	onToggleTodo       func(ctx context.Context, listID, taskID string, completed bool) error
	onDeleteTodo       func(ctx context.Context, listID, taskID string) error
	onLoadCalendarEvents func(ctx context.Context) ([]gcal.Event, error)
	onFocusComplete      func(mode model.FocusTimerMode, minutes int)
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

	ci := textinput.New()
	ci.Prompt = ""
	ci.CharLimit = 120
	ci.Width = 50

	m := Model{
		store:          opts.Store,
		version:        opts.Version,
		userID:         opts.UserID,
		nowFn:          nowFn,
		payload:        payload,
		dirty:          dirty,
		authenticated:  opts.Authenticated,
		autoSync:       opts.AutoSync,
		width:          100,
		height:         30,
		activeTab:      opts.InitialTab,
		mode:           modeNormal,
		activePane:     paneList,
		focusMode:      model.FocusModeFocus,
		focusMinutes:   25,
		focusRemaining: 25 * 60,
		titleInput:     ti,
		bodyInput:      bi,
		cmdInput:       ci,
		realtime:       opts.Realtime,
		onRealtimeSync: opts.OnRealtimeSync,
		onSyncPush:     opts.OnSyncPush,
		onSyncPull:     opts.OnSyncPull,
		onLoadTodos:        opts.OnLoadTodos,
		onLoadTaskLists:    opts.OnLoadTaskLists,
		onLoadTodosForList: opts.OnLoadTodosForList,
		onAddTodo:          opts.OnAddTodo,
		onUpdateTodo:       opts.OnUpdateTodo,
		onToggleTodo:       opts.OnToggleTodo,
		onDeleteTodo:       opts.OnDeleteTodo,
		onLoadCalendarEvents: opts.OnLoadCalendarEvents,
		onFocusComplete:      opts.OnFocusComplete,
	}
	return m, nil
}

// Run launches the interactive full-screen Bubble Tea program.
func Run(opts Options) error {
	m, err := NewModel(opts)
	if err != nil {
		return err
	}
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	final, err := p.Run()
	if err != nil {
		return err
	}
	if fm, ok := final.(Model); ok && fm.wantLogin {
		return ErrRequestLogin
	}
	return nil
}

func (m Model) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	if m.realtime != nil {
		cmds = append(cmds,
			waitRealtimeEventCmd(m.realtime),
			waitRealtimeConnCmd(m.realtime),
		)
	}
	if m.authenticated && m.onLoadTaskLists != nil {
		cmds = append(cmds, loadTaskListsCmd(m.onLoadTaskLists))
	}
	if (m.activeTab == TabTodos || (m.activeTab == TabToday && m.authenticated)) && m.onLoadTodos != nil {
		cmds = append(cmds, loadTodosCmd(m.onLoadTodos))
	}
	if m.authenticated && m.onLoadCalendarEvents != nil {
		cmds = append(cmds, loadCalendarEventsCmd(m.onLoadCalendarEvents))
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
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

func runManualSyncCmd(action string, dirty bool, pushFn, pullFn func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		switch action {
		case "push", "auto-sync":
			return manualSyncDoneMsg{action: action, err: pushFn(ctx)}
		case "pull":
			return manualSyncDoneMsg{action: "pull", err: pullFn(ctx)}
		default:
			if dirty && pushFn != nil {
				if err := pushFn(ctx); err != nil {
					return manualSyncDoneMsg{action: "sync", err: err}
				}
			}
			if pullFn != nil {
				if err := pullFn(ctx); err != nil {
					return manualSyncDoneMsg{action: "sync", err: err}
				}
			}
			return manualSyncDoneMsg{action: "sync"}
		}
	}
}

func loadCalendarEventsCmd(fn func(ctx context.Context) ([]gcal.Event, error)) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		evs, err := fn(ctx)
		return calendarEventsLoadedMsg{events: evs, err: err}
	}
}

func loadTaskListsCmd(fn func(ctx context.Context) ([]model.TaskList, error)) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		lists, err := fn(ctx)
		return taskListsLoadedMsg{lists: lists, err: err}
	}
}

func loadTodosCmd(fn func(ctx context.Context) ([]model.TaskItem, string, error)) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		items, listID, err := fn(ctx)
		return todosLoadedMsg{items: items, listID: listID, err: err}
	}
}

func loadTodosForListCmd(fn func(ctx context.Context, listID string) ([]model.TaskItem, error), listID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		items, err := fn(ctx, listID)
		return todosLoadedMsg{items: items, listID: listID, err: err}
	}
}

func updateTodoCmd(fn func(ctx context.Context, item model.TaskItem) error, item model.TaskItem, okStatus string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := fn(ctx, item); err != nil {
			return todoActionMsg{err: err, reload: true}
		}
		return todoActionMsg{status: okStatus}
	}
}

func (m Model) reloadCurrentTodosCmd() tea.Cmd {
	if m.todoListID != "" && m.onLoadTodosForList != nil {
		return loadTodosForListCmd(m.onLoadTodosForList, m.todoListID)
	}
	if m.onLoadTodos != nil {
		return loadTodosCmd(m.onLoadTodos)
	}
	return nil
}

func nextTaskPriority(p model.TaskPriority) model.TaskPriority {
	switch p {
	case model.TaskPriorityNone, "":
		return model.TaskPriorityLow
	case model.TaskPriorityLow:
		return model.TaskPriorityMedium
	case model.TaskPriorityMedium:
		return model.TaskPriorityHigh
	default:
		return model.TaskPriorityNone
	}
}

func addTodoCmd(fn func(ctx context.Context, listID, title, notes string) (*model.TaskItem, error), listID, title, notes string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := fn(ctx, listID, title, notes)
		if err != nil {
			return todoActionMsg{err: err}
		}
		return todoActionMsg{status: fmt.Sprintf("Added todo %q", title), reload: true}
	}
}

func toggleTodoCmd(fn func(ctx context.Context, listID, taskID string, completed bool) error, listID, taskID string, completed bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := fn(ctx, listID, taskID, completed); err != nil {
			return todoActionMsg{err: err, reload: true}
		}
		state := "reopened"
		if completed {
			state = "completed"
		}
		return todoActionMsg{status: "Todo " + state}
	}
}

func deleteTodoCmd(fn func(ctx context.Context, listID, taskID string) error, listID, taskID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := fn(ctx, listID, taskID); err != nil {
			return todoActionMsg{err: err, reload: true}
		}
		return todoActionMsg{status: "Deleted todo"}
	}
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m2, cmd := m.updateInternal(msg)
	if next, ok := m2.(Model); ok && next.pendingAutoSync {
		next.pendingAutoSync = false
		if autoCmd := next.scheduleAutoSyncCmd(); autoCmd != nil {
			if cmd != nil {
				cmd = tea.Batch(cmd, autoCmd)
			} else {
				cmd = autoCmd
			}
		}
		return next, cmd
	}
	return m2, cmd
}

func (m *Model) scheduleAutoSyncCmd() tea.Cmd {
	if !m.autoSync || !m.authenticated || m.onSyncPush == nil {
		return nil
	}
	m.autoSyncSeq++
	seq := m.autoSyncSeq
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg {
		return autoSyncTickMsg{seq: seq}
	})
}

func (m Model) updateInternal(msg tea.Msg) (tea.Model, tea.Cmd) {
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
		if msg.Type == "tasks.updated" {
			if cmd := m.reloadCurrentTodosCmd(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		if msg.Type == "calendar.updated" && m.onLoadCalendarEvents != nil {
			cmds = append(cmds, loadCalendarEventsCmd(m.onLoadCalendarEvents))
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

	case autoSyncTickMsg:
		if msg.seq != m.autoSyncSeq {
			return m, nil
		}
		if !m.autoSync || !m.authenticated || !m.dirty || m.syncing || m.onSyncPush == nil {
			return m, nil
		}
		m.syncing = true
		return m, runManualSyncCmd("auto-sync", true, m.onSyncPush, nil)

	case manualSyncDoneMsg:
		m.syncing = false
		if msg.err != nil {
			if msg.action == "auto-sync" {
				m.setStatus(fmt.Sprintf("Auto-sync paused: %v", msg.err), true)
			} else {
				m.setStatus(fmt.Sprintf("%s failed: %v", msg.action, msg.err), true)
			}
			return m, nil
		}
		m.reload()
		if msg.action == "auto-sync" {
			m.setStatus("Auto-synced to cloud", false)
		} else {
			m.setStatus(fmt.Sprintf("Cloud %s complete", msg.action), false)
		}
		return m, nil

	case editorFinishedMsg:
		defer os.Remove(msg.tmpPath)
		if msg.err != nil {
			m.setStatus(fmt.Sprintf("Editor (%s) error: %v", msg.editor, msg.err), true)
			return m, nil
		}
		raw, err := os.ReadFile(msg.tmpPath)
		if err != nil {
			m.setStatus("Read edited content failed: "+err.Error(), true)
			return m, nil
		}
		updated := strings.TrimRight(string(raw), "\r\n")
		switch msg.kind {
		case "note":
			for i := range m.payload.Notes {
				if m.payload.Notes[i].ID == msg.id {
					m.payload.Notes[i].Content = updated
					m.payload.Notes[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					m.saveAndNotify(fmt.Sprintf("Saved note from %s", msg.editor))
					break
				}
			}
		case "journal":
			for i := range m.payload.Journals {
				if m.payload.Journals[i].ID == msg.id {
					m.payload.Journals[i].Content = updated
					m.payload.Journals[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					m.saveAndNotify(fmt.Sprintf("Saved journal from %s", msg.editor))
					break
				}
			}
		}
		return m, nil

	case calendarEventsLoadedMsg:
		if msg.err == nil {
			m.calendarEvents = msg.events
		}
		return m, nil

	case taskListsLoadedMsg:
		if msg.err != nil {
			return m, nil
		}
		m.todoLists = msg.lists
		if len(m.todoLists) > 0 {
			found := false
			if m.todoListID != "" {
				for i, l := range m.todoLists {
					if l.ID == m.todoListID {
						m.todoListIdx = i
						m.todoListTitle = l.Title
						found = true
						break
					}
				}
			}
			if !found {
				m.todoListIdx = 0
				m.todoListID = m.todoLists[0].ID
				m.todoListTitle = m.todoLists[0].Title
			}
		}
		return m, nil

	case todosLoadedMsg:
		m.todosLoading = false
		m.todosLoaded = true
		if msg.err != nil {
			m.todosErr = msg.err.Error()
			m.setStatus("Load todos failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.todosErr = ""
		m.todos = msg.items
		if msg.listID != "" {
			m.todoListID = msg.listID
			for i, l := range m.todoLists {
				if l.ID == msg.listID {
					m.todoListIdx = i
					m.todoListTitle = l.Title
					break
				}
			}
		}
		m.todoCursor = clampIndex(m.todoCursor, len(m.visibleTodos()))
		return m, nil

	case todoActionMsg:
		if msg.err != nil {
			m.setStatus("Todo error: "+msg.err.Error(), true)
		} else if msg.status != "" {
			m.setStatus(msg.status, false)
		}
		if msg.reload {
			if cmd := m.reloadCurrentTodosCmd(); cmd != nil {
				m.todosLoading = true
				return m, cmd
			}
		}
		return m, nil

	case focusTickMsg:
		if !m.focusRunning {
			return m, nil
		}
		if m.focusRemaining > 1 {
			m.focusRemaining--
			return m, tickFocusCmd()
		}
		m.focusRemaining = 0
		m.focusRunning = false
		m.recordFocusSession()
		if m.onFocusComplete != nil {
			m.onFocusComplete(m.focusMode, m.focusMinutes)
		}
		return m, nil

	case tea.MouseMsg:
		return m.updateMouse(msg)

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.mode == modeCommand || m.mode == modeSearch {
			return m.updateCommandBar(msg)
		}
		if m.modal != modalNone {
			return m.updateModal(msg)
		}
		if m.showHelp {
			return m.updateHelp(msg)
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

func (m Model) updateHelp(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	if m.pendingKey == "g" {
		m.pendingKey = ""
		count, hasCount := m.consumeCount()
		if k == "g" {
			if hasCount {
				m.helpScroll = count - 1
			} else {
				m.helpScroll = 0
			}
		}
		return m, nil
	}

	if len(k) == 1 && ((k[0] >= '1' && k[0] <= '9') || (k[0] == '0' && m.countBuf != "")) {
		if len(m.countBuf) < 4 {
			m.countBuf += k
		}
		return m, nil
	}

	switch k {
	case "?", "esc", "ctrl+[", "q", "enter":
		m.resetVimSeq()
		m.showHelp = false
		m.helpScroll = 0
	case "g":
		m.pendingKey = "g"
	case "j", "down":
		count, _ := m.consumeCount()
		m.helpScroll += count
	case "k", "up":
		count, _ := m.consumeCount()
		m.helpScroll = max(0, m.helpScroll-count)
	case "ctrl+d":
		count, _ := m.consumeCount()
		m.helpScroll += count * m.halfPageStep()
	case "ctrl+u":
		count, _ := m.consumeCount()
		m.helpScroll = max(0, m.helpScroll-count*m.halfPageStep())
	case "ctrl+f":
		count, _ := m.consumeCount()
		m.helpScroll += count * m.fullPageStep()
	case "ctrl+b":
		count, _ := m.consumeCount()
		m.helpScroll = max(0, m.helpScroll-count*m.fullPageStep())
	case "G":
		count, hasCount := m.consumeCount()
		if hasCount {
			m.helpScroll = count - 1
		} else {
			m.helpScroll = 9999
		}
	default:
		m.resetVimSeq()
	}
	return m, nil
}

func (m Model) updateNormal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	if k == "esc" || k == "ctrl+[" {
		if m.pendingKey != "" || m.countBuf != "" {
			m.resetVimSeq()
			return m, nil
		}
		if m.filter != "" {
			m.filter = ""
			m.noteCursor = 0
			m.habitCursor = 0
			m.journalCursor = 0
			m.todoCursor = 0
			m.detailScroll = 0
			m.noteCheckCursor = 0
			m.setStatus("Filter cleared", false)
		}
		return m, nil
	}

	if m.pendingKey != "" {
		return m.handlePendingKey(k)
	}

	if len(k) == 1 && ((k[0] >= '1' && k[0] <= '9') || (k[0] == '0' && m.countBuf != "")) {
		if len(m.countBuf) < 4 {
			m.countBuf += k
		}
		return m, nil
	}

	switch k {
	case "q":
		m.resetVimSeq()
		return m, tea.Quit
	case "?":
		m.resetVimSeq()
		m.showHelp = true
		m.helpScroll = 0
		return m, nil
	case ":":
		return m, m.openCommandBar(modeCommand, "")
	case "/":
		if m.activeTab == TabNotes || m.activeTab == TabHabits || m.activeTab == TabJournal || m.activeTab == TabTodos {
			return m, m.openCommandBar(modeSearch, m.filter)
		}
		m.resetVimSeq()
		return m, nil
	case "n":
		count, _ := m.consumeCount()
		m.jumpSearch(1, count)
		return m, nil
	case "N":
		count, _ := m.consumeCount()
		m.jumpSearch(-1, count)
		return m, nil
	case "g", "d", "y", "ctrl+w":
		m.pendingKey = k
		return m, nil
	case "tab":
		count, _ := m.consumeCount()
		return m, m.stepTab(count)
	case "shift+tab":
		count, _ := m.consumeCount()
		return m, m.stepTab(-count)
	case "R":
		m.resetVimSeq()
		if m.activeTab == TabTodos {
			var cmds []tea.Cmd
			if m.onLoadTaskLists != nil {
				cmds = append(cmds, loadTaskListsCmd(m.onLoadTaskLists))
			}
			if cmd := m.reloadCurrentTodosCmd(); cmd != nil {
				m.todosLoading = true
				m.todosErr = ""
				m.setStatus("Refreshing todos...", false)
				cmds = append(cmds, cmd)
			}
			if len(cmds) > 0 {
				return m, tea.Batch(cmds...)
			}
		}
		m.reload()
		return m, nil
	case "S":
		m.resetVimSeq()
		return m.startManualSync("sync")
	case "o", "a":
		m.resetVimSeq()
		return m.openNewForActiveTab()
	case "e", "i":
		m.resetVimSeq()
		return m.openEditForActiveTab()
	case "E":
		m.resetVimSeq()
		return m.openExternalEditorForSelected()
	case "ctrl+p":
		m.resetVimSeq()
		m.paletteCursor = 0
		m.openSingleFieldModal(modalPalette, "Search notes, habits, todos, journals, or actions...", "")
		return m, textinput.Blink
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
	case TabTodos:
		return m.updateTodos(msg)
	case TabToday:
		return m.updateToday(msg)
	default:
		switch k {
		case "l", "right":
			count, _ := m.consumeCount()
			return m, m.stepTab(count)
		case "h", "left":
			count, _ := m.consumeCount()
			return m, m.stepTab(-count)
		default:
			m.resetVimSeq()
		}
	}
	return m, nil
}

func (m Model) handlePendingKey(k string) (tea.Model, tea.Cmd) {
	pending := m.pendingKey
	m.pendingKey = ""
	count, hasCount := m.consumeCount()

	switch pending {
	case "g":
		switch k {
		case "g":
			m.jumpToLine(0, count, hasCount)
		case "t":
			if hasCount {
				return m, m.switchTab(Tab(count - 1))
			}
			return m, m.stepTab(1)
		case "T":
			return m, m.stepTab(-count)
		}
	case "d":
		if k == "d" {
			return m.trashSelected()
		}
	case "y":
		if k == "y" {
			m.yankSelected()
		}
	case "ctrl+w":
		switch k {
		case "h", "left":
			m.activePane = paneList
		case "l", "right":
			if m.activeTab == TabNotes || m.activeTab == TabJournal {
				m.activePane = paneDetail
			}
		case "w", "ctrl+w":
			if m.activeTab == TabNotes || m.activeTab == TabJournal {
				if m.activePane == paneList {
					m.activePane = paneDetail
				} else {
					m.activePane = paneList
				}
			}
		}
	}
	return m, nil
}

func (m *Model) jumpToLine(defaultIdx, count int, hasCount bool) {
	target := defaultIdx
	if hasCount {
		target = count - 1
	}

	if m.activeTab == TabNotes && m.activePane == paneDetail {
		notes := m.visibleNotes()
		if len(notes) > 0 && m.noteCursor < len(notes) && len(notes[m.noteCursor].Checklist.Value) > 0 {
			n := len(notes[m.noteCursor].Checklist.Value)
			if !hasCount && defaultIdx < 0 {
				m.noteCheckCursor = max(0, n-1)
			} else {
				m.noteCheckCursor = clampIndex(target, n)
			}
			return
		}
	}

	if (m.activeTab == TabNotes || m.activeTab == TabJournal) && m.activePane == paneDetail {
		if target < 0 {
			m.detailScroll = 0
		} else {
			m.detailScroll = target
		}
		return
	}

	switch m.activeTab {
	case TabNotes:
		n := len(m.visibleNotes())
		if !hasCount && defaultIdx < 0 {
			m.noteCursor = max(0, n-1)
		} else {
			m.noteCursor = clampIndex(target, n)
		}
		m.detailScroll = 0
		m.noteCheckCursor = 0
	case TabHabits:
		n := len(m.visibleHabits())
		if !hasCount && defaultIdx < 0 {
			m.habitCursor = max(0, n-1)
		} else {
			m.habitCursor = clampIndex(target, n)
		}
	case TabJournal:
		n := len(m.visibleJournals())
		if !hasCount && defaultIdx < 0 {
			m.journalCursor = max(0, n-1)
		} else {
			m.journalCursor = clampIndex(target, n)
		}
		m.detailScroll = 0
	case TabTodos:
		n := len(m.visibleTodos())
		if !hasCount && defaultIdx < 0 {
			m.todoCursor = max(0, n-1)
		} else {
			m.todoCursor = clampIndex(target, n)
		}
	}
}

func (m Model) trashSelected() (tea.Model, tea.Cmd) {
	switch m.activeTab {
	case TabNotes:
		notes := m.visibleNotes()
		if len(notes) > 0 && m.noteCursor < len(notes) {
			id := notes[m.noteCursor].ID
			for i := range m.payload.Notes {
				if m.payload.Notes[i].ID == id {
					m.payload.Notes[i].IsTrashed = true
					m.payload.Notes[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					m.undoStack = append(m.undoStack, undoEntry{kind: undoTrashNote, id: id})
					m.saveAndNotify("Note moved to trash (press u to undo)")
					if m.noteCursor > 0 && m.noteCursor >= len(m.visibleNotes()) {
						m.noteCursor--
					}
					m.detailScroll = 0
					m.noteCheckCursor = 0
					break
				}
			}
		}
	case TabJournal:
		entries := m.visibleJournals()
		if len(entries) > 0 && m.journalCursor < len(entries) {
			id := entries[m.journalCursor].ID
			for i := range m.payload.Journals {
				if m.payload.Journals[i].ID == id {
					m.payload.Journals[i].IsTrashed = true
					m.payload.Journals[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					m.undoStack = append(m.undoStack, undoEntry{kind: undoTrashJournal, id: id})
					m.saveAndNotify("Journal moved to trash (press u to undo)")
					if m.journalCursor > 0 && m.journalCursor >= len(m.visibleJournals()) {
						m.journalCursor--
					}
					m.detailScroll = 0
					break
				}
			}
		}
	case TabTodos:
		todos := m.visibleTodos()
		if len(todos) > 0 && m.todoCursor < len(todos) && m.onDeleteTodo != nil {
			td := todos[m.todoCursor]
			listID := td.TaskListID
			if listID == "" {
				listID = m.todoListID
			}
			for i := range m.todos {
				if m.todos[i].ID == td.ID {
					m.todos = slices.Delete(m.todos, i, i+1)
					break
				}
			}
			m.todoCursor = clampIndex(m.todoCursor, len(m.visibleTodos()))
			m.setStatus("Deleting todo...", false)
			return m, deleteTodoCmd(m.onDeleteTodo, listID, td.ID)
		}
	}
	return m, nil
}

func (m *Model) toggleSelectedNoteChecklist() {
	notes := m.visibleNotes()
	if len(notes) == 0 || m.noteCursor >= len(notes) {
		return
	}
	noteID := notes[m.noteCursor].ID
	for i := range m.payload.Notes {
		if m.payload.Notes[i].ID == noteID {
			items := m.payload.Notes[i].Checklist.Value
			if len(items) == 0 {
				m.setStatus("This note has no checklist items", false)
				return
			}
			idx := clampIndex(m.noteCheckCursor, len(items))
			items[idx].IsDone = !items[idx].IsDone
			m.payload.Notes[i].Checklist.Value = items
			m.payload.Notes[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
			state := "unchecked"
			if items[idx].IsDone {
				state = "checked"
			}
			m.saveAndNotify(fmt.Sprintf("Checklist item %s", state))
			return
		}
	}
}

func (m Model) updateNotes(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	notes := m.visibleNotes()
	count, hasCount := m.consumeCount()

	hasChecklist := len(notes) > 0 && m.noteCursor < len(notes) && len(notes[m.noteCursor].Checklist.Value) > 0
	checklistLen := 0
	if hasChecklist {
		checklistLen = len(notes[m.noteCursor].Checklist.Value)
	}

	switch msg.String() {
	case "h", "left":
		m.activePane = paneList
	case "l", "right":
		m.activePane = paneDetail
	case "j", "down":
		if m.activePane == paneDetail {
			if hasChecklist {
				m.noteCheckCursor = clampIndex(m.noteCheckCursor+count, checklistLen)
			} else {
				m.detailScroll += count
			}
		} else if len(notes) > 0 {
			m.noteCursor = clampIndex(m.noteCursor+count, len(notes))
			m.detailScroll = 0
			m.noteCheckCursor = 0
		}
	case "k", "up":
		if m.activePane == paneDetail {
			if hasChecklist {
				m.noteCheckCursor = clampIndex(m.noteCheckCursor-count, checklistLen)
			} else {
				m.detailScroll = max(0, m.detailScroll-count)
			}
		} else if len(notes) > 0 {
			m.noteCursor = clampIndex(m.noteCursor-count, len(notes))
			m.detailScroll = 0
			m.noteCheckCursor = 0
		}
	case " ", "enter", "x":
		if m.activePane == paneDetail {
			m.toggleSelectedNoteChecklist()
		}
	case "ctrl+d":
		step := count * m.halfPageStep()
		if m.activePane == paneDetail {
			m.detailScroll += step
		} else if len(notes) > 0 {
			m.noteCursor = clampIndex(m.noteCursor+step, len(notes))
			m.detailScroll = 0
			m.noteCheckCursor = 0
		}
	case "ctrl+u":
		step := count * m.halfPageStep()
		if m.activePane == paneDetail {
			m.detailScroll = max(0, m.detailScroll-step)
		} else if len(notes) > 0 {
			m.noteCursor = clampIndex(m.noteCursor-step, len(notes))
			m.detailScroll = 0
			m.noteCheckCursor = 0
		}
	case "ctrl+f":
		step := count * m.fullPageStep()
		if m.activePane == paneDetail {
			m.detailScroll += step
		} else if len(notes) > 0 {
			m.noteCursor = clampIndex(m.noteCursor+step, len(notes))
			m.detailScroll = 0
			m.noteCheckCursor = 0
		}
	case "ctrl+b":
		step := count * m.fullPageStep()
		if m.activePane == paneDetail {
			m.detailScroll = max(0, m.detailScroll-step)
		} else if len(notes) > 0 {
			m.noteCursor = clampIndex(m.noteCursor-step, len(notes))
			m.detailScroll = 0
			m.noteCheckCursor = 0
		}
	case "G":
		m.jumpToLine(-1, count, hasCount)
	case "0":
		m.jumpToLine(0, 1, false)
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
	case "u":
		m.undoLastAction()
	}
	return m, nil
}

func (m Model) updateHabits(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	habits := m.visibleHabits()
	count, hasCount := m.consumeCount()

	switch msg.String() {
	case "l", "right":
		return m, m.stepTab(count)
	case "h", "left":
		return m, m.stepTab(-count)
	case "j", "down":
		if len(habits) > 0 {
			m.habitCursor = clampIndex(m.habitCursor+count, len(habits))
		}
	case "k", "up":
		if len(habits) > 0 {
			m.habitCursor = clampIndex(m.habitCursor-count, len(habits))
		}
	case "ctrl+d":
		if len(habits) > 0 {
			m.habitCursor = clampIndex(m.habitCursor+count*m.halfPageStep(), len(habits))
		}
	case "ctrl+u":
		if len(habits) > 0 {
			m.habitCursor = clampIndex(m.habitCursor-count*m.halfPageStep(), len(habits))
		}
	case "ctrl+f":
		if len(habits) > 0 {
			m.habitCursor = clampIndex(m.habitCursor+count*m.fullPageStep(), len(habits))
		}
	case "ctrl+b":
		if len(habits) > 0 {
			m.habitCursor = clampIndex(m.habitCursor-count*m.fullPageStep(), len(habits))
		}
	case "G":
		m.jumpToLine(-1, count, hasCount)
	case "0":
		m.jumpToLine(0, 1, false)
	case " ", "enter", "x":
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
	count, _ := m.consumeCount()

	switch msg.String() {
	case "l", "right":
		return m, m.stepTab(count)
	case "h", "left":
		return m, m.stepTab(-count)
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
			m.focusMinutes = min(180, m.focusMinutes+5*count)
			m.focusRemaining = m.focusMinutes * 60
		}
	case "-", "_":
		if !m.focusRunning && m.focusMinutes > 5 {
			m.focusMinutes = max(5, m.focusMinutes-5*count)
			m.focusRemaining = m.focusMinutes * 60
		}
	case "t":
		m.openSingleFieldModal(modalFocusTask, "Focus task label (leave empty to clear)...", m.focusTaskTitle)
		return m, textinput.Blink
	case "s":
		m.focusRunning = false
		m.recordFocusSession()
	}
	return m, nil
}

func (m Model) updateJournal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	entries := m.visibleJournals()
	count, hasCount := m.consumeCount()

	switch msg.String() {
	case "h", "left":
		m.activePane = paneList
	case "l", "right":
		m.activePane = paneDetail
	case "j", "down":
		if m.activePane == paneDetail {
			m.detailScroll += count
		} else if len(entries) > 0 {
			m.journalCursor = clampIndex(m.journalCursor+count, len(entries))
			m.detailScroll = 0
		}
	case "k", "up":
		if m.activePane == paneDetail {
			m.detailScroll = max(0, m.detailScroll-count)
		} else if len(entries) > 0 {
			m.journalCursor = clampIndex(m.journalCursor-count, len(entries))
			m.detailScroll = 0
		}
	case "ctrl+d":
		step := count * m.halfPageStep()
		if m.activePane == paneDetail {
			m.detailScroll += step
		} else if len(entries) > 0 {
			m.journalCursor = clampIndex(m.journalCursor+step, len(entries))
			m.detailScroll = 0
		}
	case "ctrl+u":
		step := count * m.halfPageStep()
		if m.activePane == paneDetail {
			m.detailScroll = max(0, m.detailScroll-step)
		} else if len(entries) > 0 {
			m.journalCursor = clampIndex(m.journalCursor-step, len(entries))
			m.detailScroll = 0
		}
	case "ctrl+f":
		step := count * m.fullPageStep()
		if m.activePane == paneDetail {
			m.detailScroll += step
		} else if len(entries) > 0 {
			m.journalCursor = clampIndex(m.journalCursor+step, len(entries))
			m.detailScroll = 0
		}
	case "ctrl+b":
		step := count * m.fullPageStep()
		if m.activePane == paneDetail {
			m.detailScroll = max(0, m.detailScroll-step)
		} else if len(entries) > 0 {
			m.journalCursor = clampIndex(m.journalCursor-step, len(entries))
			m.detailScroll = 0
		}
	case "G":
		m.jumpToLine(-1, count, hasCount)
	case "0":
		m.jumpToLine(0, 1, false)
	case "u":
		m.undoLastAction()
	}
	return m, nil
}

func (m Model) updateToday(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	habits := m.visibleHabits()
	count, _ := m.consumeCount()

	switch msg.String() {
	case "l", "right":
		return m, m.stepTab(count)
	case "h", "left":
		return m, m.stepTab(-count)
	case "j", "down":
		if len(habits) > 0 {
			m.habitCursor = clampIndex(m.habitCursor+count, len(habits))
		}
	case "k", "up":
		if len(habits) > 0 {
			m.habitCursor = clampIndex(m.habitCursor-count, len(habits))
		}
	case " ", "enter", "x":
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

func (m Model) updateTodos(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	todos := m.visibleTodos()
	count, hasCount := m.consumeCount()

	switch msg.String() {
	case "l", "right":
		return m, m.stepTab(count)
	case "h", "left":
		return m, m.stepTab(-count)
	case "j", "down":
		if len(todos) > 0 {
			m.todoCursor = clampIndex(m.todoCursor+count, len(todos))
		}
	case "k", "up":
		if len(todos) > 0 {
			m.todoCursor = clampIndex(m.todoCursor-count, len(todos))
		}
	case "ctrl+d":
		if len(todos) > 0 {
			m.todoCursor = clampIndex(m.todoCursor+count*m.halfPageStep(), len(todos))
		}
	case "ctrl+u":
		if len(todos) > 0 {
			m.todoCursor = clampIndex(m.todoCursor-count*m.halfPageStep(), len(todos))
		}
	case "ctrl+f":
		if len(todos) > 0 {
			m.todoCursor = clampIndex(m.todoCursor+count*m.fullPageStep(), len(todos))
		}
	case "ctrl+b":
		if len(todos) > 0 {
			m.todoCursor = clampIndex(m.todoCursor-count*m.fullPageStep(), len(todos))
		}
	case "G":
		m.jumpToLine(-1, count, hasCount)
	case "0":
		m.jumpToLine(0, 1, false)
	case "L":
		return m, m.cycleTodoList(count)
	case "f":
		if len(todos) > 0 && m.todoCursor < len(todos) {
			td := todos[m.todoCursor]
			m.focusTaskTitle = td.Title
			m.focusMode = model.FocusModeFocus
			if m.focusMinutes <= 0 {
				m.focusMinutes = 25
			}
			m.focusRemaining = m.focusMinutes * 60
			m.focusRunning = true
			m.switchTab(TabFocus)
			m.setStatus(fmt.Sprintf("Focusing on %q", truncateText(td.Title, 32)), false)
			return m, tickFocusCmd()
		}
	case "t", "T":
		if len(todos) > 0 && m.todoCursor < len(todos) {
			if m.onUpdateTodo == nil {
				m.setStatus("Todo due date update is not configured", true)
				return m, nil
			}
			td := todos[m.todoCursor]
			if td.TaskListID == "" {
				td.TaskListID = m.todoListID
			}
			var newDue, okMsg string
			if msg.String() == "t" {
				todayKey := store.DateKey(m.now())
				if td.Due == todayKey {
					newDue = ""
					td.DueTime = ""
					okMsg = "Cleared todo due date"
				} else {
					newDue = todayKey
					okMsg = "Due date set to today (" + todayKey + ")"
				}
			} else {
				tomorrowKey := store.DateKey(m.now().AddDate(0, 0, 1))
				newDue = tomorrowKey
				okMsg = "Due date set to tomorrow (" + tomorrowKey + ")"
			}
			td.Due = newDue
			for i := range m.todos {
				if m.todos[i].ID == td.ID {
					m.todos[i].Due = newDue
					if newDue == "" {
						m.todos[i].DueTime = ""
					}
					break
				}
			}
			m.setStatus("Updating due date...", false)
			return m, updateTodoCmd(m.onUpdateTodo, td, okMsg)
		}
	case "p":
		if len(todos) > 0 && m.todoCursor < len(todos) {
			if m.onUpdateTodo == nil {
				m.setStatus("Todo priority update is not configured", true)
				return m, nil
			}
			td := todos[m.todoCursor]
			nextPrio := nextTaskPriority(td.Priority)
			if td.TaskListID == "" {
				td.TaskListID = m.todoListID
			}
			td.Priority = nextPrio
			for i := range m.todos {
				if m.todos[i].ID == td.ID {
					m.todos[i].Priority = nextPrio
					break
				}
			}
			label := string(nextPrio)
			m.setStatus("Updating priority...", false)
			return m, updateTodoCmd(m.onUpdateTodo, td, fmt.Sprintf("Priority set to %s", label))
		}
	case " ", "enter", "x":
		if len(todos) > 0 && m.todoCursor < len(todos) && m.onToggleTodo != nil {
			td := todos[m.todoCursor]
			newCompleted := !td.IsCompleted
			listID := td.TaskListID
			if listID == "" {
				listID = m.todoListID
			}
			for i := range m.todos {
				if m.todos[i].ID == td.ID {
					m.todos[i].IsCompleted = newCompleted
					if newCompleted {
						m.todos[i].Status = model.TaskStatusDone
					} else {
						m.todos[i].Status = model.TaskStatusTodo
					}
					break
				}
			}
			m.setStatus("Updating todo...", false)
			return m, toggleTodoCmd(m.onToggleTodo, listID, td.ID, newCompleted)
		}
	}
	return m, nil
}

func (m *Model) cycleTodoList(delta int) tea.Cmd {
	if len(m.todoLists) == 0 {
		if m.onLoadTaskLists != nil {
			m.setStatus("Loading Google Tasks lists...", false)
			return loadTaskListsCmd(m.onLoadTaskLists)
		}
		m.setStatus("No Google Tasks lists available", true)
		return nil
	}
	if len(m.todoLists) == 1 {
		m.setStatus(fmt.Sprintf("Only one list: %s", m.todoLists[0].Title), false)
		return nil
	}
	m.todoListIdx = wrapIndex(m.todoListIdx+delta, len(m.todoLists))
	next := m.todoLists[m.todoListIdx]
	return m.selectTodoList(next)
}

func (m *Model) selectTodoList(target model.TaskList) tea.Cmd {
	m.todoListID = target.ID
	m.todoListTitle = target.Title
	m.todoCursor = 0
	m.todosErr = ""
	m.setStatus(fmt.Sprintf("Switched list to %q", target.Title), false)
	if m.onLoadTodosForList != nil {
		m.todosLoading = true
		return loadTodosForListCmd(m.onLoadTodosForList, target.ID)
	}
	return nil
}

func (m *Model) openSingleFieldModal(kind modalKind, placeholder, initialTitle string) {
	m.modal = kind
	m.mode = modeInsert
	m.modalFocus = 0
	m.titleInput.SetValue(initialTitle)
	m.titleInput.CursorEnd()
	m.titleInput.Placeholder = placeholder
	m.titleInput.Focus()
	m.bodyInput.Blur()
}

func (m *Model) openTwoFieldModal(kind modalKind, titlePH, bodyPH, initialTitle, initialBody string) {
	m.modal = kind
	m.mode = modeInsert
	m.modalFocus = 0
	m.titleInput.SetValue(initialTitle)
	m.titleInput.CursorEnd()
	m.titleInput.Placeholder = titlePH
	m.bodyInput.SetValue(initialBody)
	m.bodyInput.CursorEnd()
	m.bodyInput.Placeholder = bodyPH
	m.titleInput.Focus()
	m.bodyInput.Blur()
}

func (m *Model) closeModal() {
	m.modal = modalNone
	m.mode = modeNormal
	m.editingID = ""
	m.titleInput.Blur()
	m.bodyInput.Blur()
}

func (m Model) isTwoFieldModal() bool {
	switch m.modal {
	case modalAddNote, modalEditNote, modalAddJournal, modalEditJournal, modalAddTodo, modalEditTodo:
		return true
	default:
		return false
	}
}

func (m Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.modal != modalNone {
		return m, nil
	}
	if m.showHelp {
		if msg.Action == tea.MouseActionPress {
			switch msg.Button {
			case tea.MouseButtonWheelDown:
				m.helpScroll += 3
			case tea.MouseButtonWheelUp:
				m.helpScroll = max(0, m.helpScroll-3)
			}
		}
		return m, nil
	}
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelDown:
		return m.mouseScroll(3), nil
	case tea.MouseButtonWheelUp:
		return m.mouseScroll(-3), nil
	case tea.MouseButtonLeft:
		if msg.Y == 0 {
			// Header layout: " hihuu " (7) + "  " (2) + tabs (" %d:%s " + " ")
			x := 9
			for i, name := range tabNames {
				w := len(fmt.Sprintf(" %d:%s ", i+1, name))
				if msg.X >= x && msg.X < x+w {
					return m, m.switchTab(Tab(i))
				}
				x += w + 1
			}
		}
	}
	return m, nil
}

func (m Model) mouseScroll(delta int) Model {
	switch m.activeTab {
	case TabToday, TabHabits:
		if n := len(m.visibleHabits()); n > 0 {
			m.habitCursor = clampIndex(m.habitCursor+delta, n)
		}
	case TabTodos:
		if n := len(m.visibleTodos()); n > 0 {
			m.todoCursor = clampIndex(m.todoCursor+delta, n)
		}
	case TabNotes:
		if m.activePane == paneDetail {
			m.detailScroll = max(0, m.detailScroll+delta)
		} else if n := len(m.visibleNotes()); n > 0 {
			m.noteCursor = clampIndex(m.noteCursor+delta, n)
			m.detailScroll = 0
			m.noteCheckCursor = 0
		}
	case TabJournal:
		if m.activePane == paneDetail {
			m.detailScroll = max(0, m.detailScroll+delta)
		} else if n := len(m.visibleJournals()); n > 0 {
			m.journalCursor = clampIndex(m.journalCursor+delta, n)
			m.detailScroll = 0
		}
	}
	return m
}

func (m Model) updateModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.modal == modalPalette {
		entries := m.paletteEntries(m.titleInput.Value())
		switch msg.String() {
		case "esc", "ctrl+[", "ctrl+p":
			m.closeModal()
			return m, nil
		case "down", "ctrl+j", "ctrl+n":
			if len(entries) > 0 {
				m.paletteCursor = clampIndex(m.paletteCursor+1, len(entries))
			}
			return m, nil
		case "up", "ctrl+k":
			if len(entries) > 0 {
				m.paletteCursor = clampIndex(m.paletteCursor-1, len(entries))
			}
			return m, nil
		case "enter":
			if len(entries) == 0 {
				m.closeModal()
				return m, nil
			}
			idx := clampIndex(m.paletteCursor, len(entries))
			cmd := m.executePaletteEntry(entries[idx])
			return m, cmd
		}
		if applyInsertEditingKey(&m.titleInput, msg) {
			m.paletteCursor = 0
			return m, nil
		}
		var cmd tea.Cmd
		m.titleInput, cmd = m.titleInput.Update(msg)
		m.paletteCursor = 0
		return m, cmd
	}

	switch msg.String() {
	case "esc", "ctrl+[":
		m.closeModal()
		return m, nil

	case "tab", "shift+tab", "ctrl+n", "ctrl+p":
		if m.isTwoFieldModal() {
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

	case "enter", "ctrl+s":
		switch m.modal {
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
			m.closeModal()
			m.saveAndNotify(fmt.Sprintf("Added habit %q", title))
			return m, nil

		case modalEditHabit:
			title := strings.TrimSpace(m.titleInput.Value())
			if title == "" {
				m.setStatus("Habit title cannot be empty", true)
				return m, nil
			}
			for i := range m.payload.Habits {
				if m.payload.Habits[i].ID == m.editingID {
					m.payload.Habits[i].Title = title
					m.payload.Habits[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					break
				}
			}
			m.closeModal()
			m.saveAndNotify(fmt.Sprintf("Updated habit %q", title))
			return m, nil

		case modalAddNote:
			if m.modalFocus == 0 && strings.TrimSpace(m.titleInput.Value()) != "" && m.bodyInput.Value() == "" {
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

		case modalEditNote:
			title := strings.TrimSpace(m.titleInput.Value())
			body := strings.TrimSpace(m.bodyInput.Value())
			if title == "" && body == "" {
				m.setStatus("Note title or content is required", true)
				return m, nil
			}
			for i := range m.payload.Notes {
				if m.payload.Notes[i].ID == m.editingID {
					m.payload.Notes[i].Title = title
					m.payload.Notes[i].Content = body
					m.payload.Notes[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					break
				}
			}
			m.closeModal()
			m.saveAndNotify("Updated note")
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
			m.closeModal()
			m.saveAndNotify("Added journal entry")
			return m, nil

		case modalEditJournal:
			title := strings.TrimSpace(m.titleInput.Value())
			body := strings.TrimSpace(m.bodyInput.Value())
			if title == "" && body == "" {
				m.setStatus("Journal title or content is required", true)
				return m, nil
			}
			for i := range m.payload.Journals {
				if m.payload.Journals[i].ID == m.editingID {
					m.payload.Journals[i].Title = title
					m.payload.Journals[i].Content = body
					m.payload.Journals[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
					break
				}
			}
			m.closeModal()
			m.saveAndNotify("Updated journal entry")
			return m, nil

		case modalAddTodo:
			title := strings.TrimSpace(m.titleInput.Value())
			notes := strings.TrimSpace(m.bodyInput.Value())
			if title == "" {
				m.setStatus("Todo title cannot be empty", true)
				return m, nil
			}
			m.closeModal()
			if m.onAddTodo == nil {
				m.setStatus("Google Tasks is not configured", true)
				return m, nil
			}
			m.setStatus("Adding todo...", false)
			return m, addTodoCmd(m.onAddTodo, m.todoListID, title, notes)

		case modalEditTodo:
			title := strings.TrimSpace(m.titleInput.Value())
			notes := strings.TrimSpace(m.bodyInput.Value())
			if title == "" {
				m.setStatus("Todo title cannot be empty", true)
				return m, nil
			}
			editID := m.editingID
			var updated model.TaskItem
			found := false
			for i := range m.todos {
				if m.todos[i].ID == editID {
					m.todos[i].Title = title
					m.todos[i].Notes = notes
					updated = m.todos[i]
					found = true
					break
				}
			}
			m.closeModal()
			if !found {
				m.setStatus("Selected todo not found", true)
				return m, nil
			}
			if updated.TaskListID == "" {
				updated.TaskListID = m.todoListID
			}
			if m.onUpdateTodo == nil {
				m.setStatus("Google Tasks update is not configured", true)
				return m, nil
			}
			m.setStatus("Updating todo...", false)
			return m, updateTodoCmd(m.onUpdateTodo, updated, fmt.Sprintf("Updated todo %q", title))

		case modalFocusTask:
			m.focusTaskTitle = strings.TrimSpace(m.titleInput.Value())
			m.closeModal()
			if m.focusTaskTitle == "" {
				m.setStatus("Cleared focus task label", false)
			} else {
				m.setStatus(fmt.Sprintf("Focus task set to %q", truncateText(m.focusTaskTitle, 32)), false)
			}
			return m, nil
		}
	}

	var cmd tea.Cmd
	if m.isTwoFieldModal() && m.modalFocus == 1 {
		if applyInsertEditingKey(&m.bodyInput, msg) {
			return m, nil
		}
		m.bodyInput, cmd = m.bodyInput.Update(msg)
	} else {
		if applyInsertEditingKey(&m.titleInput, msg) {
			return m, nil
		}
		m.titleInput, cmd = m.titleInput.Update(msg)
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
	m.closeModal()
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
	var taskPtr *string
	if tt := strings.TrimSpace(m.focusTaskTitle); tt != "" {
		taskPtr = &tt
	}
	sess := model.FocusSession{
		ID:              id,
		UserID:          m.userID,
		Mode:            m.focusMode,
		DurationMinutes: m.focusMinutes,
		TaskTitle:       taskPtr,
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
	if m.autoSync && m.authenticated && m.onSyncPush != nil {
		m.pendingAutoSync = true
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
	q := strings.ToLower(m.filter)
	out := make([]model.Habit, 0, len(m.payload.Habits))
	for _, h := range m.payload.Habits {
		if bool(h.IsArchived) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(h.Title + " " + h.Description + " " + h.Category)
			if !strings.Contains(hay, q) {
				continue
			}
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

func (m Model) visibleTodos() []model.TaskItem {
	q := strings.ToLower(m.filter)
	out := make([]model.TaskItem, 0, len(m.todos))
	for _, t := range m.todos {
		if q != "" {
			hay := strings.ToLower(t.Title + " " + t.Notes + " " + t.Due)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b model.TaskItem) int {
		if a.IsCompleted != b.IsCompleted {
			if !a.IsCompleted {
				return -1
			}
			return 1
		}
		if a.Priority.SortWeight() != b.Priority.SortWeight() {
			if a.Priority.SortWeight() < b.Priority.SortWeight() {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return out
}

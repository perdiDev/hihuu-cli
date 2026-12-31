package tui

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/perdidev/hihuu-cli/internal/model"
)

type vimMode int

const (
	modeNormal vimMode = iota
	modeInsert
	modeCommand
	modeSearch
)

func (vm vimMode) String() string {
	switch vm {
	case modeInsert:
		return "INSERT"
	case modeCommand:
		return "COMMAND"
	case modeSearch:
		return "SEARCH"
	default:
		return "NORMAL"
	}
}

type paneFocus int

const (
	paneList paneFocus = iota
	paneDetail
)

type undoKind int

const (
	undoTrashNote undoKind = iota
	undoTrashJournal
)

type undoEntry struct {
	kind undoKind
	id   string
}

func (m *Model) resetVimSeq() {
	m.pendingKey = ""
	m.countBuf = ""
}

func (m *Model) consumeCount() (int, bool) {
	if m.countBuf == "" {
		return 1, false
	}
	n, err := strconv.Atoi(m.countBuf)
	m.countBuf = ""
	if err != nil || n < 1 {
		return 1, true
	}
	return n, true
}

func (m Model) pendingIndicator() string {
	p := m.pendingKey
	if p == "ctrl+w" {
		p = "^W"
	}
	return m.countBuf + p
}

func (m Model) approxBodyHeight() int {
	h := m.height
	if h < 18 {
		h = 18
	}
	bh := h - 3
	if bh < 1 {
		bh = 1
	}
	return bh
}

func (m Model) halfPageStep() int {
	step := (m.approxBodyHeight() - 4) / 2
	if step < 1 {
		step = 1
	}
	return step
}

func (m Model) fullPageStep() int {
	step := m.approxBodyHeight() - 4
	if step < 1 {
		step = 1
	}
	return step
}

func (m *Model) switchTab(tab Tab) tea.Cmd {
	if tab < TabToday {
		tab = TabToday
	}
	if int(tab) >= len(tabNames) {
		tab = Tab(len(tabNames) - 1)
	}
	m.activeTab = tab
	m.activePane = paneList
	m.detailScroll = 0
	m.noteCheckCursor = 0
	if tab == TabTodos && !m.todosLoaded && !m.todosLoading {
		var cmds []tea.Cmd
		if len(m.todoLists) == 0 && m.authenticated && m.onLoadTaskLists != nil {
			cmds = append(cmds, loadTaskListsCmd(m.onLoadTaskLists))
		}
		if cmd := m.reloadCurrentTodosCmd(); cmd != nil {
			m.todosLoading = true
			m.todosErr = ""
			cmds = append(cmds, cmd)
		}
		if len(cmds) > 0 {
			return tea.Batch(cmds...)
		}
	}
	return nil
}

func (m *Model) stepTab(delta int) tea.Cmd {
	n := len(tabNames)
	next := (int(m.activeTab) + delta) % n
	if next < 0 {
		next += n
	}
	return m.switchTab(Tab(next))
}

func (m *Model) openCommandBar(mode vimMode, initial string) tea.Cmd {
	m.resetVimSeq()
	m.mode = mode
	m.cmdInput.SetValue(initial)
	m.cmdInput.CursorEnd()
	m.cmdInput.Focus()
	return textinput.Blink
}

func (m *Model) closeCommandBar() {
	m.mode = modeNormal
	m.cmdInput.Blur()
	m.cmdInput.SetValue("")
}

func (m Model) updateCommandBar(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+[":
		m.closeCommandBar()
		return m, nil
	case "enter":
		val := strings.TrimSpace(m.cmdInput.Value())
		wasMode := m.mode
		m.closeCommandBar()
		if wasMode == modeCommand {
			return m.executeCommand(val)
		}
		return m.applySearch(val), nil
	}

	if applyInsertEditingKey(&m.cmdInput, msg) {
		return m, nil
	}
	var cmd tea.Cmd
	m.cmdInput, cmd = m.cmdInput.Update(msg)
	return m, cmd
}

func (m Model) applySearch(query string) Model {
	m.filter = query
	m.noteCursor = 0
	m.habitCursor = 0
	m.journalCursor = 0
	m.todoCursor = 0
	m.detailScroll = 0
	m.noteCheckCursor = 0
	if query != "" {
		m.lastSearch = query
		m.setStatus(fmt.Sprintf("/%s", query), false)
	} else {
		m.setStatus("Search cleared", false)
	}
	return m
}

func (m Model) executeCommand(raw string) (tea.Model, tea.Cmd) {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, ":"))
	if raw == "" {
		return m, nil
	}

	fields := strings.Fields(raw)
	cmd := strings.ToLower(fields[0])
	args := fields[1:]

	switch cmd {
	case "q", "quit", "qa", "q!":
		return m, tea.Quit
	case "w", "write":
		m.saveAndNotify("Saved local store")
		return m, nil
	case "wq", "x":
		m.saveAndNotify("Saved local store")
		return m, tea.Quit
	case "e", "e!", "reload":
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
	case "list", "lists":
		if m.activeTab != TabTodos {
			m.switchTab(TabTodos)
		}
		if len(args) > 0 && len(m.todoLists) > 0 {
			query := strings.ToLower(strings.Join(args, " "))
			if idx, err := strconv.Atoi(query); err == nil && idx >= 1 && idx <= len(m.todoLists) {
				m.todoListIdx = idx - 1
				return m, m.selectTodoList(m.todoLists[m.todoListIdx])
			}
			for i, l := range m.todoLists {
				if strings.Contains(strings.ToLower(l.Title), query) || l.ID == query {
					m.todoListIdx = i
					return m, m.selectTodoList(l)
				}
			}
			m.setStatus(fmt.Sprintf("Task list %q not found", strings.Join(args, " ")), true)
			return m, nil
		}
		return m, m.cycleTodoList(1)
	case "sync":
		return m.startManualSync("sync")
	case "push":
		return m.startManualSync("push")
	case "pull":
		return m.startManualSync("pull")
	case "autosync":
		if len(fields) > 1 {
			switch strings.ToLower(fields[1]) {
			case "on", "true", "1":
				m.autoSync = true
			case "off", "false", "0":
				m.autoSync = false
			default:
				m.setStatus("Usage: :autosync [on|off]", true)
				return m, nil
			}
		} else {
			m.autoSync = !m.autoSync
		}
		if m.autoSync {
			m.setStatus("Auto-sync enabled (3s debounce)", false)
			if m.dirty && m.authenticated && m.onSyncPush != nil {
				m.pendingAutoSync = true
			}
		} else {
			m.setStatus("Auto-sync disabled", false)
		}
		return m, nil
	case "login":
		m.wantLogin = true
		return m, tea.Quit
	case "h", "help":
		m.showHelp = true
		m.helpScroll = 0
		return m, nil
	case "noh", "nohlsearch":
		m.filter = ""
		m.noteCursor = 0
		m.habitCursor = 0
		m.journalCursor = 0
		m.todoCursor = 0
		m.detailScroll = 0
		m.noteCheckCursor = 0
		m.setStatus("Search/filter cleared", false)
		return m, nil
	case "bn", "bnext", "tabn", "tabnext":
		return m, m.stepTab(1)
	case "bp", "bprev", "tabp", "tabprev":
		return m, m.stepTab(-1)
	case "1", "2", "3", "4", "5", "6":
		idx, _ := strconv.Atoi(cmd)
		return m, m.switchTab(Tab(idx - 1))
	case "tab", "t":
		if len(args) == 0 {
			m.setStatus("Usage: :tab <today|todos|habits|focus|notes|journal>", true)
			return m, nil
		}
		tab, err := ParseTab(args[0])
		if err != nil {
			m.setStatus(err.Error(), true)
			return m, nil
		}
		return m, m.switchTab(tab)
	case "new", "add":
		return m.openNewForActiveTab()
	case "edit":
		return m.openEditForActiveTab()
	case "edit!", "nvim", "editor":
		return m.openExternalEditorForSelected()
	default:
		if tab, err := ParseTab(cmd); err == nil {
			return m, m.switchTab(tab)
		}
		m.setStatus(fmt.Sprintf("E492: Not an editor command: %s", cmd), true)
		return m, nil
	}
}

func (m Model) startManualSync(action string) (tea.Model, tea.Cmd) {
	if !m.authenticated {
		m.setStatus("Not logged in — run :login first", true)
		return m, nil
	}
	if m.syncing {
		m.setStatus("Sync already in progress...", false)
		return m, nil
	}
	switch action {
	case "push":
		if m.onSyncPush == nil {
			m.setStatus("Sync push is not configured", true)
			return m, nil
		}
	case "pull":
		if m.onSyncPull == nil {
			m.setStatus("Sync pull is not configured", true)
			return m, nil
		}
	default:
		if m.onSyncPush == nil && m.onSyncPull == nil {
			m.setStatus("Cloud sync is not configured", true)
			return m, nil
		}
	}

	m.syncing = true
	m.setStatus(fmt.Sprintf("Running %s...", action), false)
	return m, runManualSyncCmd(action, m.dirty, m.onSyncPush, m.onSyncPull)
}

func resolveExternalEditor() string {
	if e := strings.TrimSpace(os.Getenv("VISUAL")); e != "" {
		return e
	}
	if e := strings.TrimSpace(os.Getenv("EDITOR")); e != "" {
		return e
	}
	if _, err := exec.LookPath("nvim"); err == nil {
		return "nvim"
	}
	return "vi"
}

func (m Model) openExternalEditorForSelected() (tea.Model, tea.Cmd) {
	var kind, id, initial string
	switch m.activeTab {
	case TabNotes:
		notes := m.visibleNotes()
		if len(notes) == 0 || m.noteCursor >= len(notes) {
			m.setStatus("No note selected to open in editor", true)
			return m, nil
		}
		n := notes[m.noteCursor]
		kind = "note"
		id = n.ID
		initial = n.Content
	case TabJournal:
		entries := m.visibleJournals()
		if len(entries) == 0 || m.journalCursor >= len(entries) {
			m.setStatus("No journal entry selected to open in editor", true)
			return m, nil
		}
		j := entries[m.journalCursor]
		kind = "journal"
		id = j.ID
		initial = j.Content
	default:
		m.setStatus("External editor is available on Notes and Journal tabs", false)
		return m, nil
	}

	tmp, err := os.CreateTemp("", "hihuu-tui-*.md")
	if err != nil {
		m.setStatus("Create temp file failed: "+err.Error(), true)
		return m, nil
	}
	tmpPath := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		m.setStatus("Prepare temp file failed: "+err.Error(), true)
		return m, nil
	}
	if _, err := tmp.WriteString(initial); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		m.setStatus("Write temp file failed: "+err.Error(), true)
		return m, nil
	}
	_ = tmp.Close()

	editor := resolveExternalEditor()
	parts := strings.Fields(editor)
	c := exec.Command(parts[0], append(parts[1:], tmpPath)...)
	return m, tea.ExecProcess(c, func(execErr error) tea.Msg {
		return editorFinishedMsg{
			kind:    kind,
			id:      id,
			tmpPath: tmpPath,
			editor:  parts[0],
			err:     execErr,
		}
	})
}

func (m Model) openNewForActiveTab() (tea.Model, tea.Cmd) {
	switch m.activeTab {
	case TabToday:
		m.switchTab(TabNotes)
		m.openTwoFieldModal(modalAddNote, "Note title...", "Note content (optional)...", "", "")
		return m, textinput.Blink
	case TabNotes:
		m.openTwoFieldModal(modalAddNote, "Note title...", "Note content (optional)...", "", "")
		return m, textinput.Blink
	case TabHabits:
		m.openSingleFieldModal(modalAddHabit, "Habit title...", "")
		return m, textinput.Blink
	case TabJournal:
		m.openTwoFieldModal(modalAddJournal, "Journal title...", "Write your reflection...", "", "")
		return m, textinput.Blink
	case TabTodos:
		if !m.authenticated || m.onAddTodo == nil {
			m.setStatus("Sign in & connect Google Tasks (:login) to add todos", true)
			return m, nil
		}
		m.openTwoFieldModal(modalAddTodo, "Todo title...", "Notes (optional)...", "", "")
		return m, textinput.Blink
	default:
		m.setStatus("Use Space to start/pause focus timer", false)
		return m, nil
	}
}

func (m Model) openEditForActiveTab() (tea.Model, tea.Cmd) {
	switch m.activeTab {
	case TabNotes:
		notes := m.visibleNotes()
		if len(notes) == 0 || m.noteCursor >= len(notes) {
			m.setStatus("No note selected to edit", true)
			return m, nil
		}
		n := notes[m.noteCursor]
		m.editingID = n.ID
		m.openTwoFieldModal(modalEditNote, "Note title...", "Note content (optional)...", n.Title, n.Content)
		return m, textinput.Blink
	case TabHabits:
		habits := m.visibleHabits()
		if len(habits) == 0 || m.habitCursor >= len(habits) {
			m.setStatus("No habit selected to edit", true)
			return m, nil
		}
		h := habits[m.habitCursor]
		m.editingID = h.ID
		m.openSingleFieldModal(modalEditHabit, "Habit title...", h.Title)
		return m, textinput.Blink
	case TabJournal:
		entries := m.visibleJournals()
		if len(entries) == 0 || m.journalCursor >= len(entries) {
			m.setStatus("No journal entry selected to edit", true)
			return m, nil
		}
		j := entries[m.journalCursor]
		m.editingID = j.ID
		m.openTwoFieldModal(modalEditJournal, "Journal title...", "Write your reflection...", j.Title, j.Content)
		return m, textinput.Blink
	case TabTodos:
		if !m.authenticated || m.onUpdateTodo == nil {
			m.setStatus("Sign in & connect Google Tasks (:login) to edit todos", true)
			return m, nil
		}
		todos := m.visibleTodos()
		if len(todos) == 0 || m.todoCursor >= len(todos) {
			m.setStatus("No todo selected to edit", true)
			return m, nil
		}
		td := todos[m.todoCursor]
		m.editingID = td.ID
		m.openTwoFieldModal(modalEditTodo, "Todo title...", "Notes (optional)...", td.Title, td.Notes)
		return m, textinput.Blink
	default:
		m.setStatus("Nothing editable on this tab", false)
		return m, nil
	}
}

func (m *Model) undoLastAction() {
	if len(m.undoStack) == 0 {
		m.setStatus("Already at oldest change", false)
		return
	}
	entry := m.undoStack[len(m.undoStack)-1]
	m.undoStack = m.undoStack[:len(m.undoStack)-1]

	switch entry.kind {
	case undoTrashNote:
		for i := range m.payload.Notes {
			if m.payload.Notes[i].ID == entry.id {
				m.payload.Notes[i].IsTrashed = false
				m.payload.Notes[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
				m.saveAndNotify("Restored note")
				return
			}
		}
	case undoTrashJournal:
		for i := range m.payload.Journals {
			if m.payload.Journals[i].ID == entry.id {
				m.payload.Journals[i].IsTrashed = false
				m.payload.Journals[i].UpdatedAt = model.FlexTime{Time: m.now().UTC()}
				m.saveAndNotify("Restored journal entry")
				return
			}
		}
	}
	m.setStatus("Nothing to undo", false)
}

func (m *Model) yankSelected() {
	switch m.activeTab {
	case TabNotes:
		notes := m.visibleNotes()
		if len(notes) > 0 && m.noteCursor < len(notes) {
			n := notes[m.noteCursor]
			text := n.DisplayTitle()
			if strings.TrimSpace(n.Content) != "" {
				text += "\n" + n.Content
			}
			m.finishYank("note", n.DisplayTitle(), text)
			return
		}
	case TabHabits:
		habits := m.visibleHabits()
		if len(habits) > 0 && m.habitCursor < len(habits) {
			h := habits[m.habitCursor]
			m.finishYank("habit", h.Title, h.Title)
			return
		}
	case TabJournal:
		entries := m.visibleJournals()
		if len(entries) > 0 && m.journalCursor < len(entries) {
			j := entries[m.journalCursor]
			title := j.Title
			if strings.TrimSpace(title) == "" {
				title = j.DateKey
			}
			text := title
			if strings.TrimSpace(j.Content) != "" {
				text += "\n" + j.Content
			}
			m.finishYank("journal", title, text)
			return
		}
	case TabTodos:
		todos := m.visibleTodos()
		if len(todos) > 0 && m.todoCursor < len(todos) {
			td := todos[m.todoCursor]
			text := td.Title
			if strings.TrimSpace(td.Notes) != "" {
				text += "\n" + td.Notes
			}
			m.finishYank("todo", td.Title, text)
			return
		}
	}
	m.setStatus("Nothing to yank", false)
}

func (m *Model) finishYank(kind, label, text string) {
	m.yankRegister = text
	suffix := ""
	if copyToClipboard(text) {
		suffix = " (copied to clipboard)"
	}
	m.setStatus(fmt.Sprintf("Yanked %s %q%s", kind, truncateText(label, 28), suffix), false)
}

func (m *Model) jumpSearch(dir int, count int) {
	if m.filter == "" {
		if m.lastSearch != "" {
			m.filter = m.lastSearch
		} else {
			m.setStatus("No active search (press / to search)", false)
			return
		}
	}

	step := dir * count
	switch m.activeTab {
	case TabNotes:
		n := len(m.visibleNotes())
		if n == 0 {
			m.setStatus("Pattern not found: "+m.filter, true)
			return
		}
		m.noteCursor = wrapIndex(m.noteCursor+step, n)
		m.detailScroll = 0
		m.noteCheckCursor = 0
	case TabHabits:
		n := len(m.visibleHabits())
		if n == 0 {
			m.setStatus("Pattern not found: "+m.filter, true)
			return
		}
		m.habitCursor = wrapIndex(m.habitCursor+step, n)
	case TabJournal:
		n := len(m.visibleJournals())
		if n == 0 {
			m.setStatus("Pattern not found: "+m.filter, true)
			return
		}
		m.journalCursor = wrapIndex(m.journalCursor+step, n)
		m.detailScroll = 0
	case TabTodos:
		n := len(m.visibleTodos())
		if n == 0 {
			m.setStatus("Pattern not found: "+m.filter, true)
			return
		}
		m.todoCursor = wrapIndex(m.todoCursor+step, n)
	}
}

func wrapIndex(idx, n int) int {
	if n <= 0 {
		return 0
	}
	r := idx % n
	if r < 0 {
		r += n
	}
	return r
}

func clampIndex(idx, n int) int {
	if n <= 0 || idx < 0 {
		return 0
	}
	if idx >= n {
		return n - 1
	}
	return idx
}

func applyInsertEditingKey(ti *textinput.Model, msg tea.KeyMsg) bool {
	switch msg.String() {
	case "ctrl+a":
		ti.CursorStart()
		return true
	case "ctrl+e":
		ti.CursorEnd()
		return true
	case "ctrl+u":
		runes := []rune(ti.Value())
		pos := ti.Position()
		if pos > len(runes) {
			pos = len(runes)
		}
		ti.SetValue(string(runes[pos:]))
		ti.SetCursor(0)
		return true
	case "ctrl+w":
		runes := []rune(ti.Value())
		pos := ti.Position()
		if pos > len(runes) {
			pos = len(runes)
		}
		start := pos
		for start > 0 && runes[start-1] == ' ' {
			start--
		}
		for start > 0 && runes[start-1] != ' ' {
			start--
		}
		ti.SetValue(string(append(runes[:start], runes[pos:]...)))
		ti.SetCursor(start)
		return true
	case "ctrl+h":
		runes := []rune(ti.Value())
		pos := ti.Position()
		if pos > 0 && pos <= len(runes) {
			ti.SetValue(string(append(runes[:pos-1], runes[pos:]...)))
			ti.SetCursor(pos - 1)
		}
		return true
	}
	return false
}

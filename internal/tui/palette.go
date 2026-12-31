package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type paletteEntry struct {
	Kind     string // ACTION | NOTE | HABIT | JOURNAL | TODO
	Title    string
	Subtitle string
	ID       string
	Action   string
	score    int
}

func fuzzyMatchScore(query, target string) (int, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return 1, true
	}
	t := strings.ToLower(target)
	if idx := strings.Index(t, q); idx != -1 {
		// Exact/substring match scores higher, earlier match scores highest.
		return 1000 - idx, true
	}
	// Ordered subsequence fuzzy match
	qi := 0
	qr := []rune(q)
	score := 0
	consecutive := 0
	for _, r := range t {
		if r == qr[qi] {
			consecutive++
			score += 10 + consecutive*5
			qi++
			if qi == len(qr) {
				return score, true
			}
		} else {
			consecutive = 0
		}
	}
	return 0, false
}

func (m Model) paletteEntries(query string) []paletteEntry {
	all := make([]paletteEntry, 0, len(m.payload.Notes)+len(m.payload.Habits)+len(m.payload.Journals)+len(m.todos)+12)

	// Built-in quick actions
	actions := []paletteEntry{
		{Kind: "ACTION", Title: "Sync with Hihuu cloud", Subtitle: ":sync", Action: "sync"},
		{Kind: "ACTION", Title: "New Note", Subtitle: "Create a new note", Action: "new_note"},
		{Kind: "ACTION", Title: "New Todo", Subtitle: "Add Google Task", Action: "new_todo"},
		{Kind: "ACTION", Title: "New Habit", Subtitle: "Track a daily habit", Action: "new_habit"},
		{Kind: "ACTION", Title: "New Journal Entry", Subtitle: "Write today's reflection", Action: "new_journal"},
		{Kind: "ACTION", Title: "Start / Pause Focus Timer", Subtitle: "Jump to 4:Focus", Action: "toggle_focus"},
		{Kind: "ACTION", Title: "Switch Tab: 1:Today", Subtitle: "Daily overview", Action: "tab_today"},
		{Kind: "ACTION", Title: "Switch Tab: 2:Todos", Subtitle: "Google Tasks", Action: "tab_todos"},
		{Kind: "ACTION", Title: "Switch Tab: 3:Habits", Subtitle: "Habits & streaks", Action: "tab_habits"},
		{Kind: "ACTION", Title: "Switch Tab: 4:Focus", Subtitle: "Pomodoro timer", Action: "tab_focus"},
		{Kind: "ACTION", Title: "Switch Tab: 5:Notes", Subtitle: "Notes & checklists", Action: "tab_notes"},
		{Kind: "ACTION", Title: "Switch Tab: 6:Journal", Subtitle: "Daily journal", Action: "tab_journal"},
	}
	all = append(all, actions...)

	for _, n := range m.payload.Notes {
		if bool(n.IsTrashed) || bool(n.IsArchived) {
			continue
		}
		sub := strings.Join(n.Tags.Value, " #")
		if sub != "" {
			sub = "#" + sub
		}
		all = append(all, paletteEntry{
			Kind:     "NOTE",
			Title:    n.DisplayTitle(),
			Subtitle: sub,
			ID:       n.ID,
		})
	}
	for _, h := range m.payload.Habits {
		if bool(h.IsArchived) {
			continue
		}
		all = append(all, paletteEntry{
			Kind:     "HABIT",
			Title:    h.Title,
			Subtitle: h.Category,
			ID:       h.ID,
		})
	}
	for _, j := range m.payload.Journals {
		if bool(j.IsTrashed) {
			continue
		}
		title := strings.TrimSpace(j.Title)
		if title == "" {
			title = j.DateKey
		}
		all = append(all, paletteEntry{
			Kind:     "JOURNAL",
			Title:    title,
			Subtitle: j.DateKey,
			ID:       j.ID,
		})
	}
	for _, td := range m.todos {
		sub := td.Due
		if td.IsCompleted {
			sub = "done"
		}
		all = append(all, paletteEntry{
			Kind:     "TODO",
			Title:    td.Title,
			Subtitle: sub,
			ID:       td.ID,
		})
	}

	var matched []paletteEntry
	for _, e := range all {
		hay := e.Kind + " " + e.Title + " " + e.Subtitle
		if sc, ok := fuzzyMatchScore(query, hay); ok {
			e.score = sc
			matched = append(matched, e)
		}
	}
	slices.SortStableFunc(matched, func(a, b paletteEntry) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return matched
}

func (m *Model) executePaletteEntry(e paletteEntry) tea.Cmd {
	m.closeModal()
	switch e.Kind {
	case "ACTION":
		switch e.Action {
		case "sync":
			next, cmd := m.startManualSync("sync")
			if nm, ok := next.(Model); ok {
				*m = nm
			}
			return cmd
		case "new_note":
			m.switchTab(TabNotes)
			next, cmd := m.openNewForActiveTab()
			if nm, ok := next.(Model); ok {
				*m = nm
			}
			return cmd
		case "new_todo":
			m.switchTab(TabTodos)
			next, cmd := m.openNewForActiveTab()
			if nm, ok := next.(Model); ok {
				*m = nm
			}
			return cmd
		case "new_habit":
			m.switchTab(TabHabits)
			next, cmd := m.openNewForActiveTab()
			if nm, ok := next.(Model); ok {
				*m = nm
			}
			return cmd
		case "new_journal":
			m.switchTab(TabJournal)
			next, cmd := m.openNewForActiveTab()
			if nm, ok := next.(Model); ok {
				*m = nm
			}
			return cmd
		case "toggle_focus":
			m.switchTab(TabFocus)
			if m.focusRunning {
				m.focusRunning = false
				m.setStatus("Focus timer paused", false)
				return nil
			}
			if m.focusRemaining <= 0 {
				m.focusRemaining = m.focusMinutes * 60
			}
			m.focusRunning = true
			m.setStatus("Focus timer running", false)
			return tickFocusCmd()
		case "tab_today":
			return m.switchTab(TabToday)
		case "tab_todos":
			return m.switchTab(TabTodos)
		case "tab_habits":
			return m.switchTab(TabHabits)
		case "tab_focus":
			return m.switchTab(TabFocus)
		case "tab_notes":
			return m.switchTab(TabNotes)
		case "tab_journal":
			return m.switchTab(TabJournal)
		}
	case "NOTE":
		m.filter = ""
		m.switchTab(TabNotes)
		for i, n := range m.visibleNotes() {
			if n.ID == e.ID {
				m.noteCursor = i
				break
			}
		}
		m.setStatus(fmt.Sprintf("Jumped to note %q", truncateText(e.Title, 32)), false)
	case "HABIT":
		m.filter = ""
		m.switchTab(TabHabits)
		for i, h := range m.visibleHabits() {
			if h.ID == e.ID {
				m.habitCursor = i
				break
			}
		}
		m.setStatus(fmt.Sprintf("Jumped to habit %q", truncateText(e.Title, 32)), false)
	case "JOURNAL":
		m.filter = ""
		m.switchTab(TabJournal)
		for i, j := range m.visibleJournals() {
			if j.ID == e.ID {
				m.journalCursor = i
				break
			}
		}
		m.setStatus(fmt.Sprintf("Jumped to journal %q", truncateText(e.Title, 32)), false)
	case "TODO":
		m.filter = ""
		cmd := m.switchTab(TabTodos)
		for i, td := range m.visibleTodos() {
			if td.ID == e.ID {
				m.todoCursor = i
				break
			}
		}
		m.setStatus(fmt.Sprintf("Jumped to todo %q", truncateText(e.Title, 32)), false)
		return cmd
	}
	return nil
}

package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

// View implements tea.Model.
func (m Model) View() string {
	w := m.width
	if w < 60 {
		w = 60
	}
	h := m.height
	if h < 18 {
		h = 18
	}

	header := m.renderHeader(w)
	footer := m.renderFooter(w)

	bodyHeight := h - lipgloss.Height(header) - lipgloss.Height(footer)
	if bodyHeight < 1 {
		bodyHeight = 1
	}

	var body string
	if m.showHelp {
		body = m.renderHelp(w, bodyHeight)
	} else if m.modal != modalNone {
		body = m.renderModal(w, bodyHeight)
	} else {
		switch m.activeTab {
		case TabToday:
			body = m.renderToday(w, bodyHeight)
		case TabNotes:
			body = m.renderNotes(w, bodyHeight)
		case TabHabits:
			body = m.renderHabits(w, bodyHeight)
		case TabFocus:
			body = m.renderFocus(w, bodyHeight)
		case TabJournal:
			body = m.renderJournal(w, bodyHeight)
		case TabTodos:
			body = m.renderTodos(w, bodyHeight)
		}
	}

	body = lipgloss.NewStyle().
		Width(w).
		Height(bodyHeight).
		MaxHeight(bodyHeight).
		Render(body)

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader(width int) string {
	title := styleAppTitle.Render("HIHUU")
	tabs := make([]string, len(tabNames))
	for i, name := range tabNames {
		label := fmt.Sprintf("%d:%s", i+1, name)
		if Tab(i) == m.activeTab {
			tabs[i] = styleTabActive.Render(label)
		} else {
			tabs[i] = styleTabInactive.Render(label)
		}
	}
	tabRow := strings.Join(tabs, " ")

	var syncBadge string
	switch {
	case m.syncing:
		syncBadge = styleWarn.Render("● Syncing...")
	case !m.authenticated:
		syncBadge = styleMuted.Render("● Offline")
	case m.dirty:
		syncBadge = styleBadgeDirty.Render("● Unsynced")
	default:
		syncBadge = styleBadgeClean.Render("● Synced")
	}

	left := title + "  " + tabRow
	gap := width - lipgloss.Width(left) - lipgloss.Width(syncBadge)
	if gap < 2 {
		gap = 2
	}
	return left + strings.Repeat(" ", gap) + syncBadge + "\n" + styleMuted.Render(strings.Repeat("─", width))
}

func (m Model) renderToday(width, height int) string {
	now := m.now()
	dk := store.DateKey(now)
	habits := m.visibleHabits()

	doneHabits := 0
	var habitLines []string
	activeHabitIdx := clampIndex(m.habitCursor, len(habits))
	for i, h := range habits {
		idx := store.FindHabitLog(m.payload.HabitLogs, h.ID, dk)
		done := idx != -1 && bool(m.payload.HabitLogs[idx].IsCompleted)
		if done {
			doneHabits++
		}
		streak := store.ComputeHabitStreak(h, m.payload.HabitLogs, now)
		if i == activeHabitIdx {
			box := "[ ]"
			if done {
				box = "[x]"
			}
			row := fmt.Sprintf("▸ %s %s (%dd streak)", box, truncateText(h.Title, 24), streak.Current)
			habitLines = append(habitLines, styleSelectedItem.Render(row))
		} else {
			mark := styleMuted.Render("[ ]")
			if done {
				mark = styleSuccess.Render("[x]")
			}
			habitLines = append(habitLines, fmt.Sprintf("  %s %s %s", mark, truncateText(h.Title, 24), styleMuted.Render(fmt.Sprintf("(%dd streak)", streak.Current))))
		}
	}
	if len(habitLines) == 0 {
		habitLines = append(habitLines, styleMuted.Render("No habits yet. Press 3gt then 'o' to add one."))
	}

	todayMins, weekMins := 0, 0
	weekCutoff := now.AddDate(0, 0, -6)
	for _, s := range m.payload.FocusSessions {
		if s.Mode != model.FocusModeFocus {
			continue
		}
		if store.DateKey(s.CompletedAt.Time.In(now.Location())) == dk {
			todayMins += s.DurationMinutes
		}
		if !s.CompletedAt.Time.Before(weekCutoff) {
			weekMins += s.DurationMinutes
		}
	}

	var pinnedLines []string
	for _, n := range m.visibleNotes() {
		if !bool(n.IsPinned) {
			continue
		}
		pinnedLines = append(pinnedLines, "• "+truncateText(n.DisplayTitle(), 36))
		if len(pinnedLines) >= 5 {
			break
		}
	}
	if len(pinnedLines) == 0 {
		pinnedLines = append(pinnedLines, styleMuted.Render("No pinned notes."))
	}

	journalSummary := styleMuted.Render("No journal entry for today yet. Press 6gt then 'o'.")
	for _, j := range m.visibleJournals() {
		if j.DateKey == dk {
			title := j.Title
			if strings.TrimSpace(title) == "" {
				title = "(Untitled)"
			}
			mood := ""
			if j.Mood != "" {
				mood = " [" + string(j.Mood) + "]"
			}
			journalSummary = fmt.Sprintf("%s%s\n%s", styleSuccess.Render(title), mood, truncateText(j.Content, 120))
			break
		}
	}

	colWidth := (width - 6) / 2
	if colWidth < 28 {
		colWidth = 28
	}
	panelH := max(1, height-2)

	var todoSummaryHeader string
	var todoSummaryLines []string
	switch {
	case !m.authenticated || m.onLoadTodos == nil:
		todoSummaryHeader = "Todos"
		todoSummaryLines = append(todoSummaryLines, styleMuted.Render("Sign in (:login) to view Google Tasks."))
	case m.todosLoading && !m.todosLoaded:
		todoSummaryHeader = "Todos"
		todoSummaryLines = append(todoSummaryLines, styleWarn.Render("Loading Google Tasks..."))
	case m.todosErr != "":
		todoSummaryHeader = "Todos"
		todoSummaryLines = append(todoSummaryLines, styleMuted.Render("Todos unavailable. Press 2gt then R to retry."))
	default:
		pending := 0
		overdue := 0
		dueToday := 0
		for _, td := range m.visibleTodos() {
			if td.IsCompleted {
				continue
			}
			pending++
			if td.Due != "" {
				if td.Due < dk {
					overdue++
				} else if td.Due == dk {
					dueToday++
				}
			}
			if len(todoSummaryLines) < 4 {
				prefix := "[ ]"
				if tag := td.Priority.Tag(); tag != "" {
					prefix += " " + tag
				}
				dueBadge := ""
				if td.Due != "" {
					if td.Due < dk {
						dueBadge = " " + styleDanger.Render("overdue:"+td.Due)
					} else if td.Due == dk {
						dueBadge = " " + styleWarn.Render("today")
					} else {
						dueBadge = " " + styleMuted.Render(td.Due)
					}
				}
				todoSummaryLines = append(todoSummaryLines, fmt.Sprintf("%s %s%s", prefix, truncateText(td.Title, max(16, colWidth-22)), dueBadge))
			}
		}
		todoSummaryHeader = fmt.Sprintf("Todos (%d pending)", pending)
		var badges []string
		if overdue > 0 {
			badges = append(badges, styleDanger.Render(fmt.Sprintf("%d overdue", overdue)))
		}
		if dueToday > 0 {
			badges = append(badges, styleWarn.Render(fmt.Sprintf("%d due today", dueToday)))
		}
		if len(badges) > 0 {
			todoSummaryLines = append([]string{strings.Join(badges, "  •  ")}, todoSummaryLines...)
		}
		if pending == 0 {
			todoSummaryLines = append(todoSummaryLines, styleSuccess.Render("All caught up! Press 2gt to manage todos."))
		}
	}

	leftCard := stylePanel.Width(colWidth).Height(panelH).Render(strings.Join([]string{
		styleSectionTitle.Render(fmt.Sprintf("Habits Today (%d/%d) — %s", doneHabits, len(habits), dk)),
		"",
		strings.Join(habitLines, "\n"),
		"",
		styleSectionTitle.Render(todoSummaryHeader),
		strings.Join(todoSummaryLines, "\n"),
	}, "\n"))

	rightBlocks := []string{
		styleSectionTitle.Render("Focus Summary"),
		fmt.Sprintf("Today: %s   Last 7d: %s", styleSuccess.Render(fmt.Sprintf("%dm", todayMins)), styleWarn.Render(fmt.Sprintf("%dm", weekMins))),
	}
	if len(m.calendarEvents) > 0 {
		var calLines []string
		limit := min(4, len(m.calendarEvents))
		for i := 0; i < limit; i++ {
			ev := m.calendarEvents[i]
			when := "All day"
			if !ev.AllDay {
				when = ev.Start.In(now.Location()).Format("15:04")
			}
			calLines = append(calLines, fmt.Sprintf("%s %s", styleWarn.Render(when), truncateText(ev.Summary, max(16, colWidth-14))))
		}
		rightBlocks = append(rightBlocks, "", styleSectionTitle.Render(fmt.Sprintf("Today's Agenda (%d)", len(m.calendarEvents))), strings.Join(calLines, "\n"))
	}
	rightBlocks = append(rightBlocks,
		"",
		styleSectionTitle.Render("Pinned Notes"),
		strings.Join(pinnedLines, "\n"),
		"",
		styleSectionTitle.Render("Today's Journal"),
		journalSummary,
	)
	rightCard := stylePanel.Width(colWidth).Height(panelH).Render(strings.Join(rightBlocks, "\n"))

	return lipgloss.JoinHorizontal(lipgloss.Top, leftCard, " ", rightCard)
}

func (m Model) renderNotes(width, height int) string {
	notes := m.visibleNotes()
	leftW := width/3 + 4
	if leftW < 26 {
		leftW = 26
	}
	rightW := width - leftW - 5
	if rightW < 28 {
		rightW = 28
	}

	var listLines []string
	header := fmt.Sprintf("Notes (%d)", len(notes))
	if m.filter != "" {
		header += fmt.Sprintf(" [/%s]", m.filter)
	}
	listLines = append(listLines, styleSectionTitle.Render(header), "")

	if len(notes) == 0 {
		listLines = append(listLines, styleMuted.Render("No notes. Press 'o' to create one."))
	} else {
		maxRows := height - 5
		if maxRows < 5 {
			maxRows = 5
		}
		start := 0
		if m.noteCursor >= maxRows {
			start = m.noteCursor - maxRows + 1
		}
		for i := start; i < len(notes) && i < start+maxRows; i++ {
			n := notes[i]
			pin := "  "
			if bool(n.IsPinned) {
				pin = "★ "
			}
			line := truncateText(pin+n.DisplayTitle(), leftW-6)
			if i == m.noteCursor {
				listLines = append(listLines, styleSelectedItem.Width(leftW-4).Render(line))
			} else {
				listLines = append(listLines, styleNormalItem.Render(line))
			}
		}
	}

	var detailLines []string
	if len(notes) > 0 && m.noteCursor < len(notes) {
		n := notes[m.noteCursor]
		detailLines = append(detailLines, styleSectionTitle.Render(n.DisplayTitle()))
		meta := fmt.Sprintf("ID: %s  Updated: %s", store.ShortID(n.ID), n.UpdatedAt.Time.Local().Format("2006-01-02 15:04"))
		if bool(n.IsPinned) {
			meta += "  ★ Pinned"
		}
		detailLines = append(detailLines, styleMuted.Render(meta))
		if len(n.Tags.Value) > 0 {
			detailLines = append(detailLines, styleWarn.Render("Tags: #"+strings.Join(n.Tags.Value, " #")))
		}
		detailLines = append(detailLines, "")
		if strings.TrimSpace(n.Content) != "" {
			detailLines = append(detailLines, strings.Split(n.Content, "\n")...)
		}
		if len(n.Checklist.Value) > 0 {
			checkTitle := "Checklist"
			if m.activePane == paneDetail {
				checkTitle = "Checklist  " + styleMuted.Render("(j/k: select • Space/x: toggle)")
			}
			detailLines = append(detailLines, "", styleSectionTitle.Render(checkTitle))
			activeIdx := clampIndex(m.noteCheckCursor, len(n.Checklist.Value))
			for idx, item := range n.Checklist.Value {
				box := "[ ]"
				if item.IsDone {
					box = "[x]"
				}
				rowText := fmt.Sprintf("%s %s", box, item.Text)
				if m.activePane == paneDetail && idx == activeIdx {
					detailLines = append(detailLines, styleSelectedItem.Width(max(12, rightW-4)).Render("▸ "+rowText))
				} else if item.IsDone {
					detailLines = append(detailLines, styleSuccess.Render("  "+rowText))
				} else {
					detailLines = append(detailLines, "  "+rowText)
				}
			}
		}
	} else {
		detailLines = append(detailLines, styleMuted.Render("Select a note to preview."))
	}

	detailLines = sliceFromScroll(detailLines, m.detailScroll)

	panelH := max(1, height-2)
	leftStyle, rightStyle := stylePanelFocused, stylePanel
	if m.activePane == paneDetail {
		leftStyle, rightStyle = stylePanel, stylePanelFocused
	}
	left := leftStyle.Width(leftW).Height(panelH).Render(strings.Join(listLines, "\n"))
	right := rightStyle.Width(rightW).Height(panelH).Render(strings.Join(detailLines, "\n"))
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

func (m Model) renderHabits(width, height int) string {
	habits := m.visibleHabits()
	now := m.now()
	dk := store.DateKey(now)

	var lines []string
	header := fmt.Sprintf("Habits — %s (%d active)", dk, len(habits))
	if m.filter != "" {
		header += fmt.Sprintf(" [/%s]", m.filter)
	}
	lines = append(lines, styleSectionTitle.Render(header), "")

	if len(habits) == 0 {
		lines = append(lines, styleMuted.Render("No habits yet. Press 'o' to create one."))
	} else {
		maxRows := height - 5
		if maxRows < 5 {
			maxRows = 5
		}
		start := 0
		if m.habitCursor >= maxRows {
			start = m.habitCursor - maxRows + 1
		}
		for i := start; i < len(habits) && i < start+maxRows; i++ {
			h := habits[i]
			target := h.TargetCount
			if target < 1 {
				target = 1
			}
			val := 0
			done := false
			if idx := store.FindHabitLog(m.payload.HabitLogs, h.ID, dk); idx != -1 {
				val = m.payload.HabitLogs[idx].CompletedCount
				done = bool(m.payload.HabitLogs[idx].IsCompleted)
			}
			streak := store.ComputeHabitStreak(h, m.payload.HabitLogs, now)

			check := "[ ]"
			if done {
				check = "[x]"
			}
			bar := progressBar(val, target, 10)
			unit := ""
			if strings.TrimSpace(h.Unit) != "" {
				unit = " " + h.Unit
			}
			row := fmt.Sprintf("%s %-28s %s %d/%d%s  streak:%dd (best:%dd)",
				check, truncateText(h.Title, 28), bar, val, target, unit, streak.Current, streak.Longest)
			if i == m.habitCursor {
				lines = append(lines, styleSelectedItem.Width(width-6).Render(row))
			} else if done {
				lines = append(lines, styleSuccess.Render(" "+row))
			} else {
				lines = append(lines, styleNormalItem.Render(row))
			}
		}
	}

	return stylePanelFocused.Width(width - 2).Height(max(1, height-2)).Render(strings.Join(lines, "\n"))
}

func (m Model) renderFocus(width, height int) string {
	mins := m.focusRemaining / 60
	secs := m.focusRemaining % 60
	stateLabel := styleMuted.Render("READY")
	if m.focusRunning {
		stateLabel = styleSuccess.Render("RUNNING")
	} else if m.focusRemaining < m.focusMinutes*60 && m.focusRemaining > 0 {
		stateLabel = styleWarn.Render("PAUSED")
	}

	timerBox := styleTimerBig.Render(fmt.Sprintf("%02d:%02d", mins, secs))

	sessions := append([]model.FocusSession(nil), m.payload.FocusSessions...)
	slices.SortFunc(sessions, func(a, b model.FocusSession) int {
		if a.CompletedAt.Time.After(b.CompletedAt.Time) {
			return -1
		}
		return 1
	})
	var recent []string
	recent = append(recent, styleSectionTitle.Render(fmt.Sprintf("Recent Sessions (%d total)", len(sessions))), "")
	if len(sessions) == 0 {
		recent = append(recent, styleMuted.Render("No focus sessions recorded yet."))
	} else {
		limit := min(8, len(sessions))
		for i := 0; i < limit; i++ {
			s := sessions[i]
			task := ""
			if s.TaskTitle != nil && strings.TrimSpace(*s.TaskTitle) != "" {
				task = " — " + strings.TrimSpace(*s.TaskTitle)
			}
			recent = append(recent, fmt.Sprintf("• %s  %-10s %3dm%s",
				s.CompletedAt.Time.Local().Format("2006-01-02 15:04"), s.Mode, s.DurationMinutes, task))
		}
	}

	taskBanner := styleMuted.Render("Task: (none — press 't' to set, or 'f' on a Todo)")
	if strings.TrimSpace(m.focusTaskTitle) != "" {
		taskBanner = styleWarn.Render("Task: " + m.focusTaskTitle)
	}
	content := strings.Join([]string{
		styleSectionTitle.Render(fmt.Sprintf("Focus Timer — Mode: %s (%dm)", m.focusMode, m.focusMinutes)) + "  " + stateLabel,
		taskBanner,
		"",
		timerBox,
		"",
		styleMuted.Render("Space/Enter: start/pause  •  t: set task  •  m: mode  •  [N]+/-: mins  •  r: reset  •  s: save"),
		"",
		strings.Join(recent, "\n"),
	}, "\n")

	return stylePanelFocused.Width(width - 2).Height(max(1, height-2)).Render(content)
}

func (m Model) renderJournal(width, height int) string {
	entries := m.visibleJournals()
	leftW := width/3 + 4
	if leftW < 26 {
		leftW = 26
	}
	rightW := width - leftW - 5
	if rightW < 28 {
		rightW = 28
	}

	var listLines []string
	header := fmt.Sprintf("Journals (%d)", len(entries))
	if m.filter != "" {
		header += fmt.Sprintf(" [/%s]", m.filter)
	}
	listLines = append(listLines, styleSectionTitle.Render(header), "")

	if len(entries) == 0 {
		listLines = append(listLines, styleMuted.Render("No entries. Press 'o' to write one."))
	} else {
		maxRows := height - 5
		if maxRows < 5 {
			maxRows = 5
		}
		start := 0
		if m.journalCursor >= maxRows {
			start = m.journalCursor - maxRows + 1
		}
		for i := start; i < len(entries) && i < start+maxRows; i++ {
			j := entries[i]
			title := j.Title
			if strings.TrimSpace(title) == "" {
				title = "(Untitled)"
			}
			line := truncateText(fmt.Sprintf("%s %s", j.DateKey, title), leftW-6)
			if i == m.journalCursor {
				listLines = append(listLines, styleSelectedItem.Width(leftW-4).Render(line))
			} else {
				listLines = append(listLines, styleNormalItem.Render(line))
			}
		}
	}

	var detailLines []string
	if len(entries) > 0 && m.journalCursor < len(entries) {
		j := entries[m.journalCursor]
		title := j.Title
		if strings.TrimSpace(title) == "" {
			title = "(Untitled)"
		}
		detailLines = append(detailLines, styleSectionTitle.Render(title))
		meta := "Date: " + j.DateKey
		if j.Mood != "" {
			meta += "  Mood: " + string(j.Mood)
		}
		detailLines = append(detailLines, styleMuted.Render(meta), "")
		if strings.TrimSpace(j.Content) != "" {
			detailLines = append(detailLines, strings.Split(j.Content, "\n")...)
		}
	} else {
		detailLines = append(detailLines, styleMuted.Render("Select an entry to read."))
	}

	detailLines = sliceFromScroll(detailLines, m.detailScroll)

	panelH := max(1, height-2)
	leftStyle, rightStyle := stylePanelFocused, stylePanel
	if m.activePane == paneDetail {
		leftStyle, rightStyle = stylePanel, stylePanelFocused
	}
	left := leftStyle.Width(leftW).Height(panelH).Render(strings.Join(listLines, "\n"))
	right := rightStyle.Width(rightW).Height(panelH).Render(strings.Join(detailLines, "\n"))
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

func (m Model) renderTodos(width, height int) string {
	todos := m.visibleTodos()
	var lines []string
	header := fmt.Sprintf("Todos (%d)", len(todos))
	if strings.TrimSpace(m.todoListTitle) != "" {
		header = fmt.Sprintf("Todos — %s (%d)", m.todoListTitle, len(todos))
	}
	if len(m.todoLists) > 1 {
		header += fmt.Sprintf(" [%d/%d] (L: switch)", m.todoListIdx+1, len(m.todoLists))
	}
	if m.filter != "" {
		header += fmt.Sprintf(" [/%s]", m.filter)
	}
	lines = append(lines, styleSectionTitle.Render(header), "")

	switch {
	case !m.authenticated || m.onLoadTodos == nil:
		lines = append(lines,
			styleMuted.Render("Google Tasks requires an active Hihuu login."),
			styleMuted.Render("Run :login in the command bar, then authorize with `hihuu integrations authorize google_tasks`."),
		)
	case m.todosLoading:
		lines = append(lines, styleWarn.Render("Loading Google Tasks..."))
	case m.todosErr != "":
		lines = append(lines,
			styleDanger.Render("Unable to load todos: "+m.todosErr),
			styleMuted.Render("Press R to retry, or run `hihuu integrations authorize google_tasks`."),
		)
	case len(todos) == 0:
		lines = append(lines, styleMuted.Render("No todos yet. Press 'o' to add one or R to refresh."))
	default:
		maxRows := height - 5
		if maxRows < 5 {
			maxRows = 5
		}
		start := 0
		if m.todoCursor >= maxRows {
			start = m.todoCursor - maxRows + 1
		}
		for i := start; i < len(todos) && i < start+maxRows; i++ {
			td := todos[i]
			box := "[ ]"
			if td.IsCompleted {
				box = "[x]"
			}
			var meta []string
			if tag := td.Priority.Tag(); tag != "" {
				meta = append(meta, tag)
			}
			if td.IsStarred {
				meta = append(meta, "★")
			}
			if td.Due != "" {
				due := td.Due
				if td.DueTime != "" {
					due += " " + td.DueTime
				}
				meta = append(meta, "due:"+due)
			}
			suffix := ""
			if len(meta) > 0 {
				suffix = "  " + strings.Join(meta, " ")
			}
			row := fmt.Sprintf("%s %s%s", box, truncateText(td.Title, max(20, width-len(suffix)-14)), suffix)
			if i == m.todoCursor {
				lines = append(lines, styleSelectedItem.Width(width-6).Render(row))
			} else if td.IsCompleted {
				lines = append(lines, styleSuccess.Render(" "+row))
			} else {
				lines = append(lines, styleNormalItem.Render(row))
			}
		}
	}

	return stylePanelFocused.Width(width - 2).Height(max(1, height-2)).Render(strings.Join(lines, "\n"))
}

func (m Model) renderModal(width, height int) string {
	var title string
	var body string
	switch m.modal {
	case modalAddHabit:
		title = "New Habit"
		body = "Title:\n" + m.titleInput.View() + "\n\n" + styleMuted.Render("Enter/Ctrl+s: save  •  Esc/Ctrl+[: cancel")
	case modalEditHabit:
		title = "Edit Habit"
		body = "Title:\n" + m.titleInput.View() + "\n\n" + styleMuted.Render("Enter/Ctrl+s: save  •  Esc/Ctrl+[: cancel")
	case modalAddNote:
		title = "New Note"
		body = "Title:\n" + m.titleInput.View() + "\n\nContent:\n" + m.bodyInput.View() + "\n\n" + styleMuted.Render("Tab/Ctrl+n: next field  •  Enter/Ctrl+s: save  •  Esc/Ctrl+[: cancel")
	case modalEditNote:
		title = "Edit Note"
		body = "Title:\n" + m.titleInput.View() + "\n\nContent:\n" + m.bodyInput.View() + "\n\n" + styleMuted.Render("Tab/Ctrl+n: next field  •  Enter/Ctrl+s: save  •  Esc/Ctrl+[: cancel")
	case modalAddJournal:
		title = "New Journal Entry (" + store.DateKey(m.now()) + ")"
		body = "Title:\n" + m.titleInput.View() + "\n\nReflection:\n" + m.bodyInput.View() + "\n\n" + styleMuted.Render("Tab/Ctrl+n: next field  •  Enter/Ctrl+s: save  •  Esc/Ctrl+[: cancel")
	case modalEditJournal:
		title = "Edit Journal Entry"
		body = "Title:\n" + m.titleInput.View() + "\n\nReflection:\n" + m.bodyInput.View() + "\n\n" + styleMuted.Render("Tab/Ctrl+n: next field  •  Enter/Ctrl+s: save  •  Esc/Ctrl+[: cancel")
	case modalAddTodo:
		title = "New Todo (Google Tasks)"
		body = "Title:\n" + m.titleInput.View() + "\n\nNotes:\n" + m.bodyInput.View() + "\n\n" + styleMuted.Render("Tab/Ctrl+n: next field  •  Enter/Ctrl+s: save  •  Esc/Ctrl+[: cancel")
	case modalEditTodo:
		title = "Edit Todo (Google Tasks)"
		body = "Title:\n" + m.titleInput.View() + "\n\nNotes:\n" + m.bodyInput.View() + "\n\n" + styleMuted.Render("Tab/Ctrl+n: next field  •  Enter/Ctrl+s: save  •  Esc/Ctrl+[: cancel")
	case modalFocusTask:
		title = "Focus Task Label"
		body = "Task:\n" + m.titleInput.View() + "\n\n" + styleMuted.Render("Enter/Ctrl+s: save  •  Esc/Ctrl+[: cancel")
	case modalPalette:
		title = "Command Palette (Ctrl+p)"
		entries := m.paletteEntries(m.titleInput.Value())
		maxVisible := 10
		var rows []string
		if len(entries) == 0 {
			rows = append(rows, styleMuted.Render("No matching items or actions."))
		} else {
			cur := clampIndex(m.paletteCursor, len(entries))
			start := 0
			if cur >= maxVisible {
				start = cur - maxVisible + 1
			}
			for i := start; i < len(entries) && i < start+maxVisible; i++ {
				e := entries[i]
				line := fmt.Sprintf("[%-7s] %s", e.Kind, truncateText(e.Title, 34))
				if e.Subtitle != "" {
					line += "  " + truncateText(e.Subtitle, 16)
				}
				if i == cur {
					rows = append(rows, styleSelectedItem.Width(min(62, width-10)).Render("▸ "+line))
				} else {
					rows = append(rows, "  "+line)
				}
			}
		}
		body = m.titleInput.View() + "\n\n" + strings.Join(rows, "\n") + "\n\n" + styleMuted.Render("↑/↓ or Ctrl+j/k: select  •  Enter: jump/run  •  Esc: close")
	}
	modalW := min(56, width-4)
	if m.modal == modalPalette {
		modalW = min(68, width-4)
	}
	box := styleModal.Width(modalW).Render(styleSectionTitle.Render(title) + "\n\n" + body)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}



func (m Model) renderHelp(width, height int) string {
	lines := []string{
		styleSectionTitle.Render("Keyboard Shortcuts (Neovim Mode)"),
		"",
		"Motions & Count Prefix:",
		"  [N]j / [N]k       Move down / up (e.g. 5j, 3k)",
		"  gg / [N]G / 0     Jump to top / bottom / line N",
		"  Ctrl+d / Ctrl+u   Half-page down / up",
		"  Ctrl+f / Ctrl+b   Full-page down / up",
		"",
		"Tabs & Split Panes:",
		"  gt / gT           Next / previous tab (Tab / Shift+Tab also work)",
		"  [1-6]gt           Jump directly to tab 1..6 (Today..Journal)",
		"  Ctrl+w h / l / w  Focus list / detail pane / toggle split (Notes & Journal)",
		"  h / l             Switch pane (Notes/Journal) or switch tab (other views)",
		"",
		"Search, Sync & Command-Line:",
		"  Ctrl+p            Global Command Palette (fuzzy jump across all tabs & actions)",
		"  /                 Inline search/filter",
		"  n / N             Next / previous search match (supports count)",
		"  S                 Sync local store with Hihuu cloud",
		"  :                 Commands (:q, :w, :wq, :e, :sync, :push, :pull, :login, :list, :noh, :tab, :1..:6, :new, :edit, :edit!, :help)",
		"  Esc / Ctrl+[      Cancel pending key, close modal/bar, or clear filter",
		"",
		"Editing & Actions:",
		"  o / a             Create new item (Note, Habit, Journal, Todo)",
		"  e / i             Quick-edit selected item in modal",
		"  E / :edit!        Open selected Note or Journal in $EDITOR (nvim/vi)",
		"  dd                Move selected Note/Journal to trash or delete Todo",
		"  u                 Undo last trash (Notes/Journal) or today's check-in (Habits)",
		"  yy                Yank selected item to register",
		"  p                 Pin / unpin note (Notes) or cycle priority (Todos)",
		"  L / :list         Switch Google Tasks list (Todos tab)",
		"  t / T             Set Todo due date to today (toggle) / tomorrow (Todos tab)",
		"  Space / Enter / x Toggle checklist item (Notes detail), check-in (Habits), toggle Todo, or Start/Pause (Focus)",
		"",
		"Focus Timer:",
		"  m                 Cycle mode (focus / shortBreak / longBreak)",
		"  [N]+ / [N]-       Increase / decrease duration by 5m (×N)",
		"  t                 Set / clear active focus task label",
		"  f (on Todos)      Start Focus timer bound to selected Todo",
		"  r / s             Reset timer / save session immediately",
		"",
		"Insert Mode (Modals & Command Bar):",
		"  Ctrl+w / Ctrl+u   Delete previous word / clear to start of line",
		"  Ctrl+a / Ctrl+e   Jump to start / end of line",
		"  Ctrl+n / Ctrl+p   Switch form fields (Tab / Shift+Tab also work)",
		"  Ctrl+s / Enter    Save  •  Esc / Ctrl+[  Cancel",
		"",
		styleMuted.Render("Use j/k/Ctrl+d/Ctrl+u/gg/G to scroll  •  Press ?, q, or Esc to close help."),
	}
	visible := sliceFromScroll(lines, m.helpScroll)
	return stylePanelFocused.Width(width - 2).Height(max(1, height-2)).Render(strings.Join(visible, "\n"))
}

func (m Model) renderFooter(width int) string {
	var badge string
	switch m.mode {
	case modeInsert:
		badge = styleModeInsert.Render("INSERT")
	case modeCommand:
		badge = styleModeCommand.Render("COMMAND")
	case modeSearch:
		badge = styleModeSearch.Render("SEARCH")
	default:
		badge = styleModeNormal.Render("NORMAL")
	}

	if m.mode == modeCommand {
		return lipgloss.NewStyle().Width(width).Render(badge + " :" + m.cmdInput.View())
	}
	if m.mode == modeSearch {
		return lipgloss.NewStyle().Width(width).Render(badge + " /" + m.cmdInput.View())
	}

	var hints string
	switch m.activeTab {
	case TabToday:
		hints = "j/k • x/Space: check-in • ^P: palette • gt/gT: tabs • o: new • S: sync • ?: help"
	case TabNotes:
		hints = "[N]j/k • ^Ww: pane/checklist • o: new • e: edit • E: nvim • dd: trash • u: undo • /: search • :sync"
	case TabHabits:
		hints = "[N]j/k/gg/G • x/Space: check-in • u: undo • o: new • e: edit • /: search • :sync"
	case TabFocus:
		hints = "Space: start/pause • t: task • m: mode • [N]+/-: mins • r: reset • s: save • :sync"
	case TabJournal:
		hints = "[N]j/k • ^Ww: pane • o: new • e: edit • E: nvim • dd: trash • u: undo • /: search • :sync"
	case TabTodos:
		hints = "[N]j/k • x: toggle • f: focus • o: new • e: edit • p: prio • t/T: due • L: list • dd: del"
	}

	left := badge + " "
	if m.statusMsg != "" {
		msgStyle := styleStatusBar
		if m.statusErr {
			msgStyle = styleDanger
		}
		left += msgStyle.Render(m.statusMsg) + "  "
	}
	left += styleHelpBar.Render(hints)

	if pending := m.pendingIndicator(); pending != "" {
		right := stylePendingKeys.Render(pending)
		gap := width - lipgloss.Width(left) - lipgloss.Width(right)
		if gap < 2 {
			gap = 2
		}
		return lipgloss.NewStyle().Width(width).Render(left + strings.Repeat(" ", gap) + right)
	}

	return lipgloss.NewStyle().Width(width).Render(left)
}

func sliceFromScroll(lines []string, scroll int) []string {
	if len(lines) == 0 || scroll <= 0 {
		return lines
	}
	if scroll >= len(lines) {
		return lines[len(lines)-1:]
	}
	return lines[scroll:]
}

func progressBar(val, target, width int) string {
	if target <= 0 {
		target = 1
	}
	filled := (val * width) / target
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func truncateText(s string, max int) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	r := []rune(s)
	if len(r) <= max || max <= 3 {
		return s
	}
	return string(r[:max-3]) + "..."
}

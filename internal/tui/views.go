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

	syncBadge := styleBadgeClean.Render("● Synced")
	if m.dirty {
		syncBadge = styleBadgeDirty.Render("● Unsynced")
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
	for _, h := range habits {
		idx := store.FindHabitLog(m.payload.HabitLogs, h.ID, dk)
		done := idx != -1 && bool(m.payload.HabitLogs[idx].IsCompleted)
		if done {
			doneHabits++
		}
		mark := styleMuted.Render("[ ]")
		if done {
			mark = styleSuccess.Render("[x]")
		}
		streak := store.ComputeHabitStreak(h, m.payload.HabitLogs, now)
		habitLines = append(habitLines, fmt.Sprintf("%s %s %s", mark, truncateText(h.Title, 28), styleMuted.Render(fmt.Sprintf("(%dd streak)", streak.Current))))
	}
	if len(habitLines) == 0 {
		habitLines = append(habitLines, styleMuted.Render("No habits yet. Press 3 then 'n' to add one."))
	}

	// Focus minutes today and 7d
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

	// Pinned notes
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

	// Today's journal
	journalSummary := styleMuted.Render("No journal entry for today yet. Press 5 then 'n'.")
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

	leftCard := stylePanel.Width(colWidth).Height(panelH).Render(strings.Join([]string{
		styleSectionTitle.Render(fmt.Sprintf("Habits Today (%d/%d) — %s", doneHabits, len(habits), dk)),
		"",
		strings.Join(habitLines, "\n"),
	}, "\n"))

	rightCard := stylePanel.Width(colWidth).Height(panelH).Render(strings.Join([]string{
		styleSectionTitle.Render("Focus Summary"),
		fmt.Sprintf("Today: %s   Last 7d: %s", styleSuccess.Render(fmt.Sprintf("%dm", todayMins)), styleWarn.Render(fmt.Sprintf("%dm", weekMins))),
		"",
		styleSectionTitle.Render("Pinned Notes"),
		strings.Join(pinnedLines, "\n"),
		"",
		styleSectionTitle.Render("Today's Journal"),
		journalSummary,
	}, "\n"))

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
		listLines = append(listLines, styleMuted.Render("No notes. Press 'n' to create one."))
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
			detailLines = append(detailLines, n.Content)
		}
		if len(n.Checklist.Value) > 0 {
			detailLines = append(detailLines, "", styleSectionTitle.Render("Checklist"))
			for _, item := range n.Checklist.Value {
				box := "[ ]"
				if item.IsDone {
					box = "[x]"
				}
				detailLines = append(detailLines, fmt.Sprintf("  %s %s", box, item.Text))
			}
		}
	} else {
		detailLines = append(detailLines, styleMuted.Render("Select a note to preview."))
	}

	panelH := max(1, height-2)
	left := stylePanelFocused.Width(leftW).Height(panelH).Render(strings.Join(listLines, "\n"))
	right := stylePanel.Width(rightW).Height(panelH).Render(strings.Join(detailLines, "\n"))
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

func (m Model) renderHabits(width, height int) string {
	habits := m.visibleHabits()
	now := m.now()
	dk := store.DateKey(now)

	var lines []string
	lines = append(lines, styleSectionTitle.Render(fmt.Sprintf("Habits — %s (%d active)", dk, len(habits))), "")

	if len(habits) == 0 {
		lines = append(lines, styleMuted.Render("No habits yet. Press 'n' to create one."))
	} else {
		for i, h := range habits {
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

	// Recent sessions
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

	content := strings.Join([]string{
		styleSectionTitle.Render(fmt.Sprintf("Focus Timer — Mode: %s (%dm)", m.focusMode, m.focusMinutes)) + "  " + stateLabel,
		"",
		timerBox,
		"",
		styleMuted.Render("Space/Enter: start/pause  •  m: switch mode  •  +/-: adjust 5m  •  r: reset  •  s: save now"),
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
		listLines = append(listLines, styleMuted.Render("No entries. Press 'n' to write one."))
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
			detailLines = append(detailLines, j.Content)
		}
	} else {
		detailLines = append(detailLines, styleMuted.Render("Select an entry to read."))
	}

	panelH := max(1, height-2)
	left := stylePanelFocused.Width(leftW).Height(panelH).Render(strings.Join(listLines, "\n"))
	right := stylePanel.Width(rightW).Height(panelH).Render(strings.Join(detailLines, "\n"))
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

func (m Model) renderModal(width, height int) string {
	var title string
	var body string
	switch m.modal {
	case modalFilter:
		title = "Filter"
		body = m.filterInput.View() + "\n\n" + styleMuted.Render("Enter: apply  •  Esc: cancel")
	case modalAddHabit:
		title = "New Habit"
		body = "Title:\n" + m.titleInput.View() + "\n\n" + styleMuted.Render("Enter: save  •  Esc: cancel")
	case modalAddNote:
		title = "New Note"
		body = "Title:\n" + m.titleInput.View() + "\n\nContent:\n" + m.bodyInput.View() + "\n\n" + styleMuted.Render("Tab: next field  •  Enter: save  •  Esc: cancel")
	case modalAddJournal:
		title = "New Journal Entry (" + store.DateKey(m.now()) + ")"
		body = "Title:\n" + m.titleInput.View() + "\n\nReflection:\n" + m.bodyInput.View() + "\n\n" + styleMuted.Render("Tab: next field  •  Enter: save  •  Esc: cancel")
	}
	box := styleModal.Width(min(56, width-4)).Render(styleSectionTitle.Render(title) + "\n\n" + body)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderHelp(width, height int) string {
	lines := []string{
		styleSectionTitle.Render("Keyboard Shortcuts"),
		"",
		"Global:",
		"  1-5 / Tab / h,l   Switch tabs (Today, Notes, Habits, Focus, Journal)",
		"  R                 Reload local store from disk",
		"  ?                 Toggle this help screen",
		"  q / Ctrl+C        Quit",
		"",
		"Notes & Journal:",
		"  j/k or ↑/↓        Move selection",
		"  n                 Create new note / journal entry",
		"  p                 Pin / unpin note (Notes tab)",
		"  d                 Move selected item to trash",
		"  /                 Filter list (Esc to clear)",
		"",
		"Habits:",
		"  Space / Enter     Check-in today (+step or toggle)",
		"  u                 Undo today's check-in",
		"  n                 Create new habit",
		"",
		"Focus Timer:",
		"  Space / Enter     Start / Pause timer",
		"  m                 Cycle mode (focus / shortBreak / longBreak)",
		"  + / -             Increase / decrease duration by 5m",
		"  r                 Reset timer",
		"  s                 Save session immediately",
		"",
		styleMuted.Render("Press ? or Esc to close help."),
	}
	return stylePanelFocused.Width(width - 2).Height(max(1, height-2)).Render(strings.Join(lines, "\n"))
}

func (m Model) renderFooter(width int) string {
	var hints string
	switch m.activeTab {
	case TabToday:
		hints = "1-5/Tab: tabs • R: reload • ?: help • q: quit"
	case TabNotes:
		hints = "j/k: nav • n: new • p: pin • d: trash • /: filter • ?: help • q: quit"
	case TabHabits:
		hints = "j/k: nav • Space: check-in • u: undo • n: new • ?: help • q: quit"
	case TabFocus:
		hints = "Space: start/pause • m: mode • +/-: mins • r: reset • s: save • ?: help • q: quit"
	case TabJournal:
		hints = "j/k: nav • n: new • d: trash • /: filter • ?: help • q: quit"
	}

	status := styleHelpBar.Render(hints)
	if m.statusMsg != "" {
		msgStyle := styleStatusBar
		if m.statusErr {
			msgStyle = styleDanger
		}
		status = msgStyle.Render(m.statusMsg) + "  " + status
	}
	return lipgloss.NewStyle().Width(width).Render(status)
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

package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func (a *App) pickNoteID(notes []model.Note, title string, filter func(model.Note) bool) (string, error) {
	candidates := make([]model.Note, 0, len(notes))
	for _, n := range notes {
		if filter != nil && !filter(n) {
			continue
		}
		candidates = append(candidates, n)
	}
	if len(candidates) == 0 {
		return "", errors.New("no matching notes found")
	}
	slices.SortFunc(candidates, func(x, y model.Note) int {
		if x.IsPinned != y.IsPinned {
			if x.IsPinned {
				return -1
			}
			return 1
		}
		if x.UpdatedAt.After(y.UpdatedAt.Time) {
			return -1
		}
		if x.UpdatedAt.Before(y.UpdatedAt.Time) {
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})

	opts := make([]selectOption, 0, len(candidates))
	for _, n := range candidates {
		label := truncate(n.DisplayTitle(), 52)
		if n.IsPinned {
			label = "★ " + label
		}
		var meta []string
		meta = append(meta, store.ShortID(n.ID))
		if len(n.Tags.Value) > 0 {
			meta = append(meta, "#"+strings.Join(n.Tags.Value, " #"))
		}
		if len(n.Checklist.Value) > 0 {
			done := 0
			for _, it := range n.Checklist.Value {
				if it.IsDone {
					done++
				}
			}
			meta = append(meta, fmt.Sprintf("%d/%d checked", done, len(n.Checklist.Value)))
		}
		opts = append(opts, selectOption{
			Value:       n.ID,
			Label:       label,
			Description: strings.Join(meta, " • "),
		})
	}
	return a.promptSelect(title, opts)
}

func (a *App) pickChecklistItemNum(note model.Note) (int, error) {
	if len(note.Checklist.Value) == 0 {
		return 0, fmt.Errorf("note %s has no checklist items", store.ShortID(note.ID))
	}
	opts := make([]selectOption, 0, len(note.Checklist.Value))
	for i, item := range note.Checklist.Value {
		mark := "[ ]"
		if item.IsDone {
			mark = "[x]"
		}
		opts = append(opts, selectOption{
			Value: fmt.Sprintf("%d", i+1),
			Label: fmt.Sprintf("%s %s", mark, truncate(item.Text, 56)),
		})
	}
	chosen, err := a.promptSelect(fmt.Sprintf("Toggle checklist item in %q", truncate(note.DisplayTitle(), 36)), opts)
	if err != nil {
		return 0, err
	}
	var num int
	if _, err := fmt.Sscanf(chosen, "%d", &num); err != nil || num < 1 {
		return 0, fmt.Errorf("invalid checklist selection %q", chosen)
	}
	return num, nil
}

func (a *App) pickHabitID(habits []model.Habit, logs []model.HabitLog, dateKey, title string, filter func(model.Habit) bool) (string, error) {
	candidates := make([]model.Habit, 0, len(habits))
	for _, h := range habits {
		if filter != nil && !filter(h) {
			continue
		}
		candidates = append(candidates, h)
	}
	if len(candidates) == 0 {
		return "", errors.New("no matching habits found")
	}
	slices.SortFunc(candidates, func(x, y model.Habit) int {
		if x.SortOrder != y.SortOrder {
			return x.SortOrder - y.SortOrder
		}
		return strings.Compare(x.Title, y.Title)
	})

	opts := make([]selectOption, 0, len(candidates))
	for _, h := range candidates {
		mark := "[ ]"
		count := 0
		if li := store.FindHabitLog(logs, h.ID, dateKey); li >= 0 {
			count = logs[li].CompletedCount
			if logs[li].IsCompleted {
				mark = "[x]"
			}
		}
		prog := fmt.Sprintf("%d/%d", count, h.TargetCount)
		if h.Unit != "" {
			prog += " " + h.Unit
		}
		opts = append(opts, selectOption{
			Value:       h.ID,
			Label:       fmt.Sprintf("%s %s", mark, truncate(h.Title, 48)),
			Description: fmt.Sprintf("%s • %s", store.ShortID(h.ID), prog),
		})
	}
	return a.promptSelect(title, opts)
}

func (a *App) pickJournalID(entries []model.JournalEntry, title string, filter func(model.JournalEntry) bool) (string, error) {
	candidates := make([]model.JournalEntry, 0, len(entries))
	for _, j := range entries {
		if filter != nil && !filter(j) {
			continue
		}
		candidates = append(candidates, j)
	}
	if len(candidates) == 0 {
		return "", errors.New("no matching journal entries found")
	}
	slices.SortFunc(candidates, func(x, y model.JournalEntry) int {
		if c := strings.Compare(y.DateKey, x.DateKey); c != 0 {
			return c
		}
		if x.UpdatedAt.After(y.UpdatedAt.Time) {
			return -1
		}
		if x.UpdatedAt.Before(y.UpdatedAt.Time) {
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})

	opts := make([]selectOption, 0, len(candidates))
	for _, j := range candidates {
		t := strings.TrimSpace(j.Title)
		if t == "" {
			t = truncate(j.Content, 44)
		}
		if t == "" {
			t = "(untitled)"
		}
		meta := []string{store.ShortID(j.ID)}
		if j.Mood != "" && j.Mood != model.JournalMoodNone {
			meta = append(meta, string(j.Mood))
		}
		if len(j.Tags.Value) > 0 {
			meta = append(meta, "#"+strings.Join(j.Tags.Value, " #"))
		}
		opts = append(opts, selectOption{
			Value:       j.ID,
			Label:       fmt.Sprintf("%s — %s", j.DateKey, truncate(t, 44)),
			Description: strings.Join(meta, " • "),
		})
	}
	return a.promptSelect(title, opts)
}

func (a *App) pickTask(tasks []model.TaskItem, title string, filter func(model.TaskItem) bool) (model.TaskItem, error) {
	var flat []model.TaskItem
	for _, t := range tasks {
		if filter == nil || filter(t) {
			flat = append(flat, t)
		}
		for _, sub := range t.Subtasks {
			if filter == nil || filter(sub) {
				flat = append(flat, sub)
			}
		}
	}
	if len(flat) == 0 {
		return model.TaskItem{}, errors.New("no matching todos found")
	}

	byID := make(map[string]model.TaskItem, len(flat))
	opts := make([]selectOption, 0, len(flat))
	for _, t := range flat {
		byID[t.ID] = t
		mark := "[ ]"
		if t.IsCompleted {
			mark = "[x]"
		} else if t.Status == model.TaskStatusInProgress {
			mark = "[~]"
		} else if t.Status == model.TaskStatusBlocked {
			mark = "[!]"
		}
		var meta []string
		if t.Priority != model.TaskPriorityNone {
			meta = append(meta, strings.Trim(t.Priority.Tag(), "[]"))
		}
		if t.IsStarred {
			meta = append(meta, "★")
		}
		if t.Due != "" {
			meta = append(meta, t.Due)
		}
		meta = append(meta, store.ShortID(t.ID))
		opts = append(opts, selectOption{
			Value:       t.ID,
			Label:       fmt.Sprintf("%s %s", mark, truncate(t.Title, 48)),
			Description: strings.Join(meta, " • "),
		})
	}
	chosenID, err := a.promptSelect(title, opts)
	if err != nil {
		return model.TaskItem{}, err
	}
	return byID[chosenID], nil
}

func formatTagsStyled(tags []string) string {
	if len(tags) == 0 {
		return uiStyleMuted.Render("-")
	}
	parts := make([]string, 0, len(tags))
	tagStyle := lipgloss.NewStyle().Foreground(uiAccent)
	for _, t := range tags {
		parts = append(parts, tagStyle.Render("#"+t))
	}
	return strings.Join(parts, " ")
}

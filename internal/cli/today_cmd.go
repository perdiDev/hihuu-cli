package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/gcal"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

type todayHabitSummary struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	CompletedCount int    `json:"completedCount"`
	TargetCount    int    `json:"targetCount"`
	Unit           string `json:"unit,omitempty"`
	IsCompleted    bool   `json:"isCompleted"`
	CurrentStreak  int    `json:"currentStreak"`
}

type todayReport struct {
	DateKey         string              `json:"dateKey"`
	HabitsCompleted int                 `json:"habitsCompleted"`
	HabitsTotal     int                 `json:"habitsTotal"`
	Habits          []todayHabitSummary `json:"habits"`
	FocusTodayMin   int                 `json:"focusTodayMinutes"`
	FocusTodayCount int                 `json:"focusTodaySessions"`
	FocusWeekMin    int                 `json:"focusWeekMinutes"`
	JournalToday    *model.JournalEntry `json:"journalToday,omitempty"`
	PinnedNotes     []model.Note        `json:"pinnedNotes"`
	TodosPending    int                 `json:"todosPending"`
	TodosOverdue    int                 `json:"todosOverdue"`
	TodosDueToday   int                 `json:"todosDueToday"`
	Todos           []model.TaskItem    `json:"todos,omitempty"`
	Events          []gcal.Event        `json:"events,omitempty"`
	LocalSyncDirty  bool                `json:"localSyncDirty"`
}

func (a *App) runToday(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("today", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	fs.Usage = func() {
		a.printHelp(helpSpec{
			Command: "hihuu today",
			Summary: "Daily summary of habits, todos, focus sessions, journal, and pinned notes.",
			Usage:   "hihuu today [flags]",
			Flags: []helpItem{
				{"--date <YYYY-MM-DD>", "Target date (default: today)"},
				{"--no-todos", "Skip fetching live Google Tasks summary"},
				{"--no-cal", "Skip fetching live Google Calendar agenda"},
			},
			Examples: []string{
				"hihuu today",
				"hihuu today --date 2026-12-31",
				"hihuu today --no-todos",
				"hihuu --json today",
			},
		})
	}
	var dateKey string
	var noTodos, noCal bool
	fs.StringVar(&dateKey, "date", "", "Target date (YYYY-MM-DD, default today)")
	fs.BoolVar(&noTodos, "no-todos", false, "Skip fetching live Google Tasks summary")
	fs.BoolVar(&noCal, "no-cal", false, "Skip fetching live Google Calendar agenda")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	now := a.now()
	targetTime := now
	if strings.TrimSpace(dateKey) == "" {
		dateKey = store.DateKey(now)
	} else {
		if !model.ValidDateKey(dateKey) {
			return fmt.Errorf("invalid date %q (expected YYYY-MM-DD)", dateKey)
		}
		if parsed, err := time.ParseInLocation("2006-01-02", dateKey, now.Location()); err == nil {
			targetTime = parsed.Add(12 * time.Hour)
		}
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	dirty, _, _, _ := ds.IsDirty()

	rep := todayReport{
		DateKey:        dateKey,
		Habits:         []todayHabitSummary{},
		PinnedNotes:    []model.Note{},
		LocalSyncDirty: dirty,
	}

	// Habits summary
	for _, h := range p.Habits {
		if h.IsArchived {
			continue
		}
		var cnt int
		var done bool
		if li := store.FindHabitLog(p.HabitLogs, h.ID, dateKey); li >= 0 {
			cnt = p.HabitLogs[li].CompletedCount
			done = bool(p.HabitLogs[li].IsCompleted)
		}
		if done {
			rep.HabitsCompleted++
		}
		rep.HabitsTotal++
		st := store.ComputeHabitStreak(h, p.HabitLogs, targetTime)
		rep.Habits = append(rep.Habits, todayHabitSummary{
			ID:             h.ID,
			Title:          h.Title,
			CompletedCount: cnt,
			TargetCount:    h.TargetCount,
			Unit:           h.Unit,
			IsCompleted:    done,
			CurrentStreak:  st.Current,
		})
	}
	slices.SortFunc(rep.Habits, func(x, y todayHabitSummary) int {
		if x.IsCompleted != y.IsCompleted {
			if !x.IsCompleted {
				return -1 // incomplete habits first
			}
			return 1
		}
		return strings.Compare(x.Title, y.Title)
	})

	// Focus summary (today + 7-day rolling)
	weekCutoff := targetTime.AddDate(0, 0, -7)
	for _, s := range p.FocusSessions {
		if s.Mode != "" && s.Mode != model.FocusModeFocus {
			continue
		}
		if store.DateKey(s.CompletedAt.Local()) == dateKey || store.DateKey(s.CompletedAt.UTC()) == dateKey {
			rep.FocusTodayCount++
			rep.FocusTodayMin += s.DurationMinutes
		}
		if !s.CompletedAt.Before(weekCutoff) && !s.CompletedAt.After(targetTime.Add(24*time.Hour)) {
			rep.FocusWeekMin += s.DurationMinutes
		}
	}

	// Today's journal
	for i := range p.Journals {
		if !p.Journals[i].IsTrashed && p.Journals[i].DateKey == dateKey {
			jCopy := p.Journals[i]
			rep.JournalToday = &jCopy
			break
		}
	}

	// Pinned notes (top 5)
	for _, n := range p.Notes {
		if n.IsPinned && !n.IsArchived && !n.IsTrashed {
			rep.PinnedNotes = append(rep.PinnedNotes, n)
		}
	}
	slices.SortFunc(rep.PinnedNotes, func(x, y model.Note) int {
		if x.UpdatedAt.After(y.UpdatedAt.Time) {
			return -1
		}
		if x.UpdatedAt.Before(y.UpdatedAt.Time) {
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})
	if len(rep.PinnedNotes) > 5 {
		rep.PinnedNotes = rep.PinnedNotes[:5]
	}

	// Best-effort Google Tasks summary when authenticated
	if !noTodos && a.hasSessionCredentials() {
		todoCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if tc, err := a.tasksClient(todoCtx, g); err == nil {
			if lists, err := tc.ListTaskLists(todoCtx); err == nil && len(lists) > 0 {
				if items, err := tc.ListTasks(todoCtx, lists[0].ID, false); err == nil {
					flat := flattenTaskItems(items)
					var pending []model.TaskItem
					for _, td := range flat {
						if td.IsCompleted {
							continue
						}
						pending = append(pending, td)
						if td.Due != "" {
							if td.Due < dateKey {
								rep.TodosOverdue++
							} else if td.Due == dateKey {
								rep.TodosDueToday++
							}
						}
					}
					slices.SortFunc(pending, func(x, y model.TaskItem) int {
						if x.Priority.SortWeight() != y.Priority.SortWeight() {
							if x.Priority.SortWeight() < y.Priority.SortWeight() {
								return -1
							}
							return 1
						}
						return strings.Compare(strings.ToLower(x.Title), strings.ToLower(y.Title))
					})
					rep.TodosPending = len(pending)
					if len(pending) > 5 {
						TODO_CAP := 5
						rep.Todos = pending[:TODO_CAP]
					} else {
						rep.Todos = pending
					}
				}
			}
		}
		cancel()
	}

	// Best-effort Google Calendar agenda when authenticated
	if !noCal && a.hasSessionCredentials() {
		calCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if cc, err := a.calendarClient(calCtx, g); err == nil {
			startDay := time.Date(targetTime.Year(), targetTime.Month(), targetTime.Day(), 0, 0, 0, 0, targetTime.Location())
			if evs, err := cc.ListEvents(calCtx, "primary", startDay, startDay.AddDate(0, 0, 1)); err == nil {
				rep.Events = evs
			}
		}
		cancel()
	}

	if g.jsonOutput {
		return a.writeJSON(rep)
	}

	var sections []string

	// Habits section
	habitHeader := fmt.Sprintf("Habits  %s  (%d/%d)", renderProgressBar(rep.HabitsCompleted, rep.HabitsTotal, 14), rep.HabitsCompleted, rep.HabitsTotal)
	sections = append(sections, uiStyleSection.Render(habitHeader))
	if len(rep.Habits) == 0 {
		sections = append(sections, "  "+uiStyleMuted.Render("(no active habits — add one with `hihuu habit add`)"))
	} else {
		for _, h := range rep.Habits {
			mark := uiStyleMuted.Render("○")
			if h.IsCompleted {
				mark = uiStyleSuccess.Render("✓")
			}
			prog := fmt.Sprintf("%d/%d", h.CompletedCount, h.TargetCount)
			if h.Unit != "" {
				prog += " " + h.Unit
			}
			sections = append(sections, fmt.Sprintf("  %s %s  %-24s %s",
				mark,
				uiStyleMuted.Render(store.ShortID(h.ID)),
				truncate(h.Title, 24),
				uiStyleMuted.Render(fmt.Sprintf("(%s, streak %d)", prog, h.CurrentStreak)),
			))
		}
	}

	// Todos section (when available)
	if rep.TodosPending > 0 {
		header := fmt.Sprintf("Todos  (%d pending)", rep.TodosPending)
		if rep.TodosOverdue > 0 {
			header += "  " + uiStyleDanger.Render(fmt.Sprintf("%d overdue", rep.TodosOverdue))
		}
		if rep.TodosDueToday > 0 {
			header += "  " + uiStyleWarn.Render(fmt.Sprintf("%d due today", rep.TodosDueToday))
		}
		sections = append(sections, "", uiStyleSection.Render(header))
		for _, td := range rep.Todos {
			prio := ""
			if tag := td.Priority.Tag(); tag != "" {
				prio = uiStyleWarn.Render(tag) + " "
			}
			due := ""
			if td.Due != "" {
				due = "  " + formatDueStyled(td.Due, td.DueTime, dateKey, false)
			}
			sections = append(sections, fmt.Sprintf("  %s %s%s%s", uiStyleMuted.Render("○"), prio, truncate(td.Title, 42), due))
		}
	}

	// Calendar Agenda section (when available)
	if len(rep.Events) > 0 {
		sections = append(sections, "", uiStyleSection.Render(fmt.Sprintf("Agenda  (%d events)", len(rep.Events))))
		limit := min(5, len(rep.Events))
		for i := 0; i < limit; i++ {
			ev := rep.Events[i]
			sections = append(sections, fmt.Sprintf("  %s  %s", formatEventTimeRange(ev, targetTime.Location()), truncate(ev.Summary, 44)))
		}
	}

	// Focus section
	sections = append(sections, "", uiStyleSection.Render("Focus"))
	sections = append(sections, fmt.Sprintf("  Today: %s sessions (%s min)  •  Last 7 days: %s min",
		uiStyleValue.Render(fmt.Sprintf("%d", rep.FocusTodayCount)),
		uiStyleValue.Render(fmt.Sprintf("%d", rep.FocusTodayMin)),
		uiStyleValue.Render(fmt.Sprintf("%d", rep.FocusWeekMin)),
	))

	// Journal section
	sections = append(sections, "", uiStyleSection.Render("Journal"))
	if rep.JournalToday == nil {
		sections = append(sections, "  "+uiStyleMuted.Render("Not written yet — run ")+formatCommand("hihuu journal today --editor"))
	} else {
		title := rep.JournalToday.Title
		if title == "" {
			title = truncate(rep.JournalToday.Content, 48)
		}
		mood := ""
		if rep.JournalToday.Mood != "" && rep.JournalToday.Mood != model.JournalMoodNone {
			mood = " " + renderBadge(strings.ToUpper(string(rep.JournalToday.Mood)), uiAccent)
		}
		sections = append(sections, fmt.Sprintf("  %s %s%s", uiStyleMuted.Render(store.ShortID(rep.JournalToday.ID)), uiStyleValue.Render(title), mood))
	}

	// Pinned notes
	if len(rep.PinnedNotes) > 0 {
		sections = append(sections, "", uiStyleSection.Render("Pinned Notes"))
		for _, n := range rep.PinnedNotes {
			sections = append(sections, fmt.Sprintf("  %s %s %s", uiStyleWarn.Render("★"), uiStyleMuted.Render(store.ShortID(n.ID)), truncate(n.DisplayTitle(), 52)))
		}
	}

	// Sync hint
	badge := renderBadge("SYNCED", uiSuccess)
	borderColor := uiPrimary
	if rep.LocalSyncDirty {
		badge = renderBadge("UNSYNCED", uiWarn)
		sections = append(sections, "", renderHintBox("Sync", []string{
			"Local changes pending — push with " + formatCommand("hihuu sync push"),
		}, uiWarn))
	}

	fmt.Fprintln(a.Stdout, renderCard("Today — "+rep.DateKey, badge, lipgloss.JoinVertical(lipgloss.Left, sections...), borderColor))
	return nil
}

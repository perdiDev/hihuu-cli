package cli

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func (a *App) runHabit(g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "habit",
			Summary: "Track local Hihuu habits, daily check-ins, and streaks.",
			Usage:   "hihuu habit <subcommand> [flags]",
			Groups: []helpGroup{
				{
					Title: "Subcommands",
					Items: []helpItem{
						{"list", "List habits and today's progress (alias: ls)"},
						{"show <id>", "Show habit details and streak stats (alias: get)"},
						{"add", "Create a new habit (alias: new)"},
						{"check <id>", "Log a check-in for a habit (alias: done)"},
						{"uncheck <id>", "Undo today's check-in (alias: undo)"},
						{"archive <id>", "Archive a habit"},
						{"unarchive <id>", "Restore an archived habit"},
						{"delete <id>", "Delete a habit permanently (requires --yes)"},
					},
				},
			},
			Examples: []string{
				"hihuu habit list",
				`hihuu habit add --title "Drink Water" --target 8 --unit cups`,
				"hihuu habit check <id>",
			},
			FooterHint: `Run "hihuu habit <subcommand> --help" to see all flags for a subcommand.`,
		})
		return nil
	}

	switch args[0] {
	case "list", "ls":
		return a.runHabitList(g, args[1:])
	case "show", "get":
		return a.runHabitShow(g, args[1:])
	case "add", "new":
		return a.runHabitAdd(g, args[1:])
	case "check", "done":
		return a.runHabitCheck(g, args[1:])
	case "uncheck", "undo":
		return a.runHabitUncheck(g, args[1:])
	case "archive":
		return a.runHabitArchive(g, args[1:], true)
	case "unarchive":
		return a.runHabitArchive(g, args[1:], false)
	case "delete", "rm":
		return a.runHabitDelete(g, args[1:])
	default:
		return fmt.Errorf("unknown habit subcommand %q", args[0])
	}
}

func findHabitIndex(habits []model.Habit, query string) (int, error) {
	ids := make([]string, len(habits))
	for i := range habits {
		ids[i] = habits[i].ID
	}
	resolved, err := store.ResolveIDPrefix(ids, query)
	if err != nil {
		return -1, err
	}
	for i := range habits {
		if habits[i].ID == resolved {
			return i, nil
		}
	}
	return -1, fmt.Errorf("habit %q not found", query)
}

type habitListItem struct {
	Habit          model.Habit       `json:"habit"`
	DateKey        string            `json:"dateKey"`
	CompletedCount int               `json:"completedCount"`
	IsCompleted    bool              `json:"isCompleted"`
	Streak         store.HabitStreak `json:"streak"`
}

func (a *App) runHabitList(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("habit list", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var archived bool
	var dateKey string
	fs.BoolVar(&archived, "archived", false, "Show archived habits")
	fs.StringVar(&dateKey, "date", "", "Date to inspect (YYYY-MM-DD, default today)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	now := a.now()
	if strings.TrimSpace(dateKey) == "" {
		dateKey = store.DateKey(now)
	} else if !model.ValidDateKey(dateKey) {
		return fmt.Errorf("invalid date %q (expected YYYY-MM-DD)", dateKey)
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	items := make([]habitListItem, 0, len(p.Habits))
	for _, h := range p.Habits {
		if bool(h.IsArchived) != archived {
			continue
		}
		var completedCount int
		var isDone bool
		if li := store.FindHabitLog(p.HabitLogs, h.ID, dateKey); li >= 0 {
			completedCount = p.HabitLogs[li].CompletedCount
			isDone = bool(p.HabitLogs[li].IsCompleted)
		}
		items = append(items, habitListItem{
			Habit:          h,
			DateKey:        dateKey,
			CompletedCount: completedCount,
			IsCompleted:    isDone,
			Streak:         store.ComputeHabitStreak(h, p.HabitLogs, now),
		})
	}

	slices.SortFunc(items, func(x, y habitListItem) int {
		if x.Habit.SortOrder != y.Habit.SortOrder {
			return x.Habit.SortOrder - y.Habit.SortOrder
		}
		return strings.Compare(x.Habit.Title, y.Habit.Title)
	})

	if g.jsonOutput {
		return a.writeJSON(items)
	}
	if len(items) == 0 {
		fmt.Fprintln(a.Stdout, "No habits found.")
		return nil
	}

	rows := make([][]string, 0, len(items))
	for _, it := range items {
		mark := uiStyleMuted.Render("[ ]")
		if it.IsCompleted {
			mark = uiStyleSuccess.Render("[x]")
		}
		prog := fmt.Sprintf("%d/%d", it.CompletedCount, it.Habit.TargetCount)
		if it.Habit.Unit != "" {
			prog += " " + it.Habit.Unit
		}
		progCell := uiStyleMuted.Render(prog)
		if it.IsCompleted {
			progCell = uiStyleSuccess.Render(prog)
		} else if it.CompletedCount > 0 {
			progCell = uiStyleWarn.Render(prog)
		}
		streakText := fmt.Sprintf("%d (best %d)", it.Streak.Current, it.Streak.Longest)
		streakCell := uiStyleMuted.Render(streakText)
		if it.Streak.Current > 0 {
			streakCell = uiStyleWarn.Render("🔥 " + streakText)
		}
		titleCell := uiStyleValue.Render(it.Habit.Title)
		if it.IsCompleted {
			titleCell = uiStyleTitle.Render(it.Habit.Title)
		}
		rows = append(rows, []string{
			uiStyleMuted.Render(store.ShortID(it.Habit.ID)),
			mark,
			progCell,
			streakCell,
			titleCell,
		})
	}
	fmt.Fprint(a.Stdout, renderStyledTable([]string{"ID", fmt.Sprintf("STATUS (%s)", dateKey), "PROGRESS", "STREAK", "TITLE"}, rows))
	return nil
}

func (a *App) runHabitShow(g globalOpts, args []string) error {
	if len(args) > 1 || (len(args) == 0 && !a.isInteractive(g)) {
		return errors.New("usage: hihuu habit show <id>")
	}
	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	idQuery := ""
	if len(args) == 1 {
		idQuery = args[0]
	} else {
		idQuery, err = a.pickHabitID(p.Habits, p.HabitLogs, store.DateKey(a.now()), "Select habit to show", func(h model.Habit) bool { return !bool(h.IsArchived) })
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	idx, err := findHabitIndex(p.Habits, idQuery)
	if err != nil {
		return err
	}
	h := p.Habits[idx]
	streak := store.ComputeHabitStreak(h, p.HabitLogs, a.now())

	var logs []model.HabitLog
	for _, l := range p.HabitLogs {
		if l.HabitID == h.ID {
			logs = append(logs, l)
		}
	}
	slices.SortFunc(logs, func(x, y model.HabitLog) int {
		return strings.Compare(y.DateKey, x.DateKey)
	})

	if g.jsonOutput {
		return a.writeJSON(map[string]any{
			"habit":  h,
			"streak": streak,
			"logs":   logs,
		})
	}

	fmt.Fprintf(a.Stdout, "ID:          %s\n", h.ID)
	fmt.Fprintf(a.Stdout, "Title:       %s\n", h.Title)
	if h.Description != "" {
		fmt.Fprintf(a.Stdout, "Description: %s\n", h.Description)
	}
	fmt.Fprintf(a.Stdout, "Type:        %s (%s)\n", h.HabitType, h.Frequency)
	fmt.Fprintf(a.Stdout, "Target:      %d %s (step %d)\n", h.TargetCount, h.Unit, h.StepSize)
	fmt.Fprintf(a.Stdout, "Streak:      %d current / %d longest\n", streak.Current, streak.Longest)
	if h.IsArchived {
		fmt.Fprintln(a.Stdout, "Archived:    true")
	}
	if len(logs) > 0 {
		fmt.Fprintln(a.Stdout, "\nRecent Logs:")
		limit := min(7, len(logs))
		for i := 0; i < limit; i++ {
			l := logs[i]
			mark := "[ ]"
			if l.IsCompleted {
				mark = "[x]"
			} else if l.IsSkipped {
				mark = "[-]"
			}
			note := ""
			if l.Note != "" {
				note = " — " + l.Note
			}
			fmt.Fprintf(a.Stdout, "  %s %s (%d/%d)%s\n", l.DateKey, mark, l.CompletedCount, h.TargetCount, note)
		}
	}
	return nil
}

func (a *App) runHabitAdd(g globalOpts, args []string) error {
	posTitle, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("habit add", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var title, description, typeStr, freqStr, unit, daysCSV, todStr, category, colorHex, iconKey string
	var targetCount, stepSize, weeklyTarget int
	fs.StringVar(&title, "title", "", "Habit title (required)")
	fs.StringVar(&description, "description", "", "Habit description")
	fs.StringVar(&typeStr, "type", string(model.HabitTypeBuild), "Habit type (build|quit)")
	fs.StringVar(&freqStr, "frequency", string(model.HabitFrequencyDaily), "Frequency (daily|specificDays|weeklyTarget)")
	fs.IntVar(&targetCount, "target", 1, "Daily target count")
	fs.IntVar(&stepSize, "step", 1, "Increment per check-in")
	fs.StringVar(&unit, "unit", "", "Unit label (e.g., pages, min, cups)")
	fs.StringVar(&daysCSV, "days", "", "Comma-separated weekdays 1..7 (Mon=1..Sun=7) for specificDays")
	fs.IntVar(&weeklyTarget, "weekly-target", 3, "Weekly target days for weeklyTarget frequency")
	fs.StringVar(&todStr, "time-of-day", string(model.HabitTimeAnytime), "Time of day (morning|afternoon|evening|night|anytime)")
	fs.StringVar(&category, "category", "", "Category label")
	fs.StringVar(&colorHex, "color", "#6366F1", "Hex color")
	fs.StringVar(&iconKey, "icon", "check_circle", "Icon key")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if strings.TrimSpace(title) == "" {
		var parts []string
		if posTitle != "" {
			parts = append(parts, posTitle)
		}
		if fs.NArg() > 0 {
			parts = append(parts, fs.Args()...)
		}
		title = strings.TrimSpace(strings.Join(parts, " "))
	}
	if strings.TrimSpace(title) == "" && a.isInteractive(g) {
		prompted, err := a.promptText("Habit title", "Drink Water", "", false)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		title = prompted
	}
	if strings.TrimSpace(title) == "" {
		return errors.New("--title is required")
	}

	var targetDays []int
	if strings.TrimSpace(daysCSV) != "" {
		for _, part := range strings.Split(daysCSV, ",") {
			d, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || d < 1 || d > 7 {
				return fmt.Errorf("invalid weekday %q in --days (expected 1..7)", part)
			}
			targetDays = append(targetDays, d)
		}
	} else {
		targetDays = []int{1, 2, 3, 4, 5, 6, 7}
	}

	id, err := store.NewID()
	if err != nil {
		return err
	}
	now := a.now().UTC()

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	h := model.Habit{
		ID:           id,
		UserID:       a.currentUserID(),
		Title:        strings.TrimSpace(title),
		Description:  strings.TrimSpace(description),
		IconKey:      iconKey,
		ColorHex:     colorHex,
		HabitType:    model.HabitType(strings.TrimSpace(typeStr)),
		Frequency:    model.HabitFrequency(strings.TrimSpace(freqStr)),
		TargetDays:   model.JSONString[[]int]{Value: targetDays},
		TargetCount:  targetCount,
		Unit:         strings.TrimSpace(unit),
		StepSize:     stepSize,
		Category:     strings.TrimSpace(category),
		WeeklyTarget: weeklyTarget,
		TimeOfDay:    model.HabitTimeOfDay(strings.TrimSpace(todStr)),
		SortOrder:    len(p.Habits),
		CreatedAt:    model.FlexTime{Time: now},
		UpdatedAt:    model.FlexTime{Time: now},
	}
	if err := h.Validate(); err != nil {
		return err
	}

	p.Habits = append(p.Habits, h)
	if _, _, err := ds.Save(p, now); err != nil {
		return err
	}
	a.autoPushNative(g, p, "habits")

	if g.jsonOutput {
		return a.writeJSON(h)
	}
	fmt.Fprintf(a.Stdout, "Created habit %s (%s)\n", store.ShortID(h.ID), h.Title)
	return nil
}

func (a *App) runHabitCheck(g globalOpts, args []string) error {
	idQuery, flagArgs := splitLeadingID(args)

	fs := flag.NewFlagSet("habit check", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var dateKey, note string
	var count int
	fs.StringVar(&dateKey, "date", "", "Date to check in (YYYY-MM-DD, default today)")
	fs.IntVar(&count, "count", 0, "Set completed count explicitly (default: increment by step size)")
	fs.StringVar(&note, "note", "", "Optional log note")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if idQuery == "" && fs.NArg() > 0 {
		idQuery = fs.Arg(0)
	}
	if idQuery == "" && !a.isInteractive(g) {
		return errors.New("usage: hihuu habit check <id> [--date YYYY-MM-DD] [--count <n>] [--note <text>]")
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	now := a.now()
	if strings.TrimSpace(dateKey) == "" {
		dateKey = store.DateKey(now)
	} else if !model.ValidDateKey(dateKey) {
		return fmt.Errorf("invalid date %q (expected YYYY-MM-DD)", dateKey)
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	if idQuery == "" {
		idQuery, err = a.pickHabitID(p.Habits, p.HabitLogs, dateKey, "Select habit to check in", func(h model.Habit) bool { return !bool(h.IsArchived) })
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	idx, err := findHabitIndex(p.Habits, idQuery)
	if err != nil {
		return err
	}
	h := p.Habits[idx]
	nowUTC := now.UTC()
	completedAt := &model.FlexTime{Time: nowUTC}

	li := store.FindHabitLog(p.HabitLogs, h.ID, dateKey)
	var logEntry *model.HabitLog
	if li >= 0 {
		logEntry = &p.HabitLogs[li]
		if setFlags["count"] {
			if count < 0 {
				return errors.New("--count must be >= 0")
			}
			logEntry.CompletedCount = count
		} else {
			step := h.StepSize
			if step < 1 {
				step = 1
			}
			logEntry.CompletedCount += step
		}
		logEntry.IsSkipped = false
		if setFlags["note"] {
			logEntry.Note = note
		}
	} else {
		lid, err := store.NewID()
		if err != nil {
			return err
		}
		initial := h.StepSize
		if initial < 1 {
			initial = 1
		}
		if setFlags["count"] {
			if count < 0 {
				return errors.New("--count must be >= 0")
			}
			initial = count
		}
		p.HabitLogs = append(p.HabitLogs, model.HabitLog{
			ID:             lid,
			HabitID:        h.ID,
			UserID:         a.currentUserID(),
			DateKey:        dateKey,
			CompletedCount: initial,
			Note:           note,
		})
		logEntry = &p.HabitLogs[len(p.HabitLogs)-1]
	}

	if logEntry.CompletedCount >= h.TargetCount {
		logEntry.IsCompleted = true
		logEntry.CompletedAt = completedAt
	} else {
		logEntry.IsCompleted = false
		logEntry.CompletedAt = nil
	}

	if _, _, err := ds.Save(p, nowUTC); err != nil {
		return err
	}
	a.autoPushNative(g, p, "habits")

	streak := store.ComputeHabitStreak(h, p.HabitLogs, now)
	if g.jsonOutput {
		return a.writeJSON(map[string]any{
			"habit":  h,
			"log":    logEntry,
			"streak": streak,
		})
	}
	status := "in progress"
	if logEntry.IsCompleted {
		status = "completed"
	}
	fmt.Fprintf(a.Stdout, "Checked %q on %s: %d/%d (%s, streak %d)\n",
		h.Title, dateKey, logEntry.CompletedCount, h.TargetCount, status, streak.Current)
	return nil
}

func (a *App) runHabitUncheck(g globalOpts, args []string) error {
	idQuery, flagArgs := splitLeadingID(args)

	fs := flag.NewFlagSet("habit uncheck", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var dateKey string
	fs.StringVar(&dateKey, "date", "", "Date to uncheck (YYYY-MM-DD, default today)")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if idQuery == "" && fs.NArg() > 0 {
		idQuery = fs.Arg(0)
	}
	if idQuery == "" && !a.isInteractive(g) {
		return errors.New("usage: hihuu habit uncheck <id> [--date YYYY-MM-DD]")
	}

	now := a.now()
	if strings.TrimSpace(dateKey) == "" {
		dateKey = store.DateKey(now)
	} else if !model.ValidDateKey(dateKey) {
		return fmt.Errorf("invalid date %q (expected YYYY-MM-DD)", dateKey)
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	if idQuery == "" {
		idQuery, err = a.pickHabitID(p.Habits, p.HabitLogs, dateKey, "Select habit to uncheck", func(h model.Habit) bool { return !bool(h.IsArchived) })
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	idx, err := findHabitIndex(p.Habits, idQuery)
	if err != nil {
		return err
	}
	h := p.Habits[idx]
	li := store.FindHabitLog(p.HabitLogs, h.ID, dateKey)
	if li < 0 {
		if g.jsonOutput {
			return a.writeJSON(map[string]any{"habitId": h.ID, "dateKey": dateKey, "removed": false})
		}
		fmt.Fprintf(a.Stdout, "No log found for %q on %s.\n", h.Title, dateKey)
		return nil
	}

	p.HabitLogs = append(p.HabitLogs[:li], p.HabitLogs[li+1:]...)
	if _, _, err := ds.Save(p, now.UTC()); err != nil {
		return err
	}
	a.autoPushNative(g, p, "habits")

	if g.jsonOutput {
		return a.writeJSON(map[string]any{"habitId": h.ID, "dateKey": dateKey, "removed": true})
	}
	fmt.Fprintf(a.Stdout, "Unchecked %q on %s.\n", h.Title, dateKey)
	return nil
}

func (a *App) runHabitArchive(g globalOpts, args []string, archived bool) error {
	if len(args) > 1 || (len(args) == 0 && !a.isInteractive(g)) {
		return errors.New("usage: hihuu habit archive|unarchive <id>")
	}
	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	idQuery := ""
	if len(args) == 1 {
		idQuery = args[0]
	} else {
		verb := "archive"
		if !archived {
			verb = "unarchive"
		}
		idQuery, err = a.pickHabitID(p.Habits, p.HabitLogs, store.DateKey(a.now()), fmt.Sprintf("Select habit to %s", verb), func(h model.Habit) bool {
			return bool(h.IsArchived) != archived
		})
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	idx, err := findHabitIndex(p.Habits, idQuery)
	if err != nil {
		return err
	}
	now := a.now().UTC()
	p.Habits[idx].IsArchived = model.IntBool(archived)
	p.Habits[idx].UpdatedAt = model.FlexTime{Time: now}
	if _, _, err := ds.Save(p, now); err != nil {
		return err
	}
	a.autoPushNative(g, p, "habits")
	if g.jsonOutput {
		return a.writeJSON(p.Habits[idx])
	}
	fmt.Fprintf(a.Stdout, "Updated habit %s (%s): archived=%t\n", store.ShortID(p.Habits[idx].ID), p.Habits[idx].Title, archived)
	return nil
}

func (a *App) runHabitDelete(g globalOpts, args []string) error {
	idQuery, flagArgs := splitLeadingID(args)
	fs := flag.NewFlagSet("habit delete", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var yes bool
	fs.BoolVar(&yes, "yes", false, "Confirm deletion of habit and all its logs")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if idQuery == "" && fs.NArg() > 0 {
		idQuery = fs.Arg(0)
	}
	if idQuery == "" && !a.isInteractive(g) {
		return errors.New("usage: hihuu habit delete <id> --yes")
	}
	if !yes && !a.isInteractive(g) {
		return errors.New("refusing to delete habit and its logs without --yes")
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}
	if idQuery == "" {
		idQuery, err = a.pickHabitID(p.Habits, p.HabitLogs, store.DateKey(a.now()), "Select habit to delete", nil)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
	}
	idx, err := findHabitIndex(p.Habits, idQuery)
	if err != nil {
		return err
	}
	h := p.Habits[idx]
	if !yes {
		ok, err := a.promptConfirm(fmt.Sprintf("Delete habit %q and all its logs?", h.Title), false)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		if !ok {
			return nil
		}
	}
	p.Habits = append(p.Habits[:idx], p.Habits[idx+1:]...)

	keptLogs := make([]model.HabitLog, 0, len(p.HabitLogs))
	removedLogs := 0
	for _, l := range p.HabitLogs {
		if l.HabitID == h.ID {
			removedLogs++
			continue
		}
		keptLogs = append(keptLogs, l)
	}
	p.HabitLogs = keptLogs

	if _, _, err := ds.Save(p, a.now().UTC()); err != nil {
		return err
	}
	a.autoPushNative(g, p, "habits")
	if g.jsonOutput {
		return a.writeJSON(map[string]any{"id": h.ID, "deleted": true, "removedLogs": removedLogs})
	}
	fmt.Fprintf(a.Stdout, "Deleted habit %s (%s) and %d logs.\n", store.ShortID(h.ID), h.Title, removedLogs)
	return nil
}

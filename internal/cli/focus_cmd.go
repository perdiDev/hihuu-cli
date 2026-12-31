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
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func (a *App) runFocus(ctx context.Context, g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "focus",
			Summary: "Run Pomodoro/focus timer, log sessions, and view focus statistics.",
			Usage:   "hihuu focus <subcommand> [flags]",
			Groups: []helpGroup{
				{
					Title: "Subcommands",
					Items: []helpItem{
						{"start", "Start an interactive countdown focus timer"},
						{"log", "Record a completed focus session manually"},
						{"list", "List recent focus sessions (alias: ls)"},
						{"stats", "Show focus duration statistics"},
					},
				},
			},
			Examples: []string{
				`hihuu focus start --minutes 25 --task "Deep work"`,
				"hihuu focus stats --days 7",
			},
			FooterHint: `Run "hihuu focus <subcommand> --help" to see all flags for a subcommand.`,
		})
		return nil
	}

	switch args[0] {
	case "start":
		return a.runFocusStart(ctx, g, args[1:])
	case "log":
		return a.runFocusLog(g, args[1:])
	case "list", "ls":
		return a.runFocusList(g, args[1:])
	case "stats":
		return a.runFocusStats(g, args[1:])
	default:
		return fmt.Errorf("unknown focus subcommand %q", args[0])
	}
}

func defaultMinutesForMode(m model.FocusTimerMode) int {
	switch m {
	case model.FocusModeShortBreak:
		return 5
	case model.FocusModeLongBreak:
		return 15
	default:
		return 25
	}
}

func (a *App) runFocusStart(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("focus start", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var minutes int
	var modeStr, taskTitle string
	var noSave bool
	fs.IntVar(&minutes, "minutes", 0, "Duration in minutes (default: 25 focus, 5 shortBreak, 15 longBreak)")
	fs.IntVar(&minutes, "m", 0, "Shorthand for --minutes")
	fs.StringVar(&modeStr, "mode", string(model.FocusModeFocus), "Timer mode (focus|shortBreak|longBreak)")
	fs.StringVar(&taskTitle, "task", "", "Optional task label")
	fs.BoolVar(&noSave, "no-save", false, "Do not save completed session to local store")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	mode := model.FocusTimerMode(strings.TrimSpace(modeStr))
	if !mode.IsValid() {
		return fmt.Errorf("invalid focus mode %q (expected focus|shortBreak|longBreak)", modeStr)
	}
	if minutes == 0 {
		minutes = defaultMinutesForMode(mode)
	}
	if minutes < 1 {
		return errors.New("--minutes must be >= 1")
	}

	tick := a.TickInterval
	if tick <= 0 {
		tick = time.Second
	}
	totalSeconds := minutes * 60

	label := string(mode)
	if strings.TrimSpace(taskTitle) != "" {
		label = fmt.Sprintf("%s — %s", mode, strings.TrimSpace(taskTitle))
	}
	fmt.Fprintf(a.Stderr, "Starting %s (%dm). Press Ctrl+C to cancel.\n", label, minutes)

	ticker := time.NewTicker(tick)
	defer ticker.Stop()

	remaining := totalSeconds
	for remaining > 0 {
		fmt.Fprintf(a.Stderr, "\r  %02d:%02d remaining ", remaining/60, remaining%60)
		select {
		case <-ctx.Done():
			fmt.Fprintln(a.Stderr, "\nFocus session cancelled (not saved).")
			return ctx.Err()
		case <-ticker.C:
			remaining--
		}
	}
	fmt.Fprintln(a.Stderr, "\r  00:00 complete!   \a")
	notifBody := fmt.Sprintf("Completed %dm %s session", minutes, mode)
	if strings.TrimSpace(taskTitle) != "" {
		notifBody += ": " + strings.TrimSpace(taskTitle)
	}
	sendDesktopNotification("Hihuu Focus Complete", notifBody)

	if noSave {
		if g.jsonOutput {
			return a.writeJSON(map[string]any{"completed": true, "saved": false, "minutes": minutes, "mode": mode})
		}
		fmt.Fprintf(a.Stdout, "Completed %dm %s session (not saved).\n", minutes, mode)
		return nil
	}

	sess, err := a.saveFocusSession(g, minutes, mode, taskTitle, a.now().UTC())
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(sess)
	}
	fmt.Fprintf(a.Stdout, "Saved focus session %s (%dm %s)\n", store.ShortID(sess.ID), sess.DurationMinutes, sess.Mode)
	return nil
}

func (a *App) runFocusLog(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("focus log", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var minutes int
	var modeStr, taskTitle, atStr string
	fs.IntVar(&minutes, "minutes", 0, "Duration in minutes (required)")
	fs.IntVar(&minutes, "m", 0, "Shorthand for --minutes")
	fs.StringVar(&modeStr, "mode", string(model.FocusModeFocus), "Timer mode (focus|shortBreak|longBreak)")
	fs.StringVar(&taskTitle, "task", "", "Optional task label")
	fs.StringVar(&atStr, "at", "", "Completion timestamp in RFC3339 (default: now)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if minutes < 1 {
		return errors.New("--minutes must be >= 1")
	}
	mode := model.FocusTimerMode(strings.TrimSpace(modeStr))
	if !mode.IsValid() {
		return fmt.Errorf("invalid focus mode %q (expected focus|shortBreak|longBreak)", modeStr)
	}

	completedAt := a.now().UTC()
	if strings.TrimSpace(atStr) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(atStr))
		if err != nil {
			return fmt.Errorf("invalid --at timestamp (expected RFC3339): %w", err)
		}
		completedAt = parsed.UTC()
	}

	sess, err := a.saveFocusSession(g, minutes, mode, taskTitle, completedAt)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(sess)
	}
	fmt.Fprintf(a.Stdout, "Logged focus session %s (%dm %s)\n", store.ShortID(sess.ID), sess.DurationMinutes, sess.Mode)
	return nil
}

func (a *App) saveFocusSession(g globalOpts, minutes int, mode model.FocusTimerMode, taskTitle string, completedAt time.Time) (model.FocusSession, error) {
	id, err := store.NewID()
	if err != nil {
		return model.FocusSession{}, err
	}
	var taskPtr *string
	if t := strings.TrimSpace(taskTitle); t != "" {
		taskPtr = &t
	}
	sess := model.FocusSession{
		ID:              id,
		UserID:          a.currentUserID(),
		TaskTitle:       taskPtr,
		DurationMinutes: minutes,
		Mode:            mode,
		CompletedAt:     model.FlexTime{Time: completedAt},
	}
	if err := sess.Validate(); err != nil {
		return model.FocusSession{}, err
	}

	ds, err := a.dataStore()
	if err != nil {
		return model.FocusSession{}, err
	}
	p, err := ds.Load()
	if err != nil {
		return model.FocusSession{}, err
	}
	p.FocusSessions = append(p.FocusSessions, sess)
	if _, _, err := ds.Save(p, a.now().UTC()); err != nil {
		return model.FocusSession{}, err
	}
	a.autoPushNative(g, p, "focus")
	return sess, nil
}

func (a *App) runFocusList(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("focus list", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var limit int
	var dateKey, modeFilter string
	fs.IntVar(&limit, "limit", 20, "Maximum number of sessions to show")
	fs.StringVar(&dateKey, "date", "", "Filter by date (YYYY-MM-DD)")
	fs.StringVar(&modeFilter, "mode", "", "Filter by mode (focus|shortBreak|longBreak)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if dateKey != "" && !model.ValidDateKey(dateKey) {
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

	filtered := make([]model.FocusSession, 0, len(p.FocusSessions))
	for _, s := range p.FocusSessions {
		if dateKey != "" && store.DateKey(s.CompletedAt.Local()) != dateKey && store.DateKey(s.CompletedAt.UTC()) != dateKey {
			continue
		}
		if modeFilter != "" && !strings.EqualFold(string(s.Mode), modeFilter) {
			continue
		}
		filtered = append(filtered, s)
	}

	slices.SortFunc(filtered, func(x, y model.FocusSession) int {
		if x.CompletedAt.After(y.CompletedAt.Time) {
			return -1
		}
		if x.CompletedAt.Before(y.CompletedAt.Time) {
			return 1
		}
		return strings.Compare(x.ID, y.ID)
	})
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[:limit]
	}

	if g.jsonOutput {
		return a.writeJSON(filtered)
	}
	if len(filtered) == 0 {
		fmt.Fprintln(a.Stdout, "No focus sessions found.")
		return nil
	}

	rows := make([][]string, 0, len(filtered))
	for _, s := range filtered {
		task := uiStyleMuted.Render("-")
		if s.TaskTitle != nil && *s.TaskTitle != "" {
			task = uiStyleValue.Render(truncate(*s.TaskTitle, 40))
		}
		modeCell := uiStyleCmd.Render(string(s.Mode))
		if s.Mode == "" || s.Mode == model.FocusModeFocus {
			modeCell = uiStyleSuccess.Render("focus")
		}
		rows = append(rows, []string{
			uiStyleMuted.Render(store.ShortID(s.ID)),
			modeCell,
			uiStyleWarn.Render(fmt.Sprintf("%dm", s.DurationMinutes)),
			task,
			uiStyleMuted.Render(s.CompletedAt.Local().Format("2006-01-02 15:04")),
		})
	}
	fmt.Fprint(a.Stdout, renderStyledTable([]string{"ID", "MODE", "MINUTES", "TASK", "COMPLETED AT"}, rows))
	return nil
}

type focusStatsReport struct {
	Days               int     `json:"days"`
	TotalSessions      int     `json:"totalSessions"`
	TotalMinutes       int     `json:"totalMinutes"`
	FocusSessions      int     `json:"focusSessions"`
	FocusMinutes       int     `json:"focusMinutes"`
	BreakMinutes       int     `json:"breakMinutes"`
	AverageFocusPerDay float64 `json:"averageFocusPerDay"`
}

func (a *App) runFocusStats(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("focus stats", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var days int
	fs.IntVar(&days, "days", 7, "Lookback window in days")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if days < 1 {
		return errors.New("--days must be >= 1")
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	p, err := ds.Load()
	if err != nil {
		return err
	}

	now := a.now()
	cutoff := now.AddDate(0, 0, -days)
	rep := focusStatsReport{Days: days}
	for _, s := range p.FocusSessions {
		if s.CompletedAt.Before(cutoff) {
			continue
		}
		rep.TotalSessions++
		rep.TotalMinutes += s.DurationMinutes
		if s.Mode == "" || s.Mode == model.FocusModeFocus {
			rep.FocusSessions++
			rep.FocusMinutes += s.DurationMinutes
		} else {
			rep.BreakMinutes += s.DurationMinutes
		}
	}
	rep.AverageFocusPerDay = float64(rep.FocusMinutes) / float64(days)

	if g.jsonOutput {
		return a.writeJSON(rep)
	}
	rows := [][2]string{
		{"Focus Sessions", fmt.Sprintf("%s (%s)", uiStyleSuccess.Render(fmt.Sprintf("%d", rep.FocusSessions)), uiStyleValue.Render(fmt.Sprintf("%d min", rep.FocusMinutes)))},
		{"Break Time", uiStyleCmd.Render(fmt.Sprintf("%d min", rep.BreakMinutes))},
		{"Total", fmt.Sprintf("%d sessions (%d min)", rep.TotalSessions, rep.TotalMinutes)},
		{"Daily Average", uiStyleWarn.Render(fmt.Sprintf("%.1f min/day", rep.AverageFocusPerDay))},
	}
	badge := renderBadge(fmt.Sprintf("LAST %d DAYS", rep.Days), uiPrimary)
	fmt.Fprintln(a.Stdout, renderCard("Focus Stats", badge, lipgloss.JoinVertical(lipgloss.Left, renderKV(rows)), uiPrimary))
	return nil
}

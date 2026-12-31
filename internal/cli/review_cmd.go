package cli

import (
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

type reviewDailyFocus struct {
	DateKey string `json:"dateKey"`
	Minutes int    `json:"minutes"`
}

type reviewReport struct {
	Days              int                `json:"days"`
	StartDate         string             `json:"startDate"`
	EndDate           string             `json:"endDate"`
	HabitsActive      int                `json:"habitsActive"`
	HabitCheckIns     int                `json:"habitCheckIns"`
	HabitPossible     int                `json:"habitPossible"`
	HabitRatePct      int                `json:"habitRatePct"`
	BestStreakHabit   string             `json:"bestStreakHabit,omitempty"`
	BestStreakDays    int                `json:"bestStreakDays"`
	FocusMinutes      int                `json:"focusMinutes"`
	FocusPrevMinutes  int                `json:"focusPrevMinutes"`
	FocusDeltaMinutes int                `json:"focusDeltaMinutes"`
	FocusSessions     int                `json:"focusSessions"`
	FocusDaily        []reviewDailyFocus `json:"focusDaily"`
	JournalEntries    int                `json:"journalEntries"`
	JournalMoods      map[string]int     `json:"journalMoods"`
	NotesUpdated      int                `json:"notesUpdated"`
	NotesTotal        int                `json:"notesTotal"`
}

var sparkBlocks = []rune("▁▂▃▄▅▆▇█")

func renderSparkline(values []int) string {
	if len(values) == 0 {
		return ""
	}
	maxV := 0
	for _, v := range values {
		if v > maxV {
			maxV = v
		}
	}
	var b strings.Builder
	for _, v := range values {
		if maxV == 0 || v <= 0 {
			b.WriteRune('▁')
			continue
		}
		idx := (v * (len(sparkBlocks) - 1)) / maxV
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sparkBlocks) {
			idx = len(sparkBlocks) - 1
		}
		b.WriteRune(sparkBlocks[idx])
	}
	return b.String()
}

func (a *App) runReview(g globalOpts, args []string) error {
	fs := flag.NewFlagSet("review", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	fs.Usage = func() {
		a.printHelp(helpSpec{
			Command: "hihuu review",
			Summary: "Weekly productivity review across habits, focus sessions, journals, and notes.",
			Usage:   "hihuu review [flags]",
			Flags: []helpItem{
				{"--days <n>", "Number of days to review (default: 7)"},
			},
			Examples: []string{
				"hihuu review",
				"hihuu review --days 14",
				"hihuu --json review",
			},
		})
	}
	var days int
	fs.IntVar(&days, "days", 7, "Number of days to review")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if days < 1 {
		days = 7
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
	endDay := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())
	startDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(days - 1))
	prevStart := startDay.AddDate(0, 0, -days)

	startKey := store.DateKey(startDay)
	endKey := store.DateKey(now)

	rep := reviewReport{
		Days:         days,
		StartDate:    startKey,
		EndDate:      endKey,
		JournalMoods: map[string]int{},
	}

	// Build date key set & daily focus buckets
	dateIndex := make(map[string]int, days)
	rep.FocusDaily = make([]reviewDailyFocus, days)
	for i := 0; i < days; i++ {
		dk := store.DateKey(startDay.AddDate(0, 0, i))
		dateIndex[dk] = i
		rep.FocusDaily[i] = reviewDailyFocus{DateKey: dk}
	}

	// Habits completion rate & best streak
	activeHabitIDs := map[string]bool{}
	for _, h := range p.Habits {
		if h.IsArchived {
			continue
		}
		rep.HabitsActive++
		activeHabitIDs[h.ID] = true
		st := store.ComputeHabitStreak(h, p.HabitLogs, now)
		if st.Current > rep.BestStreakDays {
			rep.BestStreakDays = st.Current
			rep.BestStreakHabit = h.Title
		}
	}
	rep.HabitPossible = rep.HabitsActive * days
	for _, l := range p.HabitLogs {
		if !activeHabitIDs[l.HabitID] || !bool(l.IsCompleted) {
			continue
		}
		if _, ok := dateIndex[l.DateKey]; ok {
			rep.HabitCheckIns++
		}
	}
	if rep.HabitPossible > 0 {
		rep.HabitRatePct = (rep.HabitCheckIns * 100) / rep.HabitPossible
	}

	// Focus minutes & delta vs previous window
	for _, s := range p.FocusSessions {
		if s.Mode != "" && s.Mode != model.FocusModeFocus {
			continue
		}
		localT := s.CompletedAt.In(now.Location())
		dk := store.DateKey(localT)
		if idx, ok := dateIndex[dk]; ok {
			rep.FocusMinutes += s.DurationMinutes
			rep.FocusSessions++
			rep.FocusDaily[idx].Minutes += s.DurationMinutes
		} else if !localT.Before(prevStart) && localT.Before(startDay) {
			rep.FocusPrevMinutes += s.DurationMinutes
		}
	}
	rep.FocusDeltaMinutes = rep.FocusMinutes - rep.FocusPrevMinutes

	// Journals & mood breakdown
	for _, j := range p.Journals {
		if j.IsTrashed {
			continue
		}
		if _, ok := dateIndex[j.DateKey]; ok {
			rep.JournalEntries++
			mood := string(j.Mood)
			if mood == "" || mood == string(model.JournalMoodNone) {
				mood = "untagged"
			}
			rep.JournalMoods[mood]++
		}
	}

	// Notes activity
	for _, n := range p.Notes {
		if bool(n.IsTrashed) || bool(n.IsArchived) {
			continue
		}
		rep.NotesTotal++
		if !n.UpdatedAt.IsZero() && !n.UpdatedAt.Before(startDay) && !n.UpdatedAt.After(endDay) {
			rep.NotesUpdated++
		}
	}

	if g.jsonOutput {
		return a.writeJSON(rep)
	}

	// Build sparkline values
	sparkVals := make([]int, len(rep.FocusDaily))
	for i, d := range rep.FocusDaily {
		sparkVals[i] = d.Minutes
	}
	spark := renderSparkline(sparkVals)

	deltaStr := uiStyleMuted.Render("0m vs prev")
	if rep.FocusDeltaMinutes > 0 {
		deltaStr = uiStyleSuccess.Render(fmt.Sprintf("+%dm vs prev", rep.FocusDeltaMinutes))
	} else if rep.FocusDeltaMinutes < 0 {
		deltaStr = uiStyleWarn.Render(fmt.Sprintf("%dm vs prev", rep.FocusDeltaMinutes))
	}

	var sections []string

	// Habits block
	habitLine := fmt.Sprintf("  %s  %d%% (%d/%d check-ins across %d habits)",
		renderProgressBar(rep.HabitCheckIns, max(1, rep.HabitPossible), 14),
		rep.HabitRatePct, rep.HabitCheckIns, rep.HabitPossible, rep.HabitsActive)
	sections = append(sections, uiStyleSection.Render("Habits"), habitLine)
	if rep.BestStreakHabit != "" {
		sections = append(sections, fmt.Sprintf("  Top streak: %s (%s)",
			uiStyleValue.Render(rep.BestStreakHabit),
			uiStyleSuccess.Render(fmt.Sprintf("%dd", rep.BestStreakDays))))
	}

	// Focus block
	sections = append(sections, "", uiStyleSection.Render("Focus"),
		fmt.Sprintf("  Total: %s (%d sessions)  •  %s",
			uiStyleValue.Render(fmt.Sprintf("%dm", rep.FocusMinutes)),
			rep.FocusSessions,
			deltaStr),
		fmt.Sprintf("  Daily trend: %s  %s", uiStyleCmd.Render(spark), uiStyleMuted.Render(fmt.Sprintf("(%s → %s)", startKey, endKey))),
	)

	// Journal & Mood block
	sections = append(sections, "", uiStyleSection.Render("Journal"),
		fmt.Sprintf("  Entries written: %s / %d days", uiStyleValue.Render(fmt.Sprintf("%d", rep.JournalEntries)), days),
	)
	if len(rep.JournalMoods) > 0 {
		moodKeys := make([]string, 0, len(rep.JournalMoods))
		for k := range rep.JournalMoods {
			moodKeys = append(moodKeys, k)
		}
		slices.Sort(moodKeys)
		var moodParts []string
		for _, k := range moodKeys {
			moodParts = append(moodParts, fmt.Sprintf("%s:%d", k, rep.JournalMoods[k]))
		}
		sections = append(sections, "  Moods: "+uiStyleMuted.Render(strings.Join(moodParts, "  ")))
	}

	// Notes block
	sections = append(sections, "", uiStyleSection.Render("Notes"),
		fmt.Sprintf("  Updated this period: %s  •  Active total: %s",
			uiStyleValue.Render(fmt.Sprintf("%d", rep.NotesUpdated)),
			uiStyleMuted.Render(fmt.Sprintf("%d", rep.NotesTotal))),
	)

	badge := renderBadge(fmt.Sprintf("%dD REVIEW", days), uiPrimary)
	fmt.Fprintln(a.Stdout, renderCard(fmt.Sprintf("Productivity Review (%s → %s)", startKey, endKey), badge, lipgloss.JoinVertical(lipgloss.Left, sections...), uiPrimary))
	return nil
}

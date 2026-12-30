package store

import (
	"slices"
	"time"

	"github.com/perdidev/hihuu-cli/internal/model"
)

// DateKey formats a time.Time as YYYY-MM-DD in its location.
func DateKey(t time.Time) string {
	return t.Format("2006-01-02")
}

// FindHabitLog returns the index of the log for habitID on dateKey, or -1.
func FindHabitLog(logs []model.HabitLog, habitID, dateKey string) int {
	for i := range logs {
		if logs[i].HabitID == habitID && logs[i].DateKey == dateKey {
			return i
		}
	}
	return -1
}

// HabitStreak holds current and longest streak counts for a habit.
type HabitStreak struct {
	Current int `json:"current"`
	Longest int `json:"longest"`
}

// ComputeHabitStreak calculates the current and longest streak for a habit as
// of `today` (using today's location).
//
// For daily and specificDays habits, streaks count consecutive scheduled days
// that are completed (skipped days neither increment nor break the streak; if
// today is not yet completed, the current streak still counts up to yesterday).
// For weeklyTarget habits, streaks count consecutive ISO weeks meeting
// WeeklyTarget (or TargetCount if WeeklyTarget <= 0).
func ComputeHabitStreak(h model.Habit, logs []model.HabitLog, today time.Time) HabitStreak {
	completed := make(map[string]bool)
	skipped := make(map[string]bool)
	var allDates []string

	for _, l := range logs {
		if l.HabitID != h.ID {
			continue
		}
		if l.IsCompleted {
			completed[l.DateKey] = true
			allDates = append(allDates, l.DateKey)
		} else if l.IsSkipped {
			skipped[l.DateKey] = true
			allDates = append(allDates, l.DateKey)
		}
	}

	if len(completed) == 0 {
		return HabitStreak{}
	}

	if h.Frequency == model.HabitFrequencyWeeklyTarget {
		return computeWeeklyStreak(h, completed, today)
	}

	// Build scheduled weekday set for specificDays (1=Mon..7=Sun).
	var scheduledDays map[int]bool
	if h.Frequency == model.HabitFrequencySpecificDays && len(h.TargetDays.Value) > 0 {
		scheduledDays = make(map[int]bool, len(h.TargetDays.Value))
		for _, d := range h.TargetDays.Value {
			scheduledDays[d] = true
		}
	}
	isScheduled := func(d time.Time) bool {
		if scheduledDays == nil {
			return true
		}
		wd := isoWeekday(d.Weekday())
		return scheduledDays[wd]
	}

	// Compute current streak walking backwards from today.
	day := startOfDay(today)
	todayKey := DateKey(day)
	if !completed[todayKey] {
		day = day.AddDate(0, 0, -1)
	}

	current := 0
	for i := 0; i < 3650; i++ { // cap at 10 years
		if !isScheduled(day) {
			day = day.AddDate(0, 0, -1)
			continue
		}
		key := DateKey(day)
		if completed[key] {
			current++
			day = day.AddDate(0, 0, -1)
			continue
		}
		if skipped[key] {
			day = day.AddDate(0, 0, -1)
			continue
		}
		break
	}

	// Compute longest streak from earliest logged date to today.
	slices.Sort(allDates)
	earliest, err := time.ParseInLocation("2006-01-02", allDates[0], today.Location())
	if err != nil {
		return HabitStreak{Current: current, Longest: current}
	}
	end := startOfDay(today)
	longest := current
	run := 0
	for d := earliest; !d.After(end); d = d.AddDate(0, 0, 1) {
		if !isScheduled(d) {
			continue
		}
		key := DateKey(d)
		if completed[key] {
			run++
			if run > longest {
				longest = run
			}
		} else if !skipped[key] {
			run = 0
		}
	}

	return HabitStreak{Current: current, Longest: longest}
}

func computeWeeklyStreak(h model.Habit, completed map[string]bool, today time.Time) HabitStreak {
	target := h.WeeklyTarget
	if target < 1 {
		target = 1
	}

	// Group completed dates by Monday of their ISO week.
	weekCounts := make(map[string]int)
	var earliestMonday time.Time
	for dk := range completed {
		t, err := time.ParseInLocation("2006-01-02", dk, today.Location())
		if err != nil {
			continue
		}
		mon := startOfISOWeek(t)
		weekCounts[DateKey(mon)]++
		if earliestMonday.IsZero() || mon.Before(earliestMonday) {
			earliestMonday = mon
		}
	}

	thisMon := startOfISOWeek(today)
	curMon := thisMon
	if weekCounts[DateKey(curMon)] < target {
		curMon = curMon.AddDate(0, 0, -7)
	}
	current := 0
	for i := 0; i < 520; i++ {
		if weekCounts[DateKey(curMon)] >= target {
			current++
			curMon = curMon.AddDate(0, 0, -7)
		} else {
			break
		}
	}

	longest := current
	run := 0
	for mon := earliestMonday; !mon.After(thisMon); mon = mon.AddDate(0, 0, 7) {
		if weekCounts[DateKey(mon)] >= target {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}

	return HabitStreak{Current: current, Longest: longest}
}

func isoWeekday(w time.Weekday) int {
	if w == time.Sunday {
		return 7
	}
	return int(w)
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func startOfISOWeek(t time.Time) time.Time {
	d := startOfDay(t)
	offset := isoWeekday(d.Weekday()) - 1
	return d.AddDate(0, 0, -offset)
}

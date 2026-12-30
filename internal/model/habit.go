package model

import (
	"fmt"
	"strings"
)

type HabitType string

const (
	HabitTypeBuild HabitType = "build"
	HabitTypeQuit  HabitType = "quit"
)

func (t HabitType) IsValid() bool {
	return t == HabitTypeBuild || t == HabitTypeQuit
}

type HabitFrequency string

const (
	HabitFrequencyDaily        HabitFrequency = "daily"
	HabitFrequencySpecificDays HabitFrequency = "specificDays"
	HabitFrequencyWeeklyTarget HabitFrequency = "weeklyTarget"
)

func (f HabitFrequency) IsValid() bool {
	switch f {
	case HabitFrequencyDaily, HabitFrequencySpecificDays, HabitFrequencyWeeklyTarget:
		return true
	default:
		return false
	}
}

type HabitTimeOfDay string

const (
	HabitTimeMorning   HabitTimeOfDay = "morning"
	HabitTimeAfternoon HabitTimeOfDay = "afternoon"
	HabitTimeEvening   HabitTimeOfDay = "evening"
	HabitTimeNight     HabitTimeOfDay = "night"
	HabitTimeAnytime   HabitTimeOfDay = "anytime"
)

func (t HabitTimeOfDay) IsValid() bool {
	switch t {
	case HabitTimeMorning, HabitTimeAfternoon, HabitTimeEvening, HabitTimeNight, HabitTimeAnytime:
		return true
	default:
		return false
	}
}

// Habit mirrors hihuu-app's HabitModel SQLite/backup representation.
type Habit struct {
	ID                   string            `json:"id"`
	UserID               string            `json:"user_id"`
	Title                string            `json:"title"`
	Description          string            `json:"description"`
	IconKey              string            `json:"icon_key"`
	ColorHex             string            `json:"color_hex"`
	HabitType            HabitType         `json:"habit_type"`
	Frequency            HabitFrequency    `json:"frequency"`
	TargetDays           JSONString[[]int] `json:"target_days_json"`
	TargetCount          int               `json:"target_count"`
	Unit                 string            `json:"unit"`
	StepSize             int               `json:"step_size"`
	Category             string            `json:"category"`
	FocusDurationMinutes int               `json:"focus_duration_minutes"`
	WeeklyTarget         int               `json:"weekly_target"`
	ReminderTime         *string           `json:"reminder_time"`
	TimeOfDay            HabitTimeOfDay    `json:"time_of_day"`
	IsArchived           IntBool           `json:"is_archived"`
	SortOrder            int               `json:"sort_order"`
	CreatedAt            FlexTime          `json:"created_at"`
	UpdatedAt            FlexTime          `json:"updated_at"`
}

func (h *Habit) Validate() error {
	if strings.TrimSpace(h.ID) == "" {
		return fmt.Errorf("habit id is required")
	}
	if strings.TrimSpace(h.Title) == "" {
		return fmt.Errorf("habit %q title is required", h.ID)
	}
	if h.HabitType != "" && !h.HabitType.IsValid() {
		return fmt.Errorf("habit %q has invalid habit_type %q", h.ID, h.HabitType)
	}
	if h.Frequency != "" && !h.Frequency.IsValid() {
		return fmt.Errorf("habit %q has invalid frequency %q", h.ID, h.Frequency)
	}
	if h.TimeOfDay != "" && !h.TimeOfDay.IsValid() {
		return fmt.Errorf("habit %q has invalid time_of_day %q", h.ID, h.TimeOfDay)
	}
	if h.TargetCount < 1 {
		return fmt.Errorf("habit %q target_count must be >= 1", h.ID)
	}
	if h.StepSize < 1 {
		return fmt.Errorf("habit %q step_size must be >= 1", h.ID)
	}
	for _, d := range h.TargetDays.Value {
		if d < 1 || d > 7 {
			return fmt.Errorf("habit %q has invalid target day %d (must be 1..7)", h.ID, d)
		}
	}
	return nil
}

// HabitLog mirrors hihuu-app's HabitLogModel SQLite/backup representation.
type HabitLog struct {
	ID             string    `json:"id"`
	HabitID        string    `json:"habit_id"`
	UserID         string    `json:"user_id"`
	DateKey        string    `json:"date_key"`
	CompletedCount int       `json:"completed_count"`
	IsCompleted    IntBool   `json:"is_completed"`
	IsSkipped      IntBool   `json:"is_skipped"`
	CompletedAt    *FlexTime `json:"completed_at"`
	Note           string    `json:"note"`
}

func (l *HabitLog) Validate() error {
	if strings.TrimSpace(l.ID) == "" {
		return fmt.Errorf("habit log id is required")
	}
	if strings.TrimSpace(l.HabitID) == "" {
		return fmt.Errorf("habit log %q habit_id is required", l.ID)
	}
	if !ValidDateKey(l.DateKey) {
		return fmt.Errorf("habit log %q has invalid date_key %q (expected YYYY-MM-DD)", l.ID, l.DateKey)
	}
	if l.CompletedCount < 0 {
		return fmt.Errorf("habit log %q completed_count must be >= 0", l.ID)
	}
	return nil
}

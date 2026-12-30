package model

import (
	"fmt"
	"strings"
)

// FocusTimerMode matches hihuu-app's FocusTimerMode enum.
type FocusTimerMode string

const (
	FocusModeFocus      FocusTimerMode = "focus"
	FocusModeShortBreak FocusTimerMode = "shortBreak"
	FocusModeLongBreak  FocusTimerMode = "longBreak"
)

func (m FocusTimerMode) IsValid() bool {
	switch m {
	case FocusModeFocus, FocusModeShortBreak, FocusModeLongBreak:
		return true
	default:
		return false
	}
}

// FocusSession mirrors hihuu-app's FocusSessionModel SQLite/backup representation.
type FocusSession struct {
	ID              string         `json:"id"`
	UserID          string         `json:"user_id"`
	TaskID          *string        `json:"task_id"`
	TaskTitle       *string        `json:"task_title"`
	DurationMinutes int            `json:"duration_minutes"`
	Mode            FocusTimerMode `json:"mode"`
	CompletedAt     FlexTime       `json:"completed_at"`
}

func (s *FocusSession) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return fmt.Errorf("focus session id is required")
	}
	if s.DurationMinutes <= 0 {
		return fmt.Errorf("focus session %q must have positive duration_minutes", s.ID)
	}
	if s.Mode != "" && !s.Mode.IsValid() {
		return fmt.Errorf("focus session %q has invalid mode %q", s.ID, s.Mode)
	}
	return nil
}

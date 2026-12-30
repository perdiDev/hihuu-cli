package cli

import (
	"context"
	"time"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

type nativeHabitsSyncResult struct {
	HabitsPulled  int `json:"habitsPulled,omitempty"`
	HabitsDeleted int `json:"habitsDeleted,omitempty"`
	HabitsPushed  int `json:"habitsPushed,omitempty"`
	LogsPulled    int `json:"logsPulled,omitempty"`
	LogsDeleted   int `json:"logsDeleted,omitempty"`
	LogsPushed    int `json:"logsPushed,omitempty"`
}

func habitToBackendPayload(h model.Habit) map[string]any {
	days := h.TargetDays.Value
	if len(days) == 0 {
		days = []int{1, 2, 3, 4, 5, 6, 7}
	}
	habitType := string(h.HabitType)
	if habitType == "" {
		habitType = string(model.HabitTypeBuild)
	}
	freq := string(h.Frequency)
	if freq == "" {
		freq = string(model.HabitFrequencyDaily)
	}
	timeOfDay := string(h.TimeOfDay)
	if timeOfDay == "" {
		timeOfDay = string(model.HabitTimeAnytime)
	}
	iconKey := h.IconKey
	if iconKey == "" {
		iconKey = "check"
	}
	colorHex := h.ColorHex
	if colorHex == "" {
		colorHex = "#4F7CAC"
	}
	targetCount := h.TargetCount
	if targetCount < 1 {
		targetCount = 1
	}
	stepSize := h.StepSize
	if stepSize < 1 {
		stepSize = 1
	}
	return map[string]any{
		"id":                   h.ID,
		"title":                h.Title,
		"description":          h.Description,
		"category":             h.Category,
		"unit":                 h.Unit,
		"iconKey":              iconKey,
		"colorHex":             colorHex,
		"habitType":            habitType,
		"frequency":            freq,
		"targetDays":           days,
		"targetCount":          targetCount,
		"stepSize":             stepSize,
		"focusDurationMinutes": h.FocusDurationMinutes,
		"weeklyTarget":         h.WeeklyTarget,
		"reminderTime":         h.ReminderTime,
		"timeOfDay":            timeOfDay,
		"isArchived":           bool(h.IsArchived),
		"sortOrder":            h.SortOrder,
	}
}

func backendHabitToModel(bh client.BackendHabit) model.Habit {
	days := bh.TargetDays
	if len(days) == 0 {
		days = []int{1, 2, 3, 4, 5, 6, 7}
	}
	habitType := model.HabitType(bh.HabitType)
	if !habitType.IsValid() {
		habitType = model.HabitTypeBuild
	}
	freq := model.HabitFrequency(bh.Frequency)
	if !freq.IsValid() {
		freq = model.HabitFrequencyDaily
	}
	timeOfDay := model.HabitTimeOfDay(bh.TimeOfDay)
	if !timeOfDay.IsValid() {
		timeOfDay = model.HabitTimeAnytime
	}
	iconKey := bh.IconKey
	if iconKey == "" {
		iconKey = "check"
	}
	colorHex := bh.ColorHex
	if colorHex == "" {
		colorHex = "#4F7CAC"
	}
	targetCount := bh.TargetCount
	if targetCount < 1 {
		targetCount = 1
	}
	stepSize := bh.StepSize
	if stepSize < 1 {
		stepSize = 1
	}
	return model.Habit{
		ID:                   bh.ID,
		Title:                bh.Title,
		Description:          bh.Description,
		Category:             bh.Category,
		Unit:                 bh.Unit,
		IconKey:              iconKey,
		ColorHex:             colorHex,
		HabitType:            habitType,
		Frequency:            freq,
		TargetDays:           model.JSONString[[]int]{Value: days},
		TargetCount:          targetCount,
		StepSize:             stepSize,
		FocusDurationMinutes: bh.FocusDurationMinutes,
		WeeklyTarget:         bh.WeeklyTarget,
		ReminderTime:         bh.ReminderTime,
		TimeOfDay:            timeOfDay,
		IsArchived:           model.IntBool(bh.IsArchived),
		SortOrder:            bh.SortOrder,
		CreatedAt:            model.FlexTime{Time: time.Unix(bh.CreatedAt, 0).UTC()},
		UpdatedAt:            model.FlexTime{Time: time.Unix(bh.UpdatedAt, 0).UTC()},
	}
}

func habitLogToBackendPayload(l model.HabitLog) map[string]any {
	var completedAt *string
	if l.CompletedAt != nil && !l.CompletedAt.Time.IsZero() {
		formatted := l.CompletedAt.Time.UTC().Format(time.RFC3339)
		completedAt = &formatted
	}
	return map[string]any{
		"id":             l.ID,
		"habitId":        l.HabitID,
		"dateKey":        l.DateKey,
		"completedCount": l.CompletedCount,
		"isCompleted":    bool(l.IsCompleted),
		"isSkipped":      bool(l.IsSkipped),
		"completedAt":    completedAt,
		"note":           l.Note,
	}
}

func backendHabitLogToModel(bl client.BackendHabitLog) model.HabitLog {
	var completedAt *model.FlexTime
	if bl.CompletedAt != nil && *bl.CompletedAt != "" {
		if parsed, err := time.Parse(time.RFC3339, *bl.CompletedAt); err == nil {
			completedAt = &model.FlexTime{Time: parsed.UTC()}
		}
	}
	return model.HabitLog{
		ID:             bl.ID,
		HabitID:        bl.HabitID,
		DateKey:        bl.DateKey,
		CompletedCount: bl.CompletedCount,
		IsCompleted:    model.IntBool(bl.IsCompleted),
		IsSkipped:      model.IntBool(bl.IsSkipped),
		CompletedAt:    completedAt,
		Note:           bl.Note,
	}
}

func syncHabitsAndLogsPull(ctx context.Context, c *client.Client, ds *store.LocalStore, now time.Time) (nativeHabitsSyncResult, error) {
	var res nativeHabitsSyncResult
	st, err := ds.LoadSyncState()
	if err != nil {
		return res, err
	}
	habitsRes, err := c.ListBackendHabits(ctx, client.ListHabitsOptions{
		UpdatedSince:   st.Native.HabitsUpdatedSince,
		IncludeDeleted: true,
	})
	if err != nil {
		return res, err
	}
	logsRes, err := c.ListBackendHabitLogs(ctx, client.ListHabitLogsOptions{
		UpdatedSince:   st.Native.HabitLogsUpdatedSince,
		IncludeDeleted: true,
	})
	if err != nil {
		return res, err
	}

	maxHabitUpdated := st.Native.HabitsUpdatedSince
	maxLogUpdated := st.Native.HabitLogsUpdatedSince

	var payload *model.BackupPayload
	if ds.Exists() {
		p, err := ds.Load()
		if err != nil {
			return res, err
		}
		payload = p
	} else {
		payload = &model.BackupPayload{App: model.BackupAppID, Version: model.BackupFormatVersion}
	}

	changed := false

	// Merge habits
	habitIdx := make(map[string]int, len(payload.Habits))
	for i, h := range payload.Habits {
		habitIdx[h.ID] = i
	}
	deletedHabits := make(map[string]bool)
	for _, bh := range habitsRes.Habits {
		if bh.UpdatedAt > maxHabitUpdated {
			maxHabitUpdated = bh.UpdatedAt
		}
		if bh.DeletedAt != nil {
			deletedHabits[bh.ID] = true
			continue
		}
		converted := backendHabitToModel(bh)
		if idx, exists := habitIdx[bh.ID]; exists {
			if converted.UpdatedAt.Time.After(payload.Habits[idx].UpdatedAt.Time) || payload.Habits[idx].UpdatedAt.Time.IsZero() {
				converted.UserID = payload.Habits[idx].UserID
				payload.Habits[idx] = converted
				res.HabitsPulled++
				changed = true
			}
		} else {
			payload.Habits = append(payload.Habits, converted)
			habitIdx[bh.ID] = len(payload.Habits) - 1
			res.HabitsPulled++
			changed = true
		}
	}
	if len(deletedHabits) > 0 {
		kept := payload.Habits[:0]
		for _, h := range payload.Habits {
			if deletedHabits[h.ID] {
				res.HabitsDeleted++
				changed = true
				continue
			}
			kept = append(kept, h)
		}
		payload.Habits = kept
	}

	// Merge habit logs
	logIdx := make(map[string]int, len(payload.HabitLogs))
	for i, l := range payload.HabitLogs {
		logIdx[l.ID] = i
	}
	deletedLogs := make(map[string]bool)
	for _, bl := range logsRes.Logs {
		if bl.UpdatedAt > maxLogUpdated {
			maxLogUpdated = bl.UpdatedAt
		}
		if bl.DeletedAt != nil || deletedHabits[bl.HabitID] {
			deletedLogs[bl.ID] = true
			continue
		}
		converted := backendHabitLogToModel(bl)
		if idx, exists := logIdx[bl.ID]; exists {
			converted.UserID = payload.HabitLogs[idx].UserID
			payload.HabitLogs[idx] = converted
			res.LogsPulled++
			changed = true
		} else {
			payload.HabitLogs = append(payload.HabitLogs, converted)
			logIdx[bl.ID] = len(payload.HabitLogs) - 1
			res.LogsPulled++
			changed = true
		}
	}
	if len(deletedLogs) > 0 || len(deletedHabits) > 0 {
		kept := payload.HabitLogs[:0]
		for _, l := range payload.HabitLogs {
			if deletedLogs[l.ID] || deletedHabits[l.HabitID] {
				res.LogsDeleted++
				changed = true
				continue
			}
			kept = append(kept, l)
		}
		payload.HabitLogs = kept
	}

	if changed {
		if _, _, err := ds.Save(payload, now); err != nil {
			return res, err
		}
	}
	if maxHabitUpdated != st.Native.HabitsUpdatedSince || maxLogUpdated != st.Native.HabitLogsUpdatedSince {
		st.Native.HabitsUpdatedSince = maxHabitUpdated
		st.Native.HabitLogsUpdatedSince = maxLogUpdated
		if err := ds.SaveSyncState(st); err != nil {
			return res, err
		}
	}
	return res, nil
}

func syncHabitsAndLogsPush(ctx context.Context, c *client.Client, payload *model.BackupPayload) (nativeHabitsSyncResult, error) {
	var res nativeHabitsSyncResult
	for _, h := range payload.Habits {
		body := habitToBackendPayload(h)
		if _, err := c.UpdateBackendHabit(ctx, h.ID, body); err != nil {
			if isAPIStatus(err, 404) {
				if _, createErr := c.CreateBackendHabit(ctx, body); createErr != nil {
					return res, createErr
				}
			} else {
				return res, err
			}
		}
		res.HabitsPushed++
	}
	for _, l := range payload.HabitLogs {
		body := habitLogToBackendPayload(l)
		if _, err := c.UpsertBackendHabitLog(ctx, body); err != nil {
			return res, err
		}
		res.LogsPushed++
	}
	return res, nil
}

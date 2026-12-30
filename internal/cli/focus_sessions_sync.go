package cli

import (
	"context"
	"time"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

type nativeFocusSyncResult struct {
	SessionsPulled  int `json:"focusSessionsPulled,omitempty"`
	SessionsDeleted int `json:"focusSessionsDeleted,omitempty"`
	SessionsPushed  int `json:"focusSessionsPushed,omitempty"`
}

func focusSessionToBackendPayload(s model.FocusSession) map[string]any {
	mode := string(s.Mode)
	if mode == "" {
		mode = string(model.FocusModeFocus)
	}
	completedAt := s.CompletedAt.Time
	if completedAt.IsZero() {
		completedAt = time.Now().UTC()
	}
	return map[string]any{
		"id":              s.ID,
		"taskId":          s.TaskID,
		"taskTitle":       s.TaskTitle,
		"durationMinutes": s.DurationMinutes,
		"mode":            mode,
		"completedAt":     completedAt.UTC().Format(time.RFC3339),
	}
}

func backendFocusSessionToModel(bs client.BackendFocusSession) model.FocusSession {
	mode := model.FocusTimerMode(bs.Mode)
	if !mode.IsValid() {
		mode = model.FocusModeFocus
	}
	completedAt, err := time.Parse(time.RFC3339, bs.CompletedAt)
	if err != nil {
		completedAt = time.Unix(bs.UpdatedAt, 0).UTC()
	}
	return model.FocusSession{
		ID:              bs.ID,
		TaskID:          bs.TaskID,
		TaskTitle:       bs.TaskTitle,
		DurationMinutes: bs.DurationMinutes,
		Mode:            mode,
		CompletedAt:     model.FlexTime{Time: completedAt.UTC()},
	}
}

func syncFocusSessionsPull(ctx context.Context, c *client.Client, ds *store.LocalStore, now time.Time) (nativeFocusSyncResult, error) {
	var res nativeFocusSyncResult
	st, err := ds.LoadSyncState()
	if err != nil {
		return res, err
	}
	remoteRes, err := c.ListBackendFocusSessions(ctx, client.ListFocusSessionsOptions{
		UpdatedSince:   st.Native.FocusSessionsUpdatedSince,
		IncludeDeleted: true,
	})
	if err != nil {
		return res, err
	}

	maxUpdated := st.Native.FocusSessionsUpdatedSince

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
	idxByID := make(map[string]int, len(payload.FocusSessions))
	for i, s := range payload.FocusSessions {
		idxByID[s.ID] = i
	}
	deletedIDs := make(map[string]bool)

	for _, bs := range remoteRes.Sessions {
		if bs.UpdatedAt > maxUpdated {
			maxUpdated = bs.UpdatedAt
		}
		if bs.DeletedAt != nil {
			deletedIDs[bs.ID] = true
			continue
		}
		converted := backendFocusSessionToModel(bs)
		if idx, exists := idxByID[bs.ID]; exists {
			converted.UserID = payload.FocusSessions[idx].UserID
			payload.FocusSessions[idx] = converted
		} else {
			payload.FocusSessions = append(payload.FocusSessions, converted)
			idxByID[bs.ID] = len(payload.FocusSessions) - 1
		}
		res.SessionsPulled++
		changed = true
	}

	if len(deletedIDs) > 0 {
		kept := payload.FocusSessions[:0]
		for _, s := range payload.FocusSessions {
			if deletedIDs[s.ID] {
				res.SessionsDeleted++
				changed = true
				continue
			}
			kept = append(kept, s)
		}
		payload.FocusSessions = kept
	}

	if changed {
		if _, _, err := ds.Save(payload, now); err != nil {
			return res, err
		}
	}
	if maxUpdated != st.Native.FocusSessionsUpdatedSince {
		st.Native.FocusSessionsUpdatedSince = maxUpdated
		if err := ds.SaveSyncState(st); err != nil {
			return res, err
		}
	}
	return res, nil
}

func syncFocusSessionsPush(ctx context.Context, c *client.Client, payload *model.BackupPayload) (nativeFocusSyncResult, error) {
	var res nativeFocusSyncResult
	for _, s := range payload.FocusSessions {
		if _, err := c.UpsertBackendFocusSession(ctx, focusSessionToBackendPayload(s)); err != nil {
			return res, err
		}
		res.SessionsPushed++
	}
	return res, nil
}

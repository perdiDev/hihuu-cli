package cli

import (
	"context"
	"time"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

type nativeJournalTemplatesSyncResult struct {
	TemplatesPulled  int `json:"journalTemplatesPulled,omitempty"`
	TemplatesDeleted int `json:"journalTemplatesDeleted,omitempty"`
	TemplatesPushed  int `json:"journalTemplatesPushed,omitempty"`
}

func journalTemplateToBackendPayload(t model.JournalTemplate) map[string]any {
	sections := make([]map[string]any, 0, len(t.Sections.Value))
	for _, s := range t.Sections.Value {
		sections = append(sections, map[string]any{
			"id":    s.ID,
			"title": s.Title,
			"hint":  s.Hint,
		})
	}
	tags := t.DefaultTags.Value
	if tags == nil {
		tags = []string{}
	}
	iconKey := t.IconKey
	if iconKey == "" {
		iconKey = "book"
	}
	colorHex := t.ColorHex
	if colorHex == "" {
		colorHex = "#4F7CAC"
	}
	return map[string]any{
		"id":          t.ID,
		"name":        t.Name,
		"description": t.Description,
		"iconKey":     iconKey,
		"colorHex":    colorHex,
		"sections":    sections,
		"defaultTags": tags,
		"isDefault":   bool(t.IsDefault),
		"sortOrder":   t.SortOrder,
	}
}

func backendJournalTemplateToModel(bt client.BackendJournalTemplate) model.JournalTemplate {
	sections := make([]model.JournalPromptSection, 0, len(bt.Sections))
	for _, s := range bt.Sections {
		sections = append(sections, model.JournalPromptSection{
			ID:    s.ID,
			Title: s.Title,
			Hint:  s.Hint,
		})
	}
	tags := bt.DefaultTags
	if tags == nil {
		tags = []string{}
	}
	return model.JournalTemplate{
		ID:          bt.ID,
		Name:        bt.Name,
		Description: bt.Description,
		IconKey:     bt.IconKey,
		ColorHex:    bt.ColorHex,
		Sections:    model.JSONString[[]model.JournalPromptSection]{Value: sections},
		DefaultTags: model.JSONString[[]string]{Value: tags},
		IsDefault:   model.IntBool(bt.IsDefault),
		SortOrder:   bt.SortOrder,
		CreatedAt:   model.FlexTime{Time: time.Unix(bt.CreatedAt, 0).UTC()},
		UpdatedAt:   model.FlexTime{Time: time.Unix(bt.UpdatedAt, 0).UTC()},
	}
}

func syncJournalTemplatesPull(ctx context.Context, c *client.Client, ds *store.LocalStore, now time.Time) (nativeJournalTemplatesSyncResult, error) {
	var res nativeJournalTemplatesSyncResult
	st, err := ds.LoadSyncState()
	if err != nil {
		return res, err
	}
	remoteRes, err := c.ListBackendJournalTemplates(ctx, client.ListJournalTemplatesOptions{
		UpdatedSince:   st.Native.JournalTemplatesUpdatedSince,
		IncludeDeleted: true,
	})
	if err != nil {
		return res, err
	}

	maxUpdated := st.Native.JournalTemplatesUpdatedSince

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
	idxByID := make(map[string]int, len(payload.JournalTemplates))
	for i, t := range payload.JournalTemplates {
		idxByID[t.ID] = i
	}
	deletedIDs := make(map[string]bool)

	for _, bt := range remoteRes.Templates {
		if bt.UpdatedAt > maxUpdated {
			maxUpdated = bt.UpdatedAt
		}
		if bt.DeletedAt != nil {
			deletedIDs[bt.ID] = true
			continue
		}
		converted := backendJournalTemplateToModel(bt)
		if idx, exists := idxByID[bt.ID]; exists {
			if converted.UpdatedAt.Time.After(payload.JournalTemplates[idx].UpdatedAt.Time) || payload.JournalTemplates[idx].UpdatedAt.Time.IsZero() {
				converted.UserID = payload.JournalTemplates[idx].UserID
				payload.JournalTemplates[idx] = converted
				res.TemplatesPulled++
				changed = true
			}
		} else {
			payload.JournalTemplates = append(payload.JournalTemplates, converted)
			idxByID[bt.ID] = len(payload.JournalTemplates) - 1
			res.TemplatesPulled++
			changed = true
		}
	}

	if len(deletedIDs) > 0 {
		kept := payload.JournalTemplates[:0]
		for _, t := range payload.JournalTemplates {
			if deletedIDs[t.ID] {
				res.TemplatesDeleted++
				changed = true
				continue
			}
			kept = append(kept, t)
		}
		payload.JournalTemplates = kept
	}

	if changed {
		if _, _, err := ds.Save(payload, now); err != nil {
			return res, err
		}
	}
	if maxUpdated != st.Native.JournalTemplatesUpdatedSince {
		st.Native.JournalTemplatesUpdatedSince = maxUpdated
		if err := ds.SaveSyncState(st); err != nil {
			return res, err
		}
	}
	return res, nil
}

func syncJournalTemplatesPush(ctx context.Context, c *client.Client, payload *model.BackupPayload) (nativeJournalTemplatesSyncResult, error) {
	var res nativeJournalTemplatesSyncResult
	for _, t := range payload.JournalTemplates {
		if t.IsDefault {
			continue
		}
		body := journalTemplateToBackendPayload(t)
		if _, err := c.UpdateBackendJournalTemplate(ctx, t.ID, body); err != nil {
			if isAPIStatus(err, 404) {
				if _, createErr := c.CreateBackendJournalTemplate(ctx, body); createErr != nil {
					return res, createErr
				}
			} else {
				return res, err
			}
		}
		res.TemplatesPushed++
	}
	return res, nil
}

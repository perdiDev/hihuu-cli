package cli

import (
	"context"
	"errors"
	"time"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

type nativeNotesJournalsSyncResult struct {
	NotesPulled     int `json:"notesPulled,omitempty"`
	NotesDeleted    int `json:"notesDeleted,omitempty"`
	NotesPushed     int `json:"notesPushed,omitempty"`
	JournalsPulled  int `json:"journalsPulled,omitempty"`
	JournalsDeleted int `json:"journalsDeleted,omitempty"`
	JournalsPushed  int `json:"journalsPushed,omitempty"`
}

func isAPIStatus(err error, code int) bool {
	var apiErr *model.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == code
}

func noteToBackendPayload(n model.Note) map[string]any {
	checklist := make([]map[string]any, 0, len(n.Checklist.Value))
	for _, item := range n.Checklist.Value {
		checklist = append(checklist, map[string]any{
			"id":     item.ID,
			"text":   item.Text,
			"isDone": item.IsDone,
		})
	}
	tags := n.Tags.Value
	if tags == nil {
		tags = []string{}
	}
	color := string(n.Color)
	if color == "" {
		color = string(model.NoteColorNone)
	}
	return map[string]any{
		"id":         n.ID,
		"title":      n.Title,
		"content":    n.Content,
		"checklist":  checklist,
		"tags":       tags,
		"color":      color,
		"isPinned":   bool(n.IsPinned),
		"isArchived": bool(n.IsArchived),
		"isTrashed":  bool(n.IsTrashed),
		"isLocked":   bool(n.IsLocked),
	}
}

func backendNoteToModel(bn client.BackendNote) model.Note {
	checklist := make([]model.NoteChecklistItem, 0, len(bn.Checklist))
	for _, item := range bn.Checklist {
		checklist = append(checklist, model.NoteChecklistItem{
			ID:     item.ID,
			Text:   item.Text,
			IsDone: item.IsDone,
		})
	}
	tags := bn.Tags
	if tags == nil {
		tags = []string{}
	}
	color := model.NoteColor(bn.Color)
	if color == "" || !color.IsValid() {
		color = model.NoteColorNone
	}
	return model.Note{
		ID:         bn.ID,
		Title:      bn.Title,
		Content:    bn.Content,
		Checklist:  model.JSONString[[]model.NoteChecklistItem]{Value: checklist},
		Tags:       model.JSONString[[]string]{Value: tags},
		Color:      color,
		IsPinned:   model.IntBool(bn.IsPinned),
		IsArchived: model.IntBool(bn.IsArchived),
		IsTrashed:  model.IntBool(bn.IsTrashed),
		IsLocked:   model.IntBool(bn.IsLocked),
		CreatedAt:  model.FlexTime{Time: time.Unix(bn.CreatedAt, 0).UTC()},
		UpdatedAt:  model.FlexTime{Time: time.Unix(bn.UpdatedAt, 0).UTC()},
	}
}

func journalToBackendPayload(j model.JournalEntry) map[string]any {
	sections := make([]map[string]any, 0, len(j.Sections.Value))
	for _, s := range j.Sections.Value {
		sections = append(sections, map[string]any{
			"id":     s.ID,
			"title":  s.Title,
			"hint":   s.Hint,
			"answer": s.Answer,
		})
	}
	tags := j.Tags.Value
	if tags == nil {
		tags = []string{}
	}
	mood := string(j.Mood)
	if mood == "" {
		mood = string(model.JournalMoodNone)
	}
	color := string(j.Color)
	if color == "" {
		color = string(model.NoteColorNone)
	}
	return map[string]any{
		"id":           j.ID,
		"dateKey":      j.DateKey,
		"templateId":   j.TemplateID,
		"templateName": j.TemplateName,
		"title":        j.Title,
		"content":      j.Content,
		"sections":     sections,
		"mood":         mood,
		"tags":         tags,
		"color":        color,
		"isPinned":     bool(j.IsPinned),
		"isLocked":     bool(j.IsLocked),
		"isTrashed":    bool(j.IsTrashed),
	}
}

func backendJournalToModel(bj client.BackendJournalEntry) model.JournalEntry {
	sections := make([]model.JournalSectionAnswer, 0, len(bj.Sections))
	for _, s := range bj.Sections {
		sections = append(sections, model.JournalSectionAnswer{
			ID:     s.ID,
			Title:  s.Title,
			Hint:   s.Hint,
			Answer: s.Answer,
		})
	}
	tags := bj.Tags
	if tags == nil {
		tags = []string{}
	}
	mood := model.JournalMood(bj.Mood)
	if mood == "" || !mood.IsValid() {
		mood = model.JournalMoodNone
	}
	color := model.NoteColor(bj.Color)
	if color == "" || !color.IsValid() {
		color = model.NoteColorNone
	}
	return model.JournalEntry{
		ID:           bj.ID,
		DateKey:      bj.DateKey,
		TemplateID:   bj.TemplateID,
		TemplateName: bj.TemplateName,
		Title:        bj.Title,
		Content:      bj.Content,
		Sections:     model.JSONString[[]model.JournalSectionAnswer]{Value: sections},
		Mood:         mood,
		Tags:         model.JSONString[[]string]{Value: tags},
		Color:        color,
		IsPinned:     model.IntBool(bj.IsPinned),
		IsLocked:     model.IntBool(bj.IsLocked),
		IsTrashed:    model.IntBool(bj.IsTrashed),
		CreatedAt:    model.FlexTime{Time: time.Unix(bj.CreatedAt, 0).UTC()},
		UpdatedAt:    model.FlexTime{Time: time.Unix(bj.UpdatedAt, 0).UTC()},
	}
}

func syncNotesAndJournalsPull(ctx context.Context, c *client.Client, ds *store.LocalStore, now time.Time) (nativeNotesJournalsSyncResult, error) {
	var res nativeNotesJournalsSyncResult
	st, err := ds.LoadSyncState()
	if err != nil {
		return res, err
	}
	var noteSince *int64
	if st.Native.NotesUpdatedSince > 0 {
		v := st.Native.NotesUpdatedSince
		noteSince = &v
	}
	var journalSince *int64
	if st.Native.JournalsUpdatedSince > 0 {
		v := st.Native.JournalsUpdatedSince
		journalSince = &v
	}
	notesRes, err := c.ListBackendNotes(ctx, client.ListNotesOptions{
		UpdatedSince:   noteSince,
		IncludeDeleted: true,
	})
	if err != nil {
		return res, err
	}
	journalsRes, err := c.ListBackendJournals(ctx, client.ListJournalsOptions{
		UpdatedSince:   journalSince,
		IncludeDeleted: true,
	})
	if err != nil {
		return res, err
	}

	maxNoteUpdated := st.Native.NotesUpdatedSince
	maxJournalUpdated := st.Native.JournalsUpdatedSince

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

	// Merge notes
	noteIdx := make(map[string]int, len(payload.Notes))
	for i, n := range payload.Notes {
		noteIdx[n.ID] = i
	}
	deletedNotes := make(map[string]bool)
	for _, bn := range notesRes.Notes {
		if bn.UpdatedAt > maxNoteUpdated {
			maxNoteUpdated = bn.UpdatedAt
		}
		if bn.DeletedAt != nil {
			deletedNotes[bn.ID] = true
			continue
		}
		converted := backendNoteToModel(bn)
		if idx, exists := noteIdx[bn.ID]; exists {
			if converted.UpdatedAt.Time.After(payload.Notes[idx].UpdatedAt.Time) || payload.Notes[idx].UpdatedAt.Time.IsZero() {
				converted.UserID = payload.Notes[idx].UserID
				payload.Notes[idx] = converted
				res.NotesPulled++
				changed = true
			}
		} else {
			payload.Notes = append(payload.Notes, converted)
			noteIdx[bn.ID] = len(payload.Notes) - 1
			res.NotesPulled++
			changed = true
		}
	}
	if len(deletedNotes) > 0 {
		kept := payload.Notes[:0]
		for _, n := range payload.Notes {
			if deletedNotes[n.ID] {
				res.NotesDeleted++
				changed = true
				continue
			}
			kept = append(kept, n)
		}
		payload.Notes = kept
	}

	// Merge journals
	journalIdx := make(map[string]int, len(payload.Journals))
	for i, j := range payload.Journals {
		journalIdx[j.ID] = i
	}
	deletedJournals := make(map[string]bool)
	for _, bj := range journalsRes.Entries {
		if bj.UpdatedAt > maxJournalUpdated {
			maxJournalUpdated = bj.UpdatedAt
		}
		if bj.DeletedAt != nil {
			deletedJournals[bj.ID] = true
			continue
		}
		converted := backendJournalToModel(bj)
		if idx, exists := journalIdx[bj.ID]; exists {
			if converted.UpdatedAt.Time.After(payload.Journals[idx].UpdatedAt.Time) || payload.Journals[idx].UpdatedAt.Time.IsZero() {
				converted.UserID = payload.Journals[idx].UserID
				payload.Journals[idx] = converted
				res.JournalsPulled++
				changed = true
			}
		} else {
			payload.Journals = append(payload.Journals, converted)
			journalIdx[bj.ID] = len(payload.Journals) - 1
			res.JournalsPulled++
			changed = true
		}
	}
	if len(deletedJournals) > 0 {
		kept := payload.Journals[:0]
		for _, j := range payload.Journals {
			if deletedJournals[j.ID] {
				res.JournalsDeleted++
				changed = true
				continue
			}
			kept = append(kept, j)
		}
		payload.Journals = kept
	}

	if changed {
		if _, _, err := ds.Save(payload, now); err != nil {
			return res, err
		}
	}
	if maxNoteUpdated != st.Native.NotesUpdatedSince || maxJournalUpdated != st.Native.JournalsUpdatedSince {
		st.Native.NotesUpdatedSince = maxNoteUpdated
		st.Native.JournalsUpdatedSince = maxJournalUpdated
		if err := ds.SaveSyncState(st); err != nil {
			return res, err
		}
	}
	return res, nil
}

func syncNotesAndJournalsPush(ctx context.Context, c *client.Client, payload *model.BackupPayload) (nativeNotesJournalsSyncResult, error) {
	var res nativeNotesJournalsSyncResult
	for _, n := range payload.Notes {
		body := noteToBackendPayload(n)
		if _, err := c.UpdateBackendNote(ctx, n.ID, body); err != nil {
			if isAPIStatus(err, 404) {
				if _, createErr := c.CreateBackendNote(ctx, body); createErr != nil {
					return res, createErr
				}
			} else {
				return res, err
			}
		}
		res.NotesPushed++
	}
	for _, j := range payload.Journals {
		body := journalToBackendPayload(j)
		if _, err := c.UpdateBackendJournal(ctx, j.ID, body); err != nil {
			if isAPIStatus(err, 404) {
				if _, createErr := c.CreateBackendJournal(ctx, body); createErr != nil {
					return res, createErr
				}
			} else {
				return res, err
			}
		}
		res.JournalsPushed++
	}
	return res, nil
}

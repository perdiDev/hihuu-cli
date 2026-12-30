package store

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/perdidev/hihuu-cli/internal/model"
)

// EntityDiff summarizes added, removed, and modified IDs for one collection.
type EntityDiff struct {
	Added    []string `json:"added"`
	Removed  []string `json:"removed"`
	Modified []string `json:"modified"`
}

func (e EntityDiff) Total() int {
	return len(e.Added) + len(e.Removed) + len(e.Modified)
}

// BackupDiff holds the structured diff between two BackupPayloads (Base -> Target).
type BackupDiff struct {
	Notes            EntityDiff `json:"notes"`
	FocusSessions    EntityDiff `json:"focusSessions"`
	Habits           EntityDiff `json:"habits"`
	HabitLogs        EntityDiff `json:"habitLogs"`
	JournalTemplates EntityDiff `json:"journalTemplates"`
	Journals         EntityDiff `json:"journals"`
}

// TotalChanges returns the total number of added, removed, or modified records.
func (d BackupDiff) TotalChanges() int {
	return d.Notes.Total() +
		d.FocusSessions.Total() +
		d.Habits.Total() +
		d.HabitLogs.Total() +
		d.JournalTemplates.Total() +
		d.Journals.Total()
}

// DiffBackups computes a deterministic record-level diff from base to target.
func DiffBackups(base, target *model.BackupPayload) BackupDiff {
	return BackupDiff{
		Notes:            diffSlice(base.Notes, target.Notes, func(v model.Note) string { return v.ID }),
		FocusSessions:    diffSlice(base.FocusSessions, target.FocusSessions, func(v model.FocusSession) string { return v.ID }),
		Habits:           diffSlice(base.Habits, target.Habits, func(v model.Habit) string { return v.ID }),
		HabitLogs:        diffSlice(base.HabitLogs, target.HabitLogs, func(v model.HabitLog) string { return v.ID }),
		JournalTemplates: diffSlice(base.JournalTemplates, target.JournalTemplates, func(v model.JournalTemplate) string { return v.ID }),
		Journals:         diffSlice(base.Journals, target.Journals, func(v model.JournalEntry) string { return v.ID }),
	}
}

func diffSlice[T any](base, target []T, getID func(T) string) EntityDiff {
	baseMap := make(map[string][]byte, len(base))
	for _, item := range base {
		raw, _ := json.Marshal(item)
		baseMap[getID(item)] = raw
	}
	targetMap := make(map[string][]byte, len(target))
	for _, item := range target {
		raw, _ := json.Marshal(item)
		targetMap[getID(item)] = raw
	}

	diff := EntityDiff{
		Added:    []string{},
		Removed:  []string{},
		Modified: []string{},
	}

	for id, tRaw := range targetMap {
		bRaw, ok := baseMap[id]
		if !ok {
			diff.Added = append(diff.Added, id)
		} else if !bytes.Equal(bRaw, tRaw) {
			diff.Modified = append(diff.Modified, id)
		}
	}
	for id := range baseMap {
		if _, ok := targetMap[id]; !ok {
			diff.Removed = append(diff.Removed, id)
		}
	}

	slices.Sort(diff.Added)
	slices.Sort(diff.Removed)
	slices.Sort(diff.Modified)
	return diff
}

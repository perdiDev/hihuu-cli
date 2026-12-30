package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func TestLocalStoreSaveLoadAndDirty(t *testing.T) {
	ls := &store.LocalStore{Dir: filepath.Join(t.TempDir(), "data")}

	if ls.Exists() {
		t.Fatalf("expected store not to exist initially")
	}

	// Load on missing file returns empty valid payload.
	p, err := ls.Load()
	if err != nil {
		t.Fatalf("load empty store: %v", err)
	}
	if p.App != model.BackupAppID || p.Version != model.BackupFormatVersion {
		t.Fatalf("unexpected empty payload header: %+v", p)
	}

	// Add a note and save.
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	p.Notes = append(p.Notes, model.Note{
		ID:        "note-1",
		Title:     "Hello",
		Color:     model.NoteColorNone,
		CreatedAt: model.FlexTime{Time: now},
		UpdatedAt: model.FlexTime{Time: now},
	})
	_, hash, err := ls.Save(p, now)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if !ls.Exists() {
		t.Fatalf("expected store to exist after save")
	}

	// Verify 0600 permissions.
	info, err := os.Stat(ls.StorePath())
	if err != nil {
		t.Fatalf("stat store: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", perm)
	}

	// Dirty before sync state recorded.
	dirty, curHash, _, err := ls.IsDirty()
	if err != nil {
		t.Fatalf("isDirty: %v", err)
	}
	if !dirty || curHash != hash {
		t.Fatalf("expected dirty=true and matching hash, got dirty=%v hash=%s", dirty, curHash)
	}

	// Mark synced -> clean.
	if err := ls.SaveSyncState(store.SyncState{LastSyncedSHA256: hash, LastSyncedAt: now.Unix()}); err != nil {
		t.Fatalf("save sync state: %v", err)
	}
	dirty, _, _, err = ls.IsDirty()
	if err != nil {
		t.Fatalf("isDirty after sync: %v", err)
	}
	if dirty {
		t.Fatalf("expected clean store after sync state matches hash")
	}
}

func TestResolveIDPrefixAndNewID(t *testing.T) {
	id1, err := store.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	if len(id1) != 36 || strings.Count(id1, "-") != 4 {
		t.Fatalf("unexpected UUID format: %s", id1)
	}

	ids := []string{"abc12345-0000-4000-8000-000000000001", "abc99999-0000-4000-8000-000000000002"}

	got, err := store.ResolveIDPrefix(ids, "abc123")
	if err != nil || got != ids[0] {
		t.Fatalf("expected unique match %s, got %s (err=%v)", ids[0], got, err)
	}

	if _, err := store.ResolveIDPrefix(ids, "abc"); err == nil {
		t.Fatalf("expected ambiguous prefix error")
	}

	if _, err := store.ResolveIDPrefix(ids, "zzz"); err == nil {
		t.Fatalf("expected not found error")
	}
}

func TestComputeHabitStreak(t *testing.T) {
	today := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) // Tuesday
	habit := model.Habit{
		ID:          "h1",
		Title:       "Read",
		Frequency:   model.HabitFrequencyDaily,
		TargetCount: 1,
		StepSize:    1,
	}
	logs := []model.HabitLog{
		{ID: "l1", HabitID: "h1", DateKey: "2026-12-20", CompletedCount: 1, IsCompleted: true},
		{ID: "l2", HabitID: "h1", DateKey: "2026-12-21", CompletedCount: 1, IsCompleted: true},
		{ID: "l3", HabitID: "h1", DateKey: "2026-12-22", CompletedCount: 1, IsCompleted: true},
		{ID: "l4", HabitID: "h1", DateKey: "2026-12-23", CompletedCount: 1, IsCompleted: true},
		// gap on 24, 25, 26
		{ID: "l5", HabitID: "h1", DateKey: "2026-12-27", CompletedCount: 1, IsCompleted: true},
		{ID: "l6", HabitID: "h1", DateKey: "2026-12-28", CompletedCount: 1, IsCompleted: true},
	}

	// Today not yet completed -> current streak still counts 27 & 28 = 2, longest = 4.
	st := store.ComputeHabitStreak(habit, logs, today)
	if st.Current != 2 || st.Longest != 4 {
		t.Fatalf("expected current=2 longest=4, got %+v", st)
	}

	// Complete today -> current = 3.
	logs = append(logs, model.HabitLog{ID: "l7", HabitID: "h1", DateKey: "2026-12-29", CompletedCount: 1, IsCompleted: true})
	st = store.ComputeHabitStreak(habit, logs, today)
	if st.Current != 3 || st.Longest != 4 {
		t.Fatalf("expected current=3 longest=4, got %+v", st)
	}
}

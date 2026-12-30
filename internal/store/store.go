// Package store manages the local Hihuu working copy (store.json) and sync
// metadata (sync_state.json) for offline-first CLI productivity workflows.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/perdidev/hihuu-cli/internal/model"
)

const (
	appDirName    = "hihuu"
	storeFile     = "store.json"
	syncStateFile = "sync_state.json"
)

// NativeCursors tracks per-domain incremental `updatedSince` unix-second
// cursors for `hihuu sync pull --native` and TUI realtime refreshes.
type NativeCursors struct {
	NotesUpdatedSince            int64 `json:"notesUpdatedSince,omitempty"`
	JournalsUpdatedSince         int64 `json:"journalsUpdatedSince,omitempty"`
	JournalTemplatesUpdatedSince int64 `json:"journalTemplatesUpdatedSince,omitempty"`
	HabitsUpdatedSince           int64 `json:"habitsUpdatedSince,omitempty"`
	HabitLogsUpdatedSince        int64 `json:"habitLogsUpdatedSince,omitempty"`
	FocusSessionsUpdatedSince    int64 `json:"focusSessionsUpdatedSince,omitempty"`
}

// SyncState tracks the last cloud backup snapshot synchronized with the local
// working copy, enabling conflict detection on pull and push, plus per-domain
// incremental cursors for native backend sync.
type SyncState struct {
	LastSyncedSHA256 string        `json:"lastSyncedSha256,omitempty"`
	LastSyncedAt     int64         `json:"lastSyncedAt,omitempty"`
	RemoteUpdatedAt  int64         `json:"remoteUpdatedAt,omitempty"`
	Native           NativeCursors `json:"native,omitempty"`
}

// LocalStore persists the working copy BackupPayload and SyncState under Dir.
type LocalStore struct {
	Dir string
}

// DefaultLocalStore resolves the XDG-compliant local data directory:
//  1. HIHUU_DATA_DIR if set
//  2. $XDG_DATA_HOME/hihuu if set
//  3. ~/.local/share/hihuu if $HOME is available
//  4. os.UserConfigDir()/hihuu/data as fallback
func DefaultLocalStore() (*LocalStore, error) {
	if override := strings.TrimSpace(os.Getenv("HIHUU_DATA_DIR")); override != "" {
		return &LocalStore{Dir: override}, nil
	}
	if xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdgData != "" {
		return &LocalStore{Dir: filepath.Join(xdgData, appDirName)}, nil
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return &LocalStore{Dir: filepath.Join(home, ".local", "share", appDirName)}, nil
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve local data dir: %w", err)
	}
	return &LocalStore{Dir: filepath.Join(cfgDir, appDirName, "data")}, nil
}

// StorePath returns the full path to store.json.
func (s *LocalStore) StorePath() string {
	return filepath.Join(s.Dir, storeFile)
}

// SyncStatePath returns the full path to sync_state.json.
func (s *LocalStore) SyncStatePath() string {
	return filepath.Join(s.Dir, syncStateFile)
}

// Exists reports whether store.json currently exists on disk.
func (s *LocalStore) Exists() bool {
	_, err := os.Stat(s.StorePath())
	return err == nil
}

// EmptyPayload returns a valid, initialized v3 BackupPayload with non-nil slices.
func EmptyPayload(now time.Time) *model.BackupPayload {
	return &model.BackupPayload{
		App:              model.BackupAppID,
		Version:          model.BackupFormatVersion,
		ExportedAt:       model.FlexTime{Time: now.UTC()},
		Notes:            []model.Note{},
		FocusSessions:    []model.FocusSession{},
		Habits:           []model.Habit{},
		HabitLogs:        []model.HabitLog{},
		JournalTemplates: []model.JournalTemplate{},
		Journals:         []model.JournalEntry{},
	}
}

// Load reads and validates store.json. If store.json does not exist yet, it
// returns a fresh empty v3 BackupPayload so offline-first commands work seamlessly.
func (s *LocalStore) Load() (*model.BackupPayload, error) {
	raw, err := os.ReadFile(s.StorePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return EmptyPayload(time.Now().UTC()), nil
		}
		return nil, fmt.Errorf("read local store: %w", err)
	}
	p, err := model.ParseBackup(raw)
	if err != nil {
		return nil, fmt.Errorf("parse local store %s: %w", s.StorePath(), err)
	}
	normalizePayload(p)
	return p, nil
}

// LoadRaw reads the raw bytes and SHA-256 hash of store.json.
// Returns os.ErrNotExist if store.json has not been created yet.
func (s *LocalStore) LoadRaw() ([]byte, string, error) {
	raw, err := os.ReadFile(s.StorePath())
	if err != nil {
		return nil, "", err
	}
	return raw, model.SHA256Hex(raw), nil
}

// Save validates, serializes (compact JSON matching upload format), and
// atomically writes the payload to store.json with 0600 permissions.
// Returns the written bytes and their SHA-256 hex digest.
func (s *LocalStore) Save(p *model.BackupPayload, now time.Time) ([]byte, string, error) {
	p.App = model.BackupAppID
	if p.Version == 0 {
		p.Version = model.BackupFormatVersion
	}
	p.ExportedAt = model.FlexTime{Time: now.UTC()}
	normalizePayload(p)

	raw, err := p.Marshal(false)
	if err != nil {
		return nil, "", err
	}
	if err := s.SaveRaw(raw); err != nil {
		return nil, "", err
	}
	return raw, model.SHA256Hex(raw), nil
}

// SaveRaw validates raw backup JSON bytes and atomically writes them to store.json.
// Preserves exact bytes so SHA-256 matches the cloud backup digest verbatim.
func (s *LocalStore) SaveRaw(raw []byte) error {
	if _, err := model.ParseBackup(raw); err != nil {
		return fmt.Errorf("validate backup before saving: %w", err)
	}
	return s.writeAtomic(s.StorePath(), raw, 0o600)
}

// LoadSyncState reads sync_state.json, returning a zero SyncState if absent.
func (s *LocalStore) LoadSyncState() (SyncState, error) {
	raw, err := os.ReadFile(s.SyncStatePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return SyncState{}, nil
		}
		return SyncState{}, fmt.Errorf("read sync state: %w", err)
	}
	var st SyncState
	if err := json.Unmarshal(raw, &st); err != nil {
		return SyncState{}, fmt.Errorf("parse sync state: %w", err)
	}
	return st, nil
}

// SaveSyncState atomically persists sync_state.json with 0600 permissions.
func (s *LocalStore) SaveSyncState(st SyncState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode sync state: %w", err)
	}
	data = append(data, '\n')
	return s.writeAtomic(s.SyncStatePath(), data, 0o600)
}

// IsDirty reports whether the local store exists and differs from LastSyncedSHA256.
func (s *LocalStore) IsDirty() (bool, string, SyncState, error) {
	st, err := s.LoadSyncState()
	if err != nil {
		return false, "", SyncState{}, err
	}
	_, hash, err := s.LoadRaw()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, "", st, nil
		}
		return false, "", st, err
	}
	dirty := st.LastSyncedSHA256 == "" || !strings.EqualFold(hash, st.LastSyncedSHA256)
	return dirty, hash, st, nil
}

func normalizePayload(p *model.BackupPayload) {
	if p.Notes == nil {
		p.Notes = []model.Note{}
	}
	if p.FocusSessions == nil {
		p.FocusSessions = []model.FocusSession{}
	}
	if p.Habits == nil {
		p.Habits = []model.Habit{}
	}
	if p.HabitLogs == nil {
		p.HabitLogs = []model.HabitLog{}
	}
	if p.JournalTemplates == nil {
		p.JournalTemplates = []model.JournalTemplate{}
	}
	if p.Journals == nil {
		p.Journals = []model.JournalEntry{}
	}
}

func (s *LocalStore) writeAtomic(target string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return fmt.Errorf("create data dir %s: %w", s.Dir, err)
	}
	tmp, err := os.CreateTemp(s.Dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}
	cleanup = false
	return nil
}

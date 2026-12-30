package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

const (
	// BackupAppID identifies payloads belonging to hihuu.
	BackupAppID = "hihuu"
	// BackupFormatVersion matches BackupService.formatVersion in hihuu-app.
	BackupFormatVersion = 3
	// BackupMinSupportedVersion matches BackupService.minSupportedVersion in hihuu-app.
	BackupMinSupportedVersion = 1
	// MaxBackupPayloadBytes matches MAX_BACKUP_PAYLOAD_BYTES in hihuu-backend.
	MaxBackupPayloadBytes = 1_400_000
)

// BackupPayload is the plaintext JSON envelope exchanged between hihuu-app,
// hihuu-backend, and hihuu-cli.
type BackupPayload struct {
	App              string            `json:"app"`
	Version          int               `json:"version"`
	ExportedAt       FlexTime          `json:"exportedAt,omitempty"`
	Notes            []Note            `json:"notes"`
	FocusSessions    []FocusSession    `json:"focusSessions"`
	Habits           []Habit           `json:"habits,omitempty"`
	HabitLogs        []HabitLog        `json:"habitLogs,omitempty"`
	JournalTemplates []JournalTemplate `json:"journalTemplates,omitempty"`
	Journals         []JournalEntry    `json:"journals,omitempty"`
}

// ParseBackup parses and validates a raw plaintext backup JSON payload.
func ParseBackup(raw []byte) (*BackupPayload, error) {
	if len(raw) > MaxBackupPayloadBytes {
		return nil, fmt.Errorf("backup payload exceeds max size (%d > %d bytes)", len(raw), MaxBackupPayloadBytes)
	}
	var p BackupPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("parse backup JSON: %w", err)
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// Marshal serializes the payload as JSON and enforces MaxBackupPayloadBytes.
func (p *BackupPayload) Marshal(indent bool) ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	var (
		data []byte
		err  error
	)
	if indent {
		data, err = json.MarshalIndent(p, "", "  ")
	} else {
		data, err = json.Marshal(p)
	}
	if err != nil {
		return nil, err
	}
	if len(data) > MaxBackupPayloadBytes {
		return nil, fmt.Errorf("backup payload exceeds max size (%d > %d bytes)", len(data), MaxBackupPayloadBytes)
	}
	return data, nil
}

// Validate checks the envelope header and validates every contained record.
func (p *BackupPayload) Validate() error {
	if p.App != BackupAppID {
		return fmt.Errorf("invalid backup app %q (expected %q)", p.App, BackupAppID)
	}
	if p.Version < BackupMinSupportedVersion || p.Version > BackupFormatVersion {
		return fmt.Errorf("unsupported backup version %d (supported: %d..%d)",
			p.Version, BackupMinSupportedVersion, BackupFormatVersion)
	}
	for i := range p.Notes {
		if err := p.Notes[i].Validate(); err != nil {
			return fmt.Errorf("notes[%d]: %w", i, err)
		}
	}
	for i := range p.FocusSessions {
		if err := p.FocusSessions[i].Validate(); err != nil {
			return fmt.Errorf("focusSessions[%d]: %w", i, err)
		}
	}
	for i := range p.Habits {
		if err := p.Habits[i].Validate(); err != nil {
			return fmt.Errorf("habits[%d]: %w", i, err)
		}
	}
	for i := range p.HabitLogs {
		if err := p.HabitLogs[i].Validate(); err != nil {
			return fmt.Errorf("habitLogs[%d]: %w", i, err)
		}
	}
	for i := range p.JournalTemplates {
		if err := p.JournalTemplates[i].Validate(); err != nil {
			return fmt.Errorf("journalTemplates[%d]: %w", i, err)
		}
	}
	for i := range p.Journals {
		if err := p.Journals[i].Validate(); err != nil {
			return fmt.Errorf("journals[%d]: %w", i, err)
		}
	}
	return nil
}

// SHA256Hex returns the lowercase hex SHA-256 digest of raw payload bytes.
func SHA256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// BackupMeta mirrors BackupMetadata returned by hihuu-backend.
type BackupMeta struct {
	Version            int    `json:"version"`
	NotesCount         int    `json:"notesCount"`
	FocusSessionsCount int    `json:"focusSessionsCount"`
	HabitsCount        int    `json:"habitsCount"`
	JournalsCount      int    `json:"journalsCount"`
	SizeBytes          int    `json:"sizeBytes"`
	SHA256             string `json:"sha256"`
	UpdatedAt          int64  `json:"updatedAt"`
}

// BackupSnapshotMeta mirrors BackupSnapshotMetadata from GET /v1/backups/history.
type BackupSnapshotMeta struct {
	ID string `json:"id"`
	BackupMeta
}

// BackupResponse mirrors GET /v1/backups and GET /v1/backups/history/:snapshotId.
type BackupResponse struct {
	ID string `json:"id,omitempty"`
	BackupMeta
	Payload string `json:"payload"`
}

// UploadBackupRequest mirrors PUT /v1/backups body.
type UploadBackupRequest struct {
	Version            int    `json:"version"`
	NotesCount         int    `json:"notesCount,omitempty"`
	FocusSessionsCount int    `json:"focusSessionsCount,omitempty"`
	HabitsCount        int    `json:"habitsCount,omitempty"`
	JournalsCount      int    `json:"journalsCount,omitempty"`
	Payload            string `json:"payload"`
}

// BackupMetaResponse mirrors GET /v1/backups/meta response.
type BackupMetaResponse struct {
	Exists bool        `json:"exists"`
	Backup *BackupMeta `json:"backup"`
}

// BackupHistoryResponse mirrors GET /v1/backups/history response.
type BackupHistoryResponse struct {
	Snapshots []BackupSnapshotMeta `json:"snapshots"`
}

// UploadBackupResponse mirrors PUT /v1/backups response.
type UploadBackupResponse struct {
	OK     bool       `json:"ok"`
	Backup BackupMeta `json:"backup"`
}

// DeleteBackupResponse mirrors DELETE /v1/backups response.
type DeleteBackupResponse struct {
	OK      bool `json:"ok"`
	Deleted bool `json:"deleted"`
}

// NewUploadBackupRequest builds a validated upload request from a BackupPayload.
func NewUploadBackupRequest(p *BackupPayload) (*UploadBackupRequest, error) {
	raw, err := p.Marshal(false)
	if err != nil {
		return nil, err
	}
	return &UploadBackupRequest{
		Version:            p.Version,
		NotesCount:         len(p.Notes),
		FocusSessionsCount: len(p.FocusSessions),
		HabitsCount:        len(p.Habits),
		JournalsCount:      len(p.Journals),
		Payload:            string(raw),
	}, nil
}

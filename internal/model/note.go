package model

import (
	"fmt"
	"strings"
)

// NoteColor represents the curated background tints for note cards.
type NoteColor string

const (
	NoteColorNone     NoteColor = "none"
	NoteColorSand     NoteColor = "sand"
	NoteColorSage     NoteColor = "sage"
	NoteColorSky      NoteColor = "sky"
	NoteColorLavender NoteColor = "lavender"
	NoteColorPeach    NoteColor = "peach"
	NoteColorRose     NoteColor = "rose"
)

func (c NoteColor) IsValid() bool {
	switch c {
	case NoteColorNone, NoteColorSand, NoteColorSage, NoteColorSky,
		NoteColorLavender, NoteColorPeach, NoteColorRose:
		return true
	default:
		return false
	}
}

// NoteChecklistItem is a single checkable item attached to a Note.
type NoteChecklistItem struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	IsDone bool   `json:"isDone"`
}

// Note mirrors hihuu-app's NoteModel SQLite/backup representation.
type Note struct {
	ID         string                          `json:"id"`
	UserID     string                          `json:"user_id"`
	Title      string                          `json:"title"`
	Content    string                          `json:"content"`
	Checklist  JSONString[[]NoteChecklistItem] `json:"checklist_json"`
	Tags       JSONString[[]string]            `json:"tags_json"`
	Color      NoteColor                       `json:"color"`
	IsPinned   IntBool                         `json:"is_pinned"`
	IsArchived IntBool                         `json:"is_archived"`
	IsTrashed  IntBool                         `json:"is_trashed"`
	IsLocked   IntBool                         `json:"is_locked"`
	CreatedAt  FlexTime                        `json:"created_at"`
	UpdatedAt  FlexTime                        `json:"updated_at"`
}

// Validate checks required fields and enum values.
func (n *Note) Validate() error {
	if strings.TrimSpace(n.ID) == "" {
		return fmt.Errorf("note id is required")
	}
	if n.Color != "" && !n.Color.IsValid() {
		return fmt.Errorf("note %q has invalid color %q", n.ID, n.Color)
	}
	return nil
}

// DisplayTitle mirrors NoteModel.displayTitle in hihuu-app.
func (n *Note) DisplayTitle() string {
	if t := strings.TrimSpace(n.Title); t != "" {
		return t
	}
	for _, line := range strings.Split(n.Content, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	if len(n.Checklist.Value) > 0 {
		return "Checklist"
	}
	return "Untitled note"
}

package model

import (
	"fmt"
	"strings"
)

type JournalMood string

const (
	JournalMoodNone     JournalMood = "none"
	JournalMoodGreat    JournalMood = "great"
	JournalMoodGood     JournalMood = "good"
	JournalMoodNeutral  JournalMood = "neutral"
	JournalMoodLow      JournalMood = "low"
	JournalMoodStressed JournalMood = "stressed"
)

func (m JournalMood) IsValid() bool {
	switch m {
	case JournalMoodNone, JournalMoodGreat, JournalMoodGood,
		JournalMoodNeutral, JournalMoodLow, JournalMoodStressed:
		return true
	default:
		return false
	}
}

type JournalPromptSection struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Hint  string `json:"hint"`
}

type JournalSectionAnswer struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Hint   string `json:"hint"`
	Answer string `json:"answer"`
}

// JournalTemplate mirrors hihuu-app's JournalTemplateModel SQLite/backup representation.
type JournalTemplate struct {
	ID          string                             `json:"id"`
	UserID      string                             `json:"user_id"`
	Name        string                             `json:"name"`
	Description string                             `json:"description"`
	IconKey     string                             `json:"icon_key"`
	ColorHex    string                             `json:"color_hex"`
	Sections    JSONString[[]JournalPromptSection] `json:"sections_json"`
	DefaultTags JSONString[[]string]               `json:"default_tags_json"`
	IsDefault   IntBool                            `json:"is_default"`
	SortOrder   int                                `json:"sort_order"`
	CreatedAt   FlexTime                           `json:"created_at"`
	UpdatedAt   FlexTime                           `json:"updated_at"`
}

func (t *JournalTemplate) Validate() error {
	if strings.TrimSpace(t.ID) == "" {
		return fmt.Errorf("journal template id is required")
	}
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("journal template %q name is required", t.ID)
	}
	return nil
}

// JournalEntry mirrors hihuu-app's JournalEntryModel SQLite/backup representation.
type JournalEntry struct {
	ID           string                             `json:"id"`
	UserID       string                             `json:"user_id"`
	DateKey      string                             `json:"date_key"`
	TemplateID   *string                            `json:"template_id"`
	TemplateName string                             `json:"template_name"`
	Title        string                             `json:"title"`
	Content      string                             `json:"content"`
	Sections     JSONString[[]JournalSectionAnswer] `json:"sections_json"`
	Mood         JournalMood                        `json:"mood"`
	Tags         JSONString[[]string]               `json:"tags_json"`
	Color        NoteColor                          `json:"color"`
	IsPinned     IntBool                            `json:"is_pinned"`
	IsLocked     IntBool                            `json:"is_locked"`
	IsTrashed    IntBool                            `json:"is_trashed"`
	CreatedAt    FlexTime                           `json:"created_at"`
	UpdatedAt    FlexTime                           `json:"updated_at"`
}

func (j *JournalEntry) Validate() error {
	if strings.TrimSpace(j.ID) == "" {
		return fmt.Errorf("journal entry id is required")
	}
	if !ValidDateKey(j.DateKey) {
		return fmt.Errorf("journal entry %q has invalid date_key %q (expected YYYY-MM-DD)", j.ID, j.DateKey)
	}
	if j.Mood != "" && !j.Mood.IsValid() {
		return fmt.Errorf("journal entry %q has invalid mood %q", j.ID, j.Mood)
	}
	if j.Color != "" && !j.Color.IsValid() {
		return fmt.Errorf("journal entry %q has invalid color %q", j.ID, j.Color)
	}
	return nil
}

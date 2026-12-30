package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// BackendNoteChecklistItem represents a single checklist item inside a note.
type BackendNoteChecklistItem struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	IsDone bool   `json:"isDone"`
}

// BackendNote represents a native Hihuu note returned by `/v1/notes`.
type BackendNote struct {
	ID         string                     `json:"id"`
	Title      string                     `json:"title"`
	Content    string                     `json:"content"`
	Checklist  []BackendNoteChecklistItem `json:"checklist"`
	Tags       []string                   `json:"tags"`
	Color      string                     `json:"color"`
	IsPinned   bool                       `json:"isPinned"`
	IsArchived bool                       `json:"isArchived"`
	IsTrashed  bool                       `json:"isTrashed"`
	TrashedAt  *string                    `json:"trashedAt,omitempty"`
	IsLocked   bool                       `json:"isLocked"`
	Version    int                        `json:"version"`
	CreatedAt  int64                      `json:"createdAt"`
	UpdatedAt  int64                      `json:"updatedAt"`
	DeletedAt  *int64                     `json:"deletedAt,omitempty"`
}

// BackendNotesResponse is the response envelope for GET /v1/notes.
type BackendNotesResponse struct {
	Notes      []BackendNote `json:"notes"`
	ServerTime int64         `json:"serverTime"`
}

// BackendJournalSection represents a prompt/answer section in a journal entry.
type BackendJournalSection struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Hint   string `json:"hint"`
	Answer string `json:"answer"`
}

// BackendJournalEntry represents a native Hihuu journal entry returned by `/v1/journals`.
type BackendJournalEntry struct {
	ID           string                  `json:"id"`
	DateKey      string                  `json:"dateKey"`
	TemplateID   *string                 `json:"templateId,omitempty"`
	TemplateName string                  `json:"templateName"`
	Title        string                  `json:"title"`
	Content      string                  `json:"content"`
	Sections     []BackendJournalSection `json:"sections"`
	Mood         string                  `json:"mood"`
	Tags         []string                `json:"tags"`
	Color        string                  `json:"color"`
	IsPinned     bool                    `json:"isPinned"`
	IsLocked     bool                    `json:"isLocked"`
	IsTrashed    bool                    `json:"isTrashed"`
	TrashedAt    *string                 `json:"trashedAt,omitempty"`
	Version      int                     `json:"version"`
	CreatedAt    int64                   `json:"createdAt"`
	UpdatedAt    int64                   `json:"updatedAt"`
	DeletedAt    *int64                  `json:"deletedAt,omitempty"`
}

// BackendJournalsResponse is the response envelope for GET /v1/journals.
type BackendJournalsResponse struct {
	Entries    []BackendJournalEntry `json:"entries"`
	ServerTime int64                 `json:"serverTime"`
}

// ListNotesOptions filters GET /v1/notes requests.
type ListNotesOptions struct {
	UpdatedSince   *int64
	IncludeDeleted bool
}

// ListJournalsOptions filters GET /v1/journals requests.
type ListJournalsOptions struct {
	UpdatedSince   *int64
	IncludeDeleted bool
	DateFrom       string
	DateTo         string
}

// ListBackendNotes calls GET /v1/notes.
func (c *Client) ListBackendNotes(ctx context.Context, opts ListNotesOptions) (*BackendNotesResponse, error) {
	q := url.Values{}
	if opts.UpdatedSince != nil {
		q.Set("updatedSince", strconv.FormatInt(*opts.UpdatedSince, 10))
	}
	if opts.IncludeDeleted {
		q.Set("includeDeleted", "true")
	}
	path := "/v1/notes"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out BackendNotesResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateBackendNote calls POST /v1/notes.
func (c *Client) CreateBackendNote(ctx context.Context, payload map[string]any) (*BackendNote, error) {
	var out struct {
		Note BackendNote `json:"note"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/notes", payload, &out, true); err != nil {
		return nil, err
	}
	return &out.Note, nil
}

// UpdateBackendNote calls PATCH /v1/notes/:noteId.
func (c *Client) UpdateBackendNote(ctx context.Context, noteID string, payload map[string]any) (*BackendNote, error) {
	path := fmt.Sprintf("/v1/notes/%s", url.PathEscape(noteID))
	var out struct {
		Note BackendNote `json:"note"`
	}
	if err := c.doJSON(ctx, http.MethodPatch, path, payload, &out, true); err != nil {
		return nil, err
	}
	return &out.Note, nil
}

// DeleteBackendNote calls DELETE /v1/notes/:noteId.
func (c *Client) DeleteBackendNote(ctx context.Context, noteID string, expectedVersion *int) error {
	path := fmt.Sprintf("/v1/notes/%s", url.PathEscape(noteID))
	if expectedVersion != nil {
		path += "?expectedVersion=" + strconv.Itoa(*expectedVersion)
	}
	var out map[string]any
	return c.doJSON(ctx, http.MethodDelete, path, nil, &out, true)
}

// ListBackendJournals calls GET /v1/journals.
func (c *Client) ListBackendJournals(ctx context.Context, opts ListJournalsOptions) (*BackendJournalsResponse, error) {
	q := url.Values{}
	if opts.UpdatedSince != nil {
		q.Set("updatedSince", strconv.FormatInt(*opts.UpdatedSince, 10))
	}
	if opts.IncludeDeleted {
		q.Set("includeDeleted", "true")
	}
	if strings.TrimSpace(opts.DateFrom) != "" {
		q.Set("dateFrom", strings.TrimSpace(opts.DateFrom))
	}
	if strings.TrimSpace(opts.DateTo) != "" {
		q.Set("dateTo", strings.TrimSpace(opts.DateTo))
	}
	path := "/v1/journals"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out BackendJournalsResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateBackendJournal calls POST /v1/journals.
func (c *Client) CreateBackendJournal(ctx context.Context, payload map[string]any) (*BackendJournalEntry, error) {
	var out struct {
		Entry BackendJournalEntry `json:"entry"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/journals", payload, &out, true); err != nil {
		return nil, err
	}
	return &out.Entry, nil
}

// UpdateBackendJournal calls PATCH /v1/journals/:entryId.
func (c *Client) UpdateBackendJournal(ctx context.Context, entryID string, payload map[string]any) (*BackendJournalEntry, error) {
	path := fmt.Sprintf("/v1/journals/%s", url.PathEscape(entryID))
	var out struct {
		Entry BackendJournalEntry `json:"entry"`
	}
	if err := c.doJSON(ctx, http.MethodPatch, path, payload, &out, true); err != nil {
		return nil, err
	}
	return &out.Entry, nil
}

// DeleteBackendJournal calls DELETE /v1/journals/:entryId.
func (c *Client) DeleteBackendJournal(ctx context.Context, entryID string, expectedVersion *int) error {
	path := fmt.Sprintf("/v1/journals/%s", url.PathEscape(entryID))
	if expectedVersion != nil {
		path += "?expectedVersion=" + strconv.Itoa(*expectedVersion)
	}
	var out map[string]any
	return c.doJSON(ctx, http.MethodDelete, path, nil, &out, true)
}

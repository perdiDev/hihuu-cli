package client

import (
	"context"
	"net/url"
	"strconv"
)

// BackendJournalPromptSection mirrors the backend's prompt section DTO.
type BackendJournalPromptSection struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Hint  string `json:"hint"`
}

// BackendJournalTemplate mirrors the decrypted response from `/v1/journal-templates`.
type BackendJournalTemplate struct {
	ID          string                        `json:"id"`
	Name        string                        `json:"name"`
	Description string                        `json:"description"`
	IconKey     string                        `json:"iconKey"`
	ColorHex    string                        `json:"colorHex"`
	Sections    []BackendJournalPromptSection `json:"sections"`
	DefaultTags []string                      `json:"defaultTags"`
	IsDefault   bool                          `json:"isDefault"`
	SortOrder   int                           `json:"sortOrder"`
	Version     int                           `json:"version"`
	CreatedAt   int64                         `json:"createdAt"`
	UpdatedAt   int64                         `json:"updatedAt"`
	DeletedAt   *int64                        `json:"deletedAt"`
}

// ListJournalTemplatesOptions configures GET /v1/journal-templates.
type ListJournalTemplatesOptions struct {
	UpdatedSince   int64
	IncludeDeleted bool
}

// ListJournalTemplatesResponse wraps GET /v1/journal-templates.
type ListJournalTemplatesResponse struct {
	Templates []BackendJournalTemplate `json:"templates"`
}

type journalTemplateResponse struct {
	Template BackendJournalTemplate `json:"template"`
}

// ListBackendJournalTemplates fetches decrypted custom journal templates from `/v1/journal-templates`.
func (c *Client) ListBackendJournalTemplates(ctx context.Context, opts ListJournalTemplatesOptions) (*ListJournalTemplatesResponse, error) {
	q := url.Values{}
	if opts.UpdatedSince > 0 {
		q.Set("updatedSince", strconv.FormatInt(opts.UpdatedSince, 10))
	}
	if opts.IncludeDeleted {
		q.Set("includeDeleted", "true")
	}
	path := "/v1/journal-templates"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out ListJournalTemplatesResponse
	if err := c.doJSON(ctx, "GET", path, nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateBackendJournalTemplate creates or upserts a custom journal template via POST /v1/journal-templates.
func (c *Client) CreateBackendJournalTemplate(ctx context.Context, body map[string]any) (*BackendJournalTemplate, error) {
	var out journalTemplateResponse
	if err := c.doJSON(ctx, "POST", "/v1/journal-templates", body, &out, true); err != nil {
		return nil, err
	}
	return &out.Template, nil
}

// UpdateBackendJournalTemplate updates a custom journal template via PATCH /v1/journal-templates/:id.
func (c *Client) UpdateBackendJournalTemplate(ctx context.Context, id string, body map[string]any) (*BackendJournalTemplate, error) {
	var out journalTemplateResponse
	path := "/v1/journal-templates/" + url.PathEscape(id)
	if err := c.doJSON(ctx, "PATCH", path, body, &out, true); err != nil {
		return nil, err
	}
	return &out.Template, nil
}

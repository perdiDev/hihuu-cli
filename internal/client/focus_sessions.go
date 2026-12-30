package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// BackendFocusSession represents a native Hihuu focus session returned by `/v1/focus-sessions`.
type BackendFocusSession struct {
	ID              string  `json:"id"`
	TaskID          *string `json:"taskId,omitempty"`
	TaskTitle       *string `json:"taskTitle,omitempty"`
	DurationMinutes int     `json:"durationMinutes"`
	Mode            string  `json:"mode"`
	CompletedAt     string  `json:"completedAt"`
	Version         int     `json:"version"`
	CreatedAt       int64   `json:"createdAt"`
	UpdatedAt       int64   `json:"updatedAt"`
	DeletedAt       *int64  `json:"deletedAt,omitempty"`
}

// BackendFocusSessionsResponse is the response envelope for GET /v1/focus-sessions.
type BackendFocusSessionsResponse struct {
	Sessions   []BackendFocusSession `json:"sessions"`
	ServerTime int64                 `json:"serverTime"`
}

type ListFocusSessionsOptions struct {
	UpdatedSince   int64
	CompletedSince string
	IncludeDeleted bool
}

func (c *Client) ListBackendFocusSessions(ctx context.Context, opts ListFocusSessionsOptions) (*BackendFocusSessionsResponse, error) {
	q := url.Values{}
	if opts.UpdatedSince > 0 {
		q.Set("updatedSince", strconv.FormatInt(opts.UpdatedSince, 10))
	}
	if opts.CompletedSince != "" {
		q.Set("completedSince", opts.CompletedSince)
	}
	if opts.IncludeDeleted {
		q.Set("includeDeleted", "true")
	}
	path := "/v1/focus-sessions"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var out BackendFocusSessionsResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpsertBackendFocusSession(ctx context.Context, body map[string]any) (*BackendFocusSession, error) {
	var out struct {
		Session BackendFocusSession `json:"session"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/focus-sessions", body, &out, true); err != nil {
		return nil, err
	}
	return &out.Session, nil
}

func (c *Client) DeleteBackendFocusSession(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("focus session id is required")
	}
	path := "/v1/focus-sessions/" + url.PathEscape(id)
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil, true)
}

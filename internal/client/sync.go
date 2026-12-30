package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// BackendTaskList represents a native Hihuu task list stored in hihuu-backend D1.
type BackendTaskList struct {
	UserID    string `json:"userId"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	SortOrder int    `json:"sortOrder"`
	IsDefault bool   `json:"isDefault"`
	Version   int    `json:"version"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
	DeletedAt *int64 `json:"deletedAt,omitempty"`
}

// BackendTask represents a native Hihuu task stored in hihuu-backend D1.
type BackendTask struct {
	UserID              string  `json:"userId"`
	TaskListID          string  `json:"taskListId"`
	ID                  string  `json:"id"`
	Title               string  `json:"title"`
	Notes               string  `json:"notes"`
	Priority            string  `json:"priority"`
	Status              string  `json:"status"`
	IsCompleted         bool    `json:"isCompleted"`
	DueDate             *string `json:"dueDate,omitempty"`
	DueTime             *string `json:"dueTime,omitempty"`
	RecurrenceJSON      *string `json:"recurrenceJson,omitempty"`
	IsStarred           bool    `json:"isStarred"`
	RemindBeforeMinutes int     `json:"remindBeforeMinutes"`
	ParentID            *string `json:"parentId,omitempty"`
	Position            *string `json:"position,omitempty"`
	CompletedAt         *string `json:"completedAt,omitempty"`
	Version             int     `json:"version"`
	CreatedAt           int64   `json:"createdAt"`
	UpdatedAt           int64   `json:"updatedAt"`
	DeletedAt           *int64  `json:"deletedAt,omitempty"`
}

// BackendCalendar represents a native Hihuu calendar stored in hihuu-backend D1.
type BackendCalendar struct {
	UserID             string  `json:"userId"`
	ID                 string  `json:"id"`
	Summary            string  `json:"summary"`
	IsPrimary          bool    `json:"isPrimary"`
	BackgroundColorHex *string `json:"backgroundColorHex,omitempty"`
	IsReadOnly         bool    `json:"isReadOnly"`
	Version            int     `json:"version"`
	CreatedAt          int64   `json:"createdAt"`
	UpdatedAt          int64   `json:"updatedAt"`
	DeletedAt          *int64  `json:"deletedAt,omitempty"`
}

// BackendCalendarEvent represents a native Hihuu calendar event stored in hihuu-backend D1.
type BackendCalendarEvent struct {
	UserID      string  `json:"userId"`
	CalendarID  string  `json:"calendarId"`
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Location    string  `json:"location"`
	StartAt     string  `json:"startAt"`
	EndAt       string  `json:"endAt"`
	IsAllDay    bool    `json:"isAllDay"`
	Status      string  `json:"status"`
	HTMLLink    *string `json:"htmlLink,omitempty"`
	Version     int     `json:"version"`
	CreatedAt   int64   `json:"createdAt"`
	UpdatedAt   int64   `json:"updatedAt"`
	DeletedAt   *int64  `json:"deletedAt,omitempty"`
}

// IntegrationStatus describes the per-user toggle & sync state of an optional
// external provider ("google_tasks" or "google_calendar").
type IntegrationStatus struct {
	UserID       string  `json:"userId"`
	Provider     string  `json:"provider"`
	Enabled      bool    `json:"enabled"`
	LastSyncedAt *int64  `json:"lastSyncedAt,omitempty"`
	LastError    *string `json:"lastError,omitempty"`
	UpdatedAt    int64   `json:"updatedAt"`
}

// IntegrationSyncResult reports the outcome of POST /v1/integrations/:provider/sync.
type IntegrationSyncResult struct {
	Provider string `json:"provider"`
	Synced   bool   `json:"synced"`
	Reason   string `json:"reason,omitempty"`
	Pulled   int    `json:"pulled"`
	Deleted  int    `json:"deleted"`
	SyncedAt int64  `json:"syncedAt"`
}

// RealtimeEvent represents an event pushed by hihuu-backend's WebSocket hub.
type RealtimeEvent struct {
	Type    string          `json:"type"`
	Version int             `json:"version"`
	TS      int64           `json:"ts"`
	Data    json.RawMessage `json:"data"`
}

// WebSocketURL returns the wss:// (or ws://) URL for `/v1/realtime`.
func (c *Client) WebSocketURL() (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", err
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/v1/realtime"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// CLIScopeUpgradeResponse represents POST /v1/auth/cli/scopes.
type CLIScopeUpgradeResponse struct {
	DeviceCode              string   `json:"deviceCode"`
	UserCode                string   `json:"userCode"`
	VerificationURL         string   `json:"verificationUrl"`
	VerificationURLComplete string   `json:"verificationUrlComplete"`
	Scopes                  []string `json:"scopes"`
	ExpiresIn               int      `json:"expiresIn"`
	Interval                int      `json:"interval"`
}

// StartCLIScopeUpgrade calls POST /v1/auth/cli/scopes to begin incremental
// OAuth consent for Google Tasks and/or Google Calendar directly from the CLI.
func (c *Client) StartCLIScopeUpgrade(ctx context.Context, provider string) (*CLIScopeUpgradeResponse, error) {
	var out CLIScopeUpgradeResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/auth/cli/scopes", map[string]string{
		"provider": strings.TrimSpace(strings.ToLower(provider)),
	}, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListIntegrations calls GET /v1/integrations.
func (c *Client) ListIntegrations(ctx context.Context) ([]IntegrationStatus, error) {
	var out struct {
		Integrations []IntegrationStatus `json:"integrations"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/integrations", nil, &out, true); err != nil {
		return nil, err
	}
	return out.Integrations, nil
}

// SetIntegrationEnabled calls PUT /v1/integrations/:provider.
func (c *Client) SetIntegrationEnabled(ctx context.Context, provider string, enabled bool) (*IntegrationStatus, error) {
	path := fmt.Sprintf("/v1/integrations/%s", url.PathEscape(provider))
	body := map[string]bool{"enabled": enabled}
	var out struct {
		Integration IntegrationStatus `json:"integration"`
	}
	if err := c.doJSON(ctx, http.MethodPut, path, body, &out, true); err != nil {
		return nil, err
	}
	return &out.Integration, nil
}

// SyncIntegration calls POST /v1/integrations/:provider/sync.
func (c *Client) SyncIntegration(ctx context.Context, provider string, full bool) (*IntegrationSyncResult, error) {
	path := fmt.Sprintf("/v1/integrations/%s/sync", url.PathEscape(provider))
	body := map[string]bool{"full": full}
	var out IntegrationSyncResult
	if err := c.doJSON(ctx, http.MethodPost, path, body, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListBackendTaskLists calls GET /v1/tasks/lists.
func (c *Client) ListBackendTaskLists(ctx context.Context) ([]BackendTaskList, error) {
	var out struct {
		Lists []BackendTaskList `json:"lists"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/tasks/lists", nil, &out, true); err != nil {
		return nil, err
	}
	return out.Lists, nil
}

// ListBackendTasks calls GET /v1/tasks.
func (c *Client) ListBackendTasks(ctx context.Context, listID string, includeCompleted bool) ([]BackendTask, error) {
	q := url.Values{}
	if strings.TrimSpace(listID) != "" {
		q.Set("listId", strings.TrimSpace(listID))
	}
	if !includeCompleted {
		q.Set("includeCompleted", "false")
	}
	path := "/v1/tasks"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out struct {
		Tasks []BackendTask `json:"tasks"`
	}
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out, true); err != nil {
		return nil, err
	}
	return out.Tasks, nil
}

// ListBackendCalendars calls GET /v1/calendar/calendars.
func (c *Client) ListBackendCalendars(ctx context.Context) ([]BackendCalendar, error) {
	var out struct {
		Calendars []BackendCalendar `json:"calendars"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/calendar/calendars", nil, &out, true); err != nil {
		return nil, err
	}
	return out.Calendars, nil
}

// ListBackendCalendarEvents calls GET /v1/calendar/events.
func (c *Client) ListBackendCalendarEvents(ctx context.Context, calendarID, timeMin, timeMax string) ([]BackendCalendarEvent, error) {
	q := url.Values{}
	if strings.TrimSpace(calendarID) != "" {
		q.Set("calendarId", strings.TrimSpace(calendarID))
	}
	if strings.TrimSpace(timeMin) != "" {
		q.Set("timeMin", strings.TrimSpace(timeMin))
	}
	if strings.TrimSpace(timeMax) != "" {
		q.Set("timeMax", strings.TrimSpace(timeMax))
	}
	path := "/v1/calendar/events"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var out struct {
		Events []BackendCalendarEvent `json:"events"`
	}
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out, true); err != nil {
		return nil, err
	}
	return out.Events, nil
}

// WorkspaceRestoreResult reports counts returned by POST /v1/backups/workspace/restore.
type WorkspaceRestoreResult struct {
	OK       bool `json:"ok"`
	Restored struct {
		TaskLists        int `json:"taskLists"`
		Tasks            int `json:"tasks"`
		Calendars        int `json:"calendars"`
		CalendarEvents   int `json:"calendarEvents"`
		Notes            int `json:"notes"`
		JournalEntries   int `json:"journalEntries"`
		JournalTemplates int `json:"journalTemplates"`
		Habits           int `json:"habits"`
		HabitLogs        int `json:"habitLogs"`
		FocusSessions    int `json:"focusSessions"`
	} `json:"restored"`
}

// ExportWorkspaceBackup calls GET /v1/backups/workspace and returns the raw
// JSON export of native Hihuu workspace entities stored in D1.
func (c *Client) ExportWorkspaceBackup(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, "/v1/backups/workspace", nil, &raw, true); err != nil {
		return nil, err
	}
	return raw, nil
}

// RestoreWorkspaceBackup calls POST /v1/backups/workspace/restore with raw JSON
// (either a direct workspace export object or a full backup containing a "workspace" field).
func (c *Client) RestoreWorkspaceBackup(ctx context.Context, payload json.RawMessage) (*WorkspaceRestoreResult, error) {
	var out WorkspaceRestoreResult
	if err := c.doJSON(ctx, http.MethodPost, "/v1/backups/workspace/restore", payload, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

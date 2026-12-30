// Package gtasks provides a minimal REST client for Google Tasks API v1.
package gtasks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/perdidev/hihuu-cli/internal/model"
)

const (
	// DefaultBaseURL is the production Google Tasks API v1 endpoint.
	DefaultBaseURL = "https://tasks.googleapis.com/tasks/v1"
	// TasksScope is the OAuth 2.0 scope required for Google Tasks read/write.
	TasksScope = "https://www.googleapis.com/auth/tasks"
)

// Client calls Google Tasks API v1 with a Bearer OAuth access token.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	userAgent  string
}

// Option customizes a Google Tasks Client.
type Option func(*Client)

// WithBaseURL overrides the Google Tasks API base URL (useful for tests).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if strings.TrimSpace(baseURL) != "" {
			c.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
		}
	}
}

// WithHTTPClient sets a custom http.Client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithUserAgent sets the User-Agent header.
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		if strings.TrimSpace(ua) != "" {
			c.userAgent = ua
		}
	}
}

// New constructs a Google Tasks API v1 client.
func New(accessToken string, opts ...Option) *Client {
	c := &Client{
		baseURL:    DefaultBaseURL,
		token:      strings.TrimSpace(accessToken),
		httpClient: &http.Client{Timeout: 20 * time.Second},
		userAgent:  "hihuu-cli",
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

type rawTask struct {
	ID        string `json:"id,omitempty"`
	Title     string `json:"title,omitempty"`
	Notes     string `json:"notes,omitempty"`
	Status    string `json:"status,omitempty"`
	Due       string `json:"due,omitempty"`
	Completed string `json:"completed,omitempty"`
	Parent    string `json:"parent,omitempty"`
	Position  string `json:"position,omitempty"`
	Updated   string `json:"updated,omitempty"`
}

func (r rawTask) toModel(taskListID string) model.TaskItem {
	parsed := model.ParseTaskNotes(r.Notes)
	isCompleted := r.Status == "completed"
	status := parsed.Status
	if isCompleted {
		status = model.TaskStatusDone
	} else if !parsed.HasStatus || status == model.TaskStatusDone {
		status = model.TaskStatusTodo
	}
	return model.TaskItem{
		ID:                  r.ID,
		TaskListID:          taskListID,
		Title:               r.Title,
		Notes:               parsed.CleanNotes,
		Priority:            parsed.Priority,
		Status:              status,
		IsCompleted:         isCompleted,
		Due:                 model.ExtractDateKey(r.Due),
		DueTime:             parsed.DueTime,
		RecurrenceRaw:       parsed.RecurrenceRaw,
		IsStarred:           parsed.IsStarred,
		RemindBeforeMinutes: parsed.RemindBeforeMinutes,
		Parent:              r.Parent,
		Position:            r.Position,
		Updated:             r.Updated,
		CompletedAt:         r.Completed,
	}
}

func fromModel(t model.TaskItem) (rawTask, error) {
	status := "needsAction"
	if t.IsCompleted || t.Status == model.TaskStatusDone {
		status = "completed"
	}
	due, err := model.FormatTaskDueRFC3339(t.Due)
	if err != nil {
		return rawTask{}, err
	}
	rt := rawTask{
		ID:     t.ID,
		Title:  strings.TrimSpace(t.Title),
		Notes:  model.ComposeTaskNotes(t),
		Status: status,
		Due:    due,
	}
	if status == "completed" {
		if t.CompletedAt != "" {
			rt.Completed = t.CompletedAt
		} else {
			rt.Completed = time.Now().UTC().Format(time.RFC3339)
		}
	}
	return rt, nil
}

// APIError represents a non-2xx response from Google Tasks API.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("google tasks API error (%d): %s", e.StatusCode, e.Message)
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("User-Agent", c.userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		var gErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &gErr) == nil && strings.TrimSpace(gErr.Error.Message) != "" {
			msg = gErr.Error.Message
		}
		return &APIError{StatusCode: resp.StatusCode, Message: msg}
	}

	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode google tasks response: %w", err)
		}
	}
	return nil
}

// ListTaskLists returns up to 50 Google Tasks lists for the signed-in account.
func (c *Client) ListTaskLists(ctx context.Context) ([]model.TaskList, error) {
	q := url.Values{"maxResults": {"50"}}
	var resp struct {
		Items []model.TaskList `json:"items"`
	}
	if err := c.do(ctx, http.MethodGet, "/users/@me/lists", q, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Items == nil {
		return []model.TaskList{}, nil
	}
	return resp.Items, nil
}

// CreateTaskList creates a new Google Tasks list.
func (c *Client) CreateTaskList(ctx context.Context, title string) (*model.TaskList, error) {
	var created model.TaskList
	if err := c.do(ctx, http.MethodPost, "/users/@me/lists", nil, map[string]string{
		"title": strings.TrimSpace(title),
	}, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

// DeleteTaskList deletes a Google Tasks list.
func (c *Client) DeleteTaskList(ctx context.Context, listID string) error {
	path := "/users/@me/lists/" + url.PathEscape(listID)
	return c.do(ctx, http.MethodDelete, path, nil, nil, nil)
}

// ListTasks returns tasks in listID grouped into roots with nested subtasks.
func (c *Client) ListTasks(ctx context.Context, listID string, showCompleted bool) ([]model.TaskItem, error) {
	q := url.Values{"maxResults": {"100"}}
	if showCompleted {
		q.Set("showCompleted", "true")
		q.Set("showHidden", "true")
	} else {
		q.Set("showCompleted", "false")
	}
	path := "/lists/" + url.PathEscape(listID) + "/tasks"
	var resp struct {
		Items []rawTask `json:"items"`
	}
	if err := c.do(ctx, http.MethodGet, path, q, nil, &resp); err != nil {
		return nil, err
	}
	flat := make([]model.TaskItem, 0, len(resp.Items))
	for _, item := range resp.Items {
		flat = append(flat, item.toModel(listID))
	}
	return model.BuildTaskHierarchy(flat), nil
}

// GetTask fetches a single task by ID.
func (c *Client) GetTask(ctx context.Context, listID, taskID string) (*model.TaskItem, error) {
	path := "/lists/" + url.PathEscape(listID) + "/tasks/" + url.PathEscape(taskID)
	var rt rawTask
	if err := c.do(ctx, http.MethodGet, path, nil, nil, &rt); err != nil {
		return nil, err
	}
	item := rt.toModel(listID)
	return &item, nil
}

// CreateTask creates a task (or subtask when parentID is non-empty).
func (c *Client) CreateTask(ctx context.Context, task model.TaskItem, parentID string) (*model.TaskItem, error) {
	rt, err := fromModel(task)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	if strings.TrimSpace(parentID) != "" {
		q.Set("parent", strings.TrimSpace(parentID))
	}
	path := "/lists/" + url.PathEscape(task.TaskListID) + "/tasks"
	var created rawTask
	if err := c.do(ctx, http.MethodPost, path, q, rt, &created); err != nil {
		return nil, err
	}
	item := created.toModel(task.TaskListID)
	return &item, nil
}

// UpdateTask replaces a task's fields via PUT.
func (c *Client) UpdateTask(ctx context.Context, task model.TaskItem) (*model.TaskItem, error) {
	rt, err := fromModel(task)
	if err != nil {
		return nil, err
	}
	path := "/lists/" + url.PathEscape(task.TaskListID) + "/tasks/" + url.PathEscape(task.ID)
	var updated rawTask
	if err := c.do(ctx, http.MethodPut, path, nil, rt, &updated); err != nil {
		return nil, err
	}
	item := updated.toModel(task.TaskListID)
	return &item, nil
}

// SetTaskCompleted toggles a task's completion status via PATCH.
func (c *Client) SetTaskCompleted(ctx context.Context, listID, taskID string, completed bool) (*model.TaskItem, error) {
	body := map[string]any{
		"id":     taskID,
		"status": "needsAction",
	}
	if completed {
		body["status"] = "completed"
		body["completed"] = time.Now().UTC().Format(time.RFC3339)
	} else {
		body["completed"] = nil
	}
	path := "/lists/" + url.PathEscape(listID) + "/tasks/" + url.PathEscape(taskID)
	var patched rawTask
	if err := c.do(ctx, http.MethodPatch, path, nil, body, &patched); err != nil {
		return nil, err
	}
	item := patched.toModel(listID)
	return &item, nil
}

// DeleteTask deletes a task from Google Tasks.
func (c *Client) DeleteTask(ctx context.Context, listID, taskID string) error {
	path := "/lists/" + url.PathEscape(listID) + "/tasks/" + url.PathEscape(taskID)
	return c.do(ctx, http.MethodDelete, path, nil, nil, nil)
}

package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// BackendHabit represents a native Hihuu habit returned by `/v1/habits`.
type BackendHabit struct {
	ID                   string  `json:"id"`
	Title                string  `json:"title"`
	Description          string  `json:"description"`
	Category             string  `json:"category"`
	Unit                 string  `json:"unit"`
	IconKey              string  `json:"iconKey"`
	ColorHex             string  `json:"colorHex"`
	HabitType            string  `json:"habitType"`
	Frequency            string  `json:"frequency"`
	TargetDays           []int   `json:"targetDays"`
	TargetCount          int     `json:"targetCount"`
	StepSize             int     `json:"stepSize"`
	FocusDurationMinutes int     `json:"focusDurationMinutes"`
	WeeklyTarget         int     `json:"weeklyTarget"`
	ReminderTime         *string `json:"reminderTime,omitempty"`
	TimeOfDay            string  `json:"timeOfDay"`
	IsArchived           bool    `json:"isArchived"`
	IsTrashed            bool    `json:"isTrashed"`
	TrashedAt            *string `json:"trashedAt,omitempty"`
	SortOrder            int     `json:"sortOrder"`
	Version              int     `json:"version"`
	CreatedAt            int64   `json:"createdAt"`
	UpdatedAt            int64   `json:"updatedAt"`
	DeletedAt            *int64  `json:"deletedAt,omitempty"`
}

// BackendHabitsResponse is the response envelope for GET /v1/habits.
type BackendHabitsResponse struct {
	Habits     []BackendHabit `json:"habits"`
	ServerTime int64          `json:"serverTime"`
}

// BackendHabitLog represents a native Hihuu habit log returned by `/v1/habit-logs`.
type BackendHabitLog struct {
	ID             string  `json:"id"`
	HabitID        string  `json:"habitId"`
	DateKey        string  `json:"dateKey"`
	CompletedCount int     `json:"completedCount"`
	IsCompleted    bool    `json:"isCompleted"`
	IsSkipped      bool    `json:"isSkipped"`
	CompletedAt    *string `json:"completedAt,omitempty"`
	Note           string  `json:"note"`
	Version        int     `json:"version"`
	CreatedAt      int64   `json:"createdAt"`
	UpdatedAt      int64   `json:"updatedAt"`
	DeletedAt      *int64  `json:"deletedAt,omitempty"`
}

// BackendHabitLogsResponse is the response envelope for GET /v1/habit-logs.
type BackendHabitLogsResponse struct {
	Logs       []BackendHabitLog `json:"logs"`
	ServerTime int64             `json:"serverTime"`
}

type ListHabitsOptions struct {
	UpdatedSince   int64
	IncludeDeleted bool
}

type ListHabitLogsOptions struct {
	HabitID        string
	DateFrom       string
	DateTo         string
	UpdatedSince   int64
	IncludeDeleted bool
}

func (c *Client) ListBackendHabits(ctx context.Context, opts ListHabitsOptions) (*BackendHabitsResponse, error) {
	q := url.Values{}
	if opts.UpdatedSince > 0 {
		q.Set("updatedSince", strconv.FormatInt(opts.UpdatedSince, 10))
	}
	if opts.IncludeDeleted {
		q.Set("includeDeleted", "true")
	}
	path := "/v1/habits"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var out BackendHabitsResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreateBackendHabit(ctx context.Context, body map[string]any) (*BackendHabit, error) {
	var out struct {
		Habit BackendHabit `json:"habit"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/habits", body, &out, true); err != nil {
		return nil, err
	}
	return &out.Habit, nil
}

func (c *Client) UpdateBackendHabit(ctx context.Context, id string, body map[string]any) (*BackendHabit, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("habit id is required")
	}
	var out struct {
		Habit BackendHabit `json:"habit"`
	}
	path := "/v1/habits/" + url.PathEscape(id)
	if err := c.doJSON(ctx, http.MethodPatch, path, body, &out, true); err != nil {
		return nil, err
	}
	return &out.Habit, nil
}

func (c *Client) DeleteBackendHabit(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("habit id is required")
	}
	path := "/v1/habits/" + url.PathEscape(id)
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil, true)
}

func (c *Client) ListBackendHabitLogs(ctx context.Context, opts ListHabitLogsOptions) (*BackendHabitLogsResponse, error) {
	q := url.Values{}
	if opts.HabitID != "" {
		q.Set("habitId", opts.HabitID)
	}
	if opts.DateFrom != "" {
		q.Set("dateFrom", opts.DateFrom)
	}
	if opts.DateTo != "" {
		q.Set("dateTo", opts.DateTo)
	}
	if opts.UpdatedSince > 0 {
		q.Set("updatedSince", strconv.FormatInt(opts.UpdatedSince, 10))
	}
	if opts.IncludeDeleted {
		q.Set("includeDeleted", "true")
	}
	path := "/v1/habit-logs"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var out BackendHabitLogsResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpsertBackendHabitLog(ctx context.Context, body map[string]any) (*BackendHabitLog, error) {
	var out struct {
		Log BackendHabitLog `json:"log"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/habit-logs", body, &out, true); err != nil {
		return nil, err
	}
	return &out.Log, nil
}

func (c *Client) DeleteBackendHabitLog(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("habit log id is required")
	}
	path := "/v1/habit-logs/" + url.PathEscape(id)
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil, true)
}

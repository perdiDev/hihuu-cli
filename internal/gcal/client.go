// Package gcal implements a lightweight Google Calendar v3 REST client.
package gcal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// CalendarReadOnlyScope is the Google OAuth scope required to read calendar events.
const CalendarReadOnlyScope = "https://www.googleapis.com/auth/calendar.readonly"

const defaultBaseURL = "https://www.googleapis.com/calendar/v3"

// Event represents a normalized Google Calendar event.
type Event struct {
	ID       string    `json:"id"`
	Summary  string    `json:"summary"`
	Location string    `json:"location,omitempty"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	AllDay   bool      `json:"allDay"`
	DateKey  string    `json:"dateKey"`
	HTMLLink string    `json:"htmlLink,omitempty"`
	Status   string    `json:"status,omitempty"`
}

// Client talks to the Google Calendar v3 REST API using an OAuth2 access token.
type Client struct {
	baseURL     string
	accessToken string
	userAgent   string
	httpClient  *http.Client
}

// Option customizes a Client.
type Option func(*Client)

// WithBaseURL overrides the API base URL (used in tests).
func WithBaseURL(u string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") }
}

// WithUserAgent sets the HTTP User-Agent header.
func WithUserAgent(ua string) Option {
	return func(c *Client) { c.userAgent = ua }
}

// WithHTTPClient sets a custom http.Client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// New constructs a Google Calendar REST client.
func New(accessToken string, opts ...Option) *Client {
	c := &Client{
		baseURL:     defaultBaseURL,
		accessToken: strings.TrimSpace(accessToken),
		userAgent:   "hihuu-cli",
		httpClient:  &http.Client{Timeout: 15 * time.Second},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

type eventDateTime struct {
	Date     string `json:"date"`
	DateTime string `json:"dateTime"`
}

type rawEvent struct {
	ID       string        `json:"id"`
	Summary  string        `json:"summary"`
	Location string        `json:"location"`
	Status   string        `json:"status"`
	HTMLLink string        `json:"htmlLink"`
	Start    eventDateTime `json:"start"`
	End      eventDateTime `json:"end"`
}

type listEventsResponse struct {
	Items []rawEvent `json:"items"`
}

// ListEvents fetches expanded single events in [timeMin, timeMax] ordered by startTime.
func (c *Client) ListEvents(ctx context.Context, calendarID string, timeMin, timeMax time.Time) ([]Event, error) {
	if strings.TrimSpace(calendarID) == "" {
		calendarID = "primary"
	}
	q := url.Values{}
	q.Set("singleEvents", "true")
	q.Set("orderBy", "startTime")
	q.Set("timeMin", timeMin.UTC().Format(time.RFC3339))
	q.Set("timeMax", timeMax.UTC().Format(time.RFC3339))
	q.Set("maxResults", "100")

	endpoint := fmt.Sprintf("%s/calendars/%s/events?%s", c.baseURL, url.PathEscape(calendarID), q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	req.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("google calendar api %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed listEventsResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode calendar events: %w", err)
	}

	out := make([]Event, 0, len(parsed.Items))
	for _, it := range parsed.Items {
		if strings.EqualFold(it.Status, "cancelled") {
			continue
		}
		ev := Event{
			ID:       it.ID,
			Summary:  strings.TrimSpace(it.Summary),
			Location: strings.TrimSpace(it.Location),
			HTMLLink: it.HTMLLink,
			Status:   it.Status,
		}
		if ev.Summary == "" {
			ev.Summary = "(No title)"
		}
		if it.Start.DateTime != "" {
			if t, err := time.Parse(time.RFC3339, it.Start.DateTime); err == nil {
				ev.Start = t
				ev.DateKey = t.In(timeMin.Location()).Format("2006-01-02")
			}
			if t, err := time.Parse(time.RFC3339, it.End.DateTime); err == nil {
				ev.End = t
			}
		} else if it.Start.Date != "" {
			ev.AllDay = true
			ev.DateKey = it.Start.Date
			if t, err := time.ParseInLocation("2006-01-02", it.Start.Date, timeMin.Location()); err == nil {
				ev.Start = t
			}
			if t, err := time.ParseInLocation("2006-01-02", it.End.Date, timeMin.Location()); err == nil {
				ev.End = t
			}
		}
		out = append(out, ev)
	}
	return out, nil
}

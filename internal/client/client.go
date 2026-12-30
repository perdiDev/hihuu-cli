// Package client implements a typed, context-aware HTTP client for hihuu-backend.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/perdidev/hihuu-cli/internal/model"
)

const (
	defaultTimeout   = 30 * time.Second
	maxResponseBytes = 4 << 20 // 4 MiB ceiling for API responses
	defaultUserAgent = "hihuu-cli/dev"
)

// Client communicates with hihuu-backend over HTTP/JSON.
type Client struct {
	baseURL    string
	token      string
	userAgent  string
	httpClient *http.Client
}

// Option customizes a Client.
type Option func(*Client)

// WithHTTPClient injects a custom *http.Client (useful for testing or custom TLS).
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithToken sets the Bearer session token (`hhu_...`).
func WithToken(token string) Option {
	return func(c *Client) {
		c.token = strings.TrimSpace(token)
	}
}

// WithUserAgent overrides the User-Agent header sent to hihuu-backend.
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		if strings.TrimSpace(ua) != "" {
			c.userAgent = ua
		}
	}
}

// New constructs a Client targeting baseURL.
func New(baseURL string, opts ...Option) *Client {
	c := &Client{
		baseURL:   strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		userAgent: defaultUserAgent,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Health calls GET /health.
func (c *Client) Health(ctx context.Context) (*model.HealthResponse, error) {
	var out model.HealthResponse
	if err := c.doJSON(ctx, http.MethodGet, "/health", nil, &out, false); err != nil {
		return nil, err
	}
	return &out, nil
}

// AuthenticateWithGoogle calls POST /v1/auth/google.
func (c *Client) AuthenticateWithGoogle(ctx context.Context, req model.GoogleAuthRequest) (*model.GoogleAuthResponse, error) {
	if req.ClientType == "" {
		req.ClientType = model.ClientTypeCLI
	}
	var out model.GoogleAuthResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/auth/google", req, &out, false); err != nil {
		return nil, err
	}
	return &out, nil
}

// Me calls GET /v1/auth/me.
func (c *Client) Me(ctx context.Context) (*model.MeResponse, error) {
	var out model.MeResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/auth/me", nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateProfile calls PATCH /v1/auth/me.
func (c *Client) UpdateProfile(ctx context.Context, req model.UpdateProfileRequest) (*model.UserProfile, error) {
	var out struct {
		User model.UserProfile `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodPatch, "/v1/auth/me", req, &out, true); err != nil {
		return nil, err
	}
	return &out.User, nil
}

// ListSessions calls GET /v1/auth/sessions.
func (c *Client) ListSessions(ctx context.Context) ([]model.SessionInfo, error) {
	var out model.SessionsResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/auth/sessions", nil, &out, true); err != nil {
		return nil, err
	}
	return out.Sessions, nil
}

// RevokeSession calls DELETE /v1/auth/sessions/:sessionId.
func (c *Client) RevokeSession(ctx context.Context, sessionID string) error {
	path := "/v1/auth/sessions/" + url.PathEscape(sessionID)
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil, true)
}

// Logout calls POST /v1/auth/logout.
func (c *Client) Logout(ctx context.Context, req model.LogoutRequest) (*model.LogoutResponse, error) {
	var out model.LogoutResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/auth/logout", req, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// GoogleAccessToken calls POST /v1/auth/google/token.
func (c *Client) GoogleAccessToken(ctx context.Context, req model.GoogleTokenRequest) (*model.GoogleAccessTokenResponse, error) {
	var out model.GoogleAccessTokenResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/auth/google/token", req, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// ExchangeCLICode calls POST /v1/auth/cli/exchange with a single-use web login code.
func (c *Client) ExchangeCLICode(ctx context.Context, code string) (*model.CLIAuthExchangeResponse, error) {
	var out model.CLIAuthExchangeResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/auth/cli/exchange", map[string]string{
		"code": code,
	}, &out, false); err != nil {
		return nil, err
	}
	return &out, nil
}

// StartDeviceAuth calls POST /v1/auth/cli/device to begin a device code login flow.
func (c *Client) StartDeviceAuth(ctx context.Context, deviceName string) (*model.CLIDeviceAuthResponse, error) {
	var out model.CLIDeviceAuthResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/auth/cli/device", map[string]string{
		"deviceName": deviceName,
	}, &out, false); err != nil {
		return nil, err
	}
	return &out, nil
}

// PollDeviceAuth calls POST /v1/auth/cli/device/poll to check approval status.
func (c *Client) PollDeviceAuth(ctx context.Context, deviceCode string) (*model.CLIDevicePollResponse, error) {
	var out model.CLIDevicePollResponse
	err := c.doJSON(ctx, http.MethodPost, "/v1/auth/cli/device/poll", map[string]string{
		"deviceCode": deviceCode,
	}, &out, false)
	if err != nil {
		var apiErr *model.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusGone {
			return &model.CLIDevicePollResponse{Status: "expired"}, nil
		}
		return nil, err
	}
	return &out, nil
}

// BackupMeta calls GET /v1/backups/meta.
func (c *Client) BackupMeta(ctx context.Context) (*model.BackupMetaResponse, error) {
	var out model.BackupMetaResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/backups/meta", nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// BackupHistory calls GET /v1/backups/history.
func (c *Client) BackupHistory(ctx context.Context) ([]model.BackupSnapshotMeta, error) {
	var out model.BackupHistoryResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/backups/history", nil, &out, true); err != nil {
		return nil, err
	}
	return out.Snapshots, nil
}

// DownloadBackup calls GET /v1/backups.
func (c *Client) DownloadBackup(ctx context.Context) (*model.BackupResponse, error) {
	var out model.BackupResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/backups", nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// DownloadBackupSnapshot calls GET /v1/backups/history/:snapshotId.
func (c *Client) DownloadBackupSnapshot(ctx context.Context, snapshotID string) (*model.BackupResponse, error) {
	path := "/v1/backups/history/" + url.PathEscape(snapshotID)
	var out model.BackupResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// UploadBackup validates and uploads a BackupPayload via PUT /v1/backups.
func (c *Client) UploadBackup(ctx context.Context, payload *model.BackupPayload) (*model.UploadBackupResponse, error) {
	req, err := model.NewUploadBackupRequest(payload)
	if err != nil {
		return nil, err
	}
	var out model.UploadBackupResponse
	if err := c.doJSON(ctx, http.MethodPut, "/v1/backups", req, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteBackup calls DELETE /v1/backups.
func (c *Client) DeleteBackup(ctx context.Context) (*model.DeleteBackupResponse, error) {
	var out model.DeleteBackupResponse
	if err := c.doJSON(ctx, http.MethodDelete, "/v1/backups", nil, &out, true); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody, respOut any, requireAuth bool) error {
	if c.baseURL == "" {
		return fmt.Errorf("api base URL is empty")
	}
	if requireAuth && c.token == "" {
		return fmt.Errorf("not authenticated: run `hihuu auth login` or set HIHUU_TOKEN")
	}

	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if requireAuth {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("http %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if len(raw) > maxResponseBytes {
		return fmt.Errorf("response body exceeded %d bytes", maxResponseBytes)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return parseAPIError(resp.StatusCode, raw)
	}

	if respOut != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, respOut); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

func parseAPIError(status int, raw []byte) error {
	var env model.APIErrorResponse
	if err := json.Unmarshal(raw, &env); err == nil && (env.Error.Code != "" || env.Error.Message != "") {
		return &model.APIError{
			StatusCode: status,
			Code:       env.Error.Code,
			Message:    env.Error.Message,
			RequestID:  env.Error.RequestID,
			Details:    env.Error.Details,
		}
	}
	msg := strings.TrimSpace(string(raw))
	if msg == "" {
		msg = http.StatusText(status)
	}
	return &model.APIError{
		StatusCode: status,
		Message:    msg,
	}
}

package model

import "fmt"

// APIErrorBody matches the error payload returned by hihuu-backend's handleAppError.
type APIErrorBody struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	RequestID string         `json:"requestId,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
}

// APIErrorResponse wraps APIErrorBody in {"error": ...}.
type APIErrorResponse struct {
	Error APIErrorBody `json:"error"`
}

// APIError is a typed error returned by the HTTP client when hihuu-backend
// responds with a non-2xx status code.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	RequestID  string
	Details    map[string]any
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("api error (%d %s): %s", e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("api error (%d): %s", e.StatusCode, e.Message)
}

// HealthResponse mirrors GET /health.
type HealthResponse struct {
	Status    string        `json:"status"`
	Service   string        `json:"service"`
	Timestamp int64         `json:"timestamp"`
	Error     *APIErrorBody `json:"error,omitempty"`
}

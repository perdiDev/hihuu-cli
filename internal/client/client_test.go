package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/model"
)

func TestClientEndpointsAndErrorHandling(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/health":
			_ = json.NewEncoder(w).Encode(model.HealthResponse{
				Status:    "ok",
				Service:   "hihuu-backend",
				Timestamp: 1700000000,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/auth/me":
			if r.Header.Get("Authorization") != "Bearer hhu_valid" {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(model.APIErrorResponse{
					Error: model.APIErrorBody{
						Code:      "UNAUTHORIZED",
						Message:   "Authentication required.",
						RequestID: "req-123",
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(model.MeResponse{
				User: model.UserProfile{ID: "u1", Email: "dev@hihuu.app"},
				Session: model.SessionInfo{
					ID:         "s1",
					ClientType: model.ClientTypeCLI,
					IsCurrent:  true,
				},
				HasGoogleConnection: true,
			})
		case r.Method == http.MethodPut && r.URL.Path == "/v1/backups":
			var req model.UploadBackupRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(model.UploadBackupResponse{
				OK: true,
				Backup: model.BackupMeta{
					Version:    req.Version,
					NotesCount: req.NotesCount,
					SizeBytes:  len(req.Payload),
					SHA256:     model.SHA256Hex([]byte(req.Payload)),
					UpdatedAt:  1700000001,
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()

	// Health (unauthenticated)
	anon := client.New(srv.URL)
	h, err := anon.Health(ctx)
	if err != nil {
		t.Fatalf("Health failed: %v", err)
	}
	if h.Status != "ok" || h.Service != "hihuu-backend" {
		t.Fatalf("unexpected health: %+v", h)
	}

	// Structured APIError on 401
	badAuth := client.New(srv.URL, client.WithToken("hhu_invalid"))
	_, err = badAuth.Me(ctx)
	var apiErr *model.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *model.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusUnauthorized || apiErr.Code != "UNAUTHORIZED" || apiErr.RequestID != "req-123" {
		t.Fatalf("unexpected apiErr: %+v", apiErr)
	}

	// Authenticated Me + UploadBackup
	authed := client.New(srv.URL, client.WithToken("hhu_valid"))
	me, err := authed.Me(ctx)
	if err != nil {
		t.Fatalf("Me failed: %v", err)
	}
	if me.User.Email != "dev@hihuu.app" || me.Session.ClientType != model.ClientTypeCLI {
		t.Fatalf("unexpected me: %+v", me)
	}

	up, err := authed.UploadBackup(ctx, &model.BackupPayload{
		App:     model.BackupAppID,
		Version: model.BackupFormatVersion,
		Notes:   []model.Note{{ID: "n1", Title: "Hello"}},
	})
	if err != nil {
		t.Fatalf("UploadBackup failed: %v", err)
	}
	if !up.OK || up.Backup.NotesCount != 1 {
		t.Fatalf("unexpected upload response: %+v", up)
	}
}

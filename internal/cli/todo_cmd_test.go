package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/perdidev/hihuu-cli/internal/client"
	"github.com/perdidev/hihuu-cli/internal/config"
	"github.com/perdidev/hihuu-cli/internal/gtasks"
	"github.com/perdidev/hihuu-cli/internal/model"
)

func TestTodoCommandsEndToEnd(t *testing.T) {
	// Fake hihuu-backend returning Google access token.
	backendSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/auth/google/token" && r.Method == http.MethodPost {
			_ = json.NewEncoder(w).Encode(model.GoogleAccessTokenResponse{
				AccessToken:   "ya29.fake",
				ExpiresAt:     1893456000,
				GrantedScopes: []string{gtasks.TasksScope},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer backendSrv.Close()

	// Fake Google Tasks API v1 server with in-memory tasks.
	tasks := map[string]map[string]any{
		"task-abc123": {
			"id":     "task-abc123",
			"title":  "Initial todo",
			"notes":  "[P2]\nKeep it simple",
			"status": "needsAction",
			"due":    "2026-12-30T00:00:00Z",
		},
	}
	gtasksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/users/@me/lists":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{"id": "list-1", "title": "My Tasks"}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/lists/list-1/tasks":
			items := make([]map[string]any, 0, len(tasks))
			for _, v := range tasks {
				if r.URL.Query().Get("showCompleted") == "false" && v["status"] == "completed" {
					continue
				}
				items = append(items, v)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
		case r.Method == http.MethodPost && r.URL.Path == "/lists/list-1/tasks":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			body["id"] = "task-new999"
			tasks["task-new999"] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/lists/list-1/tasks/"):
			id := strings.TrimPrefix(r.URL.Path, "/lists/list-1/tasks/")
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			body["id"] = id
			tasks[id] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/lists/list-1/tasks/"):
			id := strings.TrimPrefix(r.URL.Path, "/lists/list-1/tasks/")
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			cur := tasks[id]
			cur["status"] = body["status"]
			tasks[id] = cur
			_ = json.NewEncoder(w).Encode(cur)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/lists/list-1/tasks/"):
			id := strings.TrimPrefix(r.URL.Path, "/lists/list-1/tasks/")
			delete(tasks, id)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer gtasksSrv.Close()

	cfgStore := &config.Store{Dir: t.TempDir()}
	if err := cfgStore.SaveConfig(config.Config{APIURL: backendSrv.URL}); err != nil {
		t.Fatal(err)
	}
	if err := cfgStore.SaveCredentials(config.Credentials{SessionToken: "hhu_test"}); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) (string, error) {
		var out, errBuf bytes.Buffer
		app := &App{
			Version: "test",
			Stdout:  &out,
			Stderr:  &errBuf,
			Store:   cfgStore,
			NewClient: func(baseURL, token string) *client.Client {
				return client.New(baseURL, client.WithToken(token))
			},
			NewTasksClient: func(accessToken string) *gtasks.Client {
				return gtasks.New(accessToken, gtasks.WithBaseURL(gtasksSrv.URL))
			},
		}
		err := app.Run(context.Background(), args)
		return out.String(), err
	}

	out, err := run("todo", "lists")
	if err != nil || !strings.Contains(out, "My Tasks") {
		t.Fatalf("todo lists = (%q, %v)", out, err)
	}

	out, err = run("todo", "add", "--title", "Write docs", "--priority", "high", "--status", "doing", "--due", "2026-12-31", "--time", "16:00", "--starred")
	if err != nil || !strings.Contains(out, "task-new999") {
		t.Fatalf("todo add = (%q, %v)", out, err)
	}

	out, err = run("--json", "todo", "list", "--status", "doing")
	if err != nil || !strings.Contains(out, "Write docs") || strings.Contains(out, "Initial todo") {
		t.Fatalf("todo list --status doing = (%q, %v)", out, err)
	}

	out, err = run("todo", "show", "task-new")
	if err != nil || !strings.Contains(out, "2026-12-31 16:00") || !strings.Contains(out, "high") {
		t.Fatalf("todo show prefix = (%q, %v)", out, err)
	}

	out, err = run("todo", "edit", "task-new999", "--status", "blocked", "--notes", "Waiting")
	if err != nil || !strings.Contains(out, "Updated todo") {
		t.Fatalf("todo edit = (%q, %v)", out, err)
	}

	out, err = run("todo", "done", "task-new999")
	if err != nil || !strings.Contains(out, "Completed todo") {
		t.Fatalf("todo done = (%q, %v)", out, err)
	}

	out, err = run("todo", "undo", "task-new999")
	if err != nil || !strings.Contains(out, "Reopened todo") {
		t.Fatalf("todo undo = (%q, %v)", out, err)
	}

	if _, err := run("todo", "delete", "task-new999"); err == nil {
		t.Fatal("expected error without --yes")
	}
	out, err = run("todo", "delete", "task-new999", "--yes")
	if err != nil || !strings.Contains(out, "Deleted todo") {
		t.Fatalf("todo delete = (%q, %v)", out, err)
	}
}

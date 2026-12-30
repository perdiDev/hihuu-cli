package gtasks

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/perdidev/hihuu-cli/internal/model"
)

func TestClientCRUD(t *testing.T) {
	var sawAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/users/@me/lists":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{"id": "list1", "title": "My Tasks"}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/users/@me/lists":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "list2", "title": body["title"]})
		case r.Method == http.MethodGet && r.URL.Path == "/lists/list1/tasks":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"id":     "t1",
						"title":  "Ship CLI",
						"notes":  "[P1] [Status:doing]\n[Time:10.00]\nDo it",
						"status": "needsAction",
						"due":    "2026-12-30T00:00:00Z",
					},
					{
						"id":       "s1",
						"title":    "Write tests",
						"parent":   "t1",
						"status":   "needsAction",
						"position": "001",
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/lists/list1/tasks":
			var rt rawTask
			_ = json.NewDecoder(r.Body).Decode(&rt)
			rt.ID = "t2"
			_ = json.NewEncoder(w).Encode(rt)
		case r.Method == http.MethodPatch && r.URL.Path == "/lists/list1/tasks/t1":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "t1",
				"title":  "Ship CLI",
				"status": body["status"],
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/lists/list1/tasks/t1":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{"message": "not found"},
			})
		}
	}))
	defer srv.Close()

	c := New("ya29.test", WithBaseURL(srv.URL))
	ctx := context.Background()

	lists, err := c.ListTaskLists(ctx)
	if err != nil || len(lists) != 1 || lists[0].ID != "list1" {
		t.Fatalf("ListTaskLists = (%+v, %v)", lists, err)
	}
	if sawAuth != "Bearer ya29.test" {
		t.Fatalf("Authorization header = %q, want Bearer ya29.test", sawAuth)
	}

	createdList, err := c.CreateTaskList(ctx, "Work")
	if err != nil || createdList.Title != "Work" {
		t.Fatalf("CreateTaskList = (%+v, %v)", createdList, err)
	}

	tasks, err := c.ListTasks(ctx, "list1", true)
	if err != nil || len(tasks) != 1 || len(tasks[0].Subtasks) != 1 {
		t.Fatalf("ListTasks = (%+v, %v)", tasks, err)
	}
	if tasks[0].Priority != model.TaskPriorityHigh || tasks[0].Status != model.TaskStatusInProgress || tasks[0].DueTime != "10:00" {
		t.Fatalf("parsed task mismatch: %+v", tasks[0])
	}

	created, err := c.CreateTask(ctx, model.TaskItem{
		TaskListID: "list1",
		Title:      "Review PR",
		Priority:   model.TaskPriorityMedium,
		Due:        "2026-12-31",
		DueTime:    "15:00",
	}, "")
	if err != nil || created.ID != "t2" || created.Priority != model.TaskPriorityMedium || created.DueTime != "15:00" {
		t.Fatalf("CreateTask = (%+v, %v)", created, err)
	}

	done, err := c.SetTaskCompleted(ctx, "list1", "t1", true)
	if err != nil || !done.IsCompleted {
		t.Fatalf("SetTaskCompleted = (%+v, %v)", done, err)
	}

	if err := c.DeleteTask(ctx, "list1", "t1"); err != nil {
		t.Fatalf("DeleteTask err = %v", err)
	}

	if err := c.DeleteTask(ctx, "list1", "missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected API error, got %v", err)
	}
}

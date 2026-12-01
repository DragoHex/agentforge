package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/api"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/events"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

func TestAPI_TasksAndHealth(t *testing.T) {
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "api_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, err := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	if err != nil {
		t.Fatal(err)
	}

	v := verifier.NewVerifier("")
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{
		"claude": adapters.NewClaudeAdapter(""),
	}, tempDir, tempDir)

	server := api.NewServer(database, eng)
	ts := httptest.NewServer(server.Router())
	defer ts.Close()

	// 1. Health check
	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}

	// 2. Create task
	taskReq := map[string]string{
		"title":     "API Task",
		"prompt":    "Test via API",
		"repo_path": tempDir,
		"agent":     "claude",
		"tier":      "fast",
	}
	reqBody, _ := json.Marshal(taskReq)

	postResp, err := http.Post(ts.URL+"/api/tasks", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST /api/tasks failed: %v", err)
	}
	if postResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", postResp.StatusCode)
	}

	var createdTask db.Task
	if err := json.NewDecoder(postResp.Body).Decode(&createdTask); err != nil {
		t.Fatalf("failed to decode created task: %v", err)
	}
	if createdTask.ID == "" || createdTask.Title != "API Task" {
		t.Errorf("unexpected created task: %+v", createdTask)
	}

	// 3. Get task
	getResp, err := http.Get(ts.URL + "/api/tasks/" + createdTask.ID)
	if err != nil {
		t.Fatalf("GET /api/tasks/{id} failed: %v", err)
	}
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", getResp.StatusCode)
	}
	var fetchedTask db.Task
	if err := json.NewDecoder(getResp.Body).Decode(&fetchedTask); err != nil {
		t.Fatalf("failed to decode fetched task: %v", err)
	}
	if fetchedTask.ID != createdTask.ID {
		t.Errorf("expected task ID %s, got %s", createdTask.ID, fetchedTask.ID)
	}

	// 4. List tasks
	listResp, err := http.Get(ts.URL + "/api/tasks")
	if err != nil {
		t.Fatalf("GET /api/tasks failed: %v", err)
	}
	if listResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(listResp.Body)
		t.Fatalf("expected 200 OK, got %d: %s", listResp.StatusCode, string(body))
	}
	var tasks []*db.Task
	if err := json.NewDecoder(listResp.Body).Decode(&tasks); err != nil {
		t.Fatalf("failed to decode task list: %v", err)
	}
	if len(tasks) != 1 {
		t.Errorf("expected 1 task in list, got %d", len(tasks))
	}

	// 5. Context cancellation / non-existent task
	badResp, err := http.Get(ts.URL + "/api/tasks/nonexistent-id")
	if err != nil {
		t.Fatal(err)
	}
	if badResp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for nonexistent task, got %d", badResp.StatusCode)
	}
}

func TestAPI_TaskDiffAndAbort(t *testing.T) {
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "api_diff_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, err := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	if err != nil {
		t.Fatal(err)
	}

	v := verifier.NewVerifier("")
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{
		"claude": adapters.NewClaudeAdapter(""),
	}, tempDir, tempDir)

	task := &db.Task{
		ID:           "task-diff-1",
		Title:        "Task with diff",
		Prompt:       "Do work",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-diff-1",
		Agent:        "claude",
		Tier:         "fast",
		Status:       "running",
		WorktreePath: filepath.Join(tempDir, "sandboxes", "task-diff-1"),
	}
	_ = database.CreateTask(context.Background(), task)

	server := api.NewServer(database, eng)
	ts := httptest.NewServer(server.Router())
	defer ts.Close()

	// 1. GET /api/tasks/{id}/diff
	diffResp, err := http.Get(ts.URL + "/api/tasks/" + task.ID + "/diff")
	if err != nil {
		t.Fatalf("GET /diff failed: %v", err)
	}
	if diffResp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK from /diff, got %d", diffResp.StatusCode)
	}
	var diffPayload map[string]string
	_ = json.NewDecoder(diffResp.Body).Decode(&diffPayload)
	if _, exists := diffPayload["diff"]; !exists {
		t.Errorf("expected 'diff' key in response, got %+v", diffPayload)
	}

	// 2. POST /api/tasks/{id}/abort
	abortResp, err := http.Post(ts.URL+"/api/tasks/"+task.ID+"/abort", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /abort failed: %v", err)
	}
	if abortResp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK from /abort, got %d", abortResp.StatusCode)
	}
	var abortPayload map[string]string
	_ = json.NewDecoder(abortResp.Body).Decode(&abortPayload)
	if abortPayload["status"] != "aborted" {
		t.Errorf("expected status 'aborted', got %v", abortPayload)
	}

	updated, _ := database.GetTask(context.Background(), task.ID)
	if updated.Status != "aborted" {
		t.Errorf("expected database status 'aborted', got %q", updated.Status)
	}
}

func TestAPI_TaskLogsEndpointAndTaskCreatedBroadcast(t *testing.T) {
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "api_logs_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	hub := events.NewHub()
	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := verifier.NewVerifier("")
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{}, tempDir, tempDir)
	eng.SetEventHub(hub)

	server := api.NewServer(database, eng)
	server.SetEventHub(hub)

	ts := httptest.NewServer(server.Router())
	defer ts.Close()

	// Subscribe to event hub to verify task_created broadcast
	subID, eventCh := hub.Subscribe()
	defer hub.Unsubscribe(subID)

	// 1. Create a task via POST /api/tasks
	createPayload := map[string]string{
		"title":     "Test Created Event",
		"prompt":    "Write code",
		"repo_path": tempDir,
	}
	createBytes, _ := json.Marshal(createPayload)

	postResp, err := http.Post(ts.URL+"/api/tasks", "application/json", bytes.NewReader(createBytes))
	if err != nil {
		t.Fatalf("POST /api/tasks failed: %v", err)
	}
	if postResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", postResp.StatusCode)
	}
	var created db.Task
	_ = json.NewDecoder(postResp.Body).Decode(&created)

	// Verify task_created event was broadcast
	select {
	case e := <-eventCh:
		if e.Type != events.TypeTaskCreated || e.TaskID != created.ID {
			t.Errorf("expected task_created event for %s, got %+v", created.ID, e)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for task_created event")
	}

	// 2. Add run with logs to task and test GET /api/tasks/{id}/logs
	_ = database.CreateTaskRun(context.Background(), &db.TaskRun{
		ID:            "run-logs-1",
		TaskID:        created.ID,
		AttemptNumber: 1,
	})
	_ = database.CompleteTaskRun(context.Background(), "run-logs-1", 0, 10, 5, 0, 0.001, 0, "pass", "stdout: hello from agent run\n")

	logsResp, err := http.Get(ts.URL + "/api/tasks/" + created.ID + "/logs")
	if err != nil {
		t.Fatalf("GET /logs failed: %v", err)
	}
	if logsResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", logsResp.StatusCode)
	}

	var logsPayload map[string]string
	_ = json.NewDecoder(logsResp.Body).Decode(&logsPayload)
	if !strings.Contains(logsPayload["logs"], "hello from agent run") {
		t.Errorf("expected logs payload to contain stdout, got %+v", logsPayload)
	}
}

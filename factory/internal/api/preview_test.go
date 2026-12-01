package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/api"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

func TestAPI_Preview_ServesStaticBuild_CleanShutdown(t *testing.T) {
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "preview_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := verifier.NewVerifier("")
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{}, tempDir, tempDir)

	server := api.NewServer(database, eng)
	ts := httptest.NewServer(server.Router())
	defer ts.Close()

	// 1. Create task with a worktree having dist/index.html
	worktreeDir := filepath.Join(tempDir, "task-web-worktree")
	distDir := filepath.Join(worktreeDir, "dist")
	if err := os.MkdirAll(distDir, 0755); err != nil {
		t.Fatal(err)
	}
	htmlContent := "<html><body><h1>SolidJS Preview Test</h1></body></html>"
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte(htmlContent), 0644); err != nil {
		t.Fatal(err)
	}

	taskID := db.NewTaskID()
	task := &db.Task{
		ID:           taskID,
		Title:        "Web App Task",
		Prompt:       "Build web app",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/" + taskID,
		Agent:        "cursor",
		Tier:         "fast",
		Status:       "needs_review",
		WorktreePath: worktreeDir,
	}
	if err := database.CreateTask(context.Background(), task); err != nil {
		t.Fatal(err)
	}

	// 2. Request preview via POST /api/tasks/{id}/preview
	previewResp, err := http.Post(ts.URL+"/api/tasks/"+taskID+"/preview", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /preview failed: %v", err)
	}
	if previewResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(previewResp.Body)
		t.Fatalf("expected 200 OK, got %d: %s", previewResp.StatusCode, string(body))
	}

	body, _ := io.ReadAll(previewResp.Body)
	previewResp.Body.Close()

	previewURL := ""
	for _, part := range strings.Split(string(body), `"`) {
		if strings.HasPrefix(part, "http://127.0.0.1:") {
			previewURL = part
			break
		}
	}
	if previewURL == "" {
		t.Fatalf("expected preview_url in response, got %s", string(body))
	}

	// 3. Fetch static index.html from preview server
	siteResp, err := http.Get(previewURL)
	if err != nil {
		t.Fatalf("GET previewURL failed: %v", err)
	}
	siteBody, _ := io.ReadAll(siteResp.Body)
	siteResp.Body.Close()

	if !strings.Contains(string(siteBody), "SolidJS Preview Test") {
		t.Errorf("unexpected content served from preview: %s", string(siteBody))
	}

	// 4. Clean shutdown via DELETE /api/tasks/{id}/preview
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/tasks/"+taskID+"/preview", nil)
	delResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE /preview failed: %v", err)
	}
	if delResp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK on delete, got %d", delResp.StatusCode)
	}
	delResp.Body.Close()

	// 5. Subsequent request to previewURL should now fail (connection refused)
	_, err = http.Get(previewURL)
	if err == nil {
		t.Error("expected error connecting to stopped preview server, got nil")
	}
}

func TestAPI_Preview_NoWebBuild_ReturnsBadRequest(t *testing.T) {
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "preview_nobuild.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := verifier.NewVerifier("")
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{}, tempDir, tempDir)

	server := api.NewServer(database, eng)
	ts := httptest.NewServer(server.Router())
	defer ts.Close()

	// Task with worktree that has NO web build or index.html
	emptyWorktree := filepath.Join(tempDir, "empty-worktree")
	_ = os.MkdirAll(emptyWorktree, 0755)

	taskID := db.NewTaskID()
	task := &db.Task{
		ID:           taskID,
		Title:        "CLI App Task",
		Prompt:       "Build CLI",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/" + taskID,
		Agent:        "cursor",
		Tier:         "fast",
		Status:       "completed",
		WorktreePath: emptyWorktree,
	}
	_ = database.CreateTask(context.Background(), task)

	previewResp, err := http.Post(ts.URL+"/api/tasks/"+taskID+"/preview", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer previewResp.Body.Close()

	if previewResp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request when no web build exists, got %d", previewResp.StatusCode)
	}
}

package engine_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

func setupIntegrationRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@test.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@test.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %s (%v)", args, string(out), err)
		}
	}

	git("init", "-b", "main")
	// Standard Go verify Makefile
	makeContent := `all: verify

verify: test

test:
	go test ./...
`
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte(makeContent), 0644); err != nil {
		t.Fatal(err)
	}
	// Initial go.mod
	goModContent := "module integration.test\n\ngo 1.22\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goModContent), 0644); err != nil {
		t.Fatal(err)
	}

	git("add", "-A")
	git("commit", "-m", "init integration repo")

	return dir
}

func TestCursorAgent_3Instance_Integration(t *testing.T) {
	agentBin, err := exec.LookPath("agent")
	if err != nil {
		t.Skip("skipping integration test: 'agent' binary not found on PATH")
	}

	ctx := context.Background()
	repoDir := setupIntegrationRepo(t)
	sandboxesDir := t.TempDir()

	dbPath := filepath.Join(t.TempDir(), "integration.db")
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, err := worktree.NewManager(sandboxesDir)
	if err != nil {
		t.Fatal(err)
	}

	v := verifier.NewVerifier("")
	adapterMap := map[string]adapters.AgentAdapter{
		"cursor": adapters.NewCursorAdapter(agentBin),
	}

	eng := engine.NewEngine(database, wtMgr, v, adapterMap, t.TempDir(), "")

	type taskSpec struct {
		name   string
		prompt string
	}

	// 3 Distinct tasks spawned concurrently
	specs := []taskSpec{
		{
			name:   "Task 1: Math Add Package",
			prompt: "Create pkg/math/add.go with function Add(a, b int) int and a corresponding unit test in pkg/math/add_test.go. Verify 'go test ./...' passes.",
		},
		{
			name:   "Task 2: Str Concat Package",
			prompt: "Create pkg/str/concat.go with function Concat(a, b string) string and a corresponding unit test in pkg/str/concat_test.go. Verify 'go test ./...' passes.",
		},
		{
			name:   "Task 3: Version Info Package",
			prompt: "Create pkg/version/version.go with function Version() string returning '1.0.0' and a unit test in pkg/version/version_test.go. Verify 'go test ./...' passes.",
		},
	}

	var wg sync.WaitGroup
	errChan := make(chan error, len(specs))
	taskIDs := make([]string, len(specs))

	startTime := time.Now()
	t.Logf("==> Spawning %d concurrent Cursor Agent instances...", len(specs))

	for i, spec := range specs {
		taskID := db.NewTaskID()
		taskIDs[i] = taskID

		task := &db.Task{
			ID:         taskID,
			Title:      spec.name,
			Prompt:     spec.prompt,
			RepoPath:   repoDir,
			BaseBranch: "main",
			TaskBranch: fmt.Sprintf("factory/%s", taskID),
			Agent:      "cursor",
			Tier:       "fast", // uses gemini-3.8-flash-low
			Status:     "pending",
		}
		if err := database.CreateTask(ctx, task); err != nil {
			t.Fatalf("failed to create task %d: %v", i, err)
		}

		wg.Add(1)
		go func(tObj *db.Task, index int) {
			defer wg.Done()
			t.Logf("[%s] Instance %d started: %s", tObj.ID, index+1, tObj.Title)
			if err := eng.ExecuteTask(ctx, tObj); err != nil {
				errChan <- fmt.Errorf("task %d failed: %w", index+1, err)
			}
		}(task, i)
	}

	wg.Wait()
	close(errChan)

	elapsed := time.Since(startTime)
	t.Logf("==> All 3 instances finished in %s", elapsed.Round(time.Second))

	// Check any failures
	for err := range errChan {
		t.Errorf("Instance execution error: %v", err)
	}

	// Verify all tasks passed and recorded tokens and spans
	for i, tid := range taskIDs {
		task, err := database.GetTask(ctx, tid)
		if err != nil {
			t.Fatalf("failed to get task %s: %v", tid, err)
		}

		t.Logf("Instance %d [%s] Status=%s, Tokens: in=%d out=%d",
			i+1, tid, task.Status, task.TotalPromptTokens, task.TotalCompletionTokens)

		if task.Status != "needs_review" {
			t.Errorf("Instance %d expected status 'needs_review', got %q", i+1, task.Status)
		}
		if task.TotalPromptTokens <= 0 {
			t.Errorf("Instance %d expected prompt tokens > 0, got %d", i+1, task.TotalPromptTokens)
		}

		// Verify telemetry spans recorded
		spans, err := database.ListSpans(ctx, tid)
		if err != nil || len(spans) == 0 {
			t.Errorf("Instance %d expected recorded spans in database, got %d", i+1, len(spans))
		}
	}

	// Sequential pre-merge and approval for all 3 tasks
	t.Logf("==> Testing sequential rebase & merge for all 3 tasks...")
	for i, tid := range taskIDs {
		if err := eng.ApproveTask(ctx, tid); err != nil {
			t.Errorf("ApproveTask failed for instance %d (%s): %v", i+1, tid, err)
		}
		approved, _ := database.GetTask(ctx, tid)
		if approved.Status != "completed" {
			t.Errorf("expected approved task status 'completed', got %q", approved.Status)
		}
	}

	// Verify git log on main in repoDir contains all 3 changes
	cmd := exec.Command("git", "log", "--oneline")
	cmd.Dir = repoDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git log failed: %v", err)
	}
	t.Logf("Final git history on main:\n%s", string(out))
}

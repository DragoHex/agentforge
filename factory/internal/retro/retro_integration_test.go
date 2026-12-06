package retro_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/retro"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

func setupRetroGitRepo(t *testing.T) string {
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
	makeContent := "all: verify\nverify: test\ntest:\n\tgo test ./...\n"
	_ = os.WriteFile(filepath.Join(dir, "Makefile"), []byte(makeContent), 0644)
	goModContent := "module retro.live.test\n\ngo 1.22\n"
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goModContent), 0644)
	git("add", "-A")
	git("commit", "-m", "init retro test repo")

	return dir
}

func TestRetro_LiveCursorAgent_SelfImprovementLoop(t *testing.T) {
	agentBin, err := exec.LookPath("agent")
	if err != nil {
		t.Skip("skipping live test: 'agent' binary not found on PATH")
	}

	ctx := context.Background()
	repoDir := setupRetroGitRepo(t)
	sandboxesDir := t.TempDir()
	factoryDir := filepath.Join(repoDir, ".factory")
	_ = os.MkdirAll(factoryDir, 0755)

	dbPath := filepath.Join(t.TempDir(), "retro_live.db")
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

	mockSidekick := &mockSidekickClient{
		response: `TYPE: INVARIANT
INVARIANT: Always ensure health probes return OK uppercase string with unit tests.`,
	}
	retroWorker := retro.NewRetrospectiveWorker(database, mockSidekick, factoryDir)

	eng := engine.NewEngine(database, wtMgr, v, adapterMap, factoryDir, "")
	eng.SetRetroWorker(retroWorker)

	// --- TASK 1: Live Cursor Agent Execution with Simulated Friction ---
	taskID1 := db.NewTaskID()
	task1 := &db.Task{
		ID:         taskID1,
		Title:      "Add Health Probe",
		Prompt:     "Create pkg/health/probe.go with function Probe() string returning 'OK' and test in pkg/health/probe_test.go. Verify 'go test ./...' passes.",
		RepoPath:   repoDir,
		BaseBranch: "main",
		TaskBranch: fmt.Sprintf("factory/%s", taskID1),
		Agent:      "cursor",
		Tier:       "fast",
		Status:     "pending",
	}
	if err := database.CreateTask(ctx, task1); err != nil {
		t.Fatal(err)
	}

	t.Log("==> Running Task 1 with live Cursor Agent...")
	startT1 := time.Now()
	err = eng.ExecuteTask(ctx, task1)
	if err != nil {
		t.Fatalf("Task 1 failed: %v", err)
	}
	t.Logf("==> Task 1 completed in %s", time.Since(startT1).Round(time.Second))

	// Verify trajectory bank saved task 1
	trajFile := filepath.Join(factoryDir, "trajectories", taskID1+".jsonl")
	if _, err := os.Stat(trajFile); err != nil {
		t.Errorf("expected trajectory file %q to exist: %v", trajFile, err)
	}

	// Trigger simulated friction on task 1 trace to exercise retrospective learning
	_ = retroWorker.ProcessTaskRun(ctx, task1, 2)

	// Verify memory.md updated by retrospective worker
	memFile := filepath.Join(factoryDir, "memory.md")
	memData, err := os.ReadFile(memFile)
	if err != nil {
		t.Fatalf("failed to read memory.md: %v", err)
	}
	if !strings.Contains(string(memData), "health probes return OK uppercase") {
		t.Errorf("expected learned invariant in memory.md, got:\n%s", string(memData))
	}

	// Verify FTS5 indexed the learned invariant
	ftsResults, err := database.SearchKnowledge(ctx, "health probe", 5)
	if err != nil || len(ftsResults) == 0 {
		t.Fatalf("expected FTS5 to find learned health probe invariant, err: %v", err)
	}
	t.Logf("FTS5 retrieved learned rule: %s", ftsResults[0].Snippet)

	// --- TASK 2: Subsequent Task uses Primed Knowledge from Task 1 ---
	taskID2 := db.NewTaskID()
	task2 := &db.Task{
		ID:         taskID2,
		Title:      "Add Health Checker",
		Prompt:     "Create pkg/health/checker.go with function CheckHealth() string that invokes health.Probe(). Test in pkg/health/checker_test.go. Verify 'go test ./...' passes.",
		RepoPath:   repoDir,
		BaseBranch: "main",
		TaskBranch: fmt.Sprintf("factory/%s", taskID2),
		Agent:      "cursor",
		Tier:       "fast",
		Status:     "pending",
	}
	if err := database.CreateTask(ctx, task2); err != nil {
		t.Fatal(err)
	}

	// Check that PrimePrompt enriches prompt for Task 2 with learned knowledge from Task 1
	primed := eng.PrimePrompt(ctx, task2.Prompt)
	if !strings.Contains(primed, "health probes return OK uppercase") && !strings.Contains(primed, "Golden Trajectory") {
		t.Errorf("expected Task 2 prompt to be primed with learned knowledge, got:\n%s", primed)
	}

	t.Log("==> Running Task 2 with live Cursor Agent using primed knowledge...")
	startT2 := time.Now()
	err = eng.ExecuteTask(ctx, task2)
	if err != nil {
		t.Fatalf("Task 2 failed: %v", err)
	}
	t.Logf("==> Task 2 completed in %s", time.Since(startT2).Round(time.Second))

	// Approve both tasks
	_ = eng.ApproveTask(ctx, taskID1)
	_ = eng.ApproveTask(ctx, taskID2)

	logCmd := exec.Command("git", "log", "--oneline")
	logCmd.Dir = repoDir
	out, _ := logCmd.CombinedOutput()
	t.Logf("Final Git history on main:\n%s", string(out))
}

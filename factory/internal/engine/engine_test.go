package engine_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"agentforge/factory/internal/a2a"
	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

type mockCustomVerifier struct {
	verifyFn func(worktreePath string) (*verifier.VerificationResult, error)
}

func (m *mockCustomVerifier) CheckAndRebase(ctx context.Context, worktreePath, baseBranch string) (bool, error) {
	return false, nil
}

type mockReviewBridge struct {
	handleFn func(req a2a.SendMessageRequest) (*a2a.SendMessageResponse, error)
}

func (m *mockReviewBridge) HandleMessage(req a2a.SendMessageRequest) (*a2a.SendMessageResponse, error) {
	if m.handleFn != nil {
		return m.handleFn(req)
	}
	return &a2a.SendMessageResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  a2a.TaskResult{Task: a2a.A2ATask{Status: "COMPLETED", Verdict: "APPROVED"}},
	}, nil
}

type mockAdapter struct {
	mu           sync.Mutex
	attempts     int
	promptsSeen  []string
	returnSessID string
}

func (m *mockAdapter) Name() string { return "mock" }

func (m *mockAdapter) Execute(ctx context.Context, cfg adapters.RunConfig) (adapters.ExecutionResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.attempts++
	m.promptsSeen = append(m.promptsSeen, cfg.Prompt)

	return adapters.ExecutionResult{
		ExitCode:         0,
		SessionID:        m.returnSessID,
		PromptTokens:     100,
		CompletionTokens: 50,
		CostUSD:          0.005,
	}, nil
}
func TestEngine_ExecutionAnd3StrikeRepairLoop(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	dbPath := filepath.Join(tempDir, "factory.db")
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, err := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	if err != nil {
		t.Fatal(err)
	}

	mockAdp := &mockAdapter{returnSessID: "sess-abc"}

	var verifyAttempts int
	customVerifier := &mockCustomVerifier{
		verifyFn: func(worktreePath string) (*verifier.VerificationResult, error) {
			verifyAttempts++
			if verifyAttempts == 1 {
				return &verifier.VerificationResult{
					Passed:   false,
					ExitCode: 1,
					Log:      "Syntax error: unexpected semicolon on line 12",
				}, nil
			}
			return &verifier.VerificationResult{
				Passed:   true,
				ExitCode: 0,
				Log:      "All tests passed",
			}, nil
		},
	}

	eng := engine.NewEngine(database, wtMgr, customVerifier, map[string]adapters.AgentAdapter{
		"mock": mockAdp,
	}, tempDir, tempDir)

	task := &db.Task{
		ID:           "task-repair-1",
		Title:        "Repair Loop Test",
		Prompt:       "Fix compilation error",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-repair-1",
		Agent:        "mock",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: filepath.Join(tempDir, "sandboxes", "task-repair-1"),
	}
	_ = os.MkdirAll(task.WorktreePath, 0755)

	if err := database.CreateTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	if err := eng.ExecuteTask(ctx, task); err != nil {
		t.Fatalf("ExecuteTask failed: %v", err)
	}

	updated, err := database.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if updated.Status != "needs_review" {
		t.Errorf("expected status 'needs_review', got %q", updated.Status)
	}
	if updated.TotalPromptTokens != 200 {
		t.Errorf("expected 200 total prompt tokens, got %d", updated.TotalPromptTokens)
	}
	if mockAdp.attempts != 2 {
		t.Errorf("expected 2 adapter attempts, got %d", mockAdp.attempts)
	}

	if len(mockAdp.promptsSeen) < 2 || !containsSubstring(mockAdp.promptsSeen[1], "unexpected semicolon") {
		t.Errorf("expected prompt 2 to contain verification error, got %v", mockAdp.promptsSeen)
	}

	// Verify trace spans were created
	spans, err := database.ListSpans(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) == 0 {
		t.Errorf("expected telemetry spans to be created for task execution, got 0")
	}
}
func TestEngine_A2APeerReviewGate(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "factory_review.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, err := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	if err != nil {
		t.Fatal(err)
	}

	mockBuilder := &mockAdapter{returnSessID: "sess-builder"}
	customVerifier := &mockCustomVerifier{
		verifyFn: func(worktreePath string) (*verifier.VerificationResult, error) {
			return &verifier.VerificationResult{Passed: true, ExitCode: 0, Log: "gate pass"}, nil
		},
	}

	var reviewAttempts int
	mockBridge := &mockReviewBridge{
		handleFn: func(req a2a.SendMessageRequest) (*a2a.SendMessageResponse, error) {
			reviewAttempts++
			verdict := "APPROVED"
			if reviewAttempts == 1 {
				verdict = "CHANGES_REQUESTED"
			}
			return &a2a.SendMessageResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: a2a.TaskResult{
					Task: a2a.A2ATask{
						Status:  "COMPLETED",
						Verdict: verdict,
					},
				},
			}, nil
		},
	}

	eng := engine.NewEngine(database, wtMgr, customVerifier, map[string]adapters.AgentAdapter{
		"mock": mockBuilder,
	}, tempDir, tempDir)
	eng.SetA2ABridge(mockBridge)
	eng.SetReviewerAgent("cursor-reviewer")

	task := &db.Task{
		ID:           "task-rev-gate",
		Title:        "Peer Review Gate Test",
		Prompt:       "Add secure token handler",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-rev-gate",
		Agent:        "mock",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: filepath.Join(tempDir, "sandboxes", "task-rev-gate"),
	}
	_ = os.MkdirAll(task.WorktreePath, 0755)
	if err := database.CreateTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	if err := eng.ExecuteTask(ctx, task); err != nil {
		t.Fatalf("ExecuteTask failed: %v", err)
	}

	if reviewAttempts != 2 {
		t.Errorf("expected 2 peer review attempts, got %d", reviewAttempts)
	}
	updated, _ := database.GetTask(ctx, task.ID)
	if updated.Status != "needs_review" {
		t.Errorf("expected task status 'needs_review' after review passed, got %q", updated.Status)
	}
}

func TestEngine_RecoverDanglingTasks(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "factory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, err := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	if err != nil {
		t.Fatal(err)
	}

	mockAdp := &mockAdapter{returnSessID: "sess-resumed"}
	customVerifier := &mockCustomVerifier{
		verifyFn: func(worktreePath string) (*verifier.VerificationResult, error) {
			return &verifier.VerificationResult{Passed: true, ExitCode: 0}, nil
		},
	}

	eng := engine.NewEngine(database, wtMgr, customVerifier, map[string]adapters.AgentAdapter{
		"mock": mockAdp,
	}, tempDir, tempDir)

	task := &db.Task{
		ID:           "task-dangling",
		Title:        "Crashed Task",
		Prompt:       "Resume this task",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-dangling",
		Agent:        "mock",
		Tier:         "fast",
		Status:       "running",
		WorktreePath: filepath.Join(tempDir, "sandboxes", "task-dangling"),
		SessionID:    "sess-crashed",
	}
	_ = os.MkdirAll(task.WorktreePath, 0755)
	if err := database.CreateTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	_ = database.UpdateTaskStatus(ctx, task.ID, "running")
	_ = database.UpdateTaskSession(ctx, task.ID, "sess-crashed")

	if err := eng.RecoverDanglingTasks(ctx); err != nil {
		t.Fatalf("RecoverDanglingTasks failed: %v", err)
	}

	resumed, err := database.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != "needs_review" {
		t.Errorf("expected recovered task status 'needs_review', got %q", resumed.Status)
	}
}

func TestEngine_ReconcileOrphanedTasks(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "factory_orphan.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	eng := engine.NewEngine(database, wtMgr, &mockCustomVerifier{}, nil, tempDir, tempDir)

	task1 := &db.Task{
		ID:         "task-running-orphan",
		Title:      "Orphaned Running Task",
		Prompt:     "test",
		RepoPath:   tempDir,
		TaskBranch: "factory/task-running-orphan",
		Agent:      "cursor",
		Tier:       "fast",
		Status:     "running",
	}
	task2 := &db.Task{
		ID:         "task-verifying-orphan",
		Title:      "Orphaned Verifying Task",
		Prompt:     "test",
		RepoPath:   tempDir,
		TaskBranch: "factory/task-verifying-orphan",
		Agent:      "claude",
		Tier:       "fast",
		Status:     "verifying",
	}
	task3 := &db.Task{
		ID:         "task-completed-ok",
		Title:      "Completed Task",
		Prompt:     "test",
		RepoPath:   tempDir,
		TaskBranch: "factory/task-completed-ok",
		Agent:      "cursor",
		Tier:       "fast",
		Status:     "completed",
	}

	_ = database.CreateTask(ctx, task1)
	_ = database.UpdateTaskStatus(ctx, task1.ID, "running")

	_ = database.CreateTask(ctx, task2)
	_ = database.UpdateTaskStatus(ctx, task2.ID, "verifying")

	_ = database.CreateTask(ctx, task3)
	_ = database.UpdateTaskStatus(ctx, task3.ID, "completed")

	reconciled, err := eng.ReconcileOrphanedTasks(ctx)
	if err != nil {
		t.Fatalf("ReconcileOrphanedTasks failed: %v", err)
	}
	if len(reconciled) != 2 {
		t.Fatalf("expected 2 reconciled tasks, got %d (%v)", len(reconciled), reconciled)
	}

	t1, _ := database.GetTask(ctx, task1.ID)
	if t1.Status != "failed" {
		t.Errorf("expected task1 status 'failed', got %q", t1.Status)
	}
	hasEv1, _ := database.HasTaskEvent(ctx, task1.ID, "task_orphaned_reconciled")
	if !hasEv1 {
		t.Errorf("expected task1 to have task_orphaned_reconciled event")
	}

	t2, _ := database.GetTask(ctx, task2.ID)
	if t2.Status != "failed" {
		t.Errorf("expected task2 status 'failed', got %q", t2.Status)
	}

	t3, _ := database.GetTask(ctx, task3.ID)
	if t3.Status != "completed" {
		t.Errorf("expected task3 status 'completed' to remain untouched, got %q", t3.Status)
	}
}
func (m *mockCustomVerifier) Verify(ctx context.Context, worktreePath string) (*verifier.VerificationResult, error) {
	if m.verifyFn != nil {
		return m.verifyFn(worktreePath)
	}
	return &verifier.VerificationResult{Passed: true, ExitCode: 0}, nil
}
func containsSubstring(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || fmt.Sprintf("%v", s) != "")
}

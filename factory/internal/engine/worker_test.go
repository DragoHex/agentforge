package engine_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

type failAdapter struct{}

func (f *failAdapter) Name() string { return "fail" }
func (f *failAdapter) Execute(ctx context.Context, cfg adapters.RunConfig) (adapters.ExecutionResult, error) {
	return adapters.ExecutionResult{ExitCode: 1}, nil
}

type mockFailVerifier struct{}

func (m *mockFailVerifier) Verify(ctx context.Context, worktreePath string) (*verifier.VerificationResult, error) {
	return &verifier.VerificationResult{Passed: false, ExitCode: 1, Log: "FAIL"}, nil
}
func (m *mockFailVerifier) CheckAndRebase(ctx context.Context, worktreePath, baseBranch string) (bool, error) {
	return false, nil
}

func TestEngine_AutoRetry_Under3Retries(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "retry_engine.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := &mockFailVerifier{}
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{
		"fail": &failAdapter{},
	}, tempDir, tempDir)

	task := &db.Task{
		ID:           "task-failing-1",
		Title:        "Failing Task",
		Prompt:       "Fail",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-failing-1",
		Agent:        "fail",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: tempDir,
		RetryCount:   0,
	}
	_ = database.CreateTask(ctx, task)

	// Attempt 1: Should fail strikes, increment retry_count to 1, reset status to 'pending'
	_ = eng.ExecuteTask(ctx, task)

	updated, err := database.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.RetryCount != 1 {
		t.Errorf("expected RetryCount 1 after first failure, got %d", updated.RetryCount)
	}
	if updated.Status != "pending" {
		t.Errorf("expected status 'pending' for scheduled auto-retry, got %q", updated.Status)
	}
}

func TestEngine_AutoRetry_Max3Reached_BlocksDependents(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "retry_deps_engine.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := &mockFailVerifier{}
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{
		"fail": &failAdapter{},
	}, tempDir, tempDir)

	parentTask := &db.Task{
		ID:           "parent-fail",
		Title:        "Parent Task",
		Prompt:       "Fail",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/parent-fail",
		Agent:        "fail",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: tempDir,
		RetryCount:   3, // already 3 retries!
	}
	_ = database.CreateTask(ctx, parentTask)

	childTask := &db.Task{
		ID:           "child-pending",
		ParentTaskID: parentTask.ID,
		Title:        "Child Task",
		Prompt:       "Waiting",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/child-pending",
		Agent:        "fail",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: tempDir,
	}
	_ = database.CreateTask(ctx, childTask)

	// Execute parent: retries >= 3 AND has pending dependent -> should set 'needs_review'
	_ = eng.ExecuteTask(ctx, parentTask)

	updated, err := database.GetTask(ctx, parentTask.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != "needs_review" {
		t.Errorf("expected 'needs_review' for parent blocking dependents after 3 retries, got %q", updated.Status)
	}
}

func TestEngine_AutoRetry_Max3Reached_NoDependents_MarksFailed(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "retry_nodeps_engine.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := &mockFailVerifier{}
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{
		"fail": &failAdapter{},
	}, tempDir, tempDir)

	soloTask := &db.Task{
		ID:           "solo-fail",
		Title:        "Solo Task",
		Prompt:       "Fail",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/solo-fail",
		Agent:        "fail",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: tempDir,
		RetryCount:   3, // already 3 retries, no dependents!
	}
	_ = database.CreateTask(ctx, soloTask)

	_ = eng.ExecuteTask(ctx, soloTask)

	updated, err := database.GetTask(ctx, soloTask.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != "failed" {
		t.Errorf("expected 'failed' for task with no dependents after 3 retries, got %q", updated.Status)
	}
}

func TestWorkerPool_ExecutesPendingTasks(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tempDir := t.TempDir()
	database, err := db.Open(filepath.Join(tempDir, "worker_pool.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := &mockFailVerifier{}
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{
		"fail": &failAdapter{},
	}, tempDir, tempDir)

	t1 := &db.Task{
		ID:           "t-pool-1",
		Title:        "Task 1",
		Prompt:       "p1",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/t-pool-1",
		Agent:        "fail",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: tempDir,
	}
	_ = database.CreateTask(ctx, t1)

	pool := engine.NewWorkerPool(database, eng, 2)
	pool.SetPollInterval(50 * time.Millisecond)

	go pool.Start(ctx)

	// Wait for task to be processed
	var status string
	for i := 0; i < 30; i++ {
		time.Sleep(100 * time.Millisecond)
		task, err := database.GetTask(ctx, t1.ID)
		if err == nil && task.RetryCount > 0 {
			status = task.Status
			break
		}
	}

	pool.Stop()

	if status == "" {
		t.Fatal("timed out waiting for worker pool to process pending task")
	}
}

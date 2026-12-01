package engine_test

import (
	"context"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/a2a"
	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

type tokenTrackingMockAdapter struct {
	promptTokens     int
	completionTokens int
	costUSD          float64
}

func (m *tokenTrackingMockAdapter) Name() string { return "token-mock" }
func (m *tokenTrackingMockAdapter) Execute(ctx context.Context, cfg adapters.RunConfig) (adapters.ExecutionResult, error) {
	if cfg.LogWriter != nil {
		_, _ = cfg.LogWriter.Write([]byte("No findings. Done.\n"))
	}
	return adapters.ExecutionResult{
		ExitCode:         0,
		PromptTokens:     m.promptTokens,
		CompletionTokens: m.completionTokens,
		CostUSD:          m.costUSD,
	}, nil
}

type alwaysPassVerifier struct{}

func (v *alwaysPassVerifier) Verify(ctx context.Context, worktreePath string) (*verifier.VerificationResult, error) {
	return &verifier.VerificationResult{Passed: true, ExitCode: 0, Log: "PASS"}, nil
}
func (v *alwaysPassVerifier) CheckAndRebase(ctx context.Context, worktreePath, baseBranch string) (bool, error) {
	return false, nil
}

func TestEngine_FullLifecycleTokenAccumulation(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "token_acc_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := &alwaysPassVerifier{}

	adapter := &tokenTrackingMockAdapter{
		promptTokens:     1000,
		completionTokens: 200,
		costUSD:          0.005,
	}

	adapterMap := map[string]adapters.AgentAdapter{
		"token-mock": adapter,
	}

	bridge := a2a.NewBridge(database, adapterMap)
	eng := engine.NewEngine(database, wtMgr, v, adapterMap, tempDir, tempDir)
	eng.SetA2ABridge(bridge)
	eng.SetReviewerAgent("token-mock")
	eng.SetEGMEnabled(true)

	task := &db.Task{
		ID:           "task-tokens-1",
		Title:        "Token Accumulation Test",
		Prompt:       "Build a verified service",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-tokens-1",
		Agent:        "token-mock",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: tempDir,
	}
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

	// Drafter (1 call) + Goldfish (4 calls) + Coder Turn 1 (1 call) + A2A Review (1 call) = 7 calls
	// Each call had 1000 prompt tokens, 200 completion tokens, $0.005 cost
	// Minimum expected prompt tokens = 1000 * 7 = 7000
	t.Logf("Final tokens: %d prompt, %d completion, $%.4f cost",
		updated.TotalPromptTokens, updated.TotalCompletionTokens, updated.TotalCostUSD)

	if updated.TotalPromptTokens < 6000 {
		t.Errorf("expected at least 6000 cumulative prompt tokens across all lifecycle phases, got %d", updated.TotalPromptTokens)
	}
	if updated.TotalCompletionTokens < 1200 {
		t.Errorf("expected at least 1200 cumulative completion tokens across all lifecycle phases, got %d", updated.TotalCompletionTokens)
	}
	if updated.TotalCostUSD < 0.030 {
		t.Errorf("expected at least $0.030 cumulative cost across all lifecycle phases, got $%.4f", updated.TotalCostUSD)
	}
}

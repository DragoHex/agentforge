package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

func TestEngine_PromptPrimingWithFTSAndLeanCtx(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "priming_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	customVerifier := &mockCustomVerifier{
		verifyFn: func(path string) (*verifier.VerificationResult, error) {
			return &verifier.VerificationResult{Passed: true, ExitCode: 0}, nil
		},
	}

	// Pre-populate FTS5 knowledge store with matching skill
	_ = database.IndexKnowledgeItem(ctx, &db.KnowledgeItem{
		ItemID:   "skill-auth-ttl",
		ItemType: "skill",
		Title:    "Procedure to debug JWT Token Expiration",
		Triggers: "jwt ttl expiration auth token",
		Content:  "Always check token expiration claim and apply 60s clock skew.",
	})

	mockAdp := &mockAdapter{returnSessID: "sess-prime"}
	eng := engine.NewEngine(database, wtMgr, customVerifier, map[string]adapters.AgentAdapter{
		"mock": mockAdp,
	}, tempDir, tempDir)

	task := &db.Task{
		ID:           "task-prime-1",
		Title:        "Fix Token Expiration",
		Prompt:       "Please fix token expiration and jwt auth check",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-prime-1",
		Agent:        "mock",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: filepath.Join(tempDir, "sandboxes", "task-prime-1"),
	}
	_ = os.MkdirAll(task.WorktreePath, 0755)

	err = eng.ExecuteTask(ctx, task)
	if err != nil {
		t.Fatalf("ExecuteTask failed: %v", err)
	}

	if len(mockAdp.promptsSeen) == 0 {
		t.Fatal("expected adapter to receive prompt")
	}

	firstPrompt := mockAdp.promptsSeen[0]

	// 1. Must contain learned skill from FTS5
	if !strings.Contains(firstPrompt, "Procedure to debug JWT Token Expiration") {
		t.Errorf("expected prompt to contain primed FTS skill, got:\n%s", firstPrompt)
	}

	// 2. Must contain lean-ctx hints
	if !strings.Contains(firstPrompt, "ctx_callgraph") || !strings.Contains(firstPrompt, "ctx_impact") {
		t.Errorf("expected prompt to contain lean-ctx tool hints, got:\n%s", firstPrompt)
	}

	// 3. Must contain original user prompt
	if !strings.Contains(firstPrompt, "Please fix token expiration and jwt auth check") {
		t.Errorf("expected prompt to contain original prompt, got:\n%s", firstPrompt)
	}
}

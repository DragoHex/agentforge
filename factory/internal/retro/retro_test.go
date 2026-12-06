package retro_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentforge/factory/internal/db"
	"agentforge/factory/internal/retro"
	"agentforge/factory/internal/telemetry"
)

type mockSidekickClient struct {
	response   string
	err        error
	lastPrompt string
}

func (m *mockSidekickClient) Complete(ctx context.Context, prompt string) (string, error) {
	m.lastPrompt = prompt
	return m.response, m.err
}

func TestRetroWorker_FrictionMinesInvariant(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "retro_test.db")
	factoryDir := filepath.Join(tempDir, ".factory")
	_ = os.MkdirAll(factoryDir, 0755)

	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	taskID := "task-friction-1"
	task := &db.Task{
		ID:     taskID,
		Title:  "Fix Token Expiration",
		Prompt: "Update token expiration logic",
		Status: "needs_review",
	}
	_ = database.CreateTask(ctx, task)

	now := time.Now().UnixNano()
	// Insert failed span followed by successful span (friction)
	_ = database.CreateSpan(ctx, &db.Span{
		SpanID:        "span-err",
		TraceID:       taskID,
		Name:          "gate.verify",
		SpanKind:      telemetry.SpanKindChain,
		StatusCode:    telemetry.StatusError,
		StatusMessage: "TestTokenExpire failed: token expired early",
		StartTimeNS:   now,
		EndTimeNS:     now + 1000,
	})
	_ = database.CreateSpan(ctx, &db.Span{
		SpanID:      "span-fix",
		TraceID:     taskID,
		Name:        "agent.turn.2",
		SpanKind:    telemetry.SpanKindAgent,
		StatusCode:  telemetry.StatusOK,
		StartTimeNS: now + 2000,
		EndTimeNS:   now + 3000,
	})

	mockLLM := &mockSidekickClient{
		response: `TYPE: INVARIANT
INVARIANT: Always add 60-second clock skew buffer when validating token expiration claims.`,
	}

	worker := retro.NewRetrospectiveWorker(database, mockLLM, factoryDir)
	err = worker.ProcessTaskRun(ctx, task, 2)
	if err != nil {
		t.Fatalf("ProcessTaskRun failed: %v", err)
	}

	// 1. Verify memory.md updated
	memoryFile := filepath.Join(factoryDir, "memory.md")
	content, err := os.ReadFile(memoryFile)
	if err != nil {
		t.Fatalf("failed to read memory.md: %v", err)
	}
	if !strings.Contains(string(content), "clock skew buffer") {
		t.Errorf("expected memory.md to contain rule, got:\n%s", string(content))
	}

	// 2. Verify FTS5 indexed the new invariant
	results, err := database.SearchKnowledge(ctx, "skew OR token", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Error("expected FTS5 to find newly learned invariant")
	}
}

func TestRetroWorker_FrictionMinesProceduralSkill(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "retro_skill_test.db")
	factoryDir := filepath.Join(tempDir, ".factory")
	_ = os.MkdirAll(factoryDir, 0755)

	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	taskID := "task-friction-2"
	task := &db.Task{
		ID:     taskID,
		Title:  "Debug Goroutine Leak",
		Prompt: "Investigate hanging test runner",
		Status: "needs_review",
	}
	_ = database.CreateTask(ctx, task)

	now := time.Now().UnixNano()
	_ = database.CreateSpan(ctx, &db.Span{
		SpanID:        "span-err-2",
		TraceID:       taskID,
		Name:          "gate.verify",
		SpanKind:      telemetry.SpanKindChain,
		StatusCode:    telemetry.StatusError,
		StatusMessage: "goleak: Found unexpected goroutines",
		StartTimeNS:   now,
		EndTimeNS:     now + 1000,
	})

	mockLLM := &mockSidekickClient{
		response: `TYPE: SKILL
NAME: fix-goleak-listener
DESCRIPTION: Procedure to diagnose and fix hanging listener goroutines
TRIGGERS: goleak goroutine leak listener context done
CONTENT:
# Fix Goleak Listener
1. Inject goleak.VerifyNone(t) into test.
2. Select on ctx.Done() in all background workers.`,
	}

	worker := retro.NewRetrospectiveWorker(database, mockLLM, factoryDir)
	err = worker.ProcessTaskRun(ctx, task, 2)
	if err != nil {
		t.Fatalf("ProcessTaskRun failed: %v", err)
	}

	// Verify skill created at .factory/skills/fix-goleak-listener/SKILL.md
	skillFile := filepath.Join(factoryDir, "skills", "fix-goleak-listener", "SKILL.md")
	data, err := os.ReadFile(skillFile)
	if err != nil {
		t.Fatalf("failed to read created SKILL.md: %v", err)
	}
	if !strings.Contains(string(data), "Fix Goleak Listener") {
		t.Errorf("unexpected skill content:\n%s", string(data))
	}

	// Verify FTS5 indexed the new skill
	results, err := database.SearchKnowledge(ctx, "goleak", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 || results[0].ItemID != "fix-goleak-listener" {
		t.Errorf("expected FTS5 to find 'fix-goleak-listener', got %+v", results)
	}
}

func TestRetroWorker_CleanPassSavesTrajectory(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "retro_clean_test.db")
	factoryDir := filepath.Join(tempDir, ".factory")
	_ = os.MkdirAll(factoryDir, 0755)

	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	taskID := "task-clean-1"
	task := &db.Task{
		ID:     taskID,
		Title:  "Clean Math Add",
		Prompt: "Implement math.Add",
		Status: "needs_review",
	}
	_ = database.CreateTask(ctx, task)

	now := time.Now().UnixNano()
	_ = database.CreateSpan(ctx, &db.Span{
		SpanID:      "span-pass-1",
		TraceID:     taskID,
		Name:        "task.execute",
		SpanKind:    telemetry.SpanKindInternal,
		StatusCode:  telemetry.StatusOK,
		StartTimeNS: now,
		EndTimeNS:   now + 1000,
	})

	mockLLM := &mockSidekickClient{}
	worker := retro.NewRetrospectiveWorker(database, mockLLM, factoryDir)

	// Clean pass: attempts = 1
	err = worker.ProcessTaskRun(ctx, task, 1)
	if err != nil {
		t.Fatalf("ProcessTaskRun failed: %v", err)
	}

	// Sidekick LLM should NOT have been called
	if mockLLM.lastPrompt != "" {
		t.Errorf("clean pass should not call sidekick LLM, called with: %s", mockLLM.lastPrompt)
	}

	// Trajectory file should be generated
	trajFile := filepath.Join(factoryDir, "trajectories", taskID+".jsonl")
	if _, err := os.Stat(trajFile); err != nil {
		t.Errorf("expected trajectory file %q to exist: %v", trajFile, err)
	}
}

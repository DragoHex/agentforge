package db_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"agentforge/factory/internal/db"
)

func TestDB_InitializationAndWAL(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_factory.db")

	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer database.Close()

	// Verify WAL mode
	var journalMode string
	err = database.QueryRow("PRAGMA journal_mode;").Scan(&journalMode)
	if err != nil {
		t.Fatalf("failed to query journal mode: %v", err)
	}
	if journalMode != "wal" {
		t.Errorf("expected journal mode 'wal', got %q", journalMode)
	}
}

func TestDB_TaskLifecycleAndDanglingQuery(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_factory.db")

	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer database.Close()

	task := &db.Task{
		ID:           "task-101",
		Title:        "Test Task",
		Prompt:       "Fix bug in auth",
		SpecPath:     "specs/auth.md",
		RepoPath:     "/tmp/repo",
		BaseBranch:   "main",
		TaskBranch:   "factory/task-101",
		Agent:        "claude",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: "/tmp/sandboxes/task-101",
	}

	if err := database.CreateTask(ctx, task); err != nil {
		t.Fatalf("CreateTask failed: %v", err)
	}

	got, err := database.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetTask failed: %v", err)
	}
	if got.Title != task.Title || got.Status != "pending" {
		t.Errorf("task mismatch: got %+v", got)
	}

	// Transition to running
	if err := database.UpdateTaskStatus(ctx, task.ID, "running"); err != nil {
		t.Fatalf("UpdateTaskStatus failed: %v", err)
	}
	if err := database.UpdateTaskSession(ctx, task.ID, "sess-12345"); err != nil {
		t.Fatalf("UpdateTaskSession failed: %v", err)
	}

	// Dangling tasks check should find this running task
	dangling, err := database.GetDanglingTasks(ctx)
	if err != nil {
		t.Fatalf("GetDanglingTasks failed: %v", err)
	}
	if len(dangling) != 1 || dangling[0].ID != task.ID || dangling[0].SessionID != "sess-12345" {
		t.Errorf("expected 1 dangling task with session ID, got %+v", dangling)
	}

	// Record a run
	run := &db.TaskRun{
		ID:            "run-1",
		TaskID:        task.ID,
		AttemptNumber: 1,
		SessionID:     "sess-12345",
	}
	if err := database.CreateTaskRun(ctx, run); err != nil {
		t.Fatalf("CreateTaskRun failed: %v", err)
	}

	// Complete run with metrics
	err = database.CompleteTaskRun(ctx, run.ID, 0, 1000, 200, 500, 0.05, 0, "All tests passed", "stdout log")
	if err != nil {
		t.Fatalf("CompleteTaskRun failed: %v", err)
	}

	// Update task cumulative totals
	if err := database.UpdateTaskTotals(ctx, task.ID, 1000, 200, 0.05); err != nil {
		t.Fatalf("UpdateTaskTotals failed: %v", err)
	}

	// Transition to completed
	if err := database.UpdateTaskStatus(ctx, task.ID, "completed"); err != nil {
		t.Fatalf("UpdateTaskStatus failed: %v", err)
	}

	// Dangling should now be empty
	danglingAfter, err := database.GetDanglingTasks(ctx)
	if err != nil {
		t.Fatalf("GetDanglingTasks failed: %v", err)
	}
	if len(danglingAfter) != 0 {
		t.Errorf("expected 0 dangling tasks after completion, got %d", len(danglingAfter))
	}

	// Log event
	err = database.LogEvent(ctx, task.ID, "gate_passed", map[string]any{"time": time.Now().Unix()})
	if err != nil {
		t.Fatalf("LogEvent failed: %v", err)
	}
}

func TestDB_SpansAndA2AMessages(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_spans_a2a.db")

	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer database.Close()

	// 1. Test parent task and delegated child task
	parentTask := &db.Task{
		ID:         "task-parent",
		Title:      "Parent Feature",
		Prompt:     "Implement login and CSS",
		RepoPath:   "/tmp/repo",
		BaseBranch: "main",
		TaskBranch: "factory/task-parent",
		Agent:      "claude",
		Tier:       "frontier",
		Status:     "running",
	}
	if err := database.CreateTask(ctx, parentTask); err != nil {
		t.Fatalf("CreateTask parent failed: %v", err)
	}

	childTask := &db.Task{
		ID:           "task-child",
		ParentTaskID: "task-parent",
		DelegatedBy:  "claude-builder",
		Title:        "CSS Polish Subtask",
		Prompt:       "Polish CSS styles",
		RepoPath:     "/tmp/repo",
		BaseBranch:   "main",
		TaskBranch:   "factory/task-child",
		Agent:        "cursor",
		Tier:         "fast",
		Status:       "pending",
	}
	if err := database.CreateTask(ctx, childTask); err != nil {
		t.Fatalf("CreateTask child failed: %v", err)
	}

	gotChild, err := database.GetTask(ctx, childTask.ID)
	if err != nil {
		t.Fatalf("GetTask child failed: %v", err)
	}
	if gotChild.ParentTaskID != "task-parent" || gotChild.DelegatedBy != "claude-builder" {
		t.Errorf("child task delegation fields mismatch: got ParentTaskID=%q, DelegatedBy=%q", gotChild.ParentTaskID, gotChild.DelegatedBy)
	}

	// 2. Test Spans CRUD
	now := time.Now().UnixNano()
	rootSpan := &db.Span{
		SpanID:      "span-root-1",
		TraceID:     parentTask.ID,
		Name:        "task.execute",
		SpanKind:    "INTERNAL",
		StatusCode:  "OK",
		StartTimeNS: now,
		EndTimeNS:   now + 1000000,
		Attributes:  map[string]any{"task_id": parentTask.ID},
		Events:      []db.SpanEvent{{Name: "started", TimestampNS: now}},
	}
	if err := database.CreateSpan(ctx, rootSpan); err != nil {
		t.Fatalf("CreateSpan root failed: %v", err)
	}

	childSpan := &db.Span{
		SpanID:       "span-child-1",
		TraceID:      parentTask.ID,
		ParentSpanID: "span-root-1",
		Name:         "agent.turn.1",
		SpanKind:     "AGENT",
		StatusCode:   "OK",
		StartTimeNS:  now + 100000,
		EndTimeNS:    now + 900000,
		Attributes:   map[string]any{"llm.model_name": "claude-3-7-sonnet"},
	}
	if err := database.CreateSpan(ctx, childSpan); err != nil {
		t.Fatalf("CreateSpan child failed: %v", err)
	}

	spans, err := database.ListSpans(ctx, parentTask.ID)
	if err != nil {
		t.Fatalf("ListSpans failed: %v", err)
	}
	if len(spans) != 2 {
		t.Fatalf("expected 2 spans, got %d", len(spans))
	}
	if spans[0].SpanID != "span-root-1" || spans[1].ParentSpanID != "span-root-1" {
		t.Errorf("unexpected span hierarchy: %+v", spans)
	}

	// 3. Test A2A messages
	msg := &db.A2AMessage{
		ID:             "a2a-msg-1",
		ContextID:      parentTask.ID,
		SenderAgent:    "claude-builder",
		RecipientAgent: "cursor-reviewer",
		Method:         "SendMessage",
		MessageType:    "review_request",
		Parts:          []map[string]any{{"type": "text", "text": "Please review this diff"}},
		Status:         "delivered",
	}
	if err := database.RecordA2AMessage(ctx, msg); err != nil {
		t.Fatalf("RecordA2AMessage failed: %v", err)
	}

	msgs, err := database.GetA2AMessages(ctx, parentTask.ID)
	if err != nil {
		t.Fatalf("GetA2AMessages failed: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("expected 1 A2A message, got %d", len(msgs))
	}
	if msgs[0].SenderAgent != "claude-builder" || msgs[0].RecipientAgent != "cursor-reviewer" {
		t.Errorf("A2A message sender/recipient mismatch: %+v", msgs[0])
	}
}

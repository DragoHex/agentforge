package telemetry_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentforge/factory/internal/db"
	"agentforge/factory/internal/telemetry"
)

func TestTrajectory_ExportAndSummary(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "traj_test.db")
	trajectoriesDir := filepath.Join(tempDir, ".factory", "trajectories")

	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	taskID := "task-success-99"
	now := time.Now().UnixNano()

	// 1. Insert spans representing a passing execution
	spans := []*db.Span{
		{
			SpanID:      "root-99",
			TraceID:     taskID,
			Name:        "task.execute",
			SpanKind:    telemetry.SpanKindInternal,
			StatusCode:  telemetry.StatusOK,
			StartTimeNS: now,
			EndTimeNS:   now + 2000000,
			Attributes:  map[string]any{"task_id": taskID, "prompt": "Implement math.Add function"},
		},
		{
			SpanID:       "turn-99",
			TraceID:      taskID,
			ParentSpanID: "root-99",
			Name:         "agent.turn.1",
			SpanKind:     telemetry.SpanKindAgent,
			StatusCode:   telemetry.StatusOK,
			StartTimeNS:  now + 100000,
			EndTimeNS:    now + 1500000,
			Attributes: map[string]any{
				telemetry.AttrLLMModelName:        "claude-3-7-sonnet",
				telemetry.AttrLLMPromptTokens:     450,
				telemetry.AttrLLMCompletionTokens: 120,
			},
		},
		{
			SpanID:       "tool-99",
			TraceID:      taskID,
			ParentSpanID: "turn-99",
			Name:         "tool.exec",
			SpanKind:     telemetry.SpanKindTool,
			StatusCode:   telemetry.StatusOK,
			StartTimeNS:  now + 200000,
			EndTimeNS:    now + 800000,
			Attributes: map[string]any{
				telemetry.AttrToolName:       "Edit pkg/math/add.go",
				telemetry.AttrToolParameters: "package math\nfunc Add(a, b int) int { return a + b }",
			},
		},
		{
			SpanID:       "gate-99",
			TraceID:      taskID,
			ParentSpanID: "root-99",
			Name:         "gate.verify",
			SpanKind:     telemetry.SpanKindChain,
			StatusCode:   telemetry.StatusOK,
			StartTimeNS:  now + 1600000,
			EndTimeNS:    now + 1900000,
			Attributes:   map[string]any{"exit_code": 0},
		},
	}

	for _, s := range spans {
		if err := database.CreateSpan(ctx, s); err != nil {
			t.Fatalf("CreateSpan failed: %v", err)
		}
	}

	exporter := telemetry.NewTrajectoryBank(database, trajectoriesDir)

	// 2. Export trajectory to JSONL file
	filePath, summaryItem, err := exporter.SaveTrajectory(ctx, taskID, "Implement math.Add function", "Add function and unit test in Go")
	if err != nil {
		t.Fatalf("SaveTrajectory failed: %v", err)
	}

	expectedPath := filepath.Join(trajectoriesDir, taskID+".jsonl")
	if filePath != expectedPath {
		t.Errorf("expected path %q, got %q", expectedPath, filePath)
	}

	// Verify file content exists and is valid JSON lines
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("failed to read trajectory file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != len(spans) {
		t.Errorf("expected %d JSON lines, got %d", len(spans), len(lines))
	}

	// 3. Verify extracted summary for FTS5 indexing
	if summaryItem == nil {
		t.Fatal("expected non-nil summaryItem")
	}
	if summaryItem.ItemID != taskID {
		t.Errorf("expected ItemID %q, got %q", taskID, summaryItem.ItemID)
	}
	if summaryItem.ItemType != "trajectory" {
		t.Errorf("expected ItemType 'trajectory', got %q", summaryItem.ItemType)
	}
	if !strings.Contains(summaryItem.Content, "math.Add") {
		t.Errorf("expected summary content to contain 'math.Add', got %q", summaryItem.Content)
	}
}

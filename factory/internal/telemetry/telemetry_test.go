package telemetry_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"agentforge/factory/internal/db"
	"agentforge/factory/internal/telemetry"
)

func TestTracer_HierarchyAndPersistence(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "telemetry_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	tracer := telemetry.NewTracer(database)

	traceID := "task-trace-1"

	// 1. Start root span
	rootSpan := tracer.StartSpan(traceID, "", "task.execute", telemetry.SpanKindInternal)
	rootSpan.SetAttribute("llm.model_name", "claude-3-7-sonnet")
	rootSpan.AddEvent("sandbox.initialized", map[string]any{"path": "/tmp/sandbox/1"})

	time.Sleep(10 * time.Millisecond)

	// 2. Start child agent turn span
	turnSpan := tracer.StartSpan(traceID, rootSpan.SpanID, "agent.turn.1", telemetry.SpanKindAgent)
	turnSpan.SetAttribute(telemetry.AttrLLMPromptTokens, 500)
	turnSpan.SetAttribute(telemetry.AttrLLMCompletionTokens, 120)
	turnSpan.SetAttribute(telemetry.AttrLLMCostUSD, 0.015)

	time.Sleep(5 * time.Millisecond)

	// 3. Start grandchild tool span
	toolSpan := tracer.StartSpan(traceID, turnSpan.SpanID, "tool.exec", telemetry.SpanKindTool)
	toolSpan.SetAttribute(telemetry.AttrToolName, "git diff")
	toolSpan.End(telemetry.StatusOK, "")

	turnSpan.End(telemetry.StatusOK, "")
	rootSpan.End(telemetry.StatusOK, "")

	// 4. Verify spans persisted in database with proper hierarchy
	spans, err := database.ListSpans(ctx, traceID)
	if err != nil {
		t.Fatalf("ListSpans failed: %v", err)
	}

	if len(spans) != 3 {
		t.Fatalf("expected 3 spans in trace, got %d", len(spans))
	}

	// Verify root span
	var foundRoot, foundTurn, foundTool *db.Span
	for _, s := range spans {
		switch s.Name {
		case "task.execute":
			foundRoot = s
		case "agent.turn.1":
			foundTurn = s
		case "tool.exec":
			foundTool = s
		}
	}

	if foundRoot == nil || foundRoot.ParentSpanID != "" {
		t.Errorf("invalid root span: %+v", foundRoot)
	}
	if foundTurn == nil || foundTurn.ParentSpanID != foundRoot.SpanID {
		t.Errorf("invalid turn span parent: %+v", foundTurn)
	}
	if foundTool == nil || foundTool.ParentSpanID != foundTurn.SpanID {
		t.Errorf("invalid tool span parent: %+v", foundTool)
	}

	// Verify attributes & timings
	if foundTool.Attributes[telemetry.AttrToolName] != "git diff" {
		t.Errorf("expected tool.name='git diff', got %v", foundTool.Attributes[telemetry.AttrToolName])
	}
	if foundTool.EndTimeNS <= foundTool.StartTimeNS {
		t.Errorf("expected EndTimeNS > StartTimeNS, got start=%d end=%d", foundTool.StartTimeNS, foundTool.EndTimeNS)
	}
	if len(foundRoot.Events) != 1 || foundRoot.Events[0].Name != "sandbox.initialized" {
		t.Errorf("expected event on root span, got %+v", foundRoot.Events)
	}
}

func TestTracer_ErrorStatus(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "telemetry_err.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	tracer := telemetry.NewTracer(database)
	span := tracer.StartSpan("trace-err", "", "gate.verify", telemetry.SpanKindChain)
	span.End(telemetry.StatusError, "Verification failed on line 42")

	spans, err := database.ListSpans(ctx, "trace-err")
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].StatusCode != "ERROR" || spans[0].StatusMessage != "Verification failed on line 42" {
		t.Errorf("expected error status recorded, got %+v", spans[0])
	}
}

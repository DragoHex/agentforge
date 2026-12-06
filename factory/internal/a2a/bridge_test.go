package a2a_test

import (
	"context"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/a2a"
	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
)

type mockReviewerAdapter struct {
	verdict string
	comment string
}

func (m *mockReviewerAdapter) Name() string { return "cursor" }
func (m *mockReviewerAdapter) Execute(ctx context.Context, cfg adapters.RunConfig) (adapters.ExecutionResult, error) {
	output := `{"type":"usage","input_tokens":300,"output_tokens":80}`
	if m.verdict == "APPROVED" {
		output += "\nVERDICT: APPROVED"
	} else {
		output += "\nVERDICT: CHANGES_REQUESTED\n" + m.comment
	}
	_, _ = cfg.LogWriter.Write([]byte(output))
	return adapters.ExecutionResult{PromptTokens: 300, CompletionTokens: 80}, nil
}

func TestBridge_PeerCodeReviewHandoff(t *testing.T) {
	tempDir := t.TempDir()
	database, err := db.Open(filepath.Join(tempDir, "bridge_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	// 1. Test when reviewer approves
	revAdapter := &mockReviewerAdapter{verdict: "APPROVED"}
	bridge := a2a.NewBridge(database, map[string]adapters.AgentAdapter{
		"cursor-reviewer": revAdapter,
	})

	req := a2a.SendMessageRequest{
		JSONRPC: "2.0",
		ID:      "rev-1",
		Method:  "SendMessage",
		Params: a2a.MessageParams{
			Sender:    "claude-builder",
			Recipient: "cursor-reviewer",
			ContextID: "task-400",
			Message: a2a.A2AMessagePayload{
				Role: "user",
				Parts: []map[string]any{
					{"type": "text", "text": "Review diff"},
					{"type": "diff", "text": "+ func Token() string { return \"ok\" }"},
				},
			},
		},
	}

	resp, err := bridge.HandleMessage(req)
	if err != nil {
		t.Fatalf("HandleMessage failed: %v", err)
	}
	if resp.Result.Task.Verdict != "APPROVED" {
		t.Errorf("expected verdict 'APPROVED', got %q", resp.Result.Task.Verdict)
	}

	// 2. Test when reviewer requests changes
	revAdapter.verdict = "CHANGES_REQUESTED"
	revAdapter.comment = "Missing unit test for Token()"

	resp2, err := bridge.HandleMessage(req)
	if err != nil {
		t.Fatalf("HandleMessage 2 failed: %v", err)
	}
	if resp2.Result.Task.Verdict != "CHANGES_REQUESTED" {
		t.Errorf("expected verdict 'CHANGES_REQUESTED', got %q", resp2.Result.Task.Verdict)
	}
}

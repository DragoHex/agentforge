package adapters_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/adapters"
)

func TestParseCursorOutput_JSON(t *testing.T) {
	rawJSON := `{"type": "init", "session_id": "cursor-sess-100"}
{"type": "message", "role": "assistant", "content": "Done"}
{"type": "usage", "input_tokens": 8500, "output_tokens": 320}
`
	res := adapters.ParseCursorOutput([]byte(rawJSON))
	if res.SessionID != "cursor-sess-100" {
		t.Errorf("expected session_id cursor-sess-100, got %q", res.SessionID)
	}
	if res.PromptTokens != 8500 {
		t.Errorf("expected 8500 prompt tokens, got %d", res.PromptTokens)
	}
	if res.CompletionTokens != 320 {
		t.Errorf("expected 320 completion tokens, got %d", res.CompletionTokens)
	}
}

func TestParseCursorOutput_CamelCaseLiveAgent(t *testing.T) {
	liveOutput := `{"type":"result","subtype":"success","is_error":false,"duration_ms":32825,"result":"Appended world to file.txt.","session_id":"5333d783-0394-44c3-98ff-d9b112162eea","usage":{"inputTokens":16691,"outputTokens":152,"cacheReadTokens":15234,"cacheWriteTokens":0}}`
	res := adapters.ParseCursorOutput([]byte(liveOutput))
	if res.SessionID != "5333d783-0394-44c3-98ff-d9b112162eea" {
		t.Errorf("expected session_id 5333d783-0394-44c3-98ff-d9b112162eea, got %q", res.SessionID)
	}
	if res.PromptTokens != 16691 {
		t.Errorf("expected 16691 prompt tokens, got %d", res.PromptTokens)
	}
	if res.CompletionTokens != 152 {
		t.Errorf("expected 152 completion tokens, got %d", res.CompletionTokens)
	}
	if res.CacheReadTokens != 15234 {
		t.Errorf("expected 15234 cache read tokens, got %d", res.CacheReadTokens)
	}
}

func TestCursorAdapter_ExecuteWithMock(t *testing.T) {
	tempDir := t.TempDir()
	mockBin := filepath.Join(tempDir, "mock-cursor.sh")

	script := `#!/bin/sh
has_force=0
has_trust=0
for arg in "$@"; do
    if [ "$arg" = "--force" ]; then has_force=1; fi
    if [ "$arg" = "--trust" ]; then has_trust=1; fi
done
if [ "$has_force" -ne 1 ] || [ "$has_trust" -ne 1 ]; then
    echo "ERROR: missing --force or --trust" >&2
    exit 1
fi
echo '{"type":"result","session_id":"cur-sess-42","usage":{"inputTokens":1200,"outputTokens":400}}'
exit 0
`
	if err := os.WriteFile(mockBin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	adapter := adapters.NewCursorAdapter(mockBin)
	cfg := adapters.RunConfig{
		TaskID:       "task-cursor-1",
		Prompt:       "Refactor auth logic",
		WorktreePath: tempDir,
		Tier:         "frontier",
		LogWriter:    io.Discard,
	}

	res, err := adapter.Execute(context.Background(), cfg)
	if err != nil {
		t.Fatalf("adapter.Execute failed: %v", err)
	}
	if res.ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", res.ExitCode)
	}
	if res.SessionID != "cur-sess-42" {
		t.Errorf("expected session ID cur-sess-42, got %q", res.SessionID)
	}
	if res.PromptTokens != 1200 || res.CompletionTokens != 400 {
		t.Errorf("token count mismatch: prompt=%d, compl=%d", res.PromptTokens, res.CompletionTokens)
	}
}

func TestParseAgyOutput_AnalyticsBlock(t *testing.T) {
	stdout := `Some reasoning output from agy...
Commit 38f921a applied.
Tokens: 12.4k sent, 850 received. Cost: $0.0032
`
	res := adapters.ParseAgyOutput([]byte(stdout))
	if res.PromptTokens != 12400 {
		t.Errorf("expected 12400 prompt tokens, got %d", res.PromptTokens)
	}
	if res.CompletionTokens != 850 {
		t.Errorf("expected 850 completion tokens, got %d", res.CompletionTokens)
	}
	if res.CostUSD != 0.0032 {
		t.Errorf("expected cost 0.0032, got %f", res.CostUSD)
	}
}

func TestAgyAdapter_ExecuteWithMock(t *testing.T) {
	tempDir := t.TempDir()
	mockBin := filepath.Join(tempDir, "mock-agy.sh")

	script := `#!/bin/sh
echo "Applying edits to token.go..."
echo "Tokens: 500 sent, 150 received. Cost: $0.0015"
exit 0
`
	if err := os.WriteFile(mockBin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	adapter := adapters.NewAgyAdapter(mockBin)
	cfg := adapters.RunConfig{
		TaskID:       "task-agy-1",
		Prompt:       "Add TTL constants",
		WorktreePath: tempDir,
		Tier:         "fast",
		LogWriter:    io.Discard,
	}

	res, err := adapter.Execute(context.Background(), cfg)
	if err != nil {
		t.Fatalf("adapter.Execute failed: %v", err)
	}
	if res.ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", res.ExitCode)
	}
	if res.PromptTokens != 500 || res.CompletionTokens != 150 {
		t.Errorf("expected 500/150 tokens, got %d/%d", res.PromptTokens, res.CompletionTokens)
	}
}

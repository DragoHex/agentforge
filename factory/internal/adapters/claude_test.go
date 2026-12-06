package adapters_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/adapters"
)

func TestParseOutput_FullJSON(t *testing.T) {
	rawJSON := `{
  "type": "result",
  "session_id": "3f2a8c14-5b6d-4e9f-8a12-123456789abc",
  "total_cost_usd": 0.0425,
  "usage": {
    "input_tokens": 12500,
    "output_tokens": 820,
    "cache_read_input_tokens": 9400
  }
}`

	res := adapters.ParseClaudeOutput([]byte(rawJSON))
	if res.SessionID != "3f2a8c14-5b6d-4e9f-8a12-123456789abc" {
		t.Errorf("expected session_id 3f2a8c14-5b6d-4e9f-8a12-123456789abc, got %q", res.SessionID)
	}
	if res.PromptTokens != 12500 {
		t.Errorf("expected prompt tokens 12500, got %d", res.PromptTokens)
	}
	if res.CompletionTokens != 820 {
		t.Errorf("expected completion tokens 820, got %d", res.CompletionTokens)
	}
	if res.CacheReadTokens != 9400 {
		t.Errorf("expected cache read tokens 9400, got %d", res.CacheReadTokens)
	}
	if res.CostUSD != 0.0425 {
		t.Errorf("expected cost 0.0425, got %f", res.CostUSD)
	}
}

func TestParseOutput_TruncatedJSON_RegexFallback(t *testing.T) {
	truncated := `Some debug log before json...
{
  "type": "result",
  "session_id": "crashed-sess-999",
  "total_cost_usd": 0.015,
  "usage": {
    "input_tokens": 4200,
    "output_tokens": 150
`

	res := adapters.ParseClaudeOutput([]byte(truncated))
	if res.SessionID != "crashed-sess-999" {
		t.Errorf("regex fallback failed to extract session_id, got %q", res.SessionID)
	}
	if res.CostUSD != 0.015 {
		t.Errorf("regex fallback failed to extract cost, got %f", res.CostUSD)
	}
	if res.PromptTokens != 4200 {
		t.Errorf("regex fallback failed to extract prompt tokens, got %d", res.PromptTokens)
	}
	if res.CompletionTokens != 150 {
		t.Errorf("regex fallback failed to extract completion tokens, got %d", res.CompletionTokens)
	}
}

func TestClaudeAdapter_ExecuteWithMockScript(t *testing.T) {
	tempDir := t.TempDir()
	mockBin := filepath.Join(tempDir, "mock-claude.sh")

	script := `#!/bin/sh
if [ -n "$LEAKED_SECRET" ]; then
    echo "ERROR: LEAKED_SECRET found in environment!" >&2
    exit 99
fi
echo '{"session_id":"mock-sess-1","total_cost_usd":0.01,"usage":{"input_tokens":100,"output_tokens":50,"cache_read_input_tokens":0}}'
exit 0
`
	if err := os.WriteFile(mockBin, []byte(script), 0755); err != nil {
		t.Fatalf("failed to write mock script: %v", err)
	}

	adapter := adapters.NewClaudeAdapter(mockBin)

	t.Setenv("LEAKED_SECRET", "super-secret-value")
	t.Setenv("ANTHROPIC_API_KEY", "test-key")

	cfg := adapters.RunConfig{
		TaskID:       "task-mock",
		Prompt:       "hello",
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
	if res.SessionID != "mock-sess-1" {
		t.Errorf("expected session_id mock-sess-1, got %q", res.SessionID)
	}
}

func TestClaudeAdapter_ResumeFlag(t *testing.T) {
	tempDir := t.TempDir()
	mockBin := filepath.Join(tempDir, "mock-resume.sh")

	script := `#!/bin/sh
has_resume=0
for arg in "$@"; do
    if [ "$arg" = "--resume" ]; then
        has_resume=1
    fi
done
if [ "$has_resume" -ne 1 ]; then
    echo "ERROR: --resume missing" >&2
    exit 1
fi
echo '{"session_id":"resumed-sess-2","total_cost_usd":0.02,"usage":{"input_tokens":200,"output_tokens":80}}'
exit 0
`
	if err := os.WriteFile(mockBin, []byte(script), 0755); err != nil {
		t.Fatalf("failed to write mock resume script: %v", err)
	}

	adapter := adapters.NewClaudeAdapter(mockBin)
	cfg := adapters.RunConfig{
		TaskID:          "task-resume",
		Prompt:          "continue",
		WorktreePath:    tempDir,
		ResumeSessionID: "prev-session-123",
		LogWriter:       io.Discard,
	}

	res, err := adapter.Execute(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if res.ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", res.ExitCode)
	}
	if res.SessionID != "resumed-sess-2" {
		t.Errorf("expected resumed session ID, got %q", res.SessionID)
	}
}

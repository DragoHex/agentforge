package adapters_test

import (
	"math"
	"testing"

	"agentforge/factory/internal/adapters"
)

func TestPricing_GeminiFlashModels_AccurateCost(t *testing.T) {
	// 1. Gemini 3.8 Flash High
	// 1,000,000 prompt tokens = $0.15
	// 1,000,000 completion tokens = $0.60
	// 1,000,000 cache read tokens = $0.0375
	costHigh := adapters.CalculateModelCost("gemini-3.8-flash-high", 100_000, 10_000, 50_000)
	expectedHigh := (100_000.0 * 0.15 / 1e6) + (10_000.0 * 0.60 / 1e6) + (50_000.0 * 0.0375 / 1e6)
	if math.Abs(costHigh-expectedHigh) > 1e-6 {
		t.Errorf("expected high cost %f, got %f", expectedHigh, costHigh)
	}

	// 2. Gemini 3.8 Flash Medium / Low
	// 100,000 prompt tokens = $0.0075
	// 10,000 completion tokens = $0.003
	costMed := adapters.CalculateModelCost("gemini-3.8-flash-medium", 100_000, 10_000, 0)
	expectedMed := (100_000.0 * 0.075 / 1e6) + (10_000.0 * 0.30 / 1e6)
	if math.Abs(costMed-expectedMed) > 1e-6 {
		t.Errorf("expected med cost %f, got %f", expectedMed, costMed)
	}

	// 3. Unknown model fallback (uses default fast rate, non-zero)
	costDefault := adapters.CalculateModelCost("unknown-model", 100_000, 10_000, 0)
	if costDefault <= 0 {
		t.Errorf("expected positive cost for fallback model, got %f", costDefault)
	}
}

func TestCursor_ParseAuthoritativeResultUsage(t *testing.T) {
	// Live agent output often prints intermediate turn lines and ends with an authoritative summary result line.
	rawOutput := `{"type":"tool_call","subtype":"started","session_id":"sess-123"}
{"type":"tool_call","subtype":"completed","usage":{"inputTokens":5000,"outputTokens":100}}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"hi"}]}}
{"type":"result","subtype":"success","session_id":"sess-123","usage":{"inputTokens":12500,"outputTokens":340,"cacheReadTokens":8000}}
`
	res := adapters.ParseCursorOutput([]byte(rawOutput))
	if res.SessionID != "sess-123" {
		t.Errorf("expected session_id sess-123, got %q", res.SessionID)
	}

	// Should take the authoritative cumulative usage from the terminal result line, NOT sum intermediate + terminal
	if res.PromptTokens != 12500 {
		t.Errorf("expected 12500 prompt tokens from authoritative result line, got %d", res.PromptTokens)
	}
	if res.CompletionTokens != 340 {
		t.Errorf("expected 340 completion tokens from authoritative result line, got %d", res.CompletionTokens)
	}
	if res.CacheReadTokens != 8000 {
		t.Errorf("expected 8000 cache read tokens, got %d", res.CacheReadTokens)
	}
}

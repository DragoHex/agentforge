package adapters

import "strings"

type ModelRate struct {
	PromptPerMillion     float64
	CompletionPerMillion float64
	CacheReadPerMillion  float64
}

var modelRates = map[string]ModelRate{
	// Gemini 3.8 / 3.7 / 3.6 Flash High
	"gemini-3.8-flash-high": {PromptPerMillion: 0.15, CompletionPerMillion: 0.60, CacheReadPerMillion: 0.0375},
	"gemini-3.7-flash-high": {PromptPerMillion: 0.15, CompletionPerMillion: 0.60, CacheReadPerMillion: 0.0375},
	"gemini-3.6-flash-high": {PromptPerMillion: 0.15, CompletionPerMillion: 0.60, CacheReadPerMillion: 0.0375},

	// Gemini 3.8 / 3.7 / 3.6 Flash Medium & Low
	"gemini-3.8-flash-medium":  {PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875},
	"gemini-3.8-flash-low":     {PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875},
	"gemini-3.7-flash-medium":  {PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875},
	"gemini-3.7-flash-low":     {PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875},
	"gemini-3.6-flash-medium":  {PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875},
	"gemini-3.6-flash-low":     {PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875},
	"gemini-3.6-flash-minimal": {PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875},
	"gemini-3-flash":           {PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875},
	"gemini-3.5-flash":         {PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875},

	// Gemini Pro
	"gemini-3.1-pro": {PromptPerMillion: 1.25, CompletionPerMillion: 5.00, CacheReadPerMillion: 0.3125},

	// Claude Sonnet / Opus
	"claude-3-7-sonnet": {PromptPerMillion: 3.00, CompletionPerMillion: 15.00, CacheReadPerMillion: 0.30},
	"claude-3-5-sonnet": {PromptPerMillion: 3.00, CompletionPerMillion: 15.00, CacheReadPerMillion: 0.30},
	"claude-3-5-haiku":  {PromptPerMillion: 0.80, CompletionPerMillion: 4.00, CacheReadPerMillion: 0.08},
}

// CalculateModelCost computes the estimated USD cost based on token consumption.
func CalculateModelCost(model string, promptTokens, completionTokens, cacheReadTokens int) float64 {
	cleanModel := strings.ToLower(strings.TrimSpace(model))
	rate, exists := modelRates[cleanModel]
	if !exists {
		// Fuzzy match prefix
		for k, r := range modelRates {
			if strings.HasPrefix(cleanModel, k) || strings.Contains(cleanModel, k) {
				rate = r
				exists = true
				break
			}
		}
	}
	if !exists {
		// Fallback to flash medium rate
		rate = ModelRate{PromptPerMillion: 0.075, CompletionPerMillion: 0.30, CacheReadPerMillion: 0.01875}
	}

	cost := (float64(promptTokens) * rate.PromptPerMillion / 1e6) +
		(float64(completionTokens) * rate.CompletionPerMillion / 1e6) +
		(float64(cacheReadTokens) * rate.CacheReadPerMillion / 1e6)
	return cost
}

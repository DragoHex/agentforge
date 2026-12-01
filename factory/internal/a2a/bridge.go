package a2a

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
)

type Bridge struct {
	db       *db.DB
	adapters map[string]adapters.AgentAdapter
}

func NewBridge(database *db.DB, agentAdapters map[string]adapters.AgentAdapter) *Bridge {
	return &Bridge{
		db:       database,
		adapters: agentAdapters,
	}
}

func (b *Bridge) HandleMessage(req SendMessageRequest) (*SendMessageResponse, error) {
	recipient := req.Params.Recipient
	adapter, exists := b.adapters[recipient]
	if !exists {
		// Fallback to generic prefix match if e.g. cursor-reviewer -> cursor
		for k, adp := range b.adapters {
			if strings.HasPrefix(recipient, k) || strings.HasPrefix(k, recipient) {
				adapter = adp
				exists = true
				break
			}
		}
	}

	if !exists {
		return nil, fmt.Errorf("no agent registered for recipient %q", recipient)
	}

	// Extract prompt text and diff
	var promptBuilder strings.Builder
	for _, part := range req.Params.Message.Parts {
		if pType, ok := part["type"].(string); ok {
			if text, ok := part["text"].(string); ok {
				if pType == "diff" {
					promptBuilder.WriteString("\n--- DIFF TO REVIEW ---\n")
					promptBuilder.WriteString(text)
					promptBuilder.WriteString("\n-----------------------\n")
				} else {
					promptBuilder.WriteString(text)
					promptBuilder.WriteString("\n")
				}
			}
		}
	}

	var logBuf bytes.Buffer
	cfg := adapters.RunConfig{
		TaskID:    req.Params.ContextID,
		Prompt:    promptBuilder.String(),
		Tier:      "fast",
		LogWriter: &logBuf,
	}

	res, err := adapter.Execute(context.Background(), cfg)
	if err != nil {
		return nil, fmt.Errorf("agent execution failed: %w", err)
	}

	output := logBuf.String()
	verdict := "APPROVED"
	if strings.Contains(output, "CHANGES_REQUESTED") || res.ExitCode != 0 {
		verdict = "CHANGES_REQUESTED"
	}

	return &SendMessageResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: TaskResult{
			Task: A2ATask{
				ID:               fmt.Sprintf("task-rev-%s", req.Params.ContextID),
				ContextID:        req.Params.ContextID,
				Status:           "COMPLETED",
				Verdict:          verdict,
				PromptTokens:     res.PromptTokens,
				CompletionTokens: res.CompletionTokens,
				CostUSD:          res.CostUSD,
			},
		},
	}, nil
}

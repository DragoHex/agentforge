package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"agentforge/factory/internal/db"
)

type TrajectoryBank struct {
	db  *db.DB
	dir string
}

func NewTrajectoryBank(database *db.DB, directory string) *TrajectoryBank {
	return &TrajectoryBank{
		db:  database,
		dir: directory,
	}
}

// SaveTrajectory serializes all OpenInference spans for a task into a JSONL trajectory file
// and returns a summary db.KnowledgeItem suitable for FTS5 indexing.
func (b *TrajectoryBank) SaveTrajectory(ctx context.Context, taskID, title, prompt string) (string, *db.KnowledgeItem, error) {
	spans, err := b.db.ListSpans(ctx, taskID)
	if err != nil {
		return "", nil, fmt.Errorf("failed to fetch spans for trajectory: %w", err)
	}
	if len(spans) == 0 {
		return "", nil, fmt.Errorf("no spans found for task %q", taskID)
	}

	if err := os.MkdirAll(b.dir, 0755); err != nil {
		return "", nil, fmt.Errorf("failed to create trajectories directory %q: %w", b.dir, err)
	}

	filePath := filepath.Join(b.dir, taskID+".jsonl")
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return "", nil, fmt.Errorf("failed to open trajectory file %q: %w", filePath, err)
	}
	defer file.Close()

	var toolCallsSummary []string
	for _, span := range spans {
		lineBytes, err := json.Marshal(span)
		if err != nil {
			continue
		}
		if _, err := file.Write(append(lineBytes, '\n')); err != nil {
			return "", nil, fmt.Errorf("failed to write span to trajectory file: %w", err)
		}

		if span.SpanKind == SpanKindTool {
			if toolName, ok := span.Attributes[AttrToolName].(string); ok && toolName != "" {
				toolCallsSummary = append(toolCallsSummary, toolName)
			}
		}
	}

	// Build summary for knowledge indexing
	var contentBuilder strings.Builder
	contentBuilder.WriteString(fmt.Sprintf("Task: %s\nPrompt: %s\n", title, prompt))
	if len(toolCallsSummary) > 0 {
		contentBuilder.WriteString(fmt.Sprintf("Key Tools/Edits: %s\n", strings.Join(toolCallsSummary, "; ")))
	}
	contentBuilder.WriteString("Outcome: Verified passing trajectory.")

	triggers := fmt.Sprintf("%s %s %s", taskID, title, prompt)

	knowledgeItem := &db.KnowledgeItem{
		ItemID:   taskID,
		ItemType: "trajectory",
		Title:    fmt.Sprintf("Golden Trajectory: %s", title),
		Triggers: triggers,
		Content:  contentBuilder.String(),
	}

	return filePath, knowledgeItem, nil
}

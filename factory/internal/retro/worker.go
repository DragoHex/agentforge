package retro

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"agentforge/factory/internal/db"
	"agentforge/factory/internal/telemetry"
)

type SidekickClient interface {
	Complete(ctx context.Context, prompt string) (string, error)
}

type RetrospectiveWorker struct {
	db          *db.DB
	sidekickLLM SidekickClient
	factoryDir  string
	trajBank    *telemetry.TrajectoryBank
}

func NewRetrospectiveWorker(database *db.DB, sidekick SidekickClient, factoryDir string) *RetrospectiveWorker {
	trajectoriesDir := filepath.Join(factoryDir, "trajectories")
	return &RetrospectiveWorker{
		db:          database,
		sidekickLLM: sidekick,
		factoryDir:  factoryDir,
		trajBank:    telemetry.NewTrajectoryBank(database, trajectoriesDir),
	}
}

func (w *RetrospectiveWorker) ProcessTaskRun(ctx context.Context, task *db.Task, attempts int) error {
	spans, err := w.db.ListSpans(ctx, task.ID)
	if err != nil {
		return fmt.Errorf("failed to list spans: %w", err)
	}

	hasFriction := attempts > 1 || task.Status == "failed"
	if !hasFriction {
		for _, s := range spans {
			if s.StatusCode == telemetry.StatusError {
				hasFriction = true
				break
			}
		}
	}

	// 1. Clean pass without friction -> Save to Golden Trajectory Bank
	if !hasFriction {
		_, summaryItem, trajErr := w.trajBank.SaveTrajectory(ctx, task.ID, task.Title, task.Prompt)
		if trajErr == nil && summaryItem != nil {
			_ = w.db.IndexKnowledgeItem(ctx, summaryItem)
		}
		return trajErr
	}

	// 2. Friction or failure -> Mine causal error chain
	var errorLogBuilder strings.Builder
	for _, s := range spans {
		if s.StatusCode == telemetry.StatusError {
			errorLogBuilder.WriteString(fmt.Sprintf("[%s] %s: %s\n", s.SpanKind, s.Name, s.StatusMessage))
		}
	}

	errorSummary := errorLogBuilder.String()
	if errorSummary == "" {
		errorSummary = "Task required multiple repair strikes."
	}

	analysisPrompt := fmt.Sprintf(`Analyze this agent execution friction trace:
Task: %s (ID: %s)
Prompt: %s
Attempts: %d
Status: %s
Errors Encountered:
%s

Determine if a reusable rule or procedural skill was learned:
1. If this was a violation or misunderstanding of a repository convention, return:
TYPE: INVARIANT
INVARIANT: <one sentence rule>

2. If this was a general debugging or implementation procedure, return:
TYPE: SKILL
NAME: <kebab-case-name>
DESCRIPTION: <one line summary>
TRIGGERS: <space-separated search keywords>
CONTENT:
<markdown playbook>

3. If this was a trivial typo or non-reusable failure, return:
NONE`, task.Title, task.ID, task.Prompt, attempts, task.Status, errorSummary)

	result, err := w.sidekickLLM.Complete(ctx, analysisPrompt)
	if err != nil {
		return fmt.Errorf("sidekick completion failed: %w", err)
	}

	return w.applyLesson(ctx, result)
}

func (w *RetrospectiveWorker) applyLesson(ctx context.Context, text string) error {
	trimmed := strings.TrimSpace(text)
	if trimmed == "NONE" || trimmed == "" {
		return nil
	}

	if strings.Contains(trimmed, "TYPE: INVARIANT") {
		return w.saveInvariant(ctx, trimmed)
	}

	if strings.Contains(trimmed, "TYPE: SKILL") {
		return w.saveSkill(ctx, trimmed)
	}

	return nil
}

func (w *RetrospectiveWorker) saveInvariant(ctx context.Context, text string) error {
	lines := strings.Split(text, "\n")
	var invariant string
	for _, l := range lines {
		if strings.HasPrefix(l, "INVARIANT:") {
			invariant = strings.TrimSpace(strings.TrimPrefix(l, "INVARIANT:"))
			break
		}
	}
	if invariant == "" {
		return nil
	}

	// Append to memory.md
	memoryFile := filepath.Join(w.factoryDir, "memory.md")
	f, err := os.OpenFile(memoryFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("failed to open memory.md: %w", err)
	}
	defer f.Close()

	entry := fmt.Sprintf("- %s\n", invariant)
	if _, err := f.WriteString(entry); err != nil {
		return fmt.Errorf("failed to append to memory.md: %w", err)
	}

	// Index into FTS5
	itemID := fmt.Sprintf("inv-%s", strings.ToLower(invariant)[:min(len(invariant), 16)])
	_ = w.db.IndexKnowledgeItem(ctx, &db.KnowledgeItem{
		ItemID:   itemID,
		ItemType: "invariant",
		Title:    "Learned Invariant",
		Triggers: invariant,
		Content:  invariant,
	})

	return nil
}

func (w *RetrospectiveWorker) saveSkill(ctx context.Context, text string) error {
	var name, desc, triggers string
	var contentBuilder strings.Builder
	inContent := false

	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := scanner.Text()
		if inContent {
			contentBuilder.WriteString(line + "\n")
			continue
		}
		if strings.HasPrefix(line, "NAME:") {
			name = strings.TrimSpace(strings.TrimPrefix(line, "NAME:"))
		} else if strings.HasPrefix(line, "DESCRIPTION:") {
			desc = strings.TrimSpace(strings.TrimPrefix(line, "DESCRIPTION:"))
		} else if strings.HasPrefix(line, "TRIGGERS:") {
			triggers = strings.TrimSpace(strings.TrimPrefix(line, "TRIGGERS:"))
		} else if strings.HasPrefix(line, "CONTENT:") {
			inContent = true
		}
	}

	if name == "" {
		return nil
	}

	skillDir := filepath.Join(w.factoryDir, "skills", name)
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		return fmt.Errorf("failed to create skill directory %q: %w", skillDir, err)
	}

	skillFile := filepath.Join(skillDir, "SKILL.md")
	frontmatter := fmt.Sprintf("---\nname: %s\ndescription: %s\ntriggers: [%s]\n---\n\n", name, desc, triggers)
	fullContent := frontmatter + contentBuilder.String()

	if err := os.WriteFile(skillFile, []byte(fullContent), 0644); err != nil {
		return fmt.Errorf("failed to write SKILL.md: %w", err)
	}

	// Index into FTS5
	_ = w.db.IndexKnowledgeItem(ctx, &db.KnowledgeItem{
		ItemID:   name,
		ItemType: "skill",
		Title:    desc,
		Triggers: triggers,
		Content:  fullContent,
	})

	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

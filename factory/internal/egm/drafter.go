package egm

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
)

// Slugify converts a string into a URL-friendly filename slug (max 48 chars).
func Slugify(s string) string {
	s = strings.ToLower(s)
	reg := regexp.MustCompile("[^a-z0-9]+")
	s = reg.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 48 {
		s = s[:48]
		s = strings.TrimRight(s, "-")
	}
	if s == "" {
		s = "feature"
	}
	return s
}

// DraftDesignDoc drafts an EGM design document using the frontier drafter adapter.
// It writes the result to docs/designs/<slug>.md and returns the path relative to repoPath.
func DraftDesignDoc(ctx context.Context, task *db.Task, adapter adapters.AgentAdapter) (string, adapters.ExecutionResult, error) {
	if adapter == nil {
		return "", adapters.ExecutionResult{}, fmt.Errorf("no adapter provided for drafting")
	}

	slug := Slugify(task.Title)
	if slug == "" || slug == "feature" {
		slug = Slugify(task.ID)
	}

	relPath := filepath.Join("docs", "designs", slug+".md")
	fullPath := filepath.Join(task.RepoPath, relPath)

	// Ensure docs/designs directory exists
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return "", adapters.ExecutionResult{}, fmt.Errorf("failed to create designs directory: %w", err)
	}

	prompt := fmt.Sprintf(`You are the Elephant Drafter in the Elephant-Goldfish Model (EGM).
Your mission is to draft a comprehensive, production-grade technical design specification for the following task.

Task Title: %s
Task Prompt: %s

Follow the canonical EGM Design Document template below. Provide concrete technical substance:
- Problem and Motivation
- Goals and Non-Goals
- Critical User Journeys (CUJs) with Given/When/Then
- Architectural Layout & Component Interactions
- Detailed Implementation Plan (exact filenames, function names, error handling)
- Tasks Breakdown: list sequential steps using '- [ ]' checkboxes

--- CANONICAL TEMPLATE ---
%s
--------------------------

Draft the complete markdown document. Output ONLY the markdown document content starting with '# %s'.`,
		task.Title, task.Prompt, TemplateDesignDoc, task.Title)

	var logBuf bytes.Buffer
	cfg := adapters.RunConfig{
		TaskID:       task.ID,
		Prompt:       prompt,
		WorktreePath: task.WorktreePath,
		Tier:         "frontier",
		LogWriter:    &logBuf,
	}

	res, err := adapter.Execute(ctx, cfg)
	if err != nil {
		return "", res, fmt.Errorf("elephant drafting failed: %w", err)
	}
	if res.ExitCode != 0 {
		return "", res, fmt.Errorf("elephant drafting exited with code %d", res.ExitCode)
	}

	output := logBuf.String()
	docContent := extractMarkdownDocument(output, task.Title)

	// If output is empty or failed to extract, generate structured fallback document from template
	if strings.TrimSpace(docContent) == "" {
		docContent = generateFallbackDesignDoc(task)
	}

	if err := os.WriteFile(fullPath, []byte(docContent), 0644); err != nil {
		return "", res, fmt.Errorf("failed to write design document to %s: %w", fullPath, err)
	}

	return relPath, res, nil
}

func extractMarkdownDocument(output, title string) string {
	lines := strings.Split(output, "\n")
	var docLines []string
	recording := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			recording = true
		}
		if recording {
			docLines = append(docLines, line)
		}
	}

	if len(docLines) > 0 {
		return strings.Join(docLines, "\n")
	}

	// If no '# ' found, check if output is already non-empty text
	if strings.TrimSpace(output) != "" {
		return fmt.Sprintf("# %s\n\n* **Status:** Draft\n* **Date:** %s\n\n%s\n",
			title, time.Now().Format("2006-01-02"), strings.TrimSpace(output))
	}

	return ""
}

func generateFallbackDesignDoc(task *db.Task) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# %s\n\n", task.Title))
	b.WriteString(fmt.Sprintf("* **Status:** Draft\n* **Date:** %s\n\n", time.Now().Format("2006-01-02")))
	b.WriteString("## Overview\n\n")
	b.WriteString(task.Prompt + "\n\n")
	b.WriteString("## Goals\n\n* Implement " + task.Title + "\n* Pass all SDLC verification quality gates\n\n")
	b.WriteString("## Non-Goals\n\n* Out of scope architectural refactoring\n\n")
	b.WriteString("## Critical User Journeys (CUJs)\n\n")
	b.WriteString("1. Given initial state, when executed, then verify expected output.\n\n")
	b.WriteString("## Tasks\n\n")
	b.WriteString("- [ ] T1: " + task.Title + "\n")
	return b.String()
}

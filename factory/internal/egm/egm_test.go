package egm_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/egm"
)

type mockDrafterAdapter struct {
	customOutput string
}

func (m *mockDrafterAdapter) Name() string { return "mock-drafter" }
func (m *mockDrafterAdapter) Execute(ctx context.Context, cfg adapters.RunConfig) (adapters.ExecutionResult, error) {
	if cfg.LogWriter != nil {
		out := m.customOutput
		if out == "" {
			out = fmt.Sprintf(`# Feature: Automated Token Cache

* **Status:** Draft
* **Date:** 2026-10-26

## Overview
Cache auth tokens with TTL.

## Goals
* Sub-millisecond lookup
* Automatic expiration

## Non-Goals
* Distributed Redis clustering

## Critical User Journeys (CUJs)
1. Given token in cache, when requested, then return valid entry.

## Architectural Changes
Add memory map cache in auth service.

## Detailed Plan
Implement Cache struct in internal/cache/cache.go.

## Tasks
- [ ] T1: Create cache struct and unit tests
`)
		}
		_, _ = cfg.LogWriter.Write([]byte(out))
	}
	return adapters.ExecutionResult{ExitCode: 0}, nil
}

func TestEGM_DraftDesignDoc_GeneratesStructuredMarkdown(t *testing.T) {
	tempDir := t.TempDir()

	task := &db.Task{
		ID:       "task-egm-draft-1",
		Title:    "Automated Token Cache",
		Prompt:   "Cache tokens in memory with 15min TTL",
		RepoPath: tempDir,
	}

	adapter := &mockDrafterAdapter{}
	relPath, _, err := egm.DraftDesignDoc(context.Background(), task, adapter)
	if err != nil {
		t.Fatalf("DraftDesignDoc failed: %v", err)
	}

	expectedRel := filepath.Join("docs", "designs", "automated-token-cache.md")
	if relPath != expectedRel {
		t.Errorf("expected relative path %s, got %s", expectedRel, relPath)
	}

	fullPath := filepath.Join(tempDir, relPath)
	content, err := os.ReadFile(fullPath)
	if err != nil {
		t.Fatalf("failed to read generated design doc: %v", err)
	}

	text := string(content)
	if !strings.Contains(text, "# Feature: Automated Token Cache") {
		t.Errorf("missing feature title in generated doc")
	}
	if !strings.Contains(text, "## Goals") || !strings.Contains(text, "## Tasks") {
		t.Errorf("missing expected template sections in generated doc")
	}
}

type mockReviewerAdapter struct {
	mu            sync.Mutex
	lensCalls     map[string]int
	outputPerLens map[egm.ReviewLens]string
}

func (m *mockReviewerAdapter) Name() string { return "mock-reviewer" }
func (m *mockReviewerAdapter) Execute(ctx context.Context, cfg adapters.RunConfig) (adapters.ExecutionResult, error) {
	m.mu.Lock()
	if m.lensCalls == nil {
		m.lensCalls = make(map[string]int)
	}
	m.lensCalls[cfg.TaskID]++
	m.mu.Unlock()

	var out string
	for lens, text := range m.outputPerLens {
		if strings.HasSuffix(cfg.TaskID, string(lens)) {
			out = text
			break
		}
	}

	if out == "" {
		out = "No findings. Architecture clean."
	}

	if cfg.LogWriter != nil {
		_, _ = cfg.LogWriter.Write([]byte(out))
	}

	// Tiny sleep to ensure concurrency works cleanly
	time.Sleep(10 * time.Millisecond)
	return adapters.ExecutionResult{ExitCode: 0}, nil
}

func TestEGM_GoldfishReview_ParallelFanOut(t *testing.T) {
	mockAdp := &mockReviewerAdapter{
		outputPerLens: map[egm.ReviewLens]string{
			egm.LensZoomOut: `### Reinvented Cache Library - Severity: Blocker
* **Reviewer Lens:** zoom_out
* **Affected Scope:** internal/cache/
* **Discrepancy Description**: Reinvents memory cache instead of using standard library or sync.Map.
* **Rationale & Recommendation**: Use existing cache package.`,
			egm.LensComprehension: `### Unclear Invalidation Policy - Severity: Major
* **Reviewer Lens:** comprehension
* **Affected Scope:** Section 2
* **Discrepancy Description**: Does not explain eviction when memory exhausted.
* **Rationale & Recommendation**: Clarify LRU vs FIFO eviction.`,
			egm.LensDesignCritic: `### Scale Bottleneck on Mutex - Severity: Nit
* **Reviewer Lens:** design_critic
* **Affected Scope:** Cache.Get
* **Discrepancy Description**: Single lock could bottleneck high concurrency.
* **Rationale & Recommendation**: Use RWMutex.`,
			egm.LensImplementationReadiness: `Specification has clear test cases and signatures. No findings.`,
		},
	}

	specText := "# Feature: Automated Token Cache\n\n## Overview\nSimple cache."
	report, err := egm.ReviewSpecContent(context.Background(), "task-100", specText, mockAdp)
	if err != nil {
		t.Fatalf("ReviewSpecContent failed: %v", err)
	}

	// Verify all 4 lenses were executed
	if len(mockAdp.lensCalls) != 4 {
		t.Errorf("expected 4 lens calls, got %d (%+v)", len(mockAdp.lensCalls), mockAdp.lensCalls)
	}

	// Verify findings counts
	if report.BlockerCount() != 1 {
		t.Errorf("expected 1 blocker, got %d", report.BlockerCount())
	}
	if report.MajorCount() != 1 {
		t.Errorf("expected 1 major, got %d", report.MajorCount())
	}
	if report.NitCount() != 1 {
		t.Errorf("expected 1 nit, got %d", report.NitCount())
	}

	// Because 1 blocker exists, verdict must be NEEDS_REVISION
	if report.Verdict != egm.VerdictNeedsRevision {
		t.Errorf("expected VerdictNeedsRevision, got %s", report.Verdict)
	}

	// Verify compiled report includes sections
	markdown := report.RawMarkdown
	if !strings.Contains(markdown, "# EGM Goldfish Review Report") {
		t.Errorf("markdown missing title")
	}
	if !strings.Contains(markdown, "Reinvented Cache Library") {
		t.Errorf("markdown missing blocker finding")
	}
	if !strings.Contains(markdown, "Unclear Invalidation Policy") {
		t.Errorf("markdown missing major finding")
	}
}

func TestEGM_ParseFindingsFromText(t *testing.T) {
	sample := `
### Missing Error Return - Severity: Blocker
* **Reviewer Lens:** ` + "`implementation_readiness`" + `
* **Affected Scope:** Cache.Get signature
* **Discrepancy Description**: Function does not return error on cache miss.
* **Rationale & Recommendation**: Return (Value, bool) or (Value, error).

### Redundant Wrapper - Severity: Nit
* **Reviewer Lens:** ` + "`zoom_out`" + `
* **Affected Scope:** Cache wrapper
* **Discrepancy Description**: Unnecessary struct wrapping.
* **Rationale & Recommendation**: Inline where appropriate.
`
	findings := egm.ParseFindingsFromText(sample, egm.LensImplementationReadiness)
	if len(findings) != 2 {
		t.Fatalf("expected 2 findings, got %d", len(findings))
	}

	if findings[0].Severity != egm.SeverityBlocker || findings[0].Title != "Missing Error Return" {
		t.Errorf("unexpected first finding: %+v", findings[0])
	}
	if findings[0].Scope != "Cache.Get signature" {
		t.Errorf("unexpected scope: %q", findings[0].Scope)
	}
	if findings[1].Severity != egm.SeverityNit || findings[1].Title != "Redundant Wrapper" {
		t.Errorf("unexpected second finding: %+v", findings[1])
	}
}

package engine_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

type mockPassEGMAdapter struct{}

func (m *mockPassEGMAdapter) Name() string { return "egm-pass" }
func (m *mockPassEGMAdapter) Execute(ctx context.Context, cfg adapters.RunConfig) (adapters.ExecutionResult, error) {
	if cfg.LogWriter != nil {
		if strings.Contains(cfg.Prompt, "Elephant Drafter") {
			_, _ = cfg.LogWriter.Write([]byte(`# Feature: Test Passing Feature

## Overview
Passing feature overview.

## Goals
* Goal 1

## Tasks
- [ ] T1: Implement passing feature
`))
		} else {
			// Goldfish reviewer
			_, _ = cfg.LogWriter.Write([]byte("No findings. Architecture is clean.\n"))
		}
	}
	return adapters.ExecutionResult{ExitCode: 0}, nil
}

type mockBlockerEGMAdapter struct{}

func (m *mockBlockerEGMAdapter) Name() string { return "egm-block" }
func (m *mockBlockerEGMAdapter) Execute(ctx context.Context, cfg adapters.RunConfig) (adapters.ExecutionResult, error) {
	if cfg.LogWriter != nil {
		if strings.Contains(cfg.Prompt, "Elephant Drafter") {
			_, _ = cfg.LogWriter.Write([]byte(`# Feature: Blocked Feature`))
		} else {
			_, _ = cfg.LogWriter.Write([]byte(`### Missing Architecture Seam - Severity: Blocker
* **Reviewer Lens:** design_critic
* **Affected Scope:** Architecture
* **Discrepancy Description**: Architecture violates module isolation.
* **Rationale & Recommendation**: Redesign boundary.`))
		}
	}
	return adapters.ExecutionResult{ExitCode: 0}, nil
}

type mockAlwaysPassVerifier struct{}

func (m *mockAlwaysPassVerifier) Verify(ctx context.Context, worktreePath string) (*verifier.VerificationResult, error) {
	return &verifier.VerificationResult{Passed: true, ExitCode: 0, Log: "PASS"}, nil
}
func (m *mockAlwaysPassVerifier) CheckAndRebase(ctx context.Context, worktreePath, baseBranch string) (bool, error) {
	return false, nil
}

func TestEngine_EGMPreFlight_BypassFlag(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "bypass_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := &mockAlwaysPassVerifier{}
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{
		"egm-pass": &mockPassEGMAdapter{},
	}, tempDir, tempDir)
	eng.SetEGMEnabled(true)

	task := &db.Task{
		ID:           "task-bypass-1",
		Title:        "Bypass Task",
		Prompt:       "[NO_SPEC] Direct code change",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-bypass-1",
		Agent:        "egm-pass",
		Tier:         "fast",
		Status:       "pending",
		WorktreePath: tempDir,
	}
	_ = database.CreateTask(ctx, task)

	err = eng.ExecuteTask(ctx, task)
	if err != nil {
		t.Fatalf("ExecuteTask failed: %v", err)
	}

	// Verify NO egm_review_report was generated
	hasEvent, _ := database.HasTaskEvent(ctx, task.ID, "egm_review_report")
	if hasEvent {
		t.Errorf("expected no egm_review_report when [NO_SPEC] bypass flag used")
	}
}

func TestEngine_EGMPreFlight_CleanDraft_PassesToWorktree(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "clean_draft_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := &mockAlwaysPassVerifier{}
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{
		"egm-pass": &mockPassEGMAdapter{},
	}, tempDir, tempDir)
	eng.SetEGMEnabled(true)

	task := &db.Task{
		ID:           "task-clean-1",
		Title:        "Clean Task",
		Prompt:       "Clean feature implementation",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-clean-1",
		Agent:        "egm-pass",
		Tier:         "frontier",
		Status:       "pending",
		WorktreePath: tempDir,
	}
	_ = database.CreateTask(ctx, task)

	err = eng.ExecuteTask(ctx, task)
	if err != nil {
		t.Fatalf("ExecuteTask failed: %v", err)
	}

	// Verify spec was drafted
	updated, _ := database.GetTask(ctx, task.ID)
	if updated.SpecPath == "" {
		t.Errorf("expected SpecPath to be populated by drafter, got empty")
	}

	// Verify egm_spec_approved event was logged
	hasApproved, _ := database.HasTaskEvent(ctx, task.ID, "egm_spec_approved")
	if !hasApproved {
		t.Errorf("expected egm_spec_approved event for 0 blockers")
	}
}

func TestEngine_EGMPreFlight_BlockerFound_PausesInSpecReview(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	database, err := db.Open(filepath.Join(tempDir, "blocker_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := &mockAlwaysPassVerifier{}
	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{
		"egm-block": &mockBlockerEGMAdapter{},
	}, tempDir, tempDir)
	eng.SetEGMEnabled(true)

	task := &db.Task{
		ID:           "task-blocked-1",
		Title:        "Blocked Task",
		Prompt:       "Feature with severe architectural flaws",
		RepoPath:     tempDir,
		BaseBranch:   "main",
		TaskBranch:   "factory/task-blocked-1",
		Agent:        "egm-block",
		Tier:         "frontier",
		Status:       "pending",
		WorktreePath: tempDir,
	}
	_ = database.CreateTask(ctx, task)

	err = eng.ExecuteTask(ctx, task)
	if err == nil {
		t.Fatal("expected ExecuteTask to return error for blocker findings, got nil")
	}

	updated, _ := database.GetTask(ctx, task.ID)
	if updated.Status != "spec_review" {
		t.Errorf("expected status 'spec_review' when blockers found, got %s", updated.Status)
	}

	// Verify report was saved in events
	hasReport, _ := database.HasTaskEvent(ctx, task.ID, "egm_review_report")
	if !hasReport {
		t.Errorf("expected egm_review_report event logged")
	}

	// Human overrides/approves spec review
	err = eng.ApproveTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("ApproveTask override failed: %v", err)
	}

	time.Sleep(100 * time.Millisecond)

	afterApprove, _ := database.GetTask(ctx, task.ID)
	if afterApprove.Status != "pending" && afterApprove.Status != "running" && afterApprove.Status != "verifying" && afterApprove.Status != "needs_review" {
		t.Errorf("unexpected status after human approval: %s", afterApprove.Status)
	}
}

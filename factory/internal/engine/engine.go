package engine

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"agentforge/factory/internal/a2a"
	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/egm"
	"agentforge/factory/internal/events"
	"agentforge/factory/internal/projector"
	"agentforge/factory/internal/telemetry"
	"agentforge/factory/internal/verifier"
)

type VerifierInterface interface {
	Verify(ctx context.Context, worktreePath string) (*verifier.VerificationResult, error)
	CheckAndRebase(ctx context.Context, worktreePath, baseBranch string) (bool, error)
}

type WorktreeManagerInterface interface {
	Create(taskID, repoPath, baseBranch string) (string, string, error)
	Remove(repoPath, worktreePath, branchName string, keepBranch bool) error
	SyncCache(repoPath, worktreePath string) error
}

type RetroWorkerInterface interface {
	ProcessTaskRun(ctx context.Context, task *db.Task, attempts int) error
}

type Engine struct {
	eventHub         interface{ Broadcast(events.Event) }
	db               *db.DB
	tracer           *telemetry.Tracer
	worktreeMgr      WorktreeManagerInterface
	verifier         VerifierInterface
	adapters         map[string]adapters.AgentAdapter
	sourceFactoryDir string
	sdlcDir          string
	a2aBridge        a2a.BridgeInterface
	reviewerAgent    string
	retroWorker      RetroWorkerInterface
	egmEnabled       bool
}

func NewEngine(
	database *db.DB,
	worktreeMgr WorktreeManagerInterface,
	v VerifierInterface,
	agentAdapters map[string]adapters.AgentAdapter,
	sourceFactoryDir, sdlcDir string,
) *Engine {
	return &Engine{
		db:               database,
		tracer:           telemetry.NewTracer(database),
		worktreeMgr:      worktreeMgr,
		verifier:         v,
		adapters:         agentAdapters,
		sourceFactoryDir: sourceFactoryDir,
		sdlcDir:          sdlcDir,
		reviewerAgent:    "cursor-reviewer",
	}
}

func (e *Engine) SetEventHub(hub interface{ Broadcast(events.Event) }) {
	e.eventHub = hub
}

func (e *Engine) SetA2ABridge(bridge a2a.BridgeInterface) {
	e.a2aBridge = bridge
}

func (e *Engine) SetReviewerAgent(agentName string) {
	e.reviewerAgent = agentName
}

func (e *Engine) SetRetroWorker(rw RetroWorkerInterface) {
	e.retroWorker = rw
}

func (e *Engine) SetEGMEnabled(enabled bool) {
	e.egmEnabled = enabled
}

// PrimePrompt enriches the user prompt with matching FTS5 knowledge items and lean-ctx usage hints.
func (e *Engine) PrimePrompt(ctx context.Context, rawPrompt string) string {
	var b strings.Builder

	// 1. Search knowledge store for relevant skills / invariants / trajectories
	if matches, err := e.db.SearchKnowledge(ctx, rawPrompt, 3); err == nil && len(matches) > 0 {
		b.WriteString("[CONTEXT & RELEVANT REPO SKILLS]\n")
		for _, m := range matches {
			b.WriteString(fmt.Sprintf("- %s: %s\n", m.Title, m.Snippet))
		}
		b.WriteString("\n")
	}

	// 2. Add lean-ctx hints
	b.WriteString("[LEAN CONTEXT TOOLS AVAILABLE]\n")
	b.WriteString("Use `lean-ctx` before editing to minimize context bloat:\n")
	b.WriteString("- `ctx_callgraph`: Trace symbol callers/callees.\n")
	b.WriteString("- `ctx_impact`: Analyze blast radius of changes.\n")
	b.WriteString("- `ctx_read`: Compact read (signatures, map, diff, anchored).\n\n")

	// 3. User task prompt
	b.WriteString("[TASK]\n")
	b.WriteString(rawPrompt)

	return b.String()
}

// ExecuteTask runs the agent loop with OpenInference trace spans and up to 3 repair strikes.
func (e *Engine) ExecuteTask(ctx context.Context, task *db.Task) error {
	adapter, exists := e.adapters[task.Agent]
	if !exists {
		return fmt.Errorf("no adapter registered for agent %q", task.Agent)
	}

	// Root span for entire task execution
	rootSpan := e.tracer.StartSpan(task.ID, "", "task.execute", telemetry.SpanKindInternal)
	rootSpan.SetAttribute(telemetry.AttrTaskID, task.ID)
	rootSpan.SetAttribute(telemetry.AttrLLMModelName, task.Agent)

	// 1. Mark task as running
	if err := e.db.UpdateTaskStatus(ctx, task.ID, "running"); err != nil {
		rootSpan.End(telemetry.StatusError, err.Error())
		return fmt.Errorf("failed to update status to running: %w", err)
	}

	// 1.5 EGM Pre-Flight: Spec Drafting & Goldfish Readiness Review
	if e.egmEnabled && !strings.Contains(task.Prompt, "[NO_SPEC]") {
		// Check if task already has approved spec or needs review
		alreadyApproved, _ := e.db.HasTaskEvent(ctx, task.ID, "egm_spec_approved")
		if !alreadyApproved {
			egmSpan := e.tracer.StartSpan(task.ID, rootSpan.SpanID, "egm.preflight", telemetry.SpanKindInternal)

			// Step 1: Draft spec if raw prompt and no spec_path
			if task.SpecPath == "" {
				draftSpan := e.tracer.StartSpan(task.ID, egmSpan.SpanID, "egm.draft", telemetry.SpanKindAgent)
				relSpecPath, draftRes, draftErr := egm.DraftDesignDoc(ctx, task, adapter)
				if draftRes.PromptTokens > 0 || draftRes.CompletionTokens > 0 {
					_ = e.db.UpdateTaskTotals(ctx, task.ID, draftRes.PromptTokens, draftRes.CompletionTokens, draftRes.CostUSD)
					task.TotalPromptTokens += draftRes.PromptTokens
					task.TotalCompletionTokens += draftRes.CompletionTokens
					task.TotalCostUSD += draftRes.CostUSD
				}
				if draftErr != nil {
					draftSpan.End(telemetry.StatusError, draftErr.Error())
					egmSpan.End(telemetry.StatusError, draftErr.Error())
					rootSpan.End(telemetry.StatusError, draftErr.Error())
					_ = e.db.UpdateTaskStatus(ctx, task.ID, "failed")
					return fmt.Errorf("EGM drafting failed: %w", draftErr)
				}
				draftSpan.End(telemetry.StatusOK, relSpecPath)
				task.SpecPath = relSpecPath
				_ = e.db.UpdateTaskSpecPath(ctx, task.ID, relSpecPath)
			}

			// Step 2: Goldfish 4-lens review
			reviewSpan := e.tracer.StartSpan(task.ID, egmSpan.SpanID, "egm.goldfish_review", telemetry.SpanKindInternal)
			report, revErr := egm.ReviewDesignDoc(ctx, task, adapter)
			if report != nil && (report.TotalPromptTokens > 0 || report.TotalCompletionTokens > 0) {
				_ = e.db.UpdateTaskTotals(ctx, task.ID, report.TotalPromptTokens, report.TotalCompletionTokens, report.TotalCostUSD)
				task.TotalPromptTokens += report.TotalPromptTokens
				task.TotalCompletionTokens += report.TotalCompletionTokens
				task.TotalCostUSD += report.TotalCostUSD
			}
			if revErr != nil {
				reviewSpan.End(telemetry.StatusError, revErr.Error())
				egmSpan.End(telemetry.StatusError, revErr.Error())
				rootSpan.End(telemetry.StatusError, revErr.Error())
				_ = e.db.UpdateTaskStatus(ctx, task.ID, "failed")
				return fmt.Errorf("EGM goldfish review failed: %w", revErr)
			}

			_ = e.db.LogEvent(ctx, task.ID, "egm_review_report", report)

			if report.Verdict == egm.VerdictNeedsRevision {
				reviewSpan.End(telemetry.StatusError, fmt.Sprintf("%d blocker(s) found", report.BlockerCount()))
				egmSpan.End(telemetry.StatusError, "Specification needs revision")
				rootSpan.End(telemetry.StatusError, "Specification needs revision")

				_ = e.db.UpdateTaskStatus(ctx, task.ID, "spec_review")
				if e.eventHub != nil {
					e.eventHub.Broadcast(events.Event{
						Type:   events.TypeTaskStatus,
						TaskID: task.ID,
						Payload: map[string]any{
							"status": "spec_review",
						},
					})
					e.eventHub.Broadcast(events.Event{
						Type:   events.TypeGateApprovalRequired,
						TaskID: task.ID,
						Payload: map[string]any{
							"summary": fmt.Sprintf("EGM Readiness Gate: %d blocker(s) require revision or human approval", report.BlockerCount()),
							"report":  report.RawMarkdown,
						},
					})
				}
				return fmt.Errorf("EGM spec review gate failed with %d blocker(s); task paused in spec_review", report.BlockerCount())
			}

			reviewSpan.End(telemetry.StatusOK, "VERDICT_READY")
			egmSpan.End(telemetry.StatusOK, "VERDICT_READY")
			_ = e.db.LogEvent(ctx, task.ID, "egm_spec_approved", map[string]any{"blockers": 0})
		}
	}

	// 2. Ensure worktree exists
	if task.WorktreePath == "" {
		wtSpan := e.tracer.StartSpan(task.ID, rootSpan.SpanID, "sandbox.checkout", telemetry.SpanKindInternal)
		wtPath, branch, err := e.worktreeMgr.Create(task.ID, task.RepoPath, task.BaseBranch)
		if err != nil {
			wtSpan.End(telemetry.StatusError, err.Error())
			rootSpan.End(telemetry.StatusError, err.Error())
			_ = e.db.UpdateTaskStatus(ctx, task.ID, "failed")
			return fmt.Errorf("failed to create sandbox worktree: %w", err)
		}
		wtSpan.SetAttribute("worktree.path", wtPath)
		wtSpan.SetAttribute("worktree.branch", branch)
		wtSpan.End(telemetry.StatusOK, "")

		task.WorktreePath = wtPath
		task.TaskBranch = branch
	}

	// 3. Project context (lore + hooks)
	_ = projector.ProjectContext(task.Agent, e.sourceFactoryDir, e.sdlcDir, task.WorktreePath)

	// Commit initial projected scaffold if dirty so git diff only tracks agent modifications
	addCmd := exec.CommandContext(ctx, "git", "-C", task.WorktreePath, "add", "-A")
	_ = addCmd.Run()
	commitCmd := exec.CommandContext(ctx, "git", "-C", task.WorktreePath, "commit", "-m", "chore: factory scaffold", "--allow-empty")
	_ = commitCmd.Run()

	const maxStrikes = 3
	var lastFeedbackLog string

	for strike := 1; strike <= maxStrikes; strike++ {
		runID := fmt.Sprintf("%s-run-%d-%d", task.ID, strike, time.Now().UnixNano())
		run := &db.TaskRun{
			ID:            runID,
			TaskID:        task.ID,
			AttemptNumber: strike,
			SessionID:     task.SessionID,
		}
		_ = e.db.CreateTaskRun(ctx, run)

		turnSpan := e.tracer.StartSpan(task.ID, rootSpan.SpanID, fmt.Sprintf("agent.turn.%d", strike), telemetry.SpanKindAgent)
		turnSpan.RunID = runID
		turnSpan.SetAttribute("attempt", strike)

		prompt := e.PrimePrompt(ctx, task.Prompt)
		if strike > 1 && lastFeedbackLog != "" {
			prompt = fmt.Sprintf("%s\n\n[Previous attempt FAILED verification/review. Feedback details:]\n%s\nPlease address the feedback and ensure all tests pass.", task.Prompt, lastFeedbackLog)
		}

		var logBuf bytes.Buffer
		runCfg := adapters.RunConfig{
			TaskID:          task.ID,
			Prompt:          prompt,
			WorktreePath:    task.WorktreePath,
			Tier:            task.Tier,
			ResumeSessionID: task.SessionID,
			LogWriter:       &logBuf,
		}

		res, execErr := adapter.Execute(ctx, runCfg)

		turnSpan.SetAttribute(telemetry.AttrLLMPromptTokens, res.PromptTokens)
		turnSpan.SetAttribute(telemetry.AttrLLMCompletionTokens, res.CompletionTokens)
		turnSpan.SetAttribute(telemetry.AttrLLMCostUSD, res.CostUSD)

		if res.SessionID != "" {
			task.SessionID = res.SessionID
			_ = e.db.UpdateTaskSession(ctx, task.ID, res.SessionID)
		}

		_ = e.db.UpdateTaskTotals(ctx, task.ID, res.PromptTokens, res.CompletionTokens, res.CostUSD)

		if execErr != nil {
			turnSpan.End(telemetry.StatusError, execErr.Error())
			_ = e.db.LogEvent(ctx, task.ID, "agent_error", map[string]any{"strike": strike, "error": execErr.Error()})
		} else {
			turnSpan.End(telemetry.StatusOK, "")
		}

		// 4. Run verification gate
		gateSpan := e.tracer.StartSpan(task.ID, rootSpan.SpanID, "gate.verify", telemetry.SpanKindChain)
		_ = e.db.UpdateTaskStatus(ctx, task.ID, "verifying")

		vRes, vErr := e.verifier.Verify(ctx, task.WorktreePath)

		verifLog := ""
		verifExit := 0
		passed := false
		if vErr == nil && vRes != nil {
			verifLog = vRes.Log
			verifExit = vRes.ExitCode
			passed = vRes.Passed
		} else if vErr != nil {
			verifLog = vErr.Error()
			verifExit = 1
		}

		_ = e.db.CompleteTaskRun(ctx, runID, res.ExitCode, res.PromptTokens, res.CompletionTokens, res.CacheReadTokens, res.CostUSD, verifExit, verifLog, logBuf.String())

		if !passed {
			gateSpan.End(telemetry.StatusError, verifLog)
			lastFeedbackLog = verifLog
			_ = e.db.LogEvent(ctx, task.ID, "verification_failed", map[string]any{"strike": strike, "log": verifLog})
			continue
		}
		gateSpan.End(telemetry.StatusOK, "")

		// 5. A2A Peer Code Review (if bridge configured)
		if e.a2aBridge != nil {
			revSpan := e.tracer.StartSpan(task.ID, rootSpan.SpanID, "a2a.review", telemetry.SpanKindAgent)
			revSpan.SetAttribute("reviewer", e.reviewerAgent)

			diffCmd := exec.CommandContext(ctx, "git", "-C", task.WorktreePath, "diff", "origin/main...HEAD")
			diffOut, _ := diffCmd.CombinedOutput()

			reviewReq := a2a.SendMessageRequest{
				JSONRPC: "2.0",
				ID:      fmt.Sprintf("rev-%d", time.Now().UnixNano()),
				Method:  "SendMessage",
				Params: a2a.MessageParams{
					Sender:    task.Agent,
					Recipient: e.reviewerAgent,
					ContextID: task.ID,
					Message: a2a.A2AMessagePayload{
						Role: "user",
						Parts: []map[string]any{
							{"type": "text", "text": fmt.Sprintf("Please review implementation for: %s", task.Title)},
							{"type": "diff", "text": string(diffOut)},
						},
					},
				},
			}

			revResp, revErr := e.a2aBridge.HandleMessage(reviewReq)
			if revResp != nil && (revResp.Result.Task.PromptTokens > 0 || revResp.Result.Task.CompletionTokens > 0) {
				_ = e.db.UpdateTaskTotals(ctx, task.ID, revResp.Result.Task.PromptTokens, revResp.Result.Task.CompletionTokens, revResp.Result.Task.CostUSD)
				task.TotalPromptTokens += revResp.Result.Task.PromptTokens
				task.TotalCompletionTokens += revResp.Result.Task.CompletionTokens
				task.TotalCostUSD += revResp.Result.Task.CostUSD
			}
			if revErr != nil || revResp == nil || revResp.Result.Task.Verdict != "APPROVED" {
				verdictErr := "Peer review requested changes"
				if revErr != nil {
					verdictErr = revErr.Error()
				}
				revSpan.End(telemetry.StatusError, verdictErr)
				lastFeedbackLog = verdictErr
				_ = e.db.LogEvent(ctx, task.ID, "review_changes_requested", map[string]any{"strike": strike, "reason": verdictErr})
				continue
			}
			revSpan.End(telemetry.StatusOK, "APPROVED")
		}

		// Rebase check before human gate
		_, _ = e.verifier.CheckAndRebase(ctx, task.WorktreePath, task.BaseBranch)

		// Commit any remaining uncommitted work on the task branch before review
		_ = exec.CommandContext(ctx, "git", "-C", task.WorktreePath, "add", "-A").Run()
		_ = exec.CommandContext(ctx, "git", "-C", task.WorktreePath, "commit", "-m", fmt.Sprintf("feat: %s", task.Title)).Run()

		rootSpan.End(telemetry.StatusOK, "Passed verification and peer review")
		_ = e.worktreeMgr.SyncCache(task.RepoPath, task.WorktreePath)
		_ = e.db.UpdateTaskStatus(ctx, task.ID, "needs_review")
		if e.retroWorker != nil {
			_ = e.retroWorker.ProcessTaskRun(ctx, task, strike)
		}
		_ = e.db.LogEvent(ctx, task.ID, "verification_passed", map[string]any{"strike": strike})
		if e.eventHub != nil {
			e.eventHub.Broadcast(events.Event{
				Type:   events.TypeGateApprovalRequired,
				TaskID: task.ID,
				Payload: map[string]any{
					"branch":  task.TaskBranch,
					"summary": "Passed automated verification and peer review.",
				},
			})
		}
		return nil
	}

	rootSpan.End(telemetry.StatusError, "Maximum repair strikes exceeded")
	if e.retroWorker != nil {
		_ = e.retroWorker.ProcessTaskRun(ctx, task, maxStrikes)
	}

	if task.RetryCount < 3 {
		retries, _ := e.db.IncrementTaskRetry(ctx, task.ID)
		task.RetryCount = retries
		_ = e.db.UpdateTaskStatus(ctx, task.ID, "pending")
		_ = e.db.LogEvent(ctx, task.ID, "task_retry_scheduled", map[string]any{"retry": task.RetryCount})
		if e.eventHub != nil {
			e.eventHub.Broadcast(events.Event{
				Type:   events.TypeTaskStatus,
				TaskID: task.ID,
				Payload: map[string]any{
					"status": "pending",
					"retry":  task.RetryCount,
				},
			})
		}
		return fmt.Errorf("task %s attempt failed, scheduled auto-retry %d/3", task.ID, task.RetryCount)
	}

	// 3 retries exhausted: check for pending dependents
	hasDeps, _ := e.db.HasPendingDependents(ctx, task.ID)
	if hasDeps {
		_ = e.db.UpdateTaskStatus(ctx, task.ID, "needs_review")
		_ = e.db.LogEvent(ctx, task.ID, "task_blocked_dependents", map[string]any{"retries": task.RetryCount})
		if e.eventHub != nil {
			e.eventHub.Broadcast(events.Event{
				Type:   events.TypeGateApprovalRequired,
				TaskID: task.ID,
				Payload: map[string]any{
					"summary": fmt.Sprintf("Task %s failed after %d retries and blocks dependent tasks; requires human intervention", task.ID, task.RetryCount),
				},
			})
		}
		return fmt.Errorf("task %s failed after %d retries; blocked dependent tasks require human intervention", task.ID, task.RetryCount)
	}

	_ = e.db.UpdateTaskStatus(ctx, task.ID, "failed")
	_ = e.db.LogEvent(ctx, task.ID, "task_failed_final", map[string]any{"retries": task.RetryCount})
	return fmt.Errorf("task %s failed: maximum %d verification repair strikes exceeded after %d retries", task.ID, maxStrikes, task.RetryCount)
}

// ReconcileOrphanedTasks marks tasks stuck in 'running' or 'verifying' as 'failed'
// (interrupted/orphaned) when no process is actively executing them.
func (e *Engine) ReconcileOrphanedTasks(ctx context.Context) ([]string, error) {
	dangling, err := e.db.GetDanglingTasks(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch dangling tasks: %w", err)
	}

	var reconciled []string
	for _, task := range dangling {
		_ = e.db.UpdateTaskStatus(ctx, task.ID, "failed")
		_ = e.db.LogEvent(ctx, task.ID, "task_orphaned_reconciled", map[string]any{
			"previous_status": task.Status,
			"reason":          "process terminated or interrupted",
		})
		reconciled = append(reconciled, task.ID)
	}

	return reconciled, nil
}

// RecoverDanglingTasks finds any tasks interrupted in running or verifying state and resumes them.
func (e *Engine) RecoverDanglingTasks(ctx context.Context) error {
	dangling, err := e.db.GetDanglingTasks(ctx)
	if err != nil {
		return fmt.Errorf("failed to fetch dangling tasks: %w", err)
	}

	for _, task := range dangling {
		_ = e.db.LogEvent(ctx, task.ID, "resuming_dangling_task", map[string]any{"session_id": task.SessionID})
		if err := e.ExecuteTask(ctx, task); err != nil {
			return err
		}
	}

	return nil
}

// ApproveTask merges task branch into base branch, or approves a spec_review gate.
func (e *Engine) ApproveTask(ctx context.Context, taskID string) error {
	task, err := e.db.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("task not found: %w", err)
	}

	// If task is in spec_review, human override approves the spec and continues code execution
	if task.Status == "spec_review" {
		_ = e.db.LogEvent(ctx, task.ID, "egm_spec_approved", map[string]any{"override": true})
		_ = e.db.UpdateTaskStatus(ctx, task.ID, "pending")
		go func() {
			currentTask, err := e.db.GetTask(context.Background(), taskID)
			if err == nil {
				_ = e.ExecuteTask(context.Background(), currentTask)
			}
		}()
		return nil
	}

	// 1. Rebase task branch onto base branch first if base advanced
	if task.WorktreePath != "" {
		_, _ = e.verifier.CheckAndRebase(ctx, task.WorktreePath, task.BaseBranch)
	}

	// 2. Checkout base branch in main repo
	checkoutCmd := exec.CommandContext(ctx, "git", "-C", task.RepoPath, "checkout", task.BaseBranch)
	if out, err := checkoutCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git checkout %s failed: %s (%w)", task.BaseBranch, string(out), err)
	}

	// 3. Squash merge task branch
	mergeCmd := exec.CommandContext(ctx, "git", "-C", task.RepoPath, "merge", "--squash", task.TaskBranch)
	if out, err := mergeCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git merge --squash failed: %s (%w)", string(out), err)
	}

	commitCmd := exec.CommandContext(ctx, "git", "-C", task.RepoPath, "commit", "-m", fmt.Sprintf("feat: %s (task %s)", task.Title, task.ID))
	_ = commitCmd.Run()

	// 4. Remove worktree
	if task.WorktreePath != "" {
		_ = e.worktreeMgr.Remove(task.RepoPath, task.WorktreePath, task.TaskBranch, false)
	}

	_ = e.db.UpdateTaskStatus(ctx, task.ID, "completed")
	_ = e.db.LogEvent(ctx, task.ID, "task_approved_and_merged", nil)

	return nil
}

// GetTaskDiff returns git diff between worktree and base branch.
func (e *Engine) GetTaskDiff(ctx context.Context, taskID string) (string, error) {
	task, err := e.db.GetTask(ctx, taskID)
	if err != nil {
		return "", fmt.Errorf("task not found: %w", err)
	}

	if task.WorktreePath == "" {
		return "", nil
	}

	base := task.BaseBranch
	if base == "" {
		base = "main"
	}

	cmd := exec.CommandContext(ctx, "git", "-C", task.WorktreePath, "diff", base)
	out, err := cmd.CombinedOutput()
	if err != nil {
		cmdFallback := exec.CommandContext(ctx, "git", "-C", task.WorktreePath, "diff", "HEAD")
		fallbackOut, _ := cmdFallback.CombinedOutput()
		return string(fallbackOut), nil
	}

	return string(out), nil
}

// AbortTask cancels a task, cleans up its sandbox, and marks status as aborted.
func (e *Engine) AbortTask(ctx context.Context, taskID string) error {
	task, err := e.db.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("task not found: %w", err)
	}

	if task.WorktreePath != "" {
		_ = e.worktreeMgr.Remove(task.RepoPath, task.WorktreePath, task.TaskBranch, false)
	}

	_ = e.db.UpdateTaskStatus(ctx, task.ID, "aborted")
	_ = e.db.LogEvent(ctx, task.ID, "task_aborted", nil)

	if e.eventHub != nil {
		e.eventHub.Broadcast(events.Event{
			Type:   events.TypeTaskStatus,
			TaskID: task.ID,
			Payload: map[string]any{
				"status": "aborted",
			},
		})
	}

	return nil
}

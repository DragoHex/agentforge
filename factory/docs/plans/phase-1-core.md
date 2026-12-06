# Phase 1: Local Core Engine, Sandcastle Worktree Sandbox & Single-Agent SDLC Loop

Comprehensive technical specification for Phase 1 of the software factory: single-machine execution, Go-based task daemon & CLI interface, Sandcastle Git worktree isolation, Claude Code CLI adapter, spec ingestion, environment sanitation, and unified SDLC quality gates.

---

## 1. Phase Objectives & Boundaries

- **Execution Boundary**: Strictly single-machine (local workstation or dev server).
- **Agent Focus**: Master a single reliable agent loop (**Claude Code CLI**) before adding multi-agent protocols.
- **Language Stack**:
  - Core engine: **Go (Golang 1.23+)** single static binary (`cmd/factory/main.go`).
  - Verification & Gates: Shell (`sh`/`bash`) and `Makefile` from `factory/sdlc/`.
- **Memory Footprint Ceiling**: **<25MB RAM** total for the core daemon process.

---

## 2. Architecture & File Structure

```mermaid
flowchart TD
    subgraph CLIInterface [Developer CLI Surface: cmd/factory]
        CLIRun["factory run <spec.md | prompt>"]
        CLIDaemon["factory daemon"]
    end

    subgraph CoreEngine [Go Engine Process - internal/]
        HTTP["HTTP API Server (:8080) & Unix Domain Socket"]
        TaskEngine["Task State Machine & Scheduler"]
        SpecParser["Spec Ingestion (factory/sdlc/specs/*.md)"]
        DB[(SQLite WAL: factory.db)]
        WorktreeMgr["Sandcastle Worktree Manager"]
        Projector["Context Projector (.factory/ -> CLAUDE.md)"]
        ClaudeAdapter["Claude CLI Runner (internal/adapters/claude.go)"]
        Verifier["Unified SDLC Verifier (gate.sh & test-lock.sh)"]
    end

    subgraph HostFS [Host Filesystem]
        Repo[".git/ (Primary Host Repository)"]
        Sandboxes["/tmp/factory/sandboxes/task-{id}/"]
        FactoryStore[".factory/memory.md & .factory/skills/"]
    end

    CLIRun --> TaskEngine
    CLIDaemon --> HTTP
    HTTP --> TaskEngine
    SpecParser --> TaskEngine
    TaskEngine --> DB
    TaskEngine --> WorktreeMgr
    WorktreeMgr -->|git worktree add| Sandboxes
    Repo -.-> WorktreeMgr
    TaskEngine --> Projector
    FactoryStore --> Projector
    Projector -->|Write CLAUDE.md & .claude/hooks| Sandboxes
    TaskEngine --> ClaudeAdapter
    ClaudeAdapter -->|Execute in sandbox| Sandboxes
    TaskEngine --> Verifier
    Verifier -->|make verify & gate.sh| Sandboxes
```

### Proposed Directory Layout
```text
factory/
├── cmd/
│   └── factory/
│       └── main.go                 # CLI subcommands: run, daemon
├── internal/
│   ├── api/
│   │   ├── server.go               # HTTP API server & route handlers
│   │   └── handlers.go             # POST /api/tasks, GET /api/tasks/{id}, etc.
│   ├── config/
│   │   └── config.go               # Configuration parser (.factory/config.yaml)
│   ├── db/
│   │   ├── db.go                   # SQLite connection with WAL & busy_timeout
│   │   └── schema.sql              # Database DDL
│   ├── worktree/
│   │   └── worktree.go             # Sandcastle-style Git worktree isolation
│   ├── projector/
│   │   └── projector.go            # Translates .factory/ to CLAUDE.md
│   ├── adapters/
│   │   ├── adapter.go              # AgentAdapter interface
│   │   └── claude.go               # Claude Code CLI runner with token & env controls
│   ├── verifier/
│   │   └── verifier.go             # Executes make verify & scripts/gate.sh
│   └── engine/
│       ├── engine.go               # Task lifecycle coordinator & repair loop
│       └── spec.go                 # Markdown spec ingestion parser
└── sdlc/                           # Single source of truth for SDLC gates
    ├── Makefile                    # Stack contract (make verify)
    ├── scripts/
    │   ├── gate.sh                 # Quality gate (diff limit, no skipped tests, protected paths)
    │   └── test-lock.sh            # SHA hash test-locking & anti-tamper restore
    └── .claude/hooks/
        ├── guard.sh                # PreToolUse shell & protected path guard
        └── stop-verify.sh          # Stop hook blocking exit while red
```

---

## 3. Database Schema (`internal/db/schema.sql`)

Uses modern SQLite with WAL mode (`PRAGMA journal_mode=WAL;`).

```sql
CREATE TABLE IF NOT EXISTS tasks (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    prompt TEXT NOT NULL,
    spec_path TEXT,                     -- Path to source spec in factory/sdlc/specs/
    repo_path TEXT NOT NULL,
    base_branch TEXT NOT NULL DEFAULT 'main',
    task_branch TEXT NOT NULL,
    agent TEXT NOT NULL DEFAULT 'claude',
    tier TEXT NOT NULL DEFAULT 'fast',  -- 'frontier', 'fast'
    status TEXT NOT NULL DEFAULT 'pending', -- 'pending','running','verifying','needs_review','completed','failed','aborted'
    worktree_path TEXT,
    session_id TEXT,                    -- Active CLI session UUID for resumption
    total_prompt_tokens INTEGER DEFAULT 0,
    total_completion_tokens INTEGER DEFAULT 0,
    total_cost_usd REAL DEFAULT 0.0,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS task_runs (
    id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    attempt_number INTEGER NOT NULL DEFAULT 1,
    session_id TEXT,                    -- Run-specific CLI session ID
    prompt_tokens INTEGER DEFAULT 0,
    completion_tokens INTEGER DEFAULT 0,
    cache_read_tokens INTEGER DEFAULT 0,
    cost_usd REAL DEFAULT 0.0,
    exit_code INTEGER,
    stdout_log_path TEXT,
    stderr_log_path TEXT,
    verification_exit_code INTEGER,
    verification_log_path TEXT,
    started_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    completed_at TIMESTAMP
);

CREATE TABLE IF NOT EXISTS task_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,           -- 'status_change', 'log_chunk', 'gate_passed', 'error'
    payload JSON NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

---

## 4. Developer CLI Interface (`cmd/factory/main.go`)

Developers interact through simple subcommands without writing manual `curl` commands:

```text
USAGE:
  factory run [options] <spec.md | "prompt">   # Execute a task in an isolated sandbox
  factory daemon [options]                     # Start the background daemon on :8080
  factory tasks [list|status <id>]             # Inspect task queue and status
```

### Direct CLI Execution Flow (`factory run`)
1. Parses argument: if file exists and ends with `.md`, ingests via `internal/engine/spec.go`. Otherwise, treats argument as a raw prompt string.
2. Creates isolated Git worktree: `/tmp/factory/sandboxes/task-{id}`.
3. Injects canonical context and Claude guard hooks.
4. Executes Claude Code CLI, streaming live colored output to terminal stdout.
5. Runs deterministic quality gate (`make verify && scripts/gate.sh`).
6. If gate passes, prints git diff summary and prompts user for one-key squash merge or rejection.

---

## 5. Spec Ingestion (`internal/engine/spec.go`)

Parses feature specifications from `factory/sdlc/specs/*.md` directly into structured tasks:

```go
package engine

import (
	"bufio"
	"os"
	"strings"
)

type ParsedSpec struct {
	Title              string
	Goal               string
	AcceptanceCriteria []string
	Tasks              []string
}

func ParseSpecFile(path string) (*ParsedSpec, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	spec := &ParsedSpec{}
	scanner := bufio.NewScanner(file)
	currentSection := ""

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "# ") {
			spec.Title = strings.TrimPrefix(line, "# ")
			continue
		}
		if strings.HasPrefix(line, "## ") {
			currentSection = strings.ToLower(strings.TrimPrefix(line, "## "))
			continue
		}

		switch currentSection {
		case "goal":
			if line != "" {
				spec.Goal += line + " "
			}
		case "acceptance criteria":
			if strings.HasPrefix(line, "- AC-") {
				spec.AcceptanceCriteria = append(spec.AcceptanceCriteria, line)
			}
		case "tasks":
			if strings.HasPrefix(line, "- [ ]") {
				task := strings.TrimSpace(strings.TrimPrefix(line, "- [ ]"))
				spec.Tasks = append(spec.Tasks, task)
			}
		}
	}

	return spec, scanner.Err()
}
```

---

## 6. Sandcastle Worktree Sandboxing (`internal/worktree/worktree.go`)

Guarantees complete disk isolation on the host filesystem without Docker container overhead:

```go
package worktree

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type Manager struct {
	BaseDir string // /tmp/factory/sandboxes
}

func NewManager(baseDir string) (*Manager, error) {
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return nil, err
	}
	return &Manager{BaseDir: baseDir}, nil
}

func (m *Manager) Create(taskID, repoPath, baseBranch string) (string, string, error) {
	branchName := fmt.Sprintf("factory/%s", taskID)
	worktreePath := filepath.Join(m.BaseDir, taskID)

	cmd := exec.Command("git", "-C", repoPath, "worktree", "add", "-b", branchName, worktreePath, baseBranch)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("failed to create worktree: %s (%w)", string(out), err)
	}

	return worktreePath, branchName, nil
}

func (m *Manager) Remove(repoPath, worktreePath, branchName string, keepBranch bool) error {
	cmd := exec.Command("git", "-C", repoPath, "worktree", "remove", "--force", worktreePath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to remove worktree: %s (%w)", string(out), err)
	}

	if !keepBranch {
		_ = exec.Command("git", "-C", repoPath, "branch", "-D", branchName).Run()
	}
	return nil
}
```

---

## 7. Claude Code CLI Adapter & Secrets Sanitation (`internal/adapters/claude.go`)

### Environment Sanitation
To prevent leaking sensitive environment variables or reading untrusted local configurations, the adapter uses a strict environment whitelist:
- **Allowed Keys**: `PATH`, `HOME`, `USER`, `LANG`, `TERM`, `ANTHROPIC_API_KEY`.
- **Blocked**: All `.env*` files, local credential dumps, and unrelated tokens.
- **Hook Protection**: `.claude/hooks/guard.sh` blocks any tool call attempting to read `.env` or run destructive bash commands.

### Truncated JSON & Token Extraction
If a process times out or terminates abruptly, `json.Unmarshal` will fail. The adapter implements regex fallback extraction:

```go
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
)

type ClaudeAdapter struct {
	binaryPath string
}

var (
	reSessionID = regexp.MustCompile(`"session_id":\s*"([^"]+)"`)
	reTotalCost = regexp.MustCompile(`"total_cost_usd":\s*([0-9.]+)`)
	reInTokens  = regexp.MustCompile(`"input_tokens":\s*([0-9]+)`)
	reOutTokens = regexp.MustCompile(`"output_tokens":\s*([0-9]+)`)
)

func (a *ClaudeAdapter) Execute(ctx context.Context, cfg RunConfig) (ExecutionResult, error) {
	args := []string{"-p", cfg.Prompt, "--output-format", "json"}
	if cfg.Tier == "frontier" {
		args = append(args, "--model", "claude-3-7-sonnet")
	} else {
		args = append(args, "--model", "claude-3-5-haiku")
	}
	if cfg.ResumeSessionID != "" {
		args = append(args, "--resume", cfg.ResumeSessionID)
	}

	cmd := exec.CommandContext(ctx, a.binaryPath, args...)
	cmd.Dir = cfg.WorktreePath

	// Sanitize environment variables
	allowedEnv := []string{"PATH", "HOME", "USER", "LANG", "TERM", "ANTHROPIC_API_KEY"}
	for _, key := range allowedEnv {
		if val, exists := os.LookupEnv(key); exists {
			cmd.Env = append(cmd.Env, key+"="+val)
		}
	}

	var stdoutBuf bytes.Buffer
	multiOut := io.MultiWriter(cfg.LogWriter, &stdoutBuf)
	cmd.Stdout = multiOut
	cmd.Stderr = cfg.LogWriter

	res := ExecutionResult{}
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		res.ExitCode = exitErr.ExitCode()
	}

	// 1. Try standard JSON parse
	type claudeOut struct {
		SessionID    string  `json:"session_id"`
		TotalCostUSD float64 `json:"total_cost_usd"`
		Usage        struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	var parsed claudeOut
	if parseErr := json.Unmarshal(stdoutBuf.Bytes(), &parsed); parseErr == nil {
		res.SessionID = parsed.SessionID
		res.PromptTokens = parsed.Usage.InputTokens
		res.CompletionTokens = parsed.Usage.OutputTokens
		res.CostUSD = parsed.TotalCostUSD
	} else {
		// 2. Fallback regex recovery on truncated/crashed output
		raw := stdoutBuf.String()
		if m := reSessionID.FindStringSubmatch(raw); len(m) > 1 {
			res.SessionID = m[1]
		}
		if m := reTotalCost.FindStringSubmatch(raw); len(m) > 1 {
			res.CostUSD, _ = strconv.ParseFloat(m[1], 64)
		}
		if m := reInTokens.FindStringSubmatch(raw); len(m) > 1 {
			res.PromptTokens, _ = strconv.Atoi(m[1])
		}
		if m := reOutTokens.FindStringSubmatch(raw); len(m) > 1 {
			res.CompletionTokens, _ = strconv.Atoi(m[1])
		}
	}

	return res, err
}
```

---

## 8. Crash Recovery & Resumption

Worktrees and uncommitted changes survive across process restarts:
1. `tasks.session_id` is checkpointed after every invocation.
2. On engine startup, a sweeper finds dangling tasks in `running` or `verifying`.
3. If `session_id` is recorded, adapter resumes via `claude -p "System restarted. Resume." --resume <session_id>`.
4. If session context is expired/corrupted, engine runs `git diff origin/main` in the worktree, synthesizes an uncommitted diff continuation prompt, and resumes in the preserved worktree without re-doing existing work.

---

## 9. Unified SDLC Verification & Pre-Merge Rebase

Single source of truth via `factory/sdlc/`:

```mermaid
sequenceDiagram
    participant Engine as Task Engine
    participant Sandbox as Worktree Sandbox
    participant Gate as factory/sdlc/scripts/gate.sh

    Engine->>Sandbox: Execute make verify
    alt make verify fails
        Sandbox-->>Engine: Non-zero exit code
        Engine->>Engine: Feed failure logs back to agent (Strike 1..3)
    else make verify passes
        Engine->>Gate: Execute scripts/gate.sh
        alt gate.sh fails (diff > 600, skipped tests, locked test tamper)
            Gate-->>Engine: Exit Code 1
            Engine->>Sandbox: scripts/test-lock.sh restore
            Engine->>Engine: Re-prompt agent with gate violation
        else gate.sh passes
            Engine->>Sandbox: git merge-base --is-ancestor origin/main HEAD
            alt Branch is behind origin/main
                Engine->>Sandbox: git rebase origin/main
            end
            Engine->>Engine: Mark task "needs_review"
        end
    end
```

---

## 10. Acceptance Criteria for Phase 1

1. **CLI & Daemon Usability**:
   - Running `factory run "Fix bug in auth"` creates an isolated worktree and executes the full agent loop.
   - Running `factory run factory/sdlc/specs/my-feature.md` ingests acceptance criteria and tasks.
   - Resident daemon memory remains strictly `< 25MB`.

2. **Sandcastle Isolation**:
   - Spawns Git worktrees under `/tmp/factory/sandboxes/task-{id}`.
   - Preserves host user `UID:GID`.

3. **Deterministic SDLC Gate**:
   - Successfully executes `make verify` and `scripts/gate.sh`.
   - Restores modified test locks via `scripts/test-lock.sh restore`.
   - Enforces diff line cap (<600 lines) and blocks skipped tests.

4. **Robust Accounting & Recovery**:
   - Extracts prompt/completion tokens and cost via JSON and regex fallback.
   - Resumes interrupted runs via `--resume <session_id>` or uncommitted diff fallback without starting from scratch.
   - Automatically attempts a rebase against `origin/main` before human gate.

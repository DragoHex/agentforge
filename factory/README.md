[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (4106 tok)
[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (4327 tok)
[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (4298 tok)
[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (4384 tok)
[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (4301 tok)
[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (3871 tok)
[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (2978 tok)
# AgentForge Software Factory

A lightweight, high-performance Software Factory built in Go (Golang 1.27+). Designed to orchestrate coding agents in isolated Git worktrees, enforce deterministic SDLC verification gates, track tokens and costs programmatically, coordinate peer agents via Google A2A protocol, capture hierarchical OpenInference execution traces, and provide resilient crash recovery with zero container overhead.

Resident daemon memory footprint: **< 25MB RAM** (benchmarked at ~16.1MB RSS with A2A router and tracer active).

---

## Architecture Overview

```
                                 ┌───────────────────────────┐
                                 │     factory CLI / API     │
                                 │  (run, daemon, tasks)     │
                                 └─────────────┬─────────────┘
                                               │
                                               ▼
                                 ┌───────────────────────────┐
                                 │       Engine Core         │
                                 │   (internal/engine)       │
                                 └──────┬──────┬──────┬──────┘
                                        │      │      │
             ┌──────────────────────────┘      │      └──────────────────────────┐
             ▼                                 ▼                                 ▼
┌──────────────────────────┐     ┌──────────────────────────┐     ┌──────────────────────────┐
│   Worktree Sandboxes     │     │     SQLite WAL Store     │     │      Agent Adapters      │
│   (internal/worktree)    │     │      (internal/db)       │     │   (internal/adapters)    │
│  /tmp/factory/sandboxes/ │     │ tasks, runs, spans, a2a  │     │   Claude, Cursor, Agy    │
└────────────┬─────────────┘     └─────────────┬────────────┘     └──────────────┬───────────┘
             │                                 │                                 │
             │                                 ▼                                 │
             │                   ┌──────────────────────────┐                    │
             │                   │  OpenInference Telemetry │                    │
             │                   │   (internal/telemetry)   │                    │
             │                   │   in-process OTel tracer │                    │
             │                   └──────────────────────────┘                    │
             │                                                                   │
             └─────────────────────────────────┬─────────────────────────────────┘
                                               │
                                               ▼
                                 ┌───────────────────────────┐
                                 │ Google A2A Router/Bridge  │
                                 │     (internal/a2a)        │
                                 │  builder <-> reviewer     │
                                 └─────────────┬─────────────┘
                                               │
                                               ▼
                                 ┌───────────────────────────┐
                                 │   SDLC Quality Gates      │
                                 │   (internal/verifier)     │
                                 │   make verify + gate.sh   │
                                 └───────────────────────────┘
```

### Key Subsystems

1. **Sandcastle Git Worktree Isolation (`internal/worktree`)**:
   - Spawns isolated checkouts at `/tmp/factory/sandboxes/task-{id}` on branch `factory/{task-id}`.
   - Preserves host user `UID:GID` (eliminates Docker permission conflicts and slow startup).
   - Fast teardown and optional branch cleanup on task completion or abort.

2. **Durable SQLite State Machine (`internal/db`)**:
   - Embedded pure-Go SQLite (`modernc.org/sqlite`, zero CGO dependency).
   - Operates in WAL mode with busy timeout handling.
   - Persists tasks, run attempts, token metrics, OpenInference trace `spans`, and `a2a_messages`.

3. **Pluggable Agent Adapters (`internal/adapters`)**:
   - Supported agents:
     - **Claude Code CLI** (`claude`): `--model claude-3-7-sonnet` (frontier), `--model claude-3-5-haiku` (fast).
     - **Cursor Agent CLI** (`cursor-agent`): `--model o3-mini` (frontier), `--model gpt-4o-mini` (fast).
     - **Agy / Aider CLI** (`agy`): `--model claude-3-7-sonnet` (frontier), `--model gpt-4o-mini` (fast).
   - Strict environment whitelisting (`PATH`, `HOME`, `USER`, `LANG`, `TERM`, `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`). Blocks `.env*` files.
   - Programmatic token extraction with regex fallback recovery for truncated/interrupted JSON output.

4. **Google Agent2Agent (A2A) Collaboration (`internal/a2a`)**:
   - Published Agent Cards at `/.well-known/agent-card.json`.
   - Core RPC endpoint `POST /a2a/v1/message:send` over HTTP+JSON / JSON-RPC 2.0.
   - Autonomous Peer Code Review: Builder agent (`claude`) finishes edits -> Reviewer agent (`cursor-agent`) reviews diff against acceptance criteria -> returns `APPROVED` or `CHANGES_REQUESTED`.
   - Subtask delegation: Primary agents delegate sub-problems to specialists with parent-child tracking in SQLite (`parent_task_id`).

5. **Embedded OpenInference Telemetry (`internal/telemetry`)**:
   - In-process Go tracer (`go.opentelemetry.io/otel`) streaming spans into SQLite `spans` table with <2MB RAM overhead.
   - OpenInference semantic attributes: `AGENT`, `TOOL`, `LLM`, `CHAIN`, `INTERNAL` spans recording model, tokens, costs, parameters, and error events.

6. **Deterministic SDLC Quality Gates (`factory/sdlc/`)**:
   - Stack contract via `Makefile` (`make verify`: fmt-check, lint, typecheck, test, build).
   - Test-locking (`scripts/test-lock.sh`): SHA-hashes reviewed test files to `.agent/tests.lock`; restores tampered tests automatically.
   - Quality gates (`scripts/gate.sh`): Enforces max diff cap (<600 lines), blocks newly added skipped/disabled tests, guards pipeline configuration files.
   - Pre-merge rebase check: Ensures branch is rebased on `origin/main` before human review.

7. **Code Intelligence & Trace-Driven Self-Learning (`internal/retro`, `internal/db`)**:
   - **`lean-ctx` integration**: Automatic prompt priming with symbol caller/callee trees (`ctx_callgraph`), blast-radius analysis (`ctx_impact`), and compact reads (`ctx_read`).
   - **SQLite FTS5 Knowledge Search**: Sub-millisecond BM25 keyword search over skills, invariants, and trajectories (<4MB RAM).
   - **Golden Trajectory Bank (`.factory/trajectories/`)**: Serializes verified passing execution traces into OpenInference JSONL files for few-shot prompt injection.
   - **Asynchronous Retrospective Miner**: Mines causal error chains on verification friction (`attempts >= 2`) to distill repo invariants (`memory.md`) and procedural playbooks (`skills/`).
   - **Skill Governance**: Automatic pruning of unreferenced skills older than 30 days and deduplication via `absorbed_into`.

---

## Directory Structure

```text
factory/
├── cmd/
│   └── factory/
│       └── main.go                 # CLI entrypoint (run, daemon, tasks)
├── internal/
│   ├── a2a/
│   │   ├── types.go                # A2A protocol request/response models & Agent Card
│   │   ├── server.go               # A2A HTTP router & /.well-known/agent-card.json
│   │   └── bridge.go               # A2A peer code review & delegation bridge
│   ├── adapters/
│   │   ├── adapter.go              # AgentAdapter interface & RunConfig
│   │   ├── claude.go               # Claude Code CLI runner & token parser
│   │   ├── cursor.go               # Cursor Agent CLI runner & token parser
│   │   └── agy.go                  # Agy / Aider CLI runner & token parser
│   ├── api/
│   │   ├── server.go               # HTTP API server & route router
│   │   └── handlers.go             # Handlers for /health, /api/tasks/*, /api/tasks/{id}/spans
│   ├── db/
│   │   ├── db.go                   # SQLite engine, CRUD, spans & A2A queries
│   │   ├── fts.go                  # SQLite FTS5 BM25 knowledge search
│   │   └── schema.sql              # Database DDL (tasks, runs, events, spans, a2a, fts)
│   ├── egm/
│   │   ├── drafter.go              # Elephant Frontier spec drafter (docs/designs/<slug>.md)
│   │   ├── reviewer.go             # Parallel 4-lens Goldfish review swarm & report compiler
│   │   ├── gate.go                 # Pre-flight readiness gate evaluator (zero-blocker threshold)
│   │   ├── embed.go                # Embedded personas & document standards
│   │   └── types.go                # EGM findings, severities & review models
│   ├── engine/
│   │   ├── engine.go               # Task lifecycle coordinator, tracing, & peer review gate
│   │   └── spec.go                 # Markdown spec ingestion parser
│   ├── events/
│   │   └── hub.go                  # Thread-safe pub-sub SSE broadcast hub
│   ├── projector/
│   │   └── projector.go            # Context projector (lore, hooks, CLAUDE.md)
│   ├── retro/
│   │   ├── governance.go           # Skill archival & deduplication (absorbed_into)
│   │   └── worker.go               # Trace-driven retrospective causal friction miner
│   ├── scaffold/
│   │   └── scaffold.go             # Project Makefile & AGENTS.md rule generator & stack detection
│   ├── telemetry/
│   │   ├── types.go                # OpenInference semantic conventions
│   │   ├── tracer.go               # Embedded in-process span collector
│   │   └── trajectory.go           # OpenInference JSONL Golden Trajectory Bank
│   ├── tui/
│   │   ├── model.go                # Bubble Tea v2 model & state reducer
│   │   ├── styles.go               # Retro CRT Lip Gloss v2 color palette
│   │   └── views.go                # Full-screen responsive tabs & panes
│   ├── verifier/
│   │   └── verifier.go             # SDLC gate executor & rebase checker
│   └── worktree/
│       └── worktree.go             # Sandcastle Git worktree manager
├── sdlc/                           # Integrated SDLC harness
│   ├── Makefile                    # Stack verification contract
│   ├── AGENTS.md                   # Agent guard rules
│   ├── CLAUDE.md                   # Rule import pointer
│   ├── scripts/
│   │   ├── gate.sh                 # Quality gate (diff limit, test protection)
│   │   ├── test-lock.sh            # SHA hash test-locking & anti-tamper
│   │   └── loop.sh                 # Inner loop script
│   ├── specs/
│   │   └── _template.md            # Feature specification template
│   └── .claude/
│       ├── settings.json           # Hook definitions
│       └── hooks/
│           ├── guard.sh            # PreToolUse shell & path guard
│           └── stop-verify.sh      # Stop hook blocking exit while red
├── skills/
│   ├── token-tracking/SKILL.md     # Token & cost extraction methodology
│   └── a2a-collaboration/SKILL.md  # Google A2A protocol specification
├── docs/
│   └── plans/                      # Phased architectural blueprints
│       ├── plan.md                 # Master 6-phase implementation roadmap
│       ├── phase-1-core.md         # Phase 1: Core Engine & SDLC Loop (Completed)
│       ├── phase-2-multiagent-telemetry.md # Phase 2: Multi-Agent & A2A (Completed)
│       ├── phase-3-dashboards.md   # Phase 3: Terminal UI Dashboard
│       ├── phase-4-learning.md     # Phase 4: Code Intelligence & Self-Learning
│       ├── phase-5-hybrid-models.md# Phase 5: Local Inference (Deferred)
│       └── phase-6-distributed.md  # Phase 6: Multi-Node Mesh (Deferred)
├── components.md                   # Open-source evaluation & adopt-vs-build matrix
├── research.md                     # Market survey of software factories
├── go.mod
└── go.sum
```

---

## CLI Usage

### Build Binary
```bash
cd factory
go build -o factory ./cmd/factory
```

### 1. Initialize Project Scaffolding (`factory init`)
Scaffolds a stack-tailored `Makefile` (with `verify` recipe) and canonical `AGENTS.md` guardrails for any project repository:
```bash
./factory init /path/to/my-project
```
*Note:* `factory run` automatically ensures these files exist before creating sandcastle worktrees.

### 2. Run Task Directly (`factory run`)
Executes an isolated task in a sandbox worktree:
```bash
# Using a raw prompt
./factory run "Fix race condition in auth token cache"

# Using a structured spec file
./factory run sdlc/specs/my-feature.md

# Optional flags
./factory run -repo /path/to/repo -tier frontier -agent claude -db ~/.factory/factory.db
./factory run -agent cursor -tier fast "Refactor database migrations"
./factory run -agent agy -tier fast "Add unit tests for token validator"
```

### 3. Start Background Daemon (`factory daemon`)
Runs the background daemon, HTTP API server, A2A protocol router, and startup recovery sweeper:
```bash
./factory daemon -port 8080 -db ~/.factory/factory.db
```

Endpoints:
- `GET /health`: Health status.
- `GET /.well-known/agent-card.json`: Google A2A Agent Card capability discovery.
- `POST /a2a/v1/message:send`: Google A2A JSON-RPC 2.0 message dispatch.
- `GET /api/events`: Real-time Server-Sent Events (SSE) stream.
- `GET /api/tasks`: List all tasks.
- `POST /api/tasks`: Create new task (broadcasts `task_created` on SSE).
- `GET /api/tasks/{id}`: Inspect specific task state.
- `GET /api/tasks/{id}/diff`: Retrieve git diff between sandbox worktree and base branch.
- `GET /api/tasks/{id}/logs`: Retrieve historical execution stdout logs across all attempts.
- `GET /api/tasks/{id}/spans`: Retrieve hierarchical OpenInference execution trace spans.
- `POST /api/tasks/{id}/preview`: Launch background HTTP static preview server for web projects.
- `DELETE /api/tasks/{id}/preview`: Terminate background static preview server.
- `POST /api/tasks/{id}/resume`: Resume interrupted task.
- `POST /api/tasks/{id}/approve`: Squash merge task branch to base branch.
- `POST /api/tasks/{id}/abort`: Abort task and clean up worktree sandbox.

### 4. Interactive Terminal UI Dashboard (`factory tui`)
Launches the full-screen, responsive retro CRT terminal dashboard built with **Bubble Tea v2 (`charm.land/bubbletea/v2`) & Lip Gloss v2 (`charm.land/lipgloss/v2`)**:
```bash
./factory tui -addr http://127.0.0.1:8080
```

Features & Hotkeys:
- **Responsive Layout**: Dynamically fills 100% of the terminal dimensions with side-by-side tasks pane and tabbed detail viewport.
- **Multi-Tab Detail Views**:
  - `[1]` **Logs Tab**: Real-time streaming chunks via SSE with historical log fallback.
  - `[2]` **Diff Tab**: Colorized syntax diff (additions green, deletions red, hunks cyan).
  - `[3]` **Traces Tab**: Hierarchical OpenInference span waterfall with execution durations in milliseconds.
  - `[4]` **Spec Tab**: Complete task prompt, acceptance criteria, branch, worktree path, and token/cost metrics.
- **Windowed Scrolling & Hotkeys**:
  - `[↑/↓]` or `[k/j]`: Navigate task queue (windowed scrolling; auto-fetches diffs, logs, and spans on cursor movement).
  - `[1..4]` or `[Tab]`: Switch tabs.
  - `[p]`: Launch live web preview server and open local browser.
  - `[pgup/pgdn]`: Scroll tab content.
  - `[R]`: Refresh task list from daemon HTTP API.
- **Actions & Status Feedback**:
  - `[a]`: Approve and squash-merge selected task into main (shows `[MERGED]` notification).
  - `[r]`: Resume crashed or interrupted task (shows `[RESUMED]` notification).
  - `[x]`: Abort / cancel selected task and remove worktree (shows `[ABORTED]` notification).
  - `[q]` or `[Ctrl+C]`: Quit dashboard.

### 5. Approve & Merge Tasks (`factory approve`)
Squash-merges and approves verified tasks in `needs_review` or `spec_review`:
```bash
./factory approve <task_id>
```

### 6. List Tasks (`factory tasks`)
Displays recorded task statuses, token counts, and USD costs:
```bash
./factory tasks
```

---

## Testing & Verification

Run the unit test suite with the race detector:
```bash
cd factory
go test -v -race -count=1 ./... -skip 'TestCursorAgent_3Instance_Integration|TestTUI_LiveCursorAgent_Integration|TestRetro_LiveCursorAgent_SelfImprovementLoop'
```

Run the live Cursor Agent integration tests:
```bash
# 3-instance concurrent delivery test
go test -v -timeout 180s -run TestCursorAgent_3Instance_Integration ./internal/engine

# Live SSE streaming & TUI approval integration test
go test -v -timeout 180s -run TestTUI_LiveCursorAgent_Integration ./internal/tui

# Live trace friction & self-learning loop integration test
go test -v -timeout 180s -run TestRetro_LiveCursorAgent_SelfImprovementLoop ./internal/retro

```

Run stack verification via the SDLC Makefile:
```bash
make -f sdlc/Makefile verify
```

Run the quality gate script:
```bash
bash sdlc/scripts/gate.sh
```

---

## Roadmap

| Phase | Description | Status |
| :--- | :--- | :--- |
| **Phase 1** | Local Core Engine, Sandcastle Worktrees & Single-Agent SDLC Loop | **Completed** |
[… truncated at ~4058 of 4946 tokens — use ctx_read with lines= parameter to see specific sections]

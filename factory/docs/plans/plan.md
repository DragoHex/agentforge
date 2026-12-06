[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (2030 tok)
# Distributed Software Factory: Phased Implementation Plan

Architectural roadmap for building a lightweight, high-performance software factory in **Go**, featuring a retro-themed Bubble Tea v2.1 terminal UI, pluggable agent CLIs, programmatic token tracking, crash recovery resumption, Google Agent2Agent (A2A) collaboration, embedded OpenInference execution tracing, trace-driven continuous self-learning via `lean-ctx`, rigorous SDLC gating (test-locking, diff caps, guard hooks), and deferred local inference and distributed mesh layers.

For component comparisons, footprint analysis, and adopt-vs-build rationales, see [components.md](../../components.md).

---

## 1. High-Level Phasing

```mermaid
flowchart LR
    Phase1["Phase 1: Local Core, Worktrees & SDLC Loop"] --> Phase2["Phase 2: Multi-Agent, A2A & Telemetry"]
    Phase2 --> Phase3["Phase 3: Retro Terminal Dashboard (TUI)"]
    Phase3 --> Phase4["Phase 4: Code Intelligence & Self-Learning"]
    Phase4 -.-> Phase5["Phase 5: Local Models (vLLM) [Deferred]"]
    Phase5 -.-> Phase6["Phase 6: Distributed Multi-Node Mesh [Deferred]"]
```

---

## 2. Phase Index & Detailed Specifications

Click through to each phase specification for exact data schemas, Go code snippets, wireframes, and acceptance criteria:

1. [**Phase 1: Local Core Engine, Sandcastle Worktree Sandbox & Single-Agent SDLC Loop**](phase-1-core.md)
   - Single-machine execution with primary CLI agent (**Claude Code CLI**).
   - Go 1.23+ daemon & developer CLI interface: `factory run [spec.md | "prompt"]`, `factory daemon`.
   - SQLite in WAL mode (`factory.db` with `tasks`, `task_runs`, `task_events`).
   - Sandcastle bind-mount Git worktree manager (`/tmp/factory/sandboxes/task-{id}`).
   - Spec Ingestion (`internal/engine/spec.go`): parses `factory/sdlc/specs/*.md` (Goal, Acceptance Criteria, Tasks) directly into SQLite.
   - Programmatic token & cost tracking (`usage.input_tokens`, `output_tokens`, `cost_usd`) with regex fallback for truncated JSON.
   - Crash recovery & agent resumption: persistent worktrees, native `--resume <session_id>`, uncommitted diff fallback.
   - Environment & secrets sanitation: whitelisted env keys (`PATH`, `HOME`, `ANTHROPIC_API_KEY`); blocks `.env*` via `.claude/hooks/guard.sh`.
   - **Unified SDLC Harness & Quality Gates (`factory/sdlc/`)**:
     - Stack contract via `Makefile` (`make verify`).
     - Test-lock mechanism (`scripts/test-lock.sh`): SHA-hashes reviewed test files to `.agent/tests.lock`; agent cannot alter or weaken tests; auto-restores on tamper.
     - Deterministic gate script (`scripts/gate.sh`): max 600 line diff cap, blocks skipping tests (`t.Skip`, `@pytest.mark.skip`, `it.skip`), guards protected paths (`Makefile`, `CLAUDE.md`, `.github/`).
     - Pre-merge rebase check: verifies ancestor relationship against `origin/main` before human gate.

2. [**Phase 2: Multi-Agent Adapters, Google A2A Collaboration & Embedded Telemetry**](phase-2-multiagent-telemetry.md)
   - Multi-agent CLI adapters: adding `cursor-agent` and `agy` alongside `claude`.
   - Dynamic model flavor flag mapping across tiers (`frontier`, `fast`, `local`).
   - In-process **Google Agent2Agent (A2A)** protocol router (`internal/a2a`):
     - Published Agent Cards at `/.well-known/agent-card.json`.
     - Core RPCs: `POST /a2a/v1/message:send` and `message:stream` over HTTP+JSON & JSON-RPC 2.0.
     - Autonomous Peer Code Review workflow: Builder agent (`claude`) finishes code -> Reviewer agent (`cursor-agent`) evaluates diff against acceptance criteria.
     - Subtask delegation workflow with parent-child hierarchy in SQLite (`parent_task_id`).
   - **Embedded OpenInference / OTel Telemetry (`internal/telemetry/`)**:
     - In-process Go tracer (`go.opentelemetry.io/otel`) streaming hierarchical spans into SQLite `spans` table with <2MB RAM overhead.
     - Standardized span kinds (`AGENT`, `TOOL`, `LLM`, `CHAIN`, `INTERNAL`) and OpenInference attributes.
     - Optional OTLP background forwarder to external backends (Langfuse / Phoenix / Jaeger).

3. [**Phase 3: Retro Terminal UI Dashboard (Go Bubble Tea v2.1) & SSE Stream**](phase-3-dashboards.md)
   - Go Server-Sent Events (SSE) streaming engine (`/api/events`) broadcasting task states, live diffs, token metrics, and `event: trace_span`.
   - Primary interface: **Go Bubble Tea v2.1 TUI (`factory tui`)** (`charm.land/bubbletea/v2` + `charm.land/lipgloss/v2`) compiled directly into single binary (<12MB RAM, zero npm/browser dependencies).
   - Live task kanban, token gauges, A2A review badges, and trace span waterfall toggle (`t`).
   - Human-in-the-loop keyboard action controls (`[A]` Approve & Merge, `[S]` Steer, `[R]` Resume, `[X]` Abort).
   - Optional lightweight SolidJS CRT web dashboard embedded via `//go:embed`.

4. [**Phase 4: Code Intelligence & Trace-Driven Continuous Self-Learning**](phase-4-learning.md)
   - Codebase intelligence leveraging **installed `lean-ctx` toolchain** (`ctx_callgraph`, `ctx_impact`, `ctx_read`) - zero custom AST parser maintenance.
   - Context Projector transpiling `.factory/memory.md` & `.factory/skills/` to target formats (`CLAUDE.md`, `.cursor/rules`, `AGENTS.md`).
   - **Trace-Driven Self-Improvement Loop**:
     - Retrospective worker queries SQLite `spans` to isolate causal error chains on verification failures (`strikes >= 2`).
     - Distills declarative repo lore into `.factory/memory.md` and reusable procedural playbooks into `.factory/skills/<name>/SKILL.md`.
     - Automatically serializes clean passing runs into the **Golden Trajectory Bank** (`.factory/trajectories/*.jsonl`) for few-shot prompt injection.
   - SQLite FTS5 full-text search index over skills, invariants, and trajectories (<5MB RAM).
   - 30-day unused skill decay and duplicate merging (`absorbed_into`).

5. [**Phase 5: Local Inference & Hybrid Model Gateway (Deferred)**](phase-5-hybrid-models.md)
   - Self-hosted local GPU models: vLLM or Ollama serving `Qwen-2.5-Coder-32B`.
   - LiteLLM proxy gateway with automatic cloud failover.
   - Dynamic tiering: local GPU handles routine edits/test fixes; cloud frontier handles architecture and planning.
   - Offline fine-tuning dataset generation: compiles chosen passing trajectories and rejected error strikes into DPO training pairs.

6. [**Phase 6: Distributed Multi-Node Transport & Mesh Fleet (Deferred)**](phase-6-distributed.md)
   - Encrypted private peer-to-peer overlay network via **Tailscale** (WireGuard).
   - High-throughput, durable message queuing with **NATS JetStream**.
   - Lightweight remote Go worker daemons (`cmd/factory-worker`) with capability tags (`gpu`, `cpu`, `docker`).
   - Automatic worker heartbeats, leases, and failure requeueing.
   - External enterprise A2A gateway for multi-agent dispatch across organizations.

---

## 3. Technology Stack & Memory Footprint

- **Control Plane & Daemon**: Go 1.23+ (`net/http` + SQLite WAL), <15 MB RAM. Single static binary, zero runtime dependencies, high concurrency.
- **Observability & Tracing**: Go embedded OpenInference/OTel tracer + SQLite `spans` table, <2 MB RAM.
- **CLI Dashboard**: Go Bubble Tea v2.1 (`charm.land/bubbletea/v2` + `charm.land/lipgloss/v2`), <12 MB RAM. Keyboard-navigable TUI compiled into single binary.
- **Harness & Sandbox**: Git Worktrees (Sandcastle pattern), <10 MB RAM overhead. Native host bind-mounts, zero chown delay, clean isolation.
- **Context & Code Intelligence**: Installed `lean-ctx` (`ctx_callgraph`, `ctx_impact`), on-demand (0 MB resident).
- **Memory & Self-Improvement**: Markdown + SQLite FTS5 + Trajectory Bank, <5 MB RAM. Git-tracked, auditable, sub-millisecond retrieval.
- **Inter-Agent Collaboration**: Google A2A protocol (HTTP+JSON / JSON-RPC 2.0), <5 MB RAM. Peer review & delegation.
- **SDLC Guardrails**: Shell + Makefile (`gate.sh`, `test-lock.sh`, `.claude/hooks/`), 0 MB resident. Test-locking & diff limit enforcement.
- **Total Resident Core**: **<45 MB RAM**.


--- Rules in scope for this file ---
[From: CLAUDE.md]
# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

**agentforge** is a personal collection of Claude Code skills and a developer workbench dashboard. It has two distinct subsystems:

1. **Skills** (`html-*` directories) — Claude Code skill definitions for generating single-file HTML artifacts
2. **Workbench** (`workbench/`) — A live developer dashboard (Jira, GitHub PRs, git worktrees) with a Python backend

---

## Skills (`html-*` directories)

Each skill directory contains a `SKILL.md` (the skill definition read by the agent) and a `templates/` folder with HTML reference files. Skills output **single-file, self-contained HTML** — no build step, no external dependencies, all CSS/JS inline.

### Available skills

| Directory | Purpose |
|-----------|---------|
| `html-document` | Structured documents: comparisons, plans, slide decks, status reports, post-mortems, explainers |
| `html-diagram` | SVG illustrations: flowcharts, architecture maps, figure sheets |
| `html-editor` | Interactive editors: kanban triage boards, config editors, prompt tuners |
| `html-code-review` | Code review artifacts: annotated diffs, PR writeups, module maps |
| `html-design` | Design artifacts: design system references, component variant matrices, prototypes |

### Shared design system

All skills import `assets/palette.css`. When generating HTML for any skill, this palette **must** be applied:

- **Colors**: `--clay` (#D97757) = focus/emphasis, `--olive` (#788C5D) = success/done, `--ivory` (#FAF9F5) = page background, `--oat` (#E3DACC) = card backgrounds
- **Typography**: `--font-sans` (system-ui stack), `--font-mono` (ui-monospace stack). Use `var(--text-body)`, `var(--text-h1)`, etc.
- **Spacing**: `--sp-1` (4px) through `--sp-8` (64px)
- **Components**: `.card`, `.btn`, `.btn-primary`, `.btn-clay`, `.btn-olive`, `.badge`, `.badge-clay`, etc.

For standalone output HTML, inline the palette CSS (it won't be served from disk).

### Skill constraints (apply to all skills)
- Single file only — all CSS and JS inline
- System fonts only (no Google Fonts or CDN)
- No network calls; all SVG inline
- Always read the relevant `templates/*.html` before generating output

---

## Workbench (`workbench/`)

See `workbench/CLAUDE.md` for full details. Summary:

### Starting the server
```bash
cd workbench
bash scripts/start-api.sh          # Start Python server on port 8000
bash scripts/update-all.sh         # Refresh all data for current project
```

### Architecture
- **`server.py`** — single-file Python HTTP server (stdlib + `pyyaml` only). Handles project registry, a background job system, and SSE streaming. Do not add other dependencies.
- **`index.html`** — self-contained SPA (no framework, no build step). Reads `/api/projects` for the sidebar, streams job logs via `EventSource`.
- **`scripts/`** — shell scripts invoked by the job dispatcher; all `source load-config.sh`.
- **Config**: per-project YAML files at `~/.config/workbench/projects/<project-id>.yaml`; data lands in `~/.config/workbench/data/<project-id>/`.

### Tests
```bash
# Shell script integration test
bash workbench/scripts/tests/test-transition-ticket.sh

# Legacy Go server tests (server/ directory, superseded by server.py)
cd workbench/server && go test ./...
```

### Key constraints
- `server.py` stdlib + `pyyaml` only — no additional deps
- All user-supplied route segments validated against strict regexes
- Jobs time out at 180 s; server never blocks on subprocess
- Do not add features to the legacy Go server (`server/main.go`)

[… 1 more rule(s) omitted — use auto_inject_rules=false to disable]

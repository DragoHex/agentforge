# Open Source Component Analysis & Architecture Blueprint

Comprehensive evaluation of open-source frameworks, system footprint analysis, and adopt-vs-build recommendations for a lightweight, distributed software factory with hybrid model execution and pluggable agent CLIs.

---

## 1. System Architecture Overview

The software factory decomposes into core subsystems designed for minimal resource consumption (<45MB baseline RAM across the resident control plane), distributed multi-node execution over private mesh networks, and dynamic model flavor switching.

```mermaid
flowchart TD
    subgraph ControlPlane [Control Plane: Go 1.23+ Single Binary]
        Intake["1. Intake & State (Go Daemon + SQLite WAL)"]
        StateEngine["Durable Task Store & Leases"]
        Telemetry["9. OpenInference & OTel Tracer (<2MB RAM)"]
        A2ARouter["3. Google A2A Router (Peer Review & Delegation)"]
        SkillCatalog["7. Canonical Skills & Lore (.factory/)"]
        RetroWorker["6. Asynchronous Retrospective Agent"]
    end

    subgraph TransportMesh [Network Transport - Tailscale Overlay]
        NATS["NATS JetStream (Port 4222) [Deferred Phase 5]"]
    end

    subgraph WorkerFleet [Worker Execution]
        subgraph Node1 [Local Execution & Sandboxing]
            Daemon1["Go Engine"]
            Worktree1["Git Worktree Sandbox (/tmp/factory/sandboxes/task-1)"]
            Projector1["Context Projector (.factory/ -> Native)"]
            AgentA["Cursor Agent / Claude Code / Agy CLI"]
        end
    end

    subgraph ContextEngine [5. Code Context & Graph]
        LeanCtx["lean-ctx (ctx_impact, ctx_callgraph, ctx_read)"]
        AST["Rust Tree-sitter Indexer (factory-index)"]
    end

    Intake --> StateEngine
    StateEngine --> Telemetry
    Daemon1 --> Worktree1
    Daemon1 --> Projector1
    Projector1 -->|Inject Rules & Skills| Worktree1
    Projector1 -.-> SkillCatalog
    Daemon1 --> AgentA
    AgentA --> Worktree1
    AgentA -.-> ContextEngine
    AgentA <--> A2ARouter

    Daemon1 -->|Task Completed / Failed / Spans| Telemetry
    Telemetry -->|Causal Spans & Friction Traces| RetroWorker
    RetroWorker -->|Extract Skills & Rules| SkillCatalog
```

---

## 2. Component-by-Component Evaluation

### Component 1: Backlog Intake & Task State Management

#### Open Source Options Analyzed:
- **Paperclip** (`paperclipai/paperclip`):
  - *Architecture*: Node.js 20+, Express.js 5, React 19 / Vite UI, Drizzle ORM, Embedded PostgreSQL (PGlite) or external Postgres.
  - *System Footprint*: **350MB–500MB RAM** idle.
  - *Pros*: Complete organizational hierarchy (CEO, directors, specialists), budget tracking, support for `companies.sh` (440+ pre-built agents), heartbeat wakeup queue.
  - *Cons*: Heavy memory consumption; overly complex UI and organizational modeling when the goal is a streamlined, headless autonomous coding pipeline.
- **SuperPlane** (`superplanehq/superplane`):
  - *Architecture*: Go engine + React dashboard, Apache 2.0. Work orders, lines, and policy gates.
  - *System Footprint*: **~80MB RAM**.
  - *Pros*: Fast native Go binary, clean work-order state machine, strong policy enforcement.
  - *Cons*: Rigid pipeline model designed around predefined CI steps rather than iterative agent loops.

#### Verdict: Build Custom (Go 1.23+ Daemon + SQLite WAL)
- **Rationale**: Paperclip’s 400MB overhead comes from frontend assets, session auth, and PostgreSQL daemons. A custom Go daemon requires **<15MB RAM**:
  - Ingests webhooks from GitHub issues, Linear, or CLI commands.
  - Validates typed task specification (`task_id`, repo, file scope, constraints, budget).
  - Persists state in local SQLite (`factory.db`) with write-ahead logging (WAL mode).
  - Emits real-time Server-Sent Events (SSE) for web and terminal dashboards.

---

### Component 2: Pluggable Agent Adapter & Workspace Sandboxing

#### The Requirement:
The engine must drive both **in-house custom agent loops** and **external provider CLIs** (`claude`, `cursor-agent`, `agy`, `aider`), while providing strict Git and filesystem isolation.

#### Open Source Options Analyzed:
- **Sandcastle** (`@ai-hero/sandcastle`):
  - *Architecture*: TypeScript library by Matt Pocock. Provider-agnostic harness supporting Docker, Podman, and Vercel microVMs.
  - *Key Design*: Spawns host Git worktrees, bind-mounts them into containers with UID matching (eliminates slow startup `chown`), commits directly on temporary branches, and fast-forward merges back.
  - *System Footprint*: **~40MB RAM** (Node/tsx runner).
  - *Pros*: Best-in-class local worktree orchestration pattern. No slow file-sync layer; writes directly to host filesystem.
- **OpenSandbox** (`opensandbox-group/OpenSandbox`):
  - *Architecture*: Apache 2.0. Docker and Firecracker microVM runtime on Kubernetes (64ms P50 cold start).
  - *System Footprint*: Heavy infrastructure footprint (KVM, container registry, Kubernetes cluster).
  - *Pros*: True kernel isolation with memory snapshot/pause/resume.
  - *Cons*: Overkill for private developer machines and trusted homelabs.
- **Docker Agent / sbx** (`docker/docker-agent`):
  - *Architecture*: OCI containerized agent execution in microVMs with default-deny network allowlists.
  - *System Footprint*: **1–2 GB RAM** per VM, 2–8s cold boot.
  - *Cons*: Violates the <45MB RAM target for local development.

#### Verdict: Adopt Sandcastle Pattern via Native Go Worktree Manager
- **Rationale**: Replicate Sandcastle's bind-mount worktree lifecycle in a lightweight Go package (`internal/worktree/`) (<10MB RAM):
  1. Create isolated worktree: `git worktree add -b factory/task-$ID /tmp/factory/sandboxes/$ID origin/main`
  2. Preserves user host `UID:GID` without container root permission conflicts.
  3. Executes chosen agent binary (`claude`, `cursor-agent`, `agy`) inside the worktree.
  4. On verification pass, merges branch and cleans up worktree cleanly.

---

### Component 3: Distributed Network Transport & Multi-Node Mesh (Deferred Phase 5)

#### Open Source Options Analyzed:
- **NATS JetStream** (`nats.io`):
  - *Architecture*: Single static Go binary. High-throughput publish/subscribe, distributed KV store, object store, and durable pull consumers.
  - *System Footprint*: **<25MB RAM**, microsecond latency.
  - *Pros*: Subject-based routing (`tasks.exec.gpu`, `tasks.exec.cpu`), automatic heartbeats, zero external DB dependency.
- **Temporal / Celery / RabbitMQ**:
  - *System Footprint*: 200MB–600MB RAM + required PostgreSQL/Redis/Cassandra backends.
  - *Cons*: Excessive operational weight and configuration complexity.
- **Tailscale / WireGuard** (Mesh Layer):
  - *System Footprint*: Negligible (<10MB RAM, in-kernel).
  - *Pros*: Flat encrypted private network (`100.x.y.z`) across all worker machines without opening firewall ports.

#### Verdict: Adopt NATS JetStream + Tailscale (Deferred Phase 5)
- **Rationale**: Zero custom networking code. NATS provides enterprise-grade message queuing in a single 20MB executable. Tailscale handles multi-system encryption and discovery effortlessly.

---

### Component 4: Hybrid Model Gateway & Dynamic Flavor Switching

#### The Dual Architecture:

```mermaid
flowchart TD
    TaskSpec["Task Spec (tier: frontier | fast | local)"] --> Worker{"Worker Dispatcher"}

    subgraph PathA [Path A: External CLI Agents]
        Worker -->|agent = claude| ClaudeCLI["Claude Code CLI (claude --model <flavor>)"]
        Worker -->|agent = cursor| CursorCLI["Cursor Agent (cursor-agent --model <flavor>)"]
        Worker -->|agent = agy| AgyCLI["Agy / Aider (agy --model <flavor>)"]
    end

    subgraph PathB [Path B: In-House Custom Agents]
        Worker -->|agent = custom| CustomLoop["Custom Agent Loop"]
        CustomLoop --> LiteLLM["LiteLLM Gateway Proxy"]
        LiteLLM --> LocalvLLM["Local GPU vLLM (Qwen-2.5-Coder)"]
        LiteLLM --> CloudFrontier["Cloud Frontier APIs (Claude, OpenAI, Gemini)"]
    end
```

#### 1. In-House Custom Agents:
- **Adopt LiteLLM Proxy** (`BerriAI/litellm`):
  - *Stack*: Python/FastAPI proxy standardizing 100+ LLMs under an OpenAI-compatible API (~70MB RAM).
  - *Features*: Automatic load balancing, token/cost tracking, and fallback chains.

#### 2. External Provider Agents (`claude`, `cursor-agent`, `agy`, `aider`):
- Dynamic model flavor switching through CLI flag and configuration mappings:

| Abstract Tier | Claude Code CLI | Cursor Agent CLI | Agy / Aider CLI | Custom Agent (LiteLLM) |
| :--- | :--- | :--- | :--- | :--- |
| **Frontier** (Reasoning, Arch) | `claude --model claude-3-7-sonnet` | `cursor-agent --model o3-mini` | `agy --model claude-3-7-sonnet` | `litellm/claude-3-7-sonnet` |
| **Fast** (Edits, Lint, Small Fixes) | `claude --model claude-3-5-haiku` | `cursor-agent --model gpt-4o-mini` | `agy --model gpt-4o-mini` | `litellm/gpt-4o-mini` |
| **Local** (Private, Zero Cost) | N/A | N/A | `agy --model ollama/qwen2.5-coder` | `litellm/vllm-qwen2.5-32b` |

- **Verdict: Adopt LiteLLM Proxy for Custom Agents + CLI Profile Runner for External Agents**.

---

### Component 5: Codebase Context & Code-Level Dependency Graph Engine

#### Options Analyzed:
1. **Vector Databases (Chroma / Qdrant / Pinecone)**:
   - *Assessment*: **Reject**. Vector chunking splits code arbitrarily across token counts, destroying AST scoping. Consumes 300MB–1GB RAM and incurs high embedding latency.
2. **Flat Repo-Mappers (Aider Repo-Map)**:
   - *Assessment*: Passive signature summaries; cannot trace dynamic call paths or evaluate change blast radius.
3. **AST / Tree-sitter Code Graphs (Atlas, graph-indexer, CodeGraph)**:
   - *Assessment*: WASM/Rust parsers building local SQLite symbol tables, import hierarchies, and caller/callee links (<15MB RAM peak, <120ms queries).
4. **Context Compression & Impact SDK (lean-ctx)**:
   - *Assessment*: **Best-in-class**. CLI and tool-hook architecture with zero resident RAM:
     - `ctx_callgraph`: Traces callers and callees at the symbol level.
     - `ctx_impact`: Resolves blast radius ("what breaks if I change this file/type?").
     - `ctx_read` modes: `signatures`, `map`, `diff`, `anchored`.

#### Verdict: Multi-Tier Hybrid (Rust Tree-sitter Indexer + lean-ctx)
- **Tier 1 (Agent Navigation & Blast Radius)**: **lean-ctx** primitives (`ctx_callgraph`, `ctx_impact`, `ctx_read`).
- **Tier 2 (Broad Fast Outlines)**: On-demand Rust Tree-sitter standalone binary (`tools/factory-index`) cached in SQLite.

---

### Component 6: Lean Memory Layer & Continuous Self-Learning Loop

#### The Goal:
Ensure agents don't repeat mistakes, record project-specific invariants, and convert hard-won multi-step workflows into reusable procedural skills.

```mermaid
flowchart TD
    subgraph ExecutionTrace [Task Lifecycle]
        TaskRun["Agent executes task"] --> ExitCheck{"Validation Passed?"}
        ExitCheck -->|Pass 1st try| CleanExit["Deliver PR"]
        ExitCheck -->|Repaired after friction (3+ steps)| Friction["Friction Encountered"]
        ExitCheck -->|Terminal Failure| Failed["Task Failed"]
    end

    subgraph SelfLearningLoop [Asynchronous Self-Learning Loop]
        Friction --> DispatchRetro["Enqueue Retrospective"]
        Failed --> DispatchRetro
        DispatchRetro --> RetroAgent["Async Retrospective Agent (Go Worker)"]
        RetroAgent --> DiffAnalysis["Analyze Spans, Diff, Logs, and Errors"]
        
        DiffAnalysis --> Category{"Lesson Type?"}
        Category -->|Fact / Invariant| Lore[".factory/memory.md"]
        Category -->|Reusable Procedure| Skills[".factory/skills/<name>/SKILL.md"]
        Category -->|Golden Trajectory| Trajectories[".factory/trajectories/<task>.jsonl"]
    end

    subgraph Governance [Audit & Maintenance]
        Skills --> Mode{"Mode?"}
        Mode -->|auto| CommitDirect["Direct Git Commit"]
        Mode -->|propose| PendingPR["Stage in PR for Review"]
        Skills --> TTL["30-Day Unused-Skill Cleanup (Archive)"]
        Skills --> Dedup["Merge Redundant Skills (absorbed_into)"]
    end
```

#### Comparison of Approaches:
- **Vector Memory Daemons (Mem0, Zep, Letta / MemGPT)**:
  - *Assessment*: **Reject**. Consumes 300MB–800MB RAM, non-auditable vector embeddings, cannot be diffed or reviewed in Git.
- **Hermes Agent Pattern (Nous Research)**:
  - *Architecture*:
    - **Declarative Memory (`MEMORY.md`)**: Concise project facts loaded into context.
    - **Procedural Skills (`SKILL.md`)**: Reusable Markdown playbooks.
    - **Background Review**: Asynchronous thread that replays finished turns, evaluates lessons learned, and stages/commits skill updates.
    - **Retrieval**: Built-in SQLite FTS5 (full-text search) + BM25 keyword ranking (<1ms queries, zero embedding overhead).
- **OpenClaw Skill Workshop**:
  - *Architecture*: Detached review runs after tasks. Includes `auto` vs `propose` modes and **30-day unused skill pruning** to prevent context pollution.

#### Verdict: Build Custom Go Retrospective Worker Adopting Hermes/OpenClaw Pattern
- **Zero resident daemon overhead** (<5MB RAM execution).
- **100% Git-Tracked & Auditable**: Everything stored as clean Markdown in `.factory/memory.md` and `.factory/skills/`.
- **Async Retrospective Worker**: Runs a cheap/fast model to distill failures into lessons without delaying foreground coding.
- **High-Speed Retrieval**: SQLite FTS5 full-text index over Markdown files.
- **Lifecycle Maintenance**: 30-day unused skill archival and automatic deduplication (`absorbed_into`).

---

### Component 7: Universal Tooling, Skills & Context Projection Layer

#### The Problem:
Multiple agents (`claude`, `cursor-agent`, `agy`, custom) expect skills and instructions in completely different files and formats. Writing separate rules for each agent causes synchronization drift.

```mermaid
flowchart TD
    subgraph CanonicalStorage [Single Source of Truth in Git]
        Memory[".factory/memory.md (Repo Invariants & Lore)"]
        Skills[".factory/skills/*/SKILL.md (agentskills.io Standard)"]
        Tools["Tool Registry (Canonical JSON Schema / MCP)"]
    end

    subgraph JITProjection [Just-In-Time Context Projector]
        Projector["Worker Context Projector"]
    end

    subgraph TargetAgents [Target Agent Sandboxes]
        ClaudeTarget["Claude Code: writes CLAUDE.md & .claude/skills/"]
        CursorTarget["Cursor Agent: writes .cursor/rules/ & .cursor/skills-cursor/"]
        AgyTarget["Agy / Codex: writes AGENTS.md"]
        CustomTarget["Custom Agent: registers MCP tools & JSON Schema"]
    end

    Memory --> Projector
    Skills --> Projector
    Tools --> Projector

    Projector -->|When agent = claude| ClaudeTarget
    Projector -->|When agent = cursor| CursorTarget
    Projector -->|When agent = agy| AgyTarget
    Projector -->|When agent = custom| CustomTarget
```

#### The Solution:
1. **Canonical Storage**:
   - Tools declared once in **Model Context Protocol (MCP)** and canonical JSON Schema.
   - Skills declared once in **`agentskills.io` (`SKILL.md`)** format with YAML frontmatter.
2. **Just-In-Time Context Projection**:
   - The worker daemon inspects the task's assigned agent and projects `.factory/` files into the worktree sandbox before execution:
     - `claude` -> Injects rules into `CLAUDE.md` and symlinks skills into `.claude/skills/`.
     - `cursor-agent` -> Injects rules into `.cursor/rules/` and skills into `.cursor/skills-cursor/`.
     - `agy` / `codex` -> Injects rules into `AGENTS.md`.
     - `custom` -> Exposes MCP tools and loads skills via progressive disclosure.
3. **Cross-Model Tool Translation**:
   - 40-line schema adapter translates canonical JSON Schema into target model dialects (OpenAI, Claude, Gemini).
4. **Progressive Disclosure**:
   - System prompts only receive a compact index of available skills (~150 tokens for 25 skills).
   - Agent dynamically invokes `read_skill(name)` only when needed, preventing token waste.

- **Verdict: Adopt MCP & agentskills.io Standards; Build Lightweight Context Projector**.

---

### Component 8: Deterministic Verification & Quality Gates (factory/sdlc/)

#### Open Source Tools:
- Native language tooling: `tsc`, `eslint`, `ruff`, `cargo check`, `pytest`, `go test`, `gitleaks`.

#### Verdict: Adopt factory/sdlc/ Harness (`Makefile` + `scripts/gate.sh` + `scripts/test-lock.sh` + `.claude/hooks/`)
- **Rationale**: Never use an LLM to evaluate code correctness. The engine executes a deterministic shell pipeline inside the sandbox.
- **Test-Lock Protection (`scripts/test-lock.sh`)**: Hashes human-reviewed test files to `.agent/tests.lock`. Agent cannot modify or weaken tests; auto-restores on tamper.
- **Gate Checks (`scripts/gate.sh`)**: Enforces max 600 line diff cap, blocks skipping tests (`t.Skip`, `@pytest.mark.skip`, `it.skip`), guards protected paths (`Makefile`, `CLAUDE.md`, CI workflows).
- **Claude Guard Hooks (`.claude/hooks/`)**: PreToolUse blocks destructive commands (`rm -rf /`, `git reset --hard`); Stop hook refuses completion while verification is red.
- **Exit code 0** = Proceed to PR creation / review.
- **Non-zero exit code** = Capture `stderr`/`stdout`, pass error output back into the agent context for up to 3 repair strikes.
- **0MB resident footprint**.

---

### Component 9: Observability, Distributed Tracing & Self-Improvement Telemetry

#### The Problem:
LLM coding agents perform complex multi-turn loops: decomposing goals, reading files, testing hypotheses, executing compiler gates, and invoking peer reviews via A2A. Without fine-grained hierarchical tracing, developers cannot diagnose why an agent failed, and the factory cannot programmatically isolate friction points to improve itself.

#### Open Source Tools Evaluated:
1. **Langfuse (Self-Hosted MIT)**:
   - *Architecture*: Multi-service web platform (Node.js + PostgreSQL + ClickHouse + Redis + S3).
   - *Assessment*: **Reject for local core**. Consumes 500MB–1.5GB RAM, heavy container dependencies. Excellent as an optional enterprise upstream OTLP export destination, but incompatible with our <45MB resident core budget.
2. **Arize Phoenix / OpenInference**:
   - *Architecture*: Python engine + DuckDB/SQLite + OpenInference semantic conventions.
   - *Assessment*: **Adopt specification; reject Python runtime**. Consumes 350MB–800MB RAM. The **OpenInference specification** (donated to OpenTelemetry in 2026) is the gold standard for agent spans (`AGENT`, `TOOL`, `LLM`, `CHAIN`).
3. **Helicone**:
   - *Architecture*: HTTP proxy gateway.
   - *Assessment*: **Reject**. Intercepts only direct model HTTP requests; blind to local subprocesses (`claude`, `cursor-agent`, `agy`), file diffs, Git worktrees, and compiler gate executions (`verify.sh`).
4. **Laminar (lmnr)**:
   - *Architecture*: Rust core + PostgreSQL + UI.
   - *Assessment*: **Reject for core**. Fast, but requires external Postgres database.

#### Verdict: Build Native Go OpenInference/OTel Tracer with SQLite WAL Storage
- **In-process tracer** (`internal/telemetry/`) using `go.opentelemetry.io/otel`.
- **Zero external process overhead**: Spans stream directly into SQLite `spans` table in WAL mode (<2MB RAM overhead, sub-millisecond insert latency).
- **OpenInference Semantic Conventions**: Standardized attributes (`llm.model_name`, `tool.name`, `tool.parameters`, `llm.token_count.*`).
- **Optional OTLP Exporter**: Background forwarder to external Langfuse / Phoenix / Jaeger if configured by user.
- **Trace-Driven Self-Improvement**:
  - **Friction Mining**: Failed gates (`strikes >= 2`) query the causal span chain to extract repo invariants (`memory.md`) and procedural skills (`SKILL.md`).
  - **Golden Trajectory Bank**: Successful task runs are exported as normalized OpenInference JSONL trajectories (`.factory/trajectories/*.jsonl`) for few-shot prompt injection and Phase 4 model fine-tuning.

---

## 3. Adopt vs. Build Decision Matrix

| Subsystem | Recommendation | Preferred Tool / Pattern | System Footprint | Primary Rationale |
| :--- | :--- | :--- | :--- | :--- |
| **1. Backlog & State** | **Build Custom** | Go 1.23+ daemon + SQLite WAL | <15 MB RAM | Paperclip is 350MB+; custom Go daemon directly binds tasks to sandboxes with zero bloat. |
| **2. Agent Harness & Sandboxing** | **Build Custom Adapter (Sandcastle Pattern)** | Pluggable CLI Runner (`claude`, `cursor`, `agy`) + Git Worktrees | <10 MB RAM overhead | Native host Git worktrees; preserves UID:GID, instant checkout, zero container startup delay. |
| **3. Inter-Agent Protocol** | **Adopt Google A2A Standard** | JSON-RPC 2.0 / HTTP+JSON Router (`internal/a2a`) | <5 MB RAM | Horizontal peer review (`builder` <-> `reviewer`) and subtask delegation across heterogeneous CLIs. |
| **4. Network & Transport** | **Adopt (Deferred Phase 5)** | NATS JetStream + Tailscale | <25 MB RAM (NATS) | Rock-solid durability, subject-based task queues, automatic worker heartbeats, encrypted WireGuard mesh. |
| **5. Model Gateway & Flavor Switching** | **Adopt LiteLLM (Custom) + CLI Profiles (External)** | LiteLLM Proxy + CLI Flavor Flag Mapping | ~70 MB RAM (Gateway) | LiteLLM handles custom vLLM/cloud agents; CLI runner dynamically passes `--model <flavor>` to Claude/Cursor/Agy. |
| **6. Code Graph & Context** | **Adopt Hybrid** | Rust Tree-sitter (`factory-index`) + lean-ctx (`ctx_callgraph`, `ctx_impact`) | <15 MB RAM peak | Sub-120ms AST symbol indexing with zero GC pauses; blast-radius and token minimization without vector DBs. |
| **7. Memory & Self-Learning** | **Build Custom (Hermes/OpenClaw Pattern)** | Markdown Skills + SQLite FTS5 + Async Go Retro Worker | <5 MB RAM | Vector DBs (Mem0/Zep) are bloated. Git-backed Markdown skills + SQLite FTS5 give zero-RAM self-improvement. |
| **8. Tooling, Skills & Projection** | **Adopt agentskills.io + Custom Projector** | Canonical `.factory/` -> Projected to `CLAUDE.md`, `.cursor/rules`, `AGENTS.md` | <5 MB RAM | Universal skills written once; projector translates to the active agent CLI's native configuration format. |
| **9. Verification Gates & SDLC** | **Adopt factory/sdlc/ Harness** | `make verify` + `scripts/gate.sh` + `test-lock.sh` + `.claude/hooks/` | 0 MB resident | Test-locking blocks tampering; gate enforces <600 line diff cap; PreToolUse guard hooks prevent destructive commands. |
| **10. Observability & Self-Improvement Telemetry** | **Build Native Go OpenInference Tracer** | `go.opentelemetry.io/otel` + SQLite WAL `spans` + Trajectory Bank | <2 MB RAM | Langfuse/Phoenix servers require 500MB–1.5GB RAM. Embedded OpenInference Go tracer gives OTel compatibility and feeds the retrospective learning loop. |

---

## 4. Total System Footprint Summary

| Tier | Component | Technology | Memory Footprint |
| :--- | :--- | :--- | :--- |
| **Control Plane & Daemon** | Task Engine, HTTP/SSE, A2A Router, DB | Go 1.23+ (`net/http` + SQLite WAL) | <15 MB RAM |
| **Observability & Tracing** | OpenInference / OTel Tracer | Go embedded tracer + SQLite `spans` | <2 MB RAM |
| **Code Intelligence** | AST Symbol Indexer | Rust (`tree-sitter`) binary | On-demand (<10 MB peak) |
| | Context Tools | lean-ctx (`ctx_callgraph`, `ctx_impact`) | On-demand (<5 MB) |
| **Sandboxing & Harness** | Worktree Isolation | Git Worktrees (Sandcastle pattern) | <10 MB RAM overhead |
| **SDLC Verification** | Test Locks & Quality Gates | Shell + Makefile (`gate.sh`, `test-lock.sh`) | 0 MB resident |
| **Memory & Self-Improvement** | Declarative & Procedural Lore | Markdown + SQLite FTS5 + Trajectory Bank | <5 MB RAM |
| **Web Dashboard** | Retro CRT Dashboard | SolidJS + Vite (embedded in Go binary) | <20 MB browser RAM |
| **CLI Dashboard** | Terminal TUI | Go Bubble Tea + Lip Gloss (`factory tui`) | <12 MB RAM |
| **Total Resident Core** | | | **<45 MB RAM** |

---

## 5. Phased Implementation Roadmap

### Phase 1: Local Single-Node Foundation
- Go 1.23+ HTTP daemon listening on Unix socket (`~/.factory/factory.sock`) and port `:8080`.
- SQLite database in WAL mode (`factory.db`) with tables: `tasks`, `task_runs`, `a2a_messages`, `task_events`, `spans`.
- Sandcastle Git worktree manager (`/tmp/factory/sandboxes/task-{id}`).
- Pluggable agent CLI adapters (`claude`, `cursor-agent`, `agy`) with dynamic flavor flags (`--model <flavor>`).
- Programmatic token and cost accounting (`SKILL.md: token-tracking`).
- Crash recovery and resumption via native `--resume <session_id>` or uncommitted diff fallback.
- Google Agent2Agent (A2A) protocol router (`/a2a/v1/message:send`, Agent Cards, peer code review handoffs).
- Integrated SDLC harness from `factory/sdlc/`: test-locking (`scripts/test-lock.sh`), gate checks (`scripts/gate.sh`), and Claude guard hooks (`.claude/hooks/`).
- Embedded Go OpenInference/OTel tracer (`internal/telemetry/`) streaming hierarchical spans into SQLite.

### Phase 2: Retro Web & Terminal Dashboards
- Server-Sent Events (SSE) streaming engine broadcasting task transitions, logs, live diffs, token metrics, and `event: trace_span`.
- SolidJS CRT web dashboard with Amber/Green phosphor CRT theme, scanlines, live diff viewer, A2A thread viewer, and Trace Waterfall viewer (`TraceViewer.tsx`).
- Go Bubble Tea TUI (`factory tui`) with interactive task kanban, token gauges, A2A review badges, and trace span inspector (`[T]`).
- SolidJS web build embedded directly into Go binary via `//go:embed`.

### Phase 3: Code Intelligence & Self-Learning Loop
- Rust Tree-sitter standalone binary (`factory-index`) for sub-120ms AST symbol indexing.
- `lean-ctx` integration (`ctx_callgraph`, `ctx_impact`, `ctx_read` modes).
- Trace-driven retrospective learning loop:
  - Causal friction analysis on failed verification spans (`strikes >= 2`) -> extracts invariants into `.factory/memory.md` and procedural skills into `.factory/skills/`.
  - Golden trajectory serialization (`.factory/trajectories/*.jsonl`) for few-shot prompt injection.
  - SQLite FTS5 search index and 30-day unused skill decay.

### Phase 4: Local Models & Hybrid Gateway (Deferred)
- Local vLLM/Ollama GPU serving `Qwen-2.5-Coder-32B`.
- LiteLLM proxy with automatic cloud fallbacks.
- Fine-tuning dataset compilation: pairs chosen passing trajectories with rejected failing strikes for DPO fine-tuning.

### Phase 5: Distributed Multi-Node Transport & Mesh Fleet (Deferred)
- Tailscale encrypted private overlay network.
- NATS JetStream distributed queue transport and worker heartbeats.
- External enterprise A2A gateway for multi-agent dispatch across organizations.

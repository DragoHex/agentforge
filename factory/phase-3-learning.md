# Phase 3: Code Intelligence & Continuous Self-Learning

Detailed technical specification for Phase 3: high-efficiency code intelligence via a Rust Tree-sitter indexer, `lean-ctx` blast-radius analysis, and a Git-backed, self-improving memory loop powered by OpenInference trace mining adopting the Hermes Agent and OpenClaw patterns.

---

## 1. Phase Objectives & Boundaries

- **Code Intelligence**: Replace heavy vector DBs with a sub-millisecond AST symbol indexer in **Rust** and `lean-ctx` context tools.
- **Trace-Driven Self-Learning**: The factory inspects execution traces in the SQLite `spans` table to isolate root causes of friction and harvest golden passing trajectories.
- **Continuous Improvement Targets**:
  1. **Declarative Invariants**: Record repository rules in `.factory/memory.md` so agents never repeat known mistakes.
  2. **Procedural Skills**: Convert multi-step debugging workflows into reusable playbooks in `.factory/skills/`.
  3. **Golden Trajectory Bank**: Export successful end-to-end task spans to `.factory/trajectories/` for few-shot prompt injection and Phase 4 model fine-tuning.
- **Resource Footprint**:
  - Rust indexer: <10MB peak memory during parse, 0MB resident (runs on-demand).
  - Memory store: SQLite FTS5 index (<5MB RAM).
  - Storage format: 100% human-readable Markdown and OpenInference JSONL tracked in Git.

---

## 2. Architecture: Context & Self-Improvement Loops

```mermaid
flowchart TD
    subgraph ExecutionPlane [Foreground Execution Plane]
        Agent["Active Coding Agent (Claude / Cursor / Agy)"]
        LeanCtx["lean-ctx CLI (ctx_callgraph, ctx_impact, ctx_read)"]
        RustIndex["factory-index (Rust Tree-sitter Binary)"]
        Worktree["Git Worktree Filesystem"]
        Tracer["Embedded OpenInference Tracer"]
    end

    subgraph MemoryStorage [Git-Backed Memory Store]
        Lore[".factory/memory.md (Declarative Invariants)"]
        Skills[".factory/skills/*/SKILL.md (Procedural Skills)"]
        Trajectories[".factory/trajectories/*.jsonl (Golden Trajectories)"]
        FTS[(SQLite FTS5 Symbol & Skill Index)]
        SpanDB[(SQLite spans Table)]
    end

    subgraph RetrospectivePlane [Background Retrospective Loop]
        TaskCompletion["Task Completion Event"]
        RetroWorker["Asynchronous Go Retrospective Worker"]
        TraceMiner["Causal Trace & Friction Miner"]
        SidekickLLM["Sidekick LLM (Fast / Cheap Model)"]
        PendingStaging[".factory/pending/ (Human Approval Stage)"]
    end

    Agent --> RustIndex
    RustIndex --> Worktree
    Agent --> LeanCtx
    LeanCtx --> Worktree
    Agent --> Tracer
    Tracer --> SpanDB
    Agent -.-> Lore
    Agent -.-> Skills
    Agent -.-> Trajectories

    TaskCompletion --> RetroWorker
    RetroWorker --> TraceMiner
    TraceMiner -->|Query Spans & Friction Subgraph| SpanDB
    TraceMiner --> SidekickLLM
    SidekickLLM -->|Extract Invariant| Lore
    SidekickLLM -->|Extract Procedure| Skills
    SidekickLLM -->|Serialize Golden Trace| Trajectories
    SidekickLLM -->|Review Required?| PendingStaging
    Skills -.-> FTS
    Trajectories -.-> FTS
```

---

## 3. High-Efficiency Code Intelligence (Rust + lean-ctx)

### A. Rust AST Symbol Indexer (`tools/factory-index/`)
For memory-intensive AST traversal, Rust provides guaranteed memory safety, zero garbage collection pauses, and multi-language Tree-sitter bindings.

#### Implementation Scope (`tools/factory-index/src/main.rs`)
```rust
use tree_sitter::{Parser, Query, QueryCursor};
use std::fs;
use std::path::Path;
use serde::{Serialize, Deserialize};

#[derive(Serialize, Deserialize)]
struct Symbol {
    name: String,
    kind: String, // "function", "class", "interface", "method"
    file: String,
    line_start: usize,
    line_end: usize,
    signature: String,
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    // 1. Walk repository ignoring .git, node_modules, target, etc.
    // 2. Parse Go, TypeScript, Python, Rust files with Tree-sitter.
    // 3. Extract top-level symbols, exported types, and import graphs.
    // 4. Output compact JSON to stdout or .factory/cache/symbols.json.
    Ok(())
}
```
- **Performance**: Indexes a 100,000-line codebase in **<120ms** using <15MB RAM.
- **Invocation**: The Go engine calls `factory-index <worktree_path>` upon worktree checkout to create a local symbol outline.

### B. lean-ctx Integration
The factory equips executing agents with `lean-ctx` capabilities:
- **`ctx_callgraph`**: Symbol-level caller and callee trees to trace function invocations across files.
- **`ctx_impact`**: Answers *"What files or types break if I change this function?"*, resolving same-package types without imports (for Go, Java, C#, Kotlin).
- **Specialized `ctx_read` modes**:
  - `signatures`: Injects only public API shapes into prompt context.
  - `map`: Injects only dependencies and exports.
  - `diff`: Injects only modified lines following a tool edit.

---

## 4. Trace-Driven Self-Learning Loop

Adopting the dual-memory design from **Hermes Agent** (Nous Research) and **OpenClaw Skill Workshop**, enhanced with fine-grained causal trace mining from the SQLite `spans` table.

### A. Dual Storage Layout + Trajectory Bank

1. **Declarative Memory (`.factory/memory.md`)**:
   - Short, durable facts that apply to the whole repository:
     - Architecture boundaries (e.g. *"All HTTP handlers must live in `internal/api/handlers.go`"*).
     - Environment quirks (e.g. *"Use `modernc.org/sqlite` instead of `mattn/go-sqlite3` to avoid CGO"*).
     - Formatting conventions and linter workarounds.
   - Constantly injected by the Context Projector into `CLAUDE.md`, `.cursor/rules`, or `AGENTS.md`.

2. **Procedural Memory (`.factory/skills/<category>/<name>/SKILL.md`)**:
   - Reusable playbooks structured according to the `agentskills.io` standard:
     ```markdown
     ---
     name: fix-flaky-goroutine-leak
     description: Procedure to diagnose and fix dangling goroutines in test suites
     triggers: ["goroutine leak", "goleak.VerifyNone", "context timeout"]
     ---
     # Goroutine Leak Remediation Procedure
     1. Inject `go.uber.org/goleak` into the test suite.
     2. Identify unclosed channels or missing cancel() calls in context listeners.
     3. Ensure all worker loops select on `ctx.Done()`.
     ```

3. **Golden Trajectory Bank (`.factory/trajectories/<task_id>.jsonl`)**:
   - Serialized OpenInference trace records capturing:
     - The initial user request and file context.
     - The sequence of reasoning turns, tool invocations, and file edits.
     - The passing verification gate output.
   - Used for **few-shot prompt exemplars** (retrieved via SQLite FTS5) and **Phase 4 fine-tuning dataset generation**.

---

### B. Asynchronous Retrospective Agent (`internal/retro/worker.go`)

The learning loop triggers **automatically after a task completes**:

```go
package retro

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

type RetrospectiveWorker struct {
	db          *sql.DB
	sidekickLLM LLMClient
	factoryDir  string
}

func (w *RetrospectiveWorker) ProcessTaskCompletion(ctx context.Context, taskID string) error {
	// 1. Fetch task and all associated execution spans
	spans, err := w.fetchTraceSpans(ctx, taskID)
	if err != nil {
		return err
	}

	hasFriction := false
	for _, s := range spans {
		if s.StatusCode == "ERROR" || s.Name == "agent.repair.strike1" {
			hasFriction = true
			break
		}
	}

	// 2. Branch: Friction / Failure vs. Clean Golden Trajectory
	if hasFriction {
		return w.mineFrictionLessons(ctx, taskID, spans)
	}

	return w.saveGoldenTrajectory(taskID, spans)
}

func (w *RetrospectiveWorker) mineFrictionLessons(ctx context.Context, taskID string, spans []Span) error {
	// Reconstruct the causal error chain from failed spans
	causalSummary := summarizeErrorChain(spans)

	analysisPrompt := fmt.Sprintf(`
Analyze this agent execution friction trace (Task ID: %s):
Trace Chain:
%s

Determine if a generalizable lesson was learned:
1. If this was a misunderstanding of a repository rule or invariant, provide a one-sentence rule for memory.md.
2. If this was a non-trivial multi-step debugging workflow, generate a procedural SKILL.md.
3. If no new reusable lesson was learned, output NONE.
`, taskID, causalSummary)

	result, err := w.sidekickLLM.Complete(ctx, analysisPrompt)
	if err != nil || result == "NONE" {
		return err
	}

	return w.ApplyLesson(result)
}
```

---

### C. Skill Governance & Decay
- **Modes**:
  - `auto`: In local private environments, the retrospective worker immediately commits updates to `.factory/skills/`.
  - `propose`: In shared/CI environments, the update is staged as a pending file under `.factory/pending/` and included in the task's Pull Request for human review.
- **Deduplication (`absorbed_into`)**: When two skills address the same problem class, the retrospective worker consolidates them into a single comprehensive playbook and archives the redundant entry with `absorbed_into: <new_skill>`.
- **30-Day TTL Pruning**: Any procedural skill that is not referenced or invoked within 30 days is moved to `.factory/archive/` to keep the active skill index lean.

---

## 5. Sub-Millisecond Search via SQLite FTS5

Instead of running an embedding model or vector DB, the factory creates an SQLite full-text search virtual table over `.factory/`:

```sql
CREATE VIRTUAL TABLE IF NOT EXISTS skills_fts USING fts5(
    item_id,
    item_type,      -- 'skill', 'invariant', 'trajectory'
    title,
    triggers,
    content,
    tokenize = 'porter unicode61'
);
```

When an agent needs relevant context or few-shot exemplars for a task, it runs a keyword match:
```sql
SELECT item_id, item_type, title, snippet(skills_fts, 4, '[', ']', '...', 10)
FROM skills_fts
WHERE skills_fts MATCH 'jwt OR ttl OR expiry OR auth'
ORDER BY rank
LIMIT 3;
```
- Query latency: **<2ms**.
- RAM usage: **<4MB**.
- Zero API token costs for embeddings.

---

## 6. Acceptance Criteria for Phase 3

1. Rust binary `factory-index` builds via `cargo build --release` and outputs structured JSON symbol outlines in <100ms.
2. Agents have access to `lean-ctx` commands (`ctx_callgraph`, `ctx_impact`) during worktree execution.
3. When a task encounters verification failures (`strikes >= 2`), the Go retrospective worker queries SQLite `spans` to isolate the causal error chain.
4. Lessons extracted by the retrospective worker are persisted to `.factory/memory.md` or `.factory/skills/` without human prompt engineering.
5. Clean, verified task runs are automatically serialized into the Golden Trajectory Bank (`.factory/trajectories/*.jsonl`).
6. SQLite FTS5 virtual table indexes skills, invariants, and trajectories, responding to keyword searches in under 5ms.
7. Stale skills unused for >30 days are automatically archived.

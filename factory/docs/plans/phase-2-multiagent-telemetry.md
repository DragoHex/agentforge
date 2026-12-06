# Phase 2: Multi-Agent Adapters, Google A2A Collaboration & Embedded Telemetry

Technical specification for Phase 2 of the software factory: expanding to multi-agent CLI adapters (`cursor-agent`, `agy`), implementing Google's Agent2Agent (A2A) collaboration protocol, and embedding OpenInference/OTel trace collection directly into the Go daemon (<2MB RAM).

---

## 1. Phase Objectives & Boundaries

- **Heterogeneous Agents**: Drive `cursor-agent` and `agy` alongside `claude` with dynamic tier mapping (`frontier`, `fast`, `local`).
- **Inter-Agent Collaboration**: Implement Google's open **Agent2Agent (A2A)** protocol for autonomous peer reviews and subtask delegation.
- **Embedded Observability**: Instrument all agent turns, tool calls, SDLC verification gates, and A2A messages into an embedded **OpenInference / OTel** tracer writing directly to SQLite (`spans`).
- **Memory Ceiling**: Combined engine footprint remains strictly **<30MB RAM**.

---

## 2. Multi-Agent Adapters & Model Tier Mapping

### Generic Adapter Contract (`internal/adapters/adapter.go`)
```go
package adapters

import (
	"context"
	"io"
)

type RunConfig struct {
	TaskID          string
	Prompt          string
	WorktreePath    string
	Tier            string // "frontier", "fast", "local"
	ResumeSessionID string
	LogWriter       io.Writer
}

type ExecutionResult struct {
	ExitCode         int
	SessionID        string
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CostUSD          float64
}

type AgentAdapter interface {
	Name() string
	Execute(ctx context.Context, cfg RunConfig) (ExecutionResult, error)
}
```

### Flavor Mapping Configuration (`internal/config/config.yaml`)
```yaml
agents:
  claude:
    binary: "claude"
    flavors:
      frontier: ["--model", "claude-3-7-sonnet", "--dangerously-skip-permissions", "--output-format", "json"]
      fast: ["--model", "claude-3-5-haiku", "--dangerously-skip-permissions", "--output-format", "json"]
  cursor:
    binary: "cursor-agent"
    flavors:
      frontier: ["--model", "o3-mini", "--print", "--output-format", "json"]
      fast: ["--model", "gpt-4o-mini", "--print", "--output-format", "json"]
  agy:
    binary: "agy"
    flavors:
      frontier: ["--model", "claude-3-7-sonnet", "--yes", "--analytics-log"]
      fast: ["--model", "gpt-4o-mini", "--yes", "--analytics-log"]
```

---

## 3. Google Agent2Agent (A2A) Protocol Router (`internal/a2a`)

Enables heterogeneous CLI agents to communicate as peers across roles without custom vendor lock-in.

```mermaid
flowchart TD
    subgraph HorizontalA2A [A2A Inter-Agent Collaboration Layer]
        Builder["Builder Agent (claude)"]
        Reviewer["Reviewer Agent (cursor-agent)"]
        A2ARouter["A2A Router & Dispatcher (internal/a2a)"]
    end

    subgraph VerticalTools [Vertical MCP / CLI Tools]
        Worktree["Git Worktree Filesystem & scripts/gate.sh"]
    end

    Builder -->|1. Finish code edits| Worktree
    Builder -->|2. POST /a2a/v1/message:send (review)| A2ARouter
    A2ARouter -->|3. Dispatch diff to Reviewer Agent Card| Reviewer
    Reviewer -->|4. Return structured review verdict| A2ARouter
    A2ARouter -->|5. Deliver response message| Builder
```

### Agent Card Manifest (`/.well-known/agent-card.json`)
Published by the factory router to advertise internal agent capabilities:

```json
{
  "name": "factory-agents",
  "url": "http://127.0.0.1:8080/a2a/v1",
  "version": "1.0.0",
  "skills": [
    {
      "id": "code-review",
      "name": "Automated Code Review",
      "description": "Reviews git diff against acceptance criteria, security, and repo standards",
      "input_schema": {
        "type": "object",
        "properties": {
          "task_id": { "type": "string" },
          "diff": { "type": "string" }
        },
        "required": ["task_id", "diff"]
      }
    },
    {
      "id": "subtask-delegation",
      "name": "Subtask Delegation",
      "description": "Delegates focused sub-problem to a specialist agent"
    }
  ]
}
```

### Primary A2A Workflows

1. **Autonomous Peer Code Review**:
   - Builder agent completes changes and passes `scripts/gate.sh`.
   - Factory engine calls Reviewer agent (`cursor-agent`) via A2A with the diff.
   - If `CHANGES_REQUESTED`: feedback comments inject into Builder's repair loop.
   - If `APPROVED`: promoted to `needs_review` for human sign-off.
2. **Subtask Delegation**:
   - Primary agent encounters an orthogonal task (e.g. database migration or CSS styling).
   - Issues an A2A message to `recipient = "fast-coder"`.
   - Go engine registers child task in SQLite (`parent_task_id = parent.id`), runs child agent, and returns result to parent context.

---

## 4. Embedded OpenInference / OTel Telemetry (`internal/telemetry`)

Standardized hierarchical span tracing persisted to SQLite in WAL mode with <2MB RAM overhead.

```mermaid
flowchart TD
    TaskStart["StartTask(FN-101)"] --> RootSpan["Root Span: task.execute (trace_id = FN-101)"]
    RootSpan --> WorktreeSpan["Child Span: sandbox.checkout (INTERNAL)"]
    RootSpan --> TurnSpan["Child Span: agent.turn.1 (AGENT, claude)"]
    TurnSpan --> ToolSpan["Child Span: tool.exec (TOOL, Edit pkg/auth)"]
    RootSpan --> GateSpan["Child Span: gate.verify (CHAIN, scripts/gate.sh)"]
    GateSpan --> ErrorEvent["Event: gate.verify FAIL (exit 1)"]
    RootSpan --> A2ASpan["Child Span: a2a.review (AGENT, cursor-agent)"]

    RootSpan -.-> SQLiteExporter["Telemetry Exporter -> INSERT INTO spans"]
    SQLiteExporter -.-> OptionalOTLP["Optional: OTLP Background Exporter"]
```

### SQLite Schema (`spans` table)
```sql
CREATE TABLE IF NOT EXISTS spans (
    span_id TEXT PRIMARY KEY,
    trace_id TEXT NOT NULL,             -- Task ID
    parent_span_id TEXT,                -- NULL for root span
    run_id TEXT REFERENCES task_runs(id) ON DELETE CASCADE,
    name TEXT NOT NULL,                 -- 'task.execute', 'agent.turn', 'tool.exec', 'gate.verify', 'a2a.review'
    span_kind TEXT NOT NULL,            -- 'AGENT', 'TOOL', 'CHAIN', 'LLM', 'INTERNAL'
    status_code TEXT NOT NULL,          -- 'OK', 'ERROR'
    status_message TEXT,
    start_time_ns INTEGER NOT NULL,
    end_time_ns INTEGER,
    attributes JSON NOT NULL,           -- OpenInference: llm.model_name, tool.parameters, token counts
    events JSON NOT NULL                -- Timestamped log events
);

CREATE INDEX IF NOT EXISTS idx_spans_trace ON spans(trace_id);
CREATE INDEX IF NOT EXISTS idx_spans_run ON spans(run_id);
CREATE INDEX IF NOT EXISTS idx_spans_status ON spans(status_code);
```

---

## 5. Acceptance Criteria for Phase 2

1. **Multi-Agent Adapters**:
   - `cursor-agent` and `agy` adapters execute tasks inside Sandcastle worktrees.
   - Dynamic model tier flag mapping works cleanly across `frontier`, `fast`, and `local`.

2. **Google A2A Router**:
   - Router serves `POST /a2a/v1/message:send` and `/.well-known/agent-card.json`.
   - Autonomous peer code review loop between `claude` and `cursor-agent` completes end-to-end.
   - Subtasks properly track parent-child hierarchy in SQLite (`parent_task_id`).

3. **Embedded OpenInference Telemetry**:
   - Every task run generates a hierarchical trace tree in the SQLite `spans` table.
   - Spans record OpenInference semantic attributes (`span_kind`, `llm.model_name`, `tool.parameters`, token counts, errors).
   - In-process tracer overhead remains strictly `< 2MB RAM`.

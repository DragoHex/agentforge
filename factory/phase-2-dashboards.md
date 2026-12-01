# Phase 2: Retro Web & Terminal Dashboards

Detailed architectural and UI specification for Phase 2: a lightweight, retro-styled SolidJS web dashboard and a full-featured terminal UI (TUI) built in Go with Bubble Tea, both powered by a real-time Server-Sent Events (SSE) streaming engine with live execution trace inspection.

---

## 1. Phase Objectives & Boundaries

- **Primary Goal**: Total real-time visibility into running agents, log streams, Git diffs, OpenInference execution traces, and human-in-the-loop approval gates.
- **Tech Stack**:
  - Web Dashboard: **SolidJS + Vite** (amber/green phosphor CRT aesthetic).
  - CLI Dashboard: **Go (charmbracelet/bubbletea + lipgloss)**.
  - Streaming Protocol: **Server-Sent Events (SSE)** via Go HTTP server.
  - Packaging: SolidJS web build embedded directly into the Go executable via `//go:embed`.
- **Performance Budget**:
  - Web bundle: **<25KB gzipped**, zero Virtual DOM overhead.
  - Web UI RAM: <20MB browser memory.
  - CLI TUI RAM: **<15MB RAM**.

---

## 2. Real-Time Streaming Architecture

```mermaid
flowchart TD
    subgraph GoDaemon [Go Factory Daemon]
        TaskEngine["Task Engine"]
        Tracer["Embedded OpenInference Tracer"]
        EventHub["SSE Event Hub (broadcast channel)"]
        HTTPRouter["net/http Server (:8080)"]
    end

    subgraph WebSurface [Web Browser Surface]
        WebClient["SolidJS SPA (Amber CRT Theme)"]
    end

    subgraph TerminalSurface [Terminal Surface]
        BubbleTea["Go Bubble Tea TUI (factory tui)"]
    end

    TaskEngine -->|Publish TaskEvent| EventHub
    Tracer -->|Publish SpanEvent| EventHub
    EventHub -->|GET /api/events SSE stream| HTTPRouter
    HTTPRouter -->|EventSource| WebClient
    HTTPRouter -->|EventSource or Direct Channel| BubbleTea
    WebClient -->|POST /api/tasks/{id}/approve| HTTPRouter
    WebClient -->|POST /api/tasks/{id}/resume| HTTPRouter
    BubbleTea -->|Keybindings: a, r, t| HTTPRouter
```

### Event Streaming Specification (`/api/events`)
Standard SSE protocol (`Content-Type: text/event-stream; Cache-Control: no-cache;`).

```json
event: task_status
data: {"task_id": "FN-101", "status": "running", "agent": "claude", "tier": "frontier", "timestamp": "2026-10-23T08:00:00Z"}

event: task_log
data: {"task_id": "FN-101", "stream": "stdout", "chunk": "Editing src/auth.go lines 45-60\n"}

event: task_diff
data: {"task_id": "FN-101", "diff": "diff --git a/src/auth.go b/src/auth.go\n--- a/src/auth.go\n+++ b/src/auth.go\n@@ -45,2 +45,4 @@\n+func VerifyToken()...\n"}

event: task_usage
data: {"task_id": "FN-101", "prompt_tokens": 14200, "completion_tokens": 820, "cache_read_tokens": 10500, "cost_usd": 0.048, "session_id": "sess-claude-9102"}

event: a2a_message
data: {"context_id": "FN-101", "sender": "claude", "recipient": "cursor", "message_type": "review_request", "summary": "Review requested on 2 files (+45/-10)"}

event: trace_span
data: {"trace_id": "FN-101", "span_id": "spn-781", "parent_span_id": "spn-root", "name": "tool.exec", "kind": "TOOL", "status": "OK", "duration_ms": 142, "attributes": {"tool.name": "git diff"}}

event: gate_approval_required
data: {"task_id": "FN-101", "branch": "factory/FN-101", "summary": "All 14 tests passed. Reviewer approved. Ready to squash merge."}
```

---

## 3. Retro Web Dashboard (SolidJS)

### Aesthetic Concept: Amber/Green Phosphor CRT Terminal
- **Palette**:
  - Background: Monochromatic `#0d0f0c` (deep terminal black).
  - Amber Theme: Phosphor amber `#ffb000`, muted amber `#a67300`, glow shadow `0 0 8px rgba(255, 176, 0, 0.4)`.
  - Green Theme: Terminal phosphor `#33ff33`, dark olive `#1e401e`.
  - Borders: ASCII box drawing (`┌─┐│└─┘`) or sharp 1px solid amber borders.
- **Typography**: Strictly monospace (`ui-monospace, "Courier New", monospace`).
- **Visual Effects**: Subtle horizontal scanline overlay via CSS pseudo-element (`repeating-linear-gradient`).

### SolidJS Web Application Wireframe

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│ [■] AGENTFORGE SOFTWARE FACTORY v1.0   TOKENS: 412.5k ($1.24) [CACHE HIT:72%] │
├──────────────────────────────────────────────────────────────────────────────┤
│ [1] KANBAN VIEW    │ [2] LOG STREAM    │ [3] DIFF VIEWER   │ [4] TRACE TREE  │
├────────────────────┼───────────────────┼───────────────────┼─────────────────┤
│ BACKLOG (2)        │ [FN-101] claude   │ diff --git a/auth │ ▼ task.execute  │
│ ┌────────────────┐ │ > verify.sh...    │ --- a/auth.go     │   ├ sandbox.init│
│ │ FN-102: JWT    │ │ > go test ./...   │ +++ b/auth.go     │   ├ agent.turn.1│
│ │ agy:fast       │ │ PASS: TestToken   │ @@ -10,3 +10,4 @@ │   │ └ tool.exec │
│ └────────────────┘ │                   │ + const TTL = 300 │   ├ gate.verify │
│                    │ [14.2k tok|$0.05] │                   │   │ └ [ERR] exit│
│ IN PROGRESS (1)    │                   │                   │   └ agent.turn.2│
│ ┌────────────────┐ │                   │                   │     └ [OK] pass │
│ │ FN-101: Auth   │ │                   │                   │                 │
│ │ claude:frontier│ │                   │                   │                 │
│ └────────────────┘ │                   │                   │                 │
│                    │                   │                   │                 │
│ INTERRUPTED (1)    │                   │                   │                 │
│ ┌────────────────┐ │                   │                   │                 │
│ │ FN-100: Sync DB│ │                   │                   │                 │
│ │ [HALT] 18k tok │ │                   │                   │                 │
│ └────────────────┘ │                   │                   │                 │
├────────────────────┴───────────────────┴───────────────────┴─────────────────┤
│ [ACTIONS] [A] Approve  [S] Steer  [R] Resume Agent  [T] Traces  [X] Abort    │
└──────────────────────────────────────────────────────────────────────────────┘
```

### Component Breakdown (`web/src/`)
```text
web/
├── package.json
├── vite.config.ts
├── tailwind.config.js
└── src/
    ├── index.html
    ├── App.tsx                     # Main layout & tab router
    ├── stores/
    │   ├── events.ts               # SolidJS createSignal() hooked to EventSource
    │   └── traces.ts               # Hierarchical span tree store
    ├── components/
    │   ├── Header.tsx              # Retro title bar & system memory ticker
    │   ├── Kanban.tsx              # Dragless retro lane view of tasks
    │   ├── TaskCard.tsx            # Amber framed card with status glyphs
    │   ├── LogStream.tsx           # Terminal output viewer with autoscroll
    │   ├── DiffViewer.tsx          # Syntax highlighted unified git diff viewer
    │   ├── A2AViewer.tsx           # Inter-agent conversation & review thread pane
    │   ├── TraceViewer.tsx         # Hierarchical trace waterfall & span attribute inspector
    │   └── ApprovalModal.tsx       # Action modal for merge / steer / reject / resume
    └── styles/
        └── crt.css                 # Scanlines, phosphor glow & text shadow
```

### Retro CRT CSS Styling (`web/src/styles/crt.css`)
```css
:root {
  --amber-primary: #ffb000;
  --amber-dim: #7a5400;
  --amber-glow: rgba(255, 176, 0, 0.25);
  --bg-dark: #0f0f0f;
}

body {
  background-color: var(--bg-dark);
  color: var(--amber-primary);
  font-family: ui-monospace, "Cascadia Code", "Courier New", monospace;
  text-shadow: 0 0 2px var(--amber-glow);
}

/* CRT Scanline Overlay */
.crt::after {
  content: " ";
  display: block;
  position: absolute;
  top: 0; left: 0; bottom: 0; right: 0;
  background: linear-gradient(rgba(18, 16, 16, 0) 50%, rgba(0, 0, 0, 0.25) 50%);
  background-size: 100% 4px;
  z-index: 50;
  pointer-events: none;
  opacity: 0.6;
}

.retro-box {
  border: 1px solid var(--amber-primary);
  box-shadow: 0 0 6px var(--amber-glow), inset 0 0 6px var(--amber-glow);
}
```

### Embedding Web Build in Go Daemon
In `internal/api/server.go`:
```go
package api

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed dist/*
var webAssets embed.FS

func RegisterWebRoutes(mux *http.ServeMux) {
	distFS, err := fs.Sub(webAssets, "dist")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(distFS)))
}
```

---

## 4. Terminal UI Dashboard (Go Bubble Tea)

A full terminal interface running as a subcommand: `factory tui`.

### Visual Layout
Built using `charmbracelet/lipgloss` boxes:

```text
 ╔══════════════════════════════════════════════════════════════════════════════╗
 ║ FACTORY TUI :: 3 TASKS | 412k TOK ($1.24) | MEM: 14.2MB | LLM: CLAUDE-3.7    ║
 ╠══════════════════════╦═══════════════════════════════════════════════════════╣
 ║ TASKS                ║ LIVE OUTPUT STREAM: FN-101                            ║
 ║                      ║                                                       ║
 ║ > [RUN]  FN-101      ║ 08:14:02 [claude] Reading pkg/auth/token.go           ║
 ║   Fix Auth Expiry    ║ 08:14:05 [claude] Applying diff (3 files)             ║
 ║   14.2k tok | $0.05  ║ 08:14:08 [verify] Running go test ./...               ║
 ║                      ║ 08:14:10 [verify] ok pkg/auth 0.04s                   ║
 ║   [WAIT] FN-102      ║ 08:14:11 [gate] All automated checks PASSED           ║
 ║   Add Redis Cache    ║                                                       ║
 ║   9.1k tok  | $0.02  ║ Ready for user review.                                ║
 ║                      ╠═══════════════════════════════════════════════════════╣
 ║   [HALT] FN-100      ║ EXECUTION TRACE WATERFALL: FN-101                     ║
 ║   Sync DB Schema     ║ ▼ task.execute (2.4s)                                 ║
 ║   18.1k tok | RESUME ║   ├ sandbox.checkout (12ms)                           ║
 ║                      ║   ├ agent.turn.1 (1.8s) [tokens: 14.2k]              ║
 ║                      ║   └ gate.verify (0.5s) [verify.sh PASS]               ║
 ╠══════════════════════╩═══════════════════════════════════════════════════════╣
 ║ [↑/↓] Select  [Enter] Inspect  [A] Approve  [r] Resume  [t] Traces  [Q] Quit ║
 ╚══════════════════════════════════════════════════════════════════════════════╝
```

### Bubble Tea Model Implementation (`internal/tui/app.go`)
```go
package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Model struct {
	tasks       []TaskItem
	cursorIndex int
	activeLogs  string
	activeDiff  string
	activeSpans []SpanItem
	showTraces  bool
	width       int
	height      int
}

func (m Model) Init() tea.Cmd {
	return listenForSSEEvents()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			if m.cursorIndex > 0 {
				m.cursorIndex--
			}
		case "down", "j":
			if m.cursorIndex < len(m.tasks)-1 {
				m.cursorIndex++
			}
		case "a":
			return m, approveTaskCmd(m.tasks[m.cursorIndex].ID)
		case "r":
			return m, resumeTaskCmd(m.tasks[m.cursorIndex].ID)
		case "t":
			m.showTraces = !m.showTraces
		}
	case EventMsg:
		// Handle SSE log chunks, trace spans, or status updates
		m.handleEvent(msg)
	}
	return m, nil
}

func (m Model) View() string {
	// Lipgloss layout assembling top header, left task list, right log/trace panes, and bottom keybar
	return lipgloss.JoinVertical(lipgloss.Left, m.headerView(), m.bodyView(), m.footerView())
}
```

---

## 5. Human-in-the-Loop Approval & Resumption Action Flow

1. **Gate Trigger**: Verification finishes with Exit Code 0. The task transitions to `needs_review`.
2. **Notification**: SSE publishes `gate_approval_required`.
3. **User Options**:
   - **Approve**: Worker executes `git checkout main && git merge --squash factory/task-$ID && git push origin main`. Worktree is removed.
   - **Steer / Re-prompt**: User submits feedback ("Make the TTL 30 minutes instead of 60"). Worker invokes agent again with user steering input.
   - **Reject / Abort**: Worktree is deleted, branch deleted, task marked `aborted`.
   - **Resume Agent**: If a task fails or aborts due to timeout/crash, pressing `[R]` (Web) or `r` (TUI) triggers `POST /api/tasks/{id}/resume`. Worker re-invokes CLI adapter with persisted `session_id` or uncommitted diff continuation without discarding existing worktree progress.
   - **Inspect Traces**: Toggle Trace Waterfall view via tab `[4]` or `t` key to inspect execution spans, latency, and tool invocations.

---

## 6. Acceptance Criteria for Phase 2

1. Launching `factory daemon` serves the SolidJS dashboard at `http://localhost:8080`.
2. The web interface renders with amber/green phosphor CRT styling and scanlines without UI lag.
3. Task lifecycle transitions, streaming logs, git diffs, real-time token/cost accounting, and OpenInference trace spans update live in the browser via SSE without page refreshes.
4. The SolidJS dashboard includes an interactive Trace Waterfall viewer (`TraceViewer.tsx`) rendering parent-child span trees with duration and token usage.
5. Launching `factory tui` in a terminal displays the Bubble Tea interactive dashboard with live token usage, status metrics, and trace tree toggling via `t`.
6. Approving, rejecting, or resuming a task from either the Web dashboard or the TUI updates both surfaces simultaneously in real time.
7. Triggering a resume on an interrupted task re-attaches to the existing worktree, displays the resumed log stream, and accumulates subsequent token costs into the task's grand total.
8. The entire Go binary with embedded web assets remains under 25MB on disk and uses <20MB resident RAM.

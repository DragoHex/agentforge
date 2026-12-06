[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (3183 tok)
[lean-ctx] no compression applied (mode=aggressive): output was not smaller than the file — returning full content (2178 tok)
# Phase 3: Retro Terminal UI Dashboard (Go Bubble Tea v2) & SSE Stream

Detailed technical specification for Phase 3: a keyboard-navigable, high-performance terminal UI (TUI) built in Go with **Bubble Tea v2 (`charm.land/bubbletea/v2`) & Lip Gloss v2 (`charm.land/lipgloss/v2`)** (`factory tui`), powered by a real-time Server-Sent Events (SSE) streaming engine, with live trace waterfall inspection and approval gates.

---

## 1. Phase Objectives & Boundaries

- **Primary Goal**: Total real-time visibility into running agents, log streams, Git diffs, OpenInference execution traces, and human-in-the-loop approval gates.
- **Tech Stack**:
  - Primary Interface: **Go Bubble Tea v2 (`charm.land/bubbletea/v2` + `charm.land/lipgloss/v2`)** compiled directly into the single `factory` binary.
  - Streaming Protocol: **Server-Sent Events (SSE)** via Go HTTP server (`/api/events`).
  - Web Dashboard (Optional): Lightweight **SolidJS + Vite** CRT web view embedded via `//go:embed`.
- **Performance Budget**:
  - TUI RAM: Strictly **<12MB RAM**.
  - Binary size addition: <8MB (zero Node.js or browser dependencies required for terminal operation).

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

    subgraph TerminalSurface [Terminal Surface: factory tui]
        BubbleTea["Go Bubble Tea TUI (Native Binary)"]
    end

    subgraph WebSurface [Optional Browser Surface]
        WebClient["SolidJS CRT Dashboard"]
    end

    TaskEngine -->|Publish TaskEvent| EventHub
    Tracer -->|Publish SpanEvent| EventHub
    EventHub -->|GET /api/events SSE stream| HTTPRouter
    HTTPRouter -->|SSE Stream or Direct Channel| BubbleTea
    HTTPRouter -->|EventSource| WebClient
    BubbleTea -->|Keybindings: a, r, s, t, x| TaskEngine
    WebClient -->|POST /api/tasks/{id}/*| HTTPRouter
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

## 3. Terminal UI Dashboard (`factory tui`)

A full interactive terminal interface compiled directly into the Go binary.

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

### Bubble Tea v2 Model Implementation (`internal/tui/app.go`)
```go
package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
	case tea.KeyPressMsg:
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
		m.handleEvent(msg)
	}
	return m, nil
}

func (m Model) View() tea.View {
	rendered := lipgloss.JoinVertical(lipgloss.Left, m.headerView(), m.bodyView(), m.footerView())
	v := tea.NewView(rendered)
	v.AltScreen = true
	return v
}
```

---

## 4. Human-in-the-Loop Action Controls

1. **Gate Trigger**: Verification finishes with Exit Code 0 and A2A peer review passes. The task transitions to `needs_review`.
2. **Notification**: SSE publishes `gate_approval_required`.
3. **Actions via TUI**:
   - **`[A]` Approve & Merge**: Executes `git checkout main && git merge --squash factory/task-$ID && git push origin main`. Cleans up worktree.
   - **`[S]` Steer / Re-prompt**: Opens modal input to submit steering feedback ("Extend token TTL to 1 hour").
   - **`[X]` Abort / Reject**: Deletes worktree and temporary branch; marks task `aborted`.
   - **`[R]` Resume Agent**: Re-attaches to existing worktree with persisted `session_id` or uncommitted diff continuation without re-doing work.
   - **`[T]` Toggle Trace Waterfall**: Expands the live OpenInference span hierarchy and timing waterfall.

---

## 5. Acceptance Criteria for Phase 3

1. Launching `factory tui` in any terminal displays the interactive Bubble Tea dashboard with zero external dependencies.
2. Resident memory consumption of `factory tui` remains strictly `< 15MB RAM`.
3. Task lifecycle transitions, streaming logs, git diffs, real-time token/cost accounting, and OpenInference trace spans update live without flicker.
4. Pressing `t` toggles the Trace Waterfall view displaying parent-child spans with millisecond durations and token costs.
5. Approving, steering, or resuming a task directly from keyboard shortcuts operates reliably and updates daemon state immediately.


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
[… truncated at ~4068 of 4150 tokens — use ctx_read with lines= parameter to see specific sections]

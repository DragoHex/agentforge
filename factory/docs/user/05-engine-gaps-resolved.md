# Factory Engine Implementation Gaps & Resolution Matrix

Technical retrospective on the 6 implementation gaps identified and resolved.

---

## Gap Resolution Summary

| ID | Domain | Identified Problem | Implemented Solution | Files Touched |
| :--- | :--- | :--- | :--- | :--- |
| **G1** | Agent Onboarding | Adding new agent required Go code edits and recompilation. | Implemented `agents.yaml` hierarchy (`~/.factory/agents.yaml` + `.factory/agents.yaml`) and generic `SubprocessAdapter`. | `internal/adapters/config.go`, `internal/adapters/subprocess.go`, `cmd/factory/main.go` |
| **G2** | HTTP API Stability | `POST /api/tasks/{id}/resume` used `r.Context()`, terminating background tasks on HTTP client disconnect. | Switched background goroutines to detached `context.Background()`. Added duplicate prevention for active tasks. | `internal/api/server.go`, `internal/api/api_test.go` |
| **G3** | Daemon Worker Loop | `POST /api/tasks` left tasks pending indefinitely without an autonomous consumer. | Implemented `WorkerPool` with configurable concurrency limit (`-concurrency`). | `internal/engine/worker.go`, `cmd/factory/main.go` |
| **G4** | CLI Operations | No dedicated CLI retry command; `factory tasks` lacked status filtering. | Added `factory retry <task_id>` and `factory tasks -status <status>`. | `cmd/factory/main.go`, `cmd/factory/cli_test.go` |
| **G5** | Peer Review Roles | Peer reviewer role was hardcoded to `cursor-reviewer`. | Added `-reviewer` flag to `run` and `daemon`, with fallback to `agents.yaml`. | `cmd/factory/main.go`, `internal/engine/engine.go` |
| **G6** | Spec Execution | Spec parser only executed single task without updating spec checkboxes. | Implemented multi-task spec loop with `MarkTaskChecked` worktree git commits. | `internal/engine/spec.go`, `cmd/factory/main.go` |

---

## Failure Policy & Dependency Block Architecture

```mermaid
graph TD
    A[Task Execution Fails 3 Strikes] --> B{RetryCount < 3?}
    B -->|Yes| C[Increment RetryCount<br/>Status: pending<br/>Auto-retry scheduled]
    B -->|No| D{Has Pending Dependents?}
    D -->|No| E[Status: failed<br/>Worker continues next task]
    D -->|Yes| F[Status: needs_review<br/>Alert emitted<br/>Blocks dependents until human intervention]
```

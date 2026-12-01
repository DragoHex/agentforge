# Task Tracking and Retries Guide

How to monitor active, upcoming, and completed tasks, and trigger manual or automated retries.

---

## 1. Interactive Terminal UI (`factory tui`)

Launch the CRT terminal dashboard:
```bash
./factory tui -addr http://127.0.0.1:8080 -db ~/.factory/factory.db
```

### Layout Overview
```
┌───────────────────────────────────┬────────────────────────────────────────────┐
│ AGENTFORGE FACTORY v2.1           │ AGENTS: ● cursor (1)   │ TASKS: 4          │
├───────────────────────────────────┼────────────────────────────────────────────┤
│ ACTIVE TASKS (1)                  │ [1] Logs   [2] Diff   [3] Traces   [4] Spec│
│  AGENTS: ● cursor (1)             │ ────────────────────────────────────────── │
│ > [RUN] Fix Cache Race            │ === RUN TestCacheExpiry                    │
│   cursor (14k tok)                │ --- PASS: TestCacheExpiry (0.01s)          │
├───────────────────────────────────┤ PASS                                       │
│ COMPLETED TASKS (3)               │                                            │
│   [PASS] Add Health Probe         │                                            │
│   [FAIL] Migrate Redis            │                                            │
└───────────────────────────────────┴────────────────────────────────────────────┘
```

### Hotkeys & Controls
- `[↑/↓]` or `[k/j]`: Navigate tasks seamlessly across active and completed lists.
- `[h]`: Jump cursor directly between Active and Completed panes.
- `[1..4]` or `[Tab]`: Switch detail tabs (Logs, Diff, Traces, Spec).
- `[r]`: **Resume / Retry** selected failed or interrupted task.
- `[a]`: **Approve** and squash merge selected task into main.
- `[x]`: **Abort** selected task and delete sandbox worktree.
- `[R]`: Refresh task queue from daemon HTTP API.

---

## 2. CLI Inspection (`factory tasks`)

List all tasks with status, token usage, and cost:
```bash
./factory tasks
```

### Filtering by Status
Filter tasks by exact status string (`running`, `pending`, `needs_review`, `completed`, `failed`, `aborted`):
```bash
# View all currently running tasks
./factory tasks -status running

# View all failed tasks needing inspection
./factory tasks -status failed

# View tasks ready for review/merge
./factory tasks -status needs_review
```

---

## 3. Retrying Tasks

### Method A: CLI Retry (`factory retry`)
Re-execute a failed or interrupted task directly:
```bash
./factory retry <task_id>
```
Resets strike count and retry counters, re-enqueues as `pending`, and executes in an isolated sandbox.

### Method B: TUI Hotkey (`[r]`)
1. In `factory tui`, use `[h]` or arrow keys to highlight the failed task in the lower pane.
2. Press `[r]`.
3. Notification `[RESUMED]` appears; task moves to upper Active pane and begins executing.

### Method C: HTTP REST API
```bash
curl -X POST http://127.0.0.1:8080/api/tasks/<task_id>/resume
```
Executes asynchronously with a detached background context.

---

## 4. Automated 3x Retry Policy & Dependency Resolution

When tasks run inside `factory daemon`:
1. **Under 3 Retries**: If verification fails all strikes, Factory automatically increments `retry_count`, logs `task_retry_scheduled`, and re-enqueues as `pending`.
2. **After 3 Retries (Exhausted)**:
   - **No Dependents**: Marked as `failed`. Daemon worker proceeds to next pending task.
   - **Dependent Tasks Exist**: If downstream tasks depend on this task (`parent_task_id`), Factory halts the dependent pipeline and marks the task as `needs_review`, emitting an intervention alert for human resolution.

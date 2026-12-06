# Task and Feature Spec Authoring Guide

How to author, submit, and run tasks and feature specifications in AgentForge Software Factory.

---

## 1. Quick Execution via CLI (`factory run`)

### Using Raw Prompts
For single, focused coding changes:
```bash
./factory run "Add HTTP timeout configuration to webhook client"
```

### Optional Flags
```bash
./factory run -agent cursor -tier fast -repo /path/to/repo "Fix auth token expiry"
```

---

## 2. Structured Feature Specifications (`.md`)

For multi-step or architecturally guarded changes, author a Markdown spec following `sdlc/specs/_template.md`.

### Spec Markdown Format
```markdown
# Feature: User JWT Authentication

## Goal
Provide secure stateless authentication using JWT with 15-minute TTL.

## Acceptance criteria
- AC-1: Given valid credentials, when POST /login, then return JWT token.
- AC-2: Given expired token, when access protected route, then return 401.

## Constraints
- Standard library only. No external crypto packages.

## Decisions
- HMAC-SHA256 signature algorithm.

## Tasks
- [ ] T1 (AC-1): Implement token signing and verification helpers
- [ ] T2 (AC-1): Add POST /login handler endpoint
- [ ] T3 (AC-2): Wire authentication middleware into router
```

### Multi-Task Spec Execution Loop
Execute entire spec sequentially:
```bash
./factory run sdlc/specs/my-feature.md
```

Factory autonomously:
1. Parses all unchecked tasks (`- [ ]`).
2. Isolates task in sandcastle Git worktree under `/tmp/factory/sandboxes/`.
3. Runs agent repair loop through SDLC gate tests.
4. On pass: marks task completed (`- [x]`) in spec file, commits to branch, and advances to next task.
5. On failure: halts loop, preserves worktree diff for inspection, and leaves remaining tasks untouched.

---

## 3. Remote Task Submission via HTTP REST API

Queue tasks remotely to `factory daemon`:

### Create Task Endpoint
```bash
curl -X POST http://127.0.0.1:8080/api/tasks \
  -H "Content-Type: application/json" \
  -d '{
    "title": "Fix token race condition",
    "prompt": "Fix token expiration race condition in cache.go",
    "repo_path": "/path/to/repo",
    "base_branch": "main",
    "agent": "cursor",
    "tier": "fast"
  }'
```

### Task Creation Lifecycle
1. Task recorded in SQLite as `pending`.
2. Daemon broadcasts `task_created` on SSE stream (`/api/events`).
3. Autonomous daemon worker pool consumes task according to concurrency limits.

---

## 4. Sandcastle Worktree Isolation

Factory guarantees active working trees are never corrupted:
- Every task runs in an isolated worktree branch (`factory/<task-id>`) under `/tmp/factory/sandboxes/<id>/`.
- Host file permissions (`UID:GID`) are preserved.
- Main repository branch is untouched until user approves and merges via TUI (`[a]`) or API (`POST /api/tasks/{id}/approve`).

---
name: a2a-collaboration
description: Agent2Agent (A2A) protocol implementation for inter-agent communication, peer code review, and task delegation
triggers: ["a2a", "agent to agent", "inter-agent communication", "code review delegation", "peer review", "subtask delegation"]
---

# Agent2Agent (A2A) Collaboration Protocol

Standardized inter-agent communication based on Google's Agent2Agent (A2A) open protocol. Enables autonomous peer-to-peer collaboration across heterogeneous agents (`claude`, `cursor-agent`, `agy`, external bots) for task delegation, automated code reviews, and multi-turn negotiation.

---

## 1. Core Concepts & Boundaries

- **MCP (Vertical)**: Agent <-> Local Tools (`git`, `tree-sitter`, `verify.sh`, file system).
- **A2A (Horizontal)**: Agent <-> Peer Agent (`builder` <-> `reviewer`, `orchestrator` <-> `specialist`).
- **Agent Card**: JSON identity & capability manifest published by each agent at `/.well-known/agent-card.json`.
- **A2A Message**: Communication turn containing structured `parts` (`text`, `diff`, `json`).
- **A2A Task**: Asynchronous unit of work tracked across agents with states: `SUBMITTED`, `WORKING`, `COMPLETED`, `FAILED`.

---

## 2. Agent Card Manifest (`/.well-known/agent-card.json`)

Each factory agent exposes a card defining its role and endpoints:

```json
{
  "name": "factory-reviewer",
  "description": "Specialized code review agent focusing on security, edge cases, and repo standards",
  "url": "http://127.0.0.1:8080/a2a/v1/agents/reviewer",
  "organization": "AgentForge Factory",
  "version": "1.0.0",
  "capabilities": {
    "streaming": true,
    "push_notifications": false
  },
  "skills": [
    {
      "id": "code-review",
      "name": "Automated Code Review",
      "description": "Reviews git diff against base branch, checks conventions and tests",
      "input_schema": {
        "type": "object",
        "properties": {
          "task_id": { "type": "string" },
          "diff": { "type": "string" },
          "summary": { "type": "string" }
        },
        "required": ["task_id", "diff"]
      }
    }
  ],
  "interfaces": [
    {
      "url": "http://127.0.0.1:8080/a2a/v1/message:send",
      "protocol_binding": "HTTP+JSON",
      "protocol_version": "1.0"
    }
  ]
}
```

---

## 3. Core RPC Endpoints (Go Daemon Bridge)

Factory Go daemon provides the A2A HTTP router on port `8080` (or Unix domain socket):

### A. SendMessage (`POST /a2a/v1/message:send`)

Synchronous / asynchronous message dispatch to a peer agent.

**Request Payload:**
```json
{
  "jsonrpc": "2.0",
  "id": "msg-001",
  "method": "SendMessage",
  "params": {
    "sender": "claude-builder",
    "recipient": "cursor-reviewer",
    "context_id": "task-FN-101",
    "message": {
      "role": "user",
      "parts": [
        {
          "type": "text",
          "text": "Please review the implementation for FN-101 (JWT TTL support)."
        },
        {
          "type": "diff",
          "text": "diff --git a/pkg/auth/token.go b/pkg/auth/token.go\n..."
        }
      ]
    }
  }
}
```

**Response Payload (Immediate Task Returned):**
```json
{
  "jsonrpc": "2.0",
  "id": "msg-001",
  "result": {
    "task": {
      "id": "a2a-task-402",
      "context_id": "task-FN-101",
      "status": "WORKING",
      "created_at": "2026-10-15T08:30:00Z"
    }
  }
}
```

### B. SendStreamingMessage (`POST /a2a/v1/message:stream`)

Streams real-time thoughts, progress, and review comments via SSE (`text/event-stream`).

```text
event: task_status
data: {"task_id": "a2a-task-402", "status": "WORKING"}

event: message_delta
data: {"role": "agent", "part": {"type": "text", "text": "Inspecting pkg/auth/token.go line 42: TTL check looks correct.\n"}}

event: task_status
data: {"task_id": "a2a-task-402", "status": "COMPLETED", "verdict": "APPROVED"}
```

---

## 4. Key Factory Workflows

### Workflow 1: Autonomous Peer Code Review

```mermaid
sequenceDiagram
    participant Builder as Builder Agent (claude)
    participant Engine as Factory Go Engine
    participant Reviewer as Reviewer Agent (cursor-agent)

    Builder->>Engine: Finish code modifications & local verify.sh pass
    Engine->>Engine: Generate git diff for task worktree
    Engine->>Reviewer: A2A SendMessage (code-review skill, diff, specs)
    Reviewer->>Reviewer: Inspect diff against repo rules & standards
    alt Review Approved
        Reviewer-->>Engine: A2A Result: {"verdict": "APPROVED", "comments": []}
        Engine->>Engine: Mark task "needs_human_approval"
    else Changes Requested
        Reviewer-->>Engine: A2A Result: {"verdict": "CHANGES_REQUESTED", "comments": ["Line 42: unchecked nil pointer"]}
        Engine->>Builder: Dispatch repair prompt with Reviewer feedback
    end
```

### Workflow 2: Subtask Delegation

When a primary agent identifies a distinct sub-problem (e.g. database migration script or frontend UI mock):
1. Primary agent issues A2A request to `http://127.0.0.1:8080/a2a/v1/message:send`:
   - `recipient`: `fast-coder` (or `agy`)
   - `parts`: Task description and target file paths.
2. Go daemon allocates sub-task in SQLite: `parent_task_id = "FN-101"`.
3. Go daemon assigns sub-agent into the worktree or isolated child worktree.
4. On completion, daemon returns result message back to parent agent context.

---

## 5. Agent Invocation via Shell / CLI

Agents can communicate with peer agents directly from within bash tool execution:

```bash
# Delegate review to Reviewer agent
curl -s -X POST http://127.0.0.1:8080/a2a/v1/message:send \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": "rev-01",
    "method": "SendMessage",
    "params": {
      "sender": "builder",
      "recipient": "reviewer",
      "context_id": "'"$FACTORY_TASK_ID"'",
      "message": {
        "role": "user",
        "parts": [
          {"type": "text", "text": "Review diff against origin/main"},
          {"type": "diff", "text": "'"$(git diff origin/main | sed 's/"/\\"/g')"'"}
        ]
      }
    }
  }' | jq .
```

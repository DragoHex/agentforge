# Roles and Agent Assignment Guide

How to configure model tiers, assign specialized roles, and enable A2A peer code review.

---

## 1. Built-in Agents & Tier Selection

Factory provides built-in integration with top coding agents:
- `claude` (Claude Code CLI)
- `cursor` (Cursor Agent CLI)
- `agy` (Ants CLI)
- Custom agents defined in `agents.yaml`

### Selecting Tiers
Control LLM reasoning power using the `-tier` flag:

| Tier | Typical Models | Recommended Use Cases |
| :--- | :--- | :--- |
| `fast` | Claude 3.5 Haiku, Gemini Flash, local models | Quick bug fixes, single-function additions, boilerplate, formatting |
| `frontier` | Claude 3.7 Sonnet / Opus, Gemini Pro | Complex architectural refactoring, subtle concurrency bugs, cross-module redesign |

```bash
# High-speed fix with fast tier
./factory run -agent cursor -tier fast "Add unit test for phone number sanitizer"

# Complex architecture with frontier tier
./factory run -agent claude -tier frontier "Migrate session storage from memory to Redis"
```

---

## 2. Role-Based Agent Assignment

### Implementer Agent
The agent assigned with `-agent` implements the code and fixes test regressions across 3 repair strikes:
```bash
./factory run -agent cursor "Implement OpenTelemetry span collector"
```

### Reviewer Agent (A2A Peer Code Review)
Factory runs automated peer review before marking tasks as ready for merge.
The reviewer agent audits the `git diff` against acceptance criteria, security, and repo invariants.

Assign reviewer via CLI flag:
```bash
./factory run -agent claude -reviewer cursor-reviewer "Refactor auth middleware"
```

Or configure defaults in `~/.factory/agents.yaml`:
```yaml
reviewer: cursor-reviewer
```

### Review Workflow
```
Implementer Agent (e.g. claude)
       │
       ▼
SDLC Verification Gate (`make verify` & `gate.sh`)
       │
       ▼ Passed
A2A Peer Code Review (e.g. cursor-reviewer)
       │
       ├─► REJECTED ──► Implementer fixes changes (Strike 2/3)
       │
       ▼ APPROVED
Status: `needs_review` (Ready for human approval & squash merge)
```

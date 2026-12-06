# Agent-driven SDLC pipeline (stack-agnostic)

Light spec -> plan -> locked tests -> verification loop -> CI gates -> independent review -> human merge.
Stack lives only in the `Makefile`. Everything else is generic.

## Flow

```
 HUMAN            AGENT (plan mode)     AGENT (tests)        LOOP (fresh ctx per task)         CI + REVIEW           HUMAN
 write spec  -->  plan + task list  -->  failing tests  -->  impl one task                 -->  make verify      -->  merge
 specs/x.md       prompts/plan.md        prompts/tests.md    make verify + scripts/gate.sh     scripts/gate.sh
                  human approves         human reviews,      green => tick + commit            reviewer agent
                                         test-lock.sh lock   red => restore locked tests, retry (max 3), stop
```

## Files

| File | Role |
|---|---|
| `AGENTS.md` / `CLAUDE.md` | Rules for agents. CLAUDE.md just imports AGENTS.md. |
| `specs/_template.md` | One-page spec: goal, non-goals, ACs, decisions, task list. |
| `prompts/*.md` | Plan, tests, reviewer prompts. |
| `Makefile` | Stack contract. `make verify` = definition of done. Fails until configured. |
| `scripts/loop.sh` | Ralph-style loop. Owns verify, gate, tick, commit, retry, stuck detection, metrics. |
| `scripts/gate.sh` | Locked tests untouched, protected paths untouched, no new skipped tests, diff size cap. |
| `scripts/test-lock.sh` | Hash-lock reviewed tests. New tests allowed, edits/deletes of locked ones are not. |
| `.claude/settings.json` + `hooks/` | Block dangerous commands and edits to protected/locked files; Stop hook refuses "done" while red. |
| `.github/workflows/ci.yml` | `make verify` on every PR + gate on `agent/*` branches. |
| `.github/workflows/agent-review.yml` | Separate reviewer agent comments on PR. |
| `.github/CODEOWNERS` | Humans own pipeline files. |
| `.agent/` | `PROGRESS.md` (loop memory), `tests.lock`, local logs + `metrics.csv` (gitignored). |

## Setup (30 min)

1. Copy into repo. Merge `.gitignore`. `chmod +x scripts/*.sh .claude/hooks/*.sh`. Needs `jq`, `git`, `make`.
2. Fill the Makefile with your stack's commands (examples inside). Confirm `make verify` is green on a clean checkout.
3. Fill `AGENTS.md` Conventions + Architecture. Replace `@your-handle` in CODEOWNERS.
4. Branch protection on `main`: require CI, require CODEOWNERS review, block direct pushes, block force push.
5. CI: add toolchain setup to `ci.yml`. Add `ANTHROPIC_API_KEY` secret if using review workflow.
6. Adjust `PATHSPECS` in `scripts/test-lock.sh` to your test layout.

## Per-feature run

```bash
cp specs/_template.md specs/my-feature.md        # human: fill Goal, ACs, Constraints
# 1. Plan: run agent in plan mode with prompts/plan.md + the spec. Human approves task list.
# 2. Tests: agent writes failing tests via prompts/tests.md. Human reviews them, then:
scripts/test-lock.sh lock && git add -A && git commit -m "tests: my-feature"
# 3. Implement:
scripts/loop.sh specs/my-feature.md
# 4. Open PR from branch agent/my-feature. CI + gate + reviewer agent run. Human reviews and merges.
```

## Knobs

`MAX_ITERS` (20), `MAX_STUCK` (3 attempts per task), `ITER_TIMEOUT` (1800s), `MAX_DIFF_LINES` (600), `AGENT_CMD` (any CLI that reads a prompt from stdin).

## Metrics (`.agent/metrics.csv`)

Track per PR: first-try pass rate, attempts per task, seconds per task, human review revisions, escaped bugs, cost per merged PR.
Loosen human gates per risk class only when these are good for a while.

## Known limits (read this)

- Locked tests only protect what the tests cover. Weak ACs => weak tests => green but wrong. Human test review is the highest-leverage step.
- Hook JSON fields, CLI flags (`claude -p ...`), and the review action inputs may change. Verify against current docs before trusting.
- `gate.sh` pattern checks are heuristics. Extend for your test frameworks.
- Loop does not push. Keep it that way until trust is earned.
- Brownfield + vague specs = loop burns tokens. Fix the spec, do not raise MAX_ITERS.

# AGENTS.md

Rules for any coding agent in this repo. Keep short. Human owns this file.

## Commands
- `make verify` : the only definition of "done" (fmt-check, lint, typecheck, test, build).
- `make test`, `make lint` : fast inner loop.

## Workflow
1. Read the spec in `specs/` and `.agent/PROGRESS.md`.
2. Do exactly ONE task from the spec's Tasks list.
3. Run `make verify`. Fix until green. Never claim done while red.
4. Append 2-3 lines to `.agent/PROGRESS.md`: what changed, gotchas, what is next.

## Hard rules
- Never edit: locked tests (listed in `.agent/tests.lock`), `.github/`, `scripts/`, `.claude/`, `Makefile`, this file.
  Need a change there? Stop and write the request in `.agent/PROGRESS.md`.
- Never skip, disable, or weaken a test, lint rule, or type check to get green.
- No new dependency unless the spec's "Decisions" section allows it.
- No secrets. Do not read `.env*`. No network calls outside the task.
- Stay in scope. Out-of-scope finding: note it in PROGRESS.md, do not fix it.
- Small diffs. If a task needs more than ~400 changed lines, stop and say the task is too big.
- In loop mode do not commit, push, or rewrite git history. The loop/human does.

## Conventions
<!-- Fill in: layout, naming, error handling, logging, test style. Link to docs, do not paste them. -->

## Architecture
<!-- Fill in: 5-10 lines + links to design docs. -->

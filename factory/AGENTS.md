# AGENTS.md — AgentForge Factory

Guidance and hard rules for AI coding agents operating within `factory/`.

---

## Commands

- `make -f sdlc/Makefile verify` : Full verification gate (fmt-check, lint, typecheck, race tests, build).
- `go test -v -race -count=1 ./...` : Fast inner test loop with Go race detector.
- `go build -o factory ./cmd/factory` : Build single static CLI/daemon binary.
- `bash sdlc/scripts/gate.sh` : Run deterministic SDLC quality gates (diff cap, test-lock audit, protected path guards).
- `gofmt -w .` : Format all Go files before checking in.

---

## Core Rules

1. **DOCUMENTATION PARITY (MANDATORY)**:
   - **Update `factory/README.md` for EVERY major change**:
     - Adding or altering CLI subcommands or flags.
     - Adding or updating HTTP API endpoints.
     - Changing database schemas (`schema.sql`).
     - Adding new agent adapters, components, or phase milestones.
     - Shifting architectural boundaries.
   - Never consider a feature complete if `README.md` is out of date.

2. **TEST-DRIVEN DEVELOPMENT (TDD)**:
   - Always write failing test first (`red`), implement minimal working logic (`green`), verify zero race warnings (`-race`).
   - Test at public seams (`internal/db`, `internal/worktree`, `internal/adapters`, `internal/verifier`, `internal/engine`, `internal/api`).
   - Never mock internals or write tautological tests.

3. **MINIMAL RESOURCE FOOTPRINT (<25MB RAM)**:
   - The core daemon must remain under **25MB resident RAM**.
   - Do not add heavy dependencies. Use Go standard library + embedded pure-Go SQLite (`modernc.org/sqlite`).
   - Do not introduce CGO requirements or bloated microservice frameworks.

4. **SANDCASTLE WORKTREE ISOLATION**:
   - All agent coding tasks execute in temporary host Git worktrees under `/tmp/factory/sandboxes/`.
   - Never run modifications directly against the active root working tree.
   - Always preserve host `UID:GID` file ownership.

5. **SDLC QUALITY GATES**:
   - Never disable, skip, or weaken tests or linter rules to get green.
   - Respect test locks (`sdlc/scripts/test-lock.sh`). If locked tests are altered, the gate restores them automatically.
   - Keep task diffs small (<600 lines). If a change exceeds this limit, decompose it into smaller tasks.

---

## Architecture Map

- `cmd/factory/` : CLI entrypoints (`factory run`, `factory daemon`, `factory tasks`).
- `internal/db/` : Pure-Go SQLite in WAL mode with busy timeout handling.
- `internal/worktree/` : Git worktree sandbox creation, branch assignment, and teardown.
- `internal/adapters/` : Agent runners implementing `AgentAdapter` interface (`Execute`).
- `internal/engine/` : Task state machine, Markdown spec ingestion, 3-strike repair loop, recovery sweeper.
- `internal/projector/` : Projects canonical lore (`.factory/memory.md`) and hooks into worktrees.
- `internal/verifier/` : Executes stack `make verify`, `scripts/gate.sh`, and handles pre-merge rebases.
- `internal/api/` : HTTP REST & streaming endpoints for daemon mode.
- `sdlc/` : Single source of truth for Makefile stack contract, scripts, hooks, and specs.
- `docs/plans/` : 6-phase master architectural blueprints.

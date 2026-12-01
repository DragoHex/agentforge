# Feature: <name>

## Goal
One paragraph. Why this exists, who it is for.

## Non-goals
- What this explicitly does NOT do.

## Acceptance criteria
Testable. One behaviour each. Tests will be derived from these and named with the id.
- AC-1: Given <state>, when <action>, then <observable result>.
- AC-2: ...
- AC-3 (failure): Given <bad input>, when <action>, then <error behaviour>.

## Constraints
- Performance, security, compatibility, API contracts, data limits.

## Decisions
- Allowed new dependencies: none
- Key design choices already made (so the agent does not re-decide them).

## Tasks
Each task = one focused change, small enough for one agent context. Reference AC ids.
The loop picks the first unchecked box.
- [ ] T1 (AC-1): ...
- [ ] T2 (AC-2): ...
- [ ] T3 (AC-3): ...

## Open questions
- Anything ambiguous. Resolve BEFORE running the loop.

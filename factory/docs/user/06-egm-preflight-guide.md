# EGM Pre-Flight Spec Drafting & Goldfish Readiness Guide

How AgentForge Software Factory applies the Elephant-Goldfish Model (EGM) before executing tasks.

---

## 1. Overview: Spec-Driven Pre-Flight

Before writing code in sandcastle worktrees, Factory enforces the **Elephant-Goldfish Model (EGM)** as a mandatory pre-flight gate. This eliminates the "weeds syndrome" (agents writing speculative code before architectural placement is verified) and prevents context pollution.

```
Task (Prompt or Spec)
       │
       ▼
Elephant Drafter (Frontier Model) ──► Writes docs/designs/<slug>.md
       │
       ▼
Goldfish Review Swarm (Parallel Fast Tier, Zero-Context)
 ├── Lens 1: Zoom Out (YAGNI, Simplicity, Codebase Reuse)
 ├── Lens 2: Comprehension (Self-Contained Reader)
 ├── Lens 3: Design Critic (Failure Modes, Scale, Security)
 └── Lens 4: Implementation Readiness (Signatures, Files, Test Cases)
       │
       ▼
Synthesizer compiles goldfish_review_report.md
       │
       ├── Blockers == 0 ──► AUTO-PROCEED to Sandcastle Code Execution
       │
       └── Blockers > 0  ──► Status: spec_review [SPEC]
                              TUI Escrow (Human inspects report in Spec Tab)
                              [a] Override/Approve | [r] Retry Drafter
```

---

## 2. The Elephant Drafter

When `factory run` is invoked with a prompt without an explicit spec file:
1. Factory invokes the Elephant Drafter using the **Frontier Tier** agent (`claude` or configured frontier model).
2. The drafter generates a formal EGM technical specification following `skills/egm_draft/references/design_doc.md`.
3. The specification is saved to:
   ```
   docs/designs/<feature-slug>.md
   ```
   and tracked in version control.

---

## 3. The 4-Lens Goldfish Review Swarm

The specification is immediately audited by 4 concurrent Goldfish subagents running in the **Fast Tier** with **strictly zero conversational context**:

| Lens | Rubric / Standard | Focus Area |
| :--- | :--- | :--- |
| **Zoom Out** | `zoom-out-standard.md` | YAGNI, simplicity, platform primitives, preventing reinvented libraries. |
| **Comprehension** | `agents/comprehension.md` | Clarity, missing assumptions, unexplained jargon, self-containment. |
| **Design Critic** | `feature-spec-standard.md` | Bottlenecks, failure modes, concurrency, data consistency, security risks. |
| **Implementation Readiness** | `implementation-readiness-standard.md` | File paths, function signatures, test cases, atomic `- [ ]` task checkboxes. |

Findings are grouped into `Blocker`, `Major`, and `Nit`.

---

## 4. The Readiness Gate & TUI Escrow

### Zero Blockers (Automated Pass)
If all 4 lenses return 0 `Blocker` findings, Factory logs `egm_spec_approved` and immediately proceeds to sandcastle worktree creation and 3-strike code generation.

### Blockers Detected (`spec_review` State)
If one or more blockers are detected:
1. Task transitions to `spec_review`.
2. Appears in the upper `ACTIVE TASKS` pane in `factory tui` with a cyan `[SPEC]` badge.
3. The complete `EGM Goldfish Review Report` is rendered directly in the **Spec Tab `[4]`**, detailing each blocker, affected scope, and recommendations.

### Human Resolution Hotkeys
- **`[a]` (Approve)**: Human overrides the blockers, approves the spec, and transitions the task into sandcastle code implementation.
- **`[r]` (Resume/Retry)**: Re-runs the drafter and reviewer loop to resolve the Goldfish findings.

---

## 5. Bypassing EGM for Trivial Changes

For small 1-line changes or quick experiments where a full design doc is unnecessary, use the `-no-spec` flag:
```bash
./factory run -no-spec "Fix typo in log message"
```
This skips the EGM pre-flight and executes directly in the sandcastle worktree.

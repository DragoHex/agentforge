# Evaluation Report: SolidJS + Vite Task Execution & Factory Engine Improvements

**Target Project:** `/Users/msp/repo/solidjs-vite-throwaway`  
**Agent:** Cursor Agent (`agent`)  
**Frontier Model (High):** `gemini-3.8-flash-high`  
**Usual Model (Fast/Standard):** `gemini-3.8-flash-medium`  

---

## 1. Executive Summary & Comparative Matrix

Two full lifecycle tasks were executed against the throwaway repository:
- **Iteration 1 (With EGM Pre-Flight Pipeline):** Created complete SolidJS + Vite application from scratch with fine-grained reactivity, theme toggle, and showcase cards. The Elephant Drafter (`gemini-3.8-flash-high`) generated the formal design doc; the 4-Lens Goldfish Swarm (`gemini-3.8-flash-medium`) audited the specification, verified 0 blockers, and Cursor Agent implemented the application in an isolated worktree.
- **Iteration 2 (Direct Execution via `-no-spec` Bypass):** Added high-contrast dark mode toggle, reactivity lab, and interactive animated tabs component directly in a sandcastle worktree without pre-flight design doc generation.

| Metric | Iteration 1 (With EGM) | Iteration 2 (Direct `-no-spec`) |
| :--- | :--- | :--- |
| **Task ID** | `task-1793103077016286000-ecc452ca` | `task-1793108123343625000-a7bb9d44` |
| **Execution Mode** | Elephant Draft + Goldfish Review + Code Worktree | Direct Worktree Sandbox |
| **Drafter Model** | `gemini-3.8-flash-high` | N/A (Bypassed) |
| **Coder Model** | `gemini-3.8-flash-medium` | `gemini-3.8-flash-medium` |
| **Reviewer Model** | `gemini-3.8-flash-medium` (Goldfish + A2A) | `gemini-3.8-flash-medium` (A2A only) |
| **Total Duration** | 15m 05s (905s) | 10m 20s (620s) |
| **Prompt Tokens** | 29,428 | 247,103 |
| **Completion Tokens**| 2,436 | 23,322 |
| **Verification Gate**| Strike 1 Passed (`npm run build`) | Strike 1 Passed (`npm run build`) |
| **A2A Code Review**| APPROVED (92.1s) | APPROVED (194.3s) |
| **Artifact Output** | Production bundle (`dist/`) + Spec (`docs/designs/`) | Production bundle (`dist/`) + 3 reactive components |

---

## 2. Telemetry Traces & Span Hierarchy (OpenInference)

### Iteration 1 Spans (`task-1793103077016286000-ecc452ca`)
```
▼ task.execute (2,174,127ms) [OK]
  ├ egm.preflight (346,286ms) [OK]
  │   ├ egm.draft (242,777ms) [OK - docs/designs/create-a-single-page-solidjs-and-vite-applicatio.md]
  │   └ egm.goldfish_review (103,507ms) [OK - VERDICT_READY]
  ├ sandbox.checkout (154ms) [OK]
  ├ agent.turn.1 (1,733,943ms) [OK]
  ├ gate.verify (1,370ms) [OK]
  └ a2a.review (92,096ms) [OK]
```

### Iteration 2 Spans (`task-1793108123343625000-a7bb9d44`)
```
▼ task.execute (619,778ms) [OK]
  ├ sandbox.checkout (142ms) [OK]
  ├ agent.turn.1 (423,498ms) [OK]
  ├ gate.verify (1,544ms) [OK]
  └ a2a.review (194,293ms) [OK]
```

---

## 3. Evaluation of Generated Code & Deliverables

1. **Iteration 1 Deliverables:**
   - `docs/designs/create-a-single-page-solidjs-and-vite-applicatio.md`: Valid EGM design document specifying Goals, Non-Goals, CUJs, and architectural component structure.
   - `package.json` & `vite.config.js`: Clean setup using `solid-js` v1.9.17, `vite-plugin-solid` v2.11.14, and `vite` v8.3.4.
   - `src/App.jsx`: Responsive layout with reactive signals (`createSignal`), computed memos (`createMemo`), feature showcase cards, and instant theme switching.
   - Production Build: `vite build` completed cleanly in 189ms.

2. **Iteration 2 Deliverables:**
   - `src/Tabs.jsx`: Multi-tab interface featuring animated indicators (`requestAnimationFrame`), reactivity playground (counter × multiplier), live contrast inspector, and source code viewer.
   - `src/App.css`: High-contrast styling with smooth CSS transitions.
   - Production Build: Zero TypeScript/JSX syntax errors; compiled bundle size is 34.6 kB JS (11.7 kB gzip).

---

## 4. TUI Monitor Observations & Friction Identified

The background TUI monitor sub-agent and runtime executions surfaced four critical friction points:

1. **Slug Truncation & OS Filesystem Limits:**
   - *Friction:* Initial slugification created filenames exceeding Darwin's 255-byte limit (`file name too long`), causing EGM drafting to crash.
   - *Fix Applied:* Enforced a 48-character slug boundary in `internal/egm/drafter.go`.
2. **Boolean CLI Flag Parsing in `separateArgs`:**
   - *Friction:* `separateArgs` treated `-no-spec` as a flag requiring a value argument, consuming the following positional prompt string and causing `Error: missing spec file or prompt argument`.
   - *Fix Applied:* Added boolean flag mapping in `cmd/factory/main.go`.
3. **Worktree Branch Re-attachment on Retried Tasks:**
   - *Friction:* When retrying a failed task, git threw `fatal: a branch named 'factory/<id>' already exists`.
   - *Fix Applied:* Enhanced `internal/worktree/worktree.go` to safely remove stale sandbox directories and re-attach to existing branches on retry.
4. **SDLC Directory Path Scoping:**
   - *Friction:* CLI defaulted to the host factory repository's `sdlc/` directory rather than the target repository's root, causing verification checks to evaluate factory tests instead of the target repository's `Makefile`.
   - *Fix Applied:* Updated `cmd/factory/main.go` to scope `sdlcDir` strictly to the target repository.

---

## 5. Scope of Improvements for Factory Engine

Based on this evaluation, the following enhancements are prioritized:

1. **Persistent Worktree Cache Sharing (npm / Go / Cargo / Python):**
   - *Issue:* Every new sandcastle worktree incurs a complete `npm install` penalty, adding ~45–60s per turn.
   - *Solution:* Implement a shared dependency cache bind-mount (e.g., symlinking or caching `node_modules` from `~/.factory/cache/<repo-hash>/node_modules`).
2. **Stack Auto-Detection for Zero-Config Projects:**
   - *Issue:* Repositories without a `Makefile` fail gate verification immediately.
   - *Solution:* Add fallback stack detector in `internal/verifier/`: if `package.json` exists, automatically run `npm run build` or `npm test`; if `Cargo.toml` exists, run `cargo test`.
3. **Live Web Preview Server in TUI & Daemon API:**
   - *Issue:* Frontend UI deliverables cannot be visually previewed from the CLI without manually opening the sandcastle worktree.
   - *Solution:* Expose `POST /api/tasks/{id}/preview` that spawns a background `vite preview` server on an ephemeral port and prints the local URL in the TUI Spec tab.
4. **Targeted EGM Review Rubrics for Web & Frontend Apps:**
   - *Issue:* Goldfish implementation readiness standards currently emphasize Go/backend signatures.
   - *Solution:* Introduce ecosystem-aware rubric variants (e.g. `web-app-standard.md` checking JSX reactivity, bundle size, and responsive CSS tokens).

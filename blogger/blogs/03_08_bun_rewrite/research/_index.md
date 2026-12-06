# Bun Zig→Rust Rewrite Research Index

Bun migrated 535,496 lines from Zig to Rust in 11 days using 64 AI agents. Cost: $165K. Results: 128 bugs fixed, 7-8× memory leak reduction, 20% smaller binaries. Controversy: code quality, reviewability, root cause attribution.

## Key Findings

**Areas of Agreement**: [VERIFIED by all sources]
- Timeline: 11 days, 64 agents, 6,778 commits, $165K
- Improvements: 128 bugs fixed, 7.5-11× memory reduction, 20% smaller binaries, 2-10% faster
- Deployment: Claude Code v2.1.181 (millions of users) validates production quality
- Unsafe code: ~4% (~13K blocks) concentrated at FFI boundaries

**Core Dispute**: [VERIFIED disagreement]
- **Pro-migration**: Language choice (Rust's borrow checker) prevents entire bug classes
- **Anti-migration**: Management failures (rushing, poor reviews) caused bugs, not Zig
- **Unresolved**: Does compiler discipline prevent management failures, or is discipline required regardless?

**Significant Risks**: [VERIFIED concerns]
- Reviewability: 780K lines generated 22× faster than human review capacity
- Long-term maintenance: AI-generated code maintainability at 2-5 year scale unknown
- Ongoing work: 2,475 PRs still open 6 weeks post-merge (36% of initial commits)
- Knowledge transfer: Single engineer coordinated rewrite (bus factor = 1)

**Time Horizon**:
- **0-3 months** (current): Technical success validated [VERIFIED]
- **2-5 years**: Sustainability, maintainability unknown [SPECULATION]

## Research Perspectives

**Pro-Migration**: [[pro-migration-research]]
Arguments supporting the Rust rewrite.

**Anti-Migration**: [[anti-migration-research]]
Arguments questioning the rewrite.

## Detailed Breakdowns

**Pro-Migration Files**:
- [[pro-language-benefits]] - Memory safety, type system, borrow checker
- [[pro-ecosystem]] - Crates, tooling, community
- [[pro-velocity-maintenance]] - Development speed, maintenance
- [[pro-benchmarks]] - Performance metrics, memory, binary size

**Anti-Migration Files**:
- [[anti-zig-strengths]] - Comptime, simplicity, C interop
- [[anti-migration-risks]] - Reviewability, unsafe code, regressions
- [[anti-rust-criticisms]] - Compile times, complexity, learning curve
- [[anti-architecture-maintenance]] - FFI concerns, contributor onboarding

## Claim Verification Matrix

| Claim | Pro-Migration View | Anti-Migration View | Evidence | Contested |
|-------|-------------------|---------------------|----------|-----------|
| 11 days, 64 agents, 6,778 commits | Validates AI efficiency | Generated faster than reviewable (22×) | [VERIFIED] | Interpretation |
| 535,496 Zig → ~780K Rust LOC | Scale demonstrates feasibility | 46% code growth increases maintenance | [VERIFIED] | Implication |
| $165K cost (5.9B tokens) | 76% savings vs traditional | Opportunity cost: could fix root cause | [VERIFIED] | ROI |
| 128 bugs fixed | Rust safety prevents bug classes | Tests validate, not exhaustive proof | [VERIFIED] | Completeness |
| 7.5-11× memory leak reduction | RAII eliminates manual tracking | Prisma validates, but limited workload | [VERIFIED] | Generality |
| 20% smaller binaries | Dead code elimination works | Modest gain for rewrite cost | [VERIFIED] | Significance |
| 2-10% performance improvement | Zero-cost abstractions match Zig | Not independently verified benchmarks | [VERIFIED claim] | Independence |
| ~4% unsafe (~13K blocks) | 96% safe better than 0% | Concentrates risk, false security | [VERIFIED] | **Risk level** |
| 19 regressions (all fixed) | Test suite caught issues pre-release | Indicates translation imperfect | [VERIFIED] | Severity |
| 57K tests, 0 skipped | Language-agnostic validation | Tests miss edge cases, design flaws | [VERIFIED] | Sufficiency |
| Claude Code production deploy | Millions of users validate reliability | Canary deployment, not public release | [VERIFIED] | Maturity |
| 2,475 PRs open (6 weeks later) | Continuous improvement normal | 36% more work post-"completion" | [VERIFIED] | **Completeness** |
| Root cause: language choice | Rust compiler enforces discipline | Management failures, not language | [SPECULATION] | **Core dispute** |

Source: [[../sources]]

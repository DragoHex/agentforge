# Changelog

Semantic versioning. The MINOR version is bumped whenever a rate configuration for
a new assessment year is verified, because that changes computed output.

## [0.2.0] — 2026-07-29

Compliance formalities. v0.1.0 computed the number correctly and could still
produce a procedurally defective return, because it modelled only the duties it
happened to meet while computing.

### Added
- `scripts/check_obligations.py` — evaluates 21 rules from
  `config/obligations-AY<ay>.json` in two idempotent passes: `--pass declare`
  raises the questions no document can answer, `--pass evaluate` tests the
  thresholds once total income exists.
- `config/obligations-AY2026-27.json` (verified) and an unverified
  `obligations-AY2027-28.json` stub, both following the rate-config convention.
  Covers Schedule AL, ITR-1 ineligibility, Schedule EI/FA/VDA/SPI, Form 67,
  Form 10E, Form 10-IEA, Form 26QB, Form 26QC, LRS TCS credit, advance tax and
  the seventh proviso to s.139(1) — each with its authority, consequence and
  deadline.
- **Five new pause points, A13–A17**, all but A17 asked on every run. Directorship,
  unlisted shares, property purchase, rent above the 194-IB line, LRS remittance,
  VDA, agricultural income, clubbing, salary arrears.
- **`unresolved` as a first-class state.** A duty turning on an unanswered
  question raises a blocking `OBL-UNRESOLVED` rather than being reported absent.
- `threshold_proximity` — signed distance from every boundary. Just over ₹1 crore,
  Schedule AL and the 15% surcharge switch on together.
- Schedule AL skeleton in `build_schedules.py`: row list, cost-basis rules, the
  s.49(1) previous-owner rule and the ROR/RNOR scope split. Deliberately never
  populated — every figure in it is a cost no ITR document carries.
- `verify_rates.py` now validates the obligations config: metrics against the
  registry in code, deadline keys against `statutory_dates`, option labels
  against real questions. It caught a mismatched label on its first run.

### Fixed
- **`build_schedules.py` tested `total_income > 5_000_000` as the Schedule AL
  trigger.** Wrong twice over: the AY 2026-27 threshold is **₹1 crore**, and
  ₹50 lakh is the *ITR-1 ceiling*, a different rule that had been conflated with
  it. Both now live in config as separate rules. `config/itr2-fieldmap` repeated
  the stale figure and is corrected too.
- ITR form selection no longer duplicates applicability logic; it reads
  `obligations.forces_form`, so the form and the disclosure list cannot disagree.
- `ask_user.py` no longer needs a hardcoded branch per question. Declarations map
  to rules through config, so a new formality is a JSON edit.
- Operator-precedence slip in the A3 branch of `ask_user.py:record()`.
- A8 retired from the docs. Documented since v0.1.0, never implemented — it needs
  *amounts*, which a 2–4-option dialog cannot carry.

### Verification at release
- 43/43 tests pass, up from 32.
- New `test_no_money_shaped_literals_in_scripts` parses every script and rejects
  inline integers ≥ 10,000 that are not named module constants — the same
  structural guard `money()` provides for provenance. It found the ₹50 lakh
  literal above, and one further look-alike in `compute_tax.py` that turned out
  to be a binary-search bracket and is now a named constant.
- Schedule AL boundary tested at −1 / 0 / +1 rupee: the rule is `>`, not `>=`.
- Computed figures unchanged from v0.1.0 on the same real document set.

## [0.1.0] — 2026-07-29

First release. Built for **AY 2026-27 (FY 2025-26)**.

### Added
- 13 standalone scripts, argv-in / JSON-out, runnable with no agent.
- `schema/taxpack.schema.json` — shared intermediate document where every monetary
  value carries `source` (file + locator) or `derived_from`. `validate_taxpack.py`
  enforces it between steps, so an un-cited figure cannot reach the output.
- Foreign-income layer, absent from every tool surveyed: Rule 115 conversion with
  per-income-head specified dates, Rule 128 FTC with treaty ceilings, Form 67
  deadline, Schedule FSI/TR/FA, and India's 24-month holding test for foreign
  listed shares.
- 12 interactive pause points (A1–A12) rendered for Claude Code
  (`AskUserQuestion`), pi-agent (`ask_user_question`), a `clarification_needed`
  pause for agents without a prompt tool, or stdin.
- Parsers for Form 16 + 12BA, AIS, Form 26AS, Form 1042-S, ITNS-280 challans and
  broker exports (pluggable per-broker profiles).
- Portal-shaped ITR-2 JSON emitter behind a schema-version-locked field map.
- `install.sh` with a pinned commit and checksum guard; `verify_rates.py` for the
  yearly update, which also diffs the config against the engine's own constants.
- 32 tests on synthetic fixtures, including the refusal paths.

### Reused rather than rebuilt
- [`itr-wala`](https://github.com/karanb192/itr-wala) (MIT) — domestic tax engine.
  Fetched at pinned commit `05c88d0`, checksum-verified, with rate constants
  overwritten at runtime from config so slab values never live in code.
- [`sbi-fx-ratekeeper`](https://github.com/sahilgupta/sbi-fx-ratekeeper) (MIT) —
  SBI TT buying rate archive, each row carrying its source-PDF URL.
- `pdfplumber` (MIT), with a macOS PDFKit fallback for zero-install operation.

### Known limits
- Resident individuals, ITR-1/2 only.
- Emitted ITR JSON must be validated in the official offline utility before filing;
  Schedule FA, Schedule AL and lot-level CG rows are manual.
- AY 2027-28 ships unverified and is refused until its rates are checked.

### Verification at release
- 32/32 tests pass on synthetic fixtures.
- The engine re-derives a real certified Form 16 liability to within ₹12
  (statutory rounding), validating the slab/surcharge/marginal-relief/cess chain.
- End-to-end on a real document set reproduces an independent manual computation:
  total income ₹1,01,80,710 · surcharge marginal relief ₹10,635 · FTC ₹8,685 ·
  carried-forward STCL ₹55,348 · gross liability within ₹2.

# tax-agent-toolkit

Agent-agnostic skillset for preparing an Indian income-tax return (ITR-1/2) for a
resident individual, including the parts most tools skip: **foreign dividends,
DTAA relief, Rule 128 foreign tax credit, Form 67, and Schedule FSI/TR/FA**.

**Version 0.2.0 · built and verified for AY 2026-27 (FY 2025-26).**
AY 2027-28 ships as an unverified stub that every script refuses until a human
checks the rates.

The design rule: **every rupee is computed by tested code; the LLM only judges.**
Monetary values are not bare numbers — each carries its own provenance, and a
validator between steps rejects any figure that cannot be traced to a document or
to a named computation.

---

## What it does that other tools don't

The domestic tax engine is reused from [`itr-wala`](https://github.com/karanb192/itr-wala)
(MIT), which already handles slab tax, s.87A and surcharge marginal relief,
234A/B/C and ITR form selection. This toolkit adds the layer that engine
explicitly excludes:

| Area | Handled here |
|---|---|
| Rule 115 FX conversion | Correct specified date **per income head**; carry-forward when SBI published no rate, with the date actually used recorded |
| Rule 128 FTC | Lower-of test per country, average-rate method, treaty ceiling applied so non-creditable excess is identified rather than claimed |
| Form 67 | Deadline computed correctly (end of the AY, not before the return) |
| Foreign capital gains | India's **24-month** holding test for foreign listed shares, not the 12-month test brokers report |
| Schedule FSI / TR / FA | Line items populated; FA reported incomplete without a 31-December valuation |
| Compliance formalities | Duties that switch on at a **threshold** (Schedule AL above ₹1 crore) or on a fact no document reveals (directorship, unlisted shares, Form 26QB, LRS TCS) — see below |
| Provenance | Every figure cites a file and field, enforced structurally |

## Compliance formalities, not just the number

Getting the arithmetic right and the return wrong is easy. A duty attaches
because a line was crossed, or because of something no Form 16, AIS or broker
statement can tell you. `check_obligations.py` evaluates both kinds from
`config/obligations-AY<ay>.json` — 21 rules, each with its authority,
consequence and deadline.

| Class | Examples |
|---|---|
| Derived from the documents | Schedule AL (total income **above ₹1 crore** for AY 2026-27 — raised from ₹50 lakh) · ITR-1 ineligibility · Schedule EI · Schedule FA · Form 67 · advance-tax instalments · TCS credit · the seventh proviso to s.139(1) |
| **Asked, never assumed** | Directorship · unlisted equity shares · Form 26QB on a property purchase ≥ ₹50 lakh · Form 26QC on rent above ₹50,000/month · LRS remittance above ₹10 lakh · crypto/VDA · agricultural income · clubbing · Form 10E for arrears |

Three design points worth knowing:

- **Unresolved is a third state.** A duty that turns on an unanswered question is
  reported as *unresolved* and raises a blocking finding. It is never reported as
  not-applicable, because assuming absent is exactly how a directorship makes a
  return defective under s.139(9).
- **Thresholds cluster.** `threshold_proximity` reports the signed distance from
  every boundary. Just over ₹1 crore, Schedule AL and the 15% surcharge band
  switch on together — and one deduction turns off both.
- **No expression language in config.** A threshold rule names a metric from a
  closed registry in `check_obligations.py`; `verify_rates.py` fails on any name
  that registry does not define. Thresholds are data, arithmetic stays code.

Schedule AL is detected and its row list emitted, but **never populated** — every
figure in it is a cost the taxpayer knows and no ITR document carries. Enter it
in the official utility.

## Install

```bash
./install.sh              # fetch the pinned engine + refresh SBI FX rates
./install.sh --check      # verify an existing install
./install.sh --schema     # instructions for the official ITR-2 schema
```

Requires Python 3.9+. Optional: `pip install pdfplumber jsonschema`. Without
pdfplumber, PDF reading falls back to macOS PDFKit — no poppler needed.

The tax engine is fetched at a **pinned commit and checksummed**. After the first
run everything works offline. A checksum mismatch is a hard failure, because rate
injection targets specific module constants.

## Run it standalone (no agent)

```bash
P=pack.json; D=~/tax-docs
python3 scripts/inventory.py        --dir "$D" --ay 2026-27 --taxpack $P
python3 scripts/parse_doc.py        --taxpack $P --auto --dir "$D"
python3 scripts/fx_lookup.py        --taxpack $P
python3 scripts/classify_cg.py      --taxpack $P          # before compute_tax
python3 scripts/reconcile.py        --taxpack $P
python3 scripts/check_obligations.py --taxpack $P --pass declare
python3 scripts/ask_user.py         --taxpack $P --host cli
python3 scripts/compute_tax.py      --taxpack $P --filing-date 2026-07-31
python3 scripts/compute_ftc.py      --taxpack $P
python3 scripts/check_obligations.py --taxpack $P --pass evaluate
python3 scripts/ask_user.py         --taxpack $P --host cli    # A2, A17
python3 scripts/build_schedules.py  --taxpack $P
python3 scripts/validate_taxpack.py --taxpack $P
python3 scripts/emit_itr_json.py    --taxpack $P --out itr2.json
```

Every script is argv-in, JSON-out. Exit codes: `0` ok · `1` error · `2` missing
data · `3` needs clarification.

**Ordering constraints:** `classify_cg` before `compute_tax` (the engine has no
concept of foreign shares); `compute_ftc` after `compute_tax`, and re-run it if
you re-run `compute_tax`; `check_obligations --pass declare` early enough that
its questions batch with the others, `--pass evaluate` after `compute_tax` (it
needs total income) and before `build_schedules` (which takes the ITR form from
its output).

## Where the agent will pause and ask you

Sixteen points. None of them is ever defaulted silently.

| ID | Trigger | Why you're consulted |
|----|---------|----------------------|
| A1 | Documents cover a different AY than requested | Usually a typo in the requested year |
| A2 | **Always, before finalising** | Regime election. Form 16 shows what the *employer* used for TDS; s.115BAC(6) lets you re-choose in the return |
| A3 | A document carries a different PAN | Someone else's AIS in the folder is an easy mistake |
| A4 | A required document is absent | Asked *before* halting, so you can supply it |
| A5 | Figures conflict across documents | Which source governs is a judgment call |
| A6 | Holding period ambiguous or borderline | A day can flip slab rate vs 12.5% |
| A7 | Residential status not derivable | Decides global taxability, the Schedule FA duty and Schedule AL's scope |
| A9 | Unlabelled broker cash movement | Return of capital or taxable dividend — the export doesn't say |
| A10 | Foreign tax with no year-end certificate | 1042-S is per calendar year; Jan–Mar has none yet |
| A11 | No published FX rate on the specified date | Confirm the carry-forward convention |
| A12 | Rate or obligations config verified over a season ago | Re-verify or proceed flagged |
| A13 | **Always** | Directorship, unlisted equity shares — neither appears in any document, and either forces ITR-2 |
| A14 | **Always** | Property purchase ≥ ₹50 lakh, rent above ₹50,000/month, LRS remittance above ₹10 lakh — duties you owe as a *payer* |
| A15 | **Always** | Crypto/VDA, agricultural income above ₹5,000, income to be clubbed |
| A16 | **Always** | Salary arrears — Form 10E must be filed *before* the return or s.89 relief is disallowed |
| A17 | Total income crosses the Schedule AL threshold | How to satisfy it: take the checklist, or proceed and be flagged incomplete |

**A8 is not in this list.** It was documented in v0.1.0 as "old-regime deduction
inputs" but never implemented, because rent, EPF, 80D and 24(b) are *amounts* and
a 2–4-option dialog cannot carry an amount. The orchestrator collects those in
conversation instead. The ID is retired rather than left as a promise the code
does not keep.

## Wiring into an agent

**Claude Code** — copy `skills/india-itr/` into `.claude/skills/`. The skill
triggers on ITR/Form 16/AIS/26AS/FTC/Schedule FA phrasing.
`ask_user.py --host claude` returns `AskUserQuestion` arguments.

**pi-agent** — register the manifests in `tool-manifests/` and install the prompt
extension once:

```bash
pi install npm:@juicesharp/rpiv-ask-user-question
```

`ask_user.py --host pi` returns `ask_user_question` arguments. Its schema matches
Claude Code's (≤4 questions, 2–4 options, descriptions, multi-select), so nothing
else differs.

**Any other agent** — map `tool-manifests/*.json` (name, description, JSON input
and output schema, command) to your tool-calling format; no code changes. If it
has no prompt tool, use `--host json`: the script returns
`{"status":"clarification_needed", …}`, exits 3, and the pack is the resume token.
Resume with `--answer A2="New regime"`.

Use `orchestrator-prompt.md` as the system prompt in all cases.

## Layout

```
install.sh                 pinned fetch + checksum + rate verification
scripts/                   14 standalone tools, argv in / JSON out
scripts/.cache/            engine fetched at install time (gitignored)
skills/india-itr/          Claude Code skill package
tool-manifests/            agent-neutral JSON tool definitions
schema/taxpack.schema.json shared intermediate document
config/                    rates, obligations, DTAA, Rule 115 dates, brokers, lockfile
data/sbi-ttbr/             SBI TT buying rate archive
sample-data/               synthetic fixtures (fake PAN AAAPA0000A)
tests/                     43 tests, no real financial data
```

## Tests

```bash
python3 tests/test_pipeline.py        # or: python3 -m pytest tests/ -v
```

Covers the full chain on synthetic fixtures plus the refusal paths: unverified
assessment year, unverified obligations config, tampered engine checksum,
provenance violations, host-adapter equivalence, and idempotency.

The strongest check is the **control test**: the engine re-derives a certified
Form 16's own liability from first principles. Agreement within statutory rounding
validates the slab, surcharge, marginal-relief and cess chain against a signed
document rather than against our own expectations.

Two guards make the project's own rules hold by construction rather than by
anyone remembering them:

- `money()` refuses to build a figure with no `source` or `derived_from`.
- **`test_no_money_shaped_literals_in_scripts`** parses every script and fails on
  any inline integer ≥ 10,000 that is not a named, commented module constant.
  Tax thresholds must live in config so a Finance Act needs no code edit. Written
  after v0.1.0 shipped `if total > 5_000_000` in `build_schedules.py` — the wrong
  number, for the wrong rule, in the one place a rate config could not reach.

## Yearly update checklist

Run **before each filing season**:

```bash
python3 scripts/verify_rates.py --ay <AY>
```

1. Create `config/rates-AY<next>.json` (copy the stub, not last year's values).
2. Verify against primary sources, item by item:
   - new-regime slab boundaries and rates (s.115BAC(1A))
   - standard deduction, both regimes
   - s.87A ceiling, maximum rebate, whether marginal relief still applies
   - surcharge bands and rates for both regimes; the 25% cap under 115BAC
   - the 15% surcharge cap on special-rate income
   - cess rate
   - special rates: 111A, 112A and its exempt limit, 112, 115BBH, 115BB
   - holding-period thresholds in s.2(42A)
   - 234A/B/C rates, instalment percentages, 234F fee slabs
   - **every statutory date** — due dates shift most years
   - Chapter VI-A items allowed under the new regime, especially the 80CCD(2) limit
3. Fill `verified_on`, `verified_by`, `sources[]`, then set `verified: true`.
4. Create `config/obligations-AY<next>.json` from its stub and re-verify **every
   threshold** — these move as readily as rates. The Schedule AL trigger went from
   ₹50 lakh to ₹1 crore and the LRS TCS threshold from ₹7 lakh to ₹10 lakh inside
   two Finance Acts. Also check whether a **new schedule** was added to ITR-2;
   Schedule VDA and the TDS section-code column both arrived that way.
5. Re-run `verify_rates.py` — it diffs the config against the pinned engine's own
   constants, and validates the obligations config: every metric against the
   registry, every deadline key against `statutory_dates`, every option label
   against a real question.
6. Review `config/dtaa.json` for treaty or MLI changes.
7. Refresh FX data: `python3 scripts/fx_lookup.py --refresh`.
8. Check whether the official ITR JSON schema version changed, and update
   `config/itr2-fieldmap-AY<AY>.json`.

Nothing falls back to last year's numbers. A year whose config is unverified is
refused outright.

## Limits, stated plainly

- **Resident individuals, ITR-1/2 shapes only.** Non-residents, audit cases, F&O
  and intraday trading, and presumptive taxation are out of scope.
- **The emitted ITR JSON is not filing-ready.** Import it into the official
  offline utility and validate there. Schedule FA, Schedule AL, unlisted-share
  and directorship tables and lot-level capital-gains rows need manual entry.
- **Some triggered obligations are detected, not computed.** Schedule VDA
  (s.115BBH), s.89 relief and agricultural rate-aggregation are flagged with
  their authority and consequence; the figures must be prepared separately.
- **Form 16 parsing is layout-sensitive.** Payroll vendors differ; fields are
  confidence-scored and a partial parse is reported, not silently accepted.
- **SBI publishes no official rate history.** The archive used is a third-party
  mirror that stores the source PDF per row; each conversion cites the PDF for the
  date actually used.
- This is software, not a chartered accountant. Output is a prepared computation
  for review, not tax advice.

## Third-party components

Fetched at install time, not redistributed. Both MIT:
[`itr-wala`](https://github.com/karanb192/itr-wala) (domestic tax engine) and
[`sbi-fx-ratekeeper`](https://github.com/sahilgupta/sbi-fx-ratekeeper) (SBI TT
buying rate archive). See `scripts/.cache/THIRD-PARTY-LICENSES.md` after install.

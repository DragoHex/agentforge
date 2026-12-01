---
name: india-itr
description: Prepare an Indian income-tax return (ITR-1/2) for a resident individual from Form 16, AIS, 26AS, challans and broker statements — including US/foreign dividends, DTAA relief, Rule 128 foreign tax credit, Form 67, Schedule FSI/TR/FA/CG, and the compliance formalities that switch on at a threshold (Schedule AL above ₹1 crore, directorship and unlisted-share disclosure, Form 26QB/26QC, LRS TCS, Form 10E). Use when the user asks to compute Indian income tax, file an ITR, check old vs new regime, claim FTC on foreign dividends, handle RSU/ESPP sales in a foreign brokerage, reconcile Form 16 against AIS, or ask what extra disclosures their income level requires. Triggers on "ITR", "Form 16", "AIS", "26AS", "income tax India", "new regime", "115BAC", "Form 67", "Schedule FA", "Schedule AL", "assets and liabilities", "foreign tax credit", "1042-S", "RSU tax India", "unlisted shares", "Form 26QB", "Form 10E".
---

# India ITR preparation

Every rupee is computed by tested code. You supply judgment, never arithmetic.

## Setup (once)

```bash
./install.sh
```

Fetches the pinned tax engine (checksum-verified), refreshes SBI TT buying rates,
and verifies the rate configuration. Works offline afterwards.

## The rule

**Never compute, estimate, convert or round a figure yourself.** If a number is
not in a tool's output, it does not exist — say so and stop. Tools return
`{"status":"missing", ...}` with exit code 2 rather than guessing, precisely so
you never have to.

Every figure carries provenance (`source` with file + locator, or `derived_from`).
Quote figures with their citation. A number without one is fabricated.

## Pipeline

```bash
P=pack.json; D=~/tax-docs
python3 scripts/inventory.py       --dir "$D" --ay 2026-27 --taxpack $P
python3 scripts/parse_doc.py       --taxpack $P --auto --dir "$D"
python3 scripts/fx_lookup.py       --taxpack $P
python3 scripts/classify_cg.py     --taxpack $P        # before compute_tax
python3 scripts/reconcile.py       --taxpack $P
python3 scripts/check_obligations.py --taxpack $P --pass declare
python3 scripts/ask_user.py        --taxpack $P --host claude    # A4/A5/A7/A13-A16
python3 scripts/compute_tax.py     --taxpack $P --filing-date 2026-07-31
python3 scripts/compute_ftc.py     --taxpack $P
python3 scripts/check_obligations.py --taxpack $P --pass evaluate
python3 scripts/ask_user.py        --taxpack $P --host claude    # A2, A17
python3 scripts/build_schedules.py --taxpack $P
python3 scripts/validate_taxpack.py --taxpack $P
python3 scripts/emit_itr_json.py   --taxpack $P --out itr2.json   # optional
```

Ordering that matters:

- `classify_cg` **before** `compute_tax` — the engine has no concept of foreign
  shares and would apply the wrong holding-period test.
- `compute_ftc` **after** `compute_tax`; re-run it whenever you re-run
  `compute_tax`, which rewrites the regime block.
- `check_obligations --pass declare` early, so its questions batch with the
  others; `--pass evaluate` after `compute_tax` (it needs total income) and
  before `build_schedules` (which takes the ITR form from its output).

## Pause points

When a tool reports a `pending_question`, ask it **at that step** via
`ask_user.py --host claude` (returns `AskUserQuestion` arguments), then record the
answer with `--answer A2="New regime"`. Never pick a default.

A1 wrong AY · **A2 regime election (always)** · A3 foreign PAN · A4 missing
document · A5 conflicting figures · A6 ambiguous holding period · A7 residential
status · A9 unlabelled broker cash · A10 foreign tax without a certificate ·
A11 no published FX rate · A12 stale config · **A13 directorship / unlisted
shares (always)** · **A14 property, rent, LRS (always)** · **A15 VDA, agri,
clubbing (always)** · **A16 salary arrears (always)** · A17 Schedule AL triggered

A8 is retired: it was documented in v0.1.0 for old-regime deduction inputs, but
those are amounts and a 2–4-option dialog cannot carry an amount. Collect rent,
EPF, 80D and 24(b) in conversation instead.

**A2 in particular:** Form 16 shows the regime the *employer* used for TDS. It does
not bind the return — s.115BAC(6) lets a salaried taxpayer re-choose each year in
the return itself. Ask; offer "show me both". The election is valid only in a
return filed by the s.139(1) due date.

**A13–A16 in particular:** these are *always* asked, on every run, because none of
them can be derived from any document. Multi-select — read back what the taxpayer
selected before treating the rest as absent. An unanswered declaration leaves the
obligation `unresolved` and raises a blocking `OBL-UNRESOLVED` finding: do not
report a final answer over the top of one.

## Reporting

1. Documents read, and any excluded with the reason
2. Gaps, ranked, with a bounded exposure where one can be stated
3. Computation table, every line citing file + field
4. Final figure
5. **Compliance formalities** — every triggered obligation with its deadline and
   what happens if it is missed, and separately anything still unresolved
6. Action items with deadlines

Keep unproven items in a separate block outside the total. A triggered obligation
is not a footnote: Schedule AL and a missed Form 26QB carry consequences that have
nothing to do with the amount of tax, and a correct number on a defective return
is still a defective return.

## Traps the tools handle — and users ask about

- Foreign listed shares take the **24-month** holding test, not 12. A broker's own
  short/long split follows US rules; do not carry it across.
- A capital loss cannot reduce salary or other sources (s.71(3)); it carries
  forward only if the return is filed by the s.139(1) due date (s.80 / s.139(3)).
- Form 67 is due by the **end of the assessment year**, not before the return
  (Rule 128(9) as amended by Notification 100/2022) — but FTC cannot be claimed
  without the acknowledgement, so file it first.
- Withholding above the treaty rate is **not creditable** in India.
- Rule 115 uses a different conversion date per income head; SBI publishes no rate
  on Sundays and most holidays, so the tool records which date it actually used.
- Schedule FA reports the **calendar** year and needs the peak value. Its exposure
  is a Black Money Act penalty, unrelated to the tax.
- Surcharge marginal relief can make the effective marginal rate exceed 100%.
  When `marginal_rate_analysis.in_marginal_relief_band` is true, say so.
- **Schedule AL is ₹1 crore for AY 2026-27, not ₹50 lakh** — that is the ITR-1
  ceiling, a different rule. Assets go in at **cost** as on 31 March, not market
  value; gifted or inherited assets take the previous owner's cost under s.49(1).
  Schedule FA does not discharge it: FA is the calendar year at peak value.
- A directorship or an unlisted shareholding forces ITR-2 and appears in no
  document. So does a property purchase (Form 26QB) or rent above ₹50,000 a month
  (Form 26QC) — those are duties as a *payer*, with a s.234E fee of ₹200 a day,
  and they survive independently of the return.
- **Form 10E before the return, always**, where s.89 relief is claimed. Relief
  without it is disallowed at processing and a demand follows.
- Read `obligations.threshold_proximity`. Sitting just above ₹1 crore means
  Schedule AL and the 15% surcharge band both switched on, and one deduction can
  turn off both.

## Scope

Resident individuals, ITR-1/2. Out of scope: non-residents, audit cases, F&O and
intraday, presumptive taxation. Say so and stop rather than approximate.

Software, not a chartered accountant. Output is a prepared computation for review.

## Yearly update

Slabs and dates change every Finance Act. Before each season:
`python3 scripts/verify_rates.py --ay <AY>`. A year whose config is unverified is
refused outright — the toolkit never silently reuses last year's rates.

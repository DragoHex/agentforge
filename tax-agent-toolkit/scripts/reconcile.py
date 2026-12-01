#!/usr/bin/env python3
"""Cross-document reconciliation and completeness checks.

    python3 reconcile.py --taxpack pack.json [--tolerance 1]

Compares the same figure as reported by different documents (Form 16 vs AIS vs
26AS vs broker vs 1042-S) and reports the differences. It does not decide which
one wins - that is a judgment call, so a material conflict becomes pause point A5
with both figures shown.

Completeness rules are applied here too: which documents a return of this shape
needs, and which are absent. Materiality ranking is left to the orchestrator.
"""

import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (add_finding, add_question, arg, emit, finding,  # noqa: E402
                     load_pack, load_rates, mval, require, save_pack, EXIT_OK)


def cmp_pair(name, a_label, a, b_label, b, tol):
    if a is None or b is None:
        return None
    d = round(a - b, 2)
    if abs(d) <= tol:
        return {"item": name, "a": a_label, "a_value": a, "b": b_label,
                "b_value": b, "delta": d, "agrees": True}
    return {"item": name, "a": a_label, "a_value": a, "b": b_label,
            "b_value": b, "delta": d, "agrees": False}


def main(argv):
    out = require(argv, "taxpack", "reconcile.py --taxpack pack.json")
    pack = load_pack(out)
    tol = float(arg(argv, "tolerance", 1) or 1)
    rates = load_rates(pack["assessment_year"])

    sal = pack.get("salary") or {}
    ais = pack.get("_ais") or {}
    as26 = pack.get("_26as") or {}
    tp = pack.get("taxes_paid") or {}
    checks = []

    # ---- salary: Form 16 vs AIS
    checks.append(cmp_pair("gross_salary", "Form 16 item 1(d)", mval(sal.get("gross_salary")),
                           "AIS TDS-192", mval(ais.get("salary_reported")), tol))
    ann = ais.get("annexure_ii") or {}
    checks.append(cmp_pair("gross_salary", "Form 16 item 1(d)", mval(sal.get("gross_salary")),
                           "AIS Part B7", mval(ann.get("gross_salary")), tol))
    checks.append(cmp_pair("perquisites_17_2", "Form 12BA", mval(sal.get("perquisites_17_2")),
                           "AIS Part B7", mval(ann.get("perquisites_17_2")), tol))

    # ---- TDS: Form 16 vs AIS vs 26AS
    checks.append(cmp_pair("tds", "Form 16 Part A", mval(tp.get("tds_salary")),
                           "AIS Part B1", mval(ais.get("tds_total")), tol))
    checks.append(cmp_pair("tds", "Form 16 Part A", mval(tp.get("tds_salary")),
                           "Form 26AS", mval(as26.get("tds_total")), tol))

    # ---- foreign dividends: broker ledger vs 1042-S (calendar-year subset)
    divs = (pack.get("foreign_income") or {}).get("dividends", [])
    for cert in pack.get("_1042s", []):
        year = str(cert.get("tax_year") or "")
        if not year:
            continue
        subset = [d for d in divs if d["date_paid"].startswith(year)]
        if not subset:
            continue
        led_gross = round(sum(mval(d.get("gross_fx"), 0) or 0 for d in subset), 2)
        led_tax = round(sum(mval(d.get("foreign_tax_fx"), 0) or 0 for d in subset), 2)
        # 1042-S reports whole dollars, so allow a dollar of rounding.
        c1 = cmp_pair("foreign_dividend_gross_CY%s" % year,
                      "broker ledger", led_gross, "1042-S box 2",
                      cert.get("gross_income"), 1.0)
        c2 = cmp_pair("foreign_tax_withheld_CY%s" % year,
                      "broker ledger", led_tax, "1042-S box 7a",
                      cert.get("federal_tax_withheld"), 1.0)
        for c in (c1, c2):
            if c:
                c["note"] = ("Form 1042-S reports whole dollars; sub-dollar "
                             "differences are rounding, not a conflict.")
        checks.extend([c1, c2])

    checks = [c for c in checks if c]
    conflicts = [c for c in checks if not c["agrees"]]

    if conflicts:
        lines = ["%s: %s = %s vs %s = %s (delta %s)"
                 % (c["item"], c["a"], format(c["a_value"], ","), c["b"],
                    format(c["b_value"], ","), format(c["delta"], ","))
                 for c in conflicts]
        add_finding(pack, finding(
            "A5", "material",
            "%d figure(s) disagree across documents" % len(conflicts),
            detail="; ".join(lines) + ". Which source governs is a judgment call - "
                   "AIS itself advises that TRACES Form 26AS prevails where the two "
                   "differ, but a Form 16 is a signed certificate.",
            pause_point="A5", affects=[c["item"] for c in conflicts]))
        first = conflicts[0]
        add_question(
            pack, "A5",
            "%s differs between documents: %s reports %s, %s reports %s. Which should "
            "be used?" % (first["item"], first["a"], format(first["a_value"], ","),
                          first["b"], format(first["b_value"], ",")),
            [{"label": first["a"], "description": "Use %s (%s)."
              % (format(first["a_value"], ","), first["a"])},
             {"label": first["b"], "description": "Use %s (%s)."
              % (format(first["b_value"], ","), first["b"])},
             {"label": "Check 26AS on TRACES", "description":
              "Pause and reconcile against the TRACES statement, which governs where "
              "AIS and 26AS disagree."}])

    # ---- completeness
    have = {d["detected_type"] for d in pack.get("documents", []) if not d.get("excluded")}
    missing_docs = []
    if "26as" not in have:
        missing_docs.append(("Form 26AS (TRACES)", "AIS states TRACES governs where the "
                             "two differ; without it the TDS claim is unverified"))
    if divs and "1042s" not in have:
        missing_docs.append(("Form 1042-S or equivalent withholding certificate",
                             "needed as Rule 128(8) evidence for the FTC claim"))
    fa_needed = bool(divs) or bool((pack.get("capital_gains") or {}).get("lots"))
    if fa_needed and "broker_positions" not in have:
        missing_docs.append(("Broker statement as at 31 December",
                             "Schedule FA needs the calendar-year closing AND peak value"))
    if missing_docs:
        add_finding(pack, finding(
            "GAP-DOCUMENTS", "material",
            "%d expected document(s) not present" % len(missing_docs),
            detail="; ".join("%s - %s" % (n, w) for n, w in missing_docs),
            pause_point="A4", affects=[n for n, _ in missing_docs]))
        add_question(
            pack, "A4",
            "These documents are missing: %s. How should the run proceed?"
            % "; ".join(n for n, _ in missing_docs),
            [{"label": "I can supply them", "description":
              "Pause here; add the files and re-run so the figures are fully evidenced."},
             {"label": "Proceed and disclose", "description":
              "Compute from what is evidenced and list the gaps as open items with "
              "bounded exposure, rather than estimating them."},
             {"label": "Not applicable to me", "description":
              "These do not exist for this taxpayer - record why and continue."}])

    # ---- Schedule FA obligation (resident holding foreign assets)
    status = (pack.get("taxpayer") or {}).get("residential_status")
    if fa_needed and status is None:
        add_question(
            pack, "A7",
            "Foreign assets or income are present, so residential status decides both "
            "global taxability and the Schedule FA obligation. What was the status for "
            "FY %s?" % pack["financial_year"],
            [{"label": "Resident (ROR)", "description":
              "Global income taxable; Schedule FA is mandatory. Non-disclosure carries "
              "a penalty under the Black Money Act."},
             {"label": "RNOR", "description":
              "Foreign income generally not taxable unless derived from a business "
              "controlled in India; Schedule FA obligation is narrower."},
             {"label": "Non-resident", "description":
              "Only Indian-sourced income is taxable. Note this toolkit is built for "
              "residents - a non-resident return is out of scope."}])
        add_finding(pack, finding(
            "A7", "blocking", "Residential status not established",
            detail="Foreign assets/income are present but residential status is unset. "
                   "It is never inferred - it determines whether foreign income is "
                   "taxable at all and whether Schedule FA must be filed.",
            pause_point="A7"))

    # ---- filing-date consequences
    dates = rates["statutory_dates"]
    add_finding(pack, finding(
        "DEADLINE-139-1", "info",
        "Filing by %s preserves the regime election and loss carry-forward"
        % dates["due_date_139_1_non_audit"],
        detail="s.115BAC(6): a non-business taxpayer can elect the old regime only in "
               "a return filed within s.139(1) - a belated return is locked into the "
               "new regime with no revised-return fix. s.80 read with s.139(3): "
               "capital and other losses carry forward only if the return is filed by "
               "the same date.",
        pause_point=None))

    save_pack(pack, out, "reconcile.py", wrote=["findings", "pending_questions"])
    emit({"status": "ok", "taxpack": out,
          "checks": checks,
          "agreements": len([c for c in checks if c["agrees"]]),
          "conflicts": len(conflicts),
          "missing_documents": [n for n, _ in missing_docs],
          "findings": [f["id"] for f in pack.get("findings", [])],
          "pending_questions": [q["id"] for q in pack.get("pending_questions", [])]}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

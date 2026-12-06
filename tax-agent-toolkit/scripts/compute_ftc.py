#!/usr/bin/env python3
"""Foreign Tax Credit under s.90 and Rule 128.

    python3 compute_ftc.py --taxpack pack.json [--regime new]

Credit = the LOWER of
    (a) foreign tax actually paid, converted per Rule 128, and
    (b) Indian tax on that same income, at the average rate of tax
        (total liability / total income), inclusive of surcharge and cess,
computed per country.

Two limits that are easy to miss and both cost real money:

* Tax withheld ABOVE the treaty ceiling is not creditable in India at all. It has
  to be reclaimed from the foreign revenue. Crediting it here would be wrong and
  would survive unnoticed into the return.
* Credit cannot exceed Indian tax on the income, so where the foreign rate is the
  higher one, the excess is simply lost.

Form 67 is required before the credit can be claimed. Rule 128(9), as amended by
CBDT Notification 100/2022, allows it up to the END of the assessment year rather
than before the return - a deadline widely mis-stated - but the credit cannot be
claimed in a return filed without the acknowledgement, so it goes first in
practice. Both facts are surfaced.
"""

import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (add_finding, add_question, arg, emit, finding,  # noqa: E402
                     load_config, load_pack, load_rates, money, mval, require,
                     save_pack, EXIT_OK)


def main(argv):
    out = require(argv, "taxpack", "compute_ftc.py --taxpack pack.json")
    pack = load_pack(out)
    ay = pack["assessment_year"]
    cfg = load_rates(ay)
    dtaa = load_config("dtaa.json")

    regime = arg(argv, "regime") or pack.get("taxpayer", {}).get("regime_elected") or "new"
    if regime is True:
        regime = "new"
    comp = (pack.get("computation") or {}).get("by_regime", {}).get(regime)
    if not comp:
        emit({"status": "missing", "field": "computation.by_regime.%s" % regime,
              "why": "run compute_tax.py before compute_ftc.py",
              "need": ["python3 scripts/compute_tax.py --taxpack %s" % out]}, 2)

    total_income = mval(comp["total_income"])
    gross_liability = mval(comp["gross_liability"])
    if not total_income:
        emit({"status": "missing", "field": "computation.total_income",
              "why": "total income is nil or absent", "need": []}, 2)

    avg_rate = gross_liability / total_income
    totals = (pack.get("foreign_income") or {}).get("totals_by_country") or {}
    if not totals:
        emit({"status": "ok", "taxpack": out, "credit": 0,
              "note": "no foreign income in the pack - no FTC to compute"}, EXIT_OK)

    ftc = pack.setdefault("ftc", {})
    by_country, grand, refs = {}, 0.0, []

    for country, t in totals.items():
        fgn_income = mval(t.get("gross_inr"), 0) or 0.0
        fgn_tax = mval(t.get("foreign_tax_inr"), 0) or 0.0
        indian_tax = fgn_income * avg_rate

        # Treaty ceiling: anything withheld above it is not creditable here.
        creditable_fgn, excess, treaty_note = fgn_tax, 0.0, None
        spec = dtaa["countries"].get(country)
        if spec:
            cap = spec["articles"]["dividend"]["max_rate_portfolio"]
            allowed = fgn_income * cap
            if fgn_tax > allowed + 0.5:
                excess = fgn_tax - allowed
                creditable_fgn = allowed
                treaty_note = (
                    "Withholding exceeded the Article %s ceiling of %.0f%%. Rs %.2f "
                    "is not creditable in India and must be reclaimed from the "
                    "foreign revenue."
                    % (spec["articles"]["dividend"]["article"], cap * 100, excess))

        credit = min(creditable_fgn, indian_tax)
        limited_by = ("treaty_cap" if excess > 0 and creditable_fgn <= indian_tax
                      else ("foreign_tax" if creditable_fgn <= indian_tax else "indian_tax"))

        entry = {
            "foreign_income_inr": money(fgn_income, "INR",
                                        derived_from=["foreign_income.totals_by_country.%s.gross_inr" % country]),
            "foreign_tax_paid_inr": money(fgn_tax, "INR",
                                          derived_from=["foreign_income.totals_by_country.%s.foreign_tax_inr" % country]),
            "indian_tax_on_income": money(
                indian_tax, "INR",
                derived_from=["computation.by_regime.%s.gross_liability" % regime,
                              "computation.by_regime.%s.total_income" % regime,
                              "foreign_income.totals_by_country.%s.gross_inr" % country],
                note="average rate %.4f%% x foreign income (Rule 128 lower-of test)"
                     % (avg_rate * 100)),
            "average_rate": round(avg_rate, 6),
            "credit_allowed": money(credit, "INR",
                                    derived_from=["ftc.by_country.%s.foreign_tax_paid_inr" % country,
                                                  "ftc.by_country.%s.indian_tax_on_income" % country],
                                    note="lower of foreign tax paid and Indian tax on that income"),
            "limited_by": limited_by,
        }
        if excess > 0:
            entry["excess_not_creditable"] = money(
                excess, "INR",
                derived_from=["ftc.by_country.%s.foreign_tax_paid_inr" % country],
                note=treaty_note)
            add_finding(pack, finding(
                "FTC-TREATY-EXCESS-%s" % country, "material",
                "Rs %s withheld in %s above the treaty ceiling is not creditable"
                % (format(int(round(excess)), ","), country),
                detail=treaty_note, pause_point=None))
        by_country[country] = entry
        grand += credit
        refs.append("ftc.by_country.%s.credit_allowed" % country)

    ftc["by_country"] = by_country
    ftc["total_credit"] = money(grand, "INR", derived_from=refs)

    deadline = cfg["statutory_dates"]["form_67_deadline"]
    ftc["form_67"] = {
        "required": grand > 0,
        "deadline": deadline,
        "acknowledgement_no": ftc.get("form_67", {}).get("acknowledgement_no"),
        "filed": bool(ftc.get("form_67", {}).get("filed")),
        "_note": cfg["statutory_dates"]["_form_67_note"],
    }

    # Net the credit into the elected regime's figures.
    net_liability = gross_liability - grand
    taxes_paid = 0.0
    tp = pack.get("taxes_paid") or {}
    taxes_paid += mval(tp.get("tds_salary"), 0) or 0
    taxes_paid += mval(tp.get("tds_other"), 0) or 0
    for key in ("advance_tax", "self_assessment_tax"):
        for r in tp.get(key, []):
            taxes_paid += mval(r.get("amount"), 0) or 0

    interest = sum(mval(comp.get(k), 0) or 0
                   for k in ("interest_234a", "interest_234b", "interest_234c", "fee_234f"))
    balance = net_liability - taxes_paid

    comp["ftc"] = money(grand, "INR", derived_from=["ftc.total_credit"])
    comp["net_liability"] = money(net_liability, "INR",
                                  derived_from=["computation.by_regime.%s.gross_liability" % regime,
                                                "ftc.total_credit"])
    comp["taxes_paid"] = money(taxes_paid, "INR", derived_from=["taxes_paid.*"])
    comp["balance"] = money(balance, "INR",
                            derived_from=["computation.by_regime.%s.net_liability" % regime,
                                          "computation.by_regime.%s.taxes_paid" % regime])
    comp["total_payable"] = money(
        balance + interest, "INR",
        derived_from=["computation.by_regime.%s.balance" % regime,
                      "computation.by_regime.%s.interest_234b" % regime,
                      "computation.by_regime.%s.interest_234c" % regime],
        note="balance tax plus interest and fees")

    if grand > 0:
        add_finding(pack, finding(
            "FORM67-REQUIRED", "material",
            "Form 67 must be filed to claim FTC of Rs %s" % format(int(round(grand)), ","),
            detail="Rule 128(9), as amended by CBDT Notification 100/2022, allows "
                   "Form 67 up to the end of the assessment year (%s) where the "
                   "return is filed within s.139(1)/139(4) - it is NOT due before "
                   "the return, contrary to common belief. But the credit cannot be "
                   "claimed in a return filed without the acknowledgement, so file "
                   "Form 67 first." % deadline,
            pause_point=None))

    # A10 - foreign tax with no year-end certificate covering it.
    uncertified = []
    fy_end_year = int(pack["financial_year"].split("-")[0]) + 1
    certified_years = {str(r.get("tax_year")) for r in pack.get("_1042s", []) if r.get("tax_year")}
    for d in (pack.get("foreign_income") or {}).get("dividends", []):
        if not d.get("foreign_tax_inr"):
            continue
        year = d["date_paid"][:4]
        if year == str(fy_end_year) and year not in certified_years:
            uncertified.append(d["date_paid"])
    if uncertified:
        add_finding(pack, finding(
            "A10", "material",
            "%d foreign-tax item(s) are not covered by any year-end certificate"
            % len(uncertified),
            detail="Withholding certificates such as Form 1042-S are issued per "
                   "CALENDAR year, so tax deducted in the Jan-Mar quarter of an "
                   "Indian FY has no certificate until the following year. Affected: "
                   "%s. Rule 128(8) also accepts a statement from the deductor, or a "
                   "signed statement by the assessee with proof of deduction - a "
                   "broker statement showing the withholding line supports the latter."
                   % ", ".join(uncertified),
            pause_point="A10"))
        add_question(
            pack, "A10",
            "Foreign tax withheld on %s has no year-end certificate yet (it would "
            "only be issued next calendar year). What evidence should support the "
            "FTC claim under Rule 128(8)?" % ", ".join(uncertified),
            [{"label": "Broker statement + self-declaration", "description":
              "Rule 128(8) permits a signed statement by the assessee with proof of "
              "deduction. The broker's withholding line is that proof. Retain it."},
             {"label": "Wait for the certificate", "description":
              "Defer the credit on those items until the certificate is issued, and "
              "claim it later - reduces the credit claimed now."},
             {"label": "Request a payer statement", "description":
              "Ask the withholding agent for an interim statement covering the period."}])

    save_pack(pack, out, "compute_ftc.py",
              wrote=["ftc.by_country", "ftc.total_credit", "ftc.form_67",
                     "computation.by_regime.%s.ftc" % regime,
                     "computation.by_regime.%s.net_liability" % regime,
                     "computation.by_regime.%s.balance" % regime,
                     "computation.by_regime.%s.total_payable" % regime])

    emit({"status": "ok", "taxpack": out, "regime": regime,
          "average_rate_pct": round(avg_rate * 100, 4),
          "by_country": {c: {"foreign_income_inr": mval(v["foreign_income_inr"]),
                             "foreign_tax_paid_inr": mval(v["foreign_tax_paid_inr"]),
                             "indian_tax_on_income": mval(v["indian_tax_on_income"]),
                             "credit_allowed": mval(v["credit_allowed"]),
                             "limited_by": v["limited_by"]}
                         for c, v in by_country.items()},
          "total_credit": round(grand, 2),
          "form_67": {"required": grand > 0, "deadline": deadline},
          "net_liability": round(net_liability, 2),
          "taxes_paid": round(taxes_paid, 2),
          "balance": round(balance, 2),
          "interest_and_fees": round(interest, 2),
          "total_payable": round(balance + interest, 2),
          "findings": [f["id"] for f in pack.get("findings", [])]}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

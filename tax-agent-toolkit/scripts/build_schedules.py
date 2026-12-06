#!/usr/bin/env python3
"""Populate ITR schedule line items and select the ITR form.

    python3 build_schedules.py --taxpack pack.json

Builds Schedule OS, CG, CFL, FSI, TR and FA from the computed TaxPack, and picks
the ITR form from the income profile.

Deliberate choices:

* **No numeric country code is emitted for FSI/TR.** The ITR utility supplies it
  from its own dropdown, and the code list is not stable across years. Emitting a
  guessed number would look authoritative and be wrong; the country name is
  emitted instead.
* **Schedule FA is reported as incomplete unless a 31-December valuation exists.**
  FA needs the calendar-year closing *and peak* value. A positions file from any
  other date cannot substitute, and quietly filling the closing value alone would
  hide a Black Money Act exposure that has nothing to do with the tax figure.
* **Schedule OS carries a quarterly dividend split**, which the s.234C proviso
  needs to relieve interest on dividend income that arose after an instalment date.
"""

import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (add_finding, emit, finding, load_config, load_pack,  # noqa: E402
                     load_rates, money, mval, parse_date, require, save_pack,
                     EXIT_OK)

QUARTER_OF = {4: "Q1", 5: "Q1", 6: "Q1", 7: "Q2", 8: "Q2", 9: "Q2",
              10: "Q3", 11: "Q3", 12: "Q3", 1: "Q4", 2: "Q4", 3: "Q4"}


def fmt_inr(n):
    """Indian digit grouping, so a summary reads the way the ITR prints it."""
    if not isinstance(n, (int, float)):
        return str(n)
    s, neg = str(abs(int(round(n)))), n < 0
    if len(s) > 3:
        head, tail = s[:-3], s[-3:]
        parts = []
        while len(head) > 2:
            parts.insert(0, head[-2:])
            head = head[:-2]
        if head:
            parts.insert(0, head)
        s = ",".join(parts + [tail])
    return ("-" if neg else "") + s


def al_scope(pack):
    """Schedule AL is worldwide for an ROR, India-only otherwise.

    The ITR-2 instruction reads: 'In the case of non-resident and resident but
    not ordinarily resident, the details of assets located in India are to be
    mentioned.' A resident and ordinarily resident therefore reports assets
    wherever located - including the foreign brokerage holding, which Schedule
    FA discloses on an entirely different basis and does not substitute for.
    """
    status = (pack.get("taxpayer") or {}).get("residential_status")
    if status == "ROR":
        return ("assets wherever located, in India and outside, because the "
                "taxpayer is resident and ordinarily resident")
    if status in ("RNOR", "NR"):
        return "assets located in India only (%s)" % status
    return ("scope depends on residential status, which is not yet established "
            "(pause point A7): an ROR reports worldwide assets, an RNOR or "
            "non-resident only assets located in India")


def pick_form(pack):
    """Select the ITR form from the obligations engine, never from a local test.

    v0.1.0 tested `total_income > 5_000_000` here and called it the Schedule AL
    trigger. Both halves were wrong: Rs 50 lakh is the ITR-1 ceiling, the AL
    threshold is Rs 1 crore, and neither belongs in Python where next year's
    Finance Act cannot reach it. Every applicability rule now lives in
    config/obligations-AY<ay>.json and is evaluated by check_obligations.py, so
    form selection and the disclosure list cannot drift apart.
    """
    obl = pack.get("obligations")
    if not obl:
        return None, ("check_obligations.py --pass evaluate has not run; the ITR "
                      "form is decided there, from the applicability rules in "
                      "config/obligations-AY%s.json" % pack["assessment_year"])
    forced = obl.get("forces_form") or []
    reasons = ["%s - %s" % (t["title"], t["why"])
               for t in obl.get("triggered", []) if t.get("forces_form")]
    form = "ITR-2" if "ITR-2" in forced else "ITR-1"
    return form, ("; ".join(reasons) if reasons
                  else "no applicability rule bars ITR-1 on these figures")


def main(argv):
    out = require(argv, "taxpack", "build_schedules.py --taxpack pack.json")
    pack = load_pack(out)
    cfg = load_rates(pack["assessment_year"])
    dtaa = load_config("dtaa.json")
    sch = pack.setdefault("schedules", {})

    regime = (pack.get("taxpayer") or {}).get("regime_elected") or "new"
    comp = ((pack.get("computation") or {}).get("by_regime") or {}).get(regime, {})

    # ---------------- Schedule OS
    osrc = pack.get("other_sources") or {}
    interest = sum(mval(r["amount"], 0) or 0 for r in osrc.get("bank_interest", []))
    div_in = sum(mval(r["amount"], 0) or 0 for r in osrc.get("dividend_india", []))
    div_fg = sum(mval(c.get("gross_inr"), 0) or 0
                 for c in ((pack.get("foreign_income") or {}).get("totals_by_country") or {}).values())

    quarters = {"Q1": 0.0, "Q2": 0.0, "Q3": 0.0, "Q4": 0.0}
    for d in (pack.get("foreign_income") or {}).get("dividends", []):
        dt = parse_date(d["date_paid"], ("%Y-%m-%d",))
        if dt and d.get("gross_inr"):
            quarters[QUARTER_OF[dt.month]] += d["gross_inr"]["value"]
    for r in osrc.get("dividend_india", []):
        q = r.get("quarter")
        if q in quarters:
            quarters[q] += mval(r["amount"], 0) or 0

    sch["OS"] = {
        "savings_bank_interest": round(interest, 2),
        "dividend_indian": round(div_in, 2),
        "dividend_foreign": round(div_fg, 2),
        "total": round(interest + div_in + div_fg, 2),
        "dividend_quarterly_breakup": {k: round(v, 2) for k, v in quarters.items()},
        "_quarterly_note":
            "Enter the quarterly split in the ITR. The proviso to s.234C waives "
            "interest on shortfall attributable to dividend income arising after an "
            "instalment date; without this breakup the utility charges the full "
            "234C.",
    }

    # ---------------- Schedule CG and CFL
    cg = pack.get("capital_gains") or {}
    rows = []
    for l in cg.get("lots", []):
        rows.append({
            "description": l.get("description") or l.get("symbol"),
            "asset_class": l.get("asset_class"),
            "quantity": l.get("quantity"),
            "date_acquired": l.get("date_acquired"),
            "date_sold": l.get("date_sold"),
            "term": l.get("term"),
            "term_basis": l.get("term_basis"),
            "proceeds_fx": mval(l.get("proceeds_fx")),
            "cost_fx": mval(l.get("cost_fx")),
            "gain_inr": mval(l.get("gain_inr")),
            "fx_rate_used": (l.get("fx") or {}).get("rate"),
            "fx_effective_date": (l.get("fx") or {}).get("effective_date"),
            "unresolved": bool(l.get("_basis_pending") or l.get("ambiguous")),
        })
    sch["CG"] = {
        "lots": rows,
        "stcg_slab_rate": mval(cg.get("stcg_slab_rate")),
        "stcg_111a": mval(cg.get("stcg_111a")),
        "ltcg_112a": mval(cg.get("ltcg_112a")),
        "ltcg_112": mval(cg.get("ltcg_112")),
        "net_position": mval(cg.get("net_position")),
        "_foreign_shares_note":
            "Foreign listed shares take the 24-month test under s.2(42A), not the "
            "12-month test for Indian listed securities. A broker's own short/long "
            "split follows US rules and must not be carried across.",
    }
    cf = cg.get("carry_forward") or {}
    if cf:
        sch["CFL"] = {
            "stcl_carried_forward": mval(cf.get("stcl")),
            "ltcl_carried_forward": mval(cf.get("ltcl")),
            "carry_forward_to_ay": "%d-%02d" % (int(pack["assessment_year"].split("-")[0]) + 1,
                                                (int(pack["assessment_year"].split("-")[0]) + 2) % 100),
            "eligible": cf.get("eligible"),
            "eligibility_note": cf.get("eligibility_note"),
        }

    # ---------------- Schedule FSI and TR
    fsi, tr = [], []
    ftc = pack.get("ftc") or {}
    for country, e in (ftc.get("by_country") or {}).items():
        spec = dtaa["countries"].get(country, {})
        fsi.append({
            "country": spec.get("itr_country_name", country),
            "_country_code": "select from the ITR dropdown; the utility fills the "
                             "numeric code, which is not stable across years",
            "taxpayer_identification_number":
                next((r.get("recipient_ftin") for r in pack.get("_1042s", [])
                      if r.get("recipient_ftin")), pack.get("taxpayer", {}).get("pan")),
            "head_of_income": "Income from Other Sources",
            "income_from_outside_india": mval(e["foreign_income_inr"]),
            "tax_paid_outside_india": mval(e["foreign_tax_paid_inr"]),
            "tax_payable_under_normal_provisions": mval(e["indian_tax_on_income"]),
            "tax_relief_available": mval(e["credit_allowed"]),
            "relevant_article_of_dtaa": "Article %s read with Article %s"
                % (spec.get("articles", {}).get("dividend", {}).get("article", "10"),
                   spec.get("articles", {}).get("relief_from_double_taxation", {})
                       .get("article", "25")),
        })
        tr.append({
            "country": spec.get("itr_country_name", country),
            "taxpayer_identification_number": fsi[-1]["taxpayer_identification_number"],
            "total_taxes_paid_outside_india": mval(e["foreign_tax_paid_inr"]),
            "total_tax_relief_available": mval(e["credit_allowed"]),
            "section_under_which_relief_claimed": spec.get("relief_section", "90"),
            "form_67_acknowledgement_no": (ftc.get("form_67") or {}).get("acknowledgement_no"),
        })
    # A foreign capital loss is still foreign-source income to be disclosed.
    if any(l.get("asset_class") == "foreign_listed_shares" for l in cg.get("lots", [])):
        fsi.append({
            "country": "UNITED STATES OF AMERICA",
            "head_of_income": "Capital Gains",
            "income_from_outside_india": mval(cg.get("net_position")),
            "tax_paid_outside_india": 0,
            "tax_relief_available": 0,
            "_note": "Reported for disclosure. Article 13 leaves these gains to "
                     "domestic law and the US does not tax a non-resident alien's "
                     "securities gains, so no foreign tax arises and no relief is claimed.",
        })
    if fsi:
        sch["FSI"] = fsi
    if tr:
        sch["TR"] = tr

    # ---------------- Schedule FA
    fa_needed = bool((pack.get("foreign_income") or {}).get("dividends")) or \
        any(l.get("asset_class") == "foreign_listed_shares" for l in cg.get("lots", []))
    if fa_needed:
        cy = int(pack["financial_year"].split("-")[0])
        positions = [d for d in pack.get("documents", [])
                     if d.get("detected_type") == "broker_positions"]
        sch["FA"] = {
            "calendar_year": cy,
            "required": True,
            "complete": False,
            "needs": ["closing value as at 31-Dec-%d" % cy,
                      "PEAK value during calendar year %d" % cy,
                      "per-grant RSU/ESPP detail (initial value, acquisition date)"],
            "available_positions_files": [d["file"] for d in positions],
            "_note":
                "Schedule FA reports the CALENDAR year, not the financial year. A "
                "positions file dated any other day cannot supply the closing or peak "
                "value. This is a disclosure obligation independent of the tax figure - "
                "omission carries a penalty under the Black Money Act.",
        }
        add_finding(pack, finding(
            "SCHEDULE-FA-INCOMPLETE", "material",
            "Schedule FA cannot be completed - no 31-Dec-%d valuation" % cy,
            detail="Foreign assets are present, so Schedule FA is mandatory for a "
                   "resident. It needs the closing AND peak value for calendar year "
                   "%d. Obtain a December statement. The exposure here is a penalty "
                   "under the Black Money Act and is unrelated to the amount of tax "
                   "payable." % cy,
            pause_point="A4"))

    # ---------------- Schedule AL
    al_rule = next((t for t in ((pack.get("obligations") or {}).get("triggered") or [])
                    if t["id"] == "OBL-SCH-AL"), None)
    if al_rule:
        ev = al_rule.get("evidence") or {}
        status = (pack.get("_answers") or {}).get("A17") or ""
        fy_end = cfg["statutory_dates"]["fy_end"]
        sch["AL"] = {
            "required": True,
            "complete": False,
            "as_on": fy_end,
            "basis": "cost",
            "threshold": ev.get("threshold"),
            "total_income": ev.get("value"),
            "scope": al_scope(pack),
            "rows": list(al_rule.get("checklist") or []),
            "definitions": al_rule.get("definitions") or {},
            "rules": al_rule.get("notes") or [],
            "user_decision": status or None,
            "_note":
                "Not modelled and deliberately not populated. Every figure here is "
                "a COST the taxpayer knows and no source document in an ITR folder "
                "carries - a Form 16 cannot state what your jewellery cost. The "
                "toolkit reports the rows and the valuation rules; enter the "
                "amounts in the official offline utility. Schedule FA does not "
                "discharge this: FA runs on the calendar year at peak value, AL on "
                "31 March at cost.",
        }
        add_finding(pack, finding(
            "SCHEDULE-AL-REQUIRED", "material",
            "Schedule AL is mandatory - total income Rs %s exceeds Rs %s"
            % (fmt_inr(ev.get("value")), fmt_inr(ev.get("threshold"))),
            detail="Assets and liabilities as on %s, reported at COST rather than "
                   "market value, with gifted or inherited assets taking the "
                   "previous owner's cost under s.49(1). Omitting a mandatory "
                   "schedule makes the return defective under s.139(9); the notice "
                   "allows 15 days to cure, and an uncured defect means the return "
                   "is treated as never filed - which would also destroy the "
                   "s.139(3) loss carry-forward." % fy_end,
            pause_point=None if status else "A17",
            affects=["schedules.AL"]))

    # ---------------- ITR form
    form, reason = pick_form(pack)
    pack.setdefault("itr", {}).update({"form": form, "form_reason": reason})

    save_pack(pack, out, "build_schedules.py",
              wrote=["schedules.OS", "schedules.CG", "schedules.CFL",
                     "schedules.FSI", "schedules.TR", "schedules.FA",
                     "schedules.AL", "itr.form"])

    emit({"status": "ok", "taxpack": out, "itr_form": form, "form_reason": reason,
          "schedules_built": sorted(sch),
          "AL_required": bool(sch.get("AL")),
          "AL_complete": sch.get("AL", {}).get("complete"),
          "OS_total": sch["OS"]["total"],
          "CG_net": sch["CG"]["net_position"],
          "CG_unresolved_lots": sum(1 for r in rows if r["unresolved"]),
          "CFL": sch.get("CFL", {}).get("stcl_carried_forward"),
          "FSI_rows": len(fsi), "TR_rows": len(tr),
          "FA_complete": sch.get("FA", {}).get("complete"),
          "findings": [f["id"] for f in pack.get("findings", [])]}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

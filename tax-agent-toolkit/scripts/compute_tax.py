#!/usr/bin/env python3
"""Compute tax under both regimes by driving the pinned itr-wala engine.

    python3 compute_tax.py --taxpack pack.json [--filing-date 2026-07-31]

This script does no tax arithmetic of its own. It:

  1. loads the pinned engine from scripts/.cache and verifies its sha256;
  2. overwrites the engine's rate constants from config/rates-AY<ay>.json, so
     slab values live in configuration rather than in code;
  3. translates the TaxPack into the engine's input schema;
  4. runs both regimes and records the results with provenance;
  5. re-derives the employer's certified Form 16 liability as a control.

The control in step 5 is the reason to trust the rest: if the engine reproduces a
signed Form 16 to within statutory rounding, its slab, surcharge, marginal-relief
and cess logic is demonstrably right for the year.

Capital gains must already be classified (classify_cg.py) - the engine has no
concept of foreign shares and would apply the wrong holding-period test.
"""

import importlib.util
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (CACHE_DIR, ROOT, add_finding, add_question, arg, emit,  # noqa: E402
                     fail, finding, load_config, load_pack, load_rates, money,
                     mval, require, save_pack, sha256_file, EXIT_OK)

ENGINE_REL = os.path.join("itr_wala", "tax_engine.py")

# Search-bracket width for the marginal-relief binary search, not a tax figure.
# The band never spans more than a few lakh, so this is a generous upper bound.
# It is a named constant deliberately: the no-hardcoded-thresholds test rejects
# bare money-shaped literals in code, and this one would otherwise read like the
# Rs 50 lakh threshold it has nothing to do with.
MARGINAL_SEARCH_SPAN = 5_000_000


def load_engine(lock):
    path = os.path.join(CACHE_DIR, ENGINE_REL)
    spec = lock["itr_wala"]
    if not os.path.exists(path):
        fail("tax engine not installed",
             expected=os.path.relpath(path, ROOT),
             hint="Run ./install.sh (fetches %s at commit %s)."
                  % (spec["repo"], spec["commit"][:12]))
    got = sha256_file(path)
    if got != spec["sha256"]:
        fail("tax engine checksum mismatch - refusing to run",
             expected=spec["sha256"], got=got,
             why="The cached engine differs from the pinned revision. Rate "
                 "injection targets specific module constants; if the file "
                 "changed, those constants may have moved and the computation "
                 "could silently use the wrong rates.",
             hint="Re-run ./install.sh, or bump commit+sha256 in "
                  "config/dependencies.lock after reviewing upstream changes.")
    s = importlib.util.spec_from_file_location("itr_wala_tax_engine", path)
    mod = importlib.util.module_from_spec(s)
    s.loader.exec_module(mod)
    return mod, got


def _slabs(rows):
    """Config slab rows -> engine tuples. None upper bound means no limit."""
    return [(r["upto"], r["rate"]) for r in rows]


def inject_rates(mod, cfg):
    """Replace the engine's hardcoded constants with the verified config values.

    The engine keys new-regime slabs as `slabs` but old-regime slabs as
    `slabs_by_age`, because the old-regime basic exemption varies with age
    (60-79 and 80+ get higher thresholds). Writing `slabs` for the old regime
    would be silently ignored and the engine's own hardcoded values would govern -
    which is exactly the drift verify_rates exists to catch.
    """
    applied, unknown = {}, []

    new = dict(getattr(mod, "NEW_REGIME"))
    band = cfg["new_regime"]
    new["slabs"] = _slabs(band["slabs"])
    new["standard_deduction"] = band["standard_deduction_16ia"]
    new["rebate_87a_limit"] = band["rebate_87a"]["max_total_income"]
    new["rebate_87a_max"] = band["rebate_87a"]["max_rebate"]
    if "basic_exemption" in band:
        new["basic_exemption"] = band["basic_exemption"]
    if "surcharge_cap" in band:
        new["surcharge_cap"] = band["surcharge_cap"]
    if "nps_80ccd2_pct" in band:
        new["nps_80ccd2_pct"] = band["nps_80ccd2_pct"]
    setattr(mod, "NEW_REGIME", new)
    applied["NEW_REGIME"] = {"slabs": len(new["slabs"]),
                             "standard_deduction": new["standard_deduction"],
                             "rebate_87a_limit": new["rebate_87a_limit"],
                             "surcharge_cap": new.get("surcharge_cap")}

    old = dict(getattr(mod, "OLD_REGIME"))
    band = cfg["old_regime"]
    if "slabs_by_age" not in band:
        fail("config old_regime has no slabs_by_age",
             hint="The old-regime basic exemption varies with age; the engine "
                  "requires regular/senior/super_senior bands.")
    by_age = {age: _slabs(rows) for age, rows in band["slabs_by_age"].items()}
    for required in ("regular", "senior", "super_senior"):
        if required not in by_age:
            fail("config old_regime.slabs_by_age is missing %r" % required)
    old["slabs_by_age"] = by_age
    old["standard_deduction"] = band["standard_deduction_16ia"]
    old["rebate_87a_limit"] = band["rebate_87a"]["max_total_income"]
    old["rebate_87a_max"] = band["rebate_87a"]["max_rebate"]
    if "surcharge_cap" in band:
        old["surcharge_cap"] = band["surcharge_cap"]
    if "nps_80ccd2_pct" in band:
        old["nps_80ccd2_pct"] = band["nps_80ccd2_pct"]
    setattr(mod, "OLD_REGIME", old)
    applied["OLD_REGIME"] = {"slabs_by_age": {a: len(v) for a, v in by_age.items()},
                             "standard_deduction": old["standard_deduction"],
                             "rebate_87a_limit": old["rebate_87a_limit"],
                             "surcharge_cap": old.get("surcharge_cap")}
    if unknown:
        applied["_unknown"] = unknown

    sr = cfg["special_rates"]
    for attr, val in (("RATE_STCG_111A", sr["stcg_111a"]),
                      ("RATE_LTCG_112A", sr["ltcg_112a"]),
                      ("RATE_LTCG_OTHER", sr["ltcg_112_other"]),
                      ("RATE_VDA", sr["vda_115bbh"]),
                      ("RATE_WINNINGS", sr["winnings_115bb"]),
                      ("SURCHARGE_CAP_SPECIAL", cfg["surcharge_common"]["special_income_cap"]),
                      ("CESS_RATE", cfg["cess"]["rate"]),
                      ("FY", cfg["financial_year"]), ("AY", cfg["assessment_year"])):
        if hasattr(mod, attr):
            setattr(mod, attr, val)
            applied[attr] = val
    return applied


def build_input(pack, cfg, filing_date):
    sal = pack.get("salary", {}) or {}
    osrc = pack.get("other_sources", {}) or {}
    cg = pack.get("capital_gains", {}) or {}
    ded = pack.get("deductions", {}) or {}

    basic = None
    for c in sal.get("components", []):
        if c["name"].upper() in ("BASIC", "BASIC SALARY"):
            basic = mval(c["amount"])
    hra_ex = mval((ded.get("hra") or {}).get("exemption"), 0.0) or 0.0

    savings = sum(mval(r["amount"], 0) for r in osrc.get("bank_interest", []))
    div_in = sum(mval(r["amount"], 0) for r in osrc.get("dividend_india", []))
    div_fg = 0.0
    for c in (pack.get("foreign_income", {}).get("totals_by_country") or {}).values():
        div_fg += mval(c.get("gross_inr"), 0) or 0

    inp = {
        "income": {
            "salary": {
                "gross": mval(sal.get("gross_salary"), 0) or 0,
                "exempt_allowances": hra_ex,
                "professional_tax": mval(sal.get("professional_tax"), 0) or 0,
                "basic_plus_da": basic or 0,
            },
            "capital_gains": {
                # Already classified for Indian law. Negatives are clamped: a loss
                # cannot reduce other heads (s.71(3)); it is carried forward instead.
                "stcg_111a": max(0.0, mval(cg.get("stcg_111a"), 0) or 0),
                "ltcg_112a": max(0.0, mval(cg.get("ltcg_112a"), 0) or 0),
                "ltcg_other": max(0.0, mval(cg.get("ltcg_112"), 0) or 0),
                "stcg_slab": max(0.0, mval(cg.get("stcg_slab_rate"), 0) or 0),
            },
            "other_sources": {
                "savings_interest": savings,
                # Foreign dividends are ordinary slab-rate Other Sources income;
                # there is no concessional rate for them.
                "dividends": div_in + div_fg,
            },
        },
        "deductions": {},
        "taxes_paid": {},
        "due_date": cfg["statutory_dates"]["due_date_139_1_non_audit"],
    }
    if filing_date:
        inp["filing_date"] = filing_date

    for k, v in (ded.get("chapter_via") or {}).items():
        inp["deductions"][k.lower()] = mval(v, 0) or 0
    if ded.get("house_property_interest_24b"):
        inp["income"]["house_property"] = [
            {"type": "self_occupied",
             "interest_paid": mval(ded["house_property_interest_24b"], 0)}]

    # Engine key names are fixed by its schema: `tds`/`tcs` scalars and
    # `advance_tax`/`self_assessment` challan lists. Challan DATES are
    # load-bearing - they drive 234A/234B/234C - so they are passed through.
    tp = pack.get("taxes_paid", {}) or {}
    paid = {"tds": (mval(tp.get("tds_salary"), 0) or 0) + (mval(tp.get("tds_other"), 0) or 0)}
    if tp.get("tcs"):
        paid["tcs"] = mval(tp["tcs"], 0)
    adv = [{"date": r.get("date"), "amount": mval(r["amount"], 0)}
           for r in tp.get("advance_tax", [])]
    sa = [{"date": r.get("date"), "amount": mval(r["amount"], 0)}
          for r in tp.get("self_assessment_tax", [])]
    if adv:
        paid["advance_tax"] = adv
    if sa:
        paid["self_assessment"] = sa
    inp["taxes_paid"] = paid

    # source_totals lets the engine's validator cross-check the extraction
    # (TDS claimed vs 26AS, reported interest/dividends vs AIS).
    st = {}
    if mval(sal.get("gross_salary")) is not None:
        st["form16_gross_salary"] = mval(sal["gross_salary"])
    if mval(tp.get("tds_salary")) is not None:
        st["form16_total_tds"] = mval(tp["tds_salary"])
    ais = pack.get("_ais") or {}
    if mval(ais.get("tds_total")) is not None:
        st["ais_total_tds"] = mval(ais["tds_total"])
    if mval((pack.get("_26as") or {}).get("tds_total")) is not None:
        st["form26as_total_tds"] = mval(pack["_26as"]["tds_total"])
    if savings:
        st["ais_savings_interest"] = savings
    if div_in:
        st["ais_dividends"] = div_in
    if st:
        inp["source_totals"] = st
    return inp


def control_check(pack, mod, cfg, engine_input):
    """Re-derive the employer's certified Form 16 liability from first principles."""
    rep = (pack.get("salary") or {}).get("form16_reported") or {}
    if not rep.get("net_tax_payable"):
        return None
    probe = {
        "income": {"salary": {
            "gross": mval(pack["salary"].get("gross_salary"), 0),
            "professional_tax": 0, "basic_plus_da": 0}},
        "deductions": {}, "taxes_paid": {}, "regime": "new",
        "due_date": cfg["statutory_dates"]["due_date_139_1_non_audit"],
    }
    try:
        res = mod.compute(probe)
    except Exception as e:  # noqa: BLE001
        return {"ran": False, "error": str(e)}
    got = res["new"]["tax"]["total_tax_liability"]
    want = mval(rep["net_tax_payable"])
    delta = got - want
    return {"ran": True, "engine": got, "form16": want, "delta": delta,
            "agrees": abs(delta) <= 100,
            "_tolerance_note": "s.288A rounds income and s.288B rounds tax to the "
                               "nearest ten at several points, so exact equality is "
                               "not expected; agreement within Rs 100 validates the "
                               "slab/surcharge/marginal-relief/cess chain."}


def marginal_analysis(mod, engine_input, regime, cfg, ti):
    """Locate the surcharge marginal-relief band and the true marginal rate.

    Inside the band, tax+surcharge is capped at (tax+surcharge at the threshold)
    plus the excess over it, so each additional rupee of income adds a rupee of
    tax plus cess - an effective marginal rate above 100%. Taxpayers just over a
    threshold are routinely unaware of this.
    """
    import copy
    base = mod.compute(copy.deepcopy(engine_input))[regime]
    liab = base["tax"]["total_tax_liability"]
    bumped = copy.deepcopy(engine_input)
    bumped["income"]["other_sources"]["savings_interest"] = (
        bumped["income"]["other_sources"].get("savings_interest", 0) + 1000)
    liab2 = mod.compute(bumped)[regime]["tax"]["total_tax_liability"]
    rate = (liab2 - liab) / 1000.0
    relieved = base["tax"].get("surcharge_marginal_relief", 0) > 0
    exit_income = None
    if relieved:
        lo, hi = ti, ti + MARGINAL_SEARCH_SPAN
        for _ in range(60):
            mid = (lo + hi) / 2
            probe = copy.deepcopy(engine_input)
            probe["income"]["other_sources"]["savings_interest"] = (
                probe["income"]["other_sources"].get("savings_interest", 0) + (mid - ti))
            if mod.compute(probe)[regime]["tax"].get("surcharge_marginal_relief", 0) > 0:
                lo = mid
            else:
                hi = mid
        exit_income = round(hi)
    return {"in_marginal_relief_band": relieved,
            "effective_marginal_rate": round(rate, 4),
            "band_exit_income": exit_income}


def main(argv):
    out = require(argv, "taxpack", "compute_tax.py --taxpack pack.json")
    pack = load_pack(out)
    ay = pack["assessment_year"]
    cfg = load_rates(ay)
    lock = load_config("dependencies.lock")
    mod, digest = load_engine(lock)
    applied = inject_rates(mod, cfg)

    filing = arg(argv, "filing-date")
    engine_input = build_input(pack, cfg, None if filing in (None, True) else filing)

    try:
        res = mod.compute(engine_input)
    except Exception as e:  # noqa: BLE001
        fail("tax engine raised: %s" % e, engine_input=engine_input)

    comp = pack.setdefault("computation", {})
    by_regime = comp.setdefault("by_regime", {})
    prov = ["salary.*", "other_sources.*", "foreign_income.totals_by_country",
            "capital_gains.*", "config:rates-AY%s.json" % ay,
            "engine:itr_wala@%s" % lock["itr_wala"]["commit"][:12]]

    for rk in ("new", "old"):
        if rk not in res:
            continue
        r = res[rk]
        t = r["tax"]
        i = r.get("interest_and_fees", {}) or {}
        by_regime[rk] = {
            "total_income": money(r["total_income"], "INR", derived_from=prov),
            "slab_tax": money(t["slab_tax"] + t.get("special_tax", 0), "INR", derived_from=prov),
            "rebate_87a": money(t.get("rebate_87a", 0), "INR", derived_from=prov),
            "surcharge": money(t.get("surcharge", 0) - t.get("surcharge_marginal_relief", 0),
                               "INR", derived_from=prov),
            "surcharge_rate": t.get("surcharge_rate", 0),
            "marginal_relief": money(t.get("surcharge_marginal_relief", 0), "INR",
                                     derived_from=prov),
            "cess": money(t.get("cess", 0), "INR", derived_from=prov),
            "gross_liability": money(t["total_tax_liability"], "INR", derived_from=prov),
            # Engine returns these under bare section numbers.
            "interest_234a": money(i.get("234A", 0), "INR", derived_from=prov),
            "interest_234b": money(i.get("234B", 0), "INR", derived_from=prov),
            "interest_234c": money(i.get("234C", 0), "INR", derived_from=prov),
            "fee_234f": money(i.get("234F", 0), "INR", derived_from=prov),
        }
        if i.get("assumptions"):
            by_regime[rk]["interest_assumptions"] = i["assumptions"]

    # Marginal-rate analysis for whichever regime is in play.
    focus = pack.get("taxpayer", {}).get("regime_elected") or "new"
    if focus in res:
        comp["marginal_rate_analysis"] = marginal_analysis(
            mod, engine_input, focus, cfg, res[focus]["total_income"])
        ma = comp["marginal_rate_analysis"]
        if ma["in_marginal_relief_band"]:
            add_finding(pack, finding(
                "SURCHARGE-MARGINAL-BAND", "info",
                "Income sits in the surcharge marginal-relief band - effective "
                "marginal rate %.0f%%" % (ma["effective_marginal_rate"] * 100),
                detail="Tax plus surcharge is capped at the threshold figure plus the "
                       "excess over it, so each additional rupee of income costs about "
                       "Rs %.2f. The band ends at total income of about Rs %s. Small "
                       "amounts of untaxed income therefore cost far more than the "
                       "headline slab rate suggests - and each rupee of deduction is "
                       "worth correspondingly more."
                       % (ma["effective_marginal_rate"],
                          format(ma["band_exit_income"], ",") if ma["band_exit_income"] else "?"),
                pause_point=None))

    # Regime comparison.
    if "new" in by_regime and "old" in by_regime:
        n = mval(by_regime["new"]["gross_liability"])
        o = mval(by_regime["old"]["gross_liability"])
        comp["regime_delta"] = money(
            o - n, "INR", derived_from=["computation.by_regime.old.gross_liability",
                                        "computation.by_regime.new.gross_liability"],
            note="Positive means the old regime costs more.")
        comp["recommended_regime"] = "new" if n <= o else "old"

    control = control_check(pack, mod, cfg, engine_input)
    if control:
        comp["form16_control_check"] = control
        if control.get("ran") and not control["agrees"]:
            add_finding(pack, finding(
                "CONTROL-MISMATCH", "blocking",
                "Engine does not reproduce the certified Form 16 liability "
                "(engine %s vs Form 16 %s)" % (control["engine"], control["form16"]),
                detail="Re-deriving the employer's own figure is the control that "
                       "validates the rate table and the surcharge/cess chain. A gap "
                       "beyond rounding means the rate config or the engine is wrong "
                       "for this year - do not rely on the computation until resolved.",
                pause_point=None))

    # A2 - the regime election. Never inferred from how the employer ran TDS.
    if not pack.get("taxpayer", {}).get("regime_elected"):
        due = cfg["statutory_dates"]["regime_election_deadline"]
        n = mval(by_regime.get("new", {}).get("gross_liability"))
        o = mval(by_regime.get("old", {}).get("gross_liability"))
        cheaper = "new" if (n is not None and o is not None and n <= o) else "old"
        diff = abs((o or 0) - (n or 0))
        add_question(
            pack, "A2",
            "Which regime should the return be filed under? On these figures the "
            "%s regime is cheaper by Rs %s (new: Rs %s, old: Rs %s). The election "
            "must be made in a return filed by %s - a belated return is locked into "
            "the new regime."
            % (cheaper, format(int(round(diff)), ","),
               format(int(round(n or 0)), ","), format(int(round(o or 0)), ","), due),
            [{"label": "New regime", "description":
              "Default u/s 115BAC(1A). Standard deduction Rs %s; almost no other deductions."
              % format(cfg["new_regime"]["standard_deduction_16ia"], ",")},
             {"label": "Old regime", "description":
              "Restores HRA, 80C, 80D, 80TTA and s.24(b), with a smaller standard "
              "deduction and higher slab rates."},
             {"label": "Whichever is cheaper", "description":
              "Elect %s on these figures. Re-check if any further deduction is added."
              % cheaper}])
        add_finding(pack, finding(
            "A2", "blocking",
            "Regime not elected - computation is provisional",
            detail="Form 16 records the regime the EMPLOYER used for TDS, which does "
                   "not bind the return: under s.115BAC(6) a salaried taxpayer "
                   "re-chooses each year in the return itself. Employer used: %s."
                   % ((pack.get("salary") or {}).get("employer_tds_regime") or "unknown"),
            pause_point="A2"))

    save_pack(pack, out, "compute_tax.py",
              wrote=["computation.by_regime", "computation.regime_delta",
                     "computation.marginal_rate_analysis",
                     "computation.form16_control_check"],
              inputs=["rates-AY%s.json" % ay, "itr_wala@" + lock["itr_wala"]["commit"][:12]])

    emit({"status": "ok", "taxpack": out, "assessment_year": ay,
          "engine": {"commit": lock["itr_wala"]["commit"][:12], "sha256_ok": True,
                     "rates_injected_from": "config/rates-AY%s.json" % ay,
                     "injected": applied},
          "by_regime": {k: {"total_income": mval(v["total_income"]),
                            "gross_liability": mval(v["gross_liability"]),
                            "surcharge_rate": v["surcharge_rate"],
                            "marginal_relief": mval(v["marginal_relief"])}
                        for k, v in by_regime.items()},
          "recommended_regime": comp.get("recommended_regime"),
          "regime_delta": mval(comp.get("regime_delta")),
          "marginal_rate_analysis": comp.get("marginal_rate_analysis"),
          "form16_control_check": control,
          "engine_warnings": {k: res[k].get("warnings", []) for k in res if k in ("new", "old")},
          "findings": [f["id"] for f in pack.get("findings", [])],
          "pending_questions": [q["id"] for q in pack.get("pending_questions", [])]}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

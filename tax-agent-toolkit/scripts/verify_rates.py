#!/usr/bin/env python3
"""Pre-season rate verification and upstream drift detection.

    python3 verify_rates.py --ay 2026-27 [--season-check]

Three checks:

1. **Config completeness** - every block the computation depends on is present
   and the year is marked verified.
2. **Drift against the pinned engine** - the upstream engine ships its own
   hardcoded constants. compute_tax.py overwrites them from config, so the two
   silently diverging is exactly the failure that would go unnoticed. Diffing
   them turns the soft dependency into a second opinion on the rates.
3. **Staleness** - warns when a config verified in an earlier filing season is
   being used for a new one.

This is the yearly-update entry point: slabs, surcharge bands, the 87A rebate,
special rates and every statutory date change by Finance Act, and the toolkit is
built to fail loudly rather than quietly reuse last year's numbers.
"""

import importlib.util
import os
import sys
from datetime import date

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (CACHE_DIR, CONFIG_DIR, ROOT, arg, emit, fail,  # noqa: E402
                     load_config, load_json, require, sha256_file, EXIT_OK,
                     EXIT_ERROR)

REQUIRED_BLOCKS = ["new_regime", "old_regime", "surcharge_common", "cess",
                   "special_rates", "holding_periods_months", "interest_and_fees",
                   "statutory_dates"]


def load_engine_constants():
    lock = load_config("dependencies.lock")
    path = os.path.join(CACHE_DIR, "itr_wala", "tax_engine.py")
    if not os.path.exists(path):
        return None, "engine not installed (run ./install.sh)"
    if sha256_file(path) != lock["itr_wala"]["sha256"]:
        return None, "engine checksum differs from the pinned revision"
    s = importlib.util.spec_from_file_location("itr_wala_verify", path)
    mod = importlib.util.module_from_spec(s)
    s.loader.exec_module(mod)
    return mod, None


def compare(cfg, mod):
    """Diff our config against the engine's own constants."""
    diffs = []

    def cmp(name, ours, theirs):
        if theirs is None:
            return
        if isinstance(ours, float) or isinstance(theirs, float):
            same = abs(float(ours) - float(theirs)) < 1e-9
        else:
            same = ours == theirs
        if not same:
            diffs.append({"constant": name, "config": ours, "engine": theirs})

    cmp("CESS_RATE", cfg["cess"]["rate"], getattr(mod, "CESS_RATE", None))
    sr = cfg["special_rates"]
    for attr, val in (("RATE_STCG_111A", sr["stcg_111a"]),
                      ("RATE_LTCG_112A", sr["ltcg_112a"]),
                      ("RATE_LTCG_OTHER", sr["ltcg_112_other"]),
                      ("RATE_VDA", sr["vda_115bbh"]),
                      ("RATE_WINNINGS", sr["winnings_115bb"]),
                      ("SURCHARGE_CAP_SPECIAL", cfg["surcharge_common"]["special_income_cap"])):
        cmp(attr, val, getattr(mod, attr, None))
    cmp("FY", cfg["financial_year"], getattr(mod, "FY", None))
    cmp("AY", cfg["assessment_year"], getattr(mod, "AY", None))

    def norm(rows):
        return [(r["upto"] if r["upto"] is not None else "inf", r["rate"]) for r in rows]

    def norm_eng(rows):
        return [(u if u is not None else "inf", r) for u, r in rows]

    # New regime: flat `slabs`.
    eng = getattr(mod, "NEW_REGIME", None)
    if eng:
        ours, theirs = norm(cfg["new_regime"]["slabs"]), norm_eng(eng.get("slabs", []))
        if ours != theirs:
            diffs.append({"constant": "NEW_REGIME.slabs", "config": ours, "engine": theirs})
        cmp("NEW_REGIME.standard_deduction", cfg["new_regime"]["standard_deduction_16ia"],
            eng.get("standard_deduction"))
        cmp("NEW_REGIME.rebate_87a_limit", cfg["new_regime"]["rebate_87a"]["max_total_income"],
            eng.get("rebate_87a_limit"))
        cmp("NEW_REGIME.rebate_87a_max", cfg["new_regime"]["rebate_87a"]["max_rebate"],
            eng.get("rebate_87a_max"))
        if "surcharge_cap" in cfg["new_regime"]:
            cmp("NEW_REGIME.surcharge_cap", cfg["new_regime"]["surcharge_cap"],
                eng.get("surcharge_cap"))

    # Old regime: slabs keyed by age band, because the basic exemption varies with age.
    eng = getattr(mod, "OLD_REGIME", None)
    if eng:
        cfg_by_age = cfg["old_regime"].get("slabs_by_age") or {}
        eng_by_age = eng.get("slabs_by_age") or {}
        for age in sorted(set(cfg_by_age) | set(eng_by_age)):
            ours = norm(cfg_by_age.get(age, []))
            theirs = norm_eng(eng_by_age.get(age, []))
            if ours != theirs:
                diffs.append({"constant": "OLD_REGIME.slabs_by_age.%s" % age,
                              "config": ours, "engine": theirs})
        cmp("OLD_REGIME.standard_deduction", cfg["old_regime"]["standard_deduction_16ia"],
            eng.get("standard_deduction"))
        cmp("OLD_REGIME.rebate_87a_limit", cfg["old_regime"]["rebate_87a"]["max_total_income"],
            eng.get("rebate_87a_limit"))
        cmp("OLD_REGIME.rebate_87a_max", cfg["old_regime"]["rebate_87a"]["max_rebate"],
            eng.get("rebate_87a_max"))
        if "surcharge_cap" in cfg["old_regime"]:
            cmp("OLD_REGIME.surcharge_cap", cfg["old_regime"]["surcharge_cap"],
                eng.get("surcharge_cap"))
    return diffs


def check_obligations_config(ay, rates):
    """Validate the compliance-obligations config against code and rates.

    Thresholds live in JSON so a Finance Act change needs no code edit - but the
    price of that freedom is that a config can now name a metric nobody wrote, a
    deadline that does not exist, or an option label no question offers. All
    three would fail silently at run time, on somebody's return. They fail here
    instead.
    """
    problems, warnings = [], []
    path = os.path.join(CONFIG_DIR, "obligations-AY%s.json" % ay)
    if not os.path.exists(path):
        problems.append("no obligations config for AY %s - compliance formalities "
                        "(Schedule AL, directorship, unlisted shares, Form 26QB, "
                        "LRS TCS) would go unchecked" % ay)
        return problems, warnings, {}
    obl = load_json(path)

    if not obl.get("verified"):
        problems.append("obligations config for AY %s is marked verified=false - "
                        "check_obligations.py will refuse to run" % ay)
        return problems, warnings, {"verified": False,
                                    "checklist": obl.get("_verification_checklist", [])}
    if not obl.get("sources"):
        problems.append("obligations config is verified=true but sources[] is empty")

    # Import the metric registry from the script that owns it: a config metric
    # is valid precisely when that script can evaluate it.
    spec = importlib.util.spec_from_file_location(
        "check_obligations_verify",
        os.path.join(os.path.dirname(os.path.abspath(__file__)), "check_obligations.py"))
    co = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(co)

    dates = rates.get("statutory_dates") or {}
    questions = obl.get("questions") or {}
    labels = {qid: {o["label"] for o in q.get("options", [])}
              for qid, q in questions.items()}
    seen_ids, used_questions = set(), set()

    for r in obl.get("rules") or []:
        rid = r.get("id", "<unnamed>")
        if rid in seen_ids:
            problems.append("duplicate rule id %s" % rid)
        seen_ids.add(rid)
        for req in ("title", "kind", "trigger", "authority", "consequence"):
            if not r.get(req):
                problems.append("rule %s is missing %s" % (rid, req))

        t = r.get("trigger") or {}
        kind = t.get("type")
        if kind in ("threshold", "presence"):
            if t.get("metric") not in co.METRICS:
                problems.append(
                    "rule %s names metric %r, which check_obligations.py does not "
                    "define. Known metrics: %s"
                    % (rid, t.get("metric"), ", ".join(sorted(co.METRICS))))
            if kind == "threshold":
                if t.get("op") not in co.OPS:
                    problems.append("rule %s uses unknown operator %r" % (rid, t.get("op")))
                if not isinstance(t.get("value"), (int, float)):
                    problems.append("rule %s threshold value is not numeric" % rid)
        elif kind == "user_declared":
            qid = t.get("question")
            used_questions.add(qid)
            if qid not in questions:
                problems.append("rule %s references question %r, which the config "
                                "does not define" % (rid, qid))
            elif t.get("option_label") not in labels[qid]:
                problems.append(
                    "rule %s expects option %r under %s, but that question offers "
                    "only: %s" % (rid, t.get("option_label"), qid,
                                  "; ".join(sorted(labels[qid]))))
        elif kind != "always":
            problems.append("rule %s has unknown trigger type %r" % (rid, kind))

        if r.get("deadline_key") and r["deadline_key"] not in dates:
            problems.append("rule %s references deadline_key %r, absent from "
                            "statutory_dates in rates-AY%s.json"
                            % (rid, r["deadline_key"], ay))
        if not r.get("deadline_key") and not r.get("deadline_text"):
            warnings.append("rule %s states no deadline" % rid)

    for qid, q in questions.items():
        n = len(q.get("options") or [])
        if not 2 <= n <= 4:
            problems.append("question %s offers %d options; Claude Code and pi both "
                            "accept 2-4" % (qid, n))
        if qid not in used_questions and qid != "A17":
            warnings.append("question %s is defined but no rule uses it" % qid)

    if obl.get("proximity_band_pct") is None:
        warnings.append("proximity_band_pct is unset - no threshold-proximity "
                        "warnings will be produced")

    return problems, warnings, {
        "verified": True,
        "verified_on": obl.get("verified_on"),
        "rules": len(obl.get("rules") or []),
        "questions": sorted(questions),
        "metrics_available": sorted(co.METRICS),
        "reverify_next_season": obl.get("_reverify_next_season", []),
    }


def main(argv):
    ay = require(argv, "ay", "verify_rates.py --ay 2026-27")
    path = os.path.join(CONFIG_DIR, "rates-AY%s.json" % ay)
    if not os.path.exists(path):
        fail("no rate config for AY %s" % ay, expected=os.path.relpath(path, ROOT),
             available=sorted(f[9:-5] for f in os.listdir(CONFIG_DIR)
                              if f.startswith("rates-AY")))
    cfg = load_json(path)

    problems, warnings = [], []
    if not cfg.get("verified"):
        problems.append("config is marked verified=false - the toolkit will refuse "
                        "to compute for AY %s until every value is checked against "
                        "primary sources" % ay)
    missing_blocks = [b for b in REQUIRED_BLOCKS if not cfg.get(b)]
    if missing_blocks:
        problems.append("missing or null config blocks: %s" % ", ".join(missing_blocks))
    if cfg.get("verified") and not cfg.get("sources"):
        problems.append("verified=true but sources[] is empty - record what was checked")

    verified_on = cfg.get("verified_on")
    if verified_on:
        try:
            vy = int(str(verified_on)[:4])
            ay_start = int(ay.split("-")[0])
            if vy < ay_start:
                warnings.append("verified_on %s predates the AY %s filing season - "
                                "re-verify before relying on it" % (verified_on, ay))
        except ValueError:
            warnings.append("verified_on %r is not a date" % verified_on)

    if cfg.get("statutory_dates"):
        today = date.today().isoformat()
        due = cfg["statutory_dates"].get("due_date_139_1_non_audit")
        if due and due < today:
            warnings.append("s.139(1) due date %s has passed - a belated return "
                            "cannot elect the old regime (s.115BAC(6)) and forfeits "
                            "loss carry-forward (s.80 r/w s.139(3))" % due)

    obl_problems, obl_warnings, obl_summary = check_obligations_config(ay, cfg)
    problems.extend(obl_problems)
    warnings.extend(obl_warnings)

    diffs, engine_note = [], None
    mod, err = load_engine_constants()
    if err:
        warnings.append("could not diff against the engine: %s" % err)
    elif cfg.get("verified"):
        diffs = compare(cfg, mod)
        if diffs:
            eng_ay = getattr(mod, "AY", None)
            if eng_ay and eng_ay != ay:
                engine_note = ("The pinned engine targets AY %s, so differences are "
                               "expected when verifying AY %s. compute_tax.py injects "
                               "the config values, which govern." % (eng_ay, ay))
                warnings.append("engine constants differ from config (engine is for "
                                "AY %s) - %d difference(s); config governs" % (eng_ay, len(diffs)))
            else:
                problems.append("engine constants differ from config for the SAME AY "
                                "(%d difference(s)) - one of them is wrong" % len(diffs))

    ok = not problems
    emit({"status": "ok" if ok else "error",
          "assessment_year": ay,
          "config": os.path.relpath(path, ROOT),
          "verified": bool(cfg.get("verified")),
          "verified_on": verified_on,
          "sources": cfg.get("sources", []),
          "problems": problems,
          "warnings": warnings,
          "engine_diffs": diffs,
          "engine_note": engine_note,
          "obligations": obl_summary,
          "checklist": cfg.get("_verification_checklist", []) if not cfg.get("verified") else [],
          "_yearly_reminder":
              "Slabs, surcharge bands, the 87A rebate, special rates, interest "
              "provisions and every statutory date can change each Finance Act. "
              "So can the compliance thresholds in obligations-AY<ay>.json - the "
              "Schedule AL trigger moved from Rs 50 lakh to Rs 1 crore and the LRS "
              "TCS threshold from Rs 7 lakh to Rs 10 lakh within two Finance Acts. "
              "Re-verify all of them before each filing season."},
         EXIT_OK if ok else EXIT_ERROR)


if __name__ == "__main__":
    main(sys.argv[1:])

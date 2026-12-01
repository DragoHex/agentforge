#!/usr/bin/env python3
"""Compliance formalities that switch on at a threshold or on a declared fact.

    python3 check_obligations.py --taxpack pack.json --pass declare
    python3 check_obligations.py --taxpack pack.json --pass evaluate [--today YYYY-MM-DD]

Computing the right number is only half a return. The other half is the set of
duties that attach because a line was crossed - Schedule AL above Rs 1 crore -
or because of a fact that appears in no document the toolkit can read: a
directorship, unlisted shares, a property purchase, a crypto trade.

Two passes, because they need different things to exist:

  declare   after reconcile.py. Raises the user-declared pause points early, so
            they batch into the same dialog as A4/A5/A7 instead of interrupting
            again later.
  evaluate  after compute_tax.py. Total income now exists, so thresholds can be
            tested. Writes pack["obligations"] and raises A17.

Both are idempotent: re-running either rewrites its own output and nothing else.

Design note - why there is no expression language here. A config that could
carry arbitrary expressions over the TaxPack would let a rule author introduce a
computation nobody tested and nothing traces, which is precisely what the
provenance rule exists to prevent. Instead the config picks a metric BY NAME
from the closed METRICS registry below, and verify_rates.py fails on any name
this file does not define. Thresholds are data; arithmetic is code.
"""

import os
import sys
from datetime import date

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (add_finding, add_question, emit, fail, finding,  # noqa: E402
                     load_obligations, load_pack, load_rates, mval, parse_date,
                     require, save_pack, arg, EXIT_OK)


# --------------------------------------------------------------------------
# Closed metric registry
#
# Each entry returns (value, provenance) where provenance lists the TaxPack
# paths the value came from. A value of None means "not computed yet" and the
# rule is reported as unresolved rather than as not triggered - the difference
# matters: silence about an untested threshold would read as a clean bill.
# --------------------------------------------------------------------------

def _elected(pack):
    return (pack.get("taxpayer") or {}).get("regime_elected") or "new"


def _regime_block(pack):
    return (((pack.get("computation") or {}).get("by_regime") or {})
            .get(_elected(pack)) or {})


def m_total_income(pack):
    r = _elected(pack)
    v = mval(_regime_block(pack).get("total_income"))
    return v, ["computation.by_regime.%s.total_income" % r]


def m_tax_payable_after_tds(pack):
    """s.208 tests the liability net of tax already deducted or collected."""
    gross = mval(_regime_block(pack).get("gross_liability"))
    if gross is None:
        return None, []
    tp = pack.get("taxes_paid") or {}
    deducted = sum(mval(tp.get(k), 0) or 0 for k in ("tds_salary", "tds_other", "tcs"))
    return gross - deducted, [
        "computation.by_regime.%s.gross_liability" % _elected(pack),
        "taxes_paid.tds_salary", "taxes_paid.tds_other", "taxes_paid.tcs"]


def m_exempt_income_s10(pack):
    v = mval((pack.get("salary") or {}).get("exempt_section_10"))
    return v, ["salary.exempt_section_10"]


def m_tds_tcs_aggregate(pack):
    tp = pack.get("taxes_paid") or {}
    keys = [k for k in ("tds_salary", "tds_other", "tcs") if tp.get(k) is not None]
    if not keys:
        return None, []
    return (sum(mval(tp[k], 0) or 0 for k in keys),
            ["taxes_paid.%s" % k for k in keys])


def m_tcs_collected(pack):
    tp = pack.get("taxes_paid") or {}
    return mval(tp.get("tcs"), 0), ["taxes_paid.tcs"]


def m_capital_gains_lots(pack):
    lots = (pack.get("capital_gains") or {}).get("lots") or []
    return len(lots), ["capital_gains.lots"]


def m_foreign_income_streams(pack):
    fi = pack.get("foreign_income") or {}
    return len(fi.get("dividends") or []), ["foreign_income.dividends"]


def m_foreign_assets(pack):
    """Anything that implies an asset held outside India during the year."""
    fi = pack.get("foreign_income") or {}
    lots = [l for l in ((pack.get("capital_gains") or {}).get("lots") or [])
            if l.get("asset_class") == "foreign_listed_shares"]
    return len(fi.get("dividends") or []) + len(lots), [
        "foreign_income.dividends", "capital_gains.lots"]


def m_foreign_tax_paid(pack):
    by_country = (pack.get("ftc") or {}).get("by_country") or {}
    total = sum(mval(e.get("foreign_tax_paid_inr"), 0) or 0 for e in by_country.values())
    if not by_country:
        # compute_ftc may not have run yet; fall back to the raw 1042-S rows.
        return len(pack.get("_1042s") or []), ["_1042s"]
    return total, ["ftc.by_country"]


def m_business_income(pack):
    """Out of scope by design; the metric exists so the rule can say so."""
    return len((pack.get("business") or {}).get("units") or []), ["business.units"]


def m_house_property_count(pack):
    return len((pack.get("house_property") or {}).get("properties") or []), \
        ["house_property.properties"]


METRICS = {
    "total_income": m_total_income,
    "tax_payable_after_tds": m_tax_payable_after_tds,
    "exempt_income_s10": m_exempt_income_s10,
    "tds_tcs_aggregate": m_tds_tcs_aggregate,
    "tcs_collected": m_tcs_collected,
    "capital_gains_lots": m_capital_gains_lots,
    "foreign_income_streams": m_foreign_income_streams,
    "foreign_assets": m_foreign_assets,
    "foreign_tax_paid": m_foreign_tax_paid,
    "business_income": m_business_income,
    "house_property_count": m_house_property_count,
}

OPS = {
    ">": lambda a, b: a > b,
    ">=": lambda a, b: a >= b,
    "<": lambda a, b: a < b,
    "<=": lambda a, b: a <= b,
    "==": lambda a, b: a == b,
    "!=": lambda a, b: a != b,
}


# --------------------------------------------------------------------------
# Rule evaluation
# --------------------------------------------------------------------------

def precondition_met(rule, pack):
    """Returns (met, reason). An unmet precondition means the rule is silent."""
    pre = rule.get("precondition") or {}
    if "regime" in pre:
        if _elected(pack) != pre["regime"]:
            return False, "applies only under the %s regime" % pre["regime"]
    if "residential_status" in pre:
        got = (pack.get("taxpayer") or {}).get("residential_status")
        if got is None:
            return None, "residential status not established (pause point A7)"
        if got != pre["residential_status"]:
            return False, "applies only to a %s" % pre["residential_status"]
    return True, None


def evaluate(rule, pack):
    """-> (state, why, evidence). state in triggered / not_triggered / unresolved."""
    ok, reason = precondition_met(rule, pack)
    if ok is None:
        return "unresolved", reason, {}
    if ok is False:
        return "not_triggered", reason, {}

    trig = rule["trigger"]
    kind = trig["type"]

    if kind == "always":
        return "triggered", "applies unconditionally", {}

    if kind == "user_declared":
        decl = (pack.get("declarations") or {}).get(rule["id"])
        if decl is None:
            return "unresolved", (
                "cannot be derived from any document - needs the answer to %s"
                % trig["question"]), {"question": trig["question"]}
        return ("triggered" if decl else "not_triggered",
                "declared by the taxpayer at %s" % trig["question"],
                {"question": trig["question"], "declared": decl})

    metric = trig["metric"]
    if metric not in METRICS:
        fail("obligations config names unknown metric %r in rule %s"
             % (metric, rule["id"]),
             hint="Metrics are a closed registry in check_obligations.py. Add the "
                  "metric there (with a test) before referencing it in config.",
             known=sorted(METRICS))
    value, prov = METRICS[metric](pack)
    if value is None:
        return "unresolved", ("metric %s is not available yet - has the earlier "
                              "pipeline step run?" % metric), {"metric": metric}

    if kind == "presence":
        ev = {"metric": metric, "value": value, "provenance": prov}
        return ("triggered" if value > 0 else "not_triggered",
                "%s %s" % (metric, "present" if value > 0 else "absent"), ev)

    if kind == "threshold":
        op, limit = trig["op"], trig["value"]
        if op not in OPS:
            fail("unknown operator %r in rule %s" % (op, rule["id"]), known=sorted(OPS))
        hit = OPS[op](value, limit)
        ev = {"metric": metric, "value": value, "op": op, "threshold": limit,
              "distance": round(value - limit, 2), "provenance": prov}
        return ("triggered" if hit else "not_triggered",
                "%s = %s, threshold %s %s" % (metric, fmt(value), op, fmt(limit)), ev)

    fail("unknown trigger type %r in rule %s" % (kind, rule["id"]))


def fmt(n):
    """Indian-format an amount for the human-readable `why` string."""
    if n is None:
        return "n/a"
    if isinstance(n, float) and n.is_integer():
        n = int(n)
    if not isinstance(n, int):
        return str(n)
    s, neg = str(abs(n)), n < 0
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


def proximity(rules, pack, band_pct):
    """How close each threshold sits to its boundary.

    Thresholds cluster. On a total income just over Rs 1 crore, Schedule AL and
    the 15% surcharge band switch on together, and the same deduction turns both
    off - which is invisible if each rule is only ever reported as a yes/no.
    """
    out = []
    for r in rules:
        t = r["trigger"]
        if t.get("type") != "threshold":
            continue
        value, prov = METRICS[t["metric"]](pack)
        if value is None:
            continue
        limit = t["value"]
        if limit == 0:
            continue
        gap = value - limit
        pct = abs(gap) / abs(limit) * 100.0
        if pct > band_pct:
            continue
        out.append({
            "rule": r["id"], "title": r["title"], "metric": t["metric"],
            "value": value, "threshold": limit,
            "distance": round(gap, 2),
            "distance_pct": round(pct, 3),
            "side": "above" if gap > 0 else ("at" if gap == 0 else "below"),
            "provenance": prov,
            "note": ("Crossing back below would remove this obligation."
                     if gap > 0 else
                     "A small increase in income would create this obligation."),
        })
    return sorted(out, key=lambda x: abs(x["distance"]))


# --------------------------------------------------------------------------
# Passes
# --------------------------------------------------------------------------

def pass_declare(pack, obl):
    """Queue the questions whose answers no document can supply."""
    asked, already = [], []
    by_question = {}
    for r in obl["rules"]:
        t = r["trigger"]
        if t.get("type") != "user_declared":
            continue
        by_question.setdefault(t["question"], []).append(r["id"])

    declarations = pack.setdefault("declarations", {})
    for qid in sorted(by_question):
        # Skip a question already answered - re-runs must not re-ask.
        if any(declarations.get(rid) is not None for rid in by_question[qid]):
            already.append(qid)
            continue
        spec = obl["questions"].get(qid)
        if not spec:
            fail("rule references question %s but the config defines no such question" % qid)
        add_question(pack, qid, spec["question"], spec["options"],
                     multi=spec.get("multiSelect", False))
        asked.append(qid)
    return asked, already


def pass_evaluate(pack, obl, cfg, today):
    triggered, not_triggered, unresolved = [], [], []
    forced_forms, missing_answers = set(), set()

    for r in obl["rules"]:
        state, why, ev = evaluate(r, pack)
        entry = {
            "id": r["id"], "title": r["title"], "kind": r["kind"],
            "why": why, "evidence": ev,
            "authority": r.get("authority"),
            "consequence": r.get("consequence"),
        }
        if state == "triggered":
            entry["deadline"] = resolve_deadline(r, cfg)
            for k in ("forces_form", "checklist", "notes", "definitions", "sources"):
                if r.get(k):
                    entry[k] = r[k]
            forced_forms.update(r.get("forces_form") or [])
            triggered.append(entry)
        elif state == "unresolved":
            if ev.get("question"):
                entry["question"] = ev["question"]
                missing_answers.add(ev["question"])
            unresolved.append(entry)
        else:
            not_triggered.append({"id": r["id"], "title": r["title"], "why": why})

    # No timestamp in the payload: re-running must produce a byte-identical pack.
    obligations = {
        "config": "obligations-AY%s.json" % pack["assessment_year"],
        "config_verified_on": obl.get("verified_on"),
        "triggered": triggered,
        "not_triggered": not_triggered,
        "unresolved": unresolved,
        "forces_form": sorted(forced_forms),
        "threshold_proximity": proximity(obl["rules"], pack,
                                         obl.get("proximity_band_pct") or 0),
    }
    pack["obligations"] = obligations

    # --- findings
    if unresolved:
        add_finding(pack, finding(
            "OBL-UNRESOLVED", "blocking",
            "%d compliance obligation(s) cannot be decided without an answer"
            % len(unresolved),
            detail="These duties turn on facts no document in the folder can "
                   "reveal: %s. Each is left unresolved rather than assumed "
                   "absent, because assuming absent is how a directorship or an "
                   "unlisted holding silently makes a return defective. "
                   "Outstanding pause points: %s."
                   % (", ".join(u["title"] for u in unresolved),
                      ", ".join(sorted(missing_answers)) or "none"),
            pause_point=sorted(missing_answers)[0] if missing_answers else None,
            affects=["itr.form", "schedules"]))

    overdue = [t for t in triggered
               if t.get("deadline", {}).get("date")
               and (parse_date(t["deadline"]["date"], ("%Y-%m-%d",)) or today) < today]
    if overdue:
        add_finding(pack, finding(
            "OBL-DEADLINE-PASSED", "material",
            "%d obligation(s) are already past their due date" % len(overdue),
            detail="; ".join("%s was due %s" % (o["title"], o["deadline"]["date"])
                             for o in overdue)
                   + ". A missed deadline is usually curable - late fees, interest "
                     "or a belated filing - but the remedy differs per obligation, "
                     "so treat each on its own terms rather than as one problem.",
            pause_point="A4"))

    forcing = [r["id"] for r in obl["rules"]
               if r.get("forces_form")
               and any(t["id"] == r["id"] for t in triggered)]
    if forced_forms and forced_forms != {"ITR-1"}:
        add_finding(pack, finding(
            "OBL-FORM-ESCALATED", "info",
            "Disclosure duties force %s" % "/".join(sorted(forced_forms)),
            detail="Forced by: %s. build_schedules.py takes the form from this "
                   "list rather than from a test of its own, so form selection "
                   "and the disclosure list cannot disagree." % ", ".join(forcing),
            affects=["itr.form"]))

    # A17: Schedule AL is the one triggered obligation that needs a decision
    # about HOW to satisfy it, not just a note that it exists.
    al = next((t for t in triggered if t["id"] == "OBL-SCH-AL"), None)
    if al and (pack.get("_answers") or {}).get("A17") is None:
        spec = obl["questions"]["A17"]
        ev = al["evidence"]
        add_question(
            pack, "A17",
            "%s Total income is Rs %s against a threshold of Rs %s."
            % (spec["question"], fmt(ev.get("value")), fmt(ev.get("threshold"))),
            spec["options"], multi=spec.get("multiSelect", False))

    return obligations


def resolve_deadline(rule, cfg):
    if rule.get("deadline_key"):
        key = rule["deadline_key"]
        dates = cfg.get("statutory_dates") or {}
        if key not in dates:
            fail("rule %s references deadline_key %r, absent from "
                 "statutory_dates in the rate config" % (rule["id"], key),
                 known=sorted(k for k in dates if not k.startswith("_")))
        return {"date": dates[key], "basis": key}
    if rule.get("deadline_text"):
        return {"date": None, "basis": "conditional", "text": rule["deadline_text"]}
    return {}


def check_staleness(pack, cfg, obl, today):
    """A12 - the config was verified for an earlier filing season."""
    stale = []
    for name, c in (("rates", cfg), ("obligations", obl)):
        v = c.get("verified_on")
        d = parse_date(v, ("%Y-%m-%d",)) if v else None
        if d and (today - d).days > 365:
            stale.append("%s (verified %s)" % (name, v))
    if not stale:
        return False
    add_finding(pack, finding(
        "OBL-CONFIG-STALE", "material",
        "Configuration was last verified more than a filing season ago: %s"
        % "; ".join(stale),
        detail="Slabs, surcharge bands and every compliance threshold move with "
               "the Finance Act. Running a new season on last season's verified "
               "config is the exact failure the verified flag exists to prevent. "
               "Run verify_rates.py for this AY before relying on the output.",
        pause_point="A12"))
    add_question(
        pack, "A12",
        "The rate and/or obligations config was last verified more than a year "
        "ago (%s). Thresholds change every Finance Act. How should this run "
        "proceed?" % "; ".join(stale),
        [{"label": "Re-verify first",
          "description": "Stop here. Run verify_rates.py, check each value against "
                         "primary sources, update verified_on, then re-run."},
         {"label": "Proceed and flag",
          "description": "Continue with the current config and carry the staleness "
                         "warning through to the final report."}])
    return True


def main(argv):
    out = require(argv, "taxpack",
                  "check_obligations.py --taxpack pack.json --pass declare|evaluate")
    which = arg(argv, "pass")
    if which not in ("declare", "evaluate"):
        fail("--pass must be 'declare' or 'evaluate', got %r" % which,
             hint="declare runs after reconcile.py; evaluate runs after compute_tax.py.")

    pack = load_pack(out)
    ay = pack["assessment_year"]
    obl = load_obligations(ay)
    cfg = load_rates(ay)

    today_s = arg(argv, "today")
    today = (parse_date(today_s, ("%Y-%m-%d",))
             if today_s not in (None, True) else date.today())
    if today is None:
        fail("--today %r is not a YYYY-MM-DD date" % today_s)

    if which == "declare":
        asked, already = pass_declare(pack, obl)
        save_pack(pack, out, "check_obligations.py", wrote=["pending_questions"])
        emit({"status": "ok", "taxpack": out, "pass": "declare",
              "questions_raised": asked,
              "already_answered": already,
              "_note": "These facts appear in no Form 16, AIS, 26AS or broker "
                       "statement. Ask them via ask_user.py before finalising; "
                       "an unanswered declaration blocks a complete verdict.",
              "next": "python3 scripts/ask_user.py --taxpack %s --host claude" % out},
             EXIT_OK)

    stale = check_staleness(pack, cfg, obl, today)
    o = pass_evaluate(pack, obl, cfg, today)
    save_pack(pack, out, "check_obligations.py",
              wrote=["obligations", "findings", "pending_questions"])

    emit({"status": "ok", "taxpack": out, "pass": "evaluate",
          "triggered": [{"id": t["id"], "title": t["title"],
                         "deadline": t.get("deadline", {}).get("date")
                         or t.get("deadline", {}).get("text")}
                        for t in o["triggered"]],
          "unresolved": [{"id": u["id"], "question": u.get("question")}
                         for u in o["unresolved"]],
          "not_triggered_count": len(o["not_triggered"]),
          "forces_form": o["forces_form"],
          "threshold_proximity": o["threshold_proximity"],
          "config_stale": stale,
          "pending_questions": [q["id"] for q in pack.get("pending_questions", [])],
          "findings": [f["id"] for f in pack.get("findings", [])]}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

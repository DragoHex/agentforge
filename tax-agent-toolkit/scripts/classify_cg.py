#!/usr/bin/env python3
"""Classify capital gains by holding period and bucket them for the tax engine.

    python3 classify_cg.py --taxpack pack.json

Why this must run before compute_tax.py: the domestic engine applies US-style or
Indian-listed holding rules and has no concept of foreign shares. In India,
shares of a company *not listed on a recognised stock exchange in India* take the
24-month test under s.2(42A), not the 12-month one - so RSU and ESPP sales in a
US brokerage are routinely misclassified by tools (and by brokers' own year-end
statements, which report the US 12-month split). Thresholds come from config, so
a change in s.2(42A) needs no code edit.

Set-off follows s.70/s.71/s.74: a capital loss cannot touch salary or other
sources; it sets off within capital gains and otherwise carries forward. Whether
the carry-forward survives depends on filing by the s.139(1) due date (s.80 read
with s.139(3)) - flagged, because a belated return silently forfeits it.
"""

import os
import sys
from datetime import date

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (add_finding, add_question, emit, finding, load_rates,  # noqa: E402
                     load_pack, money, mval, parse_date, require, save_pack,
                     EXIT_OK)

# Which special rate applies to a (asset_class, term) pair. Anything mapping to
# "slab" is taxed at ordinary rates as part of total income.
BUCKETS = {
    ("listed_equity_india_stt", "short"): "stcg_111a",
    ("listed_equity_india_stt", "long"): "ltcg_112a",
    ("equity_mutual_fund_india", "short"): "stcg_111a",
    ("equity_mutual_fund_india", "long"): "ltcg_112a",
    ("listed_security_india", "short"): "slab",
    ("listed_security_india", "long"): "ltcg_112",
    ("unlisted_shares", "short"): "slab",
    ("unlisted_shares", "long"): "ltcg_112",
    ("foreign_listed_shares", "short"): "slab",
    ("foreign_listed_shares", "long"): "ltcg_112",
    ("immovable_property", "short"): "slab",
    ("immovable_property", "long"): "ltcg_112",
    ("other_capital_assets", "short"): "slab",
    ("other_capital_assets", "long"): "ltcg_112",
}


def months_between(a, b):
    """Whole months from a to b, the way s.2(42A) counts them."""
    m = (b.year - a.year) * 12 + (b.month - a.month)
    if b.day < a.day:
        m -= 1
    return m


def main(argv):
    out = require(argv, "taxpack", "classify_cg.py --taxpack pack.json")
    pack = load_pack(out)
    rates = load_rates(pack["assessment_year"])
    thresholds = rates["holding_periods_months"]

    cg = pack.setdefault("capital_gains", {})
    lots = cg.get("lots", [])
    if not lots:
        emit({"status": "ok", "taxpack": out, "lots": 0,
              "note": "no capital-gains lots in the pack"}, EXIT_OK)

    ambiguous, no_basis, classified = [], [], []
    for l in lots:
        ac = l.get("asset_class", "other_capital_assets")
        thr = thresholds.get(ac)
        if thr is None:
            thr = thresholds["other_capital_assets"]
        sold = parse_date(l.get("date_sold") or "", ("%Y-%m-%d",))
        acq = parse_date(l.get("date_acquired") or "", ("%Y-%m-%d",))

        if l.get("gain_inr") is None and l.get("gain_fx") is None:
            no_basis.append(l)
            l["term"] = None
            continue

        if acq is None or sold is None:
            l["term"] = None
            l["ambiguous"] = True
            ambiguous.append(l)
            continue

        held = months_between(acq, sold)
        l["term"] = "short" if held <= thr else "long"
        l["holding_months"] = held
        l["term_basis"] = "%s: %d-month test (s.2(42A)); held %d month(s)" % (ac, thr, held)
        # Near the boundary a day's difference flips the rate - surface it.
        if abs(held - thr) <= 1:
            l["ambiguous"] = True
            ambiguous.append(l)
        classified.append(l)

    # ---- bucket the classified lots
    totals = {"stcg_111a": 0.0, "ltcg_112a": 0.0, "ltcg_112": 0.0, "slab": 0.0}
    refs = {k: [] for k in totals}
    for i, l in enumerate(lots):
        if not l.get("term") or l.get("gain_inr") is None:
            continue
        bucket = BUCKETS.get((l.get("asset_class"), l["term"]), "slab")
        totals[bucket] += l["gain_inr"]["value"]
        refs[bucket].append("capital_gains.lots[%d].gain_inr" % i)

    for bucket, key in (("stcg_111a", "stcg_111a"), ("ltcg_112a", "ltcg_112a"),
                        ("ltcg_112", "ltcg_112"), ("slab", "stcg_slab_rate")):
        if refs[bucket]:
            cg[key] = money(totals[bucket], "INR", derived_from=refs[bucket])

    net = sum(totals.values())
    cg["net_position"] = money(
        net, "INR", derived_from=[r for v in refs.values() for r in v],
        note="Sum across buckets before inter-head restrictions.")

    # ---- s.71(3): capital losses never reduce salary or other sources
    if net < 0:
        due = rates["statutory_dates"]["due_date_139_1_non_audit"]
        cg["carry_forward"] = {
            "stcl": money(abs(net), "INR", derived_from=["capital_gains.net_position"],
                          note="s.74 carry-forward for up to 8 assessment years."),
            "eligible": True,
            "eligibility_note":
                "s.80 read with s.139(3): forfeited unless the return is filed on or "
                "before the s.139(1) due date (%s). A belated return loses it." % due,
        }
        add_finding(pack, finding(
            "CG-LOSS-CARRYFWD", "material",
            "Net capital loss of Rs %s carries forward; it does NOT reduce this year's tax"
            % format(int(round(abs(net))), ","),
            detail="s.71(3) bars setting a capital loss against salary or other "
                   "sources, so capital gains contribute nil to the liability this "
                   "year. The loss carries forward up to 8 AYs under s.74 - but only "
                   "if the return is filed by %s. Filing late forfeits it entirely." % due,
            pause_point=None))

    # ---- lots with no cost basis
    if no_basis:
        add_finding(pack, finding(
            "GAP-COSTBASIS-UNCLASSIFIED", "material",
            "%d lot(s) cannot be classified - no cost basis" % len(no_basis),
            detail="Sold on %s. Without basis the gain is unknown, so neither the "
                   "amount nor the short/long split can be determined. Not assumed "
                   "to be nil." % ", ".join(sorted(l.get("date_sold", "?") for l in no_basis)),
            pause_point="A4", affects=[l.get("date_sold") for l in no_basis]))

    # ---- ambiguous holding period
    if ambiguous:
        uniq = sorted({l.get("date_sold", "?") for l in ambiguous})
        add_finding(pack, finding(
            "A6", "material",
            "%d lot(s) have an ambiguous or borderline holding period" % len(ambiguous),
            detail="Either the acquisition date is unknown, or the holding period is "
                   "within a month of the statutory threshold where a single day "
                   "changes the rate. Affected sales: %s." % ", ".join(uniq),
            pause_point="A6", affects=uniq))
        add_question(
            pack, "A6",
            "%d capital-gains lot(s) have an unclear holding period (%s). How should "
            "they be treated?" % (len(ambiguous), ", ".join(uniq[:3])),
            [{"label": "I will supply acquisition dates", "description":
              "Give the lot acquisition dates so the term can be determined exactly."},
             {"label": "Treat as short-term", "description":
              "Conservative: short-term is taxed at slab rates, generally higher than "
              "the 12.5% long-term rate, so this cannot understate the tax."},
             {"label": "Broker used FIFO", "description":
              "Apply first-in-first-out against known purchase history to infer the lot."}])

    save_pack(pack, out, "classify_cg.py",
              wrote=["capital_gains.lots.*.term", "capital_gains.stcg_111a",
                     "capital_gains.ltcg_112a", "capital_gains.ltcg_112",
                     "capital_gains.stcg_slab_rate", "capital_gains.net_position",
                     "capital_gains.carry_forward"])

    emit({"status": "ok", "taxpack": out,
          "lots": len(lots), "classified": len(classified),
          "unclassified_no_basis": len(no_basis), "ambiguous": len(ambiguous),
          "buckets": {k: round(v, 2) for k, v in totals.items() if refs[k]},
          "net_position": round(net, 2),
          "contributes_to_tax": net > 0,
          "carry_forward": mval(cg.get("carry_forward", {}).get("stcl")),
          "findings": [f["id"] for f in pack.get("findings", [])]}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

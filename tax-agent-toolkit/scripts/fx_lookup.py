#!/usr/bin/env python3
"""Rule 115 / Rule 128 currency conversion using SBI TT buying rates.

    python3 fx_lookup.py --taxpack pack.json
    python3 fx_lookup.py --date 2026-02-28 --head dividend --currency USD   # one-off
    python3 fx_lookup.py --refresh                                          # update the CSV

Two things this script exists to get right:

1. **The specified date differs by income head.** Rule 115 sets a different
   conversion date for salary, interest on securities, dividends, capital gains
   and residual other-sources income. Using one rate for everything is a common
   and material error, so the mapping lives in config and is applied per item.

2. **SBI does not publish every day.** No rates on Sundays, most bank holidays,
   and inconsistently on Saturdays; some published cards carry TT BUY 0.00. For a
   typical US dividend stream, three of five month-end specified dates in
   FY 2025-26 had no published rate. The documented rule is to carry forward the
   last published rate on or before the specified date - and to *say so*. Every
   conversion records both the specified date and the date actually used.

Interpolation and RBI-reference substitution are refused outright: Rule 115 names
the SBI TT buying rate specifically.
"""

import csv
import os
import sys
import urllib.request
from datetime import date, timedelta

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (DATA_DIR, add_finding, add_question, arg, emit, fail,  # noqa: E402
                     finding, fy_bounds, load_config, load_pack, missing, money,
                     parse_date, require, save_pack, EXIT_OK)

CSV_NAME = "SBI_REFERENCE_RATES_%s.csv"
RAW_URL = ("https://raw.githubusercontent.com/sahilgupta/sbi-fx-ratekeeper/"
           "main/csv_files/" + CSV_NAME)


def csv_path(cur):
    return os.path.join(DATA_DIR, "sbi-ttbr", CSV_NAME % cur.upper())


def refresh(cur="USD"):
    path = csv_path(cur)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    url = RAW_URL % cur.upper()
    try:
        with urllib.request.urlopen(url, timeout=60) as r:
            data = r.read()
    except Exception as e:  # noqa: BLE001
        fail("could not refresh %s rates: %s" % (cur, e), url=url,
             hint="Download it manually to %s" % path)
    with open(path, "wb") as fh:
        fh.write(data)
    return path, len(data)


def load_rates_csv(cur="USD"):
    """-> sorted list of (date, tt_buy). Rows with no TT quote are dropped."""
    path = csv_path(cur)
    if not os.path.exists(path):
        missing("fx_rates", "no SBI rate file for %s" % cur,
                need=["python3 scripts/fx_lookup.py --refresh", "expected at %s" % path])
    out = []
    with open(path, "r", encoding="utf-8", errors="replace") as fh:
        for row in csv.DictReader(fh):
            d = parse_date((row.get("DATE") or "")[:10], ("%Y-%m-%d",))
            if not d:
                continue
            v = row.get("TT BUY")
            try:
                v = float(v)
            except (TypeError, ValueError):
                continue
            # 0.00 means the card carried no TT quote that day - not a zero rate.
            if v <= 0:
                continue
            out.append((d, v, row.get("PDF FILE") or ""))
    out.sort(key=lambda x: x[0])
    if not out:
        fail("no usable rows in %s" % path)
    return out


def lookup(rates, specified, policy):
    """Rate for a specified date, carrying forward per the documented policy."""
    if specified < rates[0][0]:
        return None, "before_coverage"
    prior = [r for r in rates if r[0] <= specified]
    if not prior:
        return None, "before_coverage"
    d, v, pdf = prior[-1]
    gap = (specified - d).days
    if specified > rates[-1][0]:
        return None, "after_coverage"
    return {"specified_date": specified.isoformat(), "effective_date": d.isoformat(),
            "carried_forward_days": gap, "rate": v, "rate_type": "SBI_TT_BUYING",
            "source_pdf": pdf}, ("exact" if gap == 0 else "carried_forward")


def specified_date_for(head, anchor_date, fy, mapping):
    rule = mapping["specified_date_by_head"].get(head)
    if rule is None:
        fail("no Rule 115 mapping for income head %r" % head,
             known=sorted(mapping["specified_date_by_head"]))
    if rule["rule"] == "last_day_of_previous_year":
        return fy_bounds(fy)[1], rule["clause"]
    if rule["rule"] == "last_day_of_month_preceding":
        return date(anchor_date.year, anchor_date.month, 1) - timedelta(days=1), rule["clause"]
    fail("unknown specified-date rule %r" % rule["rule"])


def apply_fx(pack, mapping, rates, policy):
    fy = pack["financial_year"]
    converted, escalate = [], []

    def convert(head, anchor, amount_money, clause_override=None):
        spec, clause = specified_date_for(head, anchor, fy, mapping)
        fx, kind = lookup(rates, spec, policy)
        if fx is None:
            return None, None, kind
        fx["rule"] = clause_override or clause
        fx["pair"] = "%s/INR" % amount_money["currency"]
        inr = amount_money["value"] * fx["rate"]
        if fx["carried_forward_days"] > policy["escalate_if_gap_days_exceeds"]:
            escalate.append((spec.isoformat(), fx["effective_date"],
                             fx["carried_forward_days"]))
        return inr, fx, kind

    # ---- foreign dividends: income on Rule 115(1)(d), tax on Rule 128
    for i, d in enumerate(pack.get("foreign_income", {}).get("dividends", [])):
        paid = parse_date(d["date_paid"], ("%Y-%m-%d",))
        if d.get("gross_fx"):
            inr, fx, kind = convert("dividend", paid, d["gross_fx"])
            if inr is None:
                missing("fx_rate", "no SBI rate available for dividend paid %s (%s)"
                        % (d["date_paid"], kind),
                        need=["python3 scripts/fx_lookup.py --refresh"])
            d["gross_inr"] = money(inr, "INR",
                                   derived_from=["foreign_income.dividends[%d].gross_fx" % i,
                                                 "fx:%s@%s" % (fx["pair"], fx["effective_date"])])
            d["fx"] = fx
            converted.append(("dividend", d["date_paid"], kind, fx["rate"]))
        if d.get("foreign_tax_fx"):
            r = mapping["foreign_tax_conversion"]
            inr, fx, kind = convert("dividend", paid, d["foreign_tax_fx"],
                                    clause_override=r["clause"])
            d["foreign_tax_inr"] = money(
                inr, "INR",
                derived_from=["foreign_income.dividends[%d].foreign_tax_fx" % i,
                              "fx:%s@%s" % (fx["pair"], fx["effective_date"])])
            d["fx_tax"] = fx

    # ---- capital gains: Rule 115(1)(e), month preceding transfer
    for i, l in enumerate(pack.get("capital_gains", {}).get("lots", [])):
        if not l.get("gain_fx"):
            continue
        sold = parse_date(l["date_sold"], ("%Y-%m-%d",))
        inr, fx, kind = convert("capital_gains", sold, l["gain_fx"])
        if inr is None:
            missing("fx_rate", "no SBI rate for transfer on %s (%s)" % (l["date_sold"], kind),
                    need=["python3 scripts/fx_lookup.py --refresh"])
        l["gain_inr"] = money(inr, "INR",
                              derived_from=["capital_gains.lots[%d].gain_fx" % i,
                                            "fx:%s@%s" % (fx["pair"], fx["effective_date"])])
        l["fx"] = fx
        converted.append(("capital_gains", l["date_sold"], kind, fx["rate"]))

    # ---- country totals
    fi = pack.get("foreign_income", {})
    totals = {}
    for i, d in enumerate(fi.get("dividends", [])):
        c = d.get("country", "US")
        t = totals.setdefault(c, {"g": 0.0, "t": 0.0, "gi": [], "ti": []})
        if d.get("gross_inr"):
            t["g"] += d["gross_inr"]["value"]
            t["gi"].append("foreign_income.dividends[%d].gross_inr" % i)
        if d.get("foreign_tax_inr"):
            t["t"] += d["foreign_tax_inr"]["value"]
            t["ti"].append("foreign_income.dividends[%d].foreign_tax_inr" % i)
    if totals:
        fi["totals_by_country"] = {
            c: {"gross_inr": money(v["g"], "INR", derived_from=v["gi"]),
                "foreign_tax_inr": money(v["t"], "INR", derived_from=v["ti"])}
            for c, v in totals.items()}

    if escalate:
        worst = max(e[2] for e in escalate)
        add_finding(pack, finding(
            "A11", "material",
            "%d conversion(s) used a rate carried forward by more than %d day(s)"
            % (len(escalate), policy["escalate_if_gap_days_exceeds"]),
            detail="SBI published no rate on the specified date, so the last "
                   "published rate on or before it was used. Largest gap %d days. "
                   "Affected: %s." % (worst, "; ".join(
                       "%s -> %s (%dd)" % e for e in escalate)),
            pause_point="A11"))
        add_question(
            pack, "A11",
            "SBI published no TT buying rate on %d specified date(s); the largest gap "
            "is %d days. How should these be converted?" % (len(escalate), worst),
            [{"label": "Carry forward last published rate", "description":
              "Standard practice and the toolkit default - use the most recent rate "
              "published on or before the specified date, disclosed in the working."},
             {"label": "I will supply the rates", "description":
              "Provide the SBI TT buying rates you want used for those dates."}])
    return converted


def main(argv):
    if arg(argv, "refresh"):
        cur = arg(argv, "currency", "USD")
        path, n = refresh(cur)
        rates = load_rates_csv(cur)
        emit({"status": "ok", "refreshed": os.path.relpath(path, DATA_DIR),
              "bytes": n, "usable_rows": len(rates),
              "coverage": [rates[0][0].isoformat(), rates[-1][0].isoformat()]}, EXIT_OK)

    mapping = load_config("rule115-specified-dates.json")
    policy = mapping["unpublished_rate_policy"]

    one_date = arg(argv, "date")
    if one_date not in (None, True):
        cur = arg(argv, "currency", "USD")
        head = arg(argv, "head", "dividend")
        rates = load_rates_csv(cur)
        anchor = parse_date(one_date, ("%Y-%m-%d",))
        if not anchor:
            fail("bad --date %r (want YYYY-MM-DD)" % one_date)
        fy = arg(argv, "fy", "%d-%02d" % (anchor.year, (anchor.year + 1) % 100))
        spec, clause = specified_date_for(head, anchor, fy, mapping)
        fx, kind = lookup(rates, spec, policy)
        if fx is None:
            missing("fx_rate", "no rate for %s (%s)" % (spec, kind))
        fx["rule"] = clause
        fx["pair"] = "%s/INR" % cur.upper()
        emit({"status": "ok", "head": head, "anchor_date": one_date,
              "lookup": kind, **fx}, EXIT_OK)

    out = require(argv, "taxpack", "fx_lookup.py --taxpack pack.json")
    pack = load_pack(out)
    currencies = {d.get("gross_fx", {}).get("currency", "USD")
                  for d in pack.get("foreign_income", {}).get("dividends", [])}
    currencies |= {l.get("gain_fx", {}).get("currency", "USD")
                   for l in pack.get("capital_gains", {}).get("lots", [])
                   if l.get("gain_fx")}
    currencies.discard("INR")
    if len(currencies) > 1:
        fail("multiple foreign currencies present: %s" % sorted(currencies),
             hint="Run --refresh for each and extend apply_fx to key rates by currency.")
    cur = (list(currencies) or ["USD"])[0]

    rates = load_rates_csv(cur)
    converted = apply_fx(pack, mapping, rates, policy)
    save_pack(pack, out, "fx_lookup.py",
              wrote=["foreign_income.*.gross_inr", "foreign_income.*.foreign_tax_inr",
                     "foreign_income.totals_by_country", "capital_gains.lots.*.gain_inr"],
              inputs=[os.path.basename(csv_path(cur))])

    carried = [c for c in converted if c[2] == "carried_forward"]
    emit({"status": "ok", "taxpack": out, "currency": cur,
          "conversions": len(converted),
          "exact_date_rates": len(converted) - len(carried),
          "carried_forward_rates": len(carried),
          "_carry_forward_note":
              "SBI does not publish on Sundays and most holidays. Each conversion "
              "records the date whose rate was actually used.",
          "detail": [{"head": h, "date": d, "lookup": k, "rate": r}
                     for h, d, k, r in converted],
          "findings": [f["id"] for f in pack.get("findings", [])]}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

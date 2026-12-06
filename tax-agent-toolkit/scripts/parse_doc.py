#!/usr/bin/env python3
"""Parse one tax document into the TaxPack.

    python3 parse_doc.py --file <path> --type form16|ais|26as|1042s|broker_txn|broker_gl \
                         --taxpack pack.json [--broker schwab]
    python3 parse_doc.py --taxpack pack.json --auto --dir <folder>   # parse everything inventoried

Design notes that matter for correctness:

* Indian payroll PDFs frequently emit label text and field values in different
  runs, so a value can appear pages away from its caption. Every field is looked
  up label-first, then positionally, and each result carries a confidence. A
  field that cannot be found is reported as missing - never defaulted to zero.
* Nothing here interprets. Conflicts between documents are recorded by
  reconcile.py; classification of gains happens in classify_cg.py. This script
  only reads.
"""

import csv
import io
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (add_finding, add_question, arg, emit, fail, finding,  # noqa: E402
                     in_fy, load_config, load_pack, missing, money, parse_date,
                     require, save_pack, sha256_file, src, to_num, EXIT_OK)
import extract_text  # noqa: E402

NUM = r"[-+]?[\d,]+(?:\.\d+)?"
# Indian tax forms print every amount with two decimals ("6737291.00", "0.00").
# Matching money-shaped numbers first is what stops a caption cross-reference
# being mistaken for a value: "under section 17(2) (as per Form No. 12BA...)"
# would otherwise yield 12, and "Total taxable income (9-11)" would yield 9.
MONEY = r"[-+]?[\d,]+\.\d{2}\b"


# --------------------------------------------------------------------------
# text helpers
# --------------------------------------------------------------------------

def get_text(path):
    ext = os.path.splitext(path)[1].lower()
    if ext in (".csv", ".txt", ".json"):
        with open(path, "r", encoding="utf-8", errors="replace") as fh:
            return fh.read(), [fh.name]
    for fn in (extract_text.via_pdfplumber, extract_text.via_pdfkit):
        pages = fn(path)
        if pages is not None:
            return "\n".join(p.get("text") or "" for p in pages), pages
    missing("text", "cannot extract text from %s" % os.path.basename(path),
            need=["pip install pdfplumber", "or run on macOS (PDFKit fallback)"])


def after_label(text, label_re, window=260, occurrence=0, money_only=True):
    """Value appearing after a label. Returns (value, confidence, snippet).

    Money-shaped numbers (two decimals) are preferred over bare integers, because
    the text between a caption and its value is full of statutory cross-references
    - "as per Form No. 12BA", "(9-11)", "[(3+1(e)-5]" - whose digits would
    otherwise be read as the amount.

    `window` is deliberately generous: in real Form 16 PDFs the value block is
    frequently flushed several caption lines later, or to the foot of the page.
    """
    found = 0
    for m in re.finditer(label_re, text, re.I):
        if found < occurrence:
            found += 1
            continue
        tail = text[m.end(): m.end() + window]
        nm = re.search(MONEY, tail)
        conf_floor = "high"
        if nm is None:
            if money_only:
                return None, None, None
            nm = re.search(NUM, tail)
            conf_floor = "low"  # bare integer: could be a cross-reference
        if nm is None:
            return None, None, None
        gap = nm.start()
        conf = "high" if gap <= 40 else ("medium" if gap <= 140 else "low")
        if conf_floor == "low":
            conf = "low"
        return to_num(nm.group(0)), conf, text[m.start(): m.end() + gap + len(nm.group(0))]
    return None, None, None


def field(text, key, label_re, file, locator, out, misses, window=260,
          occurrence=0, allow_zero=True, money_only=True):
    v, conf, _ = after_label(text, label_re, window, occurrence, money_only)
    if v is None or (not allow_zero and v == 0):
        misses.append(key)
        return None
    out[key] = money(v, "INR", source=src(file, locator), confidence=conf or "high")
    return v


# --------------------------------------------------------------------------
# Form 16 + 12BA
# --------------------------------------------------------------------------

SALARY_COMPONENTS = [
    "BASIC", "HRA", "HOUSE RENT ALLOWANCE", "TELEPHONE ALLOWANCE",
    "PROFESSIONAL MEMBERSHIP", "SPECIAL ALLOWANCE", "ANNUAL PERFORMANCE BONUS",
    "CONVEYANCE", "LTA", "MEDICAL", "EDUCATION ALLOWANCE", "FOOD COUPON",
    "PERFORMANCE BONUS", "JOINING BONUS", "RETENTION BONUS", "SHIFT ALLOWANCE",
]
# Fixed allowances that are fully taxable as paid, but are exempt when restructured
# as reimbursement against actual bills for official use. Surfaced for planning,
# never acted on automatically.
RESTRUCTURABLE = {"TELEPHONE ALLOWANCE", "PROFESSIONAL MEMBERSHIP", "MEDICAL",
                  "EDUCATION ALLOWANCE", "FOOD COUPON"}


def parse_form16(text, file, pack):
    sal, misses = {}, []
    f = lambda k, rx, loc, **kw: field(text, k, rx, file, loc, sal, misses, **kw)  # noqa: E731

    f("gross_17_1", r"Salary as per provisions contained in section\s*17\s*\(1\)",
      "Part B item 1(a)")
    f("perquisites_17_2", r"Value of perquisites under section\s*17\s*\(2\)",
      "Part B item 1(b)", window=400)
    f("profits_in_lieu_17_3", r"Profits in lieu of salary under section\s*17\s*\(3\)",
      "Part B item 1(c)", window=400)
    f("gross_salary", r"\(d\)\s*Total", "Part B item 1(d)")

    # s.10 exemptions: sum the individual sub-items rather than reading the "total"
    # caption. Each sub-item sits immediately beside its value, whereas the total's
    # value is flushed to a value block further down the page where it cannot be
    # distinguished from its neighbours.
    S10_ITEMS = [
        (r"Travel concession or assistance under section 10\s*\(5\)", "2(a) s.10(5)"),
        (r"Death-cum-retirement gratuity under section 10\s*\(10\)", "2(b) s.10(10)"),
        (r"Commuted value of pension under section 10\s*\(10A\)", "2(c) s.10(10A)"),
        (r"leave salary encashment under section 10\s*\(?\s*\n?\s*\(?10AA\)", "2(d) s.10(10AA)"),
        (r"House rent allowance under section 10\s*\(13A\)", "2(e) s.10(13A)"),
        (r"Other special allowances under section 10\s*\(14\)", "2(f) s.10(14)"),
        (r"Total amount of any other exemption under section 10", "2(h) other"),
    ]
    s10_total, s10_found, s10_parts = 0.0, 0, []
    for rx, loc in S10_ITEMS:
        v, _, _ = after_label(text, rx, window=90)
        if v is not None:
            s10_total += v
            s10_found += 1
            if v:
                s10_parts.append(loc)
    if s10_found >= 4:
        sal["exempt_section_10"] = money(
            s10_total, "INR", source=src(file, "Part B items 2(a)-2(h)"),
            confidence="high" if s10_found == len(S10_ITEMS) else "medium",
            note=("sum of %d sub-items%s" % (s10_found,
                  ("; non-zero: " + ", ".join(s10_parts)) if s10_parts else "; all nil")))
    else:
        misses.append("exempt_section_10")
    f("standard_deduction", r"Standard deduction under section\s*16\s*\(ia\)",
      "Part B item 4(a)")
    f("professional_tax", r"Tax on employment under section\s*16\s*\(iii\)",
      "Part B item 4(c)")

    # Item 6 is derived, not scraped. Its caption "[(3+1(e)-5]" is followed in the
    # text stream by the item-7 sub-captions and their zeros, while the real value
    # sits in a value block further down the page - so a positional read is
    # unreliable here. The arithmetic is exact and its provenance is the operands.
    if sal.get("gross_salary") is not None and sal.get("standard_deduction") is not None:
        val = (sal["gross_salary"]["value"]
               - (sal.get("exempt_section_10") or {}).get("value", 0.0)
               - sal["standard_deduction"]["value"]
               - (sal.get("professional_tax") or {}).get("value", 0.0))
        sal["income_from_salaries"] = money(
            val, "INR",
            derived_from=["salary.gross_salary", "salary.exempt_section_10",
                          "salary.standard_deduction", "salary.professional_tax"],
            note="s.17 gross less s.10 exemptions and s.16 deductions (Form 16 item 6).")
    else:
        misses.append("income_from_salaries")

    m = re.search(r"Employee Name\s+(.+)", text)
    if m:
        pack.setdefault("taxpayer", {})["name"] = m.group(1).strip()

    emp = re.search(r"^(.*?(?:PRIVATE LIMITED|LIMITED|LLP|INC\.?|CORPORATION))\s*$",
                    text, re.M | re.I)
    if emp:
        sal["employer_name"] = emp.group(1).strip()
    tan = re.search(r"\b([A-Z]{4}\d{5}[A-Z])\b", text)
    if tan:
        sal["employer_tan"] = tan.group(1)

    # Salary annexure: captions on one line, values on the lines that follow.
    comps = []
    labels = [c for c in SALARY_COMPONENTS if re.search(re.escape(c), text, re.I)]
    ann = re.search(r"Salary as per provisions contained in Sec\s*17\s*\(1\)(.{0,1400})",
                    text, re.I | re.S)
    if ann and labels:
        block = ann.group(1)
        nums = [to_num(x) for x in re.findall(NUM, block)]
        nums = [n for n in nums if n is not None and n > 0]
        present = []
        for c in SALARY_COMPONENTS:
            m = re.search(re.escape(c), block, re.I)
            if m:
                present.append((m.start(), c))
        present.sort()
        # Longer captions subsume shorter ones (HRA inside HOUSE RENT ALLOWANCE).
        dedup = []
        for pos, c in present:
            if not any(c != o and c in o for _, o in present):
                dedup.append((pos, c))
        if len(nums) >= len(dedup) and dedup:
            for (pos, c), val in zip(dedup, nums[:len(dedup)]):
                comps.append({
                    "name": c,
                    "amount": money(val, "INR",
                                    source=src(file, "Annexure to Form 16 - %s" % c),
                                    confidence="medium"),
                    "restructurable": c in RESTRUCTURABLE,
                })
    if comps:
        sal["components"] = comps

    # Form 12BA perquisite lines.
    perq = []
    for m in re.finditer(r"^\s*(\d{1,2})\s+(.{3,90}?)\s+(" + NUM + r")\s+(" + NUM +
                         r")\s+(" + NUM + r")\s*$", text, re.M):
        amt = to_num(m.group(5))
        if amt and amt > 0:
            perq.append({"form12ba_sl_no": int(m.group(1)),
                         "nature": m.group(2).strip(),
                         "amount": money(amt, "INR",
                                         source=src(file, "Form 12BA S.No.%s" % m.group(1)))})
    if perq:
        sal["perquisite_breakup"] = perq

    pack.setdefault("salary", {}).update(sal)

    # Employer's TDS regime - recorded as context only. It never sets the election.
    opt = re.search(r"opting out of taxation u/s\s*115BAC\(1A\)\?\s*(Yes|No)", text, re.I)
    if opt:
        employer_regime = "old" if opt.group(1).lower() == "yes" else "new"
        pack["salary"]["employer_tds_regime"] = employer_regime
        pack["salary"]["_employer_regime_note"] = (
            "Regime the EMPLOYER used for TDS. Not the election: a salaried "
            "taxpayer re-chooses in the return under s.115BAC(6). See pause point A2.")

    tds = None
    m = re.search(r"Total\s*\(Rs\.\)\s*(" + NUM + r")\s+(" + NUM + r")\s+(" + NUM + r")", text)
    if m:
        tds = to_num(m.group(2))
    if tds is None:
        v, _, _ = after_label(text, r"Net tax payable", 120)
        tds = v
    if tds is not None:
        pack.setdefault("taxes_paid", {})["tds_salary"] = money(
            tds, "INR", source=src(file, "Part A - Total tax deducted"))
    else:
        misses.append("tds_salary")

    # Reference figures for the control check in compute_tax.py.
    ref = {}
    for k, rx, loc in (("tax_on_total_income", r"Tax on total income", "Part B item 13"),
                       ("surcharge", r"Surcharge, wherever applicable", "Part B item 15"),
                       ("cess", r"Health and education cess", "Part B item 16"),
                       ("total_taxable_income", r"Total taxable income", "Part B item 12"),
                       ("net_tax_payable", r"Net tax payable", "Part B item 21")):
        v, conf, _ = after_label(text, rx, 200)
        if v is not None:
            ref[k] = money(v, "INR", source=src(file, loc), confidence=conf or "high")
    if ref:
        pack["salary"]["form16_reported"] = ref
        pack["salary"]["_form16_reported_note"] = (
            "As certified by the employer. compute_tax.py re-derives these from "
            "first principles as a control - agreement within s.288A/288B rounding "
            "validates the engine against a signed document.")

    return misses


# --------------------------------------------------------------------------
# AIS
# --------------------------------------------------------------------------

def parse_ais(text, file, pack):
    misses = []
    tx = pack.setdefault("taxpayer", {})
    m = re.search(r"Date of Birth.{0,80}?(\d{2}/\d{2}/\d{4})", text, re.S)
    if m and not tx.get("date_of_birth"):
        d = parse_date(m.group(1), ("%d/%m/%Y",))
        if d:
            tx["date_of_birth"] = d.isoformat()
    m = re.search(r"Name of Assessee\s*\n?.*?\n\s*[A-Z]{5}\d{4}[A-Z]\s+\S+\s+\S+\s+\S+\s+(.+)",
                  text)
    if m and not tx.get("name"):
        tx["name"] = m.group(1).strip()

    os_block = pack.setdefault("other_sources", {})
    interest, dividends = [], []

    for m in re.finditer(
            r"SFT-016\(SB\)\s+Interest income \(SFT-016\)\s*[–-]\s*Savings\s+(.+?)\s+"
            r"\((?:[A-Z0-9.]+)\)\s+\d+\s+(" + NUM + r")", text):
        interest.append({
            "payer": m.group(1).strip(),
            "amount": money(to_num(m.group(2)), "INR",
                            source=src(file, "AIS Part B2 SFT-016(SB) - %s" % m.group(1).strip()))})

    for m in re.finditer(
            r"SFT-015\s+Dividend income \(SFT-015\)\s+(.+?)\s+\((?:[A-Z0-9.]+)\)\s+\d+\s+(" +
            NUM + r")", text):
        dividends.append({
            "payer": m.group(1).strip(),
            "amount": money(to_num(m.group(2)), "INR",
                            source=src(file, "AIS Part B2 SFT-015 - %s" % m.group(1).strip()))})

    if interest:
        os_block["bank_interest"] = interest
    if dividends:
        os_block["dividend_india"] = dividends
    if not interest and not dividends:
        misses.append("other_sources")

    m = re.search(r"TDS-192\s+Salary received \(Section 192\)\s+.+?\s+\d+\s+(" + NUM + r")", text)
    if m:
        pack.setdefault("_ais", {})["salary_reported"] = money(
            to_num(m.group(1)), "INR", source=src(file, "AIS Part B1 TDS-192"))

    m = re.search(r"TDS-Ann\.II-SAL.+?\s(" + NUM + r")\s+(" + NUM + r")\s+(" + NUM +
                  r")\s+(" + NUM + r")\s+Active", text, re.S)
    if m:
        pack.setdefault("_ais", {})["annexure_ii"] = {
            "gross_17_1": money(to_num(m.group(1)), "INR", source=src(file, "AIS Part B7")),
            "perquisites_17_2": money(to_num(m.group(2)), "INR", source=src(file, "AIS Part B7")),
            "gross_salary": money(to_num(m.group(4)), "INR", source=src(file, "AIS Part B7")),
        }

    # Quarter-wise TDS, used to cross-check Form 16 Part A.
    quarters = []
    for m in re.finditer(r"Q([1-4])\((?:\w+-\w+)\)\s+(\d{2}/\d{2}/\d{4})\s+(" + NUM +
                         r")\s+(" + NUM + r")\s+(" + NUM + r")\s+Active", text):
        quarters.append({"quarter": "Q" + m.group(1), "date": m.group(2),
                         "paid": to_num(m.group(3)), "tds": to_num(m.group(4))})
    if quarters:
        pack.setdefault("_ais", {})["tds_rows"] = quarters
        total = sum(q["tds"] for q in quarters)
        pack["_ais"]["tds_total"] = money(
            total, "INR", source=src(file, "AIS Part B1 - sum of %d rows" % len(quarters)))

    # Part B3 - challans. Only the current FY counts as taxes paid for this return.
    fy = pack.get("financial_year")
    paid_this_fy, paid_other = [], []
    for m in re.finditer(r"(\d{4}-\d{2})\s+Income Tax\s*\(Other than\s*Companies\)\s+"
                         r"(Self\s*Assessment|Advance\s*Tax)\s+(" + NUM + r")\s+(" + NUM +
                         r")\s+(" + NUM + r")\s+(" + NUM + r")\s+(" + NUM + r")\s+"
                         r"(\d{7})\s+(\d{2}/\d{2}/\d{4})\s+(\d+)", text, re.I):
        rec = {"fy": m.group(1), "kind": re.sub(r"\s+", "_", m.group(2).lower()),
               "amount": to_num(m.group(7)), "bsr_code": m.group(8),
               "date": m.group(9), "challan": m.group(10)}
        (paid_this_fy if rec["fy"] == fy else paid_other).append(rec)

    tp = pack.setdefault("taxes_paid", {})
    for rec in paid_this_fy:
        key = "advance_tax" if rec["kind"] == "advance_tax" else "self_assessment_tax"
        tp.setdefault(key, []).append({
            "date": rec["date"], "bsr_code": rec["bsr_code"], "challan": rec["challan"],
            "amount": money(rec["amount"], "INR",
                            source=src(file, "AIS Part B3 challan %s" % rec["challan"]))})
    if paid_other:
        pack.setdefault("_ais", {})["challans_other_years"] = paid_other
    if not paid_this_fy:
        add_finding(pack, finding(
            "GAP-ADVANCE-TAX", "info",
            "No advance or self-assessment tax recorded for FY %s" % fy,
            detail="AIS Part B3 shows no challan for this year%s. If nothing was "
                   "paid, s.234B and s.234C interest arise on any shortfall and "
                   "are part of the final amount."
                   % (" (challans exist for %s)" % ", ".join(sorted({r["fy"] for r in paid_other}))
                      if paid_other else ""),
            pause_point=None))
    return misses


# --------------------------------------------------------------------------
# Form 26AS
# --------------------------------------------------------------------------

def parse_26as(text, file, pack):
    misses = []
    total = None
    m = re.search(r"Total\s*\(Rs\.\)?\s*(" + NUM + r")\s+(" + NUM + r")", text)
    if m:
        total = to_num(m.group(2))
    if total is None:
        for m in re.finditer(r"Amount of tax deducted[^\d]{0,80}(" + NUM + r")", text, re.I):
            total = to_num(m.group(1))
            break
    if total is not None:
        pack.setdefault("_26as", {})["tds_total"] = money(
            total, "INR", source=src(file, "26AS Part A total tax deducted"))
    else:
        misses.append("26as_tds_total")
    return misses


# --------------------------------------------------------------------------
# Form 1042-S
# --------------------------------------------------------------------------

def parse_1042s(text, file, pack):
    misses = []
    rec = {}

    def box(key, rx, cast=to_num):
        m = re.search(rx, text, re.I | re.S)
        if m:
            rec[key] = cast(m.group(1))
            return True
        return False

    box("income_code", r"1\s*Income\s*\n?\s*code\s*\n?\s*(\d{2})", lambda s: s)
    if "income_code" not in rec:
        box("income_code", r"code\s*\n?\s*(\d{2})\s*\n?\s*2\s*Gross income", lambda s: s)
    box("gross_income", r"2\s*Gross income\s*(" + NUM + r")")
    if "gross_income" not in rec:
        box("gross_income", r"Gross income\s*\d{2}\s*(" + NUM + r")")
    box("tax_rate", r"3b\s*Tax rate\s*\.?\s*(" + NUM + r")")
    box("federal_tax_withheld", r"7a\s*Federal tax withheld\s*(" + NUM + r")")
    # "(combine boxes 7a, 8, and 9)" sits between the caption and the value, so
    # match a money-shaped number rather than the first digit encountered.
    box("total_withholding_credit",
        r"10\s*Total withholding credit.{0,120}?(" + MONEY + r")")
    box("tax_year", r"Form 1042-S \((\d{4})\)", lambda s: s)
    m = re.search(r"13i\s*Recipient.{0,40}?tax identification\s*\n?\s*number, if any\s*\n?\s*"
                  r"([A-Z]{5}\d{4}[A-Z])", text, re.I | re.S)
    if m:
        rec["recipient_ftin"] = m.group(1)
    m = re.search(r"12d\s*Withholding agent.{0,20}name\s*\n?\s*(.+)", text, re.I)
    if m:
        rec["withholding_agent"] = m.group(1).strip()

    if rec.get("gross_income") is None:
        misses.append("1042s_gross_income")

    rec["_coverage_note"] = (
        "Form 1042-S covers a CALENDAR year. An Indian FY spans two of them, so "
        "this certificate alone cannot evidence the Jan-Mar quarter - see pause point A10.")
    rec["_source"] = src(file, "Form 1042-S")
    pack.setdefault("_1042s", []).append(rec)

    if rec.get("tax_rate") is not None:
        dtaa = load_config("dtaa.json")
        cap = (dtaa["countries"]["US"]["articles"]["dividend"]["max_rate_portfolio"]) * 100
        if rec["tax_rate"] > cap + 0.01:
            add_finding(pack, finding(
                "DTAA-RATE-EXCESS", "material",
                "US withheld at %.2f%% against a treaty ceiling of %.0f%%"
                % (rec["tax_rate"], cap),
                detail="Article 10 caps portfolio dividend withholding at %.0f%%. "
                       "Withholding above that is usually a missing or expired "
                       "Form W-8BEN. The excess is NOT creditable in India under "
                       "Rule 128 - it must be reclaimed from the IRS." % cap,
                pause_point=None))
    return misses


# --------------------------------------------------------------------------
# Broker transactions
# --------------------------------------------------------------------------

def parse_broker_txn(text, file, pack, profile):
    misses = []
    prof = profile["transactions_csv"]
    rows = list(csv.DictReader(io.StringIO(text)))
    if not rows:
        missing("broker_txn", "no rows in %s" % os.path.basename(file), need=["a broker CSV export"])

    date_re = re.compile(prof["date_cleanup_regex"])
    asof_re = re.compile(prof["as_of_regex"])
    amap = prof["action_map"]
    fy = pack.get("financial_year")

    parsed = []
    for i, r in enumerate(rows, 2):
        raw_date = (r.get(prof["date_field"]) or "").strip()
        m = date_re.match(raw_date)
        posting = parse_date(m.group(1), ("%m/%d/%Y",)) if m else parse_date(raw_date, ("%m/%d/%Y",))
        am = asof_re.search(raw_date)
        trade = parse_date(am.group(1), ("%m/%d/%Y",)) if am else posting
        if posting is None:
            continue
        parsed.append({
            "row": i, "posting_date": posting, "trade_date": trade,
            "action": amap.get((r.get("Action") or "").strip(), "other"),
            "raw_action": (r.get("Action") or "").strip(),
            "symbol": (r.get("Symbol") or "").strip(),
            "description": (r.get("Description") or "").strip(),
            "quantity": to_num(r.get("Quantity")),
            "price": to_num(r.get("Price")),
            "amount": to_num(r.get("Amount")),
        })

    in_year = [p for p in parsed if in_fy(p["trade_date"], fy)]

    # Pair each dividend with the same-date withholding line on the same symbol.
    divs = [p for p in in_year if p["action"] == "dividend"]
    whs = [p for p in in_year if p["action"] == "foreign_tax_withheld"]
    fi = pack.setdefault("foreign_income", {})
    out_divs = []
    for d in divs:
        match = next((w for w in whs if w["posting_date"] == d["posting_date"]
                      and w["symbol"] == d["symbol"]), None)
        gross = d["amount"]
        tax = abs(match["amount"]) if match and match["amount"] else 0.0
        entry = {
            "date_paid": d["posting_date"].isoformat(),
            "country": profile.get("country", "US"),
            "symbol": d["symbol"],
            "gross_fx": money(gross, "USD",
                              source=src(file, "row %d (%s)" % (d["row"], d["raw_action"]))),
        }
        if match:
            entry["foreign_tax_fx"] = money(
                tax, "USD", source=src(file, "row %d (NRA Tax Adj)" % match["row"]))
            entry["withholding_rate"] = round(tax / gross, 6) if gross else None
        else:
            entry["_no_withholding_line"] = True
        out_divs.append(entry)
    if out_divs:
        fi["dividends"] = sorted(out_divs, key=lambda x: x["date_paid"])

    # Sales -> capital-gains lots. Cost basis comes from the realized G/L
    # statement, not from here; classify_cg.py decides the term.
    lots = []
    for p in in_year:
        if p["action"] != "sale":
            continue
        lots.append({
            "symbol": p["symbol"], "description": p["description"],
            "asset_class": "foreign_listed_shares",
            "quantity": abs(p["quantity"] or 0),
            "date_acquired": None,
            "date_sold": p["trade_date"].isoformat(),
            "proceeds_fx": money(p["amount"], "USD",
                                 source=src(file, "row %d (Sell)" % p["row"])),
            "_basis_pending": True,
        })
    if lots:
        cg = pack.setdefault("capital_gains", {})
        existing = {(l.get("symbol"), l.get("date_sold"), l.get("quantity"))
                    for l in cg.get("lots", [])}
        cg.setdefault("lots", [])
        for l in lots:
            if (l["symbol"], l["date_sold"], l["quantity"]) not in existing:
                cg["lots"].append(l)

    # A9 - unlabelled cash arriving with an account transfer.
    fl = prof.get("flags", {}).get("unlabelled_cash_on_transfer")
    if fl:
        odd = [p for p in in_year if p["action"] == "transfer"
               and not p["symbol"] and p["amount"]]
        if odd:
            total = sum(p["amount"] for p in odd)
            add_finding(pack, finding(
                "A9", "material",
                "$%.2f of unlabelled cash arrived with %d account transfer(s)"
                % (total, len(odd)),
                detail="Rows %s. A cash amount moving with an account transfer may "
                       "be residual cash (not income) or accumulated dividends "
                       "(taxable Other Sources). The export does not distinguish them."
                       % ", ".join(str(p["row"]) for p in odd),
                pause_point="A9"))
            add_question(
                pack, "A9",
                "$%.2f of cash arrived with an account transfer and is unlabelled. "
                "What is it?" % total,
                [{"label": "Residual cash / return of capital", "description":
                  "Not income - excluded from the computation."},
                 {"label": "Accumulated dividends", "description":
                  "Taxable under Other Sources; I will need the gross and any "
                  "foreign tax withheld."},
                 {"label": "Not sure", "description":
                  "Leave it out of the total and disclose it as an open item."}])

    # Shares transferred in were held elsewhere earlier in the year.
    incoming = [p for p in in_year if p["action"] == "transfer" and p["symbol"]
                and (p["quantity"] or 0) > 0]
    if incoming:
        qty = sum(p["quantity"] for p in incoming)
        add_finding(pack, finding(
            "GAP-PRIOR-CUSTODIAN", "disclosable",
            "%g shares transferred in - income at the prior custodian is not in this file"
            % qty,
            detail="Securities moved into this account during the year, so they sat "
                   "with another custodian earlier in the FY. Any dividend paid on "
                   "them before the transfer, and its withholding, is on a statement "
                   "not present here. Note this is distinct from the RSU vesting "
                   "perquisite, which is salary and already in Form 16.",
            pause_point=None))

    pack.setdefault("_broker", {})["transactions"] = {
        "file": os.path.basename(file), "rows_total": len(parsed),
        "rows_in_fy": len(in_year),
        "date_range": [min(p["trade_date"] for p in parsed).isoformat(),
                       max(p["trade_date"] for p in parsed).isoformat()] if parsed else None,
    }
    return misses


def parse_broker_gl(text, file, pack, profile):
    misses = []
    prof = profile["realized_gain_loss_pdf"]
    row_re = re.compile(prof["row_regex"], re.M)
    rows = []
    for m in row_re.finditer(text):
        g = m.groupdict()
        acq, sold = parse_date(g["acquired"], ("%m/%d/%y",)), parse_date(g["sold"], ("%m/%d/%y",))
        if not sold:
            continue
        proceeds, basis = to_num(g["proceeds"]), to_num(g["basis"])
        rows.append({"desc": g["desc"].strip(), "qty": to_num(g["qty"]),
                     "acquired": acq, "sold": sold,
                     "proceeds": proceeds, "basis": basis})
    if not rows:
        misses.append("broker_gl_rows")
        return misses

    fy = pack.get("financial_year")
    cg = pack.setdefault("capital_gains", {})
    cg.setdefault("lots", [])
    matched = 0
    for r in rows:
        if not in_fy(r["sold"], fy):
            continue
        gain = r["proceeds"] - r["basis"]
        target = None
        # Match on PROCEEDS first. The gain/loss statement and the transaction
        # ledger disagree on dates - Schwab reports the trade date in one and the
        # posting date in the other (06/15 vs 06/18 for the same sale) - but the
        # proceeds figure is identical and effectively unique.
        for l in cg["lots"]:
            if not l.get("_basis_pending"):
                continue
            p = l.get("proceeds_fx", {}).get("value")
            if p is not None and abs(p - r["proceeds"]) < 0.005:
                target = l
                break
        if target is None:  # fall back to quantity + a nearby date
            for l in cg["lots"]:
                if not l.get("_basis_pending"):
                    continue
                ls = parse_date(l.get("date_sold") or "")
                if (ls and abs((ls - r["sold"]).days) <= 7
                        and abs((l.get("quantity") or 0) - (r["qty"] or 0)) < 1e-6):
                    target = l
                    break
        if target is not None:
            # Ledger dates are authoritative for Rule 115; keep them.
            target["description"] = r["desc"]
        if target is None:
            target = {"description": r["desc"], "asset_class": "foreign_listed_shares",
                      "quantity": r["qty"], "date_sold": r["sold"].isoformat()}
            cg["lots"].append(target)
        target["date_acquired"] = r["acquired"].isoformat() if r["acquired"] else None
        target["cost_fx"] = money(r["basis"], "USD",
                                  source=src(file, "Realized Gain/(Loss) - %s %g sh"
                                             % (r["desc"], r["qty"])))
        target["gain_fx"] = money(gain, "USD",
                                  derived_from=["proceeds_fx", "cost_fx"])
        target.pop("_basis_pending", None)
        matched += 1

    still_pending = [l for l in cg["lots"] if l.get("_basis_pending")]
    if still_pending:
        add_finding(pack, finding(
            "GAP-COSTBASIS", "material",
            "%d sale(s) in the FY have no cost basis" % len(still_pending),
            detail="The realized gain/loss statement covers a CALENDAR year, so "
                   "sales in the Jan-Mar quarter of the Indian FY fall outside it "
                   "and their basis is unavailable until the next year's statement "
                   "(~February). Affected: %s. Do not assume a nil gain."
                   % ", ".join("%s %s" % (l.get("symbol") or l.get("description"),
                                          l.get("date_sold")) for l in still_pending),
            pause_point="A4",
            affects=[l.get("date_sold") for l in still_pending]))

    pack.setdefault("_broker", {})["realized_gl"] = {
        "file": os.path.basename(file), "rows": len(rows), "matched_in_fy": matched,
        "_us_term_ignored": prof.get("us_holding_period_is_not_indian", True),
    }
    return misses


# --------------------------------------------------------------------------

def parse_challan(text, file, pack):
    """Direct tax challan (ITNS 280) - advance or self-assessment tax actually paid.

    Records the tax/interest split, because a challan paying only the tax head
    while s.234B/234C interest is due leaves a live shortfall that neither the
    challan nor Form 16 will reveal.
    """
    misses = []
    g = lambda rx: (re.search(rx, text, re.I).group(1).strip()  # noqa: E731
                    if re.search(rx, text, re.I) else None)

    ay = g(r"Assessment Year\s*:\s*(\d{4}-\d{2})")
    minor = g(r"Minor Head\s*:\s*(.+?)\s*\(")
    amount = to_num(g(r"Amount \(in Rs\.\)\s*:\s*₹?\s*(" + NUM + r")"))
    cin = g(r"CIN\s*:\s*(\S+)")
    bsr = g(r"BSR code\s*:\s*(\d+)")
    challan_no = g(r"Challan No\s*:\s*(\d+)")
    dt = parse_date(g(r"Date of Deposit\s*:\s*(\d{2}-\w{3}-\d{4})") or "", ("%d-%b-%Y",))

    breakup = {}
    for key, rx in (("tax", r"^A\s+Tax\s+₹?\s*(" + NUM + r")"),
                    ("surcharge", r"^B\s+Surcharge\s+₹?\s*(" + NUM + r")"),
                    ("cess", r"^C\s+Cess\s+₹?\s*(" + NUM + r")"),
                    ("interest", r"^D\s+Interest\s+₹?\s*(" + NUM + r")"),
                    ("penalty", r"^E\s+Penalty\s+₹?\s*(" + NUM + r")"),
                    ("others", r"^F\s+Others\s+₹?\s*(" + NUM + r")")):
        m = re.search(rx, text, re.I | re.M)
        if m:
            breakup[key] = to_num(m.group(1))

    if amount is None:
        misses.append("challan_amount")
        return misses

    if ay and ay != pack.get("assessment_year"):
        add_finding(pack, finding(
            "CHALLAN-WRONG-AY", "material",
            "Challan %s is tagged AY %s, not AY %s" % (cin or challan_no, ay,
                                                       pack.get("assessment_year")),
            detail="A challan credited to the wrong assessment year will not offset "
                   "this year's liability until it is corrected.",
            pause_point=None))
        pack.setdefault("_challans_other_years", []).append(
            {"ay": ay, "amount": amount, "cin": cin})
        return misses

    kind = "advance_tax" if minor and "advance" in minor.lower() else "self_assessment_tax"
    rec = {"date": dt.isoformat() if dt else None, "bsr_code": bsr,
           "challan": challan_no, "cin": cin,
           "amount": money(amount, "INR",
                           source=src(file, "Challan Receipt - Amount (CIN %s)" % cin))}
    if breakup:
        rec["breakup"] = breakup
    pack.setdefault("taxes_paid", {}).setdefault(kind, []).append(rec)

    if breakup.get("interest") == 0 and amount > 0:
        add_finding(pack, finding(
            "CHALLAN-NO-INTEREST", "material",
            "Challan %s pays tax of Rs %s with nil interest" % (cin or challan_no,
                                                                format(int(amount), ",")),
            detail="The challan allocates the whole amount to the tax head and nothing "
                   "to interest. Where advance tax was not paid, s.234B and s.234C "
                   "interest is due in addition. Compare against the computed interest "
                   "and pay any balance before filing, or the return will show a shortfall.",
            pause_point=None))
    return misses


PARSERS = {"form16": parse_form16, "form12ba": parse_form16, "ais": parse_ais,
           "26as": parse_26as, "1042s": parse_1042s, "challan": parse_challan,
           "broker_txn": parse_broker_txn, "broker_gl": parse_broker_gl}

# Lower runs first. Dependencies, not preferences: broker_txn creates the sale
# lots that broker_gl attaches cost basis to, and form16 seeds the taxpayer
# identity that later parsers read.
PARSE_ORDER = {"form16": 10, "form12ba": 11, "ais": 20, "26as": 21,
               "challan": 25, "broker_txn": 30, "broker_gl": 31, "1042s": 40}


def parse_one(path, kind, pack, profile):
    text, _ = get_text(path)
    fn = PARSERS.get(kind)
    if fn is None:
        fail("no parser for type %r" % kind, known=sorted(PARSERS))
    if kind in ("broker_txn", "broker_gl"):
        return fn(text, path, pack, profile)
    return fn(text, path, pack)


def main(argv):
    out = require(argv, "taxpack", "parse_doc.py --taxpack pack.json (--file F --type T | --auto --dir D)")
    pack = load_pack(out)
    broker = arg(argv, "broker", "schwab")
    profile = load_config(os.path.join("broker-profiles", "%s.json" % broker))

    jobs = []
    if arg(argv, "auto"):
        d = require(argv, "dir", "parse_doc.py --auto --dir <folder> --taxpack pack.json")
        for rec in pack.get("documents", []):
            if rec.get("excluded") or rec["detected_type"] in (
                    "unknown", "itr_ack", "tis", "computation_sheet", "broker_positions"):
                continue
            if rec.get("owner_match") == "other":
                continue  # resolution belongs to pause point A3, not to this script
            jobs.append((os.path.join(d, rec["file"]), rec["detected_type"], rec))
        # Order by document type, not filename. broker_txn must precede broker_gl:
        # the ledger creates the sale lots and the gain/loss statement attaches cost
        # basis to them. Reversed, the basis rows create duplicate lots instead of
        # merging - a bug that only shows up when filenames happen to sort the other
        # way round.
        jobs.sort(key=lambda j: PARSE_ORDER.get(j[1], 50))
    else:
        path = require(argv, "file", "parse_doc.py --file <path> --type <type> --taxpack pack.json")
        kind = require(argv, "type", "parse_doc.py --file <path> --type <type> --taxpack pack.json")
        rec = next((r for r in pack.get("documents", [])
                    if r["file"] == os.path.basename(path)), None)
        jobs.append((path, kind, rec))

    results = []
    for path, kind, rec in jobs:
        if not os.path.exists(path):
            results.append({"file": os.path.basename(path), "type": kind,
                            "status": "failed", "why": "file not found"})
            continue
        misses = parse_one(path, kind, pack, profile) or []
        status = "parsed" if not misses else "partial"
        if rec is not None:
            rec["parse_status"] = status
            if misses:
                rec["missing_fields"] = misses
        results.append({"file": os.path.basename(path), "type": kind,
                        "status": status, "missing_fields": misses,
                        "sha256": sha256_file(path)})

    partial = [r for r in results if r["status"] == "partial"]
    if partial:
        add_finding(pack, finding(
            "GAP-PARSE-PARTIAL", "material",
            "%d document(s) parsed with missing fields" % len(partial),
            detail="; ".join("%s: %s" % (r["file"], ", ".join(r["missing_fields"]))
                             for r in partial) +
                   ". Payroll PDF layouts vary; confirm these against the document "
                   "before relying on the computation.",
            pause_point=None, affects=[r["file"] for r in partial]))

    save_pack(pack, out, "parse_doc.py",
              wrote=["salary", "other_sources", "foreign_income", "capital_gains",
                     "taxes_paid"],
              inputs=[r["file"] for r in results])

    emit({"status": "ok", "taxpack": out, "parsed": results,
          "findings": [f["id"] for f in pack.get("findings", [])],
          "pending_questions": [q["id"] for q in pack.get("pending_questions", [])]}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

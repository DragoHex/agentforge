#!/usr/bin/env python3
"""Inventory a folder of tax documents and start (or refresh) a TaxPack.

    python3 inventory.py --dir <folder> --ay 2026-27 --taxpack out.json [--pan ABCDE1234F]

Per file: sha256, type sniff from content, PAN detection, AY detection.
Then two checks that scripts can make but must not resolve:

  * A1 - a document's AY differs from the requested AY.
  * A3 - a document's PAN differs from the primary PAN. A stranger's AIS sitting
         in the folder is a real and easy mistake; excluding it silently would be
         worse than asking.

Idempotent: re-running rebuilds the document list from disk and preserves any
answers already recorded.
"""

import os
import re
import sys
from collections import Counter

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (AY_RE, FY_RE, PAN_RE, add_finding, add_question, arg,  # noqa: E402
                     emit, fail, finding, fy_to_ay, load_pack, load_rates,
                     new_pack, require, save_pack, sha256_file, EXIT_OK)
import extract_text  # noqa: E402

# Ordered: first match wins. Form 16 precedes Form 12BA deliberately - a Form 16
# package normally carries 12BA as an annexure, so the 12BA marker alone must not
# capture the whole document.
TYPE_SIGNATURES = [
    ("challan",          [r"Challan Receipt", r"ITNS No\.?\s*:\s*280", r"CIN\s*:"]),
    ("form16",           [r"FORM\s*NO\.?\s*16\b", r"Certificate under [Ss]ection 203"]),
    ("form12ba",         [r"FORM\s*No\.?\s*12BA", r"particulars of perquisites"]),
    ("ais",              [r"Annual Information Statement", r"Part B1-Information"]),
    ("tis",              [r"Taxpayer Information Summary"]),
    ("26as",             [r"Form\s*26AS", r"Annual Tax Statement"]),
    ("1042s",            [r"Form\s*1042-S", r"Foreign Person.{0,5}s U\.S\. Source Income"]),
    ("itr_ack",          [r"Indian Income Tax Return Acknowledgement", r"ITR-V"]),
    ("computation_sheet", [r"Computation of (?:Total )?Income", r"Statement of Income"]),
    ("broker_gl",        [r"Realized Gain or \(Loss\)", r"YEAR-END SUMMARY"]),
    ("broker_positions", [r"Positions for account", r"Mkt Val \(Market Value\)"]),
    ("broker_txn",       [r'"?Date"?,"?Action"?,"?Symbol"?', r"NRA Tax Adj"]),
]

# Reference/acknowledgement documents - never a source of income figures.
NON_INCOME_TYPES = {"itr_ack", "tis", "computation_sheet", "broker_positions"}

# 4th character of a PAN encodes holder type: P=Individual, C=Company, H=HUF,
# F=Firm, A=AOP, T=Trust, B=BOI, L=Local authority, J=Artificial juridical, G=Govt.
PAN_INDIVIDUAL = "P"


def sniff_type(text):
    for kind, patterns in TYPE_SIGNATURES:
        for p in patterns:
            if re.search(p, text, re.I):
                return kind
    return "unknown"


def detect_ay(text, kind):
    m = AY_RE.search(text)
    if m:
        a, b = m.group(1), m.group(2)
        return "%s-%s" % (a, b[-2:])
    m = FY_RE.search(text)
    if m:
        a, b = m.group(1), m.group(2)
        return fy_to_ay("%s-%s" % (a, b[-2:]))
    return None


def detect_pan(text):
    """Identify the assessee's PAN among all PAN-shaped tokens in a document.

    Two rules, in order:

    1. Prefer an explicitly labelled PAN ("PAN : X", "PAN of the Employee X").
    2. Otherwise prefer PANs whose 4th character is 'P' (individual) over
       company/firm/trust PANs, then take the most frequent.

    Rule 2 matters more than it looks. An AIS lists every deductor, bank and AMC
    that reported a transaction, so the *modal* PAN in the file is typically a
    company's - CAMS, an AMC, the employer - not the taxpayer's. Counting alone
    would misattribute the document and then wrongly flag the taxpayer's own AIS
    as belonging to someone else.
    """
    hits = PAN_RE.findall(text)
    if not hits:
        return None, []
    all_pans = sorted(set(hits))

    for rx in (r"Permanent Account Number \(PAN\)[^A-Z]{0,40}([A-Z]{5}[0-9]{4}[A-Z])",
               r"\bPAN\s*(?:/\s*Aadhaar\s*Number)?\s*[:\-]?\s*([A-Z]{5}[0-9]{4}[A-Z])",
               r"PAN of the (?:Employee|Assessee|Deductee)[^A-Z]{0,60}([A-Z]{5}[0-9]{4}[A-Z])"):
        m = re.search(rx, text, re.I)
        if m and m.group(1)[3].upper() == PAN_INDIVIDUAL:
            return m.group(1), all_pans

    individuals = [p for p in hits if p[3].upper() == PAN_INDIVIDUAL]
    pool = individuals or hits
    return Counter(pool).most_common(1)[0][0], all_pans


def read_text(path):
    ext = os.path.splitext(path)[1].lower()
    if ext in (".csv", ".txt", ".md", ".json"):
        with open(path, "r", encoding="utf-8", errors="replace") as fh:
            return fh.read(), "plaintext"
    if ext != ".pdf":
        return None, None
    for name, fn in (("pdfplumber", extract_text.via_pdfplumber),
                     ("macos_pdfkit", extract_text.via_pdfkit)):
        pages = fn(path)
        if pages is not None:
            return "\n".join(p.get("text") or "" for p in pages), name
    return None, None


def main(argv):
    d = require(argv, "dir", "inventory.py --dir <folder> --ay 2026-27 --taxpack out.json")
    ay = require(argv, "ay", "inventory.py --dir <folder> --ay 2026-27 --taxpack out.json")
    out = require(argv, "taxpack", "inventory.py --dir <folder> --ay 2026-27 --taxpack out.json")
    want_pan = arg(argv, "pan")

    if not os.path.isdir(d):
        fail("not a directory: %s" % d)

    rates = load_rates(ay)
    pack = load_pack(out) if os.path.exists(out) else new_pack(ay, rates)
    if pack["assessment_year"] != ay:
        fail("taxpack %s is for AY %s but --ay says %s"
             % (out, pack["assessment_year"], ay))

    docs, unreadable = [], []
    for name in sorted(os.listdir(d)):
        path = os.path.join(d, name)
        if not os.path.isfile(path) or name.startswith("."):
            continue
        if os.path.splitext(name)[1].lower() not in (".pdf", ".csv", ".txt", ".json"):
            continue
        text, backend = read_text(path)
        rec = {"file": name, "sha256": sha256_file(path),
               "bytes": os.path.getsize(path), "detected_type": "unknown",
               "detected_pan": None, "detected_ay": None,
               "owner_match": "unknown", "excluded": False,
               "excluded_reason": None, "parse_status": "not_attempted"}
        if text is None:
            rec["parse_status"] = "failed"
            unreadable.append(name)
            docs.append(rec)
            continue
        rec["detected_type"] = sniff_type(text)
        pan, all_pans = detect_pan(text)
        rec["detected_pan"] = pan
        if len(all_pans) > 1:
            rec["all_pans_seen"] = all_pans
        rec["detected_ay"] = detect_ay(text, rec["detected_type"])
        rec["text_backend"] = backend
        docs.append(rec)

    pack["documents"] = docs

    # ---- primary PAN: explicit flag, else the modal PAN across income documents
    income_docs = [r for r in docs if r["detected_type"] not in NON_INCOME_TYPES
                   and r["detected_type"] != "unknown"]
    if not want_pan:
        c = Counter(r["detected_pan"] for r in income_docs if r["detected_pan"])
        want_pan = c.most_common(1)[0][0] if c else None
    pack["taxpayer"]["pan"] = want_pan

    for r in docs:
        if not r["detected_pan"] or not want_pan:
            r["owner_match"] = "unknown"
        else:
            r["owner_match"] = "primary" if r["detected_pan"] == want_pan else "other"

    # ---- A3: a document belonging to somebody else
    foreign_owner = [r for r in docs if r["owner_match"] == "other"]
    if foreign_owner:
        names = ", ".join("%s (PAN %s)" % (r["file"], r["detected_pan"])
                          for r in foreign_owner)
        add_finding(pack, finding(
            "A3", "material",
            "%d document(s) carry a different PAN from the primary taxpayer" % len(foreign_owner),
            detail="Primary PAN is %s. Mismatched: %s. Including another person's "
                   "income would overstate the return; excluding a legitimately "
                   "joint document would understate it." % (want_pan, names),
            pause_point="A3", affects=[r["file"] for r in foreign_owner]))
        add_question(
            pack, "A3",
            "These files carry a different PAN from %s: %s. How should they be treated?"
            % (want_pan, names),
            [{"label": "Exclude them", "description":
              "Treat as belonging to another taxpayer and leave them out of this computation."},
             {"label": "Different taxpayer, file separately", "description":
              "Another person's return - exclude here and handle in a separate run."},
             {"label": "Include them", "description":
              "These genuinely belong to the primary taxpayer despite the PAN read; "
              "the detection may have misread the document."}])

    # ---- A1: documents are for a different assessment year
    ays = Counter(r["detected_ay"] for r in docs if r["detected_ay"])
    if ays and ay not in ays:
        doc_ay = ays.most_common(1)[0][0]
        add_finding(pack, finding(
            "A1", "blocking",
            "Documents are for AY %s but AY %s was requested" % (doc_ay, ay),
            detail="No document in this folder reports AY %s. Computing the "
                   "requested year from these papers would mis-state the return; "
                   "the more common cause is a typo in the requested year." % ay,
            pause_point="A1"))
        add_question(
            pack, "A1",
            "Every document here is AY %s, but you asked for AY %s. Which should be computed?"
            % (doc_ay, ay),
            [{"label": "AY %s (the documents)" % doc_ay, "description":
              "Use the year the source documents actually cover."},
             {"label": "AY %s (as requested)" % ay, "description":
              "Keep the requested year - only valid if you will supply that year's documents."}])
    elif len(ays) > 1:
        add_finding(pack, finding(
            "A1-mixed", "material",
            "Documents span more than one assessment year: %s" % dict(ays),
            detail="Only documents for AY %s should feed this computation." % ay,
            pause_point=None))

    if unreadable:
        add_finding(pack, finding(
            "GAP-UNREADABLE", "material",
            "%d file(s) could not be read" % len(unreadable),
            detail="No text layer or no working backend: %s. Likely scans needing "
                   "OCR." % ", ".join(unreadable),
            pause_point=None, affects=unreadable))

    save_pack(pack, out, "inventory.py", wrote=["documents", "taxpayer.pan", "findings"],
              inputs=[d])

    by_type = Counter(r["detected_type"] for r in docs)
    emit({"status": "ok", "taxpack": out, "assessment_year": ay,
          "primary_pan": want_pan, "documents": len(docs),
          "by_type": dict(by_type),
          "excluded_candidates": [r["file"] for r in foreign_owner],
          "unreadable": unreadable,
          "findings": [f["id"] for f in pack.get("findings", [])],
          "pending_questions": [q["id"] for q in pack.get("pending_questions", [])],
          "wrote": ["documents", "taxpayer.pan", "findings"]}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

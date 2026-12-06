#!/usr/bin/env python3
"""Gate that enforces the provenance rule between pipeline steps.

    python3 validate_taxpack.py --taxpack pack.json [--strict]

Walks every Money object and rejects any that carries neither `source` (read from
a named document and locator) nor `derived_from` (computed from named TaxPack
paths). This is what turns "every figure must cite a source" from a convention
into something the pipeline can actually enforce - a hand-edited or hallucinated
number cannot pass.

Also checks schema-ish invariants that matter in practice: PAN shape, that the
elected regime was set by a user rather than inferred, and that a computation is
not presented as final while pause points are still open.

Exit 0 clean, 1 on violations.
"""

import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (PAN_RE, arg, emit, load_pack, require, EXIT_OK,  # noqa: E402
                     EXIT_ERROR)

MONEY_KEYS = {"value", "currency", "source", "derived_from", "confidence", "note"}


def looks_like_money(v):
    return (isinstance(v, dict) and "value" in v and "currency" in v
            and set(v).issubset(MONEY_KEYS))


def walk(node, path, problems, warnings):
    if isinstance(node, dict):
        if looks_like_money(node):
            has_src = isinstance(node.get("source"), dict) and node["source"].get("file") \
                and node["source"].get("locator")
            has_der = bool(node.get("derived_from"))
            if not has_src and not has_der:
                problems.append({
                    "path": path, "value": node.get("value"),
                    "why": "monetary figure with no source and no derived_from"})
            if not isinstance(node.get("value"), (int, float)):
                problems.append({"path": path, "value": node.get("value"),
                                 "why": "value is not numeric"})
            if node.get("confidence") == "low":
                warnings.append({"path": path, "value": node.get("value"),
                                 "why": "low-confidence extraction - verify against the document"})
            return
        for k, v in node.items():
            walk(v, "%s.%s" % (path, k) if path else k, problems, warnings)
    elif isinstance(node, list):
        for i, v in enumerate(node):
            walk(v, "%s[%d]" % (path, i), problems, warnings)


def main(argv):
    out = require(argv, "taxpack", "validate_taxpack.py --taxpack pack.json [--strict]")
    pack = load_pack(out)
    strict = bool(arg(argv, "strict"))
    problems, warnings = [], []

    walk(pack, "", problems, warnings)

    pan = (pack.get("taxpayer") or {}).get("pan")
    if pan and not PAN_RE.fullmatch(pan):
        problems.append({"path": "taxpayer.pan", "value": pan,
                         "why": "not a valid PAN (AAAAA9999A)"})

    tp = pack.get("taxpayer") or {}
    if tp.get("regime_elected") and tp.get("regime_source") != "user_elected":
        problems.append({
            "path": "taxpayer.regime_elected", "value": tp.get("regime_elected"),
            "why": "a regime is set but regime_source is not 'user_elected'. The "
                   "election must come from the taxpayer (pause point A2), never be "
                   "inferred from the regime the employer used for TDS."})

    comp = pack.get("computation") or {}
    pending = [q["id"] for q in pack.get("pending_questions", [])]
    if comp.get("by_regime") and pending:
        warnings.append({
            "path": "computation", "value": None,
            "why": "computation exists while pause points %s are unanswered - the "
                   "result is provisional" % ", ".join(pending)})

    blocking = [f["id"] for f in pack.get("findings", []) if f.get("severity") == "blocking"]
    if blocking:
        warnings.append({"path": "findings", "value": blocking,
                         "why": "blocking findings outstanding"})

    ctl = comp.get("form16_control_check")
    if ctl and ctl.get("ran") and not ctl.get("agrees"):
        problems.append({
            "path": "computation.form16_control_check", "value": ctl.get("delta"),
            "why": "engine does not reproduce the certified Form 16 liability"})

    ok = not problems and (not strict or not warnings)
    emit({"status": "ok" if ok else "error",
          "taxpack": out,
          "valid": ok,
          "money_fields_checked": True,
          "problems": problems,
          "warnings": warnings,
          "pending_questions": pending,
          "blocking_findings": blocking,
          "_rule": "Every monetary figure must carry either source{file,locator} or "
                   "derived_from[]. A number with neither cannot be traced and is "
                   "rejected."},
         EXIT_OK if ok else EXIT_ERROR)


if __name__ == "__main__":
    main(sys.argv[1:])

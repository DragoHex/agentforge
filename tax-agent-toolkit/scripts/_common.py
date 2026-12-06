#!/usr/bin/env python3
"""Shared helpers for the tax-agent-toolkit scripts.

Not a CLI. Every other script imports this for: TaxPack load/merge/save, the
Money constructor that refuses un-cited figures, config loading, structured
findings, and the uniform stdout contract.

The stdout contract, used by every script so an orchestrator can branch on it
without parsing prose:

    {"status": "ok",      "wrote": [...], "taxpack": "<path>", ...}
    {"status": "missing", "field": "...", "why": "...", "need": [...]}
    {"status": "error",   "error": "..."}
    {"status": "clarification_needed", "questions": [...], "resume_token": "..."}

Exit codes: 0 ok, 2 missing data, 3 needs clarification, 1 error.
"""

import hashlib
import json
import os
import re
import sys
from datetime import date, datetime

TOOLKIT_VERSION = "0.2.0"
TAXPACK_VERSION = "1.0"

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CONFIG_DIR = os.path.join(ROOT, "config")
SCHEMA_DIR = os.path.join(ROOT, "schema")
DATA_DIR = os.path.join(ROOT, "data")
CACHE_DIR = os.path.join(ROOT, "scripts", ".cache")

EXIT_OK, EXIT_ERROR, EXIT_MISSING, EXIT_CLARIFY = 0, 1, 2, 3

PAN_RE = re.compile(r"\b([A-Z]{5}[0-9]{4}[A-Z])\b")
# AY as printed on Indian tax documents, e.g. "Assessment Year 2026-27".
AY_RE = re.compile(r"(?:Assessment\s+Year|A\.?Y\.?)\s*[:\-]?\s*(\d{4})\s*[-–]\s*(\d{2,4})", re.I)
FY_RE = re.compile(r"(?:Financial\s+Year|F\.?Y\.?)\s*[:\-]?\s*(\d{4})\s*[-–]\s*(\d{2,4})", re.I)


# --------------------------------------------------------------------------
# stdout contract
# --------------------------------------------------------------------------

def emit(payload, exit_code=EXIT_OK):
    """Print a JSON envelope and exit. The only way scripts talk to callers."""
    json.dump(payload, sys.stdout, indent=2, ensure_ascii=False, sort_keys=False)
    sys.stdout.write("\n")
    sys.exit(exit_code)


def fail(error, **extra):
    emit({"status": "error", "error": error, **extra}, EXIT_ERROR)


def missing(field, why, need=None, **extra):
    """Explicit missing-data exit. Never substitute a zero or a guess."""
    emit({"status": "missing", "field": field, "why": why,
          "need": need or [], **extra}, EXIT_MISSING)


def clarify(questions, resume_token=None, **extra):
    emit({"status": "clarification_needed", "questions": questions,
          "resume_token": resume_token, **extra}, EXIT_CLARIFY)


# --------------------------------------------------------------------------
# Money - provenance is structural, not optional
# --------------------------------------------------------------------------

class ProvenanceError(ValueError):
    """Raised when code tries to create a figure with no traceable origin."""


def money(value, currency="INR", source=None, derived_from=None,
          confidence="high", note=None):
    """Build a Money object. Refuses to produce a figure without provenance.

    `source`       -> dict(file=..., locator=..., page=?, sha256=?) read from a document
    `derived_from` -> list of TaxPack paths / rule ids this was computed from

    This is the single chokepoint that makes an un-cited number impossible to
    construct, rather than merely discouraged by convention.
    """
    if source is None and not derived_from:
        raise ProvenanceError(
            "money(%r) needs either source= (read from a document) or "
            "derived_from= (computed). A figure with no origin cannot enter "
            "the TaxPack." % (value,))
    if value is None:
        raise ProvenanceError("money() called with value=None; use missing() instead.")
    m = {"value": round(float(value), 2), "currency": currency}
    if source:
        if not source.get("file") or not source.get("locator"):
            raise ProvenanceError("source needs both 'file' and 'locator': %r" % (source,))
        m["source"] = source
    if derived_from:
        m["derived_from"] = list(derived_from)
    if confidence != "high":
        m["confidence"] = confidence
    if note:
        m["note"] = note
    return m


def mval(m, default=None):
    """Read the number out of a Money object (or None/plain number)."""
    if m is None:
        return default
    if isinstance(m, dict):
        return m.get("value", default)
    return m


def src(file, locator, page=None, sha256=None):
    s = {"file": os.path.basename(file), "locator": locator}
    if page is not None:
        s["page"] = page
    if sha256:
        s["sha256"] = sha256
    return s


# --------------------------------------------------------------------------
# Findings
# --------------------------------------------------------------------------

def finding(fid, severity, summary, detail=None, pause_point=None,
            bounded_exposure=None, affects=None):
    """A gap/conflict for the orchestrator to judge. Scripts never self-resolve."""
    if severity not in ("blocking", "material", "disclosable", "info"):
        raise ValueError("bad severity %r" % severity)
    f = {"id": fid, "severity": severity, "summary": summary}
    if detail:
        f["detail"] = detail
    f["pause_point"] = pause_point
    if bounded_exposure:
        f["bounded_exposure"] = bounded_exposure
    if affects:
        f["affects"] = affects
    return f


def add_finding(pack, f):
    """Append a finding, replacing any earlier one with the same id (idempotent re-runs)."""
    pack.setdefault("findings", [])
    pack["findings"] = [x for x in pack["findings"] if x.get("id") != f["id"]]
    pack["findings"].append(f)
    pack["findings"].sort(key=lambda x: (
        {"blocking": 0, "material": 1, "disclosable": 2, "info": 3}[x["severity"]], x["id"]))
    return f


def add_question(pack, qid, question, options, multi=False):
    """Queue a pause point. Bounds match what Claude Code and pi both accept."""
    if not 2 <= len(options) <= 4:
        raise ValueError(
            "pause point %s has %d options; both AskUserQuestion and "
            "ask_user_question accept 2-4. Fix the caller." % (qid, len(options)))
    pack.setdefault("pending_questions", [])
    pack["pending_questions"] = [q for q in pack["pending_questions"] if q.get("id") != qid]
    pack["pending_questions"].append({
        "id": qid, "question": question, "multiSelect": bool(multi), "options": options})
    return pack["pending_questions"][-1]


# --------------------------------------------------------------------------
# Config
# --------------------------------------------------------------------------

def load_json(path):
    try:
        with open(path, "r", encoding="utf-8") as fh:
            return json.load(fh)
    except FileNotFoundError:
        fail("config file not found: %s" % path)
    except json.JSONDecodeError as e:
        fail("malformed JSON in %s: %s" % (path, e))


def load_rates(ay, require_verified=True):
    """Load the rate config for an AY. Refuses unverified years outright.

    Rates never live in code: if the config for a year is missing or still
    marked unverified, the toolkit stops rather than silently reusing last
    year's slabs.
    """
    path = os.path.join(CONFIG_DIR, "rates-AY%s.json" % ay)
    if not os.path.exists(path):
        fail("no rate config for AY %s" % ay,
             hint="Create config/rates-AY%s.json, verify every value against "
                  "primary sources, then set verified=true." % ay,
             available=sorted(f[9:-5] for f in os.listdir(CONFIG_DIR)
                              if f.startswith("rates-AY")))
    cfg = load_json(path)
    if require_verified and not cfg.get("verified"):
        fail("rate config for AY %s is marked verified=false" % ay,
             hint="Slabs, surcharge bands, rebate and statutory dates change "
                  "yearly. Verify each value against primary sources, fill "
                  "verified_on/verified_by/sources, then set verified=true.",
             checklist=cfg.get("_verification_checklist", []),
             config_file=os.path.relpath(path, ROOT))
    return cfg


def load_obligations(ay, require_verified=True):
    """Load the compliance-obligations config for an AY. Same contract as rates.

    Thresholds are as year-specific as rates and move for the same reason. The
    Schedule AL trigger went from Rs 50 lakh to Rs 1 crore and the LRS TCS
    threshold from Rs 7 lakh to Rs 10 lakh inside two Finance Acts, so an
    unverified year is refused rather than carried forward.
    """
    path = os.path.join(CONFIG_DIR, "obligations-AY%s.json" % ay)
    if not os.path.exists(path):
        fail("no obligations config for AY %s" % ay,
             hint="Create config/obligations-AY%s.json, verify every threshold "
                  "against the notified ITR forms, then set verified=true." % ay,
             available=sorted(f[15:-5] for f in os.listdir(CONFIG_DIR)
                              if f.startswith("obligations-AY")))
    cfg = load_json(path)
    if require_verified and not cfg.get("verified"):
        fail("obligations config for AY %s is marked verified=false" % ay,
             hint="Compliance thresholds change with the Finance Act and with "
                  "each year's ITR form design. Verify every one, fill "
                  "verified_on/verified_by/sources, then set verified=true.",
             checklist=cfg.get("_verification_checklist", []),
             config_file=os.path.relpath(path, ROOT))
    return cfg


def load_config(name):
    return load_json(os.path.join(CONFIG_DIR, name))


# --------------------------------------------------------------------------
# TaxPack
# --------------------------------------------------------------------------

def new_pack(ay, rates_cfg=None):
    fy = ay_to_fy(ay)
    pack = {
        "taxpack_version": TAXPACK_VERSION,
        "toolkit_version": TOOLKIT_VERSION,
        "assessment_year": ay,
        "financial_year": fy,
        "taxpayer": {"pan": None, "residential_status": None,
                     "regime_elected": None, "regime_source": "unset"},
        "documents": [],
        "findings": [],
        "pending_questions": [],
        "audit_log": [],
    }
    if rates_cfg:
        pack["rates_config"] = {
            "file": "rates-AY%s.json" % ay,
            "verified": rates_cfg.get("verified", False),
            "verified_on": rates_cfg.get("verified_on"),
        }
    return pack


def load_pack(path):
    if not os.path.exists(path):
        fail("taxpack not found: %s" % path,
             hint="Run inventory.py first to create one.")
    pack = load_json(path)
    if pack.get("taxpack_version") != TAXPACK_VERSION:
        fail("taxpack version %r is not supported (need %s)"
             % (pack.get("taxpack_version"), TAXPACK_VERSION))
    return pack


def save_pack(pack, path, script, wrote=None, inputs=None):
    """Write the pack back. Deliberately timestamp-free so runs are reproducible."""
    entry = {"script": script, "version": TOOLKIT_VERSION}
    if inputs:
        entry["inputs"] = inputs
    if wrote:
        entry["wrote"] = wrote
    pack.setdefault("audit_log", [])
    pack["audit_log"] = [e for e in pack["audit_log"] if e.get("script") != script]
    pack["audit_log"].append(entry)
    # Sorted, not append-ordered, so re-running a step leaves the file
    # byte-identical and the pack stays diffable.
    pack["audit_log"].sort(key=lambda e: e.get("script", ""))
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as fh:
        json.dump(pack, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    os.replace(tmp, path)  # atomic, so an interrupted run never truncates the pack
    return path


# --------------------------------------------------------------------------
# Misc
# --------------------------------------------------------------------------

def sha256_file(path, chunk=1 << 20):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        while True:
            b = fh.read(chunk)
            if not b:
                break
            h.update(b)
    return h.hexdigest()


def sha256_bytes(b):
    return hashlib.sha256(b).hexdigest()


def ay_to_fy(ay):
    """'2026-27' -> '2025-26'."""
    start = int(ay.split("-")[0]) - 1
    return "%d-%02d" % (start, (start + 1) % 100)


def fy_to_ay(fy):
    start = int(fy.split("-")[0]) + 1
    return "%d-%02d" % (start, (start + 1) % 100)


def fy_bounds(fy):
    """'2025-26' -> (date(2025,4,1), date(2026,3,31))."""
    y = int(fy.split("-")[0])
    return date(y, 4, 1), date(y + 1, 3, 31)


def in_fy(d, fy):
    lo, hi = fy_bounds(fy)
    return lo <= d <= hi


def parse_date(s, formats=("%Y-%m-%d", "%d/%m/%Y", "%m/%d/%Y", "%d-%b-%Y", "%d-%m-%Y")):
    s = (s or "").strip()
    for f in formats:
        try:
            return datetime.strptime(s, f).date()
        except ValueError:
            continue
    return None


def last_day_of_prev_month(d):
    return date(d.year, d.month, 1) - __import__("datetime").timedelta(days=1)


def to_num(s):
    """Parse '$5,146.75' / '(624.08)' / '1,01,25,791' -> float. None if not numeric."""
    if s is None:
        return None
    if isinstance(s, (int, float)):
        return float(s)
    t = str(s).strip()
    if not t:
        return None
    neg = t.startswith("(") and t.endswith(")")
    t = t.strip("()")
    for ch in "$₹,  ":
        t = t.replace(ch, "")
    if t in ("", "-", "--"):
        return None
    try:
        v = float(t)
    except ValueError:
        return None
    return -v if neg else v


def round_10(x):
    """s.288A / s.288B - round to the nearest ten rupees."""
    return int(round(float(x) / 10.0) * 10)


def round_100_down(x):
    """Rule 119A - round down to the nearest hundred for interest computation."""
    return int(float(x) // 100 * 100)


def arg(argv, name, default=None):
    """--name value / --name=value / bare --flag -> True."""
    for i, a in enumerate(argv):
        if a == "--" + name:
            if i + 1 < len(argv) and not argv[i + 1].startswith("--"):
                return argv[i + 1]
            return True
        if a.startswith("--" + name + "="):
            return a.split("=", 1)[1]
    return default


def require(argv, name, usage):
    v = arg(argv, name)
    if v in (None, True):
        fail("missing required argument --%s" % name, usage=usage)
    return v

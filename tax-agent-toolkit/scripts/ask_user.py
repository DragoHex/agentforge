#!/usr/bin/env python3
"""Host-neutral interactive question interface.

    python3 ask_user.py --taxpack pack.json --host claude|pi|json|cli [--id A2]
    python3 ask_user.py --taxpack pack.json --answer A2="New regime"
    python3 ask_user.py --taxpack pack.json --list

One canonical payload, rendered per host so no other script needs to know which
agent is driving it:

  claude  -> arguments for Claude Code's AskUserQuestion
  pi      -> arguments for ask_user_question, from
             `pi install npm:@juicesharp/rpiv-ask-user-question`
  json    -> {"status":"clarification_needed", ...} and exit 3; the orchestration
             pauses and the caller re-invokes with --answer
  cli     -> prompt on stdout, read stdin (standalone, no agent)

Both Claude Code and pi cap a dialog at 4 questions with 2-4 options each, so
those bounds are validated here. A pause point that breaks them fails loudly at
build time rather than halfway through a run in front of the user.
"""

import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (CONFIG_DIR, arg, emit, fail, load_pack,  # noqa: E402
                     require, save_pack, EXIT_OK, EXIT_CLARIFY)

MAX_QUESTIONS, MIN_OPTIONS, MAX_OPTIONS = 4, 2, 4


def validate(questions):
    if len(questions) > MAX_QUESTIONS:
        fail("%d questions exceeds the %d-per-dialog limit shared by Claude Code "
             "and pi" % (len(questions), MAX_QUESTIONS),
             hint="Batch them: ask_user.py takes the first %d, re-invoke for the rest."
                  % MAX_QUESTIONS)
    for q in questions:
        n = len(q.get("options") or [])
        if not MIN_OPTIONS <= n <= MAX_OPTIONS:
            fail("pause point %s has %d options; both hosts accept %d-%d"
                 % (q.get("id"), n, MIN_OPTIONS, MAX_OPTIONS))


def render_claude(questions):
    """AskUserQuestion arguments. header <= 12 chars."""
    return {"questions": [{
        "question": q["question"],
        "header": (q["id"] if len(q["id"]) <= 12 else q["id"][:12]),
        "multiSelect": bool(q.get("multiSelect")),
        "options": [{"label": o["label"], "description": o["description"]}
                    for o in q["options"]],
    } for q in questions]}


def render_pi(questions):
    """ask_user_question arguments - same shape, so this is a pass-through."""
    return {"questions": [{
        "id": q["id"],
        "question": q["question"],
        "multiSelect": bool(q.get("multiSelect")),
        "options": [{"label": o["label"], "description": o["description"]}
                    for o in q["options"]],
    } for q in questions]}


def render_cli(questions):
    answers = {}
    for q in questions:
        multi = bool(q.get("multiSelect"))
        sys.stderr.write("\n[%s] %s\n" % (q["id"], q["question"]))
        for i, o in enumerate(q["options"], 1):
            sys.stderr.write("  %d) %s - %s\n" % (i, o["label"], o["description"]))
        sys.stderr.write("Choose 1-%d%s (or type a free-text answer): "
                         % (len(q["options"]),
                            ", comma-separated for more than one" if multi else ""))
        sys.stderr.flush()
        raw = sys.stdin.readline().strip()
        picks = [p.strip() for p in raw.split(",")] if multi else [raw]
        if picks and all(p.isdigit() and 1 <= int(p) <= len(q["options"]) for p in picks if p):
            answers[q["id"]] = ", ".join(
                q["options"][int(p) - 1]["label"] for p in picks if p)
        elif raw:
            answers[q["id"]] = raw
    return answers


def record_declarations(pack, qid, answer):
    """Turn a declaration answer into per-rule booleans, driven by config.

    Every user-declared obligation rule names the question it belongs to and the
    option label that means yes. Reading that mapping out of the config - rather
    than growing another branch below for each new rule - is what lets a new
    formality be added next season by editing JSON alone. Multi-select answers
    arrive as the selected labels joined by commas.
    """
    # Read the config directly rather than through load_obligations(): recording
    # an answer must never be aborted because the obligations file for this year
    # is absent or still unverified.
    path = os.path.join(CONFIG_DIR, "obligations-AY%s.json" % pack["assessment_year"])
    try:
        with open(path, "r", encoding="utf-8") as fh:
            obl = json.load(fh)
    except (OSError, ValueError):
        return []
    rules = [r for r in (obl.get("rules") or [])
             if (r.get("trigger") or {}).get("type") == "user_declared"
             and r["trigger"].get("question") == qid]
    if not rules:
        return []

    chosen = [s.strip().lower() for s in (answer or "").split(",") if s.strip()]
    decl = pack.setdefault("declarations", {})
    touched = []
    for r in rules:
        label = r["trigger"]["option_label"].lower()
        # Exact label match, or the label recognisable inside a longer free-text
        # answer. Substring matching is gated on length so a terse reply like
        # "no" cannot accidentally satisfy a label that happens to contain it.
        decl[r["id"]] = any(c == label or (len(c) >= 4 and (label in c or c in label))
                            for c in chosen)
        touched.append(r["id"])
    return touched


def record(pack, qid, answer):
    """Store an answer, apply its side effects, and clear the pending question."""
    pending = pack.get("pending_questions", [])
    q = next((x for x in pending if x["id"] == qid), None)
    pack["pending_questions"] = [x for x in pending if x["id"] != qid]
    for f in pack.get("findings", []):
        if f.get("id") == qid:
            f["resolution"] = {"answered_by": "user", "answer": answer}
            f["pause_point"] = None

    low = (answer or "").lower()
    # A2 is the only answer that changes a computed figure, so it is applied
    # here rather than left for the orchestrator to remember.
    if qid == "A2":
        if "old" in low and "new" not in low:
            pack.setdefault("taxpayer", {})["regime_elected"] = "old"
        elif "new" in low and "old" not in low:
            pack.setdefault("taxpayer", {})["regime_elected"] = "new"
        elif "cheaper" in low:
            rec = (pack.get("computation") or {}).get("recommended_regime")
            if rec:
                pack.setdefault("taxpayer", {})["regime_elected"] = rec
        if pack.get("taxpayer", {}).get("regime_elected"):
            pack["taxpayer"]["regime_source"] = "user_elected"
    elif qid == "A7":
        for tag in ("ROR", "RNOR", "NR"):
            if tag.lower() in low:
                pack.setdefault("taxpayer", {})["residential_status"] = tag
                break
    elif qid == "A3" and ("exclude" in low or "separately" in low):
        for d in pack.get("documents", []):
            if d.get("owner_match") == "other":
                d["excluded"] = True
                d["excluded_reason"] = "user: %s" % answer

    # Obligation declarations are resolved from config, so A13-A16 and every
    # future formality need no branch of their own here.
    record_declarations(pack, qid, answer)

    pack.setdefault("_answers", {})[qid] = answer
    return q


def main(argv):
    out = require(argv, "taxpack", "ask_user.py --taxpack pack.json --host claude|pi|json|cli")
    pack = load_pack(out)
    pending = pack.get("pending_questions", [])

    ans = arg(argv, "answer")
    if ans not in (None, True):
        pairs = ans if isinstance(ans, list) else [ans]
        applied = []
        for p in pairs:
            if "=" not in p:
                fail("--answer needs ID=answer, got %r" % p)
            qid, val = p.split("=", 1)
            record(pack, qid.strip(), val.strip())
            applied.append(qid.strip())
        save_pack(pack, out, "ask_user.py", wrote=["pending_questions", "taxpayer", "declarations"])
        emit({"status": "ok", "taxpack": out, "recorded": applied,
              "regime_elected": pack.get("taxpayer", {}).get("regime_elected"),
              "residential_status": pack.get("taxpayer", {}).get("residential_status"),
              "remaining_questions": [q["id"] for q in pack.get("pending_questions", [])]},
             EXIT_OK)

    if arg(argv, "list"):
        emit({"status": "ok", "pending": [
            {"id": q["id"], "question": q["question"],
             "options": [o["label"] for o in q["options"]]} for q in pending]}, EXIT_OK)

    if not pending:
        emit({"status": "ok", "pending": [], "note": "no outstanding questions"}, EXIT_OK)

    only = arg(argv, "id")
    if only not in (None, True):
        pending = [q for q in pending if q["id"] == only]
        if not pending:
            fail("no pending question with id %r" % only,
                 available=[q["id"] for q in pack.get("pending_questions", [])])

    batch = pending[:MAX_QUESTIONS]
    validate(batch)
    host = arg(argv, "host", "json")

    if host == "claude":
        emit({"status": "ok", "host": "claude", "tool": "AskUserQuestion",
              "arguments": render_claude(batch),
              "_note": "Call AskUserQuestion with these arguments, then feed each "
                       "answer back via --answer ID=<label>.",
              "deferred": [q["id"] for q in pending[MAX_QUESTIONS:]]}, EXIT_OK)
    if host == "pi":
        emit({"status": "ok", "host": "pi", "tool": "ask_user_question",
              "install": "pi install npm:@juicesharp/rpiv-ask-user-question",
              "arguments": render_pi(batch),
              "_note": "Call ask_user_question with these arguments, then feed each "
                       "answer back via --answer ID=<label>.",
              "deferred": [q["id"] for q in pending[MAX_QUESTIONS:]]}, EXIT_OK)
    if host == "cli":
        answers = render_cli(batch)
        for qid, a in answers.items():
            record(pack, qid, a)
        save_pack(pack, out, "ask_user.py", wrote=["pending_questions", "taxpayer", "declarations"])
        emit({"status": "ok", "host": "cli", "recorded": answers,
              "regime_elected": pack.get("taxpayer", {}).get("regime_elected"),
              "remaining_questions": [q["id"] for q in pack.get("pending_questions", [])]},
             EXIT_OK)

    # json: pause and wait for the caller
    emit({"status": "clarification_needed",
          "questions": batch,
          "resume_token": out,
          "resume_with": "python3 scripts/ask_user.py --taxpack %s --answer <ID>=<answer>" % out,
          "deferred": [q["id"] for q in pending[MAX_QUESTIONS:]]}, EXIT_CLARIFY)


if __name__ == "__main__":
    main(sys.argv[1:])

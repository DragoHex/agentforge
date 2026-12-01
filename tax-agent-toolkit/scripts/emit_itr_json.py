#!/usr/bin/env python3
"""Emit a portal-shaped ITR-2 JSON from the TaxPack.

    python3 emit_itr_json.py --taxpack pack.json --out itr2.json [--allow-provisional]

Mapping lives in config/itr2-fieldmap-AY<ay>.json, keyed to a published schema
version, because the official ITR-2 schema is version-locked per assessment year
and changes mid-season.

What this deliberately does NOT do: claim the output is ready to upload. The
result is validated against the cached official schema when one is present, and
flagged as unvalidated when it is not. Either way it must be imported into the
official offline utility and validated there before filing - some cross-field
rules only that utility enforces. Schedule FA, Schedule AL and lot-level CG rows
are listed as manual entry rather than guessed at.

Refuses to emit while pause points are unanswered unless --allow-provisional is
given, so a draft cannot be mistaken for a final return.
"""

import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (ROOT, SCHEMA_DIR, arg, emit, fail, load_config,  # noqa: E402
                     load_pack, mval, require, save_pack, TOOLKIT_VERSION,
                     EXIT_OK)


def dig(obj, path):
    cur = obj
    for part in path.split("."):
        if isinstance(cur, dict):
            cur = cur.get(part)
        elif isinstance(cur, list):
            try:
                cur = cur[int(part)]
            except (ValueError, IndexError):
                return None
        else:
            return None
        if cur is None:
            return None
    return mval(cur) if isinstance(cur, dict) and "value" in cur else cur


def put(obj, path, value):
    parts = path.split(".")
    cur = obj
    for p in parts[:-1]:
        cur = cur.setdefault(p, {})
    cur[parts[-1]] = value


def apply_transform(name, value, transforms):
    t = transforms.get(name)
    if t is None:
        return value
    if name == "country_name_only":
        return value
    if isinstance(t, dict):
        if value is None:
            return t.get("_null")
        return t.get(str(value), value)
    return value


def main(argv):
    pack_path = require(argv, "taxpack", "emit_itr_json.py --taxpack pack.json --out itr2.json")
    out_path = require(argv, "out", "emit_itr_json.py --taxpack pack.json --out itr2.json")
    pack = load_pack(pack_path)
    ay = pack["assessment_year"]
    provisional_ok = bool(arg(argv, "allow-provisional"))

    pending = [q["id"] for q in pack.get("pending_questions", [])]
    blocking = [f["id"] for f in pack.get("findings", []) if f.get("severity") == "blocking"]
    if (pending or blocking) and not provisional_ok:
        emit({"status": "missing", "field": "pending_questions",
              "why": "refusing to emit a return while decisions are unresolved",
              "need": ["answer pause points: %s" % ", ".join(pending) if pending else None,
                       "resolve blocking findings: %s" % ", ".join(blocking) if blocking else None,
                       "or pass --allow-provisional to emit a clearly-marked draft"],
              "pending_questions": pending, "blocking_findings": blocking}, 2)

    fieldmap = load_config("itr2-fieldmap-AY%s.json" % ay)
    regime = (pack.get("taxpayer") or {}).get("regime_elected") or "new"
    transforms = fieldmap.get("transforms", {})

    body, unmapped = {}, []
    for target, spec in fieldmap["mappings"].items():
        if isinstance(spec, str):
            source, tname = spec, None
        else:
            source, tname = spec["from"], spec.get("transform")
        source = source.replace("$regime", regime)
        val = dig(pack, source)
        if tname:
            val = apply_transform(tname, val, transforms)
        if val is None:
            unmapped.append({"itr_field": target, "taxpack_path": source})
            continue
        put(body, target, val)

    for name, spec in (fieldmap.get("repeating") or {}).items():
        src_rows = dig(pack, spec["from"])
        if not src_rows:
            continue
        if spec.get("single"):
            src_rows = [src_rows]
        rows = []
        for r in src_rows:
            row = {}
            for tgt, s in spec["fields"].items():
                if isinstance(s, str):
                    v = r.get(s) if isinstance(r, dict) else None
                else:
                    v = r.get(s["from"]) if isinstance(r, dict) else None
                    if s.get("transform"):
                        v = apply_transform(s["transform"], v, transforms)
                if isinstance(v, dict) and "value" in v:
                    v = v["value"]
                if v is not None:
                    put(row, tgt, v)
            if row:
                rows.append(row)
        if rows:
            body[name] = rows[0] if spec.get("single") else rows

    doc = {fieldmap["root"].split(".")[0]: {fieldmap["root"].split(".")[1]: body}}

    # ---- validate against the cached official schema when available
    schema_file = os.path.join(SCHEMA_DIR, "itr2", "ITR2_AY%s.json" % ay)
    validated, validation_note, errors = False, None, []
    if os.path.exists(schema_file):
        try:
            import jsonschema  # noqa
            with open(schema_file, "r", encoding="utf-8") as fh:
                schema = json.load(fh)
            v = jsonschema.Draft7Validator(schema)
            errors = ["%s: %s" % ("/".join(str(p) for p in e.path), e.message)
                      for e in list(v.iter_errors(doc))[:25]]
            validated = not errors
            validation_note = ("validated against the official schema"
                               if validated else "%d schema error(s)" % len(errors))
        except ImportError:
            validation_note = ("official schema is cached but `jsonschema` is not "
                               "installed - run: pip install jsonschema")
    else:
        validation_note = ("official schema not cached - run ./install.sh --schema, or "
                           "download the ITR-2 AY %s schema from the e-filing portal to %s"
                           % (ay, os.path.relpath(schema_file, ROOT)))

    header = {
        "_generated_by": "tax-agent-toolkit %s" % TOOLKIT_VERSION,
        "_assessment_year": ay,
        "_regime": regime,
        "_schema_version": fieldmap.get("schema_version"),
        "_validated_against_official_schema": validated,
        "_provisional": bool(pending or blocking),
        "_WARNING":
            "NOT filing-ready as emitted. Import this into the official ITR offline "
            "utility and validate there before uploading - the utility enforces "
            "cross-field rules this toolkit does not model. Schedule FA, Schedule AL "
            "and lot-level capital-gains rows must be entered manually.",
        "_manual_entry_required": fieldmap.get("requires_manual_entry", {}),
    }
    payload = dict(header)
    payload.update(doc)

    tmp = out_path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as fh:
        json.dump(payload, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    os.replace(tmp, out_path)

    pack.setdefault("itr", {}).update({
        "form": "ITR-2",
        "schema_version": fieldmap.get("schema_version"),
        "json_emitted": True,
        "json_validated_against_official_schema": validated,
    })
    save_pack(pack, pack_path, "emit_itr_json.py", wrote=["itr"])

    emit({"status": "ok", "taxpack": pack_path, "output": out_path,
          "assessment_year": ay, "regime": regime,
          "schema_version": fieldmap.get("schema_version"),
          "validated_against_official_schema": validated,
          "validation": validation_note,
          "schema_errors": errors,
          "provisional": bool(pending or blocking),
          "pending_questions": pending,
          "fields_mapped": len(fieldmap["mappings"]) - len(unmapped),
          "fields_unmapped": unmapped,
          "manual_entry_required": sorted(fieldmap.get("requires_manual_entry", {})),
          "_next_step": "Import into the official offline utility and validate there "
                        "before uploading."}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])

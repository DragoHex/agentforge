#!/usr/bin/env python3
"""Tests for tax-agent-toolkit.

    python3 -m pytest tests/ -v          (or: python3 tests/test_pipeline.py)

Runs entirely on synthetic fixtures in sample-data/ - fake PAN AAAPA0000A, round
numbers, no real financial data. Each script is exercised through its real CLI so
the tests cover the actual argv-in/JSON-out contract, not internals.
"""

import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCRIPTS = os.path.join(ROOT, "scripts")
DOCS = os.path.join(ROOT, "sample-data", "docs")
sys.path.insert(0, SCRIPTS)


def run(script, *args, expect=0):
    r = subprocess.run([sys.executable, os.path.join(SCRIPTS, script)] + list(args),
                       capture_output=True, text=True)
    assert r.returncode == expect, (
        "%s exited %d (expected %d)\nstdout: %s\nstderr: %s"
        % (script, r.returncode, expect, r.stdout[:2000], r.stderr[:2000]))
    return json.loads(r.stdout) if r.stdout.strip() else {}


def val(m, default=None):
    return m.get("value", default) if isinstance(m, dict) else (m if m is not None else default)


class Base(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.mkdtemp(prefix="tat-test-")
        cls.docs = os.path.join(cls.tmp, "docs")
        shutil.copytree(DOCS, cls.docs)
        cls.pack = os.path.join(cls.tmp, "pack.json")

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.tmp, ignore_errors=True)

    def load(self):
        with open(self.pack) as fh:
            return json.load(fh)


class TestUnits(unittest.TestCase):
    """Pure functions - no fixtures needed."""

    def test_money_requires_provenance(self):
        from _common import money, ProvenanceError, src
        with self.assertRaises(ProvenanceError):
            money(100)                                    # no origin at all
        self.assertEqual(money(100, source=src("f.pdf", "item 1"))["value"], 100)
        self.assertEqual(money(100, derived_from=["a.b"])["value"], 100)
        with self.assertRaises(ProvenanceError):
            money(100, source={"file": "f.pdf"})          # locator missing

    def test_to_num_handles_indian_and_us_formats(self):
        from _common import to_num
        self.assertEqual(to_num("1,01,25,791"), 10125791.0)
        self.assertEqual(to_num("$5,146.75"), 5146.75)
        self.assertEqual(to_num("(624.08)"), -624.08)     # accounting negative
        self.assertIsNone(to_num("--"))
        self.assertIsNone(to_num(""))

    def test_ay_fy_roundtrip(self):
        from _common import ay_to_fy, fy_to_ay, fy_bounds
        self.assertEqual(ay_to_fy("2026-27"), "2025-26")
        self.assertEqual(fy_to_ay("2025-26"), "2026-27")
        lo, hi = fy_bounds("2025-26")
        self.assertEqual((lo.isoformat(), hi.isoformat()), ("2025-04-01", "2026-03-31"))

    def test_holding_period_months(self):
        from classify_cg import months_between
        from datetime import date
        self.assertEqual(months_between(date(2024, 1, 15), date(2026, 1, 14)), 23)
        self.assertEqual(months_between(date(2024, 1, 15), date(2026, 1, 15)), 24)

    def test_ask_user_enforces_host_option_bounds(self):
        import ask_user
        with self.assertRaises(SystemExit):   # 1 option - below both hosts' minimum
            ask_user.validate([{"id": "X", "question": "q",
                                "options": [{"label": "a", "description": "d"}]}])
        with self.assertRaises(SystemExit):   # 5 questions - above the per-dialog cap
            ask_user.validate([{"id": str(i), "question": "q", "options": [
                {"label": "a", "description": "d"}, {"label": "b", "description": "d"}]}
                for i in range(5)])

    def test_pan_holder_type_beats_frequency(self):
        """An AIS is full of company PANs; the individual's must still win."""
        from inventory import detect_pan
        text = ("Permanent Account Number (PAN) Aadhaar Number\nAAAPA0000A\n"
                + "AAACC0000C\n" * 5 + "AAACB0000B\n" * 3)
        pan, _ = detect_pan(text)
        self.assertEqual(pan, "AAAPA0000A")


class TestFxLookup(unittest.TestCase):
    def test_specified_date_differs_by_income_head(self):
        from fx_lookup import specified_date_for
        from _common import load_config
        from datetime import date
        m = load_config("rule115-specified-dates.json")
        d, _ = specified_date_for("dividend", date(2026, 3, 31), "2025-26", m)
        self.assertEqual(d.isoformat(), "2026-02-28")      # month preceding payment
        d, _ = specified_date_for("capital_gains", date(2025, 6, 18), "2025-26", m)
        self.assertEqual(d.isoformat(), "2025-05-31")      # month preceding transfer
        d, _ = specified_date_for("other_sources", date(2025, 9, 1), "2025-26", m)
        self.assertEqual(d.isoformat(), "2026-03-31")      # last day of the previous year

    def test_carry_forward_is_reported_not_hidden(self):
        """SBI publishes no rate on Sundays; the date actually used must surface."""
        from fx_lookup import lookup
        from datetime import date
        rates = [(date(2025, 8, 29), 87.70, "a.pdf"), (date(2025, 9, 1), 87.80, "b.pdf")]
        policy = {"escalate_if_gap_days_exceeds": 3}
        fx, kind = lookup(rates, date(2025, 8, 31), policy)   # a Sunday
        self.assertEqual(kind, "carried_forward")
        self.assertEqual(fx["effective_date"], "2025-08-29")
        self.assertEqual(fx["carried_forward_days"], 2)
        self.assertEqual(fx["rate"], 87.70)

    def test_zero_tt_buy_rows_are_not_treated_as_a_rate(self):
        from fx_lookup import load_rates_csv
        rates = load_rates_csv("USD")
        self.assertTrue(all(r[1] > 0 for r in rates))


class TestPipeline(Base):
    """Full chain over synthetic documents."""

    def test_01_inventory(self):
        out = run("inventory.py", "--dir", self.docs, "--ay", "2026-27",
                  "--taxpack", self.pack)
        self.assertEqual(out["primary_pan"], "AAAPA0000A")
        self.assertEqual(out["by_type"].get("form16"), 1)
        self.assertEqual(out["by_type"].get("ais"), 1)
        self.assertEqual(out["by_type"].get("1042s"), 1)
        self.assertEqual(out["by_type"].get("broker_txn"), 1)
        self.assertEqual(out["by_type"].get("broker_gl"), 1)
        self.assertEqual(out["excluded_candidates"], [])

    def test_02_parse(self):
        run("parse_doc.py", "--taxpack", self.pack, "--auto", "--dir", self.docs)
        p = self.load()
        s = p["salary"]
        self.assertEqual(val(s["gross_17_1"]), 1500000)
        self.assertEqual(val(s["perquisites_17_2"]), 500000)
        self.assertEqual(val(s["gross_salary"]), 2000000)
        self.assertEqual(val(s["exempt_section_10"]), 0)
        self.assertEqual(val(s["standard_deduction"]), 75000)
        self.assertEqual(val(s["income_from_salaries"]), 1925000)
        self.assertEqual(val(p["taxes_paid"]["tds_salary"]), 192400)
        self.assertEqual(p["taxpayer"]["name"], "Test Assessee One")
        # Employer's TDS regime is recorded but must NOT set the election.
        self.assertEqual(s["employer_tds_regime"], "new")
        self.assertIsNone(p["taxpayer"]["regime_elected"])
        self.assertEqual(sum(val(r["amount"]) for r in p["other_sources"]["bank_interest"]),
                         10000)
        divs = p["foreign_income"]["dividends"]
        self.assertEqual(len(divs), 2)
        self.assertEqual(sum(val(d["gross_fx"]) for d in divs), 200.0)
        self.assertEqual(sum(val(d["foreign_tax_fx"]) for d in divs), 50.0)
        for d in divs:
            self.assertAlmostEqual(d["withholding_rate"], 0.25, places=4)

    def test_03_unlabelled_broker_cash_is_flagged(self):
        p = self.load()
        ids = [f["id"] for f in p["findings"]]
        self.assertIn("A9", ids)   # the $12.34 that arrived with the transfer

    def test_04_fx(self):
        out = run("fx_lookup.py", "--taxpack", self.pack)
        self.assertEqual(out["conversions"], 3)   # 2 dividends + 1 sale
        p = self.load()
        for d in p["foreign_income"]["dividends"]:
            self.assertIn("gross_inr", d)
            fx = d["fx"]
            # The date actually used is always recorded, exact or carried forward.
            self.assertIn("effective_date", fx)
            self.assertIn("specified_date", fx)
            self.assertGreater(fx["rate"], 0)

    def test_05_classify_cg_uses_24_month_test(self):
        out = run("classify_cg.py", "--taxpack", self.pack)
        self.assertEqual(out["lots"], 1)
        p = self.load()
        lot = p["capital_gains"]["lots"][0]
        self.assertEqual(lot["asset_class"], "foreign_listed_shares")
        self.assertEqual(lot["term"], "short")
        self.assertIn("24-month", lot["term_basis"])   # not the Indian 12-month rule

    def test_06_reconcile(self):
        out = run("reconcile.py", "--taxpack", self.pack)
        self.assertEqual(out["conflicts"], 0)
        self.assertGreaterEqual(out["agreements"], 3)

    def test_06a_obligations_declare_asks_before_assuming(self):
        """Facts no document carries must be asked, never defaulted to absent."""
        out = run("check_obligations.py", "--taxpack", self.pack, "--pass", "declare")
        self.assertEqual(set(out["questions_raised"]), {"A13", "A14", "A15", "A16"})
        p = self.load()
        queued = {q["id"] for q in p["pending_questions"]}
        self.assertTrue({"A13", "A14", "A15", "A16"} <= queued)
        # Nothing may be recorded before the taxpayer has answered.
        self.assertEqual(p.get("declarations", {}), {})

    def test_07_regime_election_required(self):
        p = self.load()
        run("compute_tax.py", "--taxpack", self.pack, "--filing-date", "2026-07-31")
        p = self.load()
        self.assertIn("A2", [q["id"] for q in p["pending_questions"]])
        self.assertIsNone(p["taxpayer"]["regime_elected"])

    def test_08_control_check_and_both_regimes(self):
        p = self.load()
        c = p["computation"]
        self.assertIn("new", c["by_regime"])
        self.assertIn("old", c["by_regime"])
        ctl = c["form16_control_check"]
        self.assertTrue(ctl["ran"])
        self.assertTrue(ctl["agrees"],
                        "engine must reproduce the certified Form 16 liability; "
                        "delta was %s" % ctl["delta"])

    def test_09_answer_pause_points(self):
        run("ask_user.py", "--taxpack", self.pack, "--answer", "A2=New regime")
        run("ask_user.py", "--taxpack", self.pack, "--answer", "A7=Resident (ROR)")
        p = self.load()
        self.assertEqual(p["taxpayer"]["regime_elected"], "new")
        self.assertEqual(p["taxpayer"]["regime_source"], "user_elected")
        self.assertEqual(p["taxpayer"]["residential_status"], "ROR")

    def test_09a_declarations_are_recorded_from_config(self):
        """No Python branch per question: the label mapping lives in config."""
        run("ask_user.py", "--taxpack", self.pack, "--answer", "A13=Neither")
        run("ask_user.py", "--taxpack", self.pack, "--answer", "A14=None of these")
        run("ask_user.py", "--taxpack", self.pack, "--answer", "A15=None of these")
        run("ask_user.py", "--taxpack", self.pack, "--answer", "A16=No arrears")
        p = self.load()
        decl = p["declarations"]
        for rid in ("OBL-DIRECTORSHIP", "OBL-UNLISTED-SHARES", "OBL-FORM-26QB",
                    "OBL-FORM-26QC", "OBL-LRS-TCS", "OBL-SCH-VDA",
                    "OBL-AGRI-INCOME", "OBL-SCH-SPI", "OBL-FORM-10E"):
            self.assertIs(decl[rid], False, rid)
        self.assertEqual(
            {"A13", "A14", "A15", "A16"} & {q["id"] for q in p["pending_questions"]},
            set())

    def test_10_ftc_is_lower_of_two(self):
        out = run("compute_ftc.py", "--taxpack", self.pack)
        us = out["by_country"]["US"]
        self.assertAlmostEqual(us["credit_allowed"],
                               min(us["foreign_tax_paid_inr"], us["indian_tax_on_income"]),
                               places=2)
        self.assertGreater(out["total_credit"], 0)
        self.assertEqual(out["form_67"]["deadline"], "2027-03-31")   # end of the AY

    def test_10a_obligations_evaluate(self):
        out = run("check_obligations.py", "--taxpack", self.pack,
                  "--pass", "evaluate", "--today", "2026-07-29")
        ids = {t["id"] for t in out["triggered"]}
        # Foreign dividends and a foreign share sale are in the fixtures.
        self.assertIn("OBL-SCH-FA", ids)
        self.assertIn("OBL-FORM-67", ids)
        self.assertIn("ITR-2", out["forces_form"])
        # Every declaration was answered in test_09a, so nothing may be unresolved.
        self.assertEqual(out["unresolved"], [])
        self.assertNotIn("OBL-UNRESOLVED", out["findings"])
        # The fixture's income is far below Rs 1 crore.
        self.assertNotIn("OBL-SCH-AL", ids)
        p = self.load()
        self.assertNotIn("AL", p.get("schedules", {}))

    def test_10b_schedule_al_boundary_is_strictly_above(self):
        """`>` not `>=`: a taxpayer exactly on Rs 1 crore is outside the rule."""
        import copy
        base = self.load()
        threshold = 10_000_000
        for delta, expect_al in ((-1, False), (0, False), (+1, True)):
            p = copy.deepcopy(base)
            blk = p["computation"]["by_regime"]["new"]
            blk["total_income"] = dict(blk["total_income"], value=threshold + delta)
            probe = os.path.join(self.tmp, "al_%s.json" % delta)
            with open(probe, "w") as fh:
                json.dump(p, fh)
            out = run("check_obligations.py", "--taxpack", probe,
                      "--pass", "evaluate", "--today", "2026-07-29")
            ids = {t["id"] for t in out["triggered"]}
            self.assertEqual("OBL-SCH-AL" in ids, expect_al,
                             "total income %d" % (threshold + delta))
            if expect_al:
                self.assertIn("A17", out["pending_questions"])
                run("build_schedules.py", "--taxpack", probe)
                al = json.load(open(probe))["schedules"]["AL"]
                self.assertTrue(al["required"])
                self.assertFalse(al["complete"])      # never invents a figure
                self.assertEqual(al["basis"], "cost")
                self.assertGreaterEqual(len(al["rows"]), 10)
            # Within 5% of the line either way, proximity must report it.
            self.assertTrue(any(x["rule"] == "OBL-SCH-AL"
                                for x in out["threshold_proximity"]))

    def test_11_schedules(self):
        out = run("build_schedules.py", "--taxpack", self.pack)
        self.assertEqual(out["itr_form"], "ITR-2")
        p = self.load()
        fsi = p["schedules"]["FSI"]
        self.assertTrue(any(r["country"] == "UNITED STATES OF AMERICA" for r in fsi))
        # A guessed numeric country code would look authoritative and be wrong.
        self.assertFalse(any("country_code" in r and str(r.get("country_code")).isdigit()
                             for r in fsi))
        self.assertTrue(p["schedules"]["FA"]["required"])
        self.assertFalse(p["schedules"]["FA"]["complete"])

    def test_12_validate_provenance(self):
        out = run("validate_taxpack.py", "--taxpack", self.pack)
        self.assertTrue(out["valid"], "provenance violations: %s" % out["problems"])

    def test_13_validator_rejects_an_uncited_figure(self):
        p = self.load()
        p["salary"]["gross_salary"] = {"value": 999999, "currency": "INR"}
        bad = os.path.join(self.tmp, "bad.json")
        with open(bad, "w") as fh:
            json.dump(p, fh)
        out = run("validate_taxpack.py", "--taxpack", bad, expect=1)
        self.assertFalse(out["valid"])
        self.assertTrue(any("salary.gross_salary" in x["path"] for x in out["problems"]))

    def test_14_idempotent(self):
        """Re-running a step must not change the pack - no timestamps in payload."""
        before = open(self.pack).read()
        run("classify_cg.py", "--taxpack", self.pack)
        run("build_schedules.py", "--taxpack", self.pack)
        self.assertEqual(before, open(self.pack).read())

    def test_15_emit_itr_json(self):
        outp = os.path.join(self.tmp, "itr2.json")
        out = run("emit_itr_json.py", "--taxpack", self.pack, "--out", outp,
                  "--allow-provisional")
        self.assertTrue(os.path.exists(outp))
        with open(outp) as fh:
            doc = json.load(fh)
        self.assertIn("_WARNING", doc)          # never claims filing-readiness
        body = doc["ITR"]["ITR2"]
        self.assertEqual(body["FilingStatus"]["OptOutNewTaxRegime"], "N")
        self.assertIn("ScheduleFSI", body)
        self.assertIn("manual_entry_required", out)


class TestRefusals(Base):
    """The toolkit must fail loudly rather than guess."""

    def test_unverified_year_is_refused(self):
        pack = os.path.join(self.tmp, "p2728.json")
        run("inventory.py", "--dir", self.docs, "--ay", "2026-27", "--taxpack", pack)
        p = json.load(open(pack))
        p["assessment_year"] = "2027-28"
        json.dump(p, open(pack, "w"))
        out = run("compute_tax.py", "--taxpack", pack, expect=1)
        self.assertIn("verified=false", out["error"])

    def test_verify_rates_detects_drift(self):
        out = run("verify_rates.py", "--ay", "2026-27")
        self.assertTrue(out["verified"])
        self.assertEqual(out["engine_diffs"], [],
                         "config and engine constants disagree: %s" % out["engine_diffs"])

    def test_verify_rates_refuses_unverified_stub(self):
        out = run("verify_rates.py", "--ay", "2027-28", expect=1)
        self.assertFalse(out["verified"])
        self.assertTrue(out["checklist"])

    def test_engine_checksum_guard(self):
        """A tampered engine must stop the run, not silently use wrong rates."""
        from _common import CACHE_DIR
        eng = os.path.join(CACHE_DIR, "itr_wala", "tax_engine.py")
        if not os.path.exists(eng):
            self.skipTest("engine not installed")
        backup = eng + ".bak"
        shutil.copy(eng, backup)
        try:
            with open(eng, "a") as fh:
                fh.write("\n# tampered\n")
            pack = os.path.join(self.tmp, "p_guard.json")
            run("inventory.py", "--dir", self.docs, "--ay", "2026-27", "--taxpack", pack)
            out = run("compute_tax.py", "--taxpack", pack, expect=1)
            self.assertIn("checksum mismatch", out["error"])
        finally:
            shutil.move(backup, eng)

    def test_ask_user_json_host_pauses(self):
        pack = os.path.join(self.tmp, "p_ask.json")
        run("inventory.py", "--dir", self.docs, "--ay", "2026-27", "--taxpack", pack)
        run("parse_doc.py", "--taxpack", pack, "--auto", "--dir", self.docs)
        run("reconcile.py", "--taxpack", pack)
        out = run("ask_user.py", "--taxpack", pack, "--host", "json", expect=3)
        self.assertEqual(out["status"], "clarification_needed")
        self.assertTrue(out["questions"])
        self.assertIn("resume_with", out)

    def test_host_adapters_render_same_payload(self):
        pack = os.path.join(self.tmp, "p_hosts.json")
        run("inventory.py", "--dir", self.docs, "--ay", "2026-27", "--taxpack", pack)
        run("parse_doc.py", "--taxpack", pack, "--auto", "--dir", self.docs)
        run("reconcile.py", "--taxpack", pack)
        c = run("ask_user.py", "--taxpack", pack, "--host", "claude")
        p = run("ask_user.py", "--taxpack", pack, "--host", "pi")
        self.assertEqual(c["tool"], "AskUserQuestion")
        self.assertEqual(p["tool"], "ask_user_question")
        cq, pq = c["arguments"]["questions"], p["arguments"]["questions"]
        self.assertEqual(len(cq), len(pq))
        for a, b in zip(cq, pq):
            self.assertEqual(a["question"], b["question"])
            self.assertEqual([o["label"] for o in a["options"]],
                             [o["label"] for o in b["options"]])
            self.assertLessEqual(len(a["header"]), 12)   # Claude Code's limit


class TestObligationsConfig(Base):
    """The obligations engine must fail on a bad config, not at run time."""

    def _pipeline_to_evaluate(self, name, mutate_config=None):
        """Run far enough to have a total income, optionally on a patched config."""
        pack = os.path.join(self.tmp, name)
        run("inventory.py", "--dir", self.docs, "--ay", "2026-27", "--taxpack", pack)
        run("parse_doc.py", "--taxpack", pack, "--auto", "--dir", self.docs)
        run("fx_lookup.py", "--taxpack", pack)
        run("classify_cg.py", "--taxpack", pack)
        run("compute_tax.py", "--taxpack", pack, "--filing-date", "2026-07-31")
        return pack

    def test_unverified_obligations_config_is_refused(self):
        pack = self._pipeline_to_evaluate("p_obl_2728.json")
        p = json.load(open(pack))
        p["assessment_year"] = "2027-28"
        json.dump(p, open(pack, "w"))
        out = run("check_obligations.py", "--taxpack", pack, "--pass", "declare",
                  expect=1)
        self.assertIn("verified=false", out["error"])
        self.assertTrue(out["checklist"])

    def test_unanswered_declaration_blocks_rather_than_defaults(self):
        """The failure mode this feature exists to prevent."""
        pack = self._pipeline_to_evaluate("p_obl_unanswered.json")
        run("check_obligations.py", "--taxpack", pack, "--pass", "declare")
        out = run("check_obligations.py", "--taxpack", pack, "--pass", "evaluate",
                  "--today", "2026-07-29")
        unresolved = {u["id"] for u in out["unresolved"]}
        self.assertIn("OBL-DIRECTORSHIP", unresolved)
        self.assertIn("OBL-UNLISTED-SHARES", unresolved)
        self.assertIn("OBL-UNRESOLVED", out["findings"])
        f = next(x for x in json.load(open(pack))["findings"]
                 if x["id"] == "OBL-UNRESOLVED")
        self.assertEqual(f["severity"], "blocking")

    def test_declared_directorship_forces_itr2_and_lists_what_to_report(self):
        pack = self._pipeline_to_evaluate("p_obl_director.json")
        run("check_obligations.py", "--taxpack", pack, "--pass", "declare")
        run("ask_user.py", "--taxpack", pack,
            "--answer", "A13=Director in a company, Held unlisted equity shares")
        run("ask_user.py", "--taxpack", pack, "--answer", "A14=None of these")
        run("ask_user.py", "--taxpack", pack, "--answer", "A15=None of these")
        run("ask_user.py", "--taxpack", pack, "--answer", "A16=No arrears")
        # Schedule FA's scope turns on residential status, so A7 must be
        # answered too or that rule stays legitimately unresolved.
        run("ask_user.py", "--taxpack", pack, "--answer", "A7=Resident (ROR)")
        with open(pack) as fh:
            decl = json.load(fh)["declarations"]
        self.assertTrue(decl["OBL-DIRECTORSHIP"])
        self.assertTrue(decl["OBL-UNLISTED-SHARES"])
        self.assertFalse(decl["OBL-LRS-TCS"])

        out = run("check_obligations.py", "--taxpack", pack, "--pass", "evaluate",
                  "--today", "2026-07-29")
        ids = {t["id"] for t in out["triggered"]}
        self.assertIn("OBL-DIRECTORSHIP", ids)
        self.assertIn("OBL-UNLISTED-SHARES", ids)
        self.assertIn("ITR-2", out["forces_form"])
        self.assertEqual(out["unresolved"], [])
        entry = next(t for t in json.load(open(pack))["obligations"]["triggered"]
                     if t["id"] == "OBL-DIRECTORSHIP")
        self.assertTrue(any("DIN" in c for c in entry["checklist"]))

        run("build_schedules.py", "--taxpack", pack)
        self.assertEqual(json.load(open(pack))["itr"]["form"], "ITR-2")

    def test_declare_pass_is_idempotent(self):
        pack = self._pipeline_to_evaluate("p_obl_idem.json")
        run("check_obligations.py", "--taxpack", pack, "--pass", "evaluate",
            "--today", "2026-07-29")
        before = open(pack).read()
        run("check_obligations.py", "--taxpack", pack, "--pass", "evaluate",
            "--today", "2026-07-29")
        self.assertEqual(before, open(pack).read())

    def test_config_naming_an_unknown_metric_is_rejected(self):
        """A metric is valid only if check_obligations.py can evaluate it."""
        import shutil as _sh
        cfgdir = os.path.join(ROOT, "config")
        live = os.path.join(cfgdir, "obligations-AY2026-27.json")
        backup = os.path.join(self.tmp, "obl.bak")
        _sh.copy(live, backup)
        try:
            cfg = json.load(open(live))
            cfg["rules"][0]["trigger"]["metric"] = "net_worth_in_gold"
            json.dump(cfg, open(live, "w"))
            out = run("verify_rates.py", "--ay", "2026-27", expect=1)
            self.assertTrue(any("net_worth_in_gold" in p for p in out["problems"]))
        finally:
            _sh.copy(backup, live)
        # and the restored config must be clean again
        self.assertEqual(run("verify_rates.py", "--ay", "2026-27")["problems"], [])

    def test_config_with_a_dangling_option_label_is_rejected(self):
        import shutil as _sh
        cfgdir = os.path.join(ROOT, "config")
        live = os.path.join(cfgdir, "obligations-AY2026-27.json")
        backup = os.path.join(self.tmp, "obl2.bak")
        _sh.copy(live, backup)
        try:
            cfg = json.load(open(live))
            r = next(x for x in cfg["rules"]
                     if x["trigger"]["type"] == "user_declared")
            r["trigger"]["option_label"] = "Something no question offers"
            json.dump(cfg, open(live, "w"))
            out = run("verify_rates.py", "--ay", "2026-27", expect=1)
            self.assertTrue(any("Something no question offers" in p
                                for p in out["problems"]))
        finally:
            _sh.copy(backup, live)


class TestNoHardcodedThresholds(unittest.TestCase):
    """Thresholds belong in config, structurally - not by convention.

    v0.1.0 shipped `if total > 5_000_000` inside build_schedules.py, labelled as
    the Schedule AL trigger. It was the wrong number for the wrong rule, in the
    one place a Finance Act change could not reach. This scanner is the same
    kind of guard that money() provides for provenance: it makes the rule hold
    by construction rather than by anybody remembering it.
    """

    def test_no_money_shaped_literals_in_scripts(self):
        """A large number inline in code is an offence; a named, commented
        module constant is not - that one is auditable and reviewable."""
        import ast
        offenders = []
        for f in sorted(os.listdir(SCRIPTS)):
            if not f.endswith(".py"):
                continue
            path = os.path.join(SCRIPTS, f)
            with open(path) as fh:
                tree = ast.parse(fh.read(), filename=f)
            # Values bound to a module-level UPPER_CASE name are exempt.
            exempt = set()
            for stmt in tree.body:
                if isinstance(stmt, ast.Assign) and all(
                        isinstance(t, ast.Name) and t.id.isupper() for t in stmt.targets):
                    for sub in ast.walk(stmt.value):
                        exempt.add(id(sub))
            for node in ast.walk(tree):
                if not isinstance(node, ast.Constant) or id(node) in exempt:
                    continue
                v = node.value
                if not isinstance(v, int) or isinstance(v, bool):
                    continue
                if abs(v) < 10000:
                    continue
                offenders.append("%s:%d -> %d" % (f, node.lineno, v))
        self.assertEqual(
            offenders, [],
            "Money-shaped literals found in code. Tax thresholds must live in "
            "config/rates-AY<ay>.json or config/obligations-AY<ay>.json so they "
            "survive a Finance Act without a code edit:\n  " + "\n  ".join(offenders))


class TestManifests(unittest.TestCase):
    def test_every_script_has_a_manifest(self):
        scripts = {f[:-3] for f in os.listdir(SCRIPTS)
                   if f.endswith(".py") and not f.startswith("_")}
        manifests = {f[:-5] for f in os.listdir(os.path.join(ROOT, "tool-manifests"))
                     if f.endswith(".json")}
        self.assertEqual(scripts - manifests, set(),
                         "scripts without a tool manifest")

    def test_manifests_are_valid_and_agent_neutral(self):
        d = os.path.join(ROOT, "tool-manifests")
        # ask_user is the host adapter - naming the hosts it targets is its job.
        # Every other tool must be free of agent-specific references.
        host_adapter = {"ask_user.json"}
        for f in sorted(os.listdir(d)):
            with open(os.path.join(d, f)) as fh:
                m = json.load(fh)
            for key in ("name", "description", "input_schema", "output_schema", "command"):
                self.assertIn(key, m, "%s missing %s" % (f, key))
            self.assertEqual(m["command"][0], "python3")
            if f in host_adapter:
                continue
            blob = json.dumps(m).lower()
            for word in ("claude", "anthropic", "askuserquestion"):
                self.assertNotIn(word, blob,
                                 "%s must stay agent-neutral (found %r)" % (f, word))


if __name__ == "__main__":
    unittest.main(verbosity=2)

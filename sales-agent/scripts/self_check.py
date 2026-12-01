#!/usr/bin/env python3
"""
scripts/self_check.py
Self-contained validation check for the Sales Prospecting Pipeline.
Verifies account discovery, recruiter filtering, incumbent detection,
100-point scoring logic, Google X-ray generation, and artifact export.
Uses pure Python standard library assertions with zero external test dependencies.
"""

import os
import sys
import tempfile
import json
from pathlib import Path

# Module imports from scripts directory
sys.path.insert(0, str(Path(__file__).resolve().parent))
from discover_accounts import discover_accounts, normalize_company_name, generate_account_id
from scrape_signals import (
    is_recruiter_or_agency,
    is_competitor,
    extract_incumbents,
    extract_compliance_signals,
    enrich_accounts_with_signals
)
from generate_xray import build_xray_queries
from score_leads import evaluate_account, score_all_leads
from run_pipeline import run_pipeline


def test_account_normalization_and_discovery():
    print("[1/6] Testing account discovery and normalization...")
    assert normalize_company_name("State Bank of India Ltd.") == "state bank of india"
    assert normalize_company_name("Bajaj Finance Pvt Limited") == "bajaj finance"
    assert generate_account_id("State Bank of India") == "acc_state_bank_of_india"

    accounts = discover_accounts(limit=5)
    assert len(accounts) == 5
    assert accounts[0]["company_name"] == "State Bank of India"
    assert accounts[0]["tier"] == 1
    assert accounts[0]["geography"] == "India"
    print("      ✓ Account discovery and deduplication passed.")


def test_recruiter_and_competitor_filtering():
    print("[2/6] Testing recruiter exclusion and competitor detection heuristics...")
    # Staffing agency tests
    assert is_recruiter_or_agency("Apex Staffing Solutions", "Hiring developers") is True
    assert is_recruiter_or_agency("Global Consulting Services", "Client of ours needs API lead") is True
    assert is_recruiter_or_agency("ABC Placements", "Confidential client") is True
    # Real enterprise tests
    assert is_recruiter_or_agency("State Bank of India", "Looking for Lead API Architect") is False
    assert is_recruiter_or_agency("Bajaj Finance", "Principal Platform Engineer") is False

    # Competitor tests
    assert is_competitor("Google Apigee") is True
    assert is_competitor("Kong Inc") is True
    assert is_competitor("WSO2") is True
    assert is_competitor("State Bank of India") is False
    print("      ✓ Recruiter exclusion and competitor checks passed.")


def test_incumbent_and_compliance_extraction():
    print("[3/6] Testing incumbent extraction and compliance keyword extraction...")
    text_1 = "Migrating legacy WSO2 API Manager stack to new Zero Trust gateway with Cert-IN compliance."
    incumbents = extract_incumbents(text_1)
    assert "WSO2" in incumbents
    compliance = extract_compliance_signals(text_1)
    assert "Zero Trust" in compliance
    assert "Cert-IN" in compliance

    text_2 = "Replacing IBM API Connect and MuleSoft integration for on-prem data sovereignty."
    incumbents_2 = extract_incumbents(text_2)
    assert "IBM API Connect" in incumbents_2
    assert "MuleSoft" in incumbents_2
    compliance_2 = extract_compliance_signals(text_2)
    assert "On-Prem" in compliance_2
    assert "Data Sovereignty" in compliance_2
    print("      ✓ Incumbent and compliance signal extraction passed.")


def test_google_xray_generator():
    print("[4/6] Testing Google X-Ray search query generation...")
    queries = build_xray_queries("State Bank of India", geography="India")
    assert "people_discovery" in queries
    assert "incumbent_and_tenders" in queries
    assert len(queries["people_discovery"]) >= 5

    ciso_query = next((q for q in queries["people_discovery"] if q["role"] == "CISO"), None)
    assert ciso_query is not None
    assert 'site:linkedin.com/in "State Bank of India"' in ciso_query["query"]
    assert "google.com/search?q=" in ciso_query["search_url"]
    print("      ✓ Google X-Ray generator passed.")


def test_scoring_rubric():
    print("[5/6] Testing 100-point signal scoring logic and action tiers...")
    test_account = {
        "account_id": "acc_sbi_test",
        "company_name": "State Bank of India",
        "industry": "BFSI - Banking",
        "tier": 1,
        "geography": "India",
        "headcount_range": "10,000+",
        "est_engineering_team": 500,
        "incumbent_tool": "WSO2",
        "signals": [
            {
                "signal_type": "tender",
                "title": "GeM RFP for Enterprise API Gateway",
                "summary": "State Bank of India invites bids for on-premise Zero Trust API Gateway with Cert-IN compliance.",
                "source_url": "https://gem.gov.in/tenders/sbi_test",
                "incumbents_detected": ["WSO2"],
                "compliance_signals": ["Zero Trust", "Cert-IN", "On-Prem"]
            }
        ]
    }

    scored = evaluate_account(test_account)
    assert scored["score"] >= 80, f"Expected score >= 80, got {scored['score']}"
    assert scored["status"] == "outreach_now"
    assert scored["score_breakdown"]["regulated_industry"] == 25
    assert scored["score_breakdown"]["sovereignty_need"] == 20
    assert scored["score_breakdown"]["active_programme"] == 20
    assert scored["score_breakdown"]["geography"] == 10
    assert scored["score_breakdown"]["engineering_scale"] == 10
    assert sum(scored["score_breakdown"].values()) == scored["score"]
    print(f"      ✓ 100-point scoring passed (Calculated score: {scored['score']}/100, Tier: {scored['status']}).")


def test_end_to_end_pipeline():
    print("[6/6] Testing end-to-end pipeline execution and export artifacts...")
    with tempfile.TemporaryDirectory() as tmpdir:
        res = run_pipeline(
            sources_path="config/sources.json",
            icp_path="config/default_icp.json",
            output_dir=tmpdir,
            use_browser=False,
            limit=10
        )

        assert res["total"] == 10
        assert res["outreach_now"] > 0
        assert os.path.exists(res["json_path"])
        assert os.path.exists(res["csv_path"])
        assert os.path.exists(res["summary_path"])

        # Validate JSON content
        with open(res["json_path"], "r", encoding="utf-8") as f:
            leads = json.load(f)
            assert len(leads) == 10
            assert "score" in leads[0]
            assert "status" in leads[0]
            assert "google_xray_queries" in leads[0]

        # Validate CSV content
        with open(res["csv_path"], "r", encoding="utf-8") as f:
            csv_lines = [line.strip() for line in f if line.strip()]
            assert len(csv_lines) == 11  # Header + 10 leads
            assert "account,industry,tier" in csv_lines[0]

        # Validate Markdown summary
        with open(res["summary_path"], "r", encoding="utf-8") as f:
            md_text = f.read()
            assert "Sales Prospecting Intelligence Report" in md_text
            assert "Immediate Outreach Targets" in md_text

    print("      ✓ End-to-end pipeline and exports verified successfully.")


def main():
    print("\n========================================================")
    print("Sales Prospecting Toolkit — Self-Check Validation Suite")
    print("========================================================")
    test_account_normalization_and_discovery()
    test_recruiter_and_competitor_filtering()
    test_incumbent_and_compliance_extraction()
    test_google_xray_generator()
    test_scoring_rubric()
    test_end_to_end_pipeline()
    print("========================================================")
    print("ALL 6 CHECKS PASSED SUCCESSFULLY (0 errors, 100% verified)")
    print("========================================================\n")


if __name__ == "__main__":
    main()

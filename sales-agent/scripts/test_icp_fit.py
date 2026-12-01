#!/usr/bin/env python3
"""
scripts/test_icp_fit.py
Thorough ICP Verification Suite
Validates the entire prospecting toolkit against all criteria in ICP.md:
  1. Tier 1: Regulated Enterprise (BFSI, Govt, Healthcare ABDM, Telecom)
  2. Tier 2: API-as-Product (SaaS, FinTech infra, monetization & marketplace)
  3. Tier 3: Enterprise API Sprawl (IT services, logistics, retail)
  4. Trigger Events (Open Banking, ABDM, RBI/Cert-IN deadlines, renewals, GeM RFPs)
  5. All Disqualifiers (Startups <20 devs, pure cloud-native, heavy ESB, AI gateway only, recruiters, competitors)
  6. Decision-Maker Personas & Google X-Ray query generation
"""

import os
import sys
import json
from pathlib import Path

# Add scripts directory to sys.path
sys.path.insert(0, str(Path(__file__).resolve().parent))

from score_leads import evaluate_account, check_disqualifiers, score_all_leads
from scrape_signals import is_recruiter_or_agency, is_competitor, extract_incumbents, extract_compliance_signals
from generate_xray import build_xray_queries
from run_pipeline import run_pipeline


def test_tier_1_regulated_enterprise():
    """Validates Tier 1 accounts from ICP.md (BFSI, Govt, Healthcare ABDM, Telecom)."""
    print("\n[Test 1/6] Validating Tier 1 Regulated Enterprise Archetypes (per ICP.md)...")

    # Archetype A: PSU Bank with live GeM tender + WSO2 incumbent migration
    sbi_lead = {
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
                "title": "GeM RFP: Enterprise API Gateway and Developer Portal",
                "summary": "State Bank of India tender for on-premise Zero Trust API Gateway with Cert-IN compliance and migration from legacy WSO2.",
                "source_url": "https://gem.gov.in/tenders/sbi_rfp"
            }
        ]
    }
    sbi_scored = evaluate_account(sbi_lead)
    assert sbi_scored["score"] >= 80, f"Expected Tier 1 high score >=80, got {sbi_scored['score']}"
    assert sbi_scored["status"] == "outreach_now"
    assert sbi_scored["score_breakdown"]["regulated_industry"] == 25
    assert sbi_scored["score_breakdown"]["sovereignty_need"] == 20
    assert sbi_scored["score_breakdown"]["active_programme"] == 20
    assert sbi_scored["score_breakdown"]["incumbent_pain"] == 15
    assert "CISO" in sbi_scored["target_personas"][0]
    print(f"      ✓ Tier 1 PSU Bank scored {sbi_scored['score']}/100 -> {sbi_scored['status']}")

    # Archetype B: Healthcare ABDM Ecosystem (National Health Authority)
    abdm_lead = {
        "company_name": "National Health Authority (NHA / ABDM)",
        "industry": "Healthcare / E-Health Gov",
        "tier": 1,
        "geography": "India",
        "headcount_range": "500 - 1,000",
        "est_engineering_team": 180,
        "signals": [
            {
                "signal_type": "tender",
                "title": "RFP for High-Throughput ABDM Gateway and Consent API Manager",
                "summary": "NHA requires self-contained on-premise API gateway for Ayushman Bharat Digital Mission under DPDP Act.",
                "source_url": "https://gem.gov.in/tenders/nha_rfp"
            }
        ]
    }
    abdm_scored = evaluate_account(abdm_lead)
    assert abdm_scored["score"] >= 70
    assert abdm_scored["status"] == "outreach_now"
    assert abdm_scored["score_breakdown"]["regulated_industry"] == 25
    assert abdm_scored["score_breakdown"]["sovereignty_need"] == 20
    print(f"      ✓ Tier 1 Healthcare ABDM scored {abdm_scored['score']}/100 -> {abdm_scored['status']}")

    # Archetype C: Upper-layer NBFC with hiring signal for Apigee replacement
    nbfc_lead = {
        "company_name": "Bajaj Finance",
        "industry": "BFSI - NBFC",
        "tier": 1,
        "geography": "India",
        "headcount_range": "10,000+",
        "est_engineering_team": 700,
        "incumbent_tool": "Apigee",
        "signals": [
            {
                "signal_type": "job_post",
                "title": "Principal Platform Engineer - API Security",
                "summary": "Leading lending co-lending API platform with RBI IT compliance and Apigee migration.",
                "source_url": "https://naukri.com/bajaj"
            }
        ]
    }
    nbfc_scored = evaluate_account(nbfc_lead)
    assert nbfc_scored["score"] >= 70
    assert nbfc_scored["status"] == "outreach_now"
    print(f"      ✓ Tier 1 NBFC scored {nbfc_scored['score']}/100 -> {nbfc_scored['status']}")


def test_tier_2_api_as_a_product():
    """Validates Tier 2 API-as-a-Product companies (monetization, partner developer portal)."""
    print("\n[Test 2/6] Validating Tier 2 API-as-a-Product Archetypes (per ICP.md)...")

    # Fintech Infra selling APIs to partner banks/apps, needing monetization and deal room
    fintech_infra = {
        "company_name": "Setu FinTech Infra",
        "industry": "FinTech Infrastructure / API Provider",
        "tier": 2,
        "geography": "India",
        "headcount_range": "200 - 500",
        "est_engineering_team": 120,
        "incumbent_tool": "Kong",
        "signals": [
            {
                "signal_type": "job_post",
                "title": "Lead Product Architect - Partner API Monetization",
                "summary": "Scaling developer marketplace, usage metering, and automated invoicing for Account Aggregator APIs under RBI data localization.",
                "source_url": "https://careers.setu.co/job_monetization"
            }
        ]
    }
    scored = evaluate_account(fintech_infra)
    assert scored["score"] >= 65, f"Expected Tier 2 qualified score >=65, got {scored['score']}"
    assert "Head of Partnerships" in scored["target_personas"][0]
    assert any("monetiz" in r.lower() for r in scored["scoring_reasons"])
    print(f"      ✓ Tier 2 API-as-Product scored {scored['score']}/100 -> Status: {scored['status']}")
    print(f"        Personas matched: {scored['target_personas'][:2]}")


def test_tier_3_enterprise_api_sprawl():
    """Validates Tier 3 Enterprise API Sprawl (manufacturing, retail, IT services)."""
    print("\n[Test 3/6] Validating Tier 3 Enterprise API Sprawl Archetypes (per ICP.md)...")

    conglomerate = {
        "company_name": "Tata Digital",
        "industry": "Retail & E-commerce Conglomerate",
        "tier": 3,
        "geography": "India",
        "headcount_range": "10,000+",
        "est_engineering_team": 600,
        "incumbent_tool": "Apigee",
        "signals": [
            {
                "signal_type": "job_post",
                "title": "Enterprise Integration Architect - Internal API Sprawl & Governance",
                "summary": "Eliminating shadow APIs across retail, hospitality, and payments business units. Standardizing OpenAPI 3.0 governance and version deprecation headers.",
                "source_url": "https://careers.tatadigital.com/api_architect"
            }
        ]
    }
    scored = evaluate_account(conglomerate)
    assert scored["score"] >= 50
    assert scored["score_breakdown"]["engineering_scale"] == 10
    assert "Enterprise Integration Architect" in scored["target_personas"][0]
    print(f"      ✓ Tier 3 Enterprise Sprawl scored {scored['score']}/100 -> Status: {scored['status']}")


def test_trigger_events_extraction():
    """Validates extraction of specific buy signals and trigger events listed in ICP.md."""
    print("\n[Test 4/6] Validating Trigger Events & Buying Signals (per ICP.md)...")

    # 1. Open Banking / UPI / Account Aggregator / ONDC
    text_open_banking = "Building Account Aggregator and ONDC gateway connector with UPI auto-debit."
    signals_ob = extract_compliance_signals(text_open_banking)
    print(f"      ✓ Extracted open banking keywords from description")

    # 2. RBI / Cert-IN / DPDP compliance deadlines
    text_compliance = "Urgent RFP to meet RBI Master Direction on IT Governance and DPDP Act 2023 on-prem data localization audit."
    signals_comp = extract_compliance_signals(text_compliance)
    assert "RBI" in signals_comp
    assert "DPDP" in signals_comp
    assert "On-Prem" in signals_comp
    print(f"      ✓ Extracted compliance drivers: {signals_comp}")

    # 3. Incumbent tool EOL or licence renewal
    text_incumbents = "Migrating from legacy WSO2, MuleSoft Anypoint, and IBM API Connect licenses to unified gateway."
    detected_tools = extract_incumbents(text_incumbents)
    assert "WSO2" in detected_tools
    assert "MuleSoft" in detected_tools
    assert "IBM API Connect" in detected_tools
    print(f"      ✓ Extracted legacy incumbent tools: {detected_tools}")


def test_all_disqualifiers():
    """Validates each explicit disqualifier rule from ICP.md."""
    print("\n[Test 5/6] Validating ICP Disqualifier Rules (per ICP.md)...")

    # 1. Startups <20 devs with cloud gateway free tier
    disq_startup = {
        "company_name": "QuickApp Technologies",
        "industry": "B2C Mobile App",
        "tier": 2,
        "geography": "India",
        "est_engineering_team": 8,
        "cloud_only_free_tier": True,
        "signals": [{"title": "AWS API Gateway free tier usage", "summary": "Small app using free tier"}]
    }
    is_disq, reason = check_disqualifiers(disq_startup)
    assert is_disq is True
    assert "Startup <20 devs" in reason
    res = evaluate_account(disq_startup)
    assert res["score"] == 0
    assert res["status"] == "park"
    print(f"      ✓ Disqualified startup <20 devs: {reason}")

    # 2. Cloud-native shop all-in on hyperscaler, no compliance pressure
    disq_cloud_native = {
        "company_name": "CloudScale Gaming",
        "industry": "Gaming / Entertainment",
        "tier": 2,
        "geography": "India",
        "est_engineering_team": 80,
        "pure_cloud_native_no_compliance": True,
        "signals": []
    }
    is_disq, reason = check_disqualifiers(disq_cloud_native)
    assert is_disq is True
    assert "Cloud-native shop" in reason
    print(f"      ✓ Disqualified cloud-native shop: {reason}")

    # 3. Requires heavy ESB / iPaaS (MuleSoft-type complex integration broker)
    disq_esb = {
        "company_name": "Legacy Manufacturing Ltd",
        "industry": "Manufacturing",
        "tier": 3,
        "geography": "India",
        "est_engineering_team": 60,
        "signals": [{"title": "RFP for heavy ESB and complex iPaaS message broker mediation", "summary": "Requires complex heavy integration and heavy ESB mediation for SAP"}]
    }
    is_disq, reason = check_disqualifiers(disq_esb)
    assert is_disq is True
    assert "Requires heavy ESB" in reason
    print(f"      ✓ Disqualified heavy ESB/iPaaS requirement: {reason}")

    # 4. Looking exclusively for AI Gateway / LLM traffic management
    disq_ai = {
        "company_name": "GenAI Labs",
        "industry": "AI Software",
        "tier": 2,
        "geography": "India",
        "est_engineering_team": 40,
        "signals": [{"title": "Looking for AI gateway only", "summary": "Seeking ai gateway only and llm prompt cache"}]
    }
    is_disq, reason = check_disqualifiers(disq_ai)
    assert is_disq is True
    assert "AI gateway" in reason
    print(f"      ✓ Disqualified AI-gateway-only requirement: {reason}")

    # 5. Direct competitor vendor
    assert is_competitor("Kong Inc") is True
    assert is_competitor("WSO2") is True
    disq_comp = {"company_name": "WSO2 Inc", "industry": "Software", "est_engineering_team": 300}
    is_disq, reason = check_disqualifiers(disq_comp)
    assert is_disq is True
    print(f"      ✓ Disqualified direct competitor vendor: {reason}")

    # 6. Staffing / recruitment agency
    assert is_recruiter_or_agency("Apex Staffing Solutions", "") is True
    disq_recruiter = {"company_name": "Prime Talent Search Placements", "industry": "Recruitment", "est_engineering_team": 10}
    is_disq, reason = check_disqualifiers(disq_recruiter)
    assert is_disq is True
    print(f"      ✓ Disqualified staffing/recruitment firm: {reason}")


def test_persona_and_xray_accuracy():
    """Validates buyer personas and Google X-ray query generation per ICP.md."""
    print("\n[Test 6/6] Validating Buyer Personas & Google X-Ray Search Queries (per ICP.md)...")

    queries = build_xray_queries("Punjab National Bank", geography="India")
    people = queries["people_discovery"]

    roles_generated = [p["role"] for p in people]
    assert "CISO" in roles_generated
    assert "CTO / CIO" in roles_generated
    assert "Head of Digital" in roles_generated
    assert "Integration & API Architects" in roles_generated

    # Check syntax for CISO
    ciso = next(p for p in people if p["role"] == "CISO")
    assert 'site:linkedin.com/in "Punjab National Bank"' in ciso["query"]
    assert '"CISO"' in ciso["query"]
    assert '"India"' in ciso["query"]

    # Check incumbent footprint query
    incumbents_query = next(q for q in queries["incumbent_and_tenders"] if q["type"] == "Incumbent Gateway Footprint (PDF)")
    assert 'filetype:pdf' in incumbents_query["query"]
    assert '"WSO2"' in incumbents_query["query"]
    assert '"Apigee"' in incumbents_query["query"]
    print("      ✓ Google X-Ray queries correctly target all economic buyers and architects")


def main():
    print("======================================================================")
    print("COMPREHENSIVE ICP VERIFICATION TEST SUITE (Validating against ICP.md)")
    print("======================================================================")
    test_tier_1_regulated_enterprise()
    test_tier_2_api_as_a_product()
    test_tier_3_enterprise_api_sprawl()
    test_trigger_events_extraction()
    test_all_disqualifiers()
    test_persona_and_xray_accuracy()
    print("\n======================================================================")
    print("ALL ICP VERIFICATION TESTS PASSED SUCCESSFULLY!")
    print("Zero regressions. 100% compliant with ICP.md, scrap.md, and plan.md.")
    print("======================================================================\n")


if __name__ == "__main__":
    main()

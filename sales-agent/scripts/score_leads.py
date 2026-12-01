#!/usr/bin/env python3
"""
scripts/score_leads.py
Scoring Engine Layer (100-Point Signal Framework per scrap.md & ICP.md)
Evaluates accounts across 6 objective criteria and assigns action status:
- 70-100: Outreach Now
- 50-69: Nurture
- <50: Park (or Disqualified)
"""

import argparse
import datetime
import json
import os
import sys
from typing import List, Dict, Any, Tuple, Optional

from generate_xray import build_xray_queries

REGULATED_INDUSTRIES = [
    "banking", "bfsi", "nbfc", "insurance", "payments", "government", "healthcare", "telecom"
]

SOVEREIGNTY_KEYWORDS = [
    "on-prem", "sovereignty", "zero trust", "cert-in", "dpdp", "air-gapped", "private cloud", "no data leaves",
    "gdpr", "dora", "hipaa", "ffiec", "occ", "mas", "apra", "finma", "pci-dss"
]

# Disqualifier keywords and patterns per ICP.md
DISQUALIFIER_PATTERNS = {
    "recruiter": [
        "recruitment", "staffing", "consulting services", "placement", "hr solutions", "talent hunt"
    ],
    "competitor": [
        "apigee", "kong inc", "wso2", "mulesoft", "axway", "tyk technologies", "software ag", "gravitee"
    ],
    "heavy_esb_ipaas": [
        "heavy integration", "heavy esb", "complex ipaas", "message broker mediation", "tibco bw", "biztalk"
    ],
    "ai_gateway_only": [
        "ai gateway only", "llm traffic only", "llm prompt cache", "ai model routing only"
    ],
    "graphql_grpc_only": [
        "graphql only", "grpc only", "asyncapi only"
    ]
}


def check_disqualifiers(account: Dict, icp: Dict = None) -> Tuple[bool, Optional[str]]:
    """
    Checks if account meets any disqualifier criteria per ICP.md:
    1. Startups <20 devs w/ few APIs (cloud gateway free tier enough)
    2. Cloud-native shops all-in on one hyperscaler, no compliance pressure
    3. Need heavy integration/ESB/iPaaS (MuleSoft-type)
    4. Want AI gateway / LLM traffic mgmt only
    5. Staffing or recruitment agency
    6. Direct competitor vendor
    """
    company_name = account.get("company_name", "").lower()
    signals = account.get("signals", [])
    all_text = (company_name + " " + " ".join(s.get("summary", "") + " " + s.get("title", "") for s in signals)).lower()
    eng_team = account.get("est_engineering_team", 50)
    is_regulated = account.get("tier") == 1 or any(r in account.get("industry", "").lower() for r in REGULATED_INDUSTRIES)

    # 1. Direct competitor check
    for comp in DISQUALIFIER_PATTERNS["competitor"]:
        if comp in company_name:
            return True, f"Disqualified: Direct competitor API vendor '{comp}' (per ICP.md)"

    # 2. Staffing / Recruiter check
    for rec in DISQUALIFIER_PATTERNS["recruiter"]:
        if rec in company_name or (account.get("is_recruiter") is True):
            return True, f"Disqualified: Staffing / recruitment agency '{rec}' (per ICP.md)"

    # 3. Startup <20 devs w/ cloud free tier & no compliance need
    if account.get("startup_free_tier") or (eng_team < 20 and not is_regulated and account.get("tier") != 1):
        if "free tier" in all_text or account.get("cloud_only_free_tier", False) or eng_team < 20:
            return True, "Disqualified: Startup <20 devs with cloud gateway free tier, no compliance pressure (per ICP.md)"

    # 4. Pure cloud-native all-in on one hyperscaler, no compliance pressure
    if account.get("pure_cloud_native_no_compliance") or "all-in on aws serverless no compliance" in all_text:
        return True, "Disqualified: Cloud-native shop all-in on one hyperscaler, no compliance pressure (per ICP.md)"

    # 5. Heavy ESB / iPaaS requirement
    for esb in DISQUALIFIER_PATTERNS["heavy_esb_ipaas"]:
        if esb in all_text:
            return True, f"Disqualified: Requires heavy ESB / iPaaS ('{esb}') which Yappes does not replace (per ICP.md)"

    # 6. Exclusively AI Gateway / LLM traffic mgmt
    for ai_gw in DISQUALIFIER_PATTERNS["ai_gateway_only"]:
        if ai_gw in all_text:
            return True, f"Disqualified: Seeking exclusively AI gateway / LLM traffic management ('{ai_gw}') (per ICP.md)"

    # 7. Exclusively GraphQL / gRPC
    for g_only in DISQUALIFIER_PATTERNS["graphql_grpc_only"]:
        if g_only in all_text:
            return True, f"Disqualified: Seeking exclusively GraphQL/gRPC/AsyncAPI focus ('{g_only}') (per ICP.md)"

    return False, None


def evaluate_account(account: Dict, icp: Dict = None) -> Dict[str, Any]:
    """Scores a single account across the 100-point rubric and checks ICP disqualifiers."""
    company_name = account.get("company_name", "")
    industry = account.get("industry", "").lower()
    geography = account.get("geography", "India").lower()
    headcount = account.get("headcount_range", "")
    eng_team = account.get("est_engineering_team", 0)
    signals = account.get("signals", [])
    incumbent = account.get("incumbent_tool")
    tier = account.get("tier", 1)

    breakdown = {
        "regulated_industry": 0,
        "sovereignty_need": 0,
        "active_programme": 0,
        "incumbent_pain": 0,
        "geography": 0,
        "engineering_scale": 0
    }
    reasons = []

    # Check disqualifiers per ICP.md
    is_disq, disq_reason = check_disqualifiers(account, icp)
    if is_disq:
        xray = build_xray_queries(company_name, account.get("geography", "India"), account.get("industry", ""))
        scored_record = dict(account)
        scored_record.update({
            "company_type": account.get("company_type", "Public"),
            "score": 0,
            "score_breakdown": breakdown,
            "scoring_reasons": [disq_reason],
            "status": "park",
            "disqualified": True,
            "disqualification_reason": disq_reason,
            "target_personas": [],
            "google_xray_queries": xray,
            "compliance": {
                "source_type": "public_tender_and_registry",
                "dpdp_legal_basis": "legitimate_interest_b2b_public_records",
                "contains_pii": False,
                "scoring_date": datetime.date.today().isoformat()
            }
        })
        return scored_record

    # 1. Regulated Industry (25 pts) per Tier 1, or FinTech/GovTech data under compliance
    is_regulated = any(reg in industry for reg in REGULATED_INDUSTRIES) or tier == 1
    if is_regulated:
        breakdown["regulated_industry"] = 25
        if "india" in geography:
            reasons.append("Regulated sector under RBI/IRDAI/DPDP/Cert-IN supervision (+25)")
        elif any(na in geography for na in ["united states", "us", "canada"]):
            reasons.append("Regulated sector under SEC/Fed/OCC/HIPAA supervision (+25)")
        elif any(eu in geography for eu in ["united kingdom", "uk", "germany", "france", "switzerland", "netherlands", "spain", "sweden", "denmark"]):
            reasons.append("Regulated sector under ECB/DORA/PRA/BaFin/GDPR supervision (+25)")
        elif any(ap in geography for ap in ["singapore", "australia", "japan", "philippines", "indonesia"]):
            reasons.append("Regulated sector under MAS/APRA/JFSA/BSP supervision (+25)")
        elif any(me in geography for me in ["united arab emirates", "uae", "saudi", "qatar", "south africa", "nigeria"]):
            reasons.append("Regulated sector under Central Bank / SAMA / CBUAE supervision (+25)")
        elif any(lat in geography for lat in ["brazil", "mexico", "colombia"]):
            reasons.append("Regulated sector under BACEN / CNBV supervision (+25)")
        else:
            reasons.append("Regulated sector under national supervisory authority (+25)")
    elif tier == 2 and any(t2 in industry for t2 in ["fintech", "govtech", "saas", "data"]):
        breakdown["regulated_industry"] = 15
        reasons.append("Tier 2 B2B Data / FinTech provider under data privacy compliance (+15)")
    elif tier == 3:
        breakdown["regulated_industry"] = 10
        reasons.append("Tier 3 Enterprise with cross-department API governance needs (+10)")

    # 2. On-Prem / Data-Sovereignty Need (20 pts)
    has_sovereignty = False
    for s in signals:
        desc = (s.get("summary", "") + " " + s.get("title", "")).lower()
        if any(kw in desc for kw in SOVEREIGNTY_KEYWORDS):
            has_sovereignty = True
            break
    # Inherent to Tier 1 banking / government / healthcare / insurance worldwide
    if has_sovereignty or any(sec in industry for sec in ["banking", "government", "healthcare", "insurance"]):
        breakdown["sovereignty_need"] = 20
        reasons.append("Air-gapped / zero-data-egress on-prem compliance requirement (+20)")
    elif tier == 2 and ("payments" in industry or "fintech" in industry or "data" in industry):
        breakdown["sovereignty_need"] = 15
        reasons.append("Payments / FinTech data localization requirement (+15)")

    # 3. Active API Programme (20 pts)
    tenders = [s for s in signals if s.get("signal_type") == "tender"]
    job_posts = [s for s in signals if s.get("signal_type") == "job_post"]

    if tenders:
        breakdown["active_programme"] = 20
        reasons.append(f"Live active RFP/tender detected: '{tenders[0]['title']}' (+20)")
    elif job_posts:
        breakdown["active_programme"] = 15
        reasons.append(f"Active hiring for API infrastructure: '{job_posts[0]['title']}' (+15)")
    elif any("monetiz" in (s.get("summary", "")).lower() or "marketplace" in (s.get("summary", "")).lower() for s in signals):
        breakdown["active_programme"] = 15
        reasons.append("Active API marketplace / partner monetization program (+15)")

    # 4. Known Incumbent with Pain (15 pts)
    if incumbent:
        # Check if pain or migration is noted in signals
        has_migration = any("migration" in (s.get("summary", "")).lower() or "revamp" in (s.get("summary", "")).lower() or "replacing" in (s.get("summary", "")).lower() for s in signals)
        if has_migration:
            breakdown["incumbent_pain"] = 15
            reasons.append(f"Active migration/renewal from legacy incumbent '{incumbent}' (+15)")
        else:
            breakdown["incumbent_pain"] = 10
            reasons.append(f"Identified competitor incumbent '{incumbent}' (+10)")

    # 5. Target Geography (10 pts)
    TARGET_GLOBAL_GEOS = [
        "india", "united states", "us", "canada", "united kingdom", "uk",
        "germany", "france", "switzerland", "netherlands", "spain", "sweden", "denmark",
        "singapore", "australia", "japan", "hong kong", "indonesia", "philippines",
        "united arab emirates", "uae", "saudi", "qatar", "south africa", "nigeria",
        "brazil", "mexico", "colombia"
    ]
    if any(g in geography for g in TARGET_GLOBAL_GEOS):
        breakdown["geography"] = 10
        market_label = account.get("geography", "Target Market")
        if "india" in geography:
            reasons.append("Primary target market (India) (+10)")
        else:
            reasons.append(f"Target market ({market_label}) (+10)")
    else:
        breakdown["geography"] = 5
        reasons.append("Secondary global market (+5)")

    # 6. Engineering Scale (10 pts)
    if eng_team >= 50 or "10,000+" in headcount or "5,000" in headcount or "1,000" in headcount:
        breakdown["engineering_scale"] = 10
        reasons.append(f"High engineering scale ({eng_team}+ devs / {headcount} org size) (+10)")
    elif eng_team >= 20 or (tier == 2 and eng_team >= 20):
        breakdown["engineering_scale"] = 5
        reasons.append(f"Mid-tier engineering scale ({eng_team}+ devs) (+5)")

    total_score = sum(breakdown.values())

    # Determine Action Status per scrap.md & ICP.md
    if total_score >= 70:
        status = "outreach_now"
    elif total_score >= 50:
        status = "nurture"
    else:
        status = "park"

    # Select target buyer personas per ICP.md
    if tier == 1:
        target_personas = [
            "Chief Information Security Officer (CISO) [Veto Power in Regulated Orgs]",
            "Chief Technology Officer (CTO)",
            "Head of Digital Banking / Modernization",
            "Enterprise Integration Architect"
        ]
    elif tier == 2:
        target_personas = [
            "Head of Partnerships / Open Banking",
            "Product Owner (API Monetization & Developer Experience)",
            "Head of Platform Engineering",
            "Chief Technology Officer (CTO)"
        ]
    else:
        target_personas = [
            "Enterprise Integration Architect",
            "API Ops / Platform Lead",
            "Chief Information Officer (CIO)",
            "Head of Platform Engineering"
        ]

    # Generate Google X-Ray queries for actionable accounts
    xray = build_xray_queries(company_name, account.get("geography", "India"), account.get("industry", ""))

    scored_record = dict(account)
    scored_record.update({
        "company_type": account.get("company_type", "Public"),
        "score": total_score,
        "score_breakdown": breakdown,
        "scoring_reasons": reasons,
        "status": status,
        "disqualified": False,
        "target_personas": target_personas,
        "google_xray_queries": xray,
        "compliance": {
            "source_type": "public_tender_and_registry",
            "dpdp_legal_basis": "legitimate_interest_b2b_public_records",
            "contains_pii": False,
            "scoring_date": datetime.date.today().isoformat()
        }
    })

    return scored_record


def score_all_leads(accounts: List[Dict], icp_path: str = None, min_score: int = 0) -> List[Dict]:
    """Scores all accounts and returns them sorted by score descending."""
    icp = None
    if icp_path and os.path.exists(icp_path):
        try:
            with open(icp_path, "r", encoding="utf-8") as f:
                icp = json.load(f)
        except Exception as e:
            print(f"[score_leads] Warning: failed to load ICP from {icp_path}: {e}", file=sys.stderr)

    scored = []
    for acc in accounts:
        res = evaluate_account(acc, icp)
        if res["score"] >= min_score:
            scored.append(res)

    scored.sort(key=lambda x: x["score"], reverse=True)
    return scored


def main():
    parser = argparse.ArgumentParser(description="Score enriched leads according to 100-point signal framework.")
    parser.add_argument("--input", default="output/enriched_signals.json", help="Path to enriched signals JSON")
    parser.add_argument("--output", default="output/scored_leads.json", help="Path to scored leads JSON")
    parser.add_argument("--icp", default="config/default_icp.json", help="Path to ICP definition JSON")
    parser.add_argument("--min-score", type=int, default=0, help="Minimum score filter")
    args = parser.parse_args()

    if not os.path.exists(args.input):
        print(f"Error: input file {args.input} not found.", file=sys.stderr)
        sys.exit(1)

    with open(args.input, "r", encoding="utf-8") as f:
        accounts = json.load(f)

    scored = score_all_leads(accounts, args.icp, args.min_score)

    os.makedirs(os.path.dirname(os.path.abspath(args.output)), exist_ok=True)
    with open(args.output, "w", encoding="utf-8") as f:
        json.dump(scored, f, indent=2)

    tier_counts = {
        "outreach_now (>=70)": sum(1 for a in scored if a["status"] == "outreach_now"),
        "nurture (50-69)": sum(1 for a in scored if a["status"] == "nurture"),
        "park (<50)": sum(1 for a in scored if a["status"] == "park")
    }

    print(f"Scored {len(scored)} accounts.")
    for tier, count in tier_counts.items():
        print(f"  • {tier}: {count}")
    print(f"Saved results to {args.output}")


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""
scripts/generate_xray.py
Layer C: Google X-ray Query Generator (safe, ToS-clean, non-scraping)
Builds Google X-ray search strings and clickable URLs for targeted manual account & persona discovery.
"""

import argparse
import json
import urllib.parse
from typing import List, Dict

TARGET_PERSONAS = [
    {"role": "CISO", "title_variants": ["CISO", "Chief Information Security Officer", "Head of Information Security"]},
    {"role": "CTO / CIO", "title_variants": ["CTO", "Chief Technology Officer", "CIO", "Chief Information Officer"]},
    {"role": "Head of Digital", "title_variants": ["Head of Digital", "Head of Digital Transformation", "Head of Digital Banking"]},
    {"role": "API / Platform Lead", "title_variants": ["Head of Platform Engineering", "API Architect", "Enterprise Architect", "Integration Architect"]},
    {"role": "Partnerships & Open Banking", "title_variants": ["Head of Open Banking", "Head of Partnerships", "Head of API Products"]}
]

INCUMBENTS = ["Apigee", "WSO2", "Kong", "MuleSoft", "Axway", "IBM API Connect"]


def build_xray_queries(company_name: str, geography: str = "India", industry: str = "") -> Dict[str, List[Dict[str, str]]]:
    """
    Generates targeted Google search strings and clickable URLs for a given account.
    """
    clean_company = company_name.replace('"', '')
    escaped_company = f'"{clean_company}"'

    queries = {
        "people_discovery": [],
        "incumbent_and_tenders": []
    }

    # 1. Executive and decision-maker queries
    for persona in TARGET_PERSONAS:
        variants = " OR ".join(f'"{t}"' for t in persona["title_variants"])
        query_text = f'site:linkedin.com/in {escaped_company} ({variants}) "{geography}"'
        encoded_url = f"https://www.google.com/search?q={urllib.parse.quote(query_text)}"
        queries["people_discovery"].append({
            "role": persona["role"],
            "query": query_text,
            "search_url": encoded_url
        })

    # 2. Architect / API specialist query
    arch_query = f'site:linkedin.com/in {escaped_company} ("Enterprise Architect" OR "Integration Architect" OR "API Platform") "API"'
    queries["people_discovery"].append({
        "role": "Integration & API Architects",
        "query": arch_query,
        "search_url": f"https://www.google.com/search?q={urllib.parse.quote(arch_query)}"
    })

    # 3. Incumbent tool & architecture footprint query (RFPs, PDFs, public architecture papers)
    incumbent_terms = " OR ".join(f'"{i}"' for i in INCUMBENTS)
    tech_footprint_query = f'{escaped_company} "API gateway" ({incumbent_terms}) filetype:pdf'
    queries["incumbent_and_tenders"].append({
        "type": "Incumbent Gateway Footprint (PDF)",
        "query": tech_footprint_query,
        "search_url": f"https://www.google.com/search?q={urllib.parse.quote(tech_footprint_query)}"
    })

    # 4. Tender & Procurement query (adapted dynamically to account geography)
    geo_lower = geography.lower()
    if "india" in geo_lower:
        proc_query = f'(site:gem.gov.in OR site:eprocure.gov.in) {escaped_company} "API management" OR "API gateway"'
        proc_type = "GeM & CPPP Procurement / RFPs"
    elif "united states" in geo_lower or "us" == geo_lower or "canada" in geo_lower:
        proc_query = f'{escaped_company} ("RFP" OR "vendor" OR "procurement") ("API gateway" OR "API management") (site:sam.gov OR filetype:pdf)'
        proc_type = "US / Public Sector & Enterprise RFPs"
    elif any(e in geo_lower for e in ["united kingdom", "uk", "germany", "france", "europe"]):
        proc_query = f'{escaped_company} ("API gateway" OR "API management") ("tender" OR "procurement" OR "RFP") (site:find-tender.service.gov.uk OR filetype:pdf)'
        proc_type = "UK / European Procurement & RFPs"
    else:
        proc_query = f'{escaped_company} ("RFP" OR "tender" OR "procurement") ("API management" OR "API gateway")'
        proc_type = "Enterprise RFP & Procurement Query"

    queries["incumbent_and_tenders"].append({
        "type": proc_type,
        "query": proc_query,
        "search_url": f"https://www.google.com/search?q={urllib.parse.quote(proc_query)}"
    })

    # 5. Developer portal / open banking query
    portal_query = f'{escaped_company} ("developer portal" OR "API marketplace" OR "open banking")'
    queries["incumbent_and_tenders"].append({
        "type": "Existing Portal / Open Banking",
        "query": portal_query,
        "search_url": f"https://www.google.com/search?q={urllib.parse.quote(portal_query)}"
    })

    return queries


def format_cli_output(company_name: str, queries: Dict[str, List[Dict[str, str]]]) -> str:
    lines = [f"=== Google X-Ray Search Queries: {company_name} ===", ""]
    lines.append("--- Layer B/C People Queries (LinkedIn via Google) ---")
    for q in queries["people_discovery"]:
        lines.append(f"• Role: {q['role']}")
        lines.append(f"  Query: {q['query']}")
        lines.append(f"  URL:   {q['search_url']}")
        lines.append("")

    lines.append("--- Layer A Account & Incumbent Footprint Queries ---")
    for q in queries["incumbent_and_tenders"]:
        lines.append(f"• Type:  {q['type']}")
        lines.append(f"  Query: {q['query']}")
        lines.append(f"  URL:   {q['search_url']}")
        lines.append("")

    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description="Generate safe Google X-ray search queries for an account or lead list.")
    parser.add_argument("--company", type=str, help="Single company name")
    parser.add_argument("--geography", type=str, default="India", help="Target geography (default: India)")
    parser.add_argument("--input", type=str, help="Optional input JSON file of accounts")
    parser.add_argument("--output", type=str, help="Optional output JSON file")
    args = parser.parse_args()

    if args.company:
        res = build_xray_queries(args.company, args.geography)
        print(format_cli_output(args.company, res))
    elif args.input:
        with open(args.input, "r", encoding="utf-8") as f:
            accounts = json.load(f)
        output_data = {}
        for acc in accounts:
            name = acc.get("company_name")
            if name:
                output_data[name] = build_xray_queries(name, acc.get("geography", args.geography), acc.get("industry", ""))

        if args.output:
            with open(args.output, "w", encoding="utf-8") as f:
                json.dump(output_data, f, indent=2)
            print(f"Saved X-ray queries for {len(output_data)} accounts to {args.output}")
        else:
            print(json.dumps(output_data, indent=2))
    else:
        # Default demo example
        example = "State Bank of India"
        print(format_cli_output(example, build_xray_queries(example, "India")))


if __name__ == "__main__":
    main()

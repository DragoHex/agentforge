#!/usr/bin/env python3
"""
scripts/run_pipeline.py
Unified Prospecting Pipeline Runner
Executes end-to-end:
  1. Layer A Account Discovery from public registries
  2. Public Signal & Tender Scraping (Browser-assisted or HTTP) with strict recruiter filtering
  3. 100-Point Signal Scoring per scrap.md
  4. Layer C Google X-Ray query generation
  5. Export to leads.json, leads.csv, and leads_summary.md
"""

import argparse
import csv
import datetime
import json
import os
import sys
from pathlib import Path

# Local module imports
from discover_accounts import discover_accounts
from scrape_signals import enrich_accounts_with_signals
from score_leads import score_all_leads


def export_csv(scored_leads: list, csv_path: str):
    """Exports scored leads to flat CSV format for CRM ingestion conforming to Section 6 of scrap.md."""
    headers = [
        "account",
        "industry",
        "tier",
        "company_type",
        "geography",
        "signal",
        "signal_source_url",
        "incumbent_tool",
        "target_titles",
        "score",
        "status",
        "last_touched",
        "dpdp_basis"
    ]

    with open(csv_path, "w", newline="", encoding="utf-8") as f:
        writer = csv.writer(f)
        writer.writerow(headers)

        for lead in scored_leads:
            signals = lead.get("signals", [])
            primary_signal = signals[0]["title"] if signals else "Registry discovery"
            source_url = signals[0]["source_url"] if signals else lead.get("registry_source", "")
            titles_str = " | ".join(lead.get("target_personas", [])[:3])
            writer.writerow([
                lead.get("company_name", ""),
                lead.get("industry", ""),
                lead.get("tier", 1),
                lead.get("company_type", "Public"),
                lead.get("geography", ""),
                primary_signal,
                source_url,
                lead.get("incumbent_tool") or "None detected",
                titles_str,
                lead.get("score", 0),
                lead.get("status", ""),
                datetime.date.today().isoformat(),
                lead.get("compliance", {}).get("dpdp_legal_basis", "legitimate_interest_b2b")
            ])


def export_summary_markdown(scored_leads: list, md_path: str):
    """Generates an executive briefing markdown report for sales and AI agents."""
    today = datetime.date.today().isoformat()

    public_leads = [a for a in scored_leads if a.get("company_type") == "Public"]
    private_leads = [a for a in scored_leads if a.get("company_type") == "Private"]
    gov_leads = [a for a in scored_leads if a.get("company_type") == "Government / PSU"]

    outreach_targets = [a for a in scored_leads if a["status"] == "outreach_now"]
    nurture_targets = [a for a in scored_leads if a["status"] == "nurture"]
    park_targets = [a for a in scored_leads if a["status"] == "park"]

    lines = [
        f"# Global Sales Prospecting Intelligence Report — {today}",
        "",
        "Generated using ToS-clean, non-LinkedIn discovery per `scrap.md` and `ICP.md` across private and public companies globally.",
        "",
        "## Summary Metrics",
        f"- **Total Qualified Accounts Analyzed**: {len(scored_leads)}",
        f"  • **Public Listed Commercial Enterprises**: {len(public_leads)}",
        f"  • **Private Enterprises & Tech Unicorns**: {len(private_leads)}",
        f"  • **Government & Public Sector Entities**: {len(gov_leads)}",
        f"- **Immediate Outreach (Score >= 70)**: {len(outreach_targets)}",
        f"- **Nurture & Monitor (Score 50-69)**: {len(nurture_targets)}",
        f"- **Park (Score < 50)**: {len(park_targets)}",
        "",
        "---",
        "",
        "## Tier 1: Immediate Outreach Targets (Score >= 70)",
        ""
    ]

    def render_lead_block(lead, rank):
        block = [
            f"### {rank}. {lead['company_name']} (Score: {lead['score']}/100)",
            f"- **Company Type**: `{lead.get('company_type', 'Public')}` | **Geography**: {lead.get('geography', 'Global')} | **Industry**: {lead['industry']}",
            f"- **Incumbent Tool**: {lead.get('incumbent_tool') or 'Greenfield / Not Named'}",
            f"- **Engineering Team**: ~{lead.get('est_engineering_team', 'N/A')} devs (Org: {lead.get('headcount_range')})",
            "- **Key Scoring Drivers**:"
        ]
        for r in lead.get("scoring_reasons", []):
            block.append(f"  - {r}")

        signals = lead.get("signals", [])
        if signals:
            block.append("- **Detected Intent Signals**:")
            for s in signals:
                block.append(f"  - `[{s.get('signal_type', 'signal').upper()}]` **{s.get('title')}**")
                block.append(f"    - Source: {s.get('source_url')}")
                block.append(f"    - Excerpt: _{s.get('summary')}_")

        xray = lead.get("google_xray_queries", {})
        people_queries = xray.get("people_discovery", [])
        if people_queries:
            block.append("- **Google X-Ray Links (Layer C - Safe Decision Maker Discovery)**:")
            for q in people_queries[:3]:
                block.append(f"  - [{q['role']}]({q['search_url']}) — `{q['query']}`")

        block.append("")
        return block

    # 1. Global Public Commercial Enterprises
    outreach_public = [a for a in outreach_targets if a.get("company_type") == "Public"]
    lines.append(f"### Section A: Global Public Commercial Enterprises ({len(outreach_public)} targets)")
    lines.append("")
    for i, lead in enumerate(outreach_public[:20], 1):
        lines.extend(render_lead_block(lead, f"A.{i}"))

    # 2. Global Private Enterprises & Unicorns
    outreach_private = [a for a in outreach_targets if a.get("company_type") == "Private"]
    lines.append(f"### Section B: High-Growth Private Tech & FinTech Unicorns ({len(outreach_private)} targets)")
    lines.append("")
    for i, lead in enumerate(outreach_private[:15], 1):
        lines.extend(render_lead_block(lead, f"B.{i}"))

    # 3. Government & Public Sector Bodies
    outreach_gov = [a for a in outreach_targets if a.get("company_type") == "Government / PSU"]
    lines.append(f"### Section C: Regulated Public Sector & Government Bodies ({len(outreach_gov)} targets)")
    lines.append("")
    for i, lead in enumerate(outreach_gov[:10], 1):
        lines.extend(render_lead_block(lead, f"C.{i}"))

    # Overview table of remaining outreach targets
    remaining_outreach = outreach_targets[45:]
    if remaining_outreach:
        lines.append(f"### Additional Outreach Candidates ({len(remaining_outreach)} more)")
        lines.append("| Company Name | Type | Geography | Industry | Score | Incumbent | Scale |")
        lines.append("|---|---|---|---|---|---|---|")
        for lead in remaining_outreach:
            cname = lead['company_name']
            ctype = lead.get('company_type', 'Public')
            geo = lead.get('geography', '')
            ind = lead['industry']
            sc = lead['score']
            inc = lead.get('incumbent_tool') or 'None detected'
            eng = f"~{lead.get('est_engineering_team', 'N/A')} devs"
            lines.append(f"| {cname} | {ctype} | {geo} | {ind} | {sc} | {inc} | {eng} |")
        lines.append("")

    lines.append("---")
    lines.append("")
    lines.append(f"## Tier 2: Nurture & Compliance Monitoring (Score 50 - 69) ({len(nurture_targets)} targets)")
    lines.append("")
    lines.append("| Company Name | Type | Geography | Industry | Score | Incumbent | Summary Reason |")
    lines.append("|---|---|---|---|---|---|---|")
    for lead in nurture_targets[:40]:
        cname = lead['company_name']
        ctype = lead.get('company_type', 'Public')
        geo = lead.get('geography', '')
        ind = lead['industry']
        sc = lead['score']
        inc = lead.get('incumbent_tool') or 'None detected'
        reason = lead.get('scoring_reasons', [''])[0]
        lines.append(f"| {cname} | {ctype} | {geo} | {ind} | {sc} | {inc} | {reason} |")
    lines.append("")

    with open(md_path, "w", encoding="utf-8") as f:
        f.write("\n".join(lines))


def run_pipeline(
    sources_path: str = "config/sources.json",
    universe_path: str = "config/accounts_universe.json",
    icp_path: str = "config/default_icp.json",
    output_dir: str = "output",
    use_browser: bool = False,
    live_scrape: bool = True,
    min_score: int = 0,
    industry_filter: str = None,
    company_type: str = None,
    geography_filter: str = None,
    limit: int = None
) -> dict:
    """Executes the complete prospecting pipeline."""
    out_path = Path(output_dir)
    out_path.mkdir(parents=True, exist_ok=True)

    print("==========================================================")
    print("Step 1: Layer A Account Discovery (Regulator Registries)")
    print(f"Loading Universe: {universe_path}")
    print("==========================================================")
    accounts = discover_accounts(
        sources_path=sources_path,
        limit=limit,
        industry_filter=industry_filter,
        universe_path=universe_path,
        company_type=company_type,
        geography_filter=geography_filter
    )
    print(f"Discovered {len(accounts)} accounts from public registries.")

    print("\n==========================================================")
    print("Step 2: Signal Extraction & Job/Tender Scraping")
    print(f"Browser Automation Enabled: {use_browser} | Live Web Scraping: {live_scrape}")
    print("==========================================================")
    enriched = enrich_accounts_with_signals(accounts, use_browser=use_browser, live_scrape=live_scrape)
    signal_count = sum(len(a.get("signals", [])) for a in enriched)
    print(f"Extracted {signal_count} verified signals across accounts.")

    print("\n==========================================================")
    print("Step 3: 100-Point Scoring Engine & Action Tiers")
    print("==========================================================")
    scored_leads = score_all_leads(enriched, icp_path=icp_path, min_score=min_score)

    outreach_count = sum(1 for a in scored_leads if a["status"] == "outreach_now")
    nurture_count = sum(1 for a in scored_leads if a["status"] == "nurture")
    park_count = sum(1 for a in scored_leads if a["status"] == "park")

    print(f"Scored {len(scored_leads)} accounts:")
    print(f"  • Immediate Outreach (>=70): {outreach_count}")
    print(f"  • Nurture (50-69):            {nurture_count}")
    print(f"  • Park (<50):                 {park_count}")

    print("\n==========================================================")
    print("Step 4: Exporting Artifacts")
    print("==========================================================")

    json_file = out_path / "leads.json"
    csv_file = out_path / "leads.csv"
    summary_file = out_path / "leads_summary.md"

    with open(json_file, "w", encoding="utf-8") as f:
        json.dump(scored_leads, f, indent=2)
    print(f"Saved complete metadata: {json_file}")

    export_csv(scored_leads, str(csv_file))
    print(f"Saved CRM tabular export: {csv_file}")

    export_summary_markdown(scored_leads, str(summary_file))
    print(f"Saved executive markdown summary: {summary_file}")

    return {
        "total": len(scored_leads),
        "outreach_now": outreach_count,
        "nurture": nurture_count,
        "park": park_count,
        "json_path": str(json_file),
        "csv_path": str(csv_file),
        "summary_path": str(summary_file)
    }


def main():
    parser = argparse.ArgumentParser(description="End-to-End Sales Prospecting Pipeline Runner.")
    parser.add_argument("--sources", default="config/sources.json", help="Path to sources.json")
    parser.add_argument("--universe", default="config/accounts_universe.json", help="Path to accounts universe JSON")
    parser.add_argument("--icp", default="config/default_icp.json", help="Path to ICP JSON")
    parser.add_argument("--output-dir", default="output", help="Directory to save outputs")
    parser.add_argument("--use-browser", action="store_true", help="Enable Playwright browser automation")
    parser.add_argument("--live", action="store_true", default=True, help="Enable live web scraping (default: True)")
    parser.add_argument("--no-live", action="store_false", dest="live", help="Disable live web scraping")
    parser.add_argument("--min-score", type=int, default=0, help="Minimum score threshold (0-100)")
    parser.add_argument("--industry", type=str, default=None, help="Filter by industry name")
    parser.add_argument("--company-type", type=str, default=None, help="Filter by company type (Public/Private)")
    parser.add_argument("--geography", type=str, default=None, help="Filter by geography/country")
    parser.add_argument("--limit", type=int, default=None, help="Limit number of accounts to process")
    args = parser.parse_args()

    run_pipeline(
        sources_path=args.sources,
        universe_path=args.universe,
        icp_path=args.icp,
        output_dir=args.output_dir,
        use_browser=args.use_browser,
        live_scrape=args.live,
        min_score=args.min_score,
        industry_filter=args.industry,
        company_type=args.company_type,
        geography_filter=args.geography,
        limit=args.limit
    )


if __name__ == "__main__":
    main()

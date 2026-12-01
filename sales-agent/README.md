# Sales Prospecting Agent & Automation Toolkit

A ToS-clean, privacy-compliant B2B sales prospecting toolkit and AI Agent skill based on the methodologies in `plan.md`, `scrap.md`, and `ICP.md`.

It discovers accounts from public registries, extracts procurement and hiring signals from tenders and job boards using browser automations and HTTP scrapers, identifies incumbent tech stacks, and scores accounts using a transparent 100-point signal framework.

---

## Features

- **ToS-Clean Discovery**: Follows `scrap.md` strictly. Discovers accounts first from public sources (RBI, IRDAI, SEBI, GeM tenders, job listings), avoiding automated scraping of LinkedIn.
- **Job Board & Recruiter Filtering**: Heuristic rules eliminate recruitment agencies, staffing firms, and direct competitor vendors.
- **Incumbent Tech Extraction**: Automatically identifies mentions of legacy or competing API gateways (`Apigee`, `Kong`, `WSO2`, `MuleSoft`, `Axway`, `IBM API Connect`).
- **100-Point Scoring Engine**:
  - `Regulated Industry` (25 pts)
  - `On-Prem / Data-Sovereignty Need` (20 pts)
  - `Active API Programme / Tender / Hiring` (20 pts)
  - `Known Incumbent Pain` (15 pts)
  - `Target Geography (India / Target Markets)` (10 pts)
  - `Engineering Scale (50+ devs)` (10 pts)
  - **Thresholds**: `>= 70` Outreach Now | `50 - 69` Nurture | `< 50` Park
- **Google X-Ray Query Generator**: Automatically outputs ready-to-run Google search strings for locating key decision makers (CTO, CISO, Head of Digital) on LinkedIn without scraping.
- **DPDP Act 2023 Compliant**: Focuses on account-level intelligence and public procurement records, maintaining compliance and audit trails.
- **Multi-Agent Portability**: Includes an agent skill definition (`skills/sales-prospecting/SKILL.md`) compatible with Cursor, Claude Code, and standalone scripts.

---

## Directory Structure

```
sales-agent/
??? PLAN.md                         # Detailed design specification
??? README.md                       # Setup and operational instructions
??? plan.md                         # Core prospect research methodology
??? scrap.md                        # Sourcing strategy and scoring rules
??? ICP.md                          # Ideal customer profile specification
??? config/
?   ??? default_icp.json            # Default ICP configuration (Yappes Zero Trust API Platform)
?   ??? sources.json                # Seed registries, tender keywords, and filter rules
??? scripts/
?   ??? discover_accounts.py        # Layer A registry harvester
?   ??? scrape_signals.py           # Tender & job board scraper (Browser automation & HTTP)
?   ??? generate_xray.py            # Layer C Google X-ray query builder
?   ??? score_leads.py              # 100-point scoring engine
?   ??? run_pipeline.py             # End-to-end unified CLI runner
?   ??? self_check.py               # Self-contained validation test
??? skills/
    ??? sales-prospecting/
        ??? SKILL.md                # Portable Agent Skill definition
```

---

## Prerequisites & Installation

### 1. Python Environment
Python 3.10+ is required.

Standard library is used for core logic. For optional headless browser automation (e.g. dynamic tender searches and SPA job boards), install `playwright` or `beautifulsoup4`:

```bash
# Optional: Install Playwright for browser-based dynamic scraping
pip install playwright beautifulsoup4
playwright install chromium
```

*Note: All scripts gracefully fall back to HTTP/static parsing and offline mock/sample fixtures when browser automation dependencies are not installed.*

---

## How to Run the Pipeline

### 1. Complete End-to-End Pipeline
Run the unified CLI runner:

```bash
python3 scripts/run_pipeline.py
```

Options:
- `--universe <path>`: Path to enterprise account universe JSON (defaults to `config/accounts_universe.json`, containing 330+ global private and public accounts).
- `--icp <path>`: Path to custom ICP JSON file (defaults to `config/default_icp.json`).
- `--sources <path>`: Path to custom sources JSON file (defaults to `config/sources.json`).
- `--output-dir <path>`: Output folder (defaults to `./output`).
- `--company-type <str>`: Filter by company type (`Public`, `Private`, or `Government / PSU`).
- `--geography <str>`: Filter by geography/country (`United States`, `United Kingdom`, `Germany`, `Singapore`, `India`, etc.).
- `--live`: Enable live web scraping across global tenders (GeM, SAM.gov, UK Find a Tender) and job listings (default: enabled).
- `--no-live`: Run with built-in verified registry and signal repositories offline.
- `--use-browser`: Enable Playwright browser automation for dynamic sources.
- `--min-score <int>`: Minimum score to include in report (default: `0`).

### 2. Output Artifacts
The pipeline generates three files in `output/`:
- `leads.json`: Complete enriched account records, signal details, score breakdowns, and DPDP metadata.
- `leads.csv`: Flat CRM import file ready for Google Sheets, Notion, or Airtable.
- `leads_summary.md`: Clean, ranked markdown summary categorized by `Outreach Now (>=70)` and `Nurture (50-69)` with Google X-ray queries.

### 3. Running Individual Components

#### A. Harvester & Account Discovery
```bash
python3 scripts/discover_accounts.py --output output/raw_accounts.json
```

#### B. Tender & Job Signal Scraping
```bash
python3 scripts/scrape_signals.py --input output/raw_accounts.json --output output/signals.json
```

#### C. Google X-Ray Search Generator
```bash
python3 scripts/generate_xray.py --company "State Bank of India" --persona "CISO"
```

#### D. Scoring
```bash
python3 scripts/score_leads.py --input output/signals.json --output output/scored_leads.json
```

---

## Using the Agent Skill

To use this with AI agents (Cursor, Claude Code, etc.):
1. Point your agent to `skills/sales-prospecting/SKILL.md`.
2. Provide the agent with:
   - Your ICP (or ask it to use `config/default_icp.json`).
   - Any specific sources, industries, or keywords.
3. The agent will execute `run_pipeline.py`, inspect the results, and present the top-scoring accounts with copy-paste Google X-ray links.

---

## Verifying the Implementation

Run the self-check verification test to ensure all scoring formulas, filtering heuristics, and pipeline modules work correctly:

```bash
python3 scripts/self_check.py
```

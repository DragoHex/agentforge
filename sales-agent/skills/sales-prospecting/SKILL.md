---
name: sales-prospecting
description: Discover prospective enterprise customers, scrape public procurement tenders and hiring signals, eliminate recruiters, and score fit using a 100-point signal framework. Use when asked to find prospects, discover leads, score accounts against an ICP, or execute workflows from plan.md and scrap.md.
---

# Sales Prospecting Skill (ToS-Clean Discovery & 100-Point Signal Scoring)

This skill enables any AI agent or SDR to identify, enrich, score, and rank prospective enterprise accounts matching an Ideal Customer Profile (ICP), using ToS-clean discovery methods per `plan.md`, `scrap.md`, and `ICP.md`.

## Core Philosophy & Guardrails
- **No LinkedIn Scraping**: Never use automated tools or extensions on LinkedIn. Discover accounts from public non-LinkedIn sources (registries, tenders, job boards) first.
- **Layer B/C for People**: LinkedIn is accessed strictly manually (Layer B) or via safe, public Google X-ray searches (Layer C).
- **Recruiter Exclusion**: Strictly filter out staffing firms, recruitment agencies, and competitor vendors.
- **DPDP Act 2023 & B2B Compliance**: Process only publicly available B2B organizational data and procurement records. Collect zero unnecessary personal data.

---

## Workflow Instructions for the Agent

When triggered by a user asking to run prospecting, find leads, or score prospects:

### Step 1: Understand ICP & Source Parameters
- Check if the user specified custom ICP attributes (e.g., specific industry, geography, or headcount) or custom sources.
- If none are specified, default to:
  - ICP: `config/default_icp.json` (Yappes Zero Trust on-prem API Platform for Tier 1 Indian regulated enterprises).
  - Sources: `config/sources.json` (RBI, IRDAI, NPCI, GeM tenders, public job postings).

### Step 2: Execute the Prospecting Pipeline
Run the unified CLI runner:

```bash
python3 scripts/run_pipeline.py
```

Optional CLI flags based on user request:
- `--industry "<name>"`: Focus discovery on a specific vertical (e.g. `Banking`, `Insurance`, `NBFC`, `Government`).
- `--limit <number>`: Limit total accounts processed.
- `--min-score 70`: Return only accounts ready for immediate outreach.
- `--use-browser`: Enable Playwright dynamic browser automation for JS-heavy tender portals (if installed).

### Step 3: Analyze Output Artifacts
The pipeline produces three files in `output/`:
1. `output/leads_summary.md`: Human-readable executive briefing ranked by score.
2. `output/leads.csv`: Tabular CRM import ready for Google Sheets, Notion, or Airtable.
3. `output/leads.json`: Complete record with full signal context and compliance audits.

Read `output/leads_summary.md` and extract the top-ranked accounts.

### Step 4: Present Scored Leads to the User
Format your response with concise, high-value intelligence:
1. **Summary Metrics**: Total accounts evaluated, count of `Outreach Now (>=70)`, `Nurture (50-69)`, and `Park (<50)`.
2. **Top Immediate Outreach Accounts**: For each account:
   - **Company Name & Score**: E.g. `State Bank of India (Score: 100/100)`
   - **Industry & Estimated Scale**: E.g. `BFSI - Banking | ~500 devs | 10,000+ headcount`
   - **Incumbent Tool & Pain**: E.g. `WSO2 (Migration / RFP revamp)`
   - **Key Buying Signals**: Active tender title, hiring signal, or compliance trigger.
   - **Target Decision Makers**: CTO, CISO, Head of Digital, Enterprise Architect.
   - **Google X-Ray Query**: Copy-pasteable Google search string to find the exact stakeholder without scraping.
3. **Recommended SDR Action**: Next steps for manual outreach (e.g., using Layer B Sales Navigator or referencing the specific GeM tender number in communication).

---

## 100-Point Scoring Rubric Reference

| Criterion | Points | Evidence / Trigger |
|---|---|---|
| **Regulated Industry** | 25 | BFSI, Commercial Banking, FinTech, Insurance, Healthcare, Telecom, Enterprise Tech subject to supervisory authorities (SEC, Fed, FCA, PRA, ECB, BaFin, DORA, MAS, APRA, RBI, DPDP, HIPAA) |
| **On-Prem / Data-Sovereignty Need** | 20 | Explicit on-premise, zero external egress, air-gapped, sovereign VPC, or Zero Trust requirement |
| **Active API Programme** | 20 | Active tender/RFP on public procurement portals (20 pts) or active hiring for API platform engineer / architect (15 pts) |
| **Known Incumbent Pain** | 15 | Active migration/renewal friction (15 pts) or detected competitor incumbent (10 pts) |
| **Target Geography** | 10 | Target global markets (North America, Europe, Asia-Pacific, Middle East, LatAm, India) (10 pts) \| Secondary global markets (5 pts) |
| **Engineering Scale** | 10 | Engineering team >= 50 devs or organization >= 1,000 employees |

**Tiers**:
- `>= 70`: **Outreach Now** (High intent, active RFP or hiring)
- `50 - 69`: **Nurture** (Qualified regulated entity, monitor for upcoming tender or circular)
- `< 50`: **Park / Disqualified** (Low urgency or disqualified)

---

## Individual Script Reference

If the user wants to run or inspect individual stages:
- **Registry Account Discovery**: `python3 scripts/discover_accounts.py --company-type [Public/Private] --geography [US/Europe/India] --output output/raw_accounts.json`
- **Signal Scraping & Extraction**: `python3 scripts/scrape_signals.py --input output/raw_accounts.json --output output/enriched_signals.json`
- **Google X-Ray Query Generator**: `python3 scripts/generate_xray.py --company "<Company Name>" --geography "<Country>"`
- **Scoring Engine**: `python3 scripts/score_leads.py --input output/enriched_signals.json --output output/scored_leads.json`
- **Self-Check Test**: `python3 scripts/self_check.py`
- **ICP Verification Test**: `python3 scripts/test_icp_fit.py`

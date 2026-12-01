# Sales Prospecting Agent & Automation System: Design Specification

## 1. System Vision & Objectives
This system provides a portable, agent-agnostic sales prospecting engine designed around the methodologies defined in `plan.md`, `scrap.md`, and `ICP.md`. It enables any AI coding or conversational agent (such as Cursor, Claude Code, or autonomous CLI runners) or sales development representative (SDR) to:
1. Ingest an Ideal Customer Profile (ICP) definition and target data sources.
2. Execute ToS-compliant, non-invasive discovery across public registries, e-procurement tenders, and job postings.
3. Apply strict heuristic filtering to eliminate recruiters and agencies while identifying incumbent tools (Apigee, WSO2, Kong, MuleSoft).
4. Score prospective accounts on a transparent 100-point signal framework (70+ Outreach, 50-69 Nurture, <50 Park).
5. Output structured CRM-ready records (`leads.json`, `leads.csv`) and human-readable executive summaries (`leads_summary.md`).
6. Generate targeted Google X-ray queries for safe manual contact discovery without scraping LinkedIn.

---

## 2. Architecture & Data Flow

```mermaid
flowchart TD
    subgraph InputLayer ["1. Input & Configuration"]
        UserICP["ICP Definition (JSON / Markdown)"]
        UserSources["Sources Config (Registries, Tenders, Job Boards)"]
    end

    subgraph DiscoveryLayer ["2. Account Discovery (Layer A)"]
        RegHarvester["Registry Harvester (RBI, IRDAI, SEBI, NPCI)"]
        TenderScraper["Tender / GeM Scraper (Browser Automation / HTTP)"]
        JobScraper["Job Signal Scraper (Naukri, Careers)"]
    end

    subgraph FilterLayer ["3. Signal & Rule Filters"]
        RecruiterFilter["Recruiter & Agency Exclusion Filter"]
        IncumbentDetector["Incumbent Tool Extractor (Kong, Apigee, WSO2, MuleSoft)"]
        Deduplicator["Account Deduplication & Normalization Engine"]
    end

    subgraph ScoringLayer ["4. 100-Point Scoring Engine"]
        RegulatedRule["Regulated Industry Match (25 pts)"]
        SovereigntyRule["On-Prem / Data-Sovereignty Need (20 pts)"]
        ProgrammeRule["Active API Programme / Tender / Hiring (20 pts)"]
        IncumbentRule["Incumbent Pain / Renewal Signal (15 pts)"]
        GeoRule["Geography: India / Target (10 pts)"]
        ScaleRule["Engineering Scale >= 50 devs (10 pts)"]
        ActionTier["Tier Assignment (Outreach >= 70 | Nurture 50-69 | Park < 50)"]
    end

    subgraph ContactGenLayer ["5. Contact Discovery Generator (Layer C)"]
        XRayGen["Google X-ray Query Builder (CTO, CISO, Head of Digital)"]
    end

    subgraph OutputLayer ["6. Export & Skill Interface"]
        JSONOutput["leads.json (Complete Metadata & DPDP Audit)"]
        CSVOutput["leads.csv (CRM Import Ready)"]
        MDOutput["leads_summary.md (Agent & Human Briefing)"]
        AgentSkill["Agent Skill Interface (skills/sales-prospecting/SKILL.md)"]
    end

    UserICP --> RegHarvester
    UserICP --> JobScraper
    UserSources --> RegHarvester
    UserSources --> TenderScraper
    UserSources --> JobScraper

    RegHarvester --> Deduplicator
    TenderScraper --> Deduplicator
    JobScraper --> RecruiterFilter
    RecruiterFilter --> IncumbentDetector
    IncumbentDetector --> Deduplicator

    Deduplicator --> RegulatedRule
    Deduplicator --> SovereigntyRule
    Deduplicator --> ProgrammeRule
    Deduplicator --> IncumbentRule
    Deduplicator --> GeoRule
    Deduplicator --> ScaleRule

    RegulatedRule --> ActionTier
    SovereigntyRule --> ActionTier
    ProgrammeRule --> ActionTier
    IncumbentRule --> ActionTier
    GeoRule --> ActionTier
    ScaleRule --> ActionTier

    ActionTier --> XRayGen
    ActionTier --> JSONOutput
    ActionTier --> CSVOutput
    ActionTier --> MDOutput
    AgentSkill --> OutputLayer
```

---

## 3. Ideal Customer Profile (ICP) Specification

Derived from `ICP.md` (Product: Yappes unified self-hosted Zero Trust API platform):

### 3.1 Target Tiers
- **Tier 1 (Primary - Regulated Enterprise)**:
  - Industries: Indian BFSI (PSU banks, cooperative banks, private banks, NBFCs, payment networks), Government (e-gov, state portals, smart cities, NIC-like bodies, PSUs), Healthcare (ABDM ecosystem), Telecom.
  - Organization Size: 1,000+ employees or 20+ internal APIs.
  - Engineering Scale: 50+ engineers.
  - Key Drivers: Strict regulatory compliance (RBI Master Directions, DPDP Act 2023, Cert-IN), zero data egress requirement, air-gapped / on-premise infrastructure.
- **Tier 2 (Secondary - API-as-Product Providers)**:
  - FinTech infra, SaaS data providers, govtech.
  - Headcount: 50–1,000 employees.
  - Key Drivers: API monetization, marketplace, self-service developer portal, deal-room negotiation.
- **Tier 3 (Tertiary - Enterprise API Sprawl)**:
  - IT services, logistics, retail, system integrators needing internal governance and lifecycle control.

### 3.2 Negative Rules / Disqualifiers
- Direct competitor vendors (WSO2, Kong, Google Apigee, MuleSoft, Tyk, Axway, Gravitee, etc.).
- Staffing agencies, recruitment firms, third-party recruiters posting on job boards.
- Startups with < 20 software engineers using public cloud gateway free tiers (AWS API Gateway, Cloudflare Workers).
- Cloud-native companies with zero compliance or on-prem requirements.

---

## 4. Discovery Strategy (Three-Layer Architecture per `scrap.md`)

### Layer A: Account & Signal Discovery (Primary, Non-LinkedIn)
- **Public Registries**: Official member lists from RBI, IRDAI, SEBI, NPCI.
- **E-Procurement & Tenders**: GeM (`gem.gov.in`), state e-procurement portals using keywords: `"API management"`, `"API gateway"`, `"API security"`, `"open API platform"`.
- **Job Boards**: Naukri, Indeed, careers pages for: `"API gateway"`, `"API platform"`, `"Kong"`, `"Apigee"`, `"WSO2"`, `"MuleSoft"`.
- **Regulatory Circulars**: Compliance deadlines (RBI IT Governance circulars, DPDP data localization, Cert-IN reporting).

### Layer B: People Discovery (Manual Sales Navigator)
- Strictly manual via Sales Navigator with verified account names discovered in Layer A.
- Personas: CTO, CIO, CISO, Head of Digital, Head of Platform Engineering, Enterprise Architect, Head of Partnerships/Open Banking.
- Zero automated scraping of LinkedIn profiles (strict ToS compliance).

### Layer C: Google X-ray Search Query Generation
- Automated programmatic generation of Google search strings to find publicly indexed executive profiles and tender documents:
  - `site:linkedin.com/in "CISO" ("bank" OR "insurance") India`
  - `site:linkedin.com/in ("Enterprise Architect" OR "Integration Architect") "API" bank India`
  - `site:gem.gov.in "API management"`
  - `"API gateway" ("Apigee" OR "WSO2" OR "Kong" OR "MuleSoft") bank India filetype:pdf`

---

## 5. Web Scraping & Browser Automation Design

### 5.1 Playwright & Fallback Mechanisms
- **Dynamic Content**: For JavaScript-rendered pages (e.g. GeM tender search tables, SPA job listing pages), the system provides a Playwright-based browser driver capable of headless navigation, waiting for DOM hydration, and extracting table nodes.
- **Static Fallback**: For standard static HTML and public file feeds (e.g., regulator registries, RSS feeds, standard careers pages), standard Python `urllib` / `requests` or `BeautifulSoup` parsing is used to ensure speed, minimal dependencies, and resilience.
- **Headless Guardrails**:
  - Realistic User-Agent headers.
  - Respect for `robots.txt` and domain rate limits (1 request per 2–5 seconds).
  - Explicit timeout configurations (max 30s per request).

### 5.2 Job-Post Heuristic Filtering
Every job listing is analyzed against two rule sets before an account is admitted:
1. **Recruiter Exclusion Rule**: Checks company and description against known agency keywords (`"Staffing"`, `"Recruitment"`, `"Consulting Services"`, `"Client of"`, `"Leading Bank (confidential)"`).
2. **Incumbent & Program Detection**: Scans description for known gateways (`"Apigee"`, `"Kong"`, `"WSO2"`, `"MuleSoft"`, `"IBM API Connect"`, `"Azure APIM"`) and initiatives (`"Open Banking"`, `"UPI"`, `"ONDC"`, `"ABDM"`).

---

## 6. 100-Point Scoring Engine

Each prospective account is evaluated across six criteria with a maximum score of 100 points:

| Signal Criterion | Maximum Points | Qualification Criteria |
|---|---|---|
| **Regulated Industry** | 25 | Bank (PSU/Private/Co-op), NBFC, Insurance, Government, Healthcare, Telecom subject to RBI/DPDP/Cert-IN |
| **On-Prem / Data-Sovereignty Need** | 20 | Explicit on-premise, sovereign cloud, or zero external control plane requirement |
| **Active API Programme** | 20 | Live tender/RFP on GeM/portal, active hiring for API gateway/platform engineer, or open banking project |
| **Known Incumbent Pain** | 15 | Identified usage of Apigee, Kong, WSO2, MuleSoft, etc. with renewal, cost, or cloud-only friction |
| **Target Geography** | 10 | Primary: India; Secondary: Southeast Asia, Middle East, Africa |
| **Engineering Scale** | 10 | Engineering headcount >= 50 devs or organization headcount >= 1,000 |

### Action Thresholds
- **Score >= 70: Outreach Now** — High fit and high intent. Add to immediate manual SDR cadence and generate Layer C X-ray queries.
- **Score 50 - 69: Nurture** — Qualified organization with probable need. Monitor quarterly for tenders, job posts, or compliance deadlines.
- **Score < 50: Park** — Disqualified or low priority. Store in cold archive.

---

## 7. Data Schemas & DPDP Compliance

### 7.1 Unified Account Record (`leads.json`)
```json
{
  "account_id": "acc_sbi_001",
  "company_name": "State Bank of India",
  "industry": "BFSI - PSU Bank",
  "tier": 1,
  "geography": "India",
  "headcount_range": "10,000+",
  "signals": [
    {
      "signal_type": "tender",
      "summary": "RFP for Enterprise API Gateway and Developer Portal",
      "source_url": "https://gem.gov.in/tenders/...",
      "timestamp": "2026-09-15"
    },
    {
      "signal_type": "incumbent",
      "summary": "Existing deployment of legacy WSO2 API Manager",
      "source_url": "https://naukri.com/job/...",
      "timestamp": "2026-09-10"
    }
  ],
  "incumbent_tool": "WSO2",
  "score": 85,
  "score_breakdown": {
    "regulated_industry": 25,
    "sovereignty_need": 20,
    "active_programme": 20,
    "incumbent_pain": 15,
    "geography": 10,
    "engineering_scale": 10
  },
  "status": "outreach_now",
  "target_personas": [
    "CISO",
    "Chief Technology Officer",
    "Head of Digital Banking",
    "Enterprise Integration Architect"
  ],
  "google_xray_queries": [
    "site:linkedin.com/in \"State Bank of India\" (\"CISO\" OR \"Chief Technology Officer\")",
    "site:linkedin.com/in \"State Bank of India\" (\"Enterprise Architect\" OR \"Integration Architect\") \"API\""
  ],
  "compliance": {
    "data_source_type": "public_tender_and_registry",
    "dpdp_legal_basis": "legitimate_interest_b2b",
    "contains_pii": false,
    "last_audited": "2026-09-20"
  }
}
```

### 7.2 Tabular CRM Export (`leads.csv`)
Columns conform to Section 6 of `scrap.md`:
`account,industry,tier,signal,signal_source_url,incumbent_tool,target_titles,score,status,last_touched,dpdp_basis`

---

## 8. Agent Skill Specification (`skills/sales-prospecting/SKILL.md`)

The skill file adheres to standard agent skill guidelines:
- **Trigger phrases**: "find prospects for ICP", "prospecting pipeline", "discover leads for Yappes", "score prospects from scrap.md".
- **Workflow**:
  1. Inspect or ask for user's ICP parameters (or load `config/default_icp.json`).
  2. Inspect target sources (or load `config/sources.json`).
  3. Execute `python3 scripts/run_pipeline.py`.
  4. Parse the generated `leads_summary.md` and present top-scoring accounts to the user.
  5. Provide copy-paste ready Google X-ray queries for high-scoring accounts.

---

## 9. Implementation Roadmap & Execution Order

1. **Phase 1: Design & Documentation** (`PLAN.md`, `README.md`).
2. **Phase 2: Configuration & Seeding Data** (`config/default_icp.json`, `config/sources.json`).
3. **Phase 3: Discovery & Scraper Modules** (`scripts/discover_accounts.py`, `scripts/scrape_signals.py`, `scripts/generate_xray.py`).
4. **Phase 4: Scoring Engine & Unified CLI Pipeline** (`scripts/score_leads.py`, `scripts/run_pipeline.py`).
5. **Phase 5: Agent Skill Definition** (`skills/sales-prospecting/SKILL.md`).
6. **Phase 6: Runnable Verification Test** (`scripts/self_check.py`).

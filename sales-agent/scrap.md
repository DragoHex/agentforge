# Proposal: Prospect Research Without Scraping LinkedIn

## 1. Objective
Build and refresh a scored list of Yappes prospects (Tier 1: BFSI, government, healthcare, telecom in India) using only safe, ToS-clean methods.

## 2. Scope
- **In:** Sales Navigator (manual use), Google X-ray search, public non-LinkedIn sources.
- **Out:** licensed data vendors, LinkedIn APIs, scraping tools and browser extensions.
- **Principle:** find the **account** first from public sources, then find the **person**. LinkedIn is used for people only, never as the discovery engine.

## 3. Three Layers

### Layer A: Account Discovery (non-LinkedIn, primary)

**Better idea: don't depend on LinkedIn.** Most buy signals live in public sources.

| Source | What it gives | Method |
|---|---|---|
| RBI, IRDAI, SEBI, NPCI member lists | Full universe of regulated orgs | Download lists, dedupe into sheet |
| GeM, state e-procurement tenders | Government API/platform/security buying intent | Weekly keyword search: "API management", "API gateway", "API security", "open API platform" |
| RBI / Cert-IN / DPDP circulars | Compliance deadlines (urgency) | Manual read, monthly |
| Job boards (Naukri, Indeed, company careers pages) | Incumbent tool + greenfield programmes | Keyword search, filter to end users only (see section 5) |
| Competitor case studies, G2 / Gartner Peer reviews | Named customers, churn complaints | Manual read, log account + pain |
| News (ET CIO, press releases, Tracxn / Crunchbase free tier) | Funding, digital transformation, breaches, launches | Google Alerts + weekly skim |
| Conference speaker/sponsor lists (fintech, banking, API events) | Active API programme owners | Manual list build |
| Company sites (tech blog, developer portal, partners page) | Existing API programme, partner ecosystem | Manual check per shortlisted account |

**Output:** account sheet of ~200 orgs, each with source and signal.

### Layer B: People Discovery (Sales Navigator, manual)
- **Filters:** title (CTO, CIO, CISO, Head of Digital, Head of Platform Engineering, Enterprise/Integration Architect, Head of Partnerships), company (from Layer A list), geography, headcount.
- **Features:** saved searches, lead/account lists, built-in alerts (job change, news).
- **Outreach:** connect and message manually. No automation, no export tooling.
- **Capacity:** ~30-50 qualified leads per week by hand.

### Layer C: Google X-ray (free, supplementary)
Run per persona and per account. Read snippets by hand.

People queries:
```
site:linkedin.com/in "CISO" ("bank" OR "insurance") India
site:linkedin.com/in "Head of Digital" "NBFC"
site:linkedin.com/in ("Enterprise Architect" OR "Integration Architect") "API" bank India
site:linkedin.com/in "API platform" ("payments" OR "fintech") India
```

Account and incumbent queries:
```
"API gateway" ("Apigee" OR "WSO2" OR "Kong" OR "MuleSoft") bank India filetype:pdf
"open banking" OR "API marketplace" "developer portal" bank India
site:gem.gov.in "API management"
```

## 4. Signal Scoring (100 pts)

| Signal | Points |
|---|---|
| Regulated industry | 25 |
| On-prem / data-sovereignty need | 20 |
| Active API programme (tender, hiring, launch) | 20 |
| Known incumbent with pain (renewal, cloud-only, cost) | 15 |
| India / target geography | 10 |
| Engineering team of 50+ | 10 |

- **70 and above:** outreach now
- **50-69:** nurture
- **Below 50:** park

## 5. Job-Post Filter Rules
- **Exclude:** vendors, recruiters, competitor list.
- **Keep:** end-user orgs in target industries.
- **Log:** incumbent tool named, greenfield vs migration, compliance keywords, seniority, repost / long-open status.
- A job post alone never triggers outreach. It only adds points.

## 6. Data Schema (sheet / CRM)

`account | industry | tier | signal | signal source URL | incumbent tool | contact name | title | contact source | score | status | last touched | consent / legal basis`

## 7. Cadence

| Frequency | Task | Time |
|---|---|---|
| Weekly | Tenders, job posts, news alerts, new leads via Sales Navigator | 3-4 hrs |
| Monthly | Circulars / compliance deadlines, competitor reviews, rescore list | 3 hrs |
| Quarterly | Refresh ICP from what converted, prune dead accounts | 2 hrs |

## 8. Compliance Guardrails
- No LinkedIn scraping, no automation tools, no bypassing platform limits.
- For public-site collection, check robots.txt and ToS first. Prefer manual collection or official downloads.
- Personal data (DPDP Act 2023): collect the minimum, log source and purpose, honour opt-outs, collect no sensitive data.
- Outreach: relevance-based, include [118;1:3uan opt-out line, no purchased lists.

## 9. Tools (low cost)
Google Sheets or Notion/Airtable as CRM, Google Alerts, Sales Navigator (trial, then paid), Hunter free tier for email pattern checks, Naukri and GeM by manual search.

## 10. Rollout

| Week | Milestone |
|---|---|
| 1 | Finalize ICP and scoring; build Layer A sheet skeleton |
| 2 | Load regulated-org universe; start tender and alert monitoring |
| 3 | Sales Navigator searches; first 50 leads scored |
| 4 | First outreach batch (scores 70+); log replies |
| 5+ | Weekly cadence; review conversion by source; cut weak channels |

## 11. Success Metrics
- Accounts sourced per week; share scoring 70+
- Reply rate and demo-booked rate by source
- Cost and time per qualified lead
- Which layer (A/B/C) produces the most demos, then double down on it

## 12. Risks
- Sales Navigator is manual and slow, so prioritise by score.
- Government procurement cycles are long: nurture, do not chase.
- Job and tender signals are sparse for large banks that build in-house: use compliance deadlines and events instead.
- Limited public data on Yappes pricing and customers: fill gaps first (check docs.yappes.com).

Sourced from: https://yappes.com/features-api-manager
All 7 pages read. Also read homepage + news for positioning. Product = self-hosted API management platform (manager + gateway + marketplace + monitoring + monetization), one Zero Trust control plane.

Core positioning (from site)
Unified, no multi-tool patchwork
Self-contained, no external control plane. No data leave private network. Big differentiator.
Deploy public cloud / private cloud / on-prem, cloud-agnostic, containerized
OWASP Top 10 compliant, Cert-IN certified. Zero Trust, no anonymous access even on free plans
Gateway: 1000+ RPS, light hardware
Prometheus + Grafana analytics (open standards)
Site claim: "trusted by enterprises and governments", regulated industries focus
Built in India (Mysuru). Payment gateway integration, multi-currency.
Firmographic ICP

Primary (Tier 1): regulated orgs needing data sovereignty + on-prem

Indian BFSI: PSU banks, cooperative banks, NBFCs, fintechs, insurers, payment cos
Government: state/central depts, e-gov, smart city, NIC-like bodies, PSUs
Healthcare / health-tech (ABDM ecosystem), telecom
Size: 1,000+ employees or 20+ internal APIs. Engineering team 50+.
Why: Cert-IN, OWASP, on-prem, no-data-leaves-network hit hard compliance need (RBI, DPDP Act data localisation)

Secondary (Tier 2): API-as-product companies

SaaS / data providers / fintech infra / govtech selling APIs to partners
Need marketplace + monetization + invoicing + payment gateway in one
Size: 50-1000 employees. Have paying API partners or plan to.

Tertiary (Tier 3): enterprise w/ API sprawl

Large IT-services, manufacturing, logistics, retail w/ many internal teams, shadow APIs
Need internal marketplace + governance + lifecycle
Also: system integrators / IT service cos who resell or deploy for clients (channel)

Geography: India first. Then SEA (Singapore, advisory council is APAC-linked), Middle East, Africa (sovereignty-sensitive markets).

Buyer personas (site names 4 audiences)
Persona	Care about	Feature hook
API Ops / Platform / DevOps lead	uptime, alerts, less config pain	Monitoring policies, escalation, Grafana, GUI not YAML, decoupled manager/gateway
API Architect / Enterprise Architect	governance, versioning, standards	OpenAPI import, auto version detection, sunset headers, RBAC, policies
Product owner / developer	ship + monetize APIs fast	Onboarding wizard, marketplace, tryout, plans, deal room
API consumer / partner	easy self-serve	Portal, tryout, usage view, in-portal payment

Economic buyer / decision makers (not on site, add): CTO, CIO, CISO, Head of Digital, Head of Platform Eng, Head of Partnerships/Open Banking. CISO = veto power in regulated orgs. Procurement + compliance in gov.

Pain points → feature map
Security gaps / unmanaged endpoints → no-anon, JWT/OAuth2/Basic, HMAC, IP allow/deny, RBAC, audit trail
Data leaves premises via SaaS gateways → self-contained, no external control plane
API sprawl / shadow APIs → lifecycle, internal marketplace, discovery
Version chaos / breaking consumers → auto-routing by plan, deprecate with sunset headers, decommission warnings
No visibility / slow debugging → logs + metrics + dashboards in one place
Cannot monetize APIs → plans (free/freemium/paid), invoicing, gateway payments, deal room negotiation
Tool fragmentation + cost → one platform replace gateway + portal + analytics + billing
Complex config (YAML/JSON) → GUI wizard
Migration lock-in fear → OpenAPI 3.x import, "easy migration from one platform to another"
Trigger events (buy signals to search for)
Open banking / UPI-adjacent / Account Aggregator / ONDC / ABDM integration projects
Hiring: API platform engineer, API architect, DevSecOps, "API gateway" in JD
Recent breach / audit finding / RBI or Cert-IN compliance deadline
Legacy gateway end-of-life or licence renewal (Apigee, Kong, WSO2, Axway, MuleSoft, IBM, Tyk, 3scale users)
Digital transformation / core banking modernization RFP
Tender for API management in gov portals (GeM, state e-procurement)
Launching partner/developer program or API product
Cloud-exit / repatriation / sovereign-cloud push
Competitors to mine for prospects

WSO2, Kong, Apigee, MuleSoft, Axway, Tyk, Software AG, IBM API Connect, Azure APIM, AWS API Gateway, Gravitee, DigitalAPI. Their unhappy customers (G2/Gartner Peer reviews, licence cost complaints, "cloud-only" complaints) = target. Yappes angles vs. them: on-prem sovereignty, price, India support, unified simplicity.

Disqualifiers (poor fit)
Startups <20 devs w/ few APIs (cloud gateway free tier enough)
Cloud-native shops all-in on one hyperscaler, no compliance pressure
Need heavy integration/ESB/iPaaS (M[118;1:3uuleSoft-type). Yappes not that.
Need GraphQL/gRPC/event/AsyncAPI focus: not shown on site. Verify before targeting.
Want AI gateway / LLM traffic mgmt: not on feature pages, though press mention "AI-ready". Verify.
Gaps to check (site silent)
Pricing/licensing model, customer logos, case studies
Kubernetes/Helm, HA, multi-region details (docs.yappes.com may say)
SSO/LDAP/SAML, GraphQL/gRPC/WebSocket support, other compliance (ISO 27001, SOC 2, PCI)
Named "1000+ RPS" is modest vs. peers; heavy-traffic buyers will ask for benchmarks. Position for mid-scale, not hyperscale.
Lead scoring (simple, 100 pts)
Regulated industry: 25
On-prem/data-sovereignty need: 20
Active API programme or hiring signal: 20
Competitor incumbent w/ known pain: 15
India/target geography: 10
Team size ≥50 eng: 10

Score ≥70 = outreach now. 50-69 = nurture.

Next steps
Build Tier 1 list: 100 Indian banks/NBFCs/PSUs/gov depts. Find CTO/CISO/Head of Digital on LinkedIn.
Set alerts: JD keywords, tenders, RBI/Cert-IN circulars.
Scrape competitor review sites for churn signals.
Interview 10 prospects to validate pain ranking.
Check docs.yappes.com to fill gaps above.

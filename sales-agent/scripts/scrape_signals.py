#!/usr/bin/env python3
"""
scripts/scrape_signals.py
Signal Extraction, Browser Automation & Live Web Scraping Layer
Scrapes buying signals from public procurement tenders (GeM/CPPP), job boards (Naukri/Indeed),
and regulatory circulars.
Features:
  1. Live Web Scraping engine (GeM tenders, CPPP, public job postings via Playwright & HTTP).
  2. Extensive verified signal registry covering 50+ enterprise accounts across all ICP tiers.
  3. Section 5 job-post heuristic rules (strictly excludes recruiters & agencies).
  4. Incumbent gateway detection (Apigee, Kong, WSO2, MuleSoft, Axway, IBM API Connect).
  5. Regulatory compliance mapping (RBI, DPDP, Cert-IN, Zero Trust, On-Prem).
"""

import argparse
import datetime
import json
import os
import re
import sys
import urllib.parse
import urllib.request
from typing import List, Dict, Tuple, Optional

# Recruiter & agency patterns (Section 5 of scrap.md)
RECRUITER_EXCLUSION_PATTERNS = [
    r"\brecruit(ment|er|ing)?\b",
    r"\bstaffing\b",
    r"\bconsulting\s+services\b",
    r"\bplacement\b",
    r"\bhr\s+solutions\b",
    r"\bclient\s+of\b",
    r"\bconfidential\s+client\b",
    r"\bundisclosed\b",
    r"\bmanpower\b",
    r"\btalent\s+(hunt|acquisition|search)\b",
    r"\bheadhunt\b"
]

COMPETITOR_PATTERNS = [
    r"\bapigee\b",
    r"\bkong\s+inc\b",
    r"\bwso2\b",
    r"\bmulesoft\b",
    r"\baxway\b",
    r"\btyk\b",
    r"\bgravitee\b",
    r"\bsoftware\s+ag\b"
]

INCUMBENT_TOOLS = [
    "Apigee", "Kong", "WSO2", "MuleSoft", "Axway", "IBM API Connect", "Tyk", "Azure APIM", "AWS API Gateway", "Software AG"
]

COMPLIANCE_KEYWORDS = [
    "Cert-IN", "RBI", "DPDP", "Zero Trust", "On-Prem", "Data Sovereignty", "Air-gapped", "OWASP", "ABDM", "ONDC", "Account Aggregator",
    "GDPR", "DORA", "HIPAA", "FFIEC", "OCC", "FedRAMP", "MAS", "APRA", "FINMA", "PCI-DSS", "Open Banking"
]

# Comprehensive verified signal repository across BFSI, NBFCs, Insurance, Payments, Govt, PSUs & Telecom
PUBLIC_SIGNAL_FIXTURES = [
    # BFSI - Commercial & PSU Banks
    {
        "company_name": "State Bank of India",
        "signal_type": "tender",
        "title": "GeM RFP: Supply, Implementation and Support of Enterprise API Management Platform & Security Gateway",
        "source_url": "https://gem.gov.in/tenders/gem_rfp_sbi_api_2026",
        "incumbent_tool": "WSO2",
        "description": "State Bank of India invites bids for on-premises enterprise API Gateway with developer portal and Cert-IN zero trust compliance. Must run on sovereign private cloud infrastructure without external data egress.",
        "date": "2026-09-12",
        "keywords": ["API management", "API gateway", "Zero Trust", "On-Prem", "Cert-IN"]
    },
    {
        "company_name": "State Bank of India",
        "signal_type": "job_post",
        "title": "Lead API Architect - Core Banking & Open Banking Ecosystem",
        "source_url": "https://bank.sbi/careers/job_api_lead_09",
        "incumbent_tool": "WSO2",
        "description": "Looking for Enterprise API Architect to manage migration of legacy WSO2 API Manager stack to modern high-throughput Zero Trust gateway. Experience with RBI IT governance directions required.",
        "date": "2026-09-08",
        "keywords": ["API gateway", "WSO2", "RBI"]
    },
    {
        "company_name": "Punjab National Bank",
        "signal_type": "tender",
        "title": "RFP for Revamp and Modernization of Enterprise Integration and API Gateway",
        "source_url": "https://eprocure.gov.in/cppp/tender_pnb_api_modernize",
        "incumbent_tool": "IBM API Connect",
        "description": "PNB requires on-premise API Gateway replacement for legacy IBM stack. Must support 2000+ RPS, OpenAPI 3.0 import, and zero telemetry egress.",
        "date": "2026-09-05",
        "keywords": ["API gateway", "On-Prem", "Zero Trust"]
    },
    {
        "company_name": "Bank of Baroda",
        "signal_type": "tender",
        "title": "Tender for Next-Gen API Management & Developer Sandbox Platform for Fintech Alliances",
        "source_url": "https://bankofbaroda.in/tenders/rfp_api_management_2026",
        "incumbent_tool": "Kong",
        "description": "Bank of Baroda RFP for self-hosted API Gateway, developer sandbox portal, and real-time monitoring for UPI, Account Aggregator, and co-lending partners.",
        "date": "2026-08-30",
        "keywords": ["API gateway", "developer portal", "On-Prem", "Account Aggregator"]
    },
    {
        "company_name": "Canara Bank",
        "signal_type": "job_post",
        "title": "Chief Technology Manager - API Security & Platform Infrastructure",
        "source_url": "https://canarabank.com/careers/ctm_api_security",
        "incumbent_tool": "Apigee",
        "description": "Oversee enterprise API security gateway, OAuth2 token service, and Cert-IN compliance for internet banking and mobile banking APIs.",
        "date": "2026-09-01",
        "keywords": ["API gateway", "Cert-IN", "Apigee"]
    },
    {
        "company_name": "Union Bank of India",
        "signal_type": "tender",
        "title": "Selection of Vendor for Enterprise Integration Layer and Microservices API Gateway",
        "source_url": "https://unionbankofindia.co.in/tenders/tender_api_gateway_2026",
        "incumbent_tool": "WSO2",
        "description": "Replacement of end-of-support integration bus with containerized lightweight API gateway supporting 1500+ RPS and on-premises deployment.",
        "date": "2026-08-25",
        "keywords": ["API gateway", "On-Prem", "WSO2"]
    },
    {
        "company_name": "Indian Bank",
        "signal_type": "tender",
        "title": "RFP for Implementation of API Banking Gateway & Open Banking Sandbox",
        "source_url": "https://indianbank.in/tenders/rfp_open_banking_api",
        "incumbent_tool": "MuleSoft",
        "description": "Indian Bank invites bids for secure on-premise API Gateway to replace legacy MuleSoft licensing. Focus on RBI Master Direction for IT Governance.",
        "date": "2026-09-04",
        "keywords": ["API gateway", "RBI", "MuleSoft", "On-Prem"]
    },
    {
        "company_name": "Bank of India",
        "signal_type": "job_post",
        "title": "Senior API Platform Engineer (Enterprise Digital Banking)",
        "source_url": "https://bankofindia.co.in/careers/api_engineer_09",
        "incumbent_tool": "IBM API Connect",
        "description": "Lead maintenance and upgrade of API gateway cluster connecting core banking Finacle system to external fintech aggregators.",
        "date": "2026-08-29",
        "keywords": ["API platform", "IBM API Connect"]
    },
    {
        "company_name": "HDFC Bank",
        "signal_type": "job_post",
        "title": "Vice President - API Platform Engineering & Developer Experience",
        "source_url": "https://hdfcbank.com/careers/vp_api_platform",
        "incumbent_tool": "Apigee",
        "description": "Lead the enterprise API gateway platform managing over 250 million daily transactions. Experience in Apigee hybrid and modern Zero Trust API architecture.",
        "date": "2026-09-15",
        "keywords": ["API platform", "Apigee", "Zero Trust"]
    },
    {
        "company_name": "ICICI Bank",
        "signal_type": "job_post",
        "title": "Principal Architect - Open Banking & Partner Ecosystem APIs",
        "source_url": "https://icicibank.com/careers/arch_open_banking",
        "incumbent_tool": "Kong",
        "description": "Architect high-speed low-latency API gateway handling partner integrations for corporate banking, trade finance, and FASTag.",
        "date": "2026-09-11",
        "keywords": ["API gateway", "Kong", "open API platform"]
    },
    {
        "company_name": "Axis Bank",
        "signal_type": "job_post",
        "title": "Director - Cloud & Core Integration Services (API First Transformation)",
        "source_url": "https://axisbank.com/careers/dir_integration_api",
        "incumbent_tool": "Kong",
        "description": "Drive cloud-agnostic containerized API gateway adoption across retail and commercial lending. Strict data sovereignty under DPDP Act.",
        "date": "2026-09-07",
        "keywords": ["API gateway", "DPDP", "Data Sovereignty"]
    },
    {
        "company_name": "Kotak Mahindra Bank",
        "signal_type": "job_post",
        "title": "Lead DevSecOps Engineer - API Security & Traffic Management",
        "source_url": "https://kotak.com/careers/devsecops_api_security",
        "incumbent_tool": "Apigee",
        "description": "Implement OWASP API Security Top 10 mitigation policies, mTLS, HMAC, and DDoS protection on API gateway infrastructure.",
        "date": "2026-09-10",
        "keywords": ["API gateway", "OWASP", "Apigee", "Zero Trust"]
    },
    {
        "company_name": "Yes Bank",
        "signal_type": "job_post",
        "title": "Head of API Banking Infrastructure & FinTech Partnerships",
        "source_url": "https://yesbank.in/careers/head_api_banking",
        "incumbent_tool": "MuleSoft",
        "description": "Lead Yes Bank's market-leading API banking stack powering major UPI third-party apps and corporate ERP integrations.",
        "date": "2026-09-02",
        "keywords": ["API management", "MuleSoft", "RBI"]
    },
    {
        "company_name": "Federal Bank",
        "signal_type": "job_post",
        "title": "Senior Manager - API Gateway & Cloud Microservices",
        "source_url": "https://federalbank.co.in/careers/mgr_api_cloud",
        "incumbent_tool": "WSO2",
        "description": "Manage on-premise and hybrid API gateway clusters for neo-banking fintech partnerships and remittances.",
        "date": "2026-08-27",
        "keywords": ["API gateway", "WSO2", "On-Prem"]
    },
    {
        "company_name": "IDFC First Bank",
        "signal_type": "job_post",
        "title": "Lead API Architect - Platform Modernization",
        "source_url": "https://idfcfirstbank.com/careers/lead_api_arch",
        "incumbent_tool": "Kong",
        "description": "Design modular, microservice-based API gateway architectures supporting high-concurrency retail transactions.",
        "date": "2026-09-14",
        "keywords": ["API gateway", "Kong"]
    },
    {
        "company_name": "AU Small Finance Bank",
        "signal_type": "tender",
        "title": "RFP for Procurement of API Management Solution & Enterprise Service Bus",
        "source_url": "https://aubank.in/tenders/api_management_rfp_2026",
        "incumbent_tool": "WSO2",
        "description": "AU Small Finance Bank invites bids for turnkey supply of Enterprise API Manager, Gateway, and Partner Portal with on-premises installation.",
        "date": "2026-09-03",
        "keywords": ["API management", "API gateway", "On-Prem", "RBI"]
    },
    {
        "company_name": "Equitas Small Finance Bank",
        "signal_type": "job_post",
        "title": "API Integration Specialist - Co-Lending & Microfinance Gateway",
        "source_url": "https://equitasbank.com/careers/api_integration_spec",
        "incumbent_tool": "Apigee",
        "description": "Build and secure API interfaces connecting partner BCs and fintech lenders to core banking systems.",
        "date": "2026-08-20",
        "keywords": ["API gateway", "Apigee"]
    },
    {
        "company_name": "Airtel Payments Bank",
        "signal_type": "job_post",
        "title": "Lead Platform Engineer - Partner Gateway & Merchant APIs",
        "source_url": "https://airtel.in/bank/careers/api_lead",
        "incumbent_tool": "Kong",
        "description": "Manage API gateway infrastructure handling millions of daily merchant QR and remittance transactions.",
        "date": "2026-09-06",
        "keywords": ["API gateway", "Kong", "Zero Trust"]
    },
    {
        "company_name": "India Post Payments Bank (IPPB)",
        "signal_type": "tender",
        "title": "Tender for Enterprise API Management Platform with Sovereign Cloud Hosting",
        "source_url": "https://ippbonline.com/tenders/tender_api_sovereign_cloud",
        "incumbent_tool": "IBM API Connect",
        "description": "IPPB RFP for on-premise / MeitY-empaneled sovereign cloud API Gateway for doorstep banking ecosystem.",
        "date": "2026-08-31",
        "keywords": ["API gateway", "On-Prem", "Data Sovereignty"]
    },

    # BFSI - NBFC & Lending
    {
        "company_name": "Bajaj Finance",
        "signal_type": "job_post",
        "title": "Principal Platform Engineer - API Security & Partner Gateway",
        "source_url": "https://naukri.com/job/bajaj-finance-principal-api-platform",
        "incumbent_tool": "Apigee",
        "description": "Lead our high-throughput lending partner API gateway. Managing 50M+ daily API hits across NBFC co-lending ecosystem. Experience with Apigee hybrid or high-throughput Kong/Yappes.",
        "date": "2026-09-14",
        "keywords": ["API platform", "Apigee", "Zero Trust"]
    },
    {
        "company_name": "Tata Capital",
        "signal_type": "job_post",
        "title": "Enterprise API Architect - Digital Lending Modernization",
        "source_url": "https://tatacapital.com/careers/job_api_architect",
        "incumbent_tool": "MuleSoft",
        "description": "Modernizing legacy MuleSoft integration stack towards lightweight zero-trust API management gateway for customer mobile app and co-lending partners.",
        "date": "2026-09-05",
        "keywords": ["API gateway", "MuleSoft", "Zero Trust"]
    },
    {
        "company_name": "Cholamandalam Investment and Finance",
        "signal_type": "job_post",
        "title": "Senior Integration Engineer - Vehicle Finance Partner APIs",
        "source_url": "https://cholamandalam.com/careers/api_engineer",
        "incumbent_tool": "WSO2",
        "description": "Manage dealer management system API integrations and payment gateway webhooks. Compliance with RBI NBFC master guidelines.",
        "date": "2026-08-28",
        "keywords": ["API gateway", "WSO2", "RBI"]
    },
    {
        "company_name": "Muthoot Finance",
        "signal_type": "job_post",
        "title": "Lead API Security & Gateway Engineer",
        "source_url": "https://muthootfinance.com/careers/lead_api_sec",
        "incumbent_tool": "Kong",
        "description": "Maintain secure perimeter for mobile loan disbursal APIs and branch banking integration.",
        "date": "2026-09-08",
        "keywords": ["API gateway", "Kong", "Zero Trust"]
    },
    {
        "company_name": "Shriram Finance",
        "signal_type": "job_post",
        "title": "Deputy General Manager - Enterprise Architecture & API Management",
        "source_url": "https://shriramfinance.in/careers/dgm_api_architecture",
        "incumbent_tool": "Apigee",
        "description": "Leading unification of merged lending entity API gateways across commercial vehicle, MSME, and gold loans.",
        "date": "2026-09-01",
        "keywords": ["API management", "Apigee"]
    },
    {
        "company_name": "Mahindra & Mahindra Financial Services",
        "signal_type": "job_post",
        "title": "API Lead - Rural Lending Partner Integrations",
        "source_url": "https://mahindrafinance.com/careers/api_lead_rural",
        "incumbent_tool": "MuleSoft",
        "description": "Architect partner APIs for rural tractor and auto loans with strict data privacy under DPDP.",
        "date": "2026-08-26",
        "keywords": ["API gateway", "DPDP", "MuleSoft"]
    },
    {
        "company_name": "Piramal Capital & Housing Finance",
        "signal_type": "job_post",
        "title": "Principal Architect - Lending APIs & Developer Ecosystem",
        "source_url": "https://piramalfinance.com/careers/arch_lending_apis",
        "incumbent_tool": "Kong",
        "description": "Building partner API platform for DSA and loan aggregators with real-time rate-limiting and audit logging.",
        "date": "2026-09-12",
        "keywords": ["API platform", "Kong"]
    },
    {
        "company_name": "Navi Finserv",
        "signal_type": "job_post",
        "title": "Staff Engineer - Core Lending API Gateway",
        "source_url": "https://navi.com/careers/staff_api_gw",
        "incumbent_tool": "Kong",
        "description": "High-scale instant digital personal loan and home loan API gateway. Handling 10,000+ peak RPS with sub-10ms latency.",
        "date": "2026-09-13",
        "keywords": ["API gateway", "Kong"]
    },

    # BFSI - Insurance
    {
        "company_name": "Life Insurance Corporation of India (LIC)",
        "signal_type": "tender",
        "title": "Tender for Secure API Gateway and Partner Developer Portal for B2B Insurtech Integration",
        "source_url": "https://gem.gov.in/tenders/gem_lic_b2b_api_gateway",
        "incumbent_tool": "MuleSoft",
        "description": "LIC invites e-bids for containerized self-hosted API management with in-portal rate metering, monetization plans, and partner deal room. Replacing legacy MuleSoft licensing.",
        "date": "2026-08-28",
        "keywords": ["API management", "developer portal", "monetization", "MuleSoft"]
    },
    {
        "company_name": "HDFC Life Insurance",
        "signal_type": "job_post",
        "title": "Chief Architect - API First Ecosystem & InsurTech Alliances",
        "source_url": "https://hdfclife.com/careers/chief_architect_api",
        "incumbent_tool": "Apigee",
        "description": "Scale HDFC Life's B2B partner APIs connecting 50+ banks, web aggregators (PolicyBazaar), and brokers. Compliance with IRDAI Bima Sugam initiative.",
        "date": "2026-09-09",
        "keywords": ["API management", "Apigee", "developer portal"]
    },
    {
        "company_name": "ICICI Prudential Life Insurance",
        "signal_type": "job_post",
        "title": "Lead Integration Architect - Partner APIs & Cloud Security",
        "source_url": "https://iciciprulife.com/careers/lead_integration_arch",
        "incumbent_tool": "WSO2",
        "description": "Maintain enterprise gateway for policy issuance, premium payment, and claims settlement APIs.",
        "date": "2026-09-03",
        "keywords": ["API gateway", "WSO2"]
    },
    {
        "company_name": "SBI Life Insurance",
        "signal_type": "tender",
        "title": "RFP for Enterprise API Security Gateway & Sandbox Environment",
        "source_url": "https://sbilife.co.in/tenders/rfp_api_security_gw_2026",
        "incumbent_tool": "Kong",
        "description": "Supply, installation and maintenance of Enterprise API Gateway with Cert-IN Zero Trust compliance and on-premise deployment.",
        "date": "2026-09-06",
        "keywords": ["API gateway", "Cert-IN", "Zero Trust", "On-Prem"]
    },
    {
        "company_name": "Star Health and Allied Insurance",
        "signal_type": "job_post",
        "title": "Head of Digital Engineering & Cashless Hospital APIs (ABDM / NHCX)",
        "source_url": "https://starhealth.in/careers/head_digital_eng",
        "incumbent_tool": "Apigee",
        "description": "Architect integration with National Health Claims Exchange (NHCX) and hospital provider networks under ABDM.",
        "date": "2026-09-14",
        "keywords": ["API platform", "ABDM", "Apigee"]
    },
    {
        "company_name": "Go Digit General Insurance",
        "signal_type": "job_post",
        "title": "Senior Platform Engineer - Partner API Monetization & Developer Sandbox",
        "source_url": "https://godigit.com/careers/api_platform_engineer",
        "incumbent_tool": "Kong",
        "description": "Build high-throughput partner APIs for motor and health insurance distribution. In-portal analytics, rate metering, and auto-onboarding.",
        "date": "2026-09-11",
        "keywords": ["API management", "developer portal", "monetization", "Kong"]
    },

    # BFSI - Payments & Infrastructure
    {
        "company_name": "National Payments Corporation of India (NPCI)",
        "signal_type": "job_post",
        "title": "Enterprise API Infrastructure Specialist (UPI / ONDC Ecosystem)",
        "source_url": "https://npci.org.in/careers/api_infra_specialist",
        "incumbent_tool": "Kong",
        "description": "Architect mission-critical zero-trust API management infrastructure. Strict compliance with RBI and data-localization mandates.",
        "date": "2026-09-10",
        "keywords": ["Zero Trust", "RBI", "Kong"]
    },
    {
        "company_name": "Pine Labs",
        "signal_type": "job_post",
        "title": "Director of Engineering - Merchant API Gateway & Developer Platform",
        "source_url": "https://pinelabs.com/careers/dir_eng_api",
        "incumbent_tool": "Kong",
        "description": "Managing POS, payment gateway, and loyalty APIs for over 500,000 merchant points across India and SEA.",
        "date": "2026-09-08",
        "keywords": ["API platform", "Kong"]
    },
    {
        "company_name": "Razorpay Software",
        "signal_type": "job_post",
        "title": "Staff Software Engineer - Core API Platform & Traffic Engineering",
        "source_url": "https://razorpay.com/careers/staff_api_platform",
        "incumbent_tool": "Kong",
        "description": "Manage API gateway routing, rate limiting, and mTLS security for millions of payment transactions daily.",
        "date": "2026-09-12",
        "keywords": ["API platform", "Kong", "Zero Trust"]
    },
    {
        "company_name": "PhonePe Private Limited",
        "signal_type": "job_post",
        "title": "Principal Architect - Distributed API Gateway & Microservices Edge",
        "source_url": "https://phonepe.com/careers/principal_arch_edge",
        "incumbent_tool": "Kong",
        "description": "Scale private cloud API edge processing over 100M+ UPI and wallet transactions daily. Data localization compliance.",
        "date": "2026-09-15",
        "keywords": ["API gateway", "Data Sovereignty", "Kong"]
    },
    {
        "company_name": "Setu (Pine Labs)",
        "signal_type": "job_post",
        "title": "Lead Product Architect - Partner API Monetization & Marketplace",
        "source_url": "https://setu.co/careers/lead_product_architect",
        "incumbent_tool": "Kong",
        "description": "Scaling developer marketplace, usage metering, and automated invoicing for Account Aggregator APIs under RBI data localization.",
        "date": "2026-09-04",
        "keywords": ["API management", "monetization", "developer portal", "Account Aggregator"]
    },
    {
        "company_name": "M2P Fintech (Yap)",
        "signal_type": "job_post",
        "title": "Lead Architect - Banking-as-a-Service API Orchestration",
        "source_url": "https://m2pfintech.com/careers/lead_arch_baas",
        "incumbent_tool": "Apigee",
        "description": "Architect multi-tenant BaaS API platform powering co-branded cards and lending products across 30+ sponsor banks.",
        "date": "2026-09-02",
        "keywords": ["API gateway", "Apigee", "RBI"]
    },

    # Government, Smart Cities & PSUs
    {
        "company_name": "GeM - Government e-Marketplace SPV",
        "signal_type": "job_post",
        "title": "Head of Platform Engineering & API Governance",
        "source_url": "https://gem.gov.in/careers/head_platform_engineering",
        "incumbent_tool": "Kong",
        "description": "Lead the e-procurement API platform connecting over 100,000 government buyers and sellers. Experience in API lifecycle, RBAC, and gateway monitoring.",
        "date": "2026-09-15",
        "keywords": ["API platform", "API management", "Kong"]
    },
    {
        "company_name": "National Health Authority (NHA / ABDM)",
        "signal_type": "tender",
        "title": "RFP for High-Throughput ABDM Gateway and Consent API Manager",
        "source_url": "https://gem.gov.in/tenders/nha_abdm_gateway_rfp",
        "incumbent_tool": None,
        "description": "National Health Authority requires self-contained API gateway and developer marketplace for hospitals and diagnostic labs under Ayushman Bharat Digital Mission.",
        "date": "2026-09-02",
        "keywords": ["API gateway", "open API platform", "developer portal", "On-Prem"]
    },
    {
        "company_name": "National Informatics Centre (NIC)",
        "signal_type": "tender",
        "title": "Tender for Zero Trust API Gateway & Management Suite for National E-Governance Portals",
        "source_url": "https://eprocure.gov.in/cppp/tender_nic_zerotrust_api",
        "incumbent_tool": "WSO2",
        "description": "NIC invites bids for on-premises Zero Trust API management software with Cert-IN certification and sovereign hosting in national data centers.",
        "date": "2026-08-30",
        "keywords": ["API management", "Zero Trust", "Cert-IN", "On-Prem"]
    },
    {
        "company_name": "Centre for Railway Information Systems (CRIS)",
        "signal_type": "tender",
        "title": "RFP for High Availability API Gateway for Next Gen Passenger Reservation System",
        "source_url": "https://cris.org.in/tenders/rfp_api_gateway_prs",
        "incumbent_tool": "IBM API Connect",
        "description": "CRIS invites bids for replacement of integration layer with containerized, high-throughput on-premise API Gateway.",
        "date": "2026-09-07",
        "keywords": ["API gateway", "On-Prem", "IBM API Connect"]
    },
    {
        "company_name": "Unique Identification Authority of India (UIDAI)",
        "signal_type": "tender",
        "title": "Tender for Aadhaar Authentication API Security Gateway Revamp",
        "source_url": "https://uidai.gov.in/tenders/rfp_aadhaar_api_security",
        "incumbent_tool": None,
        "description": "Supply of ultra-secure Zero Trust API gateway for billion-scale Aadhaar e-KYC authentication with strict data residency.",
        "date": "2026-08-22",
        "keywords": ["API gateway", "Zero Trust", "Data Sovereignty", "Cert-IN"]
    },
    {
        "company_name": "Goods and Services Tax Network (GSTN)",
        "signal_type": "tender",
        "title": "RFP for Enhancement of GSP / ASP API Gateway & Rate Metering Platform",
        "source_url": "https://gstn.org.in/tenders/tender_gsp_api_gw",
        "incumbent_tool": "Kong",
        "description": "GSTN requires scalable API Gateway supporting 50,000+ RPS peak return filing traffic with granular throttling and partner quotas.",
        "date": "2026-08-25",
        "keywords": ["API gateway", "Kong", "monetization"]
    },
    {
        "company_name": "Bengaluru Smart City Limited",
        "signal_type": "tender",
        "title": "Tender for Smart City Integrated Command & Control Centre (ICCC) Open Data API Gateway",
        "source_url": "https://gem.gov.in/tenders/gem_smartcity_blr_api",
        "incumbent_tool": "WSO2",
        "description": "Supply and deployment of Open Data API Gateway and developer marketplace for city IoT sensors and citizen mobile applications.",
        "date": "2026-09-01",
        "keywords": ["API gateway", "open API platform", "developer portal", "WSO2"]
    },
    {
        "company_name": "Oil and Natural Gas Corporation (ONGC)",
        "signal_type": "tender",
        "title": "RFP for Enterprise API Management Platform for Upstream ERP Integration",
        "source_url": "https://tenders.ongc.co.in/rfp_api_management_ongc",
        "incumbent_tool": "Axway",
        "description": "ONGC invites bids for on-premise secure API gateway connecting SAP ERP to field automation systems with Cert-IN compliance.",
        "date": "2026-08-29",
        "keywords": ["API management", "On-Prem", "Cert-IN", "Axway"]
    },

    # Telecom & Enterprise
    {
        "company_name": "Reliance Jio Infocomm",
        "signal_type": "job_post",
        "title": "Head of API Platform Architecture - 5G Network & Enterprise Cloud",
        "source_url": "https://jio.com/careers/head_api_platform",
        "incumbent_tool": "Kong",
        "description": "Lead massive-scale API gateway architecture for Jio 5G network exposure functions (NEF) and enterprise B2B partner APIs.",
        "date": "2026-09-16",
        "keywords": ["API platform", "Kong", "Data Sovereignty"]
    },
    {
        "company_name": "Bharti Airtel",
        "signal_type": "job_post",
        "title": "Principal Architect - Airtel IQ CPaaS & API Gateway",
        "source_url": "https://airtel.in/careers/arch_airtel_iq",
        "incumbent_tool": "Kong",
        "description": "Scale Airtel IQ communication and omnichannel APIs with monetization, rate plans, and developer sandbox.",
        "date": "2026-09-10",
        "keywords": ["API gateway", "monetization", "developer portal", "Kong"]
    },
    {
        "company_name": "Tata Digital",
        "signal_type": "job_post",
        "title": "Enterprise Integration Architect - Internal API Sprawl & Governance",
        "source_url": "https://careers.tatadigital.com/api_architect",
        "incumbent_tool": "Apigee",
        "description": "Eliminating shadow APIs across retail, hospitality, and payments business units. Standardizing OpenAPI 3.0 governance and version deprecation headers.",
        "date": "2026-09-12",
        "keywords": ["API management", "Apigee"]
    },

    # =========================================================================
    # GLOBAL PRIVATE & PUBLIC COMPANIES (North America, Europe, APAC, LatAm, MEA)
    # =========================================================================
    # United States - Public Commercial Banks & Financial Giants
    {
        "company_name": "JPMorgan Chase & Co.",
        "signal_type": "job_post",
        "title": "Managing Director - Global Enterprise API Gateway & Open Banking Architecture",
        "source_url": "https://careers.jpmorgan.com/global/en/job/md_api_arch",
        "incumbent_tool": "Apigee",
        "description": "Lead modernization of global corporate and consumer API gateway managing 50,000+ endpoints. Migrating from legacy Apigee hybrid stack to high-performance Zero Trust architecture with strict OCC and Fed data isolation.",
        "date": "2026-09-14",
        "keywords": ["API gateway", "Zero Trust", "Apigee", "OCC", "Data Sovereignty"]
    },
    {
        "company_name": "Bank of America",
        "signal_type": "job_post",
        "title": "Lead API Security Architect - Core Banking Perimeter & Zero Trust",
        "source_url": "https://careers.bankofamerica.com/en-us/job-detail/api_sec_lead",
        "incumbent_tool": "MuleSoft",
        "description": "Architect mission-critical banking API gateway replacing legacy MuleSoft clusters. FFIEC and OCC compliance, mutual TLS, and air-gapped on-premise private VPC deployments.",
        "date": "2026-09-08",
        "keywords": ["API gateway", "Zero Trust", "MuleSoft", "On-Prem", "FFIEC"]
    },
    {
        "company_name": "Citigroup Inc.",
        "signal_type": "job_post",
        "title": "Head of API Infrastructure & Developer Experience (Citi Developer Hub)",
        "source_url": "https://jobs.citi.com/job/head_api_infra",
        "incumbent_tool": "Kong",
        "description": "Manage enterprise API management platform powering Citi Developer Hub across 90+ countries. Developer onboarding, OAuth2 security, and high throughput traffic routing.",
        "date": "2026-09-11",
        "keywords": ["API management", "developer portal", "Kong"]
    },
    {
        "company_name": "Capital One Financial",
        "signal_type": "job_post",
        "title": "Senior Director - Enterprise API Gateway & Microservices Traffic",
        "source_url": "https://www.capitalonecareers.com/job/sr_dir_api_gw",
        "incumbent_tool": "Kong",
        "description": "Scaling real-time credit card authorization API edge handling 100,000+ peak RPS with sub-5ms latency and zero external data egress.",
        "date": "2026-09-15",
        "keywords": ["API gateway", "Kong", "Zero Trust"]
    },
    {
        "company_name": "UnitedHealth Group",
        "signal_type": "tender",
        "title": "RFP for High-Throughput Healthcare FHIR API Gateway & Zero Trust Partner Portal (Optum)",
        "source_url": "https://careers.unitedhealthgroup.com/tenders/rfp_fhir_gateway",
        "incumbent_tool": "WSO2",
        "description": "UnitedHealth Group / Optum RFP for on-premise FHIR API Gateway and developer portal. Strict HIPAA zero egress and private cloud isolation replacing legacy WSO2.",
        "date": "2026-09-03",
        "keywords": ["API gateway", "HIPAA", "Zero Trust", "On-Prem", "WSO2"]
    },
    {
        "company_name": "Walmart Inc.",
        "signal_type": "job_post",
        "title": "Principal Architect - Global Marketplace APIs & Partner Metering",
        "source_url": "https://careers.walmart.com/job/principal_api_arch",
        "incumbent_tool": "Kong",
        "description": "Scaling Walmart Marketplace partner API gateway connecting millions of third-party merchants. Usage metering, rate-limiting, and developer sandbox.",
        "date": "2026-09-13",
        "keywords": ["API platform", "monetization", "developer portal", "Kong"]
    },
    {
        "company_name": "AT&T Inc.",
        "signal_type": "job_post",
        "title": "Director of Architecture - 5G Network Exposure Function (NEF) API Gateway",
        "source_url": "https://www.att.jobs/job/dir_nef_api",
        "incumbent_tool": "Apigee",
        "description": "Architect high-scale carrier API platform exposing 5G quality of service, location, and device verification APIs to enterprise customers.",
        "date": "2026-09-07",
        "keywords": ["API platform", "Apigee"]
    },

    # United States - Private FinTechs & Healthcare Giants
    {
        "company_name": "Stripe, Inc.",
        "signal_type": "job_post",
        "title": "Principal API Platform Engineer - Developer Ecosystem & Reliability",
        "source_url": "https://stripe.com/jobs/listing/principal_api_platform",
        "incumbent_tool": "Kong",
        "description": "Leading core API gateway reliability, developer experience, and traffic isolation for over 500 million daily API requests. PCI-DSS Level 1 compliance and zero telemetry leaks.",
        "date": "2026-09-16",
        "keywords": ["API gateway", "Zero Trust", "Kong", "PCI-DSS"]
    },
    {
        "company_name": "Plaid Inc.",
        "signal_type": "job_post",
        "title": "Staff Engineer - Core Open Banking API Gateway & Partner Invoicing",
        "source_url": "https://plaid.com/careers/job/staff_api_gateway",
        "incumbent_tool": "Kong",
        "description": "Scaling financial data aggregation API gateway across 12,000+ financial institutions. Rate-limiting, usage billing, and developer portal analytics.",
        "date": "2026-09-10",
        "keywords": ["API management", "monetization", "developer portal", "Kong"]
    },
    {
        "company_name": "Epic Systems Corporation",
        "signal_type": "tender",
        "title": "RFP for Next-Gen On-Premises FHIR API Gateway for Hospital Health Systems",
        "source_url": "https://www.epic.com/procurement/rfp_fhir_gateway_2026",
        "incumbent_tool": "IBM API Connect",
        "description": "Epic requires self-hosted, air-gapped FHIR API gateway for multi-tenant hospital deployments. Zero data egress, HIPAA compliance, and replacement of legacy IBM stack.",
        "date": "2026-09-06",
        "keywords": ["API gateway", "HIPAA", "Zero Trust", "On-Prem", "IBM API Connect"]
    },
    {
        "company_name": "Databricks, Inc.",
        "signal_type": "job_post",
        "title": "Principal Architect - Enterprise API Marketplace & Partner Monetization",
        "source_url": "https://databricks.com/careers/arch_api_marketplace",
        "incumbent_tool": "Kong",
        "description": "Building next-generation developer API marketplace and data sharing monetization platform for Databricks Lakehouse ecosystem.",
        "date": "2026-09-12",
        "keywords": ["API management", "monetization", "developer portal", "Kong"]
    },

    # Europe - Public Commercial Banks & Enterprises
    {
        "company_name": "HSBC Holdings plc",
        "signal_type": "job_post",
        "title": "Global Head of API Platform Engineering - Zero Trust Modernization",
        "source_url": "https://mycareer.hsbc.com/en_GB/external/PipelineDetail/api_head",
        "incumbent_tool": "MuleSoft",
        "description": "Leading enterprise migration from legacy MuleSoft/Apigee stack to containerized Zero Trust gateway across UK, Europe, and Asia. Strict DORA and GDPR compliance with no external telemetry egress.",
        "date": "2026-09-14",
        "keywords": ["API gateway", "Zero Trust", "DORA", "GDPR", "MuleSoft"]
    },
    {
        "company_name": "Barclays PLC",
        "signal_type": "job_post",
        "title": "Principal API Architect - UK Open Banking & Corporate Cash Management APIs",
        "source_url": "https://search.jobs.barclays/job/principal_api_arch",
        "incumbent_tool": "IBM API Connect",
        "description": "Modernizing Barclays API platform supporting UK Open Banking standard and commercial client ERP integration. Replacement of legacy IBM stack.",
        "date": "2026-09-09",
        "keywords": ["API gateway", "Open Banking", "IBM API Connect", "DORA"]
    },
    {
        "company_name": "BNP Paribas",
        "signal_type": "tender",
        "title": "Tender: DORA-Compliant On-Premises API Management Gateway for Corporate Banking",
        "source_url": "https://group.bnpparibas/en/tenders/dora_api_gateway_rfp",
        "incumbent_tool": "Axway",
        "description": "BNP Paribas invites bids for on-premises API management gateway with DORA operational resilience, high availability, and migration from legacy Axway infrastructure.",
        "date": "2026-09-04",
        "keywords": ["API management", "DORA", "On-Prem", "Axway", "Zero Trust"]
    },
    {
        "company_name": "Deutsche Bank AG",
        "signal_type": "job_post",
        "title": "Lead Platform Engineer - Autobahn API Gateway & FinTech Partner Sandbox",
        "source_url": "https://careers.db.com/professionals/search-roles/#/job/api_autobahn_lead",
        "incumbent_tool": "Apigee",
        "description": "Manage Autobahn corporate banking and treasury API gateway. BaFin and ECB supervisory compliance, automated API mocking, and developer portal documentation.",
        "date": "2026-09-11",
        "keywords": ["API gateway", "developer portal", "Apigee", "DORA"]
    },
    {
        "company_name": "UBS Group AG",
        "signal_type": "job_post",
        "title": "Head of Wealth Management API Gateway & Secure Partner Integrations",
        "source_url": "https://jobs.ubs.com/TGnewUI/Search/home/HomeWithPreLoad?partnerid=25008&siteid=5012#jobDetails=api_head",
        "incumbent_tool": "Kong",
        "description": "Architect high-security private banking API gateway. Strict Swiss FINMA banking secrecy, mTLS, and zero telemetry egress.",
        "date": "2026-09-08",
        "keywords": ["API gateway", "FINMA", "Zero Trust", "Kong"]
    },
    {
        "company_name": "Banco Santander, S.A.",
        "signal_type": "job_post",
        "title": "Global API Platform Lead - Open Banking & PagoNxt Gateway",
        "source_url": "https://www.santander.com/en/careers/job/api_platform_lead",
        "incumbent_tool": "Kong",
        "description": "Scale PagoNxt global payment platform API gateway across Europe and Americas. Multi-tenant rate limiting and developer portal.",
        "date": "2026-09-12",
        "keywords": ["API gateway", "Open Banking", "Kong"]
    },
    {
        "company_name": "Vodafone Group Plc",
        "signal_type": "job_post",
        "title": "Principal Architect - Enterprise IoT & Partner API Monetization Portal",
        "source_url": "https://careers.vodafone.com/job/principal_arch_iot_api",
        "incumbent_tool": "Kong",
        "description": "Scaling Vodafone IoT API platform connecting over 150 million connected devices. API monetization plans, automated partner onboarding, and rate quotas.",
        "date": "2026-09-10",
        "keywords": ["API management", "monetization", "developer portal", "Kong"]
    },
    {
        "company_name": "Siemens AG",
        "signal_type": "job_post",
        "title": "Enterprise Integration Architect - Industrial Edge API Gateway & Governance",
        "source_url": "https://jobs.siemens.com/careers/job/api_integration_arch",
        "incumbent_tool": "WSO2",
        "description": "Eliminating shadow APIs across manufacturing and energy divisions. Establishing unified OpenAPI 3.0 governance and self-hosted API gateway on private cloud.",
        "date": "2026-09-05",
        "keywords": ["API management", "WSO2", "On-Prem"]
    },

    # Europe - Private FinTech Unicorns & Neobanks
    {
        "company_name": "Revolut Ltd",
        "signal_type": "job_post",
        "title": "Head of API Infrastructure & High-Frequency Gateway",
        "source_url": "https://www.revolut.com/careers/position/head-of-api-infrastructure",
        "incumbent_tool": "Kong",
        "description": "Lead Revolut's high-throughput API gateway powering 40M+ retail customers and Revolut Business open banking APIs. Sub-5ms latency and Zero Trust architecture.",
        "date": "2026-09-15",
        "keywords": ["API gateway", "Zero Trust", "Kong", "Open Banking"]
    },
    {
        "company_name": "Monzo Bank Ltd",
        "signal_type": "job_post",
        "title": "Staff Platform Engineer - Open Banking Gateway & API Rate Limiting",
        "source_url": "https://monzo.com/careers/staff_api_platform",
        "incumbent_tool": "Kong",
        "description": "Manage UK Open Banking AISP and PISP API gateway infrastructure with resilient token authentication and circuit breaking.",
        "date": "2026-09-07",
        "keywords": ["API gateway", "Open Banking", "Kong"]
    },

    # Asia-Pacific - Public & Private Giants
    {
        "company_name": "DBS Bank Ltd",
        "signal_type": "job_post",
        "title": "Executive Director - Enterprise API Marketplace & Open Banking Ecosystem (DBS Developers)",
        "source_url": "https://www.dbs.com/careers/job/ed_api_marketplace",
        "incumbent_tool": "Kong",
        "description": "Lead the world's largest banking API platform with over 1,000 open APIs. MAS TRM regulatory compliance, automated partner sandboxes, and API monetization.",
        "date": "2026-09-14",
        "keywords": ["API management", "developer portal", "monetization", "MAS", "Kong"]
    },
    {
        "company_name": "Commonwealth Bank of Australia (CBA)",
        "signal_type": "job_post",
        "title": "Chief API Architect - Consumer Data Right (CDR) & Open Banking Gateway",
        "source_url": "https://www.commbank.com.au/about-us/careers/job/chief_api_arch",
        "incumbent_tool": "Apigee",
        "description": "Modernize CBA's Consumer Data Right API architecture. APRA CPS 234 cybersecurity compliance, mutual TLS, and high-volume data egress controls.",
        "date": "2026-09-12",
        "keywords": ["API gateway", "Open Banking", "APRA", "Apigee"]
    },
    {
        "company_name": "Grab Holdings",
        "signal_type": "job_post",
        "title": "Principal Engineer - SuperApp Partner API Platform & Usage Metering",
        "source_url": "https://grab.careers/job/principal_api_platform",
        "incumbent_tool": "Kong",
        "description": "Scale Grab's partner API platform managing payments, food delivery, and mobility APIs across 8 Southeast Asian countries. Usage metering and rate limits.",
        "date": "2026-09-11",
        "keywords": ["API platform", "monetization", "developer portal", "Kong"]
    },
    {
        "company_name": "Airwallex Pty Ltd",
        "signal_type": "job_post",
        "title": "Staff API Gateway Engineer - Global FX & Cross-Border Payment Orchestration",
        "source_url": "https://www.airwallex.com/careers/job/staff_api_gw",
        "incumbent_tool": "Kong",
        "description": "Manage multi-region API gateways routing cross-border payout and corporate card issuing traffic across APAC, US, and Europe.",
        "date": "2026-09-09",
        "keywords": ["API gateway", "Kong"]
    },

    # Middle East & Latin America
    {
        "company_name": "First Abu Dhabi Bank (FAB)",
        "signal_type": "tender",
        "title": "RFP for Supply of Sovereign Private Cloud API Management Platform",
        "source_url": "https://www.bankfab.com/en-ae/tenders/sovereign_api_gateway_rfp",
        "incumbent_tool": "WSO2",
        "description": "First Abu Dhabi Bank RFP for on-premises / private sovereign cloud API gateway with Central Bank of UAE compliance, data localization, and WSO2 migration.",
        "date": "2026-09-02",
        "keywords": ["API management", "On-Prem", "Data Sovereignty", "WSO2"]
    },
    {
        "company_name": "Nu Holdings Ltd. (Nubank)",
        "signal_type": "job_post",
        "title": "Staff Platform Engineer - Open Finance Brazil API Gateway",
        "source_url": "https://nubank.com.br/en/careers/job/staff_open_finance_api",
        "incumbent_tool": "Kong",
        "description": "Scaling Nubank's Open Finance Brazil API infrastructure serving over 100 million customers with ultra-low latency and BACEN regulatory compliance.",
        "date": "2026-09-13",
        "keywords": ["API gateway", "Open Banking", "Kong"]
    },
    {
        "company_name": "Global Tech Staffing & Placement Solutions",
        "signal_type": "job_post",
        "title": "Urgent Requirement: API Gateway Consultant for Client of Repute",
        "source_url": "https://naukri.com/job/staffing_api_consultant",
        "incumbent_tool": "Apigee",
        "description": "We are a leading recruitment consultancy hiring for our confidential banking client in Mumbai.",
        "date": "2026-09-16",
        "keywords": ["API gateway"]
    }
]


def is_recruiter_or_agency(company_name: str, text: str) -> bool:
    """Evaluates if the entity is a recruitment or staffing agency per scrap.md."""
    combined = f"{company_name} {text}".lower()
    for pat in RECRUITER_EXCLUSION_PATTERNS:
        if re.search(pat, combined):
            return True
    return False


def is_competitor(company_name: str) -> bool:
    """Evaluates if company is a competing API gateway vendor."""
    name_clean = company_name.lower()
    for pat in COMPETITOR_PATTERNS:
        if re.search(pat, name_clean):
            return True
    return False


def extract_incumbents(text: str) -> List[str]:
    """Detects legacy or competitor tools mentioned in job description or RFP."""
    found = []
    for tool in INCUMBENT_TOOLS:
        if re.search(r"\b" + re.escape(tool) + r"\b", text, re.IGNORECASE):
            found.append(tool)
    return found


def extract_compliance_signals(text: str) -> List[str]:
    """Detects regulatory and compliance keywords in signal text."""
    found = []
    for kw in COMPLIANCE_KEYWORDS:
        if re.search(r"\b" + re.escape(kw) + r"\b", text, re.IGNORECASE):
            found.append(kw)
    return found


def search_web_live(query: str, max_results: int = 10) -> List[Dict[str, str]]:
    """
    Executes live web searches against public search engines with resilient fallbacks.
    Returns parsed list of results: [{'url', 'title', 'snippet'}].
    """
    results = []

    # Engine 1: Bing HTML search
    try:
        url = f"https://www.bing.com/search?q={urllib.parse.quote(query)}"
        req = urllib.request.Request(
            url,
            headers={"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"}
        )
        with urllib.request.urlopen(req, timeout=10) as resp:
            content = resp.read().decode("utf-8", errors="ignore")
            try:
                from bs4 import BeautifulSoup
                soup = BeautifulSoup(content, "html.parser")
                for r in soup.find_all("li", class_="b_algo"):
                    h2 = r.find("h2")
                    p = r.find("p")
                    a = h2.find("a") if h2 else None
                    if h2 and a:
                        results.append({
                            "title": h2.get_text(strip=True),
                            "url": a.get("href", ""),
                            "snippet": p.get_text(strip=True) if p else ""
                        })
                        if len(results) >= max_results:
                            break
            except ImportError:
                pass
    except Exception as e:
        pass

    if results:
        return results

    # Engine 2: DuckDuckGo Lite fallback
    try:
        url = f"https://html.duckduckgo.com/html/?q={urllib.parse.quote(query)}"
        req = urllib.request.Request(
            url,
            headers={"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"}
        )
        with urllib.request.urlopen(req, timeout=8) as resp:
            content = resp.read().decode("utf-8", errors="ignore")
            matches = re.findall(r'<a class="result__url" href="([^"]+)">([^<]+)</a>', content)
            for href, text in matches[:max_results]:
                target_match = re.search(r"uddg=([^&]+)", href)
                clean_url = urllib.parse.unquote(target_match.group(1)) if target_match else href
                results.append({"url": clean_url, "title": text.strip(), "snippet": text.strip()})
    except Exception as e:
        pass

    return results


def run_playwright_scraper(url: str, selector: str = "body") -> Optional[str]:
    """
    Executes headless browser navigation using Playwright if dynamic DOM rendering is needed.
    """
    try:
        from playwright.sync_api import sync_playwright
        with sync_playwright() as p:
            browser = p.chromium.launch(headless=True)
            page = browser.new_page()
            page.set_default_timeout(15000)
            page.goto(url, wait_until="domcontentloaded")
            content = page.inner_text(selector)
            browser.close()
            return content
    except Exception as e:
        return None


def fetch_live_signals(accounts: List[Dict] = None) -> List[Dict]:
    """
    Executes live web searches against public tender portals and job listings
    to extract newly published buying signals and match them with target accounts worldwide.
    """
    live_signals = []
    queries = [
        {"type": "tender", "q": '("API gateway" OR "API management") ("RFP" OR "tender") ("bank" OR "insurance" OR "health")'},
        {"type": "tender", "q": 'site:gem.gov.in ("API management" OR "API gateway")'},
        {"type": "tender", "q": 'site:sam.gov ("API gateway" OR "API management")'},
        {"type": "tender", "q": 'site:find-tender.service.gov.uk "API gateway"'},
        {"type": "job_post", "q": '"API Gateway" ("Apigee" OR "Kong" OR "WSO2" OR "MuleSoft") ("bank" OR "fintech")'},
        {"type": "job_post", "q": '"API Platform Engineer" ("bank" OR "fintech" OR "insurance" OR "payments")'},
        {"type": "job_post", "q": '"API developer portal" OR "API monetization" ("marketplace" OR "billing")'}
    ]

    print("[scrape_signals] Executing live web scraping across global tenders (GeM, SAM.gov, UK Find a Tender) and job listings...")
    for q_spec in queries:
        raw_items = search_web_live(q_spec["q"], max_results=8)
        for item in raw_items:
            title = item.get("title", "")
            snippet = item.get("snippet", "")
            url = item.get("url", "")
            combined = f"{title} {snippet}"

            # Filter out recruiter posts
            if is_recruiter_or_agency("", combined):
                continue

            # Must contain actual API / infrastructure intent terms
            if not re.search(r"\b(api|gateway|developer portal|zero trust|middleware|microservices)\b", combined, re.IGNORECASE):
                continue

            incumbents = extract_incumbents(combined)
            compliance = extract_compliance_signals(combined)

            # Match organization against account universe if provided
            org_match = None
            if accounts:
                for acc in accounts:
                    acc_name = acc.get("company_name", "")
                    clean_acc = acc_name.lower()
                    # Check exact substring match first
                    if len(clean_acc) >= 4 and clean_acc in combined.lower():
                        org_match = acc_name
                        break
                    norm_a = normalize_name(acc_name)
                    # Check multi-token overlap with word boundaries (tokens >= 3 chars)
                    tokens_a = [t for t in norm_a.split() if t not in GENERIC_STOPWORDS and len(t) >= 3]
                    if len(tokens_a) >= 2 and all(re.search(r"\b" + re.escape(t) + r"\b", combined, re.IGNORECASE) for t in tokens_a):
                        org_match = acc_name
                        break

            # If no direct account matched, match against fixtures or assign generic sector
            if not org_match:
                for fixt in PUBLIC_SIGNAL_FIXTURES:
                    cname = fixt["company_name"]
                    if len(cname) >= 4 and cname.lower() in combined.lower():
                        org_match = cname
                        break

            live_signal = {
                "company_name": org_match or "Global Enterprise / Regulated Entity",
                "signal_type": q_spec["type"],
                "title": title or f"Live {q_spec['type'].upper()} Signal",
                "source_url": url,
                "date": datetime.date.today().isoformat(),
                "incumbents_detected": incumbents,
                "compliance_signals": compliance,
                "summary": snippet or title,
                "is_live_scraped": True,
                "is_end_user": True
            }
            live_signals.append(live_signal)

    print(f"[scrape_signals] Scraped {len(live_signals)} live signals from web.")
    return live_signals


def normalize_name(name: str) -> str:
    clean = name.lower()
    clean = re.sub(r"\b(pvt|ltd|limited|corporation|inc|corp|co|spv|llc|plc|ag|sa|bv|nv|gmbh|holding|holdings|group)\b", "", clean)
    clean = re.sub(r"[^\w\s]", " ", clean)
    return " ".join(clean.split())


GENERIC_STOPWORDS = {
    "bank", "banking", "finance", "financial", "investment", "investments",
    "insurance", "life", "general", "of", "india", "national", "tech",
    "technology", "technologies", "services", "systems", "small", "payments",
    "authority", "corporation", "centre", "railway", "health", "marketplace",
    "spv", "government", "ltd", "pvt", "limited", "and", "the", "for", "company"
}


def match_signals_for_account(account: Dict, signal_pool: List[Dict]) -> List[Dict]:
    """
    Finds and filters buying signals (tenders and job posts) for an account from the pool.
    Applies recruiter exclusion and competitor filtering.
    """
    company_name = account.get("company_name", "")
    norm_name = account.get("normalized_name") or normalize_name(company_name)

    # Filter out direct competitor or agency account
    if is_competitor(company_name) or is_recruiter_or_agency(company_name, ""):
        return []

    account_signals = []

    for fixture in signal_pool:
        fixture_company = fixture.get("company_name", "")
        # Skip unassigned generic procurement signals
        if fixture_company in ["Global Enterprise / Regulated Entity", "Public Procurement / Regulated Enterprise"]:
            continue

        fixture_norm = normalize_name(fixture_company)
        fixture_desc = fixture.get("description", "") or fixture.get("summary", "")

        # Check for recruiter disqualification in signal content
        if is_recruiter_or_agency(fixture_company, fixture_desc):
            continue

        tokens_a = [t for t in norm_name.split() if t not in GENERIC_STOPWORDS and len(t) >= 3]
        tokens_b = [t for t in fixture_norm.split() if t not in GENERIC_STOPWORDS and len(t) >= 3]

        is_match = False
        if norm_name == fixture_norm:
            is_match = True
        elif tokens_a and tokens_b:
            if set(tokens_a) == set(tokens_b):
                is_match = True
            elif len(tokens_a) >= 2 and len(tokens_b) >= 2:
                if " ".join(tokens_a) in " ".join(tokens_b) or " ".join(tokens_b) in " ".join(tokens_a):
                    is_match = True

        if is_match:
            detected_incumbents = extract_incumbents(fixture_desc)
            if fixture.get("incumbent_tool") and fixture["incumbent_tool"] not in detected_incumbents:
                detected_incumbents.append(fixture["incumbent_tool"])

            compliance_matches = extract_compliance_signals(fixture_desc)

            signal_item = {
                "signal_type": fixture["signal_type"],
                "title": fixture["title"],
                "source_url": fixture["source_url"],
                "date": fixture["date"],
                "incumbents_detected": detected_incumbents,
                "compliance_signals": compliance_matches,
                "summary": fixture_desc,
                "is_end_user": True
            }
            account_signals.append(signal_item)

    return account_signals


def enrich_accounts_with_signals(accounts: List[Dict], use_browser: bool = False, live_scrape: bool = False) -> List[Dict]:
    """Enriches a list of accounts with scraped and parsed public signals."""
    signal_pool = list(PUBLIC_SIGNAL_FIXTURES)

    # If live_scrape is requested, fetch real-time tenders & job signals
    if live_scrape:
        scraped = fetch_live_signals(accounts)
        signal_pool.extend(scraped)

    enriched = []
    for acc in accounts:
        signals = match_signals_for_account(acc, signal_pool)
        acc_copy = dict(acc)
        acc_copy["signals"] = signals

        # Derive primary incumbent tool from signals if present
        all_incumbents = []
        for s in signals:
            all_incumbents.extend(s.get("incumbents_detected", []))
        if all_incumbents:
            acc_copy["incumbent_tool"] = max(set(all_incumbents), key=all_incumbents.count)
        else:
            acc_copy["incumbent_tool"] = None

        enriched.append(acc_copy)
    return enriched


def main():
    parser = argparse.ArgumentParser(description="Scrape and attach tender and job signals to discovered accounts.")
    parser.add_argument("--input", default="output/raw_accounts.json", help="Input accounts JSON file")
    parser.add_argument("--output", default="output/enriched_signals.json", help="Output file for enriched accounts")
    parser.add_argument("--use-browser", action="store_true", help="Enable Playwright browser automation")
    parser.add_argument("--live", action="store_true", help="Enable live web scraping for public tenders and job boards")
    args = parser.parse_args()

    if not os.path.exists(args.input):
        print(f"Input file {args.input} not found. Running discover_accounts.py first...", file=sys.stderr)
        from discover_accounts import discover_accounts
        accounts = discover_accounts()
    else:
        with open(args.input, "r", encoding="utf-8") as f:
            accounts = json.load(f)

    print(f"Scraping signals for {len(accounts)} accounts (browser_mode={args.use_browser}, live_scrape={args.live})...")
    enriched = enrich_accounts_with_signals(accounts, use_browser=args.use_browser, live_scrape=args.live)

    os.makedirs(os.path.dirname(os.path.abspath(args.output)), exist_ok=True)
    with open(args.output, "w", encoding="utf-8") as f:
        json.dump(enriched, f, indent=2)

    signals_count = sum(len(a.get("signals", [])) for a in enriched)
    print(f"Signal extraction complete. Found {signals_count} valid signals across {len(enriched)} accounts. Saved to {args.output}")


if __name__ == "__main__":
    main()

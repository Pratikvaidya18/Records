# Status

Updated 19 October 2026. Branch `claude/records-baseline-and-pilot`. Synthetic data only.

## Done and verified (build e21f62c, evidence in docs/evidence/product-e21f62c)

- v2 product on the owner's information architecture: landing, coverage, pricing, sign-up, onboarding, data,
  validation tiers, applicability, register bundles, returns calendar and files, notices, people and access,
  MySpace chat. 12 product journeys and 2 pilot journeys pass end to end in a browser; walkthrough video recorded.
- 701 register/return/notice formats (432 owner pan-India + 269 Karma pack). Pinned Chromium PDF, XLSX template
  fill, LibreOffice notice PDFs with Indic fonts.
- Date-based regimes (old law to 20-11-2025, Labour Codes after, Central fallback, continuing S&E/PT/LWF).
- Returns files: EPF ECR, ESIC, PT, LWF. Independent verifiers: bundle 109/109, notices PASS, ECR.

## Phase 2 — in progress (every MENU_CONFIG and owner-sitemap screen)

| Workstream | Scope | State |
|---|---|---|
| A | Organisation, entities, portfolios, context switcher, onboarding hierarchy and bulk location upload at scale (10,000+ locations; factory, contractor, BOCW, ISMW and other establishment types) | in progress |
| B | Approvals, run steps RUN05–RUN15, mapping, facts, requests, advisory, delivery | **complete** |
| C | Managed service queue, support access, returns workbench | in progress |
| D | Register builder, rule governance, sandbox, releases | in progress |
| E | Administration, audit, credits, invoices, Razorpay adapter (test mode, fake gateway in tests) | in progress |
| F | Validation rule catalogue (owner's 130 + statutory/logical/arithmetic extras), MW/LWF/leave tables | in progress |
| G | Scenario matrix and E2E suite (incl. 1 / 1,000 / 10,000-location companies) | in progress |
| H | Scope, evidence, records, insights, tasks | in progress |

Latest full run (snapshot 80f4c5c): Go 2,467 pass / 26 fail; vitest 652 pass / 21 fail. The failures are legacy
baseline suites, one latency-budget test and frontend tests stale against phase-2 screens; being fixed. Release
requires zero failures, a from-scratch pipeline run and a new walkthrough video.

## Blocked or needs the owner

- Live payments: Razorpay account, KYC, live keys and webhook URL (code works in test mode only).
- Hosting decision; OTP/MFA provider approval.
- Registers Part 2 pack; Maharashtra PT due-date conflict; three leave/pay binding confirmations; Central Code
  date (21 Nov 2025 or 8 May 2026); confirmation of D-017.
- Official sources unreachable from the build environment (labour.gov.in, egazette, esic, clc); epfo.gov.in
  needs allowlisting.
- Legal review of outputs. Nothing here is legally certified.

## Phase 3 (after phase 2)

PostgreSQL as the running store with RLS and query plans; security scans and independent review; load and
latency tests against the budgets in ENGINEERING_STANDARDS.md; code-quality sweep.

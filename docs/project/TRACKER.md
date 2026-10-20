# Delivery tracker

Single source of truth for what is done, in progress and left. Updated at every pushed snapshot.
Last update: 19 October 2026, 19:50 UTC. Branch `claude/records-baseline-and-pilot` (`main` is brought level at each release).

Legend: **Done** = built, own tests pass, screens on GitHub. **In progress** = a workstream is on it now.
**Next** = queued. **Owner** = needs a decision or action from Pratik / Karma.

## 1. Phase 2 — every specified screen built

| # | Item | Status | Evidence |
|---|---|---|---|
| A | Organisation, groups, entities, portfolios (company / consultant / contractor), context switcher | Done | `docs/evidence/phase2/screens/A` |
| A | Onboarding hierarchy, establishment types (S&E, factory, contractor, BOCW, ISMW, plantation, mine, transport, beedi), registrations, jurisdiction | Done | `ONBOARDING_SCALE.md` |
| A | Bulk upload at scale: paged location list, idempotent re-upload (PG-20), batched writes for 10,000 rows (PG-21), CLRA per contractor, persisted import jobs, readable labels | In progress | |
| B | Approvals (maker ≠ checker), run steps RUN05–RUN15, missing-information requests, advisory, secure delivery | Done | `screens/B` |
| B | Mapping: proposals (template → org synonym → canonical → owner dictionary → curated), overrides, transforms, templates with versions, compare, restore, drift on revised files | Done | `screens/B`, `screens/G` mapping loop |
| C | Managed service (Karma queue, cases, time-bound support access), returns workbench (11 annual returns), return workspace, evidence vault, ops queues | Done | `screens/C` |
| D | Register builder (9 guided steps, bindings, calculations, preview, tests, maker / checker / publisher), rules, sandbox, releases, obligation library | Done | `screens/D` |
| D | Builder: date-wise versions (effective from / to), usability audit and fixes, edit published format, formats without bindings blocked (PG-17) | In progress | |
| E | Administration: audit log, support grants, privacy, retention, CMS, pricing, credits, invoices, operations, billing screens | Done | `screens/E` |
| E | Razorpay adapter (test mode, fake gateway in tests) | Done — live needs Owner | GAPS PG-13 |
| E | Billing page total equals server charge (PG-19) | Done | `TestPlanQuoteEqualsCheckoutAmount` |
| F | Validation: 287 rules (130 owner + 157 statutory / logical / arithmetic), 588 rule test cases, 1,000 employees in 0.24 s | Done | `docs/research/VALIDATION_RULES.md` |
| G | Scenario matrix (198 rows) and 1,413 browser tests across 17 suites | Done | `SCENARIO_MATRIX.md` |
| H | Scope (matrix, why, overrides, requests), evidence vault, records binder, lock as final, insights, tasks with SLA | Done | `screens/H` |

## 2. Added from owner review, 19 October

| # | Item | Status |
|---|---|---|
| S | India-wide payroll header dictionary: thousands of allowance / deduction / attendance names incl. short forms and Hindi / regional transliterations, wired into mapping | In progress |
| N | Compliance calendar (returns, registers, notices, licence renewals, data deadlines), iCal feed, reminder rules, escalation | In progress |
| N | Chasers by email and WhatsApp: built in outbox mode (rendered, stored, not sent) | In progress — sending needs Owner (provider) |
| N | Penalty reference per obligation (register not maintained, return not filed, notice, licence, PF / ESI interest and damages) with sources, shown on overdue items | In progress |
| T | Karma / Records input template filtered to the registers that apply: only the columns needed, each marked with the forms that need it; upload checked against that scope | In progress |
| R | Format coverage for every state and UT (north-east, J&K, Ladakh, all UTs): coverage report, Central-form fallbacks with legal basis, missing state forms added from public sources; full returns universe (~300) encoded and driving the calendar | Done — `docs/research/COVERAGE_BY_STATE.md`, `docs/research/RETURNS_UNIVERSE.md`; official state forms for J&K, NE states' S&E and factories not obtainable (GAPS PG-28) |
| F | Minimum wages for New Delhi and Andaman & Nicobar were not matched (spelling) | Done (fix pushed) |
| P | Applicability by layer: company defaults (establishment types, industry incl. central-sphere industries, appropriate government, headcount) with location overrides; appropriate government decided per Act; company-level common registers + state-wise location registers + per-contractor; central-sphere companies get Central rules for sphere Acts and state S&E / PT / LWF / Factories | In progress |
| F | Wage validation coverage table (MW, OT, deduction limits, payment dates, equal pay, bonus, PF / ESI base, PT / LWF); Code on Wages 50% finding → "Restructure on wages.complymgmt.ai in 3 steps" (download anonymised workbook, restructure there, upload result back and re-validate) | In progress |
| X | BRD / PRD traceability: every R01–R18 clause, the 7 journeys and acceptance criteria checked against code and tests, with status and owner | In progress |
| V | Legal data freshness: every rate, slab, ceiling, due date and Labour Code notification checked for newer notifications (owner's 2026 notifications and gazettes plus public sources); "as of / last verified" shown; stale warnings | In progress |
| L | Live-data regression on the transferred client files (approved, D-019): intake, mapping hit rate, conversion, validation by tier, bundles, returns; anonymised results only; copies deleted after | In progress |
| Y | Contractor compliance for principal employers: portal with invited contractor users, document checks, challan reconciliation, minimum wages, RAG per contract/site/month with trend, advisory payment recommendation, PDF/XLSX report, chasers through N, settings in K's registry, one principal-employer account across contractor tenants with consent, bulk documents, PF/ESI amounts read from the ECR and ESIC files and reconciled per worker (CTR04–CTR07) | Done |
| O1 | Employee documents (wage slips, employment cards, service certificates, leave cards) and digital signing (PAdES, DSC / eSign provider pluggable) and bound-register print profiles | In progress |
| O2 | Amendments after lock (amended version linked to the locked original, amendment line on every page, change summary, maker-checker approval, delivery target and history, filed returns flagged), display-notice proof (photo upload without metadata, review, coverage, renewal on change, cycle in Settings, calendar items, inspection-pack annexure), year-end consolidation (12 monthly runs, completeness, YoY, consolidated dataset, annual registers, year-end returns, quick presets) | Done (`screens/O2`) |
| I | Connectors: HRMS / payroll (SFTP / CSV, REST, Keka, Darwinbox, greytHR, Zoho, SuccessFactors, Oracle shells); module connectors with subscribe prompts (inspections and licences: experience platform; challans: Payroll Compliance; restructuring: wages.complymgmt.ai) | Done — live needs Owner (vendor API access, module endpoints, hand-off key; `CONNECTORS.md`) |
| K | Settings and decisions registry: everything configurable, versioned, per environment (UAT / prod) and org | In progress |
| Z | Independent Go bug hunt: static analysis, race detector, fuzzing, cross-consistency of totals | In progress |
| P | Layered applicability: company defaults and location overrides with sources, appropriate government per Act (sphere table with legal basis), registers grouped company / location / contractor, contractor engagements, minimum-wage government per employee | Done (pending legal review of the sphere table) |
| Q | Quick bundles (one-click presets), saved presets, monthly schedule, inline output viewer, faster generation, PT / LWF presets (PG-18) | In progress |
| O1 | Employee documents (wage slips, employment cards, service certificates, leave cards) per employee with a ZIP and a combined PDF; PAdES signing with a pluggable provider and verification (D-023); bound-register print profiles (opening certificate, page serials, binding margin, A3 / legal, blank ruled pages, numbering through a yearly volume); OSH rule 6 letter of appointment; register bundles signed in the prescribed capacity (D-024); signature block on every register, lock and delivery blocked until signed (digitally or by hand), signed registers of record kept with the employer (D-025) | Done — production signing needs Owner (DSC / eSign provider) |
| U | Bulk upload everywhere it applies: one framework (template with README, dry-run preview, error report, atomic idempotent commit, async jobs, audit, same capabilities) and 11 new imports (people, contractor sites, registrations, clients, employee changes, classification, synonyms, scope holds, tasks, return filings, information answers); intake on every upload path: password-protected files named, control totals, .xls/.xlsb/.ods via pinned LibreOffice, DOCX/HTML/text-PDF tables; OCR blocked (GAPS PG-U1); `BULK_UPLOADS.md`, `screens/U` | Done |
| V | Parameter freshness: registry per family and state (200 entries), researched rows with sources (187 minimum-wage, 12 other, 22 Labour Code rule reports), 14 conflicts for the owner, minimum-wage revision calendar with close-out by published release, quarterly reviews, Data freshness screen, badges on validation and coverage | Done — `docs/research/FRESHNESS_REPORT.md`, `screens/V` |

## 3. Release (after sections 1 and 2)

| Step | Status |
|---|---|
| Serial from-scratch run: Go, vitest, all browser journeys and 1,413 scenario tests on fresh data | Next |
| Fix every failure; rerun until zero | Next |
| Independent checkers (bundle, notices, ECR) | Next |
| New walkthrough video of every screen | Next |
| README / STATUS update, `main` brought level | Next |

## 4. Phase 3 — hardening

| Item | Status |
|---|---|
| PostgreSQL as the running store, row-level security, query plans (also the real fix for PG-21) | Next |
| Security scans (gosec, govulncheck, npm audit, gitleaks, ZAP) and independent review | Next |
| Load and latency tests against the budgets in ENGINEERING_STANDARDS.md | Next |
| Accessibility (keyboard, focus, axe scan, phone / tablet) and resilience scenarios | Next |
| Code-quality sweep (linters to zero, headers, naming) | Next |

## 5. Needs the owner

| Item | Why |
|---|---|
| Razorpay account, KYC, live keys, webhook URL | Live payments (PG-13) |
| Email provider and WhatsApp Business account, DLT / template approval | Chasers can only be stored in the outbox until then |
| Hosting decision; OTP / MFA provider | Going live |
| Registers Part 2 pack; Maharashtra PT due date; three leave / pay bindings; Central Code date; D-017 | Content decisions |
| Demo wages vs owner minimum-wage tables (76 findings; demo score 0) | Raise demo wages unless told otherwise |
| Holds: evidence always, or only for "exempt"? | Currently only for "exempt" (per screen spec) |
| Delete the 12 GB TransferNow copy (contains client data) | Not deleted without your word |
| Legal review of outputs and penalty references | Nothing is legally certified |

## Estimate

Sections 1 and 2 are being built in parallel now; the release run follows. Session usage limits pause all
workstreams for a few hours when hit, which is the main source of delay. Expected order: section 1 follow-ups,
then section 2, then the release run, then phase 3.

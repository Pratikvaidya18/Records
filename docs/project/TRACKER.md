# Delivery tracker

Single source of truth for what is done, in progress and left. Updated at every pushed snapshot.
Last full update: 19 October 2026, 19:50 UTC. Section 0 was added on 14 December 2026. Branch `records/baseline-and-pilot` (`main` is brought level at each release).

Legend: **Done** = built, own tests pass, screens on GitHub. **In progress** = a workstream is on it now.
**Next** = queued. **Owner** = needs a decision or action from Pratik / Karma.

## 0. Status as of 14 December 2026

Sections 1 to 5 below are the tracker as of 19 October 2026 and have not been updated since. This section is
current. `main` is at `2bcae11`: object storage (`faf1ac7`) and the document split (`a0eef81`, `2bcae11`) were merged on
14 December 2026. The deploy of `2bcae11` to staging is waiting for the owner's approval. Staging still runs `9435345`,
which it has run since 10:34 IST on 14 December 2026.

| Item | Status | Commits and evidence |
|---|---|---|
| Layer 2 modular monolith, Phase 1 (split large files, extract `internal/identity` and `internal/dpdp`) | Done, on `main` | `14d2c6b`, merged through `faee0f0`, `f0cb905`, `e2be3a0`, `48bcf7a`. [layer2-modular-plan.md](../architecture/layer2-modular-plan.md) |
| Staging findings P-01, E-01, H-01 | Done, on `main`, retested on staging | `f0cb905` |
| Tamil Nadu Form II, XVIII-E, XVIII-F as fixed-row hand-entry copies (25, 13, 13) | Done, on `main`, retested on staging | `48bcf7a`, `4559c14` |
| Help sign-in error for signed-out visitors | Done, on `main`, retested on staging | `48bcf7a` |
| Phase 2 step 1: shared limiter store, durable last-seen, six indexes | Done, on `main` | `08fc48c`, `594e94f`, `3396521` |
| Sign-in speed (staging median 8.92 s to 2.41 s) | Done, on `main`, deployed 14 Dec 10:34 IST, retest passed | `1b422b3`, `9435345`. Evidence: `verify-9435345` (see [VALIDATION_AND_ACCEPTANCE.md](../handover/VALIDATION_AND_ACCEPTANCE.md#staging-verification-record-14-december-2026)) |
| Phase 2 step 2 (d): object storage for generated files | Merged to `main` on 14 Dec (`faf1ac7`, after 3 clean rounds); deploy to staging waiting for the owner's approval | `6c86c8c`, `d38b2e2`, `faf1ac7`. Off unless configured. A populated `notices.json` is imported once into `records.notice_state`; see the runbook |
| Phase 2 step 2 (e): split the platform document | Merged to `main` on 14 Dec (`a0eef81`, `2bcae11`); deploy to staging waiting for the owner's approval | Sessions, users, feedback, weekly-off policy, access grants, admin audit and alerts move to tables. Datasets, bundles and returns, governance, review, scope and MySpace stay in the document. Stop-then-start deploys; rollback signs everyone out and needs `docsplit_rollback_users.sql` |
| Documentation pass for the items above | This branch (`docs-dec14-20261214`), rebased onto `2bcae11` | Lands after the document split |

**Still open after Phase 2 step 2.** Move datasets, bundles and returns, and the remaining sections out of the
document; shared job claiming for the in-memory bundle and notice-pack queues; streaming downloads and presigned
reads after the approval gate; any extraction of a heavy service such as a PDF render worker. The plan is in
[phase2-next.md](../architecture/phase2-next.md).

**Needs the owner.** Approval of the deploy of `2bcae11` to staging, and approval of each later staging deploy.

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
| R | Format coverage for every state and UT (north-east, J&K, Ladakh, all UTs): coverage report, Central-form fallbacks with legal basis, missing state forms added from public sources; full returns universe (~300) encoded and driving the calendar | In progress |
| F | Minimum wages for New Delhi and Andaman & Nicobar were not matched (spelling) | Done (fix pushed) |
| P | Applicability by layer: company defaults (establishment types, industry incl. central-sphere industries, appropriate government, headcount) with location overrides; appropriate government decided per Act; company-level common registers + state-wise location registers + per-contractor; central-sphere companies get Central rules for sphere Acts and state S&E / PT / LWF / Factories | In progress |
| F | Wage validation coverage table (MW, OT, deduction limits, payment dates, equal pay, bonus, PF / ESI base, PT / LWF); Code on Wages 50% finding → "Restructure on wages.complymgmt.ai in 3 steps" (download anonymised workbook, restructure there, upload result back and re-validate) | In progress |
| X | BRD / PRD traceability: every R01–R18 clause, the 7 journeys and acceptance criteria checked against code and tests, with status and owner | In progress |
| V | Legal data freshness: every rate, slab, ceiling, due date and Labour Code notification checked for newer notifications (owner's 2026 notifications and gazettes plus public sources); "as of / last verified" shown; stale warnings | In progress |
| L | Live-data regression on the transferred client files (approved, D-019): intake, mapping hit rate, conversion, validation by tier, bundles, returns; anonymised results only; copies deleted after | In progress |
| Q | Quick bundles (one-click presets), saved presets, monthly schedule, inline output viewer, faster generation, PT / LWF presets (PG-18) | In progress |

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

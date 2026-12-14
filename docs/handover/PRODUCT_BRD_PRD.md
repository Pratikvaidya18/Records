# Records SaaS Product BRD and PRD Baseline

Version 1.0 | Prepared 18 October 2026 | Model neutral implementation handover

## Purpose and evidence boundary

This document defines the consolidated business and product requirements for the Records SaaS takeover. It is suitable for either implementation assistant and should be read with `VALIDATION_AND_ACCEPTANCE.md` and the bundle's source inventory and current-state assessment. The immediate objective is to establish a complete, testable product baseline before claiming that an existing screen, service, sample register or development milestone satisfies the product.

This baseline consolidates the scope supplied for this handover. It does not assert that every original BRD, historical conversation, repository file, database, legal source or running application has been inspected. Requirements below describe intended behavior, not completed functionality. Any difference between this baseline and a historical source must be recorded with its source, date, impact and decision owner. No legal rate, threshold, deadline, applicability conclusion or current-law claim is established by this document.

## Business outcome and product principles

Records must help companies, consultants, contractors and managed-service teams convert heterogeneous workforce and establishment data into reviewable, appropriately scoped registers and returns. The experience must run from discovery and pricing through onboarding, collection, mapping, canonical facts, applicability, computation, validation, client approval, exact-format generation, delivery and long-term retrieval.

The product must be commercially configurable without making legal truth configurable by an unreviewed commercial edit. Basic data integrity, statutory computation correctness, required disclosures, privacy, security and access isolation are mandatory product responsibilities. Optional paid compliance advisory may provide deeper analysis, interpretation, remediation recommendations or expert assistance; it must not be the only way to discover a missing mandatory field or a broken calculation.

A realistic draft with unsupported facts is not an acceptable final statutory deliverable. Unknown, unsupported, stale and untested are explicit states. Every final output must have an explainable path from approved facts and effective rules to its rendered cells. AI may assist extraction, mapping, anomaly detection and explanation, but cannot silently create facts, approve legal applicability or publish rule changes.

## Scope and boundaries

### R01 Commercial scope and legal coverage

Maintain separate commercial entitlements and legal-coverage records. A subscription may enable product capabilities and selected country packs; it cannot imply that every law, establishment category, jurisdiction, document or historical period in a country is supported.

The India inventory must account for Central requirements, all 28 states and 8 Union Territories as required by the product brief. Inventory inclusion is distinct from verified legal implementation. Each covered item must identify jurisdiction, appropriate government where relevant, legal instrument, establishment/activity scope, document type, required language, effective interval, authoritative evidence, interpretation notes, reviewer and implementation/test status. Track listed, researching, verified, implemented, tested, published, superseded, withdrawn and blocked states separately.

Global expansion uses country packs with verified and disclosed scope. Unsupported combinations must fail clearly or remain marked exploratory drafts. Never silently substitute a neighboring state, a central format, a familiar client format or a translated generic register. Publish a coverage matrix that customers can inspect before purchase and during onboarding.

### R02 Landing pages and pricing

Provide working landing pages, feature explanations, supported-scope statements, pricing, contact/help paths and plan selection. Every visible action must navigate to a working destination or explicitly disclose its unavailability. Demo data must be visibly distinguished from customer data.

Pricing must support plans, configurable entitlements, companies, locations, consultant clients, users, usage limits, managed-service offerings and optional advisory. Define the billable unit and treatment of previews, corrected outputs, failed jobs, repeated downloads and regenerations. Explain taxes, billing period, trial conditions, overages, upgrade/downgrade effects, cancellation and data-access consequences. Currency, discounts and refund rules require explicit business configuration; this document supplies no prices or refund promises.

Checkout and billing need verified success/failure states, duplicate-payment prevention, invoices, payment reconciliation and clear entitlement transitions. A failed renewal must not silently destroy retained documents. Payment-provider and legal terms remain separately controlled.

### R03 Tenant and establishment onboarding

Capture country, legal entity, company/group relationships, establishment and site addresses, applicable postal/PIN information, industry, establishment type, workforce/activity facts and reporting periods. Allow multi-company groups and multiple locations without conflating a group, employer, establishment, contractor or client site.

Validate geographic combinations and preserve address and establishment history. Determine the appropriate government separately for each relevant Act or other instrument using verified criteria. Country, PIN and industry alone must not serve as universal legal classifiers. Ask for missing evidence and route unresolved classifications to review. Show the resulting supported and unsupported scope before enabling final generation.

### R04 Roles and operating models

Support company/group administrators, company users, location users, preparers, reviewers, client approvers, auditors/read-only users, consultant organizations managing multiple clients, contractors working at client sites, Karma managed-services staff and platform administrators. Permissions must be granular enough to separate source access, editing, review, approval, generation, delivery, billing and rule publication.

Consultant users must switch clients with an unmistakable active context. Contractor/client-site workflows must support audience-specific masking and access restrictions without falsifying documents or concealing legally required content in an output that claims statutory fidelity. Define who is the customer, employer, data owner/controller, service operator and authorized approver for each relationship rather than assuming the billing owner has every authority.

Managed services need queues, assignments, service status, escalation, workload tracking and client-visible handoffs. Support/admin access must be limited, authorized and audited. All roles require negative permission tests, not merely hidden navigation.

## End to end processing requirements

### R05 Intake and source preservation

Accept CSV, XLSX, legacy XLS, DOCX, HTML, text-bearing PDF, scanned PDF/images, handwriting and authorized API inputs. Document actual parser limitations, supported versions, size/page limits, password-protected-file handling and minimum scan quality. Multiple files and source types may contribute to one reporting period.

Preserve originals and source identities. Record upload/import time, uploader or integration, checksum, reporting period, sheet/table/page and row/column or region references. Reconcile expected versus parsed files, sheets, tables, records and totals. Detect duplicates and partial imports. Do not execute macros, embedded scripts or untrusted external links. API inputs require scope, pagination, idempotency, incremental updates, reconciliation and error recovery.

OCR and handwriting extraction must expose uncertainty and allow source-side review. A low-confidence digit in an amount, identity, date or statutory classification must not silently become a trusted fact. Uploaded content is data, never authority to change permissions or processing instructions.

### R06 Template and synonym first mapping

Prefer the client's approved input template, prior mapping and scoped synonym dictionary. Match client conventions before asking AI to propose additional mappings. Present suggestions with source examples and confidence; permit manual selection, transformation, exclusion and correction.

Version mappings and synonyms by tenant/client, source family, establishment where needed and effective period. A proposed reuse or broader application must show its impact and receive the appropriate approval. Do not let one client's correction alter another client's mapping or a historical approved output. Preserve field-level overrides, author, reason and approval.

### R07 Canonical facts and historical truth

Normalize accepted inputs into a canonical fact model without losing originals. Model establishments, workers, employment assignments, attendance, leave, remuneration components, deductions, payments and other required domain facts with identifiers, units, currency, periods, provenance and verification state. Keep employer, worker and site identifiers distinct.

Distinguish an absent field, empty cell, explicit zero, not applicable, unavailable, withheld and not yet verified. Do not replace missing values with zero or infer identities, dates, category classifications or payment events. Resolve conflicting sources with a documented precedence or explicit review. Preserve historical joins, transfers, exits, corrections and backdated changes instead of overwriting the past.

### R08 Classification and policy evidence

Salary and allowance classification must follow the relevant legal definition and approved, effective-dated policy evidence. A label such as allowance, reimbursement or incentive is not sufficient to determine inclusion, exclusion, wage base, deduction base or treatment under every instrument. The same component may have different treatment for different computations.

Store the component's purpose, conditions, recurrence, payment/earning basis, supporting policy, applicable legal rule, period, reviewer and rationale. If required evidence is missing or contradictory, record unknown and ask for clarification. Do not invent classification defaults simply to make arithmetic complete. Company policy cannot override a mandatory legal rule; conflicts must be visible.

### R09 Applicability and computation

Use effective-dated rules for the correct country, state/territory, government, establishment, activity, worker category and reporting period. Store both legal effective time and publication/review history so retrospective amendments and late knowledge can be explained.

Resolve applicability before selecting mandatory fields, calculations, formats and deadlines. Results must distinguish applicable, not applicable with evidence, insufficient evidence and unsupported. Evaluate exemptions, thresholds, periods and transitions only from reviewed sources and verified facts.

Calculations must be deterministic and auditable. Record operands, units, formula, component classifications, rate/rule identifiers, precision and rounding stage. Handle applicable attendance/leave calendars, arrears, adjustments, prorations, deductions, negative corrections and period boundaries through explicit rules. Do not infer that payment occurred because a wage amount was computed.

### R10 Mandatory validation and optional advisory

Run statutory, technical, logical, arithmetic, data-quality, privacy/security and SaaS/workflow validation at their relevant stages. The companion acceptance document defines the taxonomy and required evidence. Mandatory checks must be available within the core workflow and cannot disappear when the advisory add-on is unpurchased.

Optional advisory may explain risks more deeply, assess evidence with an expert, propose remediation or review broader compliance practices. Its conclusions remain sourced and scoped. It must not turn an unverified rule into a passed check or sell a guarantee of compliance. Resolve mandatory blockers through corrected evidence or an approved rule/interpretation change, not a commercial override.

### R11 Anomalies and missing-data collection

Produce an anomaly report with actionable findings, severity, affected records and outputs, precise source location, expected versus actual values, calculation evidence, rule/policy versions and owner. Support filters and summaries without concealing row-level details. Distinguish extraction errors, mapping errors, missing evidence, legal uncertainty and calculation defects.

Convert missing information into specific requests identifying the field/document, entity/site, employee or population, period, reason, recipient and due date. Use secure collection with appropriate access, reminders and progress tracking. Requests move through prepared, authorized/sent, answered, validated and resolved states. Avoid duplicate requests and unnecessary disclosure. Sending requests or reminders requires the appropriate user/workspace authorization.

### R12 Review and client approval

Support preparer review, independent checking where required and authorized client approval of a specific immutable snapshot. Show source completeness, anomalies, unresolved warnings, applicability decisions and the intended output set. Approval records need actor, authority, time, scope, version and comments.

Material changes to facts, mappings, classifications, rules, templates, language or output scope require revalidation and invalidate or explicitly supersede relevant approvals. Silence is not approval. Client approval does not prove legal sufficiency, constitute statutory certification or authorize external filing. Define permitted warning acknowledgements; non-waivable correctness/privacy blockers remain blockers.

### R13 Register and return rendering

Generate exact statutory formats, client formats and explicitly labeled hybrid formats. Statutory fidelity includes field order, legal headings, required language, table structure, page dimensions, continuation rules, totals, signatures/attestations and relevant instructions. Client-requested modifications must not silently alter an approved statutory template.

Support English and verified regional-language/bilingual templates, with tested fonts, Unicode handling, translations and text search. Required language and whether a bilingual or separate-language output is permitted must come from the relevant verified scope. A translated label is not by itself a legally verified translation.

The renderer/register builder must support versioned layout definitions, fields, computed values, optional sections, pagination and approved formatting. It must prevent unpublished or untested templates from masquerading as statutory-ready. No claim of electronic filing, digital signature validity, physical-register acceptance or regulator acceptance follows merely from successful PDF generation.

### R14 Preview and delivery

Provide a final preview that matches the generated PDF. Offer Excel where suitable and requested, with clearly defined editable versus protected content and no claim that the spreadsheet replaces a required official format. ZIP exports need a document manifest, human-readable filenames, scope and version references.

Use secure, recipient-verified mail or access links under approved sharing permissions. Apply expiry, revocation, download authorization, access audit and redaction where appropriate. Delivery failure must be visible and recoverable without duplicate billing or unauthorized broadening of recipients. Never mark a return filed because a PDF was downloaded or emailed.

### R15 Repository and ongoing use

Retain source snapshots, canonical-fact versions, approvals, generated documents, superseded versions and delivery evidence under configurable retention and legal-hold rules. Provide search by authorized company, client, establishment/site, document, period and status.

Inspection packs must disclose their scope, included versions, missing documents and unresolved exceptions. Define MySpace ownership, personal versus shared visibility, saved views and sharing explicitly. Reminders require verified obligations/deadlines, time zones, completion evidence and amendment handling. Repository access and retention after subscription changes must be stated in commercial terms and enforced consistently.

## Administration and governance

### R16 Configuration and publishing

Supported screen, field, layout and conditional-visibility schemas must be configurable and versioned, with safe bindings to approved APIs, role-scoped actions, preview, independent review and rollback. Server-side validation and authorization remain mandatory regardless of which controls are shown. Unsupported new execution capabilities require reviewed engineering rather than unrestricted scripts.


Authorized users must configure CMS pages, product labels, pricing, entitlements, workflows, client templates, register/layout builders and rules through appropriate interfaces. Labels can vary for customer comprehension without changing canonical field identity or legal meaning. CMS or pricing editors must not gain legal-rule publication powers by implication.

Rules and statutory templates follow draft, sandbox, tests, maker-checker review, scheduled publication and supersession/withdrawal. Require different authorized actors for creation and checking where maker-checker is enforced. Capture source evidence, change reason, effective interval, affected scope and regression results. Provide safe rollback, impact analysis and notifications without deleting publication history or mutating historical approved outputs.

### R17 Privacy and platform security

Assess applicable DPDP, GDPR and other relevant obligations against the actual operating model, jurisdictions, customers and data flows. This requirement does not certify present compliance or assume every regime applies universally. Define lawful processing basis, notices, minimization, retention/deletion, rights handling, processor contracts and cross-border safeguards where applicable.

Require MFA appropriate to roles, secure sessions, encrypted transport/storage, scoped credentials, secrets protection, tenant isolation, audited privileges, secure uploads, vulnerability management and tested incident handling. Document AI-provider data use and retention; customer data must not be reused for training or cross-client learning without proper authorization and controls. Restore tests must prove data and tenant boundaries remain intact.

### R18 Capacity and operations

Support the target progression from 30,000 to 200,000 registers per month with evidence-based capacity planning. A register count alone is insufficient: record pages, workers, input size, OCR share, languages, templates, complexity and peak periods. Establish latency, queue age, throughput, error rate, availability, recovery-point and recovery-time objectives before acceptance testing; do not invent benchmark achievements.

Provide durable queues, bounded retries, cancellation, resumability, idempotency, duplicate prevention and tenant fairness. Observe extraction, computation, rendering, delivery, storage and billing separately. Logs and telemetry must avoid unnecessary payroll or identity data. Monitoring and support must expose actionable failures rather than successful shell screens around failed processing.

## Journeys that must work

1. A single-location company purchases an appropriate plan, completes scope onboarding, uploads a familiar workbook, reviews reused mappings, supplies missing information, approves and retrieves an exact PDF.
2. A group administrator manages multiple legal entities and locations with different applicability, language and approval requirements without mixing facts or entitlements.
3. A consultant prepares multiple clients' periods, delegates review, requests evidence and delivers outputs while client boundaries remain intact.
4. A contractor produces client-site outputs and audience-specific masked views with correct employer/site relationships and required disclosures.
5. Karma staff operate a managed-service case, escalate unknown classifications, obtain client approval and retain a complete evidence trail.
6. A rule/template administrator researches a change, tests it in a sandbox, obtains independent approval, publishes at an effective date and assesses historical impact.
7. An auditor retrieves a period-specific inspection pack with exact versions and visible gaps; a privacy administrator applies authorized retention or rights workflows without destroying required held records.

## Delivery stages and unresolved decisions

First reconcile the supplied source inventory and current implementation against R01–R18. Mark each requirement not inspected, absent, partial, implemented unverified, tested or accepted, with evidence. Prioritize a bounded vertical slice that completes the entire journey for disclosed legal scopes, then expand jurisdiction, format and operating-model coverage independently.

Business decisions still needing explicit ownership include launch coverage, plan prices and billable-unit rules, advisory service scope, client approval authority, supported input limits, retention periods, post-cancellation access, export permissions, service objectives and the legal/reviewer publication process. These are required decisions, not permission to choose arbitrary defaults or silently reduce the agreed product scope.

Release acceptance is defined in `VALIDATION_AND_ACCEPTANCE.md`. Completion requires evidence across the complete workflow, not a count of implemented screens or a successful sample render.


## Features added after the baseline (November 2026)

### Advisory report

The advisory report is labelled "Advisory, not legal advice". Each theme carries the act and section from its rule. The report also carries a severity-weighted score: critical weighs 4, error 2, warning 1. The score is the weighted share of rows with no finding, floored at 0. The note says it is a reading of the findings, not a compliance percentage.

### Change password

A signed-in user can change their password at POST /api/v2/auth/change-password. The route checks the current password, stores the new one, and ends older sessions. No mail is needed.

### Location merge and weekly offs

Locations can be merged for a set of employees. Weekly offs can be company-wide, location-wise, or department-wise. The onboarding asks which, and the location template carries the extra fields when needed.

### Citations

Every validation rule carries a legal reference. 291 rules across free, basic, premium and platinum. The advisory report prints the act and section next to each theme.

### Registers

1,411 registers print across the pre-code and labour-code catalogues. Draft layouts with no data column were bound to an employee column. The Maharashtra working-days form now has columns.


### Abstracts

Thirty notices and abstracts to be displayed at the workplace are in backend/abstracts/catalogue.v1.json. *(December 2026: see "Notices and abstracts" and "Abstracts catalogue" in the As-Built Application Status section below.)* Central: Code on Wages, Factories, CLRA, Payment of Wages, Minimum Wages, Maternity Benefit, Gratuity, Bonus, Equal Remuneration, OSH Code. State: Shops and Establishments abstracts for Karnataka, Maharashtra, Tamil Nadu, Delhi, Gujarat, Haryana, Uttar Pradesh, West Bengal, Telangana, Andhra Pradesh, Kerala, Punjab and Rajasthan. Not a filing. Confirm the current form with the state before display.

## As-Built Application Status — December 2026 (v1.0 Handover)

This section records what the application does at the v1.0 handover. The October baseline and the
November additions above are kept unchanged as the requirements record. Where a figure above has
been superseded, a cross-reference below points to the current figure. Counts below are taken from
the catalogues and tests in this repository. Outputs remain prepared drafts: they are not legally
certified, and Records does not file returns.

Status of 14 December 2026: the section "Changes since the v1.0 snapshot (13–14 December 2026)" below lists what
changed on `main` after the v1.0 handover figures in this section were taken.

### Registers, returns, notices and abstracts

| Area | As built |
|---|---|
| Format library | 713 formats: 432 catalogue formats (`backend/library/catalogue.v2.json`) and 281 Karma pack formats (`backend/library/catalogue.karma.v1.json`). The November note above gives "1,411 registers"; the current format library holds the 713 formats stated here. |
| Pan-India coverage | `TestPanIndiaLabourCodeCoverage` (`backend/compliance/state_drafts_panindia_test.go`) checks that a shop and a factory in each of the 36 states and union territories get Code on Wages, Code on Social Security and OSH Code registers for December 2026: the state final sheet where in force, otherwise the Central Code format. |
| Maharashtra, Karnataka, Tamil Nadu state sheets | 18 Karma pack state sheets (Maharashtra 10, Karnataka 4, Tamil Nadu 4) rebuilt from the Gazette text. `TestStateKarmaSheetsRenderFilled` checks that each renders with the establishment details, no placeholder headings and the employees' names and codes where the form records employees. State draft sheets print only when `include_state_drafts` is chosen and are watermarked as draft reference copies. Three Tamil Nadu forms print as fixed-row hand-entry copies (Form II 25 rows, XVIII-E 13, XVIII-F 13); see the December 2026 changes below. |
| Regimes | Old-law formats apply up to 20 November 2025. Labour Code formats apply once a state's rules are in force, with the Central format otherwise. Shops & Establishments, Professional Tax and Labour Welfare Fund formats continue. |
| Returns | Returns calendar with due-date rules, and prepared upload files for EPF (ECR), ESIC, Professional Tax and Labour Welfare Fund (`backend/returnsout`, `backend/compliance/returns_due_rules*.go`). Filing is recorded by the user. |
| Notices and abstracts | The notices pack holds 39 notices and abstracts in 89 language versions (`backend/notices/notices_test.go`), including Kannada (Karnataka Form P), Gujarati (Gujarat Form K) and Telugu (Telangana Form XXIV) weekly-holiday notices. Output is DOCX, with PDF through LibreOffice, using bundled Noto Indic fonts. The holiday table uses the organisation's holiday calendar, which can be entered by hand or imported from Excel or .ics. |
| Abstracts catalogue | `backend/abstracts/catalogue.v1.json` still holds the 30 abstracts listed in the November note above. The wider set of notices and abstracts, including regional-language versions, is in the notices pack described in the row above. |

### Data intake, mapping and validation

- **Intake and mapping.** The Records workbook or a client's own spreadsheet is uploaded. Column
  synonyms and the company's saved template match columns first, the user confirms the rest, and the
  confirmed map is saved as that company's template. A leave register can be turned into a muster.
- **Daily wages.** A client setting converts a daily rate, or amounts paid each day, into the monthly
  figure without replacing a month already supplied.
- **Validation packs.** Checks run in starter, basic, premium and platinum packs. The rules catalogue
  holds 291 rules (`backend/compliance/rules/catalogue.v1.json`), and each rule carries a legal
  reference.
- **Blocking errors and advisories.** Identity and formatting problems are advisories and do not stop a
  register. A statutory failure stops that register unless the preparer chooses to print anyway, and
  that choice is recorded.
- **Advisory report.** Labelled "Advisory, not legal advice". It prints the act and section for each
  theme and a severity-weighted score (critical 4, error 2, warning 1), described as a reading of the
  findings, not a compliance percentage.
- **Missing information.** Missing-information requests are raised, answered and tracked
  (`backend/platform/info_requests.go`).
- **Blank values.** A blank value stays blank and is never printed as zero.

### Review, approval and delivery

- Approvals follow maker–checker: a person cannot approve their own request or an output they
  prepared.
- **Download approval gate.** On by default. A register pack, return file or notices pack is released
  only after a different person approves that exact version; until then the download is refused as
  awaiting approval (`backend/platform/approvals.go`). A regenerated output is a new version and needs
  its own approval. An organisation can switch the gate off.
- Spreadsheet requests need approval by a different person.
- Delivery uses the download centre, ZIP bundles by location, zone, Act, inspection type or period,
  and secure delivery links with receipts. The evidence repository keeps sources, outputs and
  approval records for later inspection.

### Advanced Register Editor

- One editor (`/records/workspace/builder`, `frontend/src/v2/pages/gov/GovBuilder.vue`,
  `backend/editor`) replaces the retired layout builder and register layouts pages.
- **Start.** From a library format, a blank layout, pasted headings or an HTML table, or an imported
  owner file. Import reads column headings from `.xlsx`, `.docx`, `.pdf`, `.html` and `.htm` files;
  old `.doc` files must be saved as `.docx` first. Suggested field bindings must be confirmed.
- **Visual canvas.** `frontend/src/v2/components/gov/GovCanvasEditor.vue` provides a free-form canvas:
  blocks are dragged to move them and resized from their edges or corners, positions are kept in
  millimetres, and an optional snap places blocks on a millimetre grid (5 mm by default). Blocks can
  be moved with the arrow keys and resized with Shift + arrow keys.
- **Configuration.** Columns, field bindings, calculations from approved operations, scope (one client
  or every organisation), print language and regional-language headings.
- **Versions and preview.** Draft history compares a revision with the draft or the published version
  and can restore a revision as a new one. The live preview renders PNG pages and the full PDF with
  the statutory renderer from synthetic data.
- **Publishing.** A different checker approves and a different publisher publishes; a published
  format can be rolled back. A copy of a statutory format keeps its prescribed headings, and a change
  to one is flagged as a statutory modification.

### Roles and operating model

Roles and capabilities are enforced on the server. The role groups documented for users are:

| Role group | Roles |
|---|---|
| System administrator | `platform_admin` |
| Karma vertical head | `karma_vertical_head` |
| Karma service | `karma_manager`, `karma_operator` |
| Consultant | `consultant_admin`, `consultant_preparer` |
| Company (client HR) | `company_admin`, `group_admin`, `company_user`, `preparer` |
| Location user | `location_user` |
| Reviewer / client approver | `reviewer`, `client_approver` |
| Contractor | `contractor_admin`, `contractor_preparer` |
| Auditor | `auditor` |

Compliance authors, checkers and release publishers (`compliance_author`, `compliance_checker`,
`release_publisher`) maintain rules and formats. Consultants and Karma staff work in one client at a
time with the active client shown. Location users see only their assigned sites. Karma service staff
see a client's workspace only while the client has granted time-bound support access. Role journeys
and the permissions matrix are in [docs/USER_JOURNEYS.md](../USER_JOURNEYS.md).

### Platform capabilities

- **Multi-tenancy.** Each organisation is a tenant. PostgreSQL is the production store; a local
  developer run without a database URL uses a file store.
- **Billing and entitlements.** Plans (Starter, which is free, Basic, Premium and Platinum), plan quotes,
  credits, usage, invoices and GST details (`backend/platform/plans.go`, `admin_pricing.go`,
  `admin_plan_quote.go`, `admin_credits.go`, `admin_invoices.go`). Online payment is available only
  when a payment gateway is connected.
- **DPDP privacy controls.** Retention settings, data export and deletion, session controls and the
  audit log (`backend/privacy`, `backend/platform/admin_privacy.go`).
- **MySpace and SMERA.** MySpace is the chat-first workspace. SMERA, the compliance assistant, is
  rule-based by default; hybrid mode tries the rules first and calls an OpenAI-compatible language
  model only when one is configured (`RECORDS_LLM_API_URL`).
- **Help Centre.** The in-app Help Centre holds the end-user workflows, role manuals, SMERA guidance
  and DPDP guidance (`frontend/src/v2/help/library.js`, `frontend/src/v2/help/menus.js`).

### Changes since the v1.0 snapshot (13–14 December 2026)

Status date: 14 December 2026. Object storage (`faf1ac7`, which includes `d38b2e2`) and the document split (`a0eef81`, `2bcae11`) were merged on 14 December 2026. `2bcae11` was deployed to staging at 13:47:15 IST on 14 December 2026, by stop-then-start, and the deploy passed its checks.
`main` is now `2bef9f2`, which adds only documentation. It is not deployed to staging, and it changes nothing the program runs except the Help text, so deploying it is optional. The rows below describe what is on `main`.

| Area | As built | Commits |
|---|---|---|
| Code structure | The API is a modular monolith. `backend/platform` stays the HTTP and composition layer. Two pure domain packages were extracted, `backend/internal/identity` (sign-in rate window, device and IP helpers, HSTS value) and `backend/internal/dpdp` (retention policy, subject references, pseudonyms, erasure). Four large files in `backend/platform`, one in `backend/compliance` and one in `backend/statutory` were split by responsibility with no change in behaviour. Details are in [layer2-modular-plan.md](../architecture/layer2-modular-plan.md). | `14d2c6b` (12 Dec), merged into `main` through `faee0f0`, `f0cb905`, `e2be3a0` and `48bcf7a` |
| Staging findings P-01, E-01, H-01 | P-01: Karnataka OSH&WC Form XXX-A is an establishment-level register and prints. Tamil Nadu IR Form II and OSH&WC Forms XVIII-E and XVIII-F are marked hand-entry and print as reference copies. None is refused as "no data bindings", and no heading or binding is guessed. E-01: PDF import in the Register Editor reads cells from word positions, so compact bordered tables split into their real columns. H-01: the Help Centre covers the visual canvas, PDF import and OSHWC registers, abstracts and notices. | `f0cb905` (13 Dec) |
| Tamil Nadu hand-entry copies | These three forms are fixed-row, one-page copies for entry by hand: Form II has 25 empty ruled rows (A4 portrait), Form XVIII-E 13 and Form XVIII-F 13 (A4 landscape). The count is fixed per form in `backend/statutory/hand_entry_rows.go` and does not depend on how much space is left. The hand-entry note stays below the rows. | `48bcf7a` added the rows; `4559c14` fixed the counts (14 Dec) |
| Help sign-in error | A visitor who is not signed in and opens `/records/help` is sent to the sign-in page without a failed `/api/v2/me` call. The server sends a readable cookie, `records_signed_in` (1 or 0, no secret in it), and the web app skips the probe only when it is 0. `/me` still answers 401 to API clients. | `48bcf7a` |
| Sign-in limits and indexes (Phase 2 step 1) | The sign-in rate window, the consecutive-failure lockout and the shared-link limiter keep their state in Postgres (`records.rate_limit`, an UNLOGGED table without row-level security, keys stored as SHA-256 digests) through `identity.LimiterStore`, with an in-memory fallback when there is no database. `user_session.last_seen_at` is stored, and six secondary indexes were added (`backend/storage/scale.sql`). | `08fc48c`, `594e94f`, branch tip `3396521` (14 Dec) |
| Sign-in speed | Every save re-projected every tenant into its relational rows, and a sign-in saved three times. `projection_sig.go` now fingerprints a core section and an outputs section for each tenant and skips a section that has not changed since this process's last committed save. A sign-in now rewrites one tenant's core rows and no issued outputs. Median staging sign-in went from 8.92 s (5 sign-ins on `4559c14`) to 2.41 s (12 sign-ins on `9435345`). | `1b422b3`, `9435345` (14 Dec) |

**Staging verification.** Both deployments were checked on staging by an independent retest and passed with no failures:
42 PDFs (123 pages) on `4559c14` and 68 PDFs on `9435345`, none blank, no HTTP 500, the download approval gate
working, Help signed in and signed out with no console errors, and Tamil Nadu hand-entry rows 25, 13 and 13. The
numbers and evidence locations are in
[VALIDATION_AND_ACCEPTANCE.md](VALIDATION_AND_ACCEPTANCE.md#staging-verification-record-14-december-2026).

**Merged on 14 December 2026 and deployed to staging at 13:47 IST the same day.**
- Object storage for generated files (`6c86c8c`, `d38b2e2`, notices-import fix `faf1ac7`): an S3, Cloudflare R2 or MinIO store, or a shared directory, behind the existing artefact store, with tenant-prefixed keys. It does nothing unless its environment settings are set. Notice-pack state moves to `records.notice_state` whenever Postgres is configured. A populated `notices.json` is imported once; an empty seed is replaced under a row lock; an empty state never overwrites a populated file.
- Splitting the single `platform_document` (`a0eef81`, note `2bcae11`): document writes take a row lock (`SELECT ... FOR UPDATE`). Sessions are authoritative in `records.user_session`, with a new `records.work_context` table. Users are authoritative in `records.app_user`. Feedback, weekly-off policy, access grants, custom roles and alerts per tenant are in `records.tenant_doc`, and the admin audit chain is in `records.admin_audit_event` and `records.admin_audit_head`. A sign-in no longer saves the document. Its deploys must be stop-then-start, and rolling back signs everyone out unless `backend/storage/docsplit_rollback_users.sql` is run first, with every server stopped.

Datasets, bundles and returns, governance, review, scope and MySpace stay in the document, and every write
still saves the remaining document, serialised behind the row lock.

**Process.** A change is merged to `main` only after three consecutive clean check rounds and only when the owner says
so. Merges are fast-forward only, and `main` is never force-pushed. Staging is then deployed by hand with a rollback
tag and retested as a user would use it. See [CONTRIBUTING.md](../../CONTRIBUTING.md) and the
[runbook](../project/RUNBOOK.md).

### Known limits at handover

- Some smaller states and union territories have no state-specific Shops & Establishments forms where
  no source form is available.
- Some regional abstracts are available in English only.
- Outgoing mail, a live payment gateway and payroll-product connections depend on server
  configuration.

- Staging runs `2bcae11` as a single API server. Object storage and the document split are merged on `main` and
  deployed (see "Changes since the v1.0 snapshot" above). Datasets, bundles and returns and
  some other sections are still in the platform document, so writes to them are serialised behind the row lock.
- Three Tamil Nadu forms (IR Form II and OSH&WC Forms XVIII-E and XVIII-F) print as empty hand-entry reference
  copies, because the Gazette copy gives no usable headings. Records does not fill them from data.
- On staging the synthetic client is on the free plan, so premium validation and the advisory return
  "payment required". That is the entitlement working as designed, and registers still print.

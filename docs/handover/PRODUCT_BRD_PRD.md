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

Thirty notices and abstracts to be displayed at the workplace are in backend/abstracts/catalogue.v1.json. Central: Code on Wages, Factories, CLRA, Payment of Wages, Minimum Wages, Maternity Benefit, Gratuity, Bonus, Equal Remuneration, OSH Code. State: Shops and Establishments abstracts for Karnataka, Maharashtra, Tamil Nadu, Delhi, Gujarat, Haryana, Uttar Pradesh, West Bengal, Telangana, Andhra Pradesh, Kerala, Punjab and Rajasthan. Not a filing. Confirm the current form with the state before display.

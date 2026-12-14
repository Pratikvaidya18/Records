# Records SaaS Validation and Acceptance Requirements

Version 1.0 | Prepared 18 October 2026 | Companion to `PRODUCT_BRD_PRD.md`

## Objective and test discipline

This document defines the required validation system and release evidence for Records. It is an implementation and QA specification, not an audit result, legal opinion, current-law database or certification. No application feature or legal rule is deemed implemented or correct by appearing here. The implementation team must map these checks to the actual source inventory, rule catalogue, APIs, user interfaces, jobs and output templates.

All validation families below are mandatory where relevant. Optional paid advisory may add expert interpretation, broader assessment or remediation support, but correctness, required-data completeness, security, privacy and honest status reporting cannot be premium-only safeguards. A report must show which checks ran, which could not run, why, and which outputs they affect.

## Result states and release blocking

Use separate dimensions for execution state, finding severity and business outcome.

- Execution state: not run, running, completed, failed to execute or obsolete after a change.
- Result: pass with evidence, fail, unknown/insufficient evidence, unsupported, or not applicable with a reviewed reason.
- Severity: critical, blocking error, warning or informational; record the rationale and consequence rather than assigning severity solely by category.
- Resolution: open, awaiting evidence, corrected pending rerun, reviewed/accepted where permissible, resolved, or superseded with a linked replacement.

Unknown, not run, execution error and unsupported must never collapse into pass or not applicable. A missing rule is not proof that no obligation exists. An empty array of findings is not a passing validation result when the checks failed or did not execute.

Critical security/privacy failures, unsupported legal scope, missing mandatory facts, unverified consequential classifications and incorrect statutory computations must block final statutory-ready release for affected outputs. Exploratory previews may exist with prominent draft/blocked status and controlled access. Permitted warning acknowledgements need authority and reasons; they must not erase evidence or waive mandatory requirements. Any material input or version change invalidates affected validation results.

## V01 Statutory and jurisdiction validation

Verify the correct country, state/territory, local scope where relevant, establishment type, activity, worker population, legal instrument and appropriate government. The test suite must prove that location/PIN alone does not universally determine government or legal applicability. Confirm that company groups, employers, establishments and client sites are not interchangeable.

For each applicability decision, retain authoritative source identity and reference, effective interval, amendment/supersession history, interpreted conditions, input facts, reviewer and rule version. Test both sides and exact boundaries of every implemented threshold; exemptions need positive evidence rather than a default. Include scope changes mid-period, establishment transfers, conflicting source evidence and backdated rule publication.

Required checks cover applicable registers/returns, mandatory fields, definitions, calculation bases, approved formats, language, period, due-date rules and record-retention or signature requirements where within the verified pack. Prove that an unsupported state or historical period does not fall back silently to a familiar format. The India catalogue must account for the requested Central plus 28-state/8-UT inventory, while showing verified implementation separately. Global packs require equivalent scoped evidence; the presence of a country selector is not acceptance.

No rates, thresholds or deadlines are prescribed here. The production catalogue must supply reviewed and current-for-the-relevant-period evidence before related tests can pass.

## V02 Company policy and remuneration classification

Validate the applicable policy document, version, approval, employee/establishment scope and effective period. Check whether the policy conflicts with a mandatory legal requirement or another approved policy. A client sign-off cannot by itself resolve such a conflict.

Classify allowances and other remuneration from the relevant legal definition and factual/policy evidence, not labels. Record purpose, conditions, recurrence, earning/payment basis and evidence needed for each computation. Test identical labels with different documented treatment, different labels with equivalent treatment and a component whose classification differs between legal instruments.

Missing policy evidence must yield unknown when it is needed for a consequential decision. Never assume that an allowance is excluded, that a reimbursement is genuine, or that a familiar payroll component belongs in every statutory base. Test changes within a reporting period and document the approved treatment for split periods. Source-to-classification-to-formula lineage must be inspectable.

## V03 Source ingestion and technical validation

Test CSV, XLSX, XLS, DOCX, HTML, PDF, scans, handwriting and APIs independently; successful Excel ingestion does not prove scanned-input support. Validate real file type against extension, supported parser versions, corruption, file size, page count, compressed archive limits, password protection, character encoding and locale.

Reconcile input objects and extracted objects: files, sheets, hidden/visible relevant content, tables, records, totals and rejected rows. Explain exclusions. Distinguish formulas, cached results and user-entered values; reject unresolved formula errors or stale results where they affect correctness. Do not execute uploaded macros or external references. Test hostile embedded HTML/scripts, spreadsheet formula injection on export, path traversal, unsafe filenames, oversized inputs and untrusted content attempting to alter application behavior.

API tests cover authentication scope, pagination, partial responses, rate limits, retry safety, cursors, ordering, duplicate delivery and schema changes. Interrupted imports must expose partial state and must not quietly publish partial datasets as complete.

## V04 Extraction and evidence validation

Validate text extraction and OCR against annotated fixtures, including rotated pages, low contrast, merged cells, multi-page tables, repeated headers, Indian/regional scripts and handwritten digits. Check employee identifiers, names, dates, decimals, negative signs and amounts separately because average document accuracy can hide serious field errors.

Every extracted value must link to a sheet/row/column, document table/paragraph, page/region or API record/field as applicable. Store confidence and verification state separately from the value. Low-confidence consequential values require review or corroborating evidence. Human corrections retain the extracted original, corrected value, reviewer and reason. Confidence scores must never be presented as proof that a fact is legally correct.

## V05 Schema and data quality validation

Validate required versus optional fields, types, lengths, allowed values, formats, precision, units, currency, date parsing and character handling. Preserve identifiers with leading zeroes. Flag locale ambiguity rather than guessing whether an ambiguous date is day-first or month-first.

Represent absence, blank, zero, not applicable, unknown, withheld and unverified distinctly. Test each state in ingestion, mapping, canonical storage, calculations, UI, exports and round trips. Zero may be a valid value; blank is not proof of zero. A missing date cannot become a default epoch date or the current date.

Check duplicates, uniqueness, referential integrity, unexpected columns, unmapped required facts, invalid categories, truncated records and contradictory sources. Reconcile employee/establishment counts and expected reporting populations. Detect stale data and unsupported time ranges. Do not silently discard rejected rows to make totals look valid.

## V06 Mapping and canonical model validation

Prove the required precedence: approved client templates and scoped synonyms before AI suggestions, followed by review and manual override. Test exact and ambiguous matches, one-to-many/many-to-one transformations, conflicting mappings, renamed columns, added columns and changed source layouts.

A mapping must identify its source family, target fact, transformation, scope, effective interval and version. Test that changes affect only authorized scope and that previously approved periods remain reproducible. Manual overrides require attribution and cannot bypass data-type or mandatory-rule checks.

Canonical facts must retain source lineage and distinguish legal entity, establishment, site, contractor, client and employee assignment. Validate historical employment transfers, cross-site work, duplicate external identifiers, rehire scenarios and corrections. A source conflict must remain visible until an approved precedence or review resolves it.

## V07 Logical and temporal validation

Test consistency between joining/leaving dates, attendance, work assignments, pay periods, leave, wages, deductions and payment records. Identify impossible or contradictory sequences, overlapping assignments where disallowed, out-of-period entries and dates outside the supported employment or establishment interval.

Verify period/calendar logic for variable month lengths, leap years, overnight work, local time zones, daylight-saving changes where relevant, holidays and split periods. Numerical totals alone cannot resolve a logical contradiction. A payment date or payment status must not be inferred merely because net pay has been calculated.

Detect suspicious changes against prior periods or peer groups using reviewable anomaly logic. Such detections are warnings to investigate unless a deterministic rule establishes a failure. Avoid labeling unusual but valid records noncompliant. Statistical checks must not replace mandatory deterministic checks.

## V08 Arithmetic and computational validation

Expected calculation results must come from an independent oracle, not a second call to the implementation under test. Record independently worked examples or a separately implemented reference, fixture hashes, rule/version hashes, units/rounding and reviewer provenance. Compare field-level and aggregate outputs, including boundary, negative, missing and effective-date transition cases. Where no separate reviewer exists, record self-review and leave independent acceptance pending.


Validate each formula from source operands to output. Check component inclusion/exclusion, units, currency, rate basis, period, rounding precision, rounding stage, deductions, contributions, prorations, adjustments, arrears and treatment of negative corrections under the relevant reviewed rule.

Use decimal-safe calculation appropriate to the domain. Test zero, blanks, extreme values, fractional units, divide-by-zero, negative operands, cap/threshold boundaries and cumulative-versus-per-row rounding. Validate arithmetic independently of source spreadsheet cached formulas; discrepancies require reconciliation.

Reconcile employee-level subtotals with establishment/site totals and with the displayed/exported totals. Explain legitimate differences caused by scope or rounding. Where net amounts are derived from earnings and deductions, retain the exact included components and calculation trace. Do not hard-code a single wage definition across instruments or infer a legally valid computation from totals that happen to balance.

For every consequential computed field, show source values, accepted normalized values, component treatment, formula expression, rule/policy version, intermediate results, rounding and final value. Re-running the same approved snapshot and versions must reproduce the same substantive result.

## V09 Rendering and document validation

Compare statutory output to an approved official/reference specimen with known provenance and version. Verify page size/orientation, headings, field order, widths, row numbering, repeated headers, continuation pages, instructions, totals, signatures/attestation spaces and required metadata. Inspect both structural values and rendered pages; matching extracted text is insufficient to prove format fidelity.

Test English, each supported regional language and each approved bilingual format with actual fonts, long names, large numbers, multi-page data and empty/zero states. Check glyphs, clipping, overlap, line breaks, searchable text and printing. Preserve distinctions between intentionally blank fields and omitted data.

Preview must match final PDF content and version. Optional Excel exports must preserve agreed values, precision and layout and disclose their intended use. Client/hybrid formats must be clearly labeled and cannot inherit statutory-ready status merely by copying some official headings. ZIP manifests must match file counts, identities, periods and versions. A partial bundle must not display complete status.

## V10 Workflow and approval validation

Test the full sequence from intake to validation, missing-data requests, correction, review, client approval, generation, delivery and repository. Validate allowed state transitions and prohibit skipping mandatory gates through API calls or direct links.

Approval must bind to a content/version snapshot and authorized actor. Test rejection, resubmission, reviewer reassignment, revoked permissions, conflicting concurrent edits and maker-checker separation. A material change invalidates affected approval and validation results. A previously approved file must not be overwritten in place with changed facts.

Missing-data requests must have correct recipients, scope, minimal disclosure and visible status. Reminders stop or change when the task is resolved, cancelled or superseded. Silence, an email open, a download or a payment is not client approval. Generation, secure-mail delivery, statutory certification and filing acceptance remain different states.

## V11 SaaS and commercial validation

Validate screen/field/layout configuration schemas, conditional visibility, allowed API bindings, role-scoped actions, preview/review publication and rollback. Prove that hiding or modifying a control cannot bypass server-side validation or authorization. Invalid configurations must fail safely without breaking existing tenants.


Test landing/navigation, signup, login, recovery, MFA, onboarding, plan selection, trial conversion, payment success/failure, renewal, upgrades, downgrades, cancellation, invoices, usage metering and entitlement enforcement. Reconcile metered events with actual successful billable operations. Failed jobs, retries and previews follow explicit pricing rules; they must not accidentally create duplicate charges.

Verify every operating model: single company, group/multi-location, consultant/multi-client, contractor/client site, Karma managed services and platform administration. Test permissions in UI, backend APIs, queues, generated links, searches and exports. Switching clients must not retain a previous client's filters, filenames or cached data.

Test CMS, label and pricing configuration permissions, audit history, preview/publish behavior and rollback. Commercial changes must not mutate legal-rule meaning. Check session timeout, accessibility, keyboard navigation, responsive layout, actionable errors, resume-after-interruption and user-visible job status. Unsupported features must be disclosed rather than represented by nonfunctional controls.

## V12 Privacy and security validation

Assess applicable DPDP/GDPR and other relevant obligations using the actual customer/data-flow model. Verify lawful processing, notices, minimization, access/rectification/deletion workflows, retention/legal holds, processor/AI-provider arrangements and cross-border safeguards where relevant. Do not claim blanket compliance from a settings screen or encryption alone.

Test tenant isolation using unauthorized object identifiers, search, downloads, signed links, background tasks and support access. Validate role changes, MFA, session/token expiry, privilege escalation, secrets exposure, encrypted transport/storage, access logs and secure recipient verification. Test contractor masking against both source access and output views; redaction must remove underlying content where required, not merely cover it visually.

Inspect application logs, analytics, error reports, AI prompts and exports for unnecessary personal data. Verify upload safety and data deletion across active stores, derived files and defined backup policies while respecting documented holds. Security/privacy blockers remain mandatory regardless of subscription or advisory entitlement.

## V13 Reliability and capacity validation

Demonstrate workloads corresponding to 30,000 and 200,000 registers per month with documented assumptions: employees per register, pages, file sizes, OCR/handwriting proportion, languages, template complexity, tenant count and month-end concentration. Do not extrapolate a tiny text-only sample into a production capacity claim.

Agree acceptance targets for latency percentiles, throughput, queue age, failure rate, availability, storage growth, recovery point and recovery time before testing. Test peak bursts, sustained load, noisy neighbors, worker restart, provider outage, database/storage errors and delivery failures. Queue retries must be bounded and idempotent; no duplicate documents, approvals or charges may result.

Prove resumability, cancellation, safe retry, backup restoration, version consistency and monitoring alerts. Restores must preserve tenant boundaries and evidence relationships. Long-running jobs must show honest progress and actionable failure states. Security and privacy checks remain active under load.

## V14 Change governance and regression validation

Rules, templates, synonyms, mappings, canonical schema and renderer changes require impact analysis and regression tests. Legal-rule publication requires reviewed sources, effective dates, maker-checker approval and traceable versioning. Test scheduled activation, historical-period selection, rollback and withdrawn rules. Do not erase prior versions or silently regenerate previously approved documents.

The rule sandbox must run positive, negative and boundary fixtures before publication. A new label or renamed component must not alter classification by accident. A changed rounding policy, effective date or template must invalidate affected results. Record which customers/periods may need reassessment; backdated changes require an explicit correction workflow.

## Anomaly report contract

Each finding must include:

1. Stable finding ID, run ID, validation family, check identifier/version, severity, status and detection time.
2. Tenant/client, company, establishment/site, reporting period, employee/record identifiers and affected output scope, with access-sensitive fields minimized.
3. Source file identity/checksum and precise sheet, row, column, cell range, table, page/region or API record/field location; include links to authorized source evidence.
4. Original value, normalized value, expected condition, observed condition and the practical consequence.
5. Rule/source reference, jurisdiction, legal effective interval, company-policy version, mapping version and calculation version as relevant.
6. Calculation trace with operands, classifications, formula, intermediates, rounding, expected result, actual result and difference where numerical.
7. Recommended next step, evidence required, responsible role/person, due date where appropriate, resolution history and rerun result.

Group summaries must reconcile with detailed counts. Exports must not omit blocked records. Reports need a clear statement of checks not run or unsupported, and must distinguish confirmed defects from suggestions or statistical anomalies. A dashboard score must never hide a critical unresolved finding.

## Acceptance scenarios and evidence

Maintain a traceability matrix linking R01–R18 in the BRD/PRD to V01–V14, test cases, fixtures, execution results, defects and release decisions. Every implemented jurisdiction/template needs approved golden fixtures and negative cases. Fixtures must be synthetic or appropriately authorized, access-controlled and redacted as needed.

Minimum end-to-end scenarios include:

- A supported single-location client produces an approved exact-format PDF from its own template with correct provenance and archive retrieval.
- A multi-location group requires different jurisdictions, language templates and approval scopes; each is correct and isolated.
- A consultant handles two clients with intentionally similar identifiers; no mapping, data, approval or output crosses clients.
- A contractor produces both internal and client-site views with correct masking and statutory disclosures.
- A handwritten ambiguous amount blocks affected computation until verified; its correction is traced to the original image.
- A missing mandatory cell remains missing while an explicit zero remains zero throughout all transformations and outputs.
- An allowance label is unchanged but policy/legal evidence changes; the applicable classification follows evidence and effective date.
- An unknown jurisdiction rule, unverified appropriate government or missing policy produces a blocked/unknown result rather than pass.
- An approved snapshot is changed; affected approvals are invalidated, old documents remain intact and the new version is revalidated.
- A rule update is tested, independently approved, effective-dated and rolled back without corrupting historical reproducibility.
- A paid advisory add-on is absent; all mandatory correctness, privacy and security checks still run.
- A delivery or generation job fails and retries; no duplicate billing, unauthorized delivery or false completion occurs.

## Staging verification record, 14 December 2026

This section records what was run against staging on 14 December 2026 (times in IST). It is a software test
record only. It is not legal or form approval, and it does not upgrade any statutory qualification. The evidence
files are kept on the build machine under `/workspace/records/staging-e2e/`, outside this repository. The
test client, its locations and its employees are synthetic.

### Deployment 1: `4559c14` (Tamil Nadu hand-entry rows and Help sign-in fix)

Evidence: `/workspace/records/staging-e2e/verify-4559c14/` (`SUMMARY.md`, `REPORT_records_workflow.md`).

| Check | Result |
|---|---|
| Build and health | Image `1489dc607270` started 07:37:55 IST with 0 restarts. `/api/health` answered 200 with status ok and store postgres. |
| Tamil Nadu hand-entry rows | Form II 25, Form XVIII-E 13, Form XVIII-F 13 empty ruled rows, each on one page, with the hand-entry note and no unfilled tokens. Pass. |
| Help signed out | `/records/help` redirects to sign-in with 0 console errors, 0 HTTP 4xx and no `/me` call. Pass. |
| Help signed in | `/records/help` and a reload: 0 console errors, 0 HTTP 4xx, `/api/v2/me` 200. Pass. |
| P-01, E-01, H-01 | Pass (Karnataka Form XXX-A prints on one page; PDF import splits an 11-column heading row; Help names the visual canvas and OSHWC; 73 help links answer 200). |
| Regression, Maharashtra, Karnataka, Tamil Nadu | 42 PDFs, 123 pages, 0 blank, 0 unfilled tokens, 0 HTTP 500. Extracted text identical to the `48bcf7a` baseline for the 11, 16, 11 and 1 PDFs compared. |
| Download approval gate | On every bundle: download refused (409), request created (201), self-approval refused (403), another person approves (200), download works. |
| Sign-in time | Median 8.92 s over 5 sign-ins (7.15 to 13.49 s). On `48bcf7a` it was 11.64 s. |
| Failures | None. |

### Deployment 2: `9435345` (sign-in speed)

Evidence: `/workspace/records/staging-e2e/verify-9435345/` (`SUMMARY.md`, `REPORT_records_workflow.md`). Rollback tag
`records-demo:pre-main-4559c14-20261214` (image `1489dc607270`).

| Check | Result |
|---|---|
| Build and health | Image `90589d33719b` started 10:34:26 IST with 0 restarts. `/api/health` answered 200, store postgres. |
| Sign-in time (API) | Median 2.41 s over 12 sign-ins (2.28 to 2.53 s), all HTTP 200. Against 8.92 s on `4559c14`. |
| Sign-in time, independent retest | API login median 2.39 s, login plus `/me` 3.46 s, browser (page usable) 2.13 s. On `4559c14` the same retest measured 6.96 to 7.35 s for API login and 5.74 to 6.84 s in the browser. |
| Onboarding, upload, mapping, validation, registers | New location, 4 locations with 3 uploads each, mapping, batch check, dry run and conversion all succeeded. Free validation 200. Premium validation and advisory returned 402 payment required because the synthetic client is on the free plan. Registers were produced regardless. |
| Registers | 6 bundles, 68 PDFs, 0 blank, 0 empty text, 0 unfilled tokens, every PDF download 200, every item done. 164 HTTP calls with 0 HTTP 500 (200 ×110, 201 ×24, 202 ×6, 402 ×12, 409 ×6, 403 ×6). |
| Text against `4559c14` | Identical extracted text for the 11, 16, 11 and 1 PDFs compared. |
| Tamil Nadu hand-entry rows | 25, 13 and 13, one page each. |
| Help, P-01, E-01, H-01 | Pass; Help has 0 console errors and 0 HTTP 4xx signed in and signed out. |
| Failures | None. The 402 responses are an entitlement matter, and premium validation was not retested on a premium plan. |

### Deployment 3: `2bcae11` (object storage and document split)

Deployed 14 December 2026 at 13:47:15 IST by stop-then-start, with no overlap between the old and the new
server. Image `7ceeebc5223f`, 0 restarts. `/api/health` answered 200, store postgres. No `RECORDS_OBJECT_*` or
`RECORDS_S3_*` setting was set, so generated files stayed on disk. A database backup was taken first:
`/home/karma/records-staging/backups/records-pre-2bcae11-20261214-1346.dump` (4.7 MB). Rollback tag
`records-demo:pre-main-9435345-20261214` (image `90589d33719b`). A rollback to `9435345` needs
`backend/storage/docsplit_rollback_users.sql` first, with all servers stopped; it was not run.

Evidence: `/workspace/records/staging-e2e/verify-2bcae11/rb/SUMMARY_records_backend.md` (Records Backend smoke
test) and `/workspace/records/staging-e2e/verify-2bcae11/REPORT_records_workflow.md` (independent retest,
13:49 to 14:15 IST).

| Check | Result |
|---|---|
| Sign-in time (API) | 12 sign-ins, all HTTP 200: median 0.849 s (0.786 to 1.909 s), against 2.406 s on `9435345`. The independent retest measured an API login median of 0.842 s, login plus `/me` 1.89 s, and 0.39 s in the browser. |
| Users and sign-in | 12 known test users signed in, with the roles expected. Sign-out: logout 204, then `/me` 401. A wrong password is refused with 401. Compared with the pre-deploy backup: 83 of 83 user rows with the same ids, 87 of 87 memberships identical, all 35 users that were in the document before the deploy present with the same password hash, role, organisation, locations, consents and MFA. |
| Users table | 83 rows: 35 with `doc_rev` (the users the split moved) and 48 older rows without `doc_rev`. The 48 belong to organisations that are not in the document and are not loaded as document users. This is the expected state. |
| Roles | All five retested users get `/me` 200 with the right role and capabilities. |
| Notices | `records.notice_state` holds 82 packs (1 row, `imported` true), the same 82 as `notices.json`. 22 approved packs download, 427 PDFs, 0 blank; 60 are held by the approval gate. A new pack was created and passed the gate. The independent retest found the old packs download (72 and 69 PDFs, 0 blank). |
| Registers | Independent retest: 6 new bundles, 57 PDFs, 193 pages, 0 blank, 0 unfilled tokens, 0 HTTP 500 in 165 calls. Extracted text identical to the `9435345` baselines for the 11, 16, 11, 3 and 1 PDFs compared. |
| Tamil Nadu hand-entry rows | 25, 13 and 13, one page each, in both runs. |
| Old bundles | 18 bundles, 159 of 159 items download with identical text (Records Backend). The independent retest: 12 older bundles, 102 of 102 items, identical text, and existing approvals still honoured. |
| Help | Signed out and signed in, with reload: 0 console errors, 0 HTTP 4xx. 74 links checked, 0 bad (Records Backend); the independent retest checked 73 links, 0 bad. |
| P-01, E-01, H-01 | Pass in the independent retest. |
| Failures | None in either run. |

**Observations checked, none a failure.**

- The `sales` user has the capability `support.unrestricted`, which was not in its 8 December capabilities. It is a default of the `consultant_admin` role since `df8499f` (11 December) and was already present on `9435345`; `abhishek` (`consultant_admin`) has it too. The document split did not cause it.
- Poonam gets 403 `not_assigned` from `GET /locations` when no client is chosen. Her saved context points at a client she is not assigned to, and she has 0 clients. This behaviour was added on 9 December (`7bc5452`), `locations.go` is unchanged between `9435345` and `2bcae11`, and her Locations page in the browser shows no error. It is expected.
- Premium validation and advisory return 402 payment required. The premium entitlement of the test client expired on 10 December 2026, so the client is on the free plan. This is unchanged from `9435345`.

**Open minor item.** `/brand/karma-k.png` answers 404. It has been referenced since 18 October 2026, so it predates this deploy. It is not fixed.

### Gaps in this record

- The premium validation and advisory path was not exercised on a premium plan.
- Object storage is deployed with its settings unset, so the object store itself was not exercised on staging. Generated files stayed on disk.
- The documentation-only `main` `2bef9f2` is not deployed. It changes nothing the program runs except the Help text.
- The premium validation and advisory path was not exercised on a premium plan after the split either.
- The local check rounds that gate a merge are described in [CONTRIBUTING.md](../../CONTRIBUTING.md). Their logs are on the build machine and are not part of this repository.

## Release gates and handover evidence

### Gate A Establish the baseline

Provide the source inventory, current-state assessment, requirement traceability matrix, role/access matrix, legal-coverage status and unresolved decisions. Mark uninspected features as uninspected. A screenshot or component name does not prove operational acceptance.

### Gate B Bounded pilot

Declare exactly which countries/jurisdictions, legal instruments, establishment types, periods, documents, languages, input types and operating models the pilot supports. Complete the whole journey for that scope. Require passing mandatory tests, reviewed legal/template evidence, reproducible outputs and no unresolved critical security/privacy or statutory-correctness blockers. Document any remaining warnings and their authorized handling.

### Gate C Coverage expansion

Add jurisdictions, documents, historical periods, languages and workflows only with corresponding sources, reviewed rules, fixtures and regression evidence. Commercial pages and entitlements must match actual published coverage. Catalogue completeness alone does not satisfy this gate.

### Gate D Production scale and operation

Demonstrate the agreed capacity and reliability objectives, tested restore/incident procedures, monitoring, support ownership, controlled publication and authorized delivery. Provide test logs, benchmark assumptions, sample anomaly reports, calculation traces, visual output comparisons, defect status and signed release decisions.

The completion statement must identify accepted scope and remaining gaps. It must never say all statutory, technical, logical or SaaS validations passed unless the traceability matrix proves the claimed scope and shows no relevant checks as unrun, unknown or unsupported.

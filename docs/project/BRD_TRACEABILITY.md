# BRD/PRD traceability

Owner: Pratik Vaidya, Karma Management Global Consulting Solutions Pvt Ltd. Prepared 20 October 2026 on branch `claude/records-baseline-and-pilot`. Source requirements: `docs/handover/PRODUCT_BRD_PRD.md` (R01–R18, seven journeys) and `docs/handover/VALIDATION_AND_ACCEPTANCE.md` (V01–V14, minimum end-to-end scenarios, anomaly report contract, gates A–D). Machine-readable copy: `docs/project/brd_traceability.csv`.

## Method and status scale

Each R-section was split into individually testable statements. Each statement was checked against the code (`backend/`, `frontend/src/v2`), the Go tests, the Vitest suites and the Playwright specs (`frontend/e2e`). Tests were read, not run: the shared machine is overloaded and full suites are paused. A status of **tested** means an automated test asserts the behaviour; it does not mean the test passed in a fresh serial run (that is the release step in TRACKER §3).

The scale is the BRD's own: **not inspected**, **absent**, **partial**, **implemented unverified**, **tested**, **accepted**. Nothing is marked accepted: acceptance needs the owner. A screen that exists is not tested. Evidence from the legacy pipeline (root `backend/*.go`, the Form T path) counts only as partial for the v2 product, because the v2 screens do not use it.

Owner column: tracker workstreams A, B, C, D, E, F, G, H, N (calendar, chasers, penalties), P (applicability layers), Q (quick bundles), R (state coverage and returns universe), S (header dictionary), T (tailored template). "unassigned" means no workstream owns the gap. "unassigned (tracker §4 phase 3, no workstream)" means the tracker lists the work under phase 3 but gives it no owner.

## Summary by section

| Section | Rows | not inspected | absent | partial | implemented unverified | tested | accepted |
|---|---|---|---|---|---|---|---|
| R01 | 11 | 0 | 1 | 6 | 2 | 2 | 0 |
| R02 | 17 | 0 | 1 | 6 | 1 | 9 | 0 |
| R03 | 10 | 0 | 0 | 5 | 0 | 5 | 0 |
| R04 | 11 | 0 | 0 | 2 | 2 | 7 | 0 |
| R05 | 23 | 0 | 10 | 7 | 1 | 5 | 0 |
| R06 | 10 | 0 | 1 | 4 | 0 | 5 | 0 |
| R07 | 15 | 0 | 3 | 7 | 0 | 5 | 0 |
| R08 | 7 | 0 | 1 | 5 | 0 | 1 | 0 |
| R09 | 13 | 0 | 0 | 5 | 1 | 7 | 0 |
| R10 | 5 | 0 | 0 | 2 | 1 | 2 | 0 |
| R11 | 9 | 0 | 0 | 5 | 1 | 3 | 0 |
| R12 | 8 | 0 | 0 | 3 | 0 | 5 | 0 |
| R13 | 11 | 0 | 1 | 6 | 0 | 4 | 0 |
| R14 | 8 | 0 | 1 | 3 | 1 | 3 | 0 |
| R15 | 8 | 0 | 0 | 7 | 0 | 1 | 0 |
| R16 | 19 | 0 | 1 | 3 | 0 | 15 | 0 |
| R17 | 14 | 0 | 6 | 2 | 2 | 4 | 0 |
| R18 | 12 | 0 | 3 | 6 | 0 | 3 | 0 |
| Journeys | 7 | 0 | 0 | 7 | 0 | 0 | 0 |
| Validation families | 14 | 0 | 2 | 12 | 0 | 0 | 0 |
| Minimum E2E scenarios | 12 | 0 | 2 | 8 | 0 | 2 | 0 |
| Anomaly report contract | 8 | 0 | 1 | 6 | 0 | 1 | 0 |
| Release gates | 4 | 0 | 1 | 3 | 0 | 0 | 0 |
| **Total** | **256** | **0** | **35** | **120** | **12** | **89** | **0** |

Requirement clauses alone (R01–R18, 211 rows): not inspected 0, absent 29, partial 84, implemented unverified 12, tested 86, accepted 0.

### What the counts say

- The governance, permissions, tenancy, billing (test mode), approvals-on-a-snapshot and mapping-precedence work is real and covered by tests. Most of R04, R16 and the commercial checkout rows are tested.
- Intake is the weakest area: only CSV and XLSX exist. Legacy XLS, DOCX, HTML, PDF, OCR, handwriting and password-protected handling are absent, and the API connector is unwired (R05).
- The canonical model does not separate absent, empty, not applicable, withheld and unverified; only blank versus zero is protected end to end (R07).
- Classification and approvals are org-wide and artefact-bound. A consultant's clients share mappings and classifications, and an upstream fact or rule change does not mark an older approval superseded (R06, R08, R12).
- Statutory checks are split across paid tiers, which conflicts with R10 and needs an owner decision.
- Privacy assessment, MFA, at-rest encryption, backups/restore and capacity work have not started (R17, R18).

## Full traceability

### R01

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R01.01 | Commercial entitlements are recorded separately from legal-coverage records | partial | Entitlements: backend/platform/plans.go:103-118 (activeEntitlements, valid_from/valid_until). Coverage is derived from format files: backend/library/catalogue.v2.json, backend/library/catalogue.karma.v1.json; pages/Coverage.vue | No legal-coverage record (jurisdiction x instrument x document) independent of format files | R | V01, V11 |
| R01.02 | A subscription or country pack never implies every law, establishment category, jurisdiction, document or period is supported | implemented unverified | Plans API price_note and tiers (plans.go:85-89); public Coverage page; Help/product status PUB06 states what is unavailable (vitest v2-ia 'help and product status (PUB06)') | No test that plan selection or checkout shows the coverage limits of the chosen plan | E | V11 |
| R01.03 | India inventory accounts for Central, all 28 states and 8 Union Territories | partial | docs/research/PRE_CODE_COVERAGE_MATRIX.csv (36 x 13 acts, mechanical file-name coverage); pre-code catalogue covers 21 states/UTs (432 formats); Karma Labour-Code pack state_rules list 35 of 36 jurisdictions (West Bengal absent) in catalogue.karma.v1.json | West Bengal missing from the Labour-Code pack; 15 jurisdictions have no pre-code format; coverage report in progress | R | V01 |
| R01.04 | Inventory inclusion is distinct from verified legal implementation | partial | Every pre-code entry has status 'source_format'; Karma state_rules carry rules_status (draft 30, unknown 29, final 6, ...); rules catalogue implementation_status (backend/compliance/rules/catalogue.v1.json) | No per-item verified/implemented/tested flag; status vocabularies differ per file | R | V01 |
| R01.05 | Each covered item records jurisdiction, appropriate government, instrument, establishment/activity scope, document type, required language, effective interval, evidence, interpretation notes, reviewer and implementation/test status | partial | Library entry fields: act, state, establishment_types, kind, language, regime, rule_ref, source, notes (library/library.go); no appropriate government, effective interval, reviewer or test status | Add appropriate government, effective_from/to, reviewer and test status per item | R | V01 |
| R01.06 | Track listed, researching, verified, implemented, tested, published, superseded, withdrawn and blocked states separately | partial | Builder layouts have draft/review/published/superseded (backend/platform/gov_releases.go, gov_versions_test.go); coverage items have no listed/researching/verified/tested/blocked lifecycle | Coverage lifecycle state machine with audit of transitions | unassigned | V01, V14 |
| R01.07 | Global expansion uses country packs with verified and disclosed scope | absent | India only (workforce.Location has no country; locations validated against Indian states, platform/locations.go) | Country dimension on org/location/catalogue; pack registry | unassigned (owner: launch coverage) | V01 |
| R01.08 | Unsupported combinations fail clearly or remain marked exploratory drafts | tested | e2e SC-065 (Bihar: no MW table, 'not checked'), SC-095 (PT/LWF presets: 422 with reason), SC-115 (Karnataka LWF blocked with reason), SC-119; scope 'unsupported' return items platform/scope.go:204-210; Go TestRuleKeyAndUnsupported, TestWorkbenchUnsupportedForm | — | — | V01 |
| R01.09 | Never silently substitute a neighbouring state, a Central format, a familiar client format or a translated generic register | partial | Central Code format used for Karnataka Sep 2026 with disclosed basis D-015 (e2e SC-082; Go TestResolveD015KarnatakaSep2026CentralFallback); scope.go:178-181 treats every location as State sphere ('central-sphere establishments are not modelled') | Central fallback is a disclosed substitution that needs legal sign-off; central sphere not modelled until P lands | P, R | V01 |
| R01.10 | Publish a coverage matrix customers can inspect before purchase | tested | pages/Coverage.vue (public); e2e SC-183 (coverage counts by Act and state equal library API), PR-01 | Matrix shows formats present, not verified/qualified status | R | V11 |
| R01.11 | Coverage matrix is inspectable during onboarding | implemented unverified | Scope matrix after onboarding (CL-SCOPE-02, vitest v2-owner-scope-insights); onboarding wizard has no coverage step test | Show the selected locations' supported/unsupported scope inside onboarding and test it | A | V11 |

### R02

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R02.01 | Working landing pages, feature explanations, supported-scope statements, pricing, contact/help paths and plan selection | tested | e2e SC-190..194, PR-01; vitest v2-public; pages/Landing.vue, Pricing.vue, Help.vue | Landing copy not the specified hero (PG-11) | Owner (PG-11) | V11 |
| R02.02 | Every visible action reaches a working destination or discloses unavailability | tested | e2e SC-193 (crawl of public links), SC-194; vitest v2-ia 'screens without a backend render Unavailable' | — | — | V11 |
| R02.03 | Demo data is visibly distinguished from customer data | tested | components/AppShell.vue:84,95 (Synthetic demo data chip/band); vitest v2-app-data 'load demo company ... synthetic chip' | — | — | V11 |
| R02.04 | Pricing supports plans and configurable entitlements | tested | Go TestPricingValidationVersioningAndNewCheckoutsOnly; e2e SC-191; vitest ADM02 | — | — | V11 |
| R02.05 | Pricing supports companies, locations, consultant clients, users and usage limits as pricing dimensions | partial | Quote = billable headcount x unit price x months + GST (platform/admin_plan_quote.go; Go TestPlanQuoteEqualsCheckoutAmount, TestCheckoutHeadcountServerSide); credits wallet | No per-company, per-location, per-client or per-user dimensions or usage limits beyond trial cap | Owner + E | V11 |
| R02.06 | Pricing covers managed-service offerings and optional advisory | partial | Advisory is tier-gated (Go TestAdvisoryTierGateAndLabel); managed service not offered at sign-up (e2e SC-023) and not priced | Managed-service price/plan and advisory price definition | Owner + E | V11 |
| R02.07 | Billable unit and treatment of previews, corrected outputs, failed jobs, repeated downloads and regenerations are defined | tested | e2e SC-102/SC-103 (ZIP and item PDF charged, previews free), SC-120 (regeneration of same basis not charged), SC-135 (notices never charged); Go TestItemPDFChargedLikeZip, TestCreditRefundWhenArchiveFails, TestCreditsPlanReserveDeductReleaseRefundAndNoDoubleCharge | Behaviour is built and tested but the rule itself is not owner-approved | Owner decision | V11 |
| R02.08 | Taxes and billing period are explained | partial | Quote shows GST and months before purchase (PG-19; e2e SC-176; vitest ADM03); invoices with GST (platform/admin_invoices.go) | No written billing terms page | Owner + E | V11 |
| R02.09 | Trial conditions and overages are explained | partial | Trial: 3 ZIP downloads (plans.go:37-38; e2e SC-102) | Overage rules absent | Owner + E | V11 |
| R02.10 | Upgrade/downgrade effects, cancellation and data-access consequences are explained and enforced | absent | Entitlements simply lapse at valid_until (plans.go:103-118); no downgrade, cancellation or renewal flow | Subscription lifecycle (renew, downgrade, cancel) with stated access consequences | Owner + E | V11 |
| R02.11 | Currency, discounts and refund rules come from explicit business configuration | partial | Currency fixed INR (plans.go:87); refunds handled from gateway events (e2e SC-227); no discount configuration | Discount and refund policy configuration | Owner + E | V11 |
| R02.12 | Checkout has verified success and failure states | tested | e2e SC-221, SC-225, SC-228; Go TestRazorpayWebhookFirstReplayMismatchFailedRefund (fake gateway, TEST MODE) | Live gateway not configured (PG-13) | Owner (PG-13) | V11 |
| R02.13 | Duplicate-payment prevention | tested | e2e SC-173, SC-223; Go TestCheckoutIdempotencyAndTiers | — | — | V11, V13 |
| R02.14 | Invoices and payment reconciliation | tested | e2e SC-221 (paid invoice), SC-226 (amount mismatch not credited); routes /admin/billing/unpaid, /admin/billing/invoices/{id}/record-payment; Go TestRazorpayCheckoutSignatureAndOrgIsolation | — | — | V11 |
| R02.15 | Clear entitlement transitions | tested | e2e SC-175 (402 -> upgrade -> checks run) | — | — | V11 |
| R02.16 | A failed renewal never silently destroys retained documents | implemented unverified | No code path deletes on entitlement lapse; deletion only via privacy delete request or retention sweep (platform/admin_privacy.go:5-19) | No renewal flow and no test of post-lapse document access | E | V11 |
| R02.17 | Payment-provider and legal terms remain separately controlled | partial | Razorpay keys only via environment (GAPS PG-13); terms of service page absent | Terms/consent pages and provider go-live | Owner (PG-13) | V11 |

### R03

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R03.01 | Capture country, legal entity and company/group relationships | tested | Go TestEntitiesCRUDHistoryAndIsolation, TestTenantCreateAndSwitch; vitest ORG01/CL-COMP-02, CL-TEN-01/02 | Country fixed to India | — | V01 |
| R03.02 | Capture establishment/site addresses and postal PIN | tested | platform/locations.go:31,80 (PIN format); e2e SC-029; Go TestLocationsValidationAndCrossOrg404 | — | — | V05 |
| R03.03 | Capture industry, establishment type, workforce/activity facts and reporting periods | partial | Establishment types and headcount (workforce/types.go:29-54; e2e SC-024..028); compliance profile CL-PROF-01/02 (vitest) | Industry incl. central-sphere industries and company-level defaults in progress | P | V01 |
| R03.04 | Multi-company groups and multiple locations without conflating group, employer, establishment, contractor or client site | partial | Go TestWorkContextPersistsAndScopesLists, TestCLRARegistersPerContractorAtOneSite; e2e SC-213 | Employees do not carry the engaging contractor; CLRA renders per site not per contractor (PG-14) | A | V01, V06 |
| R03.05 | Validate geographic combinations | tested | PIN prefix -> candidate states (platform/onboarding.go:82-111); Go TestLocationUploadJurisdictionResolver; e2e SC-029, SC-030, SC-035 | — | — | V01, V05 |
| R03.06 | Preserve address and establishment history | implemented | Every location write (form, location detail, bulk upload, workbook import, delete) appends a dated entry with previous and new values (platform/location_history.go); GET /locations/{id}/history with as_of; registers for a period use the address then in force (bundles.go renderItem → locationForPeriod); location detail shows the history and takes "change takes effect from" | Go TestLocationAddressHistoryIsDatedAndRegistersFollowIt; vitest CL-LOC-01..05 | A | V06 |
| R03.07 | Determine the appropriate government separately for each relevant Act from verified criteria | partial | One appropriate_government per location (platform/location_profile.go:171-175); Go TestScopeAppropriateGovernmentSwitchesCLRAAndBOCW; e2e SC-214 | Per-Act decision in progress | P | V01 |
| R03.08 | Country, PIN and industry alone are never a universal legal classifier | partial | PIN only suggests states; legacy Go TestPostalSuggestionsNeverResolveIdentity (internal/establishmentscope) | No v2 test proving location/PIN alone does not decide government or applicability | P | V01 |
| R03.09 | Ask for missing evidence and route unresolved classifications to review | tested | Scope 'insufficient_evidence' + data-required drawer (platform/scope.go:306-333, 817); Go TestHScopeChangeRequestReview; vitest CL-SCOPE-05, CL-RUN-03 | — | — | V01 |
| R03.10 | Show supported and unsupported scope before enabling final generation | tested | vitest v2-validate-bundles 'applicability shows applicable / format not supplied / insufficient evidence'; vitest CL-RUN-03 (rows needing facts block finalising); e2e SC-085 | — | — | V01, V10 |

### R04

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R04.01 | Support the listed role set (company/group admins, users, location users, preparers, reviewers, client approvers, auditors, consultants, contractors, Karma staff, platform admins) | tested | platform/roles.go:69-80, 182-227, 268-270; Go TestRoleRouteMatrix, TestMeRoleFieldsAndMigrationDefault; e2e SC-140..146 | — | — | V11 |
| R04.02 | Permissions separate source access, editing, review, approval, generation, delivery, billing and rule publication | tested | Capability per route (platform/router.go:44-50, 139-142); Go TestEveryRouteDeclaresCapability; caps source.read/write, approval.decide, output.create, delivery.send, billing.manage, release.publish | — | — | V11 |
| R04.03 | Consultant users switch clients with an unmistakable active context | tested | PUT /me/context; Go TestConsultantClientGateAndPortfolio; vitest 'consultant: client gate', 'header context switcher'; e2e PR-13 | — | — | V11 |
| R04.04 | Switching clients does not retain the previous client's filters, filenames or cached data | implemented unverified | Server-side filtering by context (GAPS PG-06); context switcher warns before discarding unsaved work (vitest v2-org-portfolio) | No test that filters, filenames and caches reset on switch | G | V11 |
| R04.05 | Contractor/client-site workflows support audience-specific masking and access restrictions | implemented | Role principal_employer (contractor org, scoped to the client sites, own workspace): contracts and masked worker list for its sites only, never datasets, bundles or the contractor view; audience copies GET /audience/bundles, /audience/bundles/{id}.zip and /items/{n}.pdf re-render the registers with personal data removed before rendering (allowlist, platform/audience_copy.go) and label each file and footer "AUDIENCE COPY … not the statutory register"; statutory files unchanged; demo pe.demo@records.example | Go TestPrincipalEmployerLoginGetsMaskedAudienceCopiesOnly (disclosure test); vitest CTR03 | A | V12 |
| R04.06 | Masking never falsifies documents or conceals legally required content in outputs claiming statutory fidelity | implemented unverified | Audience view labelled a convenience preview, not the statutory register (contracts.go:22-24); identifiers masked at input (Go TestUnmaskedIdentifiersRejected) | No test that statutory outputs keep required disclosures when an audience view exists | unassigned | V12 |
| R04.07 | Define customer, employer, data owner/controller, service operator and authorised approver for each relationship | partial | Engagement names preparer, reviewer, client contacts, services (platform/portfolio.go:5-35); contracts name principal employer and contractor | No controller/processor record and no approver-authority record per relationship | unassigned | V11, V12 |
| R04.08 | Managed services have queues, assignments, service status, escalation and workload tracking | tested | platform/service.go:468-1012; Go TestServiceRequestCaseLifecycleUnderGrant; vitest KAR01/KAR02; e2e PR-16 | — | — | V11 |
| R04.09 | Managed services have client-visible handoffs | tested | POST /service/cases/{id}/handoff, /clients/{id}/handoffs; vitest 'Help: a client asks Karma for help'; e2e PR-16 | — | — | V11 |
| R04.10 | Support/admin access is limited, authorised and audited | tested | Go TestSupportGrantScopeExpiryAttribution, TestServiceReadGrantIsReadOnly, TestOpsQueuesUnderGrants; vitest ADM04 | — | — | V12 |
| R04.11 | All roles have negative permission tests, not merely hidden navigation | tested | e2e SC-147 (every missing capability 403); Go TestAdminRoleRouteMatrix, TestAuditorReadOnly, TestLocationUserIsolation; e2e SC-148..151 | — | — | V11, V12 |

### R05

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R05.01 | Accept CSV | tested | platform/datasets.go:188 (Monthly CSV); Go TestUploadMonthlyCSV; e2e SC-057 | — | — | V03 |
| R05.02 | Accept XLSX | tested | platform/datasets.go:171-196; Go TestInputTemplateRoundTrip; e2e SC-040, SC-041 | — | — | V03 |
| R05.03 | Accept legacy XLS | tested | Legacy .xls / .xlsb / .ods converted to .xlsx by the pinned LibreOffice (macros disabled, fresh profile, time limit) before every tabular upload handler (platform/intake_formats.go intakeServe); without the pin a named conversion_unavailable error; Go TestIntakeLegacyXLSConvertedByLibreOffice, TestIntakeLegacyWorkbooksNeedThePinnedConverter | Original bytes not retained (R05.14) | U | V03 |
| R05.04 | Accept DOCX | tested | DOCX tables become sheets and flow into the same upload (mapping, bulk imports); Go TestIntakeDOCXAndHTMLTablesFlowIntoTheUpload | — | U | V03 |
| R05.05 | Accept HTML | tested | HTML tables read with scripts and styles ignored; Go TestIntakeDOCXAndHTMLTablesFlowIntoTheUpload | — | U | V03 |
| R05.06 | Accept text-bearing PDF | tested | pdftotext -layout then a header-based column detector; page of each row run returned (intake.source_pages); Go TestIntakeTextPDFTableAndScans, TestIntakeSniffAndLayoutTables | Complex layouts (merged cells, rotated text) need review in the preview | U | V03, V04 |
| R05.07 | Accept scanned PDF and images (OCR) | tested | Pinned Tesseract 5 reads images and image-only PDFs into tables with a confidence and provenance per cell (platform/ocr.go); Go TestOCRPrintedScanThroughMapping, TestOCRLanguagePacksMustMatchTheManifest; benchmark printed 96.2%, skewed 96.1%, PDF 95.6% of cells exact | Handwriting needs the language model (GAPS PG-U1) | U | V03, V04 |
| R05.08 | Accept handwriting | partial | Through the optional vision-language endpoint (ocr_engine=vlm); every value needs confirmation; Go TestOCRLanguageModelValuesNeedConfirmation (fake endpoint) | No endpoint deployed or benchmarked (GAPS PG-U1) | Owner | V04 |
| R05.09 | Accept authorised API inputs with scope, pagination, idempotency, incremental updates, reconciliation and error recovery | partial | Provider-neutral contract backend/integration/intake.go with Go TestRepeatedCallsAreIdempotent, TestPaginationAndDelta, TestSchemaDriftAndStrictDecode; not wired to v2 (CODE_GAP_MATRIX G11); Dataset.Origin 'api' unused | HTTP connector, credentials, durable cursor state, v2 dataset admission | unassigned | V03 |
| R05.10 | Document parser limitations, supported versions and size/page limits | partial | 10 MB limit enforced (platform/datasets.go:147-165; Go TestUploadOverLimitIs413; e2e SC-050); input template guidance | No published intake-limits document (versions, sheets, rows, pages) | Owner decision (input limits) | V03 |
| R05.11 | Document and handle password-protected files | tested | Encrypted OOXML (CFB EncryptedPackage), XLS FilePass, encrypted ZIP entries and encrypted PDFs answer 422 password_protected with guidance on every tabular upload path; passwords never collected; Go TestIntakePasswordProtectedFilesAreNamed | — | U | V03 |
| R05.12 | Document minimum scan quality | absent | No OCR, no scan-quality gate | Define DPI/contrast minimum with refusal message | unassigned | V03, V04 |
| R05.13 | Multiple files and source types may contribute to one reporting period | tested | Mapping batches (POST /mapping/batches/{id}/convert); Go TestUploadIntakeBatchMappingManagerAndViews; e2e SC-306 | Only spreadsheet/CSV sources | — | V03 |
| R05.14 | Preserve originals | partial | v2 uploads keep parsed rows and sha256 only (platform/datasets.go:170, 270); original bytes are kept for evidence files and on the legacy path (G02) | Store original upload bytes immutably (G27 private storage) | unassigned (tracker §4 phase 3, no workstream) | V03 |
| R05.15 | Record upload time, uploader or integration and checksum | partial | Dataset.CreatedAt and SourceHash (workforce/types.go:278-293); uploader only in the audit log (platform/admin_audit.go) | Persist uploaded_by on the dataset | unassigned | V03 |
| R05.16 | Record reporting period, sheet/table/page and row/column or region references | partial | Month rows carry '<source>/Monthly/<row>' (platform/input.go:1007); upload errors name sheet, row, column (e2e SC-042..048) | No per-value column/cell lineage in canonical facts | unassigned | V04 |
| R05.17 | Reconcile expected versus parsed files, sheets, tables, records and totals | tested | Rows per sheet and money-column sums returned on every tabular upload (intake.control_totals, X-Records-Intake); optional expected_rows / expected_totals compared, a mismatch refuses the upload (control_totals_mismatch); Go TestIntakeControlTotalsOnEveryUpload | Expected totals in the validation report | U | V03, V05 |
| R05.18 | Detect duplicates | partial | Row duplicates refused (platform/input.go:789-1075); the same file uploaded twice creates a second dataset (no sha256 check) | Warn or refuse when an identical source hash exists for the same scope | unassigned | V05 |
| R05.19 | Detect partial imports | tested | All-or-nothing upload: 'nothing is saved' (e2e SC-042..048, SC-205; Go TestOnboardingImportErrorsSaveNothingAndReportPerRow) | — | — | V03 |
| R05.20 | Never execute macros, embedded scripts or untrusted external links | tested | e2e SC-049; Go TestUploadRejectsFormulasMacrosAndBadValues, TestXLSXAmplificationBounded, TestHEvidenceUploadSafety | — | — | V03, V12 |
| R05.21 | OCR and handwriting extraction expose uncertainty and allow source-side review | tested | Confidence, engine, page and provenance per cell; review and correction on the mapping screen (GET /intake/ocr, POST /intake/ocr/{id}/confirm; OcrReview card); vitest v2-bulk-upload | — | U | V04 |
| R05.22 | A low-confidence digit in an amount, identity, date or classification never silently becomes a trusted fact | tested | Cells under intake.ocr_min_confidence, every cell of a low-confidence page and every language-model value are flagged; other upload paths refuse such a file and its mapping upload cannot be converted until confirmed (Go TestOCRLanguageModelValuesNeedConfirmation); benchmark: no wrong value left unflagged on printed or handwriting-style pages, 1 on skewed pages (of 585 cells) | Confidence is per cell, not per digit | U | V04 |
| R05.23 | Uploaded content is data, never authority to change permissions or processing instructions | implemented unverified | Strict typed parsing in v2; legacy Go TestWideIntakeMetadataWhitelistNeverGrantsSemantics, TestMappingProposalIndependentMetadataCannotAuthorizeMapping | No v2 test with hostile cell content (instructions, links, formulas in names) | G | V03, V12 |

### R06

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R06.01 | Prefer the client's approved input template, prior mapping and scoped synonym dictionary | tested | Precedence template -> synonym -> canonical -> dictionary -> suggestion (platform/mapping_v2.go:8-23, 631); e2e SC-300..306; Go TestMappingOwnFileSuggestionsConvertTemplates; vitest RUN05/RUN06 | — | — | V06 |
| R06.02 | Match client conventions before asking AI | tested | No AI in the path; dictionary suggestions are rule-based (platform/mapping_v2.go:13, 555) | — | — | V06 |
| R06.03 | AI proposes additional mappings after templates and synonyms | absent | 'AI is not configured' (backend/mapping_synonyms.go:415); India header dictionary in progress (S) is rule-based | Provider approval, data-processing terms, prompt minimisation, review gate | unassigned (owner: AI provider) | V06, V12 |
| R06.04 | Suggestions show source examples and confidence | tested | Proposal carries samples and confidence (platform/mapping_v2.go:457, 512); vitest RUN05 'distinct sources, keyboard accept, bulk, override' | — | — | V06 |
| R06.05 | Manual selection, transformation, exclusion and correction | tested | Transforms validated (platform/mapping_v2.go:719-728); e2e SC-301; vitest RUN05 'override, undo' | — | — | V06 |
| R06.06 | Mappings and synonyms are versioned by tenant/client, source family, establishment where needed and effective period | partial | Template versions with effective_from (platform/mapping_v2.go:1125-1143); scope is always 'organisation (private)' (mapping_v2.go:1196, 1400) | Client (entity) and establishment scope for templates and synonyms | unassigned | V06 |
| R06.07 | Proposed reuse or broader application shows its impact and receives approval | partial | Synonym submit-for-review (POST /mapping/synonyms/{id}/submit); template approve gate (vitest RUN06) | Impact preview of broader reuse | B | V06, V14 |
| R06.08 | One client's correction never alters another client's mapping | partial | Isolated across organisations (e2e SC-160..166) but a consultant's clients are entities inside one organisation (platform/portfolio.go:5-11) and share its templates, synonyms and component classifications | Scope mapping templates, synonyms and classifications by client entity; test with two clients' similar files | unassigned | V06, V11 |
| R06.09 | A correction never alters a historical approved output | tested | Approvals bind artefact sha256 (platform/approvals.go:8-19); template restore appends a version (e2e SC-305); Go TestHLockAsFinalImmutable | — | — | V06, V10 |
| R06.10 | Preserve field-level overrides, author, reason and approval | partial | Template versions keep saved_by, note, approved_by (platform/mapping_v2.go:1197-1204) | Reason not required per overridden field | B | V06 |

### R07

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R07.01 | Normalise accepted inputs into a canonical fact model without losing originals | partial | Canonical Employee/MonthRecord (workforce/types.go:59-188); originals not kept on v2 path (see R05.14) | Retain originals | unassigned (tracker §4 phase 3, no workstream) | V06 |
| R07.02 | Model establishments, workers, assignments, attendance, leave, remuneration components, deductions, payments and other domain facts | tested | workforce/types.go:29-212; contract assignments platform/contracts.go; Go TestKnownBindingsForKarmaVocabulary, TestNewCanonicalColumnsAndSheetsUpload; e2e SC-053 | — | — | V06 |
| R07.03 | Facts carry identifiers, units, currency, periods, provenance and verification state | partial | Period and row provenance present; currency implicit INR strings; no verification state per fact | Per-fact verification state and unit/currency | unassigned | V05, V06 |
| R07.04 | Keep employer, worker and site identifiers distinct | tested | Location registrations vs employee UAN/ESI (workforce/types.go:45, 76-78); e2e SC-213; Go TestCLRARegisterOfContractorsStaysPerSite | — | — | V06 |
| R07.05 | Distinguish an absent field from an empty cell | partial | Both become "" in v2 canonical strings; legacy Go TestUnknownValueDoesNotBecomeZero; Go TestBlankByDesignIsNotMissing (statutory) | Separate 'column absent' from 'cell blank' in v2 facts | unassigned | V05 |
| R07.06 | Distinguish an explicit zero from blank | tested | e2e SC-056, PJ-02; Go TestBlankVersusZero, TestBlankDANotZero, TestMissingFactsBlankStaysBlank, TestMissingNotZero | — | — | V05, V08 |
| R07.07 | Represent not applicable distinctly | absent | No per-value NA marker in canonical facts (NA exists only for scope items and rules) | NA value state through ingestion, storage, outputs | unassigned | V05 |
| R07.08 | Represent unavailable and withheld distinctly | partial | Withheld ECR member lines (backend/returnsout/ecr.go:94-128; Go TestECRMissingFactsWithheldNeverZero); withheld totals in registers (statutory/model.go:55, 1067) | No input-level 'withheld'/'unavailable' value | unassigned | V05 |
| R07.09 | Represent not yet verified distinctly | absent | Request answers become a new dataset version on acceptance; no 'unverified' state on individual facts | Fact verification state | unassigned | V04, V05 |
| R07.10 | Never replace missing values with zero | tested | Same evidence as R07.06 | — | — | V05 |
| R07.11 | Never infer identities, dates, category classifications or payment events | partial | Dates not defaulted (Go TestFormatsDateEpochAndGhostDayPreserved, legacy); component classification falls back to an engine default (backend/compliance/classification.go:11-15) | Remove default classification; test that payment date/status is never inferred | unassigned | V05, V07 |
| R07.12 | Resolve conflicting sources with documented precedence or explicit review | partial | Legacy collection: Go TestCollectionConflictingAuthorityAndUnitEvidence; v2 multi-file batches have no conflict report | v2 conflict detection across files of one period | unassigned | V06 |
| R07.13 | Preserve historical joins and exits | tested | DOJ/DOL fields; logical_dates rule family (16 rules); Go TestAttendanceDatesLeave | — | — | V07 |
| R07.14 | Preserve transfers between sites | implemented | Optional Transfers sheet → dated Employee.Assignments (workforce/types.go; platform/employee_transfers.go); a Monthly row under a site the employee was not assigned to that month is refused; each site's registers of employment for a period list everyone assigned there in it; exports write Transfers back | Go TestEmployeeTransfersAreDatedAndRegistersFollowThem | A | V06, V07 |
| R07.15 | Preserve corrections and backdated changes instead of overwriting the past | partial | Request answers create a new dataset version, parent unchanged (Go TestInfoRequestCreatesNewDatasetVersion); entity history lists runs a backdated change affects (vitest ORG02) | General backdated-correction workflow for facts | unassigned | V06, V14 |

### R08

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R08.01 | Salary/allowance classification follows the legal definition and approved, effective-dated policy evidence | partial | s.2(y) classification with mandatory note (platform/facts.go:331-390); Go TestFactsAndComponentClassification; vitest RUN07 | Decision is org-wide and not effective-dated; no link to a policy document | unassigned | V02 |
| R08.02 | A label alone does not decide inclusion, exclusion, wage base or deduction base | tested | 'a component's name never decides' (facts.go:327); Go TestWageClassificationDecisions | — | — | V02 |
| R08.03 | The same component may have different treatment for different computations | partial | Component master has separate PF/ESI/MW includible fields (platform/facts.go:404-413) | No test that the engine applies different treatment per instrument | F | V02 |
| R08.04 | Store purpose, conditions, recurrence, payment basis, supporting policy, legal rule, period, reviewer and rationale | partial | Stored: class, clause, note, decided_by/at, is_regular, includible flags (facts.go:404-413, 381-385) | Purpose, conditions, policy reference, effective period | unassigned | V02 |
| R08.05 | Missing or contradictory evidence records unknown and asks for clarification | partial | Unclassified components show 'not_classified' (facts.go:393-399) but the engine still applies its default | Unknown must block consequential computations and raise a request | unassigned | V02 |
| R08.06 | No invented classification defaults to complete arithmetic | absent | 'Keys without a decision keep the engine's documented default treatment' (workforce/types.go:564-569; compliance/classification.go:11-15) | Remove defaults or mark results as unknown | unassigned | V02, V08 |
| R08.07 | Company policy cannot override a mandatory legal rule; conflicts are visible | partial | Basic and DA cannot be reclassified (fixed_component; Go TestFactsAndComponentClassification at review_approvals_test.go:465); company policies stored (PUT /entities/{id}/policies) | Policy-vs-law conflict detection | unassigned | V02 |

### R09

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R09.01 | Use effective-dated rules for the correct country, state, government, establishment, activity, worker category and period | partial | Go TestPFCeilingByDate, TestResolveD015* (regime by period), TestScopeFactoryBOCWSAndShop, TestMinWageEstablishmentScope; e2e SC-080..084 | Appropriate government per Act and central sphere in progress | P | V01 |
| R09.02 | Store legal effective time and publication/review history | tested | Rule versions carry effective_from and known_from (platform/gov_rules.go:303); release history; Go TestOverlaySupersedesByEffectiveDate, TestGovReleaseSeparationPublishRollback | — | — | V14 |
| R09.03 | Resolve applicability before selecting mandatory fields, calculations, formats and deadlines | tested | GET /scope/items/{id}/data-required; output readiness (Go TestOutputReadinessNamesMissingRecordFact); vitest CL-RUN-03 | — | — | V01 |
| R09.04 | Results distinguish applicable, not applicable with evidence, insufficient evidence and unsupported | tested | platform/scope.go:204-210, 306-333; vitest 'bundles: applicability shows ... insufficient evidence', CL-SCOPE-04 (exclude needs evidence); Go TestHScopeOverrideAffectsBundles | Automatic 'not applicable' (e.g. below threshold) carries a reason, not an evidence file | — | V01 |
| R09.05 | Evaluate exemptions, thresholds, periods and transitions only from reviewed sources and verified facts | partial | Thresholds from owner obligation library; registration on file treated as threshold met (scope.go:316-318); several parameters corroborated_secondary (platform/sample.go:268) | Reviewed-source gate on thresholds; no inference from registrations | F, P | V01 |
| R09.06 | Both sides and exact boundaries of implemented thresholds are tested | tested | Go TestESIBoundary, TestECRCeilingBoundaries, TestPFCeilingByDate, TestDecimalRounding; 588 rule test cases (TestRuleCases) | — | — | V01, V08 |
| R09.07 | Calculations are deterministic and auditable | tested | Exact decimal (backend/decimal, compliance/decimal.go); Go TestStrictMoney, TestPythonFixtureReproducible, TestRuleReportReconciles | — | — | V08 |
| R09.08 | Record operands, units, formula, classifications, rate/rule identifiers, precision and rounding stage | partial | Findings carry observed, expected, rule_id, legal_ref, effective interval (workforce/types.go:468-491); named rounding policies (compliance/decimal.go:136-137) | Persisted calculation trace with operands, intermediates and rounding stage | unassigned | V08 |
| R09.09 | Handle attendance and leave calendars through explicit rules | tested | Go TestLeapYearDays, TestAttendanceDatesLeave, TestDayThirtyOneIsNotDropped, TestCalendarYearDaysWorked | — | — | V07 |
| R09.10 | Handle arrears, adjustments and prorations through explicit rules | partial | Arrears excluded from ESI wages and from the month in restructuring (compliance/exported.go:49, restructure.go:18-31); proration via days payable | Arrears allocation to earning periods | unassigned | V08 |
| R09.11 | Handle deductions, negative corrections and period boundaries | partial | Deduction limits (deductions_fines family); Go TestECRRefundAndPayrollDifference, TestECRStraddleMonth; e2e SC-116; general signed corrections out of scope (CODE_GAP_MATRIX G08) | Negative corrections across periods | unassigned | V08 |
| R09.12 | Handle period transitions | tested | e2e SC-081 (Nov 2025 split), SC-116; Go TestGovDateWiseVersionsStraddleADate | — | — | V07, V14 |
| R09.13 | Never infer that payment occurred because a wage amount was computed | implemented unverified | payment_date is an input field (workforce/types.go:151) and is not derived | Explicit test | F | V07 |

### R10

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R10.01 | Run statutory, technical, logical, arithmetic, data-quality, privacy/security and workflow validation at their stages | partial | 289 rules across 30 families (backend/compliance/rules/catalogue.v1.json); upload validation; workflow gates | Validation runs are not stored server-side (GAPS PG-12 note); no privacy/security family in the report | unassigned | V01-V14 |
| R10.02 | Mandatory checks stay in the core workflow and do not disappear when advisory is not purchased | partial | Advisory gate keeps checks reachable (Go TestAdvisoryTierGateAndLabel; vitest RUN10). But plan tiers withhold statutory checks: Basic 87 rules (PF, ESI, register completeness), Premium 86 (minimum wages, bonus, maternity, leave), Platinum 3; Free answers 402 for them (e2e SC-061, SC-064) | Decide which statutory checks are mandatory for every plan; move them to Free | Owner decision (advisory scope) | V10, V11 |
| R10.03 | Reports show which checks ran, which could not, why, and affected outputs | tested | ValidationReport checks_run, unchecked, locked_by_tier (workforce/types.go:493-501); e2e SC-064; vitest v2-rules 'register blocks and not-checked rules' | — | — | V01-V14 |
| R10.04 | Advisory conclusions are sourced and scoped and never sell a guarantee | tested | Go TestAdvisoryTierGateAndLabel; vitest RUN10 'labelled not legal advice' | — | — | V10 |
| R10.05 | Mandatory blockers resolve only through corrected evidence or approved rule change, not a commercial override | implemented unverified | Missing facts block items (e2e PJ-02); scope exclusions need evidence (vitest CL-SCOPE-04); no override path found | Negative test that payment or plan cannot clear a blocker | G | V10 |

### R11

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R11.01 | Anomaly report: actionable findings with severity, affected records and outputs, source location, expected vs actual, calculation evidence, rule/policy versions and owner | partial | Finding fields (workforce/types.go:468-491); insights anomalies (vitest CL-INS-02; Go TestHAnomaliesComputed) | Owner, status, calculation evidence and policy/mapping versions missing (see AR rows) | unassigned | Anomaly contract |
| R11.02 | Filters and summaries without concealing row-level details | tested | vitest v2-validate-bundles 'grouped findings with observed/expected', v2-rules 'bucket filter'; Go TestRuleReportReconciles | — | — | Anomaly contract |
| R11.03 | Distinguish extraction errors, mapping errors, missing evidence, legal uncertainty and calculation defects | partial | Rule families and exception_bucket in rules catalogue | Explicit defect-class field on each finding | unassigned | Anomaly contract |
| R11.04 | Missing information becomes specific requests naming field/document, entity/site, employee/population, period, reason, recipient and due date | tested | platform/info_requests.go:369-441; Go TestInfoRequestCreatesNewDatasetVersion; vitest RUN09; e2e PR-14 | Recipient must be a member (in-app only) | — | V10 |
| R11.05 | Secure collection with access control, reminders and progress tracking | partial | In-app assignee, progress 'n of m values supplied' (info_requests.go:537-538); in-app SLA chasers (vitest CL-TASK-03) | Email/WhatsApp chasers built in outbox mode only | N (sending needs owner provider) | V10 |
| R11.06 | Requests move through prepared, authorised/sent, answered, validated and resolved states | partial | Implemented: open -> answered -> accepted \| rejected (platform/info_requests.go:11-12, 537, 600) | Add prepared (draft) and authorised/sent states and a distinct validated state | unassigned | V10 |
| R11.07 | Avoid duplicate requests | tested | duplicate_request 409 (info_requests.go:426-428); Go TestInfoRequestCreatesNewDatasetVersion (review_approvals_test.go:339) | — | — | V10 |
| R11.08 | Avoid unnecessary disclosure in requests | implemented unverified | Request items limited to chosen fields and employees (info_requests.go:420-441) | Test that the assignee sees only the requested fields | G | V10, V12 |
| R11.09 | Sending requests or reminders requires user/workspace authorisation | partial | collection.write capability (route); external sending not built (outbox) | Authorisation step before external send | N | V10 |

### R12

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R12.01 | Preparer review, independent checking and authorised client approval of a specific immutable snapshot | tested | platform/approvals.go:8-19, 509-566; Go TestApprovalMakerCheckerAndExactVersion; vitest RUN12; e2e PR-14 | — | — | V10 |
| R12.02 | Approval shows source completeness, anomalies, unresolved warnings, applicability decisions and the intended output set | partial | Review subject shows dataset, source hash, items and missing facts (approvals.go:502-505, 669) | Anomalies, open warnings and applicability decisions on the approval screen | unassigned | V10 |
| R12.03 | Approval records actor, authority, time, scope, version and comments | tested | Decision with note and expected_version_hash (approvals.go:511-513); Go TestApprovalMakerCheckerAndExactVersion | — | — | V10 |
| R12.04 | Material changes to facts, mappings, classifications, rules, templates, language or output scope invalidate or explicitly supersede approvals and require revalidation | partial | An approval goes stale only when the approved artefact's own hash changes (approvals.go:279-305). A fact, mapping, classification or rule change produces a new bundle; the old bundle's approval stays 'approved' and is not flagged superseded | Dependency tracking from approvals to dataset/mapping/classification/rule versions with supersede flag | unassigned | V10, V14 |
| R12.05 | Silence is not approval (nor download, email open or payment) | tested | Go TestRequireApprovalBeforeDownload; legacy TestReviewRequiredNoReadOrDownloadAutoAccepts | Approval-before-download is off by default (approvals.go:17-19) | Owner decision (approval authority) | V10 |
| R12.06 | Client approval does not prove legal sufficiency, certification or authorise filing | tested | platform/delivery.go:28; filing is a separate status with reference (e2e SC-111) | — | — | V10 |
| R12.07 | Permitted warning acknowledgements are defined; non-waivable blockers remain blockers | partial | Anomaly acknowledgement (POST /insights/anomalies/{id}/ack; vitest CL-INS-02); missing facts keep items blocked | Policy of which findings may be acknowledged at approval, with authority | unassigned | V10 |
| R12.08 | Delivery requires an approval of the current version | tested | Go TestDeliveryLinksExpiryRevokeReceipts (approval_required 409); vitest RUN15 'an unapproved bundle cannot be shared' | — | — | V10 |

### R13

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R13.01 | Generate exact statutory formats | partial | 701 library formats rendered from source workbooks (library/catalogue.*.json; e2e SC-M1); none qualified against an approved specimen (GAPS B-07, CODE_GAP_MATRIX G19); 94 formats with no bound column (PG-17) | Specimen comparison and legal qualification; re-extract unbound columns | D, R; Owner (legal review) | V09 |
| R13.02 | Generate client formats and explicitly labelled hybrid formats | partial | Org-scoped builder layouts (Go TestGovOrgScopedLayoutVisibleToThatOrgOnly; e2e PR-17 'client format') | No 'hybrid' label distinguishing client/hybrid from statutory outputs | D | V09 |
| R13.03 | Statutory fidelity: field order, legal headings, language, table structure, page size, continuation, totals, signatures/attestations, instructions | partial | Go TestPagePlanning, TestPerEmployeeHeader, TestFormModeCards, TestPosterIsA3, TestLargePaginationFixture; footer_lines carry attestations | No reference-specimen visual comparison | D; Owner (legal review) | V09 |
| R13.04 | Client modifications never silently alter an approved statutory template | tested | Edit-published creates a new version (POST /gov/layouts/{id}/edit-published); Go TestOverrideReplacesOnAClone, TestGovReleaseSeparationPublishRollback | — | — | V09, V14 |
| R13.05 | English and verified regional-language/bilingual templates | partial | All 701 register formats are language 'en'; notices in English, Hindi and Kannada (e2e SC-133, SC-134); bilingual Form T blocked (GAPS B-01) | Regional and bilingual register templates with verified translations | unassigned | V09 |
| R13.06 | Tested fonts, Unicode handling and text search | tested | Go TestScriptFonts, TestKannadaPresentAsText, TestPaginationKannadaFixtures; e2e SC-055 | — | — | V09 |
| R13.07 | Required language and bilingual/separate permission come from verified scope | absent | No required-language attribute drives output selection | Language requirement per jurisdiction/document | unassigned | V01, V09 |
| R13.08 | A translated label is not by itself a legally verified translation | partial | Notices show verbatim-text status per language (vitest v2-notices) | Same status for register labels | unassigned | V09 |
| R13.09 | Builder supports versioned layouts, fields, computed values, optional sections, pagination and formatting | tested | Go TestGovValidationRunsTestsThroughRenderer, TestGovDateWiseVersionsStraddleADate; vitest v2-governance; e2e PR-17 | — | — | V09, V14 |
| R13.10 | Unpublished or untested templates cannot masquerade as statutory-ready | partial | Draft watermark (Go TestHTMLEscapingCSPAndWatermark); builder formats without bindings blocked (Go TestGovNoDataBindingsBlocksAndReplacementFixesIt); library items with no bound column still report done (PG-17) | Renderer to report unbound-column items as blocked | D | V09 |
| R13.11 | No claim of e-filing, digital-signature validity or regulator acceptance from PDF generation | tested | platform/delivery.go:28; returns 'not filed' note (vitest v2-ia returns); e2e SC-117 | — | — | V10 |

### R14

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R14.01 | Final preview matches the generated PDF | implemented unverified | Run preview opens the generated item PDF itself (platform/bundles.go:668; e2e SC-100); builder preview is a separate render path (POST /gov/layouts/{id}/preview) | Test that preview bytes/hash equal the ZIP member and that builder preview equals published output | unassigned | V09 |
| R14.02 | Excel where suitable, with editable vs protected content defined and no claim it replaces the official format | partial | XLSX per item in the ZIP (platform/bundles.go:492; e2e SC-099); fact views export.xlsx | No sheet protection or editable/protected definition (no sheetProtection in backend/statutory) | unassigned | V09 |
| R14.03 | ZIP exports have a document manifest, human-readable filenames, scope and version references | tested | e2e SC-099 (README.txt, index.csv with every item and hash, Location/ACT/period/Form paths); legacy Go TestOutputBundleContainsExactArtifactsAndChecksums | — | — | V09 |
| R14.04 | Secure, recipient-verified mail or access links under approved sharing permissions | partial | Link token shown once, approval required (platform/delivery.go:156-244; vitest RUN15) | No email; recipient not verified (anyone holding the link) | N (email provider); Owner | V10, V12 |
| R14.05 | Expiry, revocation, download authorisation and access audit | tested | Go TestDeliveryLinksExpiryRevokeReceipts; vitest RUN15 receipts | — | — | V12 |
| R14.06 | Redaction where appropriate | absent | No redaction on delivered outputs | Redacted delivery variants that remove content | unassigned | V12 |
| R14.07 | Delivery failure is visible and recoverable without duplicate billing or broadened recipients | partial | Generation failure refunds credits (Go TestCreditRefundWhenArchiveFails); ops retry (Go TestOpsCancelRetryPermissionsAndBlockers) | No send path, so no delivery-failure handling yet | N | V13 |
| R14.08 | Never mark a return filed because a PDF was downloaded or emailed | tested | e2e SC-111, SC-120; vitest v2-ia 'acknowledged needs a reference' | — | — | V10 |

### R15

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R15.01 | Retain source snapshots, fact versions, approvals, documents, superseded versions and delivery evidence | partial | Datasets and versions (ParentID), approvals history, bundles, locks, receipts in the JSON FileStore | Original sources not retained; production storage (G25/G27) | unassigned (tracker §4 phase 3, no workstream) | V12 |
| R15.02 | Configurable retention and legal-hold rules | tested | Go TestRetentionDryRunHoldAndSweep, TestPrivacyDeleteHoldAndLegalHold (platform/admin_privacy.go:5-19) | Retention can delete registers inside statutory retention periods | Owner decision (retention) | V12 |
| R15.03 | Search by authorised company, client, establishment/site, document, period and status | partial | Repository filters by location and period (platform/evidence.go:768, 905); vitest REP01 | Search across companies/clients and by document and status | unassigned | V11 |
| R15.04 | Inspection packs disclose scope, included versions, missing documents and unresolved exceptions | partial | ZIP README/index with hashes (e2e SC-099); missing facts per item (e2e SC-100); notices gaps (vitest v2-notices) | Unresolved validation exceptions not included in the pack | unassigned | V09 |
| R15.05 | MySpace ownership and personal versus shared visibility are defined | partial | Conversation per user, isolated (Go TestMySpaceConversationIsolatedAcrossUsersAndOrgs; e2e SC-164) | No shared visibility model | unassigned | V11 |
| R15.06 | MySpace saved views and sharing | partial | Saved bundle presets in progress (platform/bundle_quick.go, store_quick.go) | Saved views and sharing of views | Q (presets); sharing unassigned | V11 |
| R15.07 | Reminders need verified obligations/deadlines, time zones, completion evidence and amendment handling | partial | Returns calendar with sourced due dates (Go TestReturnsCalendarDueDates; e2e PR-08); filing evidence (e2e SC-111); calendar timezone (platform/alerts_calendar.go:468, alerts_rules.go:27) | Amendment handling of deadlines; calendar workstream in progress | N | V10 |
| R15.08 | Repository access and retention after subscription changes are stated and enforced | partial | repository.read is not plan-gated; downloads of uncharged bundles fall back to the trial cap (e2e SC-102); charged bundles stay free | Stated post-cancellation terms | Owner decision (post-cancellation access) | V11 |

### R16

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R16.01 | Screen, field, layout and conditional-visibility schemas are configurable and versioned | partial | Gov config (POST /gov/config; Go TestGovConfigLabelsSchemaAndPublication) | Conditional visibility rules not configurable | D | V11 |
| R16.02 | Safe bindings to approved APIs | tested | Go TestGovFieldsAreValidBindings, TestGovBuilderRejectsCodeAndInvalidBindings | — | — | V11 |
| R16.03 | Role-scoped actions, preview, independent review and rollback | tested | Go TestGovReleaseSeparationPublishRollback; vitest v2-governance | — | — | V11, V14 |
| R16.04 | Server-side validation and authorisation regardless of shown controls | tested | Go TestEveryRouteDeclaresCapability; e2e SC-147 | — | — | V11 |
| R16.05 | Unsupported execution capabilities need reviewed engineering, not unrestricted scripts | tested | Go TestGovBuilderRejectsCodeAndInvalidBindings, TestASTRejections, TestRegisterLayoutStrictJSONRejectsDataAndExecutableProperties | — | — | V11 |
| R16.06 | Authorised users configure CMS pages | tested | Go TestContentSanitisationVersioningRollback; vitest ADM01 | — | — | V11 |
| R16.07 | Authorised users configure product labels | tested | vitest 'applies published label overrides and falls back' | — | — | V11 |
| R16.08 | Authorised users configure pricing and entitlements | tested | Go TestPricingValidationVersioningAndNewCheckoutsOnly; vitest ADM02 | — | — | V11 |
| R16.09 | Authorised users configure workflows | partial | Review settings (PUT /review/settings), task SLA policy (vitest CL-TASK-03) | No workflow configuration | unassigned | V11 |
| R16.10 | Authorised users configure client templates and register/layout builders | tested | e2e SC-302..305, PR-17 | — | — | V11 |
| R16.11 | Authorised users configure rules through an appropriate interface | tested | vitest 'proposes a sourced rule version'; Go TestGovRulesLayeredOverrideAndSandboxDiff | — | — | V14 |
| R16.12 | Labels vary without changing canonical field identity or legal meaning | tested | Go TestGovConfigLabelsSchemaAndPublication | — | — | V11 |
| R16.13 | CMS or pricing editors never gain legal-rule publication powers | tested | platform/roles.go:182-227; Go TestAdminRoleRouteMatrix, TestGovRolesAndPlatformOnly | — | — | V11 |
| R16.14 | Rules and templates follow draft, sandbox, tests, maker-checker, scheduled publication and supersession/withdrawal | partial | Draft/sandbox/maker-checker/publish/rollback tested (Go TestGovReleaseSeparationPublishRollback; e2e PR-17). Publication takes effect at once with an effective_from date (platform/gov_releases.go:469-529) | Deferred (scheduled) publication job and explicit withdrawal state | D | V14 |
| R16.15 | Different authorised actors for creation and checking | tested | Go TestGovReleaseSeparationPublishRollback; vitest 'tells the maker they cannot review' | — | — | V14 |
| R16.16 | Capture source evidence, change reason, effective interval, affected scope and regression results | tested | platform/gov_rules.go:209-219 (source_required, reason); sandbox runs; release impact (gov_releases.go:190); Go TestGovRulesLayeredOverrideAndSandboxDiff | — | — | V14 |
| R16.17 | Safe rollback and impact analysis | tested | rollback-preview, publish-preview; Go TestGovBackdatedPublishWarnsOverLockedPacks, TestGovReleaseSeparationPublishRollback | — | — | V14 |
| R16.18 | Notifications on publication | absent | No notification on publish or rollback (platform/gov_releases.go) | Notify affected orgs/authors on publish | unassigned | V14 |
| R16.19 | No deletion of publication history; no mutation of historical approved outputs | tested | Publications list; Go TestGovDateWiseVersionsStraddleADate, TestHLockAsFinalImmutable | — | — | V14 |

### R17

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R17.01 | Assess DPDP, GDPR and other obligations against the actual operating model and data flows | absent | No assessment document in docs/ | Data-flow map and DPDP assessment | unassigned (owner) | V12 |
| R17.02 | Define lawful basis, notices, minimisation, retention/deletion, rights handling, processor contracts and cross-border safeguards | partial | Retention, deletion with 7-day hold, export, legal hold (Go TestPrivacyExportZipContents, TestPrivacyDeleteHoldAndLegalHold); Aadhaar/bank masked at input (Go TestUnmaskedIdentifiersRejected) | Lawful basis, privacy notice, rights requests from data principals, processor contracts, cross-border | unassigned (owner) | V12 |
| R17.03 | MFA appropriate to roles | absent | Password + lockout only (platform/auth.go); TRACKER §5 OTP/MFA provider; SCENARIO_MATRIX SC-014 blocked | MFA for admins, approvers and platform roles | Owner (provider) + unassigned (tracker §4 phase 3, no workstream) | V11, V12 |
| R17.04 | Secure sessions | tested | Go TestAuthRegisterLoginLogoutMe, TestLoginRateLimit, TestCSRFRequired, TestLockoutKeyedByEmailAndIP; e2e SC-005..010 | Absolute 12 h TTL only (platform/auth.go:27); idle timeout absent; registration enumeration and rate limit open (PG-08) | unassigned (tracker §4 phase 3, no workstream) | V12 |
| R17.05 | Encrypted transport | implemented unverified | Server binds loopback by default (Go TestListenAddressDefaultsToLoopbackAndGuardsPublicBinding); TLS/HSTS left to deployment, no HSTS header in code | Hosting decision with TLS and HSTS | Owner (hosting) + unassigned (tracker §4 phase 3, no workstream) | V12 |
| R17.06 | Encrypted storage at rest | absent | JSON FileStore without encryption (CODE_GAP_MATRIX G25) | PostgreSQL/volume encryption | unassigned (tracker §4 phase 3, no workstream) | V12 |
| R17.07 | Scoped credentials and secrets protection | implemented unverified | Gateway secrets via environment (GAPS PG-13); no secret scan run | gitleaks in CI | unassigned (tracker §4 phase 3, no workstream) | V12 |
| R17.08 | Tenant isolation | tested | e2e SC-160..166, PR-07; Go TestHTenancyIsolation, TestEntitiesCRUDHistoryAndIsolation, TestRazorpayCheckoutSignatureAndOrgIsolation | — | — | V12 |
| R17.09 | Audited privileges | tested | Go TestAuditChainTamperDetectionAndNoBodies, TestSupportGrantScopeExpiryAttribution | — | — | V12 |
| R17.10 | Secure uploads | tested | e2e SC-049..051; Go TestHEvidenceUploadSafety, TestXLSXAmplificationBounded | — | — | V03, V12 |
| R17.11 | Vulnerability management | absent | No scans run (TRACKER §4) | gosec, govulncheck, npm audit, ZAP | unassigned (tracker §4 phase 3, no workstream) | V12 |
| R17.12 | Tested incident handling | absent | No incident procedure or drill | Incident runbook and tabletop test | unassigned | V12, V13 |
| R17.13 | Document AI-provider data use and retention; no training or cross-client learning without authorisation | partial | No AI provider in use (platform/mapping_v2.go:13); synonym sharing beyond an org needs submit-for-review | Written AI data-use policy before any provider is enabled | unassigned (owner) | V12 |
| R17.14 | Restore tests prove data and tenant boundaries stay intact | absent | No backup/restore procedure or test | Backup and restore drill | unassigned (tracker §4 phase 3, no workstream) | V12, V13 |

### R18

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| R18.01 | Support 30,000 to 200,000 registers per month with evidence-based capacity planning | absent | No load test; FileStore slows with volume (GAPS PG-21: 10,000-location upload exceeded 120 s); Go TestValidateLatencyBudget covers 1,000 employees only | Load model and tests at both targets | unassigned (tracker §4 phase 3, no workstream) | V13 |
| R18.02 | Record pages, workers, input size, OCR share, languages, templates, complexity and peaks | absent | Not recorded | Workload model | unassigned (tracker §4 phase 3, no workstream) | V13 |
| R18.03 | Establish latency, queue age, throughput, error rate, availability, RPO and RTO objectives before acceptance testing | partial | Latency budgets set (docs/project/ENGINEERING_STANDARDS.md §4) | Queue age, throughput, error rate, availability, RPO, RTO | Owner decision (service objectives) | V13 |
| R18.04 | Durable queues | partial | Bundle jobs run in process; a restart marks them failed (platform/bundles.go:385-396); onboarding imports survive restart (Go TestOnboardingImportJobsSurviveARestart) | Persistent job queue | unassigned (tracker §4 phase 3, no workstream) | V13 |
| R18.05 | Bounded retries | partial | Manual ops retry of failed items (Go TestOpsCancelRetryPermissionsAndBlockers) | Automatic bounded retry with backoff | unassigned (tracker §4 phase 3, no workstream) | V13 |
| R18.06 | Cancellation | tested | Go TestOpsCancelRetryPermissionsAndBlockers; vitest ADM05 | — | — | V13 |
| R18.07 | Resumability | absent | Interrupted bundles must be created again (platform/bundles.go:393) | Resume from last completed item | unassigned (tracker §4 phase 3, no workstream) | V13 |
| R18.08 | Idempotency and duplicate prevention | tested | e2e SC-173, SC-223; Go TestLocationUploadIsIdempotentUpsertByCode, TestCreditsPlanReserveDeductReleaseRefundAndNoDoubleCharge | — | — | V13 |
| R18.09 | Tenant fairness | tested | 3 active bundles per org (platform/bundles.go:271, 365); e2e SC-104; Go TestActiveBundleCapAndPreviewSemaphore, TestNoticePackPerOrgCap | — | — | V13 |
| R18.10 | Observe extraction, computation, rendering, delivery, storage and billing separately | partial | Admin operations view of bundle, notice and return queues (platform/admin_ops.go:318-330) | Metrics and telemetry per stage | unassigned (tracker §4 phase 3, no workstream) | V13 |
| R18.11 | Logs and telemetry avoid unnecessary payroll or identity data | partial | Audit log stores no bodies (Go TestAuditChainTamperDetectionAndNoBodies) | Review of application logs | unassigned (tracker §4 phase 3, no workstream) | V12 |
| R18.12 | Monitoring and support expose actionable failures, not successful shells around failed processing | partial | Item error reasons and ops blockers (vitest ADM05); failed bundle status | Alerting; SC-105 and SC-290/291 resilience tests planned | G | V13 |

### Journeys

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| J1 | Single-location company: plan, scope onboarding, familiar workbook, reused mappings, missing information, approval, exact PDF | partial | Segments tested: e2e PR-01..06, SC-221 (TEST MODE purchase), SC-303 (reused mapping), PR-14 (request, approval, delivery), PJ-01 | No single end-to-end test across all steps; payments TEST MODE; 'exact' PDF not qualified (B-07) | G; Owner (PG-13, B-07) | V10, V11 |
| J2 | Group administrator: multiple legal entities and locations with different applicability, language and approval requirements without mixing facts or entitlements | partial | Entities and context (Go TestEntitiesCRUDHistoryAndIsolation, TestWorkContextPersistsAndScopesLists); per-location applicability (e2e SC-M1) | No per-entity language or approval requirements; entitlements are org-wide | unassigned | V10, V11 |
| J3 | Consultant: multiple clients' periods, delegated review, evidence requests, delivery, client boundaries intact | partial | e2e PR-13; Go TestConsultantClientGateAndPortfolio | Clients share the consultant org's mapping templates, synonyms, classifications and approvers; no two-client similar-identifier test | unassigned | V10, V11 |
| J4 | Contractor: client-site outputs and audience-specific masked views with correct employer/site relationships and required disclosures | partial | Contracts and assignments, masked audience JSON (Go TestContractAssignmentsScopingAndAudience; vitest CTR01/CTR02); CLRA per site (Go TestCLRARegistersPerContractorAtOneSite) | No principal-employer audience login or masked output documents; CLRA per contractor pending (PG-14) | unassigned | V10, V11 |
| J5 | Karma staff: managed-service case, escalate unknown classifications, obtain client approval, retain evidence trail | partial | e2e PR-16; Go TestServiceRequestCaseLifecycleUnderGrant; vitest KAR01/KAR02 | No escalation type for unknown classification; client approval inside a case not linked | C | V10, V11 |
| J6 | Rule/template administrator: research, sandbox, independent approval, effective-dated publication, historical impact | partial | e2e PR-17; Go TestGovReleaseSeparationPublishRollback, TestGovDateWiseVersionsStraddleADate, TestGovBackdatedPublishWarnsOverLockedPacks | Scheduled publication and publication notifications absent | D | V10, V11 |
| J7 | Auditor retrieves period-specific inspection pack with exact versions and visible gaps; privacy admin applies retention/rights without destroying held records | partial | e2e SC-149 (auditor read-only), SC-099/SC-100 (pack manifest, missing facts); Go TestPrivacyDeleteHoldAndLegalHold, TestRetentionDryRunHoldAndSweep | Pack omits unresolved exceptions; data-principal rights requests absent | unassigned | V10, V11 |

### Validation families

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| V01 | Statutory and jurisdiction validation: PIN-alone proof, retained source per decision, both sides of thresholds, no silent fallback, 36-jurisdiction inventory | partial | Boundaries tested (R09.06); unsupported fails clearly (R01.08); legacy PIN test only (R03.08); inventory 35/36 (R01.03) | See R01, R03, R09 rows | P, R | V01 |
| V02 | Company policy and remuneration classification: policy version/scope, identical labels with different treatment, unknown on missing evidence | partial | R08 rows | Effective-dated, evidence-linked classification and unknown state | unassigned | V02 |
| V03 | Source ingestion: each input type tested independently; type vs extension, size, password, encoding; reconciliation; hostile content; API behaviour | partial | CSV/XLSX and hostile content tested (R05.01, R05.02, R05.20) | XLS, DOCX, HTML, PDF, scans, handwriting, API, password files absent | unassigned | V03 |
| V04 | Extraction and evidence: OCR fixtures, per-value location, confidence separate from value, correction lineage | absent | No OCR or per-value confidence | Whole family | unassigned | V04 |
| V05 | Schema and data quality: types, leading zeros, locale ambiguity, seven absence states, duplicates, referential integrity | partial | Typed upload validation (e2e SC-042..048); blank vs zero tested (R07.06) | NA, withheld, unverified, absent-vs-blank not modelled (R07.05-R07.09) | unassigned | V05 |
| V06 | Mapping and canonical model: precedence, scope, reproducibility, lineage, transfers, rehire, conflicts | partial | Precedence tested (R06.01); org scope only (R06.06, R06.08) | Client-scoped mapping; transfers (R07.14) | unassigned | V06 |
| V07 | Logical and temporal validation: date sequences, calendars, payment not inferred, anomaly warnings vs deterministic checks | partial | logical_dates and attendance families; Go TestLeapYearDays; cross_period_anomaly (premium) | Payment-inference test (R09.13); cross-period anomalies are plan-gated | F | V07 |
| V08 | Arithmetic: independent oracle, decimal-safe, boundaries, rounding stage, reconciliation, calculation trace, reproducibility | partial | Hand-worked oracles (Go TestHScoreHandWorked, TestOriginalPythonParity; e2e SC-17x hand-worked amounts); reproducible fixtures | No calculation trace (R09.08) | unassigned | V08 |
| V09 | Rendering: specimen comparison, languages, preview equals PDF, Excel fidelity, labelled client formats, ZIP manifest | partial | Fonts and ZIP manifest tested (R13.06, R14.03) | Specimen comparison, bilingual, preview equality (R13.01, R13.05, R14.01) | D; unassigned | V09 |
| V10 | Workflow and approval: gates not skippable, snapshot approval, maker-checker, material change invalidation, request recipients, filing separate | partial | R12.01, R12.05, R12.08, R14.08 tested | Upstream-change invalidation (R12.04); request states (R11.06) | unassigned | V10 |
| V11 | SaaS and commercial: configuration safety, signup/login/recovery/MFA, payments, entitlements, operating models, permissions, accessibility | partial | Auth, payments, roles, CMS/pricing tested (R02, R04, R16) | Password recovery and MFA blocked (SC-014); accessibility SC-280..284 planned; subscription lifecycle absent | G; Owner | V11 |
| V12 | Privacy and security: DPDP/GDPR assessment, isolation, MFA, encryption, masking removes content, logs/AI prompts, deletion across stores and backups | partial | Isolation, audit, uploads, retention/holds tested (R17.08-R17.10, R15.02) | Assessment, MFA, at-rest encryption, backups, redaction (R17.01, R17.03, R17.06, R14.06) | unassigned (tracker §4 phase 3, no workstream) | V12 |
| V13 | Reliability and capacity: 30k and 200k registers/month, agreed targets, bursts, restarts, outages, bounded idempotent retries, restore | absent | Only cancellation, idempotency and per-org caps tested (R18.06, R18.08, R18.09) | Load, durability, restore | unassigned (tracker §4 phase 3, no workstream) | V13 |
| V14 | Change governance: impact analysis, maker-checker, scheduled activation, rollback, withdrawn rules, backdated correction workflow | partial | R16.14-R16.19 mostly tested | Scheduled publication, withdrawal state, backdated correction workflow (R07.15) | D; unassigned | V14 |

### Minimum E2E scenarios

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| AC-01 | Supported single-location client produces an approved exact-format PDF from its own template with provenance and archive retrieval | partial | e2e PR-15 (own file mapping), PR-14 (approval, delivery), SC-099 (archive with hashes) | One combined scenario; legal qualification of the format (B-07) | G; Owner | — |
| AC-02 | Multi-location group with different jurisdictions, language templates and approval scopes, each correct and isolated | partial | Jurisdictions per location (e2e SC-M1, SC-097) | Language templates and per-entity approval scopes absent | unassigned | — |
| AC-03 | Consultant with two clients with similar identifiers: no mapping, data, approval or output crosses clients | partial | Cross-org isolation (e2e SC-160..166); consultant client gate (Go TestConsultantClientGateAndPortfolio) | Org-wide mappings/classifications inside a consultant org; scenario not tested | unassigned | — |
| AC-04 | Contractor produces internal and client-site views with correct masking and statutory disclosures | partial | Masked audience JSON (Go TestContractAssignmentsScopingAndAudience) | Masked output documents and disclosure test | unassigned | — |
| AC-05 | Handwritten ambiguous amount blocks computation until verified; correction traced to the original image | absent | No handwriting intake | Whole scenario | unassigned | — |
| AC-06 | Missing mandatory cell stays missing and explicit zero stays zero through all transformations and outputs | tested | e2e SC-056, PJ-02; Go TestBlankVersusZero, TestMissingFactsBlankStaysBlank, TestECRMissingFactsWithheldNeverZero | — | — | — |
| AC-07 | Allowance label unchanged but policy/legal evidence changes; classification follows evidence and effective date | absent | Classification is not effective-dated (R08.01) | Effective-dated classification and test | unassigned | — |
| AC-08 | Unknown jurisdiction rule, unverified appropriate government or missing policy gives blocked/unknown, not pass | partial | Not checked / insufficient evidence (e2e SC-065; platform/scope.go:306-333) | Unverified appropriate government defaults to State (scope.go:178-181); missing policy falls back to engine default | P; unassigned | — |
| AC-09 | Approved snapshot changed: approvals invalidated, old documents intact, new version revalidated | partial | Artefact-level staleness (vitest RUN12 'a stale approval is flagged'; Go TestApprovalMakerCheckerAndExactVersion); locks immutable | Upstream change does not flag the old approval (R12.04) | unassigned | — |
| AC-10 | Rule update tested, independently approved, effective-dated and rolled back without corrupting historical reproducibility | tested | Go TestGovReleaseSeparationPublishRollback, TestGovDateWiseVersionsStraddleADate, TestGovBackdatedPublishWarnsOverLockedPacks; e2e PR-17 | — | — | — |
| AC-11 | Paid advisory absent: all mandatory correctness, privacy and security checks still run | partial | Go TestAdvisoryTierGateAndLabel; vitest RUN10 | Statutory checks gated by plan tier (R10.02) | Owner decision | — |
| AC-12 | Delivery or generation job fails and retries: no duplicate billing, unauthorised delivery or false completion | partial | Go TestCreditRefundWhenArchiveFails, TestBundleJobProgressZipAndPartialFailure, TestOpsCancelRetryPermissionsAndBlockers | Resilience scenarios SC-105, SC-290/291 planned; no delivery channel | G | — |

### Anomaly report contract

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| AR-1 | Stable finding ID, run ID, family, check id/version, severity, status, detection time | partial | Finding id, check, family, severity (workforce/types.go:468-491) | Run ID, check version, status and timestamp not persisted | unassigned | — |
| AR-2 | Tenant/client, company, establishment, period, employee identifiers and affected output scope, minimised | partial | location_id, period, employee; register blocks (vitest v2-rules) | Entity/client and output scope on each finding | unassigned | — |
| AR-3 | Source file identity/checksum and precise sheet/row/column/page/API location with links | partial | Row-level source tag on month records (platform/input.go:1007) | Column/cell location and evidence link | unassigned | — |
| AR-4 | Original value, normalised value, expected condition, observed condition and consequence | partial | observed, expected, message, remedy | Original vs normalised value | unassigned | — |
| AR-5 | Rule/source reference, jurisdiction, legal effective interval, policy, mapping and calculation versions | partial | rule_id, legal_ref, effective_from/to | Policy, mapping and calculation versions | unassigned | — |
| AR-6 | Calculation trace with operands, classifications, formula, intermediates, rounding, expected, actual, difference | absent | Not produced | Calculation trace | unassigned | — |
| AR-7 | Next step, evidence required, responsible person, due date, resolution history and rerun result | partial | remedy/fix_hint; tasks from findings (vitest CL-INS-01, CL-INS-03) | Resolution history and rerun link | unassigned | — |
| AR-8 | Summaries reconcile with details; exports keep blocked records; checks not run listed; a score never hides a critical finding | tested | Go TestRuleReportReconciles; vitest CL-INS-01 'a critical finding is never hidden'; e2e SC-064 | — | — | — |

### Release gates

| ID | Requirement | Status | Evidence | Gap | Owner | V-ref |
|---|---|---|---|---|---|---|
| GATE-A | Baseline: source inventory, current-state assessment, traceability matrix, role/access matrix, legal-coverage status, unresolved decisions | partial | This matrix; docs/handover/CODE_GAP_MATRIX.csv; docs/project/CONTRACTS_ROLES.md; GAPS_AND_BLOCKERS.md | Legal-coverage status per item (R01.04-R01.06); original BRD not accessible (B-05) | R; Owner (B-05) | — |
| GATE-B | Bounded pilot: declared scope, whole journey, mandatory tests, reviewed legal/template evidence, reproducible outputs, no critical blockers | partial | docs/project/PILOT_SLICE.md; e2e PJ-01/PJ-02 | Reviewed legal/template evidence (B-01, B-07) | Owner | — |
| GATE-C | Coverage expansion only with sources, reviewed rules, fixtures and regression evidence; commercial pages match published coverage | partial | Coverage page equals library counts (e2e SC-183) | Reviewed rules and golden fixtures per jurisdiction | R; Owner | — |
| GATE-D | Production scale and operation: capacity, restore/incident, monitoring, controlled publication, authorised delivery, signed release | absent | Phase 3 not started | Whole gate | unassigned (tracker §4 phase 3, no workstream) | — |

## Unassigned gaps ranked by impact

Rows whose owner is unassigned (including phase 3 items without a workstream), ranked by risk to statutory correctness, client isolation and privacy. The full list is every row in the CSV whose `owner_workstream` starts with "unassigned".

| Rank | Rows | Gap | Proposed fix |
|---|---|---|---|
| 1 | R10.02 | Statutory checks (PF, ESI, minimum wages, bonus, maternity, register completeness) sit behind paid tiers; Free answers 402 | Move every check that guards statutory correctness or completeness to the Free tier; keep only advisory and analytics paid (owner decision first). |
| 2 | R06.08 | A consultant's clients share one organisation's mapping templates, synonyms and component classifications | Add the client entity id to templates, synonyms and classifications; filter by active context; test two clients with similar files. |
| 3 | R12.04 | Changing facts, mappings, classifications or rules does not supersede an existing approval | Record the dataset, mapping, classification and rule versions on each approval and flag it superseded when any of them changes. |
| 4 | R08.06 | The engine applies a default classification to components the client has not classified | Treat an unclassified consequential component as unknown: block the dependent result and raise a request. |
| 5 | R05.03-R05.08 | Only CSV and XLSX can be ingested; XLS, DOCX, HTML, PDF, scans and handwriting are absent | Phase intake: XLS conversion and PDF/DOCX text tables first, OCR with confidence and review next; publish the supported-input list meanwhile. |
| 6 | R04.05 | Contractor audience masking is a JSON preview with no principal-employer access or masked documents | Add a principal-employer role and masked output variants that remove (not cover) data, with a disclosure test. |
| 7 | R07.05-R07.09 | Absent, not applicable, withheld, unavailable and unverified are not distinct in facts | Add a per-value state alongside the value in the canonical model, input template and outputs. |
| 8 | R09.08 | No persisted calculation trace (operands, intermediates, rounding stage) | Emit a trace per computed field and attach it to findings and to the item manifest. |
| 9 | R05.11 | Password-protected files fail with a generic error | Detect encrypted OOXML/CFB and answer a named 'password_protected' error with guidance; document that passwords are never collected. |
| 10 | R05.17 | No expected-versus-parsed control totals on the v2 upload | Return parsed row, employee, gross and net totals and compare with totals rows or user-declared totals. |
| 11 | R14.01 | No test that the preview equals the delivered PDF | Assert preview hash equals the ZIP member hash; test builder preview against published output. |
| 12 | R11.06 | Request states lack prepared and authorised/sent | Add draft and authorised states with the authorising user before an assignee sees a request. |
| 13 | R17.01 | No DPDP/GDPR assessment or data-flow map | Write the data-flow map and DPDP assessment for the owner's review. |
| 14 | R13.05 | All register formats are English; no bilingual or regional register | Add the language attribute and the first verified bilingual specimen (Karnataka Form T once B-01 is supplied). |
| 15 | R07.14 | Transfers between sites are not modelled | Add employment-assignment history with effective dates and render per-site periods. |
| 16 | R03.06 | Location and address history is overwritten | Version locations like entities (append-only changes with effective dates). |
| 17 | R12.02 | Approval screen omits anomalies, open warnings and applicability decisions | Show the validation summary and scope decisions of the snapshot on the approval page. |
| 18 | R15.04 | Inspection packs omit unresolved validation exceptions | Add an exceptions file to the ZIP manifest. |
| 19 | R05.18 | The same source file can be uploaded twice as two datasets | Warn on an identical source hash for the same scope. |
| 20 | R16.18 | No notifications when a rule or template is published or rolled back | Notify affected organisations and authors through the notifications centre. |
| 21 | R14.06 | No redaction of delivered outputs | Redacted delivery variants for external recipients. |
| 22 | R06.06 | Mapping scope is organisation only, never client or establishment | Covered by the R06.08 fix plus an optional establishment scope. |
| 23 | R14.02 | Excel exports have no protected/editable definition | Protect statutory columns and label the workbook as a working copy. |
| 24 | R17.12 | No incident procedure or drill | Runbook section and a tabletop exercise. |
| 25 | R12.07 | No policy for which warnings may be acknowledged at approval | Mark each rule acknowledgeable or not and enforce it at approval. |

Phase 3 items that also lack a workstream: at-rest encryption (R17.06), MFA once a provider is approved (R17.03), vulnerability scans (R17.11), backup and restore (R17.14), durable resumable job queue with bounded retries (R18.04, R18.05, R18.07), capacity tests at 30,000 and 200,000 registers a month (R18.01, R18.02), stage telemetry (R18.10), original-source retention (R05.14).

## Owner decisions the BRD requires

The BRD lists these as decisions needing explicit ownership. The table records what the build assumes today; none of these assumptions has owner sign-off.

| Decision | What the product currently assumes | Evidence |
|---|---|---|
| Launch coverage | India only. 432 pre-code formats across 21 states/UTs and the Karma Labour-Code pack (269 formats) with state rules for 35 of 36 jurisdictions (West Bengal missing). Where state Code rules are not final the Central Code format is used and disclosed (D-015). Every location is treated as State sphere until workstream P lands. No format is legally qualified. | library/catalogue.*.json; scope.go:178-181; e2e SC-082; GAPS B-07 |
| Plan prices and billable unit | Four tiers (Free, Basic, Premium, Platinum) with illustrative prices. Price = billable headcount x unit price x months + GST. The billable event is a ZIP or item-PDF download of an uncharged bundle; previews are free; regenerating the same basis is not charged; a failed archive is refunded; notices are never charged; trial = 3 ZIP downloads. Payments run in TEST MODE. | admin_plan_quote.go; plans.go:37-38; e2e SC-102, SC-120, SC-135; PG-13 |
| Advisory service scope | Advisory is a tier-gated report labelled not legal advice, with a request to Karma. Separately, 176 of 289 validation rules (PF, ESI, minimum wages, bonus, maternity, register completeness) need a paid tier. R10 requires mandatory checks on every plan, so this needs a decision. | advisory.go; rules/catalogue.v1.json tiers; e2e SC-061, SC-064 |
| Client approval authority | Any member with approval.decide (reviewer or client approver) in the same organisation may approve, but never the requester; the reviewer may be named. Approval binds the artefact hash. Delivery links need an approval; ZIP download needs one only if the org turns it on (off by default). A consultant's client approver is a consultant-org member; the client has no login of its own. | approvals.go:8-19, 629; roles.go:74-75 |
| Supported input limits | XLSX (values only, no macros) or Monthly CSV, 10 MB per file; evidence files PDF/PNG/JPG/XLSX/DOCX up to 10 MB; 3 active bundle jobs per organisation; bulk location upload tested to 10,000 rows but slow on the file store (PG-21). | datasets.go:147-196; evidence.go:32; bundles.go:271 |
| Retention periods | Per organisation, keep bundles and datasets N months (0 = keep forever, maximum 120); daily sweep with a dry run; legal hold excludes records; org deletion after a 7-day hold. No default tied to statutory record-keeping periods, so a client can set a period shorter than the law requires. | admin_privacy.go:5-40 |
| Post-cancellation access | No cancellation flow. Entitlements lapse at their end date; repository reading is not plan-gated; downloads of bundles that were already charged stay free; new downloads fall back to the trial allowance and then 402. | plans.go:103-118; e2e SC-102 |
| Export permissions | ZIP and PDF need output.read and, for an uncharged bundle, a write-capable role (read-only roles cannot spend the trial); delivery links need delivery.send and an approval; fact exports fact.read; audit export audit.read; organisation data export privacy.manage. | router capabilities; e2e SC-150; Go TestDeliveryLinksExpiryRevokeReceipts |
| Service objectives | Latency budgets set in the engineering standards (for example API read p95 120 ms, 30-register bundle 60 s). Task and managed-service SLAs are configurable. No availability, queue-age, throughput, error-rate, RPO or RTO objective exists. | ENGINEERING_STANDARDS.md §4; vitest CL-TASK-03, KAR01 |
| Legal/reviewer publication process | Compliance author drafts with a named source and verification status; a different compliance checker reviews with sandbox evidence; a third person, the release publisher, publishes with an effective date (default next month). Rollback and backdated-publish warnings exist. No separate legal sign-off step, and nothing is legally certified. | gov_rules.go:209-219; gov_releases.go:463-529; GAPS B-07 |

Other open owner items that affect these rows: Razorpay go-live (PG-13), email/WhatsApp provider for chasers and delivery, OTP/MFA provider and hosting, approved Karnataka Form T specimen (B-01), legal review of outputs (B-07), AI provider approval before any AI-assisted mapping (R06.03), and access to the original BRD/PRD (B-05).

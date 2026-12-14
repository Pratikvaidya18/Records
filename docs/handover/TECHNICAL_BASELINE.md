# Records technical baseline

Snapshot reviewed: 18 October 2026. Audience: the engineer or coding assistant taking over Records. This document is model-neutral and applies equally to each takeover bundle.

## Conclusion and scope

Records contains substantial synthetic-development implementation, but the shipped executable is not the protected production application. The largest gaps are integration and qualification: trusted identity and source admission, PostgreSQL and private storage, protected UI, exact source-driven bilingual Form T output, qualified rules and forms, and durable publication and entitlement workflows.

Do not start by replacing the application or rebuilding every isolated package. First establish the checked-out baseline, identify the existing contracts, and connect one verified vertical workflow without weakening its review and currentness gates.

This document was prepared by reading the packaged source and its documentation. No new application tests, database tests, native renderers, browser acceptance, legal research, deployments, or code changes were performed for this audit. Test results below are attributed to the package's `VERIFICATION.md`, not a fresh execution by the takeover author. All code paths in this document and `CODE_GAP_MATRIX.csv` are relative to the Records repository root.

## Update, 14 December 2026

Everything below this section is the audit of 18 October 2026 and is kept as the historical record. The
running application moved on. Where this section and the October text disagree, this section describes
`main` at `2bef9f2`, which is `2bcae11` plus documentation only. The as-built requirements status is in
[PRODUCT_BRD_PRD.md](PRODUCT_BRD_PRD.md#as-built-application-status--december-2026-v10-handover), and
`CODE_GAP_MATRIX.csv` is the October audit and has not been re-run.

- **Executable and storage.** The API in `backend/` is the application served on staging
  (https://staging.karmamgmt.in/records), with PostgreSQL as the store (`/api/health` reports `"store":"postgres"`).
  Staging is deployed by hand. Local development without a database URL still uses a file store.
- **Modular monolith.** `backend/platform` is the HTTP and composition layer. Pure domain code lives in
  `backend/internal/identity` and `backend/internal/dpdp`, which never import `platform`. Large files were split by
  responsibility without behaviour change. The target module map and the gaps still open are in
  [layer2-modular-plan.md](../architecture/layer2-modular-plan.md). The architecture decision is a modular
  monolith first, then scale readiness (Phase 2), then extraction of only the heavy services, for example a PDF
  render worker. There are no microservices.
- **Persistence.** The platform state is the JSON document `records.platform_document` (`jsonb`, with an optimistic
  revision), and the relational rows of schema `records` (78 tables, forced row-level security on all of them)
  are projected from it in the same transaction. `records.user_session` has a durable `last_seen_at`. Six indexes were
  added in `backend/storage/scale.sql`. After the document split (`a0eef81`), writers take a row lock on the document
  (`SELECT ... FOR UPDATE`), and sessions, work contexts, users and several side stores are in their own tables
  (`storage/docsplit.sql`).
- **Save cost.** `projection_sig.go` fingerprints each tenant's core rows and issued-output rows and writes only a
  section that changed. Without it a save on the staging data (about 10,500 issued outputs) took about 2.1 s and a
  sign-in, which saved three times, about 9 s.
- **Shared limiter state.** Sign-in window, lockout and shared-link limits are stored in `records.rate_limit`
  (Postgres, UNLOGGED, global) through `identity.LimiterStore`, with an in-memory fallback.
- **Artefacts.** Generated PDFs, ZIPs and return files are files under `DataDir` while `RECORDS_OBJECT_STORE` is
  unset. Main has the object store (`backend/internal/objects`: S3, Cloudflare R2, MinIO or a directory) since
  `faf1ac7`. Staging runs `2bcae11` since 13:47 IST on 14 December, with the object storage settings unset.
- **Replicas.** On `9435345`, every process holds the whole document and a second process's save fails with a
  revision conflict. On `2bcae11`, writers take a row lock on the document and sessions, users and several side
  stores are in their own tables; datasets, bundles and returns and some other sections are still in the document,
  and every write still saves the remaining document. Whether two servers may run in production is an operating
  decision that is not recorded here. See [phase2-next.md](../architecture/phase2-next.md).
- **Verification.** The December verification record, with test commands, counts and evidence locations, is in
  [VALIDATION_AND_ACCEPTANCE.md](VALIDATION_AND_ACCEPTANCE.md#staging-verification-record-14-december-2026).

## How to interpret status

- **Complete bounded** means an implemented, specifically limited development capability. It never means complete statutory or production scope.
- **Partial** means a working slice exists but important parts of the requested user journey or operating contract remain absent.
- **Unwired** means implementation or interfaces exist but are not connected to the shipped executable, UI, or durable production service.
- **Blocked** means required inputs, qualified dependencies, pins, approval, or evidence are unavailable. Do not replace a blocker with invented success.
- **Missing** means the audited package does not supply the required capability or adapter.
- **Test files present** is distinct from **tests recorded as run**, and both are distinct from native, browser, operational, and legal acceptance.

The accompanying CSV separates implementation, integration, recorded verification, missing work, next steps, and acceptance evidence for each capability.

## Authoritative baseline documents

Read these first: `README.md`, `STATUS.md`, `DEPENDENCIES.md`, `VERIFICATION.md`, `EXCLUSIONS.md`, `THIRD_PARTY_NOTICES.md`, and `MANIFEST.json`.

Package READMEs retain useful implementation history but can describe older stages. For example, later sections add canonical dataset acceptance to the protected application's earlier route list, and current storage code has site-scoped controls beyond wording in older access notes. Resolve discrepancies against current code and root status. Some historical references point to sibling design projects or evidence directories that are not shipped. Obtain those separately if needed; do not pretend they are available or reconstruct their contents as fact.

## Runtime and architectural boundaries

### Shipped development executable

`backend/main.go` requires `RECORDS_DEVELOPMENT_MODE=synthetic-only` before loading local data or listening. It reads `DATA_DIR/store.json` and serves the legacy handler on `127.0.0.1`. Local client identifiers are development partitions, not authentication. Do not use real employee/client data or expose this service publicly.

The Vue 3, Quasar and Vite frontend is a local development workspace. `frontend/src/EntryApp.vue` supplies `/records`, `/myspace/records`, and workspace previews; these are not authenticated MySpace handoffs. `frontend/src/App.vue` calls the legacy development API and exposes self-entered reviewer labels.

### Separate protected application

`backend/application.go`, `backend/canonical_approval.go`, `backend/repository_bridge.go`, `backend/privacy_fence.go`, and `backend/protected_collection.go` implement a separate injectable application boundary. The normal executable does not instantiate it.

The bounded protected flow supports:

1. GET dataset disclosure with restricted projection.
2. POST exact dataset/findings acceptance with an additional source-owner mandate.
3. POST preparation only after matching accepted data and current source pins.
4. GET exact stored PDF preview with current access/privacy checks and hash/size checks.
5. POST independent artifact review bound by `If-Match` to the exact artifact set.
6. An optional protected, counts-only collection-planning route.

These are synthetic integration slices. Production identity, authoritative registries, admission, privacy leases, object storage and database wiring are not supplied by their tests. The protected handler does not automatically inherit the legacy intake, mapping, history, download, collection-response, catalogue or source-evidence routes. Add required routes deliberately through the protected contracts.

## Intake and mapping

### Implemented capabilities

`backend/parser.go`, `backend/csv_raw.go`, `backend/discovery.go`, `backend/intake.go`, `backend/intake_limits.go`, `backend/formats.go`, and `backend/xlsx_metadata.go` provide bounded CSV/XLSX intake and evidence. Source bytes, raw/literal cell distinctions, physical coordinates, selections and exclusions are retained. Unsupported formulas/macros/encryption/external links and legacy binary XLS are not an invitation to run spreadsheet content or silently convert it.

The guided backend supports explicit `none`, `single`, and reviewed `multi` header modes. Multi-row headers require reviewed composition; unaccounted nonempty cells cannot silently disappear. Wide inputs preserve positional columns and can be reviewed without pretending every source column has a supported canonical meaning.

`backend/profiles.go`, `backend/mapping_proposals.go`, `backend/mapping_templates.go`, `backend/mapping_synonyms.go`, and their HTTP/UI components support conservative proposals, explicit mapping review, reusable immutable profiles, named templates, version history/restore, context-bound client learning and shared suggestions. Every mapping write requires a current batch revision; stale profile/template/dictionary state must produce a reviewable conflict, not an automatic resubmit.

Suggestions remain draft-only. Manual choices and intentional blanks must survive. Client learning is source-field recognition, not legal classification. Generic shared contributions are not reviewed shared rules; the shared-review seam has no production reviewer administration route. AI remains unconfigured.

### Concrete gaps

- `frontend/src/GuidedIntake.vue` still requires a single positive `header_row`; it has no controls for `header_mode`, `header_rows`, or reviewed multi-row composition. Complete this against the existing backend API rather than adding a competing parser.
- Mapping, templates and learning use the legacy JSON store and self-entered development actors. Their protected route, trusted identity and SQL persistence integration is absent.
- A retained unused column is not the same as a governed semantic disposition with an auditable reason. Do not infer that distinction from an empty target.
- Labels and declared context cannot prove business meaning, legal category or all unit changes. Do not activate broad synonym inventories merely because a source claims high confidence.
- A header-only template is not a populated data run. Template saving must not approve processing or generation.

## Source collection and integration

`backend/collection_http.go`, `backend/collection_responses.go`, `backend/collection_source.go`, `backend/internal/collectionplan/`, and `frontend/src/PackInputs.vue` implement synthetic selected-pack planning, blank input/missing-value downloads, and bounded reviewed supplemental values. They do not determine actual legal applicability or a complete legal/workforce denominator. CSV response import is not implemented merely because a missing-value CSV can be downloaded.

`backend/integration/intake.go` provides the pure provider-neutral ingestion reducer: exact scoped streams, full/delta semantics, pagination completeness, revisions, idempotency, crosswalk requirements and tombstone blockers. `backend/source_staging.go` already maps that reducer into real Batch/Table structures, invokes the shared validator, retains original API bytes/provenance/history, and invalidates dependent state for changed sources. This seam is an in-process proof with a test transaction adapter; no live HTTP provider or durable source-stage adapter is shipped.

`backend/internal/establishmentscope/` provides an exact dated synthetic alias resolver and row accounting. It is not a durable canonical identity registry, authentication service, or production CollectionScopeResolver. A trusted adapter must bind every physical source row to reviewed ownership and current scope under the privacy/access fence; unresolved rows must not disappear into a smaller apparently ready population.

`backend/source_evidence.go` and `frontend/src/SourceEvidenceReview.vue` expose optional quarantined-evidence review. The external evidence bridge is not bundled. A saved mapping draft from this path does not admit cached values as actual source facts.

## Computation and numeric policy

`backend/decimal/decimal.go` implements bounded fixed-point parsing and addition. Money uses scale 2; ordinary quantity fields use scale 6. Integer units serialize as decimal strings so JavaScript does not lose precision above its safe integer range. Parsing rejects negative values, grouping, currency symbols, exponents, excess precision and overflow under this specific development policy. No implicit rounding or currency conversion is implemented.

`backend/validate.go` performs data-quality validation and exact aggregation. It checks explicit identities and grain, period/date consistency, mappings, source-format evidence, missing values, duplicated/conflicting facts, overlapping sources and currency coverage. Current monetary source validation supports explicitly declared INR settled money. Missing data is not zero. Repeated monthly payroll in daily rows requires an explicit equality-collapse rule. Float fields retained for legacy/display compatibility are not a license to use floating-point arithmetic as the financial source of truth.

There is already bounded computation in the Form T complete-source pilot (`backend/formt_complete_source.go`): literal and normalization transformations, reviewed attendance codes, basic-plus-DA, daily sums, fourteen earnings components, ten deduction components, gross-minus-deductions and payment reconciliation. Each fact retains witnesses and transform/component lineage. This pilot does not establish general payroll logic, statutory wages or nationwide legal applicability.

`backend/newrulesandbox/` provides a limited typed decimal DAG with deterministic fixtures and synthetic reviewer/publication controls. It supplies no legally adopted PF, ESI, minimum-wage or other rules, approved parameters, production catalog, temporal conflict policy, durable release service or UI.

`backend/wagebridge/` provides an optional minimized proposal/review/apply contract, not a live wage-engine connection. `backend/returns/` provides direct-source return assembly with explicit intervals and a narrow sum operator. Its supplied annual payroll review is illustrative, and statutory publication is denied. Preserve these boundaries when adding real adapters.

## Statutory formats and rendering

### Catalogue and layout editor

`backend/register_layout_catalogue.v1.json`, `backend/register_layouts.go`, `frontend/src/RegisterLayoutBuilder.vue`, and `frontend/src/registerLayoutSchema.js` implement an output-layout metadata editor. The catalogue contains 1,519 source register rows; six metadata starters and 28 canonical target fields are exposed by this bounded application. Headings/columns, type/unit checks, count/sum choices, synthetic preview and immutable local versions exist.

This does not import exact XLSX geometry, merged cells or formulas, translate labels, qualify fonts, approve legal applicability, generate statutory forms or publish layouts. A local `review_requested` state contacts no independent reviewer and retains unqualified/unpublished flags. Global-candidate metadata does not make a layout globally available.

### Form T

Source readiness and complete-source review are implemented through `backend/formt_source_readiness_http.go`, `backend/formt_reviewed_facts.go`, `backend/formt_complete_source.go`, associated providers/catalogues and Vue panels. These are deliberately bounded synthetic workflows with reviewed profiles and retained source evidence.

Source-driven native Form T PDF remains blocked. `backend/internal/formtsourceoutput/worker.go` contains `PENDING_SOURCE_WORKER_FREEZE`; required external worker bundles and pinned dependencies are absent. Setting worker-root/interpreter paths cannot resolve a missing freeze. Preview worker dependencies are also separately supplied. Preserve all pin validation and fail-closed checks.

Exact approved bilingual Form T geometry, language behavior, field placement, pagination and prescribed-form acceptance remain unresolved. Obtain the approved specimen and authorized source/dependency bundle; do not nominate an earlier rejected rendering as a golden output or replace a source failure with illustrative output.

### Separate legacy renderer

`backend/render/` is the earlier experimental Form XVII/data-quality renderer. Its template and fonts are present, and licence notices must remain intact. It is a different path from Form T. Python/openpyxl/PyMuPDF qualification is not complete: `DEPENDENCIES.md` holds PyMuPDF pending approved version, security and licensing review. Do not provision or run the held path until that review is resolved.

## Database and durable artifacts

`backend/storage/` is a separate Go module, referenced by the root module, with pgx repository code and `schema.sql`. Its design includes revision CAS, atomic snapshot/document/review/artifact metadata commits, immutable history, composite ownership keys, forced RLS, transaction-local scope and site-aware access. Constructor privilege checks reject unsafe runtime privileges. These controls exist as code and SQL; native PostgreSQL evidence for this packaged snapshot is absent.

`backend/migrations/001_production_outline.sql` is an older outline, not a substitute for reviewing and applying the storage module's schema and integration requirements. Do not indiscriminately run every SQL file as an ordered production migration.

Required work includes trusted authenticator and ResourceSiteResolver adapters, reviewed schema/migration deployment, constrained runtime role, remote TLS/private access, query bounds, secret handling, backups/restoration and operational monitoring. The executable must explicitly switch through the repository with no silent JSON fallback.

PrivateObjects is an interface. Implement private immutable conditional writes, server-verified length/hash and authenticated byte serving. Blob creation and PostgreSQL commit are not one atomic transaction; define staged-object lifetime and verified orphan reclamation. Preserve original source bytes and correction lineage. Any legacy import requires separate authorized backup, ownership review, count/hash reconciliation and cutover evidence.

Dedicated candidate/acceptance tables and durable cross-process read-set/currentness fencing are not implemented by generic snapshots or existing review events. Decide and test that schema before claiming the intended full publication model.

## Security privacy and commercial integration

`backend/access/` supplies sealed principals, role/action/scope checks, independent review and assurance contracts, plus a signed MySpace handoff verifier. Production identity verification/session establishment, authoritative current memberships and durable replay storage must be integrated. A handoff assertion does not itself issue a principal or grant a role.

`backend/privacy/` and `backend/privacy_fence.go` supply a synthetic policy registry/evaluator and exact historical dependency traversal. Trusted classifiers, grants, policy/evidence authority, real source/derivative inventory and a durable PrivacyLeaseAuthority remain integration requirements. A mutex or a final recheck does not prove cross-process revocation safety. Include source, support, backup, telemetry, AI and egress dependencies in actual inventory rather than declaring them safe by omission.

`backend/commercial/` implements bounded in-memory pricing/order/resource-entitlement behavior with fixture-only catalogs. It has no production HTTP/gateway adapter, approved rate catalog, durable financial/usage persistence, invoicing/tax integration or transactional publication. Payment alone must never confer data authorization or satisfy qualification/review. PDF/XLSX representations of one resource must not become separate charges. Keep free validation/error information outside the final-resource paywall.

## Recommended integration order

1. **Reproduce the baseline.** Confirm repository identity and assets; perform clean approved dependency installation and core tests; document skips and investigate intermittent failures without weakening assertions.
2. **Close intake and canonical semantics.** Complete header-mode UI, source accounting, identity/crosswalk requirements, protected admission and governed mapping/learning persistence. Retain current revision and lineage contracts.
3. **Connect security and durability.** Integrate trusted identity/current scope/privacy with PostgreSQL and private objects; verify isolation, concurrency, rollback, restart and restore using real services in an authorized environment.
4. **Complete accepted data and computation.** Connect the protected dataset acceptance journey; add only explicit versioned calculation contracts with independent expected results, missing-data and numeric boundaries. Reuse existing reducers and arithmetic.
5. **Qualify one complete output.** Resolve approved bilingual specimen and dependency pins; connect exact source facts to rendering and immutable artifact acceptance; prove visual fidelity and content lineage before multiplying templates.
6. **Complete publication and UI.** Add protected history/download/recovery, dedicated immutable acceptance and publication records, and authorized commercial integration. Verify browser behavior and byte-serving authorization, then apply the release gates.

Work on independent items can proceed in parallel, but an unresolved prerequisite cannot be hidden behind a UI success state. Legal qualification and real-data approval are explicit external gates, not facts an engineer can manufacture from catalogue metadata.

## End to end acceptance checkpoints

For every checkpoint, retain the exact test command/environment, source fixture identifier/hash, expected result, actual result, and any skip or unresolved failure.

1. **Source integrity:** original bytes/hashes and coordinates survive import; every physical row has a documented disposition; unsupported content fails safely; schema-only sources cannot generate output.
2. **Mapping:** none/single/multi headers, wide/reordered/blank/duplicate labels and unit drift behave consistently across API/UI; ambiguity remains visible; suggestions require review; conflicts preserve edits; stale references never silently upgrade.
3. **Source integration:** file and API inputs yield equivalent canonical results after equivalent review; duplicates reuse their prior result; tombstones/source changes stale downstream eligibility; transaction failures consume no event or approval.
4. **Canonical identity and population:** exact reviewed crosswalks bind every admitted row; ambiguous/out-of-scope/interval-changing rows block; rejected rows cannot disappear from counts; known uploaded coverage is not presented as full statutory population.
5. **Computation:** verify missing/zero, units, currency/scale, duplicates, overlap, negative/overflow and effective-date boundaries; every output value traces to pinned source facts and transforms; independent expected values cover supported formulas.
6. **Data versus artifact acceptance:** accepted dataset/findings digest is required before preparation; later exact PDF/XLSX acceptance is separate, current and independently authorized; no acknowledgement bypasses a blocker.
7. **Forms:** inspect extracted content and actual rendered pages/workbook; verify bilingual glyphs/shaping, repeated headers, long names, page breaks, totals and exact specimen geometry; unsupported scripts/semantics remain blocked.
8. **Durability:** native PostgreSQL tests prove tenant/client/site isolation, least privilege/RLS, immutability, CAS conflict, atomic rollback, restart persistence, corrections and restoration; private-object tests prove exact hash/length and safe orphan treatment.
9. **Security and privacy:** forged request claims, revoked grants/sessions, stale MFA, self-approval, changed policies/source inventory and transitive restricted dependencies deny effects and disclosure; verify cross-process behavior and byte-serving-time authorization.
10. **Commercial publication:** exact qualified accepted resource, order and scope bind the durable finalization receipt; failed generation does not consume a second unit; retries do not charge twice; refunds/revocations deny future downloads as specified.
11. **UI:** run real API and rendered-browser flows, including authentication, permission denials, blocked generation, races/cancellation, unsaved edits, uncertain writes, history and corrections; inspect responsive and keyboard/accessibility behavior.
12. **Release evidence:** separate software tests from legal/form approval, security review and operational readiness. A skipped native test is not a passing integration; a local synthetic review is not statutory approval or filing acceptance.

## Recorded verification and limits

The following are recorded in the packaged `VERIFICATION.md`:

- Go executable build passed using Go 1.27.2 with `-buildvcs=false`.
- The first full Go suite had one synthetic preview lifecycle failure, `TestReviewRequiredNoReadOrDownloadAutoAccepts`, with `SYNTHETIC_RENDER_FAILED`. The package passed three subsequent runs, and the full suite passed on rerun. No root cause was established and no suppressing source patch was made.
- Nested storage unit tests passed. Native PostgreSQL tests skipped because no test database was configured.
- Earlier broad Go runs invoked legacy synthetic renderer tests. That occurrence does not approve the PyMuPDF dependency; no further held renderer execution was done after the hold was clarified.
- Frontend production build passed with Node 24.19.0 and Vite 7.3.7, retaining a greater-than-500-kB JavaScript chunk warning.
- The initial parallel DOM run was killed with exit 137. A serial cached run reported 360 passing and 104 failing tests. Verification-only stale Vite caches were removed; the final cache-clean serial DOM run passed 464 tests across 22 files, with no application source change between those serial runs.
- npm installation could not complete from offline cache; verification reused dependencies from a byte-identical lockfile snapshot in a disposable directory. Go verification used supplied vendored sources. Clean network-based installations were not tested.
- Live frontend/API suites, external evidence bridge, native Form T output, original-blank-template opt-ins, external privacy-vector regeneration and rendered-browser visual acceptance were not established for this handoff.

Use the safe core commands in `README.md` and exact dependency boundaries in `DEPENDENCIES.md`. Leave native Form T/renderer opt-ins unset until their prerequisites are reviewed. Linux is the development target described by the package; its Unix process-group/module assumptions were not qualified for Windows or macOS. Preserve licences and provenance, and record all new evidence against the actual updated checkout.

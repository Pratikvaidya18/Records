> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Records API ingestion contract v1 (implemented adapter; HTTP wiring proposed)

## Status and boundary

`integration.Apply` and `integration.Decode` are implemented and tested, provider-neutral, in-memory pure functions. No HTTP endpoint is registered by this package. No vendor is connected. There are no outbound requests, arbitrary provider URLs, credentials, OAuth flows, webhooks, security configuration changes, or automatic statutory exports. ComplyMgmt HRMS/payroll or a third-party system can implement this contract in a future authorized connector. Passing these tests demonstrates ingestion integrity, not legal qualification or production readiness.

Input normalization ends at the same `Table` / `Row` JSON shape used by CSV/XLSX imports. It intentionally never constructs `Fact`, `Preview`, or an output artifact. All tables have `approved=false`, explicit daily/monthly grain, suggested identity mappings, no implicit equality collapse and no automatic mapping-profile reuse. Existing mapping approval, `validate(b)`, warning acknowledgment, preview and qualified-output gates remain mandatory. Missing values remain blank, never zero.

## Envelope

- `version`: exactly `records.ingestion.v1`.
- `scope`: explicit `client_id`, `entity_id`, `establishment_id`, `period` (`YYYY-MM`). A stream is all these values plus `connector_id`; do not mix entities, establishments or periods.
- `connector_id`: stable configured source identity, not a URL or vendor connection claim.
- `source_revision`: positive monotonically increasing integer for the complete stream. An adapter must supply an authoritative ordering; do not derive it by guessing from arrival time.
- `event_id`, `idempotency_key`: stable across byte-semantically equivalent retries. Same key/event with changed normalized payload is a conflict. JSON whitespace/key ordering does not matter; arrays and envelope fields do. Changing only an idempotency key under an existing event is a conflict; retry the original envelope.
- `mode`: `full` or `delta`. A new stream requires a full baseline. Delta preserves untouched rows. Full omission of a previously active row is rejected: send an explicit tombstone.
- `snapshot_id`: stable provider snapshot/window identifier.
- `complete`: explicit completeness attestation by the adapter, not proof supplied by the API itself. Only true is eligible.
- `columns`: declared canonical columns per domain. Supported domains: `hrms`, `payroll`, `attendance`, `leave`. `SchemaFingerprint(columns)` calculates `schema_hash`. Unknown fields and schema changes fail closed; review migrations outside this reducer. Adding domains changes schema too, so declare the intended domain schema in the initial baseline.
- `pages`: ordered complete snapshot/window pages. First cursor is empty, each next cursor must equal the following page cursor, no cursor repeats, final next cursor is empty. Missing or dangling pages are rejected. Page accumulation is an upstream staging concern; never call Apply on individual partial pages. A stream revision spans all pages. Contract limits: 8 MiB decoded input and 50,000 records.

Each record includes stable `external_id` (unique within domain and stream), `employee_external_id`, positive row `revision`, exact scope `period`, `domain`, `grain`, `deleted`, and string-valued `values`. Employee/establishment/period values cannot be overridden in `values`; they are injected from the scoped identity resolution and envelope. Fields are restricted to the existing import domain. Payroll components unsupported by that domain must not be silently summed or discarded: extend and qualify the shared domain first.

Row grain is either monthly or daily. Dates and amounts remain text for the existing shared validator, including its date-period, finite nonnegative numeric, days-range, duplicate/overlapping-source and daily-payroll-collapse checks. An accepted envelope is not a validated batch.

## Trusted caller interface

`Apply(prior State, e Envelope, caller CallerScope) (Result, error)`:

- Resolve `CallerScope` on the server from an authorized client/entity/establishment/reporting-period job, never from the posted envelope alone.
- Bind `ConnectorID`, internal establishment name/identity and explicit employee external-to-internal crosswalk in that scope. Unknown employee IDs block; names cannot infer identity.
- Existing employee crosswalk and establishment bindings cannot change silently. A reviewed migration is required. New explicit employee bindings can be added.
- Client isolation in the current development backend is not production authentication. A production endpoint requires real authentication, authorization and tenant-bound connector configuration before live data use.
- The function has no IO. Prior state is unchanged on success or failure, and incoming record maps are copied. Store returned state rather than mutating prior.
- Result includes complete replacement tables, sidecar provenance, payload hash, duplicate flag and blockers. Retain raw envelope bytes/content hash, scope and connector metadata in immutable source storage. Provenance records each table row’s external ID, row revision, source revision, event, snapshot and row hash. State keeps historical accepted row versions, event hashes and idempotency hashes.
- A duplicate retry returns `Duplicate=true` and preserved state, with no new tables. Return the original persisted batch/job result; do not create another batch, rewrite tables, invalidate approved outputs, or rerun billing.
- Tombstones are recorded in state/history and return `TOMBSTONE_REVIEW_REQUIRED` with no tables. They never silently delete a fact. The integrating route must invalidate prior output eligibility and expose the blocker. No tombstone approval/resolution endpoint is implemented. A higher-revision restoration is explicit source evidence, not an inferred deletion approval.
- Stale envelope revisions, stale row revisions and equal-revision/different-content conflicts fail closed. Equal-revision/equal-content rows in a newer event do not duplicate history or rows.

## Required integrating patch (not yet implemented)

Proposed routes, names subject to shared app routing review:

1. `POST /api/v1/clients/{client_id}/entities/{entity_id}/establishments/{establishment_id}/periods/{period}/integration-jobs`
   - Authenticate and authorize the route scope and configured connector.
   - Enforce body/content-type/rate limits; `Decode`, then `Apply` with a trusted crosswalk.
   - Use a durable transaction or compare-and-swap on stream revision. The pure reducer alone does not prevent two callers committing concurrent updates.
   - Atomically persist source envelope, state, provenance, original idempotent response and batch changes. A failed commit must not record the event as consumed.
   - Normal accepted result: create a mapping-required Batch or replace only the same stream's associated input tables. Do not append repeated materializations. Never overwrite unrelated file or connector inputs.
   - Map adapter `Table`/`Row` fields explicitly to existing main-package types (their JSON representation is compatible). Persist entity, establishment, connector and stream links as job metadata because existing Batch only carries client/period. Reject attaching sources from another entity.
   - Changed source revisions clear canonical rows, preview, acknowledgment and output eligibility and increment batch revision, just as file mapping changes do.
   - If blockers exist, persist quarantined source revision and blocker state, invalidate downstream eligibility, and return the blocked job. Do not pass empty Tables as a successful replacement or keep an old preview eligible.
   - Duplicate: return original job/batch response with no mutation.
2. `GET /api/v1/.../integration-jobs/{job_id}`
   - Return scoped job state, source revision, completeness, schema review state, identity issues, tombstone blockers and existing batch link. Do not advertise a live connection when only synthetic fixture tests exist.
3. Existing `/api/batches/{batch_id}/mapping`, validation, preview and output endpoints remain the only downstream route. Preserve their client scoping and output checks; no API-only legal bypass.

Suggested response semantics: 201 staged; 200 exact duplicate; 400 malformed/version/grain/schema declaration; 403 authenticated scope denial; 409 revision/idempotency/schema/identity conflict; 422 incomplete snapshot, unknown IDs, missing tombstones. A stored tombstone-blocked job may return 202 with explicit blocked state, never a completed/validated status. Server error details must not reveal cross-tenant IDs.

## Test evidence

`GOCACHE=<operator-local-path> go test ./...` from backend passes including existing packages. `intake_test.go` covers retries, key/event conflicts, immutable prior state, monotonic revisions and conflicting same revisions, cross-scope/unknown identities, mixed periods, complete cursor chains, full omissions, explicit and unknown tombstones, delta preservation, full baseline requirement, schema drift, strict JSON unknown-field rejection, unknown amounts, all four domains and crosswalk drift. Tests use synthetic data only.

Remaining integration verification after route wiring: exercise actual Table conversion and shared `validate` in an endpoint test; prove API and file inputs produce equivalent canonical rows/findings after identical mapping review; verify duplicate API requests reuse the original batch; test transaction rollback/concurrent revision CAS; prove source changes and tombstones stale existing preview/output eligibility; verify tenant authorization and all error paths. Do not report these as tested before wiring exists.

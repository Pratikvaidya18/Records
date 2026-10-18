> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Source-backed Form T readiness: optional local synthetic app

## Result and scope

The real app has an independent source-readiness panel on its queue view. Two downloadable CSVs must be selected and uploaded through the existing guided intake. The user confirms physical boundaries, reviews the server-derived semantic selectors and synthetic scope, then explicitly creates an immutable mapping review. The server returns 44 semantic statuses covering 77 candidate output slots. A separate button retrieves one exact raw source witness.

This is a bounded local development demonstration. It has no production identity, real-workforce crosswalk authority, legal qualification, source-backed compiler admission, form preparation or statutory release. The existing protected Application and fixed-fixture Form T service are unchanged. The browser supplies no facts, mappings, crosswalks, receipts or readiness values. Neither sample is a fact fallback.

The original core implementation and its gaps are documented in [FORM_T_REVIEWED_FACTS.md](FORM_T_REVIEWED_FACTS.md).

## Enable and run locally

Both exact opt-ins are required:

```
RECORDS_DEVELOPMENT_MODE=synthetic-only
RECORDS_FORM_T_SOURCE_READINESS=enabled
```

From `app/backend`, use the official installed Go toolchain to build or run. The supplied binary is also ready to run on this task's Linux environment. Use a fresh local synthetic `DATA_DIR`. The API binds 127.0.0.1, default port 8080. From `app/frontend`, `npm run dev` serves the actual Vue app, whose Vite config proxies `/api` to localhost:8080. Do not replace an existing service or dataset; coordinate a free port/proxy in your own local setup if 8080 is occupied. This deliverable does not start or deploy a persistent service.

```
# shell 1, from app/backend
RECORDS_DEVELOPMENT_MODE=synthetic-only \
RECORDS_FORM_T_SOURCE_READINESS=enabled \
DATA_DIR=<operator-local-path> \
go run -buildvcs=false .

# shell 2, from app/frontend with the existing installed dependencies
npm run dev -- --host 127.0.0.1
```

No credentials or production identity configuration are needed or accepted by this demonstration. `client_id` is the existing development partition, not authentication.

## Try both actual uploads

1. In the queue view, find “Form T · inspect your synthetic source”. Keep reporting month `2026-09`.
2. Download Sample A. Choose that downloaded CSV, then “Upload and inspect”. Review its header row 1 and data row 2; continue to field mapping.
3. Inspect all nine server-derived selectors and the synthetic scope. Check “I reviewed the synthetic meanings and scope”, then confirm semantic review. All 44 statuses appear.
4. Choose “Inspect source witness”. Basic wages are exactly `100.25`, raw source row 2 / physical column 4. Basic+DA is confirmed from separately witnessed 100.25 and 25.00.
5. Download and select Sample B, then upload and inspect. In guided intake, choose “Use row 3”, set last data row to 4, explicitly exclude title row 1 with a reason, then continue. The blank row remains parser-reviewed evidence.
6. Explicitly review the new selectors/scope. Basic wages are exactly `200.50`, row 4 / column 7. DA is blank, so basic+DA is missing; no zero or prior result is substituted.
7. Edit a known synthetic sample's amount and re-upload to see the actual source change propagate. Keep the registered identity/header vocabulary. Unknown identity/profile sources are rejected with an unsupported message.

Switching files, reporting month or client clears prior results and aborts active requests. A stale source/review response clears readiness and witness, requires re-inspection and another explicit review, and never auto-accepts the new proposal.

## Server-owned profile and source proof

The single registered profile is `synthetic-payroll-literals-v1`. It accepts exactly one confirmed table with at most two rows and exactly these case-sensitive source headers in any column order: Employee, Name, Period, Basic, DA, Currency, Scale, Days, Unit. Headers must be literal single-row source headers. Only the deliberately known pairs `SYN-A` / `Sample Alpha` and `SYN-B` / `Sample Beta` are admitted. The amount, blankness, period, currency, scale and quantity unit remain entirely source-derived.

A configured synthetic crosswalk resolves the reviewed selected physical rows to a fixed synthetic site and a separate synthetic legal establishment, and source employee keys to separate canonical synthetic employees. This authority is explicitly limited to the sample vocabulary and full reviewed month. It is not inferred from arbitrary uploaded site labels or names.

Each operation reconstructs from the selected Batch plus corresponding Intake and exact original retained bytes. Original byte hash, parser/literal evidence, physical row/column/header/format, SourceID, IntakeID, table selection and excluded rows, current batch/validation revisions, reviewed selector contract and complete mapping/crosswalk pins must agree jointly. A stored review is not permission to substitute another selected intake, source or table. No monthly Canonical facts or fixed-fixture adapter supply data.

Receipts are content-bound, append-only local records persisted in the existing development Store. A random private per-review seed makes the counts-only opaque token stable across reload; it is not an authorization credential and is omitted from HTTP results. The file-backed Store is not an authenticated/tamper-resistant production receipt repository. Up to 128 records are retained in this bounded demonstration.

## Exact HTTP contract

Every route is under `/api/form-t-source-readiness` and requires exactly one valid `client_id` query value. Malformed encodings, duplicate keys and extra query fields fail closed. Every JSON request is one bounded object (16 KiB maximum), with exact case-sensitive keys, no duplicates, unknown fields, null values or trailing object. Current Store lookup, original-byte reparse, projection and response hold the same existing Store mutex.

- GET `/capabilities`: opt-in status, explicitly synthetic profile, two same-origin sample URLs, 44 semantics/77 slots.
- GET `/samples/layout-a.csv` or `/samples/layout-b.csv`: downloadable raw synthetic CSV bytes. A later real intake upload is required.
- GET `/batches/{batch_id}/proposal`: server-derived profile/selectors/scope, proposal token, numeric current batch and validation revisions, selected row count. No review is created.
- POST `/reviews`: exact keys `batch_id`, `expected_batch_revision`, `expected_validation_revision`, `profile_id`, `proposal_token`. Returns review ID/digest/profile/batch and explicit synthetic flags. Identical current proposal retries return the same record. Successful new save returns 201; retry returns 200.
- POST `/readiness`: exact keys `review_id`, `expected_review_digest`. Returns the matching review identifiers and the counts-only public readiness allowlist. Raw values, employee identities, source coordinates/hashes, receipts and private seed are excluded.
- POST `/witness`: same exact two keys, separate explicit action. Returns at most one confirmed basic-wages literal witness: exact value/unit/currency, raw value/type/formula status, physical row/column/header and mapping receipt ID. Missing/invalid basic wages return a null sample and explicit reason.

The readiness result keeps missing supported evidence distinct from unsupported definitions and input issues. It exposes all status dimensions, unknown denominator distinctions, semantic reasons/counts, and always-false preparation/legal/statutory flags. It is never accepted by a renderer.

Stale pins return 409; an unregistered synthetic profile returns 422; disabled service returns 503. Cancellation observed before persistence creates no review and returns 408. Cancellation after the atomic local save may interrupt the response; retry of the same proposal recovers the committed receipt without duplicating it. Cancellation never manufactures source-change invalidation. Failed persistence returns 500 and restores the existing Store snapshot. There are cancellation checks after source verification and immediately before counts/witness response emission.

## Evidence and limits

Focused Go tests cover actual CSV uploads/confirmation, differing source values and coordinates, original source/selection/receipt joint-currentness, exact requests, namespace partition, persistence replay/rollback, cancellation, no artifacts, and core date/unit/format/witness checks. Focused Vue DOM tests cover explicit review, all 44 rows, separate witness, exact bodies, stale/canceled/racing responses and source/client/month changes. An opt-in live test mounts the real panel and existing GuidedIntake against a disposable real API. Its only adaptation serializes jsdom files/FormData for Node's HTTP fetch; no API results or intake component are mocked.

The live case proves both downloaded uploads, manual title exclusion and reordered columns in Sample B, the changed basic+DA readiness, exact physical witnesses, and stale review after a real validation-revision change. A browser interaction test was not run. No restricted-data, production privacy/authentication, renderer, legal/statutory or deployment acceptance is claimed.

Reproduce focused tests:

```
# backend
GOCACHE=<operator-local-path> go test -run '^TestFormT(Reviewed|SourceReadiness)' -count=1 -v .
# frontend (unit; live case is skipped unless the URL is set)
npx vitest run tests/form-t-source-readiness.test.js tests/form-t-source-readiness-live.test.js
# run live case only against your disposable synthetic API
FORM_T_SOURCE_QA_BASE_URL=http://127.0.0.1:18094 npx vitest run tests/form-t-source-readiness-live.test.js
npm run build
```

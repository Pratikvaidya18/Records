# Records storage: what is stored where (2026-10-20)

Owner: Pratik Vaidya, Karma Management Global Consulting Solutions Pvt Ltd. Applies to the v2 platform
(`backend/platform`, served under `/api/v2`). The legacy v1 workspace and the Form T source pipeline are listed
at the end; they are not moved.

## 1. Selecting the store

| Setting | Meaning |
|---|---|
| `RECORDS_STORE` | `file` (default; development) or `postgres` (production). |
| `RECORDS_PG_DSN_FILE` | Path of a secret file that holds the DSN, for example a Docker/Kubernetes secret mounted at `/run/secrets/records_pg_dsn`. The DSN is never an environment value, is never logged and is redacted from connection errors. |
| `RECORDS_PG_NAMESPACE` | Default `records`. Separates installations that share one database. |

**Start-up on PostgreSQL:**

1. Records connects and applies the embedded forward-only migrations (`backend/platform/pgmigrations/NNNN_*.sql`) under a PostgreSQL advisory lock. Each applied file is recorded in `records_platform.schema_migrations` with its sha256. If an applied file has changed, start-up stops; to change the schema, add a new file.
2. Records takes the namespace's single-writer lease: a session advisory lock held for the process's life. A second server on the same namespace fails to start instead of overwriting the first one's writes.
3. The state is loaded into memory, as with files. Every mutation writes only the entities that changed, in one transaction.
4. Atomic batches (the bulk-import `Batch`, `CreateAccount`, `CreateOrder` and any multi-map change) are one transaction, exactly as they were one file write.

**Tenant isolation:**

- Every row carries `org_id`, derived from the entity's `org_id` field, an `org_` key prefix, or an `org_…` path segment.
- Row-level security is enabled and forced on every table, so it also applies to the table owner. A connection sees rows only when it sets `records.org_id`:
  - The platform service, which serves all tenants from one process, sets `*`.
  - A tenant-scoped reader (reporting, export, support tooling) sets one org id and sees only that org's rows. It cannot write.
  - A connection that sets nothing sees nothing.
- Inside the service, tenant isolation is still enforced by the handlers (`a.Org.ID` on every repository call, tested per resource).

**Byte store.** Binary files stay on the filesystem under `DATA_DIR`, which is a mounted volume (`records-data` in compose). This covers PDF, XLSX and ZIP outputs, uploaded evidence, scans, template assets and bulk-import uploads. Only metadata goes to PostgreSQL. An S3-compatible byte store is not implemented yet (§5).

## 2. PostgreSQL schema (`records_platform`)

| Table | Holds |
|---|---|
| `entities (ns, section, key, org_id, body json, sha256, updated_at)` | One row per entity of the platform state, for example `users/<id>`, `bundles/<id>`, `service.cases/<id>` or `gov.layouts/<id>`. The sections are derived from the Go state type by reflection, so a new map in a workstream's state needs no storage change. `body` is `json`, not `jsonb`, so embedded raw JSON is kept byte for byte. |
| `documents (ns, name, org_id, body bytea, sha256, updated_at)` | Whole metadata documents, named by their former path under `DATA_DIR` (`alerts.json`, `readiness/<org>.json`, …). |
| `document_lines (ns, name, seq, org_id, body)` | Append-only line logs: the hash-chained audit months. A trigger rejects UPDATE and DELETE. |
| `schema_migrations (version, name, sha256, applied_at)` | Applied migrations. |

## 3. Inventory of state holders

"Moved" means the holder is persisted in PostgreSQL when `RECORDS_STORE=postgres`. On files nothing changed, except that the formerly in-memory items now survive a restart on both stores.

### 3.1 Platform state (`platform.json`): moved, as entity rows

| Holder (file) | Owner | Contents |
|---|---|---|
| `fileState` users, orgs, sessions, subscriptions, locations, datasets, bundles, orders, entitlements, invoice sequence, return statuses, chats (`store.go`) | core | accounts, tenancy, data, bundle jobs and their item status |
| `Admin` (`store_admin.go`) | E | plans, credits, wallets, invoices, support grants, retention settings, CMS content |
| `Org2` (`store_org.go`, `store_onboarding.go`) | A, U | entities, engagements, contracts, work context, onboarding import jobs, entity documents |
| `Review` (`store_review.go`) | B | approvals, facts and classification, mapping sessions, templates and synonyms, information requests |
| `Gov` (`store_gov.go`) | D | layouts and revisions, rules, sandbox runs, releases, publications, config, assets index |
| `Service` (`store_service.go`) | C | service requests, Karma queue, return filings and workbench drafts |
| `Scope` (`store_scope.go`) | H | scope versions, overrides, requests, evidence index, tasks, insights |
| `Quick` (`store_quick.go`) | Q | saved bundle presets and their runs |
| `Amend` (`store_amend.go`) | O2 | amendments after lock |
| `Proofs` (`notice_proof.go`) | O2 | display-notice proof index |
| `YearEnd` (`yearend.go`) | O2 | year-end consolidation |
| `DR` (`docreview_store.go`) | DR | document review submissions (rounds, trail), document versions, review jobs, event deliveries |

### 3.2 Metadata documents: moved, as `documents` / `document_lines`

| Former file under `DATA_DIR` | Code | Contents |
|---|---|---|
| `audit/<org>/<YYYY-MM>.jsonl` and `.head.json` | `admin_audit.go` | Tamper-evident audit trail (line log plus chain head) |
| `settings/mfa.json` | `mfa.go` | MFA enrolment records |
| `ocr/<org>/<id>.json` | `ocr.go` | OCR job records (page images are temporary files) |
| `alerts.json` | `alerts_store.go` | Reminder settings, outbox, alert state |
| `contractor_compliance.json` | `ccompliance_store.go` | Contractor compliance |
| `connectors.json` | `connectors.go` | Connector configuration (secret references only), sync history, wage proposal runs and their row tokens |
| `connectors/wagebridge.json` | `connectors_wages.go` | Wage-restructuring bridge lifecycle (snapshots, proposals, approvals, results). Previously memory only. |
| `notices.json` | `notices.go` | Notice pack jobs |
| `freshness_reviews.json` | `freshness_reviews.go` | Freshness reviews |
| `settings/settings.json` | `settings_store.go` | Tenant settings |
| `masters/<org>.json` | `rules_catalogue.go` | Validation masters |
| `readiness/<org>.json` | `readiness_ledger.go` | Readiness ledger |
| `preferences/<org>/<user>.json` | `user_prefs.go` | One user's own preferences: guided-tour progress (offered, tours done or skipped) |
| `register_volumes/<org>.json` | `register_volumes.go` | Register volumes |
| `signed_bundles/<org>/<bundle>/versions.json` and `hand.json` | `bundle_sign.go`, `signature_gate.go` | Signed-version index and hand-signed index |
| `employee_docs/<org>/<run>/run.json` | `empdocs.go` | Employee document runs |
| `returnpacks/<org>/<id>.json` | `returns_pack.go` | Returns pack manifest |
| `returns/<org>/<ret>/latest.json` | `store.go` `fsArtifacts` | Latest return generation |
| `imports/<id>.json` (beside `platform.json`) | `store_onboarding.go` | Validated onboarding plan |
| `bulk/<org>/<id>.json` | `bulk_persist.go` | Bulk import job, every row result and the preview digest. Previously memory only. |

### 3.3 Formerly in memory only

| Holder | Owner | Now |
|---|---|---|
| Bulk-import previews and jobs (`bulkHolder.recs`) | U | Persisted (`bulk/<org>/<id>.json`, upload in the byte store). After a restart, a "ready" preview can still be committed. A job that was queued, validating or committing is reported as failed (a commit is all-or-nothing). |
| Wage-restructuring proposals (`wagebridge.Service` state) and row tokens (`wagesRuntime.tokens`) | I | The bridge state is persisted after every step and restored with the tokens, so propose → restart → review → restart → apply works. `wagesRuntime.staged` lives only within one apply request and is rebuilt there. |
| Onboarding import jobs (`onboardingImports.recs`) | A/U | Already persisted (job in the state, plan in its document). Interrupted jobs are reported by `importAfterRestart`. |
| Bundle jobs (`jobRunner`) | Q | The bundle and its item status are in the state. `recoverInterruptedBundles` re-queues interrupted items at start-up. |
| Notice pack queue | O | Packs are persisted. A pack queued or running at a restart is marked failed with "generate again". |
| Connector state | I | `connectors.json` (moved). The `running` map is per process; a sync interrupted by a restart is recorded by the next run. |

### 3.4 Process-local by design (not state)

These are rebuilt or reset on start, and none of them is a record:

- the login rate limiter and delivery rate limiters (`auth.go`, `delivery.go`);
- the preview semaphore;
- the governance runtime caches (`govHolder`: libraries and layered compliance derived from published state);
- `rulesBundleBlockCache`;
- per-register render mutexes (`volKeyMu`);
- the scheduler tickers (quick presets, alerts, retention sweep, connectors).

They must be shared (Redis or PostgreSQL) only if more than one API instance runs. The single-writer lease prevents that today.

### 3.5 Byte store: stays on the filesystem (`DATA_DIR`, volume)

| Directory | Contents |
|---|---|
| `bundles/<id>/…`, `bundles/<id>.zip` | Register PDF/XLSX and bundle archives |
| `returns/<org>/<ret>/<gen>/…` | Generated return files |
| `return-evidence/`, `evidence/`, `notice-proofs/` | Uploaded evidence and proofs (`.bin`) |
| `signed_bundles/<org>/<bundle>/v<N>.zip`, `hand/` | Signed versions and hand-signed scans |
| `employee_docs/<org>/<run>/v<N>.zip` | Employee document archives |
| `returnpacks/<org>/<id>.zip`, `workbench/…xlsx`, `notices/<id>.zip`, `gov-assets/`, `freshness_files/` | Generated packs, workbench files, notice packs, template assets |
| `bulk/<org>/<id>.upload` | A bulk-import upload, until the job ends |
| `mapping/<org>/<id>.cells.gz` (beside `platform.json`; `store_mapping_cells.go`, U) | Staged mapping cells of an upload, gzip-compressed per upload. The mapping session that points to it is in the state (`review.mapping_sessions`). The file is written atomically (temp file and rename) and survives restarts on both stores; the migration tool counts it with the binaries and leaves it in place. |

## 4. Migration from files

`records-pgmigrate -data-dir <DATA_DIR>/v2 [-report file]` (in the image: `/app/records-pgmigrate`; source: `backend/cmd/records-pgmigrate`):

- **Inputs:** `RECORDS_PG_DSN_FILE` and `RECORDS_PG_NAMESPACE`.
- **Refusals:** it refuses a non-empty namespace and a `DATA_DIR` that a server in the same process is using. It also takes the namespace lease, so the API must be stopped.
- **What it copies:**
  - the state, read with the file store itself, as entity rows in one transaction;
  - every metadata document;
  - the audit logs, line by line.
- **What it leaves:** binary files are only counted and stay in place. The `DATA_DIR` is never modified.
- **Verification report:**
  - the canonical sha256 of the whole state before and after a rebuild from PostgreSQL;
  - per state section, the row count and a digest of every row's sha256, recomputed from the rebuilt state;
  - per document, the source and target sha256 (byte for byte);
  - the binary file count and bytes left in the byte store.
- **Exit status:** 0 only when every check matches.

## 5. Not moved (remaining on files)

| Item | Why | Owner |
|---|---|---|
| Legacy v1 workspace (`DATA_DIR/store.json`, `DATA_DIR/sources/…`, root `main.go`) | Synthetic interim app. The verified `backend/storage` module was built for it (append-only batches with their own authentication adapter) but is not wired, and its README gates are open. | Owner decision: retire v1, or wire `storage` |
| Form T source evidence, readiness and output workers (`source_evidence.go`, `internal/formtsourceoutput`, `internal/formtpreview`) | Opt-in pipeline with its own sealed artefact layout | Form T workstream |
| Byte store on S3-compatible storage | Only the filesystem byte store exists. Binary writes are spread over the code above, so an adapter needs one byte-store interface first. | Phase 3 |
| Per-query SQL (keyset pagination, indexed list queries, `EXPLAIN` evidence) | The state is held in memory and written through by entity; reads do not query PostgreSQL. This keeps every repository method unchanged, but needs a single API instance (the lease). Moving hot lists to SQL queries is the next step. | Phase 3 |
| Multi-instance API | Blocked by the lease, by design, until reads are SQL and the process-local caches in §3.4 are shared | Phase 3 |

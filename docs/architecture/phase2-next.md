# Phase 2: next steps after step 1

Step 1 (branch `feat-phase2-scale-step1-20261214`) moved the sign-in window, the consecutive-failure lockout and the shared-link limiter into `identity.LimiterStore`. That store is Postgres `records.rate_limit` (UNLOGGED, global) with an in-memory fallback. Step 1 also made `user_session.last_seen_at` durable, added the section 4.2 indexes (`storage/scale.sql`), and cut sign-in from about 6.2 s to 0.5 s locally. It did that by fingerprinting each tenant's employee and month rows and batching the writes.

Two blockers still stop safe write traffic on 2+ replicas:
- PDFs and other artefacts sit on local disk.
- Every process holds the whole `platform_document` in memory and saves it with an optimistic revision. A second replica's save fails with `ErrConflict`, and nothing reloads it.

Steps (d) and (e) below remove these.

## (d) Object storage for artefacts

**Today.** `ArtifactStore` (`platform`, implemented by `fsArtifacts{root: DataDir}`) writes bundle PDFs, ZIPs, return files and notice packs under `DataDir/bundles/...`. `Bundle.Files` holds relative paths, and downloads stream from disk.

**Interface.** Keep the existing `ArtifactStore` methods and add an object-store implementation behind them:

```go
// internal/objects
type Store interface {
    Put(ctx context.Context, key string, r io.Reader, size int64, sha256 string, contentType string) error // conditional: fails if key exists
    Open(ctx context.Context, key string) (io.ReadCloser, Meta, error)
    Delete(ctx context.Context, key string) error  // DPDP erase / retention only
    List(ctx context.Context, prefix string) iter.Seq2[Meta, error]
}
type Meta struct { Key string; Size int64; SHA256, ContentType string; Created time.Time }
```

- **Implementations:** `fsStore` (today's behaviour, for dev and tests) and `s3Store` (S3 or Cloudflare R2, using the S3 API with `If-None-Match: *` writes and SSE).
- **Key layout:** `tenant/<org>/bundles/<bundle>/<file>`. The tenant prefix is checked on every call, so a key outside the caller's org is refused.
- **Downloads:** stay proxied through the API, which keeps the approval gate, receipts and RBAC. There are no public URLs. Short-lived presigned GETs can come later, issued only after the gate.
- **Config:** `RECORDS_OBJECT_STORE=fs|s3`, plus bucket, endpoint and region. Credentials come from a secret file, never from logs.

**Migration order.**
1. Ship the interface with `fsStore` as the only implementation. No behaviour change.
2. Add `s3Store` and dual-write: write to S3 first, then to disk. Reads come from disk and fall back to S3.
3. Backfill with a one-off `records-migrate-artifacts` command. It walks `DataDir/bundles`, uploads each file under its key, checks size and SHA-256, and records progress in `records.artifact_object(tenant_id, key, sha256, size, migrated_at)`, which has RLS. It is resumable and idempotent.
4. Flip reads to S3-first and keep the disk copy for one release.
5. Stop disk writes, and archive and then remove `DataDir/bundles` after a verified restore drill.

**Existing data.** Nothing is rewritten in place. Bundle rows keep their relative paths, and the key is derived from them, so old links keep working.

### (d) As built (branch feat-phase2-objects-20261214)

- `backend/internal/objects`: `Store` with `Put` (conditional: `If-None-Match: *` on S3, `link(2)` on disk), `Replace`, `Open`, `Stat`, `Delete` and `List`. `Meta` carries the sha256. Every write is checked against its declared sha256 before it becomes visible. On S3 the request is signed with the payload hash, so the service rejects a mismatched body, and the hash is kept as `x-amz-meta-sha256`.
- `FSStore` (a directory or shared volume) and `S3Store` (AWS S3, Cloudflare R2, MinIO). Both are tested on every run against the in-process fake (`objects/objectstest`), and `S3Store` also against a real MinIO when `RECORDS_TEST_S3_*` is set.
- `platform/objects_artifacts.go`: `objectArtifacts` sits behind the existing `ArtifactStore`. Keys are `tenant/<org>/<legacy name>`.
  - Writes go to the object store, then to the disk path while dual-write is on.
  - Reads come from the object store first (sha-checked), then from the disk file, which is copied up.
  - Deletes (bundle delete, retention, org erase, notice packs) go through `Remove`/`RemoveAll` on both.
- `ArtifactStore` now takes the owning org on every call. A `returns/<org>/...` name must match that org on disk too.
- Notice pack ZIPs moved behind `ArtifactStore` as `notices/<id>.zip` (same disk path as before).
- Backfill: `Server.BackfillArtifacts`, run in the background at start-up when `RECORDS_OBJECT_BACKFILL=on`.
  - It walks `DataDir/{bundles,returns,notices}` and maps bundle and pack ids to their org.
  - It skips objects already present with the same sha256, and reports a differing object instead of overwriting it.
  - It re-`Stat`s every upload for size and sha256, and writes `DataDir/objects-backfill-report.json`.
  - Orphans (files of deleted bundles) are counted and skipped.

**Environment (names only).** Unset `RECORDS_OBJECT_STORE` gives exactly the old behaviour.
- `RECORDS_OBJECT_STORE`: unset, `fs` or `s3`.
- `RECORDS_OBJECT_STORE_DIR`.
- `RECORDS_S3_ENDPOINT`, `RECORDS_S3_BUCKET`, `RECORDS_S3_REGION` (`auto` for R2).
- `RECORDS_S3_ACCESS_KEY_ID_FILE` or `RECORDS_S3_ACCESS_KEY_ID`; `RECORDS_S3_SECRET_ACCESS_KEY_FILE` or `RECORDS_S3_SECRET_ACCESS_KEY`.
- `RECORDS_S3_PATH_STYLE`, `RECORDS_S3_SSE`, `RECORDS_S3_PREFIX`.
- `RECORDS_OBJECT_DUAL_WRITE`: on by default; `off` stops disk writes.
- `RECORDS_OBJECT_DISK_FALLBACK`: on by default; set `off` after a clean backfill.
- `RECORDS_OBJECT_BACKFILL`: `on` runs the backfill at start-up.

**Rollout.**
1. Configure the store with dual-write and fallback on, plus `RECORDS_OBJECT_BACKFILL=on`.
2. Check the report for `failed=0` and `conflicts=0`.
3. Set `RECORDS_OBJECT_DISK_FALLBACK=off`. Only then add a second replica. The legacy bundle layout has no org segment, so a disk fallback read relies on the caller's ownership check.
4. After one release, set `RECORDS_OBJECT_DUAL_WRITE=off`, and archive `DataDir/bundles|returns|notices` after a restore drill.

**Rollback.** Unset `RECORDS_OBJECT_STORE` and restart. While dual-write was on, every artefact is still on disk, so nothing is lost. If dual-write was already off, first copy each `tenant/<org>/` object back to its legacy name. The backfill never changes disk files.

**Deviations from the plan above.**
- No SDK dependency. SigV4 is about 100 lines of stdlib, checked against the AWS documented example and a real MinIO. This keeps `go.mod` at pgx + x/crypto, in line with DEPENDENCIES.md, and gives direct control of `If-None-Match` and the payload hash.
- No `records.artifact_object` table. The object's own sha256 metadata is the progress record, and the backfill stays idempotent through `Stat`. This avoids touching `storage/*.sql` while the `platform_document` split is in flight. The table can be added later for audit.
- Reads are object-store-first from the start, where the plan had disk-first during dual-write. The sha check makes the two copies equivalent, and store-first is what a second replica needs.
- A conditional put that finds a different object replaces it. Re-rendering an item after an interrupted bundle already overwrote the file, and bundle metadata records the sha that readers verify.
- Downloads are still buffered (`[]byte`) as before. Streaming, and presigned GETs issued after the gate, are later work.

**Uploads and notices state (second commit).**
- Client scope files (`scope-files/<org>/<entity>.<ext>`) and return-evidence uploads (`return-evidence/<org>/<evd>.<ext>`) now go through `ArtifactStore` under the same names as their old disk paths. They get the same tenant-prefixed keys, dual-write, disk fallback and backfill, and deleting or replacing them removes both copies.
- Notice-pack state moved to `records.notice_state` (`storage/notices.sql`, a new file applied by `platform/notices_pg.go`) whenever Postgres is configured.
  - One row holds the state document and a version.
  - Every change is a `SELECT .. FOR UPDATE` read-modify-write, so concurrent replicas serialise on the row lock and no change is lost.
  - Reads compare versions and reload when another replica has written.
  - On first start the row is seeded from `notices.json`, and `notices.json` is still written after each commit as a cache and rollback copy.
  - A table was chosen over an object with `If-Match` because it gives a real transaction and does not depend on the object store's conditional-write support (R2 and older S3 deployments vary).
  - Without Postgres, `notices.json` behaves as before.
  - Import on first start: a replica whose `notices.json` is missing or empty seeds the row with the empty state and `imported = false`. A replica with a populated `notices.json` creates the row as imported, or, if the row is still the un-imported empty seed, imports the file into it under `SELECT .. FOR UPDATE` and sets `imported = true`. Once imported, nothing is imported again, so a second replica or a restart never re-imports or clobbers. The rollback copy `notices.json` is never replaced by an empty state when the file on disk is populated.
- **Tenant-checked disk fallback (risk 1).** Names that carry an org segment (`returns/`, `scope-files/`, `return-evidence/`) are checked against the caller's org on disk as well. For bundle and notice-pack names, which have no org on disk, the fallback first asks the server who owns the id (`Server.artifactOwner`: the bundle row in the repository, or the pack in the shared notices state) and refuses another org.
  - Keep `RECORDS_OBJECT_DISK_FALLBACK=off` as the final state anyway, set once the backfill report shows `failed=0` and `conflicts=0`. After that, the object store's tenant prefix is the only path to an artefact.
  - The fallback only helps on the server that still holds the old disk files. A new replica has none, so it is harmless there.

**Still per replica.** The in-memory notice-pack and bundle job queues: a job runs on the replica that accepted it, and a replica that dies mid-job leaves it to the existing restart recovery on that replica. Shared job claiming is a later step.

## (e) Splitting `platform_document`

**Today.** `records.platform_document` is one `jsonb` row (`id = 'state'`) holding the whole `fileState`. Every mutation marshals and rewrites it (`FileStore.persist` → `pgDocs.SaveState`) and re-projects the relational rows. Writers are serialised by one process lock and one revision.

**Target.** Each aggregate gets its own tenant-scoped table, with RLS and `(tenant_id, id)` keys, behind a repository interface. Postgres becomes the source of truth per aggregate, and the document shrinks to whatever has not moved yet.

```go
type SessionStore interface { Put(Session) error; ByHash(string) (Session, error); Delete(string) error; ListUser(string) ([]Session, error) }
type UserStore     interface { ByID, ByEmail, Put, ... }      // records.app_user already exists: make it authoritative
type DatasetStore  interface { Get(org, id), List(org), Put(Dataset), Delete(org, id) } // records.dataset + employee + month_fact
type WorkContextStore, BundleStore, GovStore, ReviewStore, ... // one per fileState section
```

**Migration order**, smallest blast radius and highest write rate first:
1. **Sessions and work contexts.** These are written on every sign-in. `records.user_session` already holds every column, so make it authoritative and drop `Sessions` from the document. This alone removes 2 of the 3 document saves on sign-in.
2. **Users** (`records.app_user` plus membership). Sign-in already reads from it.
3. **Datasets** (`dataset`, `employee`, `month_fact`). Write per dataset, and stop re-projecting from the document. The fingerprint code goes away.
4. **Bundles and returns**, together with (d), since both point at artefacts.
5. **Governance, review, scope, MySpace, DPDP policy, audit-chain head.** Move one module per release.

**Mechanics for each step:**
- Add the table to `storage/*.sql` (idempotent, RLS `FOREACH` list) and the repository.
- Dual-write from `FileStore` methods: the table first, then the document, in one transaction.
- Backfill with a startup task that copies the section from the loaded document into the table when the table is empty for that tenant. It is idempotent and keyed by id.
- Read from the table, then remove the section from `fileState`. On load, a missing section is ignored, and an old document that still has it is read once by the backfill.
- Once sessions, users and datasets have moved, writes no longer conflict on the document. A replica then only needs to reload the remaining small document on `ErrConflict` (re-read, re-apply, retry). That is the point where 2+ replicas become safe for writes.

**Existing data.** Every backfill reads the current document, so no export or import step is needed. Take a backup first: `pg_dump` of `records.platform_document` plus the `DataDir` JSON cache. Each step is reversible for one release, because the document keeps being written until the section is removed.

## (e) Progress and deviations, Phase 2 step 2 (branch feat-phase2-docsplit-20261214)

**Increment 1 (done): conflict-safe document commits.** This deviates from the order above. The doc puts reload-and-retry last, after sessions, users and datasets have moved. It is done first, as a correctness net for every section, because it is small and generic:
- Every write already goes through `FileStore.mutate` (68 call sites; `persist` has no other caller). On `ErrConflict` from the commit, `mutate` now reloads the committed document (`reloadLocked`), applies the same closure again to the fresh state and retries, up to 16 times. An `ErrConflict` returned by the closure itself (a domain conflict such as a duplicate email) is never retried.
- An AST audit of all 68 closures (tool kept at /workspace/records/docsplit-tools/mutaudit) found only idempotent assignments to captured results, so re-applying is safe. New closures must keep that contract (see the comment on `mutate`).
- The row fingerprints (rows_sig.go) are reset from the reloaded state, because the relational rows always equal the projection of the committed document. Without this, a tenant changed by another replica could be skipped wrongly.
- Read freshness: `Server.Handler` calls `FileStore.Refresh` before every request. That is one single-row revision read, followed by a reload only when another replica has committed. A 2 s background poll covers timers and workers.
- Test: `TestTwoInstancesConcurrentWritesNoLostUpdates` runs two Servers on one Postgres with concurrent member creation, cross-instance sign-ins and uploads on both. Before this change, instance B's writes failed (404 because of its stale org view, and 409 on conflicts). After it, every write succeeds and both instances list all members and uploads.
- **Cost that remains:** every write still rewrites the whole document, and a conflict reloads the whole document. That is correct but slow under high write rates, which is why the section split below is still needed for throughput.

**Still to do, in the doc's order:** (1) sessions and work contexts made authoritative in `records.user_session` plus a new `records.work_context` table (RLS `tenant_scope`; cross-tenant list and revoke through SECURITY DEFINER functions like `lookup_session`); (2) users; (3) datasets; (4) bundles and returns, together with (d); (5) the rest. Rollback note for (1): an older binary would rewrite `user_session` from a document without sessions, which signs everyone out. Data is not lost, but announce it.

**Not covered by the document and still per-process:** several side stores write JSON files under `DataDir` outside `platform_document`, including alerts (alerts_store.go), notices, admin audit, feedback, holiday calendar, UAM and weekly-offs. With 2+ replicas these diverge unless they move to Postgres. Until then, keep writes on one replica (sticky routing) or move each of these stores first.

**Backup before deploying any step:** `pg_dump -t records.platform_document -t records.user_session -t records.app_user -t records.membership` plus a copy of `DataDir` (platform.json and the side-store JSON files). Increment 1 changes no schema and no stored data.

**Increment 1b (done): writers serialised by the document row lock.** The optimistic loop from increment 1 could run out of retries under load. In the full suite on 14 Dec 2026 an upload returned 409: the other replica kept winning the race while this one reloaded a large document, so 16 retries were not enough. That can happen in production too. `mutate` now opens a transaction and takes `SELECT revision ... FOR UPDATE` on the document row first, so writers on all replicas wait for each other instead of racing. If the row is newer than the in-memory copy, the committed body is loaded inside the same transaction before the change runs. The revision check stays as a guard. The optimistic loop (now with jittered backoff and a clean "still contended" error) runs only for the very first commit, when no row exists to lock. Lock order is always `f.mu`, then the row. The replica tests use a database of their own (`pgFreshDB`), and `TestReplicaWritesUnderContentionNeverConflict` runs a third replica committing in a tight loop while two others write.

**Increment 2, (e)1 (done): sessions and work contexts.**
- `records.user_session` is now authoritative. `PutSession`, `DeleteSession`, `DeleteUserSessions`, `ListUserSessions` and `DeleteUser` read and write it directly. The rows.go projection no longer writes or deletes session rows.
- The new `records.work_context` table has key `(tenant_id, key)`, RLS `tenant_scope` and a session index. It holds work contexts, which are no longer in the document.
- Cross-tenant session work (one user's sessions in several groups, revoking before a tenant is chosen) goes through SECURITY DEFINER functions modelled on `lookup_session`: `sessions_of_user`, `drop_sessions` (also drops those sessions' contexts) and `prune_sessions`.
- The SQL lives in the new file `storage/docsplit.sql`. It is applied by `applyStorageSchema` and, tolerantly, by `applyDocsplitDDL` on open.
- Backfill (`backfillSessionSections`) runs on open. It copies the live sessions and the contexts from an older document into the tables, keyed by id with `ON CONFLICT DO NOTHING`, so it is idempotent. Each row has its own savepoint, so a row whose user or tenant is gone is skipped and logged. Then it removes both sections from the document. Expired sessions are not copied.
- Effect: a sign-in now saves the document once, for the last-login timestamp on the user, which moves with users in (e)2. Before, it saved 3 times.
- Without Postgres (tests, dev), the document keeps both sections exactly as before.
- **Rollback:** an older binary rewrites `user_session` from a document without sessions, so it signs everyone out. Data is not lost.
- **Mixed versions:** do not run an old and a new replica together, because the old one's projection deletes the new one's session rows. Deploy by stop-then-start, which is today's single-replica deploy.
- **Desk org removal:** removing the Karma desk org (karma_desk.go) no longer clears that org's work_context rows. The leftover rows are harmless and are never read without the org.

**Next, (e)2 users (not started):** make `records.app_user` and `membership` authoritative. The 29 `st.Users` call sites include checks inside other mutate closures (PutUser email uniqueness, PutWorkContext). Each needs a repository read, and email uniqueness becomes the `lower(email)` unique index.

**Plan: DataDir JSON side stores to Postgres** (notices are already done in records.notice_state on feat-phase2-objects-20261214):

| Store | File | Target table | Notes |
|---|---|---|---|
| Alerts and reminders | alerts_store.go | `records.alert_state(tenant_id, kind, id, body jsonb, updated_at)` | One row per setting, sent key, outbox message, run and feed token. Sent-key uniqueness becomes the PK, which removes duplicate reminders across replicas. |
| Admin audit | admin_audit.go | `records.admin_audit_event`, append-only | Global (platform admin), so no RLS. Restricted by grants instead. |
| Feedback | feedback.go | `records.feedback(tenant_id, id, body, created_at)` | RLS tenant_scope. |
| Holiday calendar | holiday_calendar.go | `records.holiday_calendar_doc(tenant_id, id, body, revision)` | Optimistic per-row revision. |
| User access grants | uam.go | `records.uam_grant(tenant_id, user_id, body, revision)` | RLS tenant_scope. |
| Weekly offs | weeklyoff.go | `records.weekly_off(tenant_id, location_id, body)` | RLS tenant_scope. |

Each store follows the notice_state pattern: a row lock for read-modify-write, a one-off idempotent import of the JSON file on open (keyed by id, the file kept for one release), and new SQL in `storage/docsplit.sql`. Until they move, run one replica, or route writes for these screens to one replica.


**Increment 3 (done): follow-ups, last sign-in and side stores.** Built on branch wip-docsplit-stores-20261214; feat-phase2-docsplit-20261214 is fast-forwarded to it.
- **Work contexts of removed orgs:** when an org leaves the document (for example the Karma desk clean-up, karma_desk.go dropOrg), mutateLocked deletes its work_context rows in the same transaction.
- **Test fix:** TestPostgresKeepsEmployee001OfEachClient now runs on its own database, because it drops and re-adds a constraint that fails on a reused database.
- **(e)2 part 1, last sign-in:** the last sign-in is written straight to app_user.detail by records.touch_last_login, a SECURITY DEFINER function. The projection keeps the stored value when it re-projects users. A sign-in now saves the document zero times, down from 3. The rest of the users section (st.Users as the source of truth) is still in the document.
- **Side stores:**
  - **Feedback, weekly-off policy, access grants and custom roles** move to records.tenant_doc(tenant_id, kind, key, body), which has RLS tenant_scope. Feedback appends run under the row lock (tenantDocUpdate), so concurrent notes from two replicas are all kept. A missing record is imported once from its legacy file (ON CONFLICT DO NOTHING), and the file stays in place for one release. Without Postgres, the files are used as before.
  - **Alerts** move to records.global_doc (kind 'alerts'), with a row-locked read-modify-write and a revision-based reload for readers. DataDir/alerts.json is imported once.
    - **Deviation:** this store is global, with no RLS, like rate_limit. It holds every org's alert data in one aggregate, the ICS feed looks up a token before any tenant is known, and pruning spans orgs. Split per tenant in increment 4.
  - **Holiday calendar** was already in Postgres (holidayPgStore), so there was nothing to move.
  - **Admin audit** (a hash-chained log plus head file under DataDir) has not moved yet. Plan: an append-only records.admin_audit_event with the chain head kept in a row-locked single row, so two replicas append to one chain. Done in increment 4.
- **Tests:** TestLastLoginStoredOnUserRow, TestOrgRemovalDropsWorkContexts, TestTenantDocSideStoresAcrossReplicas (20 concurrent feedback notes from 2 replicas, cross-replica weekly-off, legacy import), TestTenantDocTenantIsolation (non-bypass-RLS role) and TestAlertsStoreSharedAcrossReplicas (20 concurrent writes from 2 replicas).

**Increment 4 (done): users, admin audit and alerts per tenant.**
- **(e)2 users:** records.app_user (with membership) is the source of truth. Each projected row holds the whole user in app_user.detail: doc_id, name, role, the raw location ids, MFA state, consents, reset and password fields. It is stamped with doc_rev, the document revision that wrote it. The document body keeps only the users the tables cannot hold: an org not in the document, no email or password hash, or an email that differs from another user's only by case. Nothing is lost (docsplit_users.go).
  - **Loading:** the body and the users are read in one REPEATABLE READ snapshot. Users still in the body win. All others come from records.doc_users() (SECURITY DEFINER): rows with doc_rev whose membership is in their home tenant, and whose tenant is still in the document. When two rows name one user (an email that moved onto an older row), the higher doc_rev wins. The in-transaction reload under the row lock reads them the same way.
  - **Writing:** users are still changed by the same 29 st.Users code paths under the document row lock. The projection writes their rows in the same transaction, and the body is saved without them. The users map is spliced out of the encoded bytes, so the document is not encoded twice. The app_user upsert only replaces a row with an equal or higher doc_rev, so a stale writer cannot overwrite a newer row. The start-up projection now runs under the row lock, and only when its copy is still the committed revision.
  - **Deviation:** the plan above said each st.Users read becomes a repository read. Instead, the in-memory map stays as a cache loaded from the tables, because every user write already holds the row lock. This keeps PutUser's email check and the work-context checks unchanged and atomic. The email check is also backed by a new unique index on lower(email). The index is tolerant: it warns instead of failing when existing rows collide.
  - **Fix on the way:** the Postgres reads (UserByID, UserByEmail, ListUsers) dropped MFA state, so with Postgres an MFA user could sign in without a code. The rows now keep it.
  - **Rollback:** an older binary reads users only from the body. Before rolling back, stop every replica and run storage/docsplit_rollback_users.sql once. It is idempotent and puts every table-held user back into the body. TestUsersBackfillFromOldDocument checks it.
- **Admin audit:** records.admin_audit_event(tenant_id, month, seq, line) is append-only: a trigger rejects UPDATE. records.admin_audit_head(tenant_id, month, seq, last) is the chain head. Both have RLS tenant_scope. The names avoid the existing product audit table records.audit_event.
  - An append takes the head row FOR UPDATE, writes line seq+1 and moves the head, so appends from 2 replicas form one verifiable chain.
  - The legacy DataDir/audit/<org>/<month>.jsonl file is imported once, byte for byte, with its own head file. A chain that verified still verifies, a tampered file still fails, and appends continue the same chain. The raw export starts with the original bytes.
  - Org listing across tenants uses records.admin_audit_orgs() (SECURITY DEFINER).
- **Alerts per tenant:** the state moves from the single global row to a records.tenant_doc row per tenant (kind 'alerts', RLS), with the row-locked read-modify-write. Readers decode only when the row's xmin moved.
  - The ICS feed resolves its token before any tenant is known through records.alert_token(hash, tenant_id) (RLS), kept in sync in the same transaction, and records.alert_token_tenant() (SECURITY DEFINER).
  - Pruning is now per tenant.
  - Each tenant's row is imported once from the earlier global row, or else from alerts.json, keeping only that tenant's entries. The global row is left in place for one release.
- **Tests:** TestUsersLiveInTables, TestUsersConcurrentAcrossReplicas, TestUsersBackfillFromOldDocument, TestUsersKeptInBodyAndStaleRowGuard, TestAuditChainSharedAcrossReplicas, TestAuditChainLegacyImport, TestAuditTablesTenantIsolation, TestAlertsStoreSharedAcrossReplicas (now per tenant), TestAlertsTokenLookupAcrossReplicas, TestAlertsImportFromGlobalRow and TestAlertsTablesTenantIsolation (non-bypass-RLS role).
- **Still in the document:** datasets, bundles and returns (with (d)), governance, review, scope and MySpace. Every write still saves the whole remaining body, serialised behind the row lock. That is correct with 2+ replicas, but it is the throughput limit.

**Coexistence with object storage (rebase onto d38b2e2, 14 Dec 2026).** The objects branch adds `records.notice_state` (`storage/notices.sql`, applied by `platform/notices_pg.go`). The document split adds `records.work_context`, `tenant_doc`, `global_doc`, `admin_audit_event`, `admin_audit_head`, `alert_token` and the functions `sessions_of_user`, `drop_sessions`, `prune_sessions`, `touch_last_login`, `audit_orgs`, `alert_token_tenant`, `doc_users` in `storage/docsplit.sql`. There are no numbered migrations: every statement is `IF NOT EXISTS` or `OR REPLACE`, the two files share no table or function name, and each is applied by its own code path. Notices stay out of the split, as agreed.

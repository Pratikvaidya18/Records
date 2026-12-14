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

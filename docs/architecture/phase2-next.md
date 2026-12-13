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

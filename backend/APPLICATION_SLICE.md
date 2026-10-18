> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Bounded Go private preparation slice

17 October 2026. Synthetic integration evidence only; production readiness and full V1 remain blocked.

## What is joined

`NewHandler(*Application)` authenticates a sealed `access.Principal` before looking up any batch metadata. Its registry supplies the authoritative tenant/organization, complete represented sites, source revision/digest, synthetic classification and admission pin. It rejects missing dependencies and never falls back to the development Store.

- POST `/api/batches/{id}/prepare`: empty body; reviewed source comes from injected repository/registry. The existing validator and manifest construction are shared with the development handler. Unacknowledged warnings deny this bounded path. The summary renderer receives an allowlisted derivative projection, not raw source tables. Real `render.Generate` is exercised by a synthetic HTTP test. PDF and XLSX form one versioned hash-and-size artifact set.
- GET `/api/batches/{id}/preview.pdf`: exact stored PDF bytes, with current all-site read/privacy checks and stored manifest/hash/size verification. No payment required.
- POST `/api/batches/{id}/review`: empty body and `If-Match: "<artifact_set_digest>"`. A different current authorized reviewer with fresh assurance is required. The review binds exact manifest and artifact-set digests; repository attribution uses the authenticated principal. Browser actor/paid/policy/site bodies and query claims are rejected.

All other routes, including candidates, publication, paid downloads, list/history/manifest, source mutation and legacy routes, are rejected by this handler. This deliberately avoids forwarding unsupported operations into development client-ID partitioning.

The normal executable remains the legacy demonstration only and now requires `RECORDS_DEVELOPMENT_MODE=synthetic-only` before reading local data or listening. There is no environment-selected test identity. No existing data/store.json or stored artifact bytes were changed.

## Persistence boundary and scope limits

The repository interface uses actual `storage.Change`, `Version` and `Artifact` types, with a compile assertion for `*storage.Repository`. Root Go module now explicitly requires/replaces the nested storage module (Go 1.23 baseline; existing pgx version retained). The bridge's authenticator and site resolver only accept private contexts minted after current all-site access checks. Synthetic tests call those actual bridge methods and use a CAS test repository; this is not a native PostgreSQL/pgx execution result.

Private objects are written conditionally, reopened and hash/size checked before metadata CAS. A failed CAS/database write may leave unreferenced private staged objects, never a visible output. Cleanup remains a future grace-period operation. A retry verifies and returns existing bytes without rendering again. Historical source snapshots remain unchanged.

This bounded patch reuses existing batch snapshots, immutable artifact metadata and authenticated review events. It does **not** claim to implement the plan's dedicated Candidate/ArtifactAcceptance schema, canonical identity registry, new source admission, entitlement ledger or publication receipt. No policy/commercial data is inserted using unsupported document kinds. Review here is a hash-bound existing review event, not a substitute for the future dedicated acceptance record.

## Currentness/privacy contract

`ScopeRegistry` and `CurrentFence` are required trusted integrations, not request data. The opaque pin must cover current source/mapping, scope, inventory including transitive restricted dependencies, purpose, policy/decision and renderer dependencies. `WithCurrent` must deny absent/unknown/expired policy and hold a revision/lease fence across the callback, including authorization revocation, durable effect and byte disclosure. Callback rechecks alone do not supply that guarantee.

The `privacy` Go package now supplies a synthetic in-memory policy registry and concrete evaluator with Python golden parity. `PolicyCurrentFence` joins it to this handler through the required `PrivacyLeaseAuthority` interface and exact-version historical dependency traversal. Only tests supply identity/directory, classifier, lease, approval/evidence and object adapters; no production authoritative adapter or real policy is configured. See `privacy/README.md`. No Python privacy runtime was introduced. Synthetic=true is required but is trusted registry classification, not proof of real-data readiness.

Disclosure is bounded to a fully buffered artifact of at most 32 MiB, written within the fence. Already disclosed bytes cannot be recalled. This local one-process contract is not distributed revocation safety. Any production adapter must coordinate leases/revisions with durable storage and bounded network disclosure, and independent multi-process tests remain required.

## Next dependencies, in order

1. Go/Python synthetic policy/inventory/operation/canonicalization parity vectors and the evaluator/fence seam are implemented. Still required: a maintained authoritative scope/privacy/revocation lease adapter and source admission, including real inventory/projection/egress validation and cross-process restricted-dependency tests.
2. Dedicated candidate and immutable acceptance tables with composite ownership keys, forced RLS and transactional read-set fencing. Native PostgreSQL/pgx pooled/RLS/CAS/restart/restore evidence, on an authorized environment.
3. A single repository transaction for entitlement consumption and publication receipt, by adapting existing commerce transitions rather than duplicating price/usage logic. Until then publication/download stays absent. Commercial engine, sandbox rights and live payments were not modified.
4. Current identity-provider/session/directory configuration and explicit real executable wiring. No credentials, new grants, network settings or deployment were requested or performed.

All results remain synthetic data-quality output with statutory release false. A/C independent routes, statutory qualification, annual/quarterly quoting, production policy fences and full BRD scope remain undelivered.

## Canonical data/report approval join — 17 October 2026

The older route list above is superseded: GET `dataset` and POST `accept-dataset` now precede preparation. Required DatasetAcceptanceAuthority verifies current client/source-owner mandate inside CurrentFence; Edit alone is insufficient. The empty-body acceptance request requires exact If-Match and persists a typed repository-attributed immutable review event. Prepare requires matching source/data/findings acceptance before rendering. The digest binds complete source bytes including unknown fields, validated canonical/findings, rule/numeric policy, scope/source and admission/policy pin. Report disclosure excludes raw tables/source bytes and optional fields. Acceptance waives no blocker/warning and does not approve later artifact bytes.

Existing preparation fixtures explicitly seed accepted synthetic source; new tests exercise the unaccepted sequence. Production adapters, dedicated acceptance schema and protected frontend remain absent. This is actual protected HTTP/service integration but bounded synthetic evidence. Current requirements/status: `../../integration-plan/RELEASE_GAP_LEDGER.md`.

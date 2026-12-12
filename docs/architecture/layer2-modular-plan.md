# Layer 2 — Modular architecture and DB readiness plan

Status: Phase 1 done on `feat-layer2-modular-platform-20261212` (base `dd4e63b`, `staging-layer1-myspace-20261212`).
Scope of Phase 1: no behaviour change. Files were split, two pure domain packages were pulled out, and this audit was written. No routes, no JSON and no SQL changed.

## 1. Where we start

- `backend/platform` is a single Go package. It holds every HTTP handler, the authorisation model, the Repository port, the FileStore/Postgres adapters and most of the domain logic: 71,232 lines of non-test Go in 156 files before Phase 1. Every file can reach every unexported symbol, so there are no boundaries the compiler checks.
- Persistence (`platform/store*.go`, `pgdoc.go`): the platform state is a JSON document (`records.platform_document`, `body jsonb`, optimistic `revision`). When `DatabaseURL` is set, the relational rows (org, user, session, location, dataset, employee, month, subscription) commit in the same transaction and reads come back from those tables. `DataDir/platform.json` is a cache written after the commit. Rendered artefacts are files under `DataDir`.
- Schema: `backend/storage/*.sql` (`schema`, `tenant`, `product`, `gaps`, `commercial`, `holidays`): 78 tables in schema `records`. Forced row-level security (`tenant_scope` policy on `current_setting('records.tenant')`) is on all 78 tables, including all 42 tables that carry `tenant_id`. Most tenant tables use a `(tenant_id, id)` primary key, and the schema has only 8 explicit secondary indexes.

## 2. Target bounded modules

| Module | Owns | Main code today (`backend/platform` unless noted) |
|---|---|---|
| **identity** | users, passwords, sign-in lockout and rate limiting, sessions (list/revoke, last seen), CSRF, security settings, HSTS and security headers | `auth.go`, `auth_sessions.go`, `store_sessions.go`, `admin_security_settings.go`, `desk_password.go`, `router.go` (headers) → **`internal/identity`** (Phase 1) |
| **tenant** | organisations, tenants and membership, entities, locations and aliases, scope, roles/RBAC, onboarding documents, DPDP policy and subject rights, audit chain, MySpace config | `onboarding*.go`, `entities.go`, `scope.go`, `store_org.go`, `store_scope.go`, `store_onboarding.go`, `dpdp.go`, `admin_audit.go`, `myspace*.go` → **`internal/dpdp`** (Phase 1) |
| **ingestion** | upload template, parsing and normalisation, mapping v2 and synonyms, datasets, validation runs | `input*.go`, `mapping_v2.go`, `onboarding_import.go`, `store_validation_runs.go`, plus `backend/workforce`, `backend/compliance` |
| **registers** | statutory registers, government layouts, returns and workbench, bundles, approval gate, notices | `gov_layouts*.go`, `gov_rr.go`, `workbench*.go`, `bundles.go`, `returns_generate.go`, `template_tailored.go`, plus `backend/statutory`, `backend/returnsout`, `backend/notices` |
| **render** (shared) | PDF/XLSX rendering for Records and Audit | `backend/render`, `backend/statutory` (renderers), `platform/clientpack_pdf*`; unify Records and Audit PDF output behind one interface |

Dependency rule for every module: `internal/<module>` imports only the standard library, `workforce` (the shared data model) and other lower modules. It never imports `backend/platform`. `platform` stays the HTTP/composition layer that calls the modules.

## 3. What Phase 1 extracted

### 3.1 Domain packages (no import cycles; neither imports `platform`)

- **`backend/internal/identity`** (standard library only): `RateWindow`/`NewRateWindow`/`Allow` (the sliding-window sign-in limiter), `ParseRateLimit` (the `RECORDS_LOGIN_RATE_LIMIT` grammar), `DeviceSummary`, `MaskIP`, `SessionRef`, `HSTSHeaderValue`. `platform/auth_sessions.go` and `router.go` call it through thin wrappers that keep the old names, so callers and tests did not change.
- **`backend/internal/dpdp`** (standard library + `workforce`): `Policy` (`platform.DPDPPolicy` is now an alias, so the stored JSON is the same), `DefaultPolicy`, the retention bounds (1095–3650 days, default 1825), `RetentionDaysProblem`, `ValidErasureMode`, `SubjectRef`, `Pseudonym`, `ErasureConfirmation`, `CleanEmployeeCode`, `DatasetHolds`, `EmployeeKeep`, `AnonymizeEmployee`. `platform/dpdp.go` keeps the routes, the capability checks, storage, the legal-hold check and the audit events.
- Both packages have their own unit tests (`go test ./internal/identity ./internal/dpdp`).

### 3.2 Monoliths split by responsibility (same package, same symbols)

| File (lines before) | Now |
|---|---|
| `compliance/rules_impl_statutory.go` (1,332) | shared helpers (207) + `_wages` payment of wages and deductions (403) + `_social_security` PF/ESI (450) + `_pt_lwf` (165) + `_minwage` (178). Each file has its own `init()`. Registration order does not matter because `ruleImpls` is a map, and duplicate names still panic. |
| `statutory/model.go` (1,619) | `model.go` core types (159), `model_resolver.go` (237), `model_resolver_cells.go` (344), `model_build.go` (487), `model_summary.go` (160), `model_events.go` (271) |
| `platform/workbench.go` (2,023) | engine/forms (189), data (371), bindings (318), prefill+validate (307), drafts (292), draft handlers (313), annual return (287) |
| `platform/onboarding.go` (1,873) | routes (87), doc model/normalise (422), profile/policies (285), locations (316), location upload (455), aliases/resolver (210), tenants (137) |
| `platform/gov_layouts.go` (1,711) | core/options (145), create/import (505), CRUD (401), validate/test (432), preview/diff (275) |
| `platform/input.go` (1,922) | spec (300), template/export (509), parse (461), `input_upload_rows.go` (668: one 660-line `parseUploadScopedRows`; splitting it means refactoring the function, which is Phase 2 work) |

Each split was checked line by line: every non-blank source line of the original appears in the new files.

## 4. Gaps to close in Phase 2, before extracting services

### 4.1 State held in process memory (blocks running more than one replica)
1. **Sign-in sliding-window limiter** (`identity.RateWindow`, `Server.sessMeta.rate`) and the **consecutive-failure lockout** (`auth.go` `loginLimiter`): kept per process. With N replicas an attacker gets N× the budget, and a restart clears it. Move both behind a `identity.LimiterStore` interface backed by Postgres (`UNLOGGED` table keyed by `(kind, key)`) or Redis.
2. **Session last seen** (`sessMeta.seen`, "in memory only"): `records.user_session` has no `last_seen_at` column, so last-seen times are lost on restart and differ between replicas. Add `last_seen_at timestamptz` and write it at most once per `sessionSeenEvery` (1 min).
3. **Shared-link limiter** (`delivery.go` `sharedLimiter`, a package-level map) has the same problem as item 1.
4. **Whole-document persistence:** every mutation rewrites `platform_document` (`jsonb`, one row per id, optimistic revision). This serialises writers and grows with every tenant. Move tenant-scoped aggregates (onboarding docs, gov layouts, workbench drafts, MySpace config, DPDP policy, audit chain head) into their own tables, module by module, keeping the document as a read-through cache until each move is done.
5. **Artefacts on local disk** (`DataDir/bundles`): needs an object-store port (S3/R2) before workers can run on other hosts (Layer 5 async PDF queue).

### 4.2 DB indexes and tenant isolation
1. `records.user_session`: the PK is `id` only. Listing or revoking a user's sessions needs `CREATE INDEX ON records.user_session (tenant_id, user_id) WHERE revoked_at IS NULL`, and expiry sweeps need `(expires_at)`.
2. `records.group_link`: the PK leads with `group_id`, so tenant-scoped reads under RLS scan. Add `(tenant_id, group_id)`.
3. `records.month_fact`: the PK is `(tenant_id, location_id, employee_id, period)`. Dataset replace/delete and period-wide register runs filter by `dataset_id` or `period` across locations. Add `(tenant_id, dataset_id)` and `(tenant_id, period)`.
4. `records.employee`: the `(tenant_id, code)` unique constraint was dropped on purpose (codes can repeat), so lookups by `code` (DPDP export/erase, uploads) have no index. Add a non-unique `(tenant_id, code)` index.
5. Only 8 explicit secondary indexes across 78 tables. Before Layer 3 load tests, run `pg_stat_statements` against staging and add an index for each sequential scan above about 1 ms on a tenant table.
6. RLS is forced on all tenant tables (good). Add a CI test that fails when a new table with `tenant_id` is created without being added to an RLS `FOREACH` list, plus a connection-pool check that `records.tenant` is set in every transaction (`SET LOCAL`), not per session.
7. FileStore/dev mode has no RLS: tenant isolation there depends only on the org-scoped Repository methods (`ErrNotFound` for foreign ids). Keep the all-routes RBAC matrix test as the gate.

### 4.3 Code boundaries (Phase 2 order)
1. identity: move the `auth.go` lockout, password hashing, CSRF and session store behind `internal/identity` interfaces (`SessionStore`, `LimiterStore`).
2. tenant: `internal/tenant` repository interfaces for org, entity, location, scope and membership. Move the MySpace pack registry and intent matching (`myspace_config.go`, pure) into `internal/myspace`.
3. ingestion: refactor `parseUploadScopedRows` (660 lines) into per-sheet parsers, then move `input*` and `mapping_v2` behind `internal/ingestion`.
4. registers + render: one `render.Renderer` interface for Records registers and Audit PDFs, then `internal/registers`.
5. Next files to split (each over 1,100 lines): `gov_rr.go`, `mapping_v2.go`, `holiday_calendar.go`, `entities.go`, `scope.go`, `bundles.go`, `template_tailored.go`, `insights.go`, `service.go`, `onboarding_import.go`.

## 5. Verification for Phase 1
`secret_scan.py`, `go build ./...`, `go vet ./...`, `gofmt -l backend/` (empty), and `go test -count=1 ./platform ./notices/... ./compliance/... ./library/... ./privacy/... ./editor/... ./workforce/... ./statutory/... ./internal/... .` all pass. `./statutory` needs `-timeout 40m` on a loaded box: `TestCatalogueFormatsPrintWithData` renders every catalogue format, and the package took 613 s, just over Go's 10-minute default.

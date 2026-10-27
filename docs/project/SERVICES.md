# Reusable services (2026-10-26)

Owner: Pratik Vaidya, Karma Management Global Consulting Solutions Pvt Ltd.

Owner requirement: reusable capabilities are independent services with APIs. Other ComplyMgmt modules (for example the audit tool) use them, and so does Records. This document covers:

1. the framework and its conventions;
2. the two services built so far (validation and reconciliation);
3. the inventory of the other capabilities that should become services.

## 1. Framework (`backend/svc`)

### 1.1 API shape

**Paths.** Every service is versioned under `/svc/<name>/v<N>`:

| Path | Purpose |
|---|---|
| `POST /svc/<name>/v1/<operation>` | Synchronous call, for small work |
| `POST /svc/<name>/v1/jobs` with `{operation, input, callback_url?}` | Asynchronous job: answers 202 with the job, then runs it in the background |
| `GET /svc/<name>/v1/jobs/{id}` | Job status and result |
| `GET /svc/<name>/v1/openapi.json` | The service's OpenAPI 3 document |

**Input and errors:**

- JSON only. Unknown fields are rejected and each operation has a body limit.
- An error is `{"error": {"code", "message"}}` with the HTTP status.

**Spec (contract).** Each service commits its OpenAPI document next to its code (`svc/<name>/openapi.json`), embedded in the binary. The contract tests run in CI with `go test` and fail when:

- the spec and the served routes differ (`svc/contract.CheckRoutes`);
- a real response (200, 202, 400, 401, and a job result) does not conform to the spec's response schema (`contract.ValidateResponse`).

**A breaking change** is a new version (`v2`) served beside `v1`.

### 1.2 Service-to-service security

**Service accounts.** Each calling module has its own service account (`svc.Account`):

- an id `sa_<module>_…`;
- the module name;
- scopes of the form `<service>:<operation>` or `<service>:*`;
- the tenants the account may act for;
- a rate limit;
- a webhook secret.

The key is `<account id>.<secret>`, sent as `Authorization: Bearer …`. Only the key's sha256 is stored (`RECORDS_SVC_ACCOUNTS_FILE`, JSON). Keys are created with `svc.NewKey`.

**Tenant:**

- `X-Tenant-ID` is required on every call and must be one of the account's tenants.
- Records' own account uses `*` because it serves every Records tenant. An external module's account lists its clients.
- Every result, job and idempotency key is bound to the account and the tenant. A job submitted by one account or tenant is "not found" for any other.

**Plan gating:**

- The plan tier is never read from the request. It comes only from `X-Entitlement`, a token that the billing platform signs with HMAC-SHA256 (`svc.SignEntitlement`). It carries `{tenant, tier, issuer, expiry}`.
- The host verifies the signature, the tenant and the expiry (`RECORDS_SVC_ENTITLEMENT_KEY_FILE`). A forged, expired or borrowed (other-tenant) token is refused with 403. Without a token the free tier applies.
- Records signs a five-minute token for the org's own plan on every call.

**Other protections:**

- **Rate limit:** a token bucket per account (`rate_per_minute`, default 120). Over the limit returns 429.
- **Audit:** every call is recorded with time, request id, account, module, tenant, tier, service, operation, job id, idempotency key, status and duration. No request or response bodies are kept. Records go to the process log or `RECORDS_SVC_AUDIT_DIR/svc-audit-YYYY-MM.jsonl`.

### 1.3 Reliability

**Idempotency:**

- `Idempotency-Key` on any POST, synchronous or job submission, replays the stored answer for 24 hours (header `Idempotent-Replay: true`).
- The same key with a different request returns 422.
- Keys are scoped per account, tenant and operation.

**Jobs:**

- Jobs are polled with `GET …/jobs/{id}`.
- With `callback_url`, the finished job is POSTed there, signed with the account's webhook secret: header `X-Svc-Signature: t=<unix>,v1=<hex HMAC-SHA256 of "t.body">`. Callers check it with `svc.VerifyWebhook`, which also bounds the timestamp age.
- A failed callback is retried three times.
- Callback URLs must be https to a public host, unless `RECORDS_SVC_ALLOW_INSECURE_CALLBACKS=1` (development only).
- Jobs are kept in memory for 24 hours; see §4 for persisting them.

### 1.4 Deployment, same code both ways

**In process (Records today).** `backend/svc_wiring.go` hosts the services inside the Records API:

- on the same port, under `/svc/`, for other modules whose accounts are in `RECORDS_SVC_ACCOUNTS_FILE`;
- for Records itself, through `svc.Client` with an in-process transport. The requests, checks, audit and limits are identical; only the network hop is skipped.

**Separate process.** `backend/cmd/records-svc`, in the image as `/app/records-svc`, runs with:

- `RECORDS_SVC_LISTEN`;
- `RECORDS_SVC_SERVICES` (`all` or a comma list);
- `RECORDS_SVC_ACCOUNTS_FILE`, `RECORDS_SVC_ENTITLEMENT_KEY_FILE`, `RECORDS_SVC_AUDIT_DIR`.

**Compose.** Profile `services` starts the `records-svc` container: `docker compose --profile services up -d`. It needs `deploy/secrets/svc_accounts.json` and `deploy/secrets/svc_entitlement_key`. Records switches to it when `RECORDS_SVC_URL`, `RECORDS_SVC_KEY_FILE` and `RECORDS_SVC_ENTITLEMENT_KEY_FILE` are set.

**Dogfooding.** Records calls the services only through `svc.Client`, exactly as another module would. It never calls their internals. Its routes are:

- `POST /api/v2/services/validation/remarks` with `{dataset_id, period}`;
- `POST /api/v2/services/reconciliation` with `{dataset_id, period, location_id?, ecr?, esic?, pt_statement?, lwf_statement?, tolerance_paise?, include_rule_findings?}`.

Both require capability `validation.run` and respect location scope.

The main validation screens (`POST /validations`, findings, register blocks) still call the engine directly. They move to the client after workstream F's memory work lands, so that the two changes are not made at once.

## 2. Services

### 2.1 Validation (`/svc/validation/v1/validate`, sync or job)

**Input.** One of:

- a canonical Records dataset (`dataset`, the Records format: employees and month records);
- a mapped upload (`upload: {columns, rows, mapping}`), where the mapping sends a column to `month.<field>`, `earn.<key>`, `deduct.<key>` or `emp.<field>`.

Also `locations`, `periods`, `samples_per_group` and `include_traces`.

**Engine.** Workstream F's engine (`compliance.Engine.Validate`) at the verified tier. Free, Basic, Premium and Platinum are as in D-020, and `not_run` states plainly which tiers' rules were not run. Findings are grouped with `compliance.GroupFindings`.

**Output.** Groups, each with:

- code, rule id, family, category, severity, tier and blocking flag;
- citation (legal reference, source, provenance status, effective dates);
- count, employees, cause (`column_not_mapped | column_empty | data`) and samples (observed and expected values).

`include_traces` adds the calculation trace with the value state of each operand. A summary gives counts by severity, blocking findings and the stop-run flag. `remarks` is a plain-text summary for an external tool's remarks field.

**Coordination with F.** The service only calls `Validate` and `GroupFindings` and adds no rule logic. F's memory reduction applies unchanged. Inputs are bounded at 20,000 month records or rows per call; larger runs use a job.

### 2.2 Reconciliation (`/svc/reconciliation/v1/reconcile`, sync or job)

**Input:**

- one wage month: `period` and optional `location_id`;
- the wage register (canonical dataset) and `locations`;
- optionally:
  - `attendance` (a muster summary; without it, the register's attendance codes are used);
  - `ecr` (ECR 2.0 text) and `esic` (contribution file, .xlsx or .csv), both as base64;
  - `pt_statement` and `lwf_statement` (amounts per employee);
  - `tolerance_paise` (default ₹1);
  - `include_rule_findings`.

**Comparisons**, each with left and right counts, matched workers and differences of kind `left_out | extra | mismatch`, with both values (paise or days ×100) and a message:

| Pair | What is compared |
|---|---|
| Attendance ↔ wage register | Workers on the muster but not paid (left out); paid but not on the muster (possible ghost); days present against days worked; days payable from the muster against days paid; category or band against the employee master |
| Wage register ↔ ECR | Per UAN: workers with PF deducted but left out of the ECR, unknown UANs (ghost), EE share, ER share (when the register carries it), EPF wages against `compliance.EPFWages` (basic + DA, rupee, ceiling), and NCP days against days in month less days payable |
| Wage register ↔ ESIC | Per IP number: left out, extra, wages against gross, days, and the EE share at the ESI rate in force |
| Wage register ↔ PT and LWF statements | Left out, extra and amount mismatches. For PT, also the deduction against the state's sourced slab (`pt.slabs` + `compliance.SlabAmount`) |
| Headcount | Wage register, employee master (active in the month), attendance, ECR, ESIC and statements, with notes. ECR and ESIC may legitimately be lower: excluded employees, and employees above the ESI ceiling |

**Reused, not duplicated:**

- **Parsing and per-worker matching.** ECR and ESIC parsing and per-worker matching are workstream Y's, moved unchanged into package `statfiles`. Contractor compliance calls the same code. `ReconcileDetail` adds the kind, field and both values of each difference.
- **Rule findings.** With `include_rule_findings`, the response carries F's cross-domain rule findings (families `returns_reconciliation`, `attendance_time`, `professional_tax`, `lwf`) at the caller's tier.
- **Remarks** is a plain-text summary.

**Found while building this.** The ESIC parser compared headers literally, so it refused the portal template's own headers, for example "IP Number (10 Digits)". That is the very file Records generates (`returnsout.ESICHeaders`). Headers are now compared without their parenthesised notes, covered by a regression test in `statfiles`. The service reads XLSX with `render.FirstSheetRows`: macros are refused and the reader's bounds apply (2,000 rows; larger ESIC files go as CSV).

### 2.3 Document review (`/svc/docreview/v1`, workstream DR)

Opens a submission against a checklist (formats from the register and returns library), takes uploads, and runs
review passes: completeness, format, content, reconciliation (through §2.2), figures and validation (through §2.1),
with a three-round loop, escalation to a human auditor and MySpace cards for the submitters. Operations `open`,
`upload`, `invite`, `review` (also a job), `status`, `remarks`, `trail`, `deliveries`, `sample`. Its state lives in
Records, so it is hosted in process only (`svc_wiring.go`), with Records' account holding `docreview:*`. Submission
events are signed like job callbacks (`X-Svc-Signature`). Full description: `DOC_REVIEW.md`.

### 2.4 AI (`/svc/ai/v1/<operation>`, D-026, `AI.md`)

Self-hosted open-source models (llama.cpp or vLLM) behind eight operations: `classify-document`, `extract` (vision;
job), `check-format`, `check-completeness` (rule-based), `map-headers`, `classify-allowance`, `qa` (job) and `summarise`
(job). Contract and Go client: `backend/aisvc` (`openapi.json`, `aisvc.Client` over `svc.Client`); implementation
`platform/ai_service.go`, hosted by `platform/ai_svc_host.go`. Every result carries `confidence`, `reasons`,
`citations` and `needs_human_confirmation`; AI never changes data. Records hosts this service in its own process
(answers are grounded in Records' help, rules, library and the tenant's data), registered on the same host as the
others (`svc_wiring.go`, `RECORDS_SVC_SERVICES` may name `ai`). Records' screens call it through the host with their own
account and `on_behalf_of` the signed-in user, so tools, scope and audit follow that user; only Records' platform
account may send `on_behalf_of`. Another module's account acts for its tenant with read-only rights (scopes `ai:*` or
`ai:<operation>`). When AI is off for the deployment, the tenant or the feature, operations answer `409 ai_off` and the
caller keeps its rule-based path. The separate `records-svc` binary does not host it.

## 3. Tests

| Test | What it covers |
|---|---|
| `svc` | Authentication (wrong or missing key), tenant (missing, foreign), scope, strict input, body limit, verified, forged, expired and borrowed entitlements, rate limit, idempotent replay and conflict per tenant, jobs with polling and a signed callback (and a wrong signature refused), job isolation per account and tenant, callback URL rules, the in-process client running the same checks, and audit records without bodies. Run with the race detector. |
| `svc/validation`, `svc/reconciliation` | Spec equals the served routes. Responses (200, 400, 401, 202, job status and job result) conform to the spec. Planted findings, tiers, citations and remarks. Mapped upload. Every planted reconciliation difference, the tolerance, malformed-file reporting by line, and rule-finding families. |
| `svc/e2e` | A synthetic external "audit tool" with its own account and a billing-signed entitlement calls validation and reconciliation and writes the remarks into its audit record. It checks idempotent replay, refusal of other tenants, borrowed and self-signed entitlements, a module without scope, and an asynchronous job. This runs twice: against the host in process, and against the records-svc binary built from the same code, started on a free port (that run also checks the binary's audit log). |
| `platform` (`TestRecordsCallsServicesThroughTheClient`) | Records calls both services through the client: 503 without them, the org as tenant, its signed tier, and the service's audit entries. |
| `statfiles` | The generated ESIC template is accepted. Contractor compliance's existing ECR and ESIC tests still pass through the shared package. |

## 4. Inventory: capabilities that should become services

**Priority:**

- **P1** is next, because another module needs it now or Records duplicates it.
- **P2** is useful to other modules.
- **P3** stays internal for now.

**Common dependencies:** every service uses the framework above, the canonical data types (`workforce`), and the platform store (files or PostgreSQL, STORAGE.md) for anything it keeps.

| Capability | Where it is today | API shape | Depends on | Priority |
|---|---|---|---|---|
| **Intake and parsing** (XLSX/CSV, legacy formats via LibreOffice, password-protected detection, OCR of scans) | `platform/xlsx.go`, `platform/input.go` (`parseUpload`, `normCell`), `platform/intake_formats.go`, `platform/ocr.go`; legacy `intake.go` | `POST /svc/intake/v1/parse` (file → canonical sheets, cell problems); job `ocr` (scan → rows with confidence) | pinned LibreOffice and Tesseract, byte store | P1 |
| **Mapping and header dictionary** | `platform/mapping_v2.go` (`mapLabel`, curated aliases), `mapping_learning.go`, `mapping_rr.go`, `ownerref/rr_mapping.v1.json`; root `mapping_synonyms.go` | `POST /svc/mapping/v1/propose` (headers + samples → proposals with confidence); `GET …/dictionary`; `POST …/convert` (table + mapping → canonical dataset) | intake; tenant synonyms (store) | P1 |
| **Statutory format library and register renderer** | `library/`, `statutory/` (model, layout, `Inspect`), `render/` (pinned Chromium), `platform/bundles.go` | `GET /svc/registers/v1/formats?state=&act=`; `POST …/inspect` (cells and page plan); job `render` (PDF/XLSX into the byte store, signed URL) | governance releases (library overlay), byte store, Chromium | P1 |
| **Returns file generation** | `returnsout/` (ECR, ESIC, PT, LWF statements, owner templates) | `POST /svc/returns/v1/generate` (rule key + dataset → files, member lines, findings) | parameters, renderer (PT statement) | P1 |
| **Legal parameters and rates** | `compliance/params.v1.json`, `compliance/rules/*.json` (MW, LWF, leave, NFH), governance overlay (`compliance.Overlay`, `gov_releases.go`), tenant masters (`rules_catalogue.go`) | `GET /svc/parameters/v1/lookup?key=&jurisdiction=&date=` (value, provenance, effective dates); `GET …/minimum-wages?state=&date=` | governance publications | P1 |
| **Applicability engine** | `compliance/resolve.go`, `resolve_scope.go`, `platform/scope.go`, `applicability_layers.go`, `rrlib/` (obligation library, matcher) | `POST /svc/applicability/v1/resolve` (locations, facts, period → obligations with reasons) | library, obligation library, parameters | P2 |
| **Calendar, reminders and notifications** | `compliance/returns.go`, `returns_pack.go` (calendar); `platform/alerts*.go`, `alerts_notifier.go` (in-app, email, WhatsApp, quiet hours, IST) | `GET /svc/calendar/v1/due?locations=&from=&to=`; `POST /svc/notify/v1/messages` (in-app only until the owner approves channels) | parameters; identity for recipients | P2 |
| **Signing and verification** | `platform/bundle_sign.go`, `signature_gate.go`, signing providers in `providers.go` | job `sign` (artefact hash → signed version); `POST /svc/signing/v1/verify` | byte store, provider keys (HSM or DSC), audit | P2 |
| **Evidence store with retention** | `platform/evidence.go`, `store_scope.go` (evidence bytes), `returns_workspace.go` (filing evidence), `notice_proof.go`, retention sweep in `admin_privacy.go` | `POST /svc/evidence/v1/items` (upload, hash, retention class); `GET …/items/{id}`; legal hold | byte store (S3 adapter pending), retention settings | P2 |
| **Penalty library** | `platform/alerts_penalties.go` | `GET /svc/penalties/v1/lookup?act=&section=` | parameters (sourced) | P3 |
| **Settings** | `platform/settings_store.go`, `admin_config.go` (governed configuration) | `GET/PUT /svc/settings/v1/{tenant}/{key}` (schema-validated, versioned) | identity (who changes what) | P3 |
| **Identity** (accounts, roles, MFA, support grants) | `platform/auth.go`, `roles.go`, `mfa.go`, `admin_grants.go` | Single sign-on for sister modules (OIDC) rather than a bespoke API; the service-account registry of §1.2 joins it | main experience platform | P1 (shared login is a platform decision) |
| **Audit** | `platform/admin_audit.go` (hash-chained per org and month), `svc` audit records | `POST /svc/audit/v1/entries` (append, chained); `GET …/verify`; `GET …/export.csv` | store (PostgreSQL line logs) | P2 |
| **Contractor compliance checks** | `platform/ccompliance*.go` (Y) | Already uses `statfiles`; expose `POST /svc/contractor/v1/check` to principal-employer modules | reconciliation, statfiles | P3 |

**Still to do for the framework:**

- **Persistence.** Idempotency entries and jobs are in memory per process. They should move to the PostgreSQL store (STORAGE.md) before more than one records-svc instance runs.
- **Key rotation.** Keys rotate by adding a second account entry and then removing the first. Rotation endpoints are not built.
- **Language clients.** Only the Go client exists. Other modules use the OpenAPI documents to generate theirs.

# Phase 2 contract — every specified screen built (2026-10-19)

Owner instruction: "for screens, whatever is pending you need to build it." Source of truth for each
screen's goal, content, actions, gates and states: `docs/design/Records_UI_UX/MENU_CONFIG.json`
(`screens[]`) and `MENUS_AND_SCREEN_SPEC.md`. Phase 1 contract: `CONTRACTS_ROLES.md`.

Rules for every workstream:
- Real backend for every screen (Go, `backend/platform`), server-enforced capabilities, tenant isolation,
  location scoping, CSRF, and tests (httptest + vitest). No fake data; synthetic demo seed only.
- Every screen implements loading / empty / no access / validation error / service failure / stale /
  partial / retry states as the spec requires. When a screen is built, set its `IMPLEMENTATION` entry in
  `frontend/src/v2/nav.js` to `'live'` (or `'partial'` with an honest reason in `UNAVAILABLE_REASON`).
- Shared files — keep edits minimal and additive, pull/merge often, never rebase:
  - Routes: put handlers in your own file(s) with `func (s *Server) register<Area>Routes(r *router)` (follow
    the existing router style in `server.go`), and add ONE call line in `server.go`.
  - Capabilities and roles: add your own block in `backend/platform/roles.go` marked `// phase 2: <area>`.
  - Repository: add methods to the `Repository` interface and `FileStore` in your own file
    (`store_<area>.go`) with your own `fileState` maps initialised in `initMaps` (one line each).
  - Frontend: one line per route in `router.js`; your pages and components in your own files.
- No email/SMS is sent anywhere (needs owner permission). Notifications are in-app only.
- Push to `records/baseline-and-pilot`.

## Shared model decisions

### Tenancy and entities (workstream A)
- A tenant org keeps its kind: `company | consultant | contractor | karma | platform`.
- New `Entity` inside a tenant: `{id, org_id, kind: company|client|employer, name, legal_form, pan_masked,
  cin, group_name, parent_entity_id, registrations{}, status, created_at}`. Company tenants: their
  companies and group (ORG01/ORG02). Consultant tenants: each client is an entity with an `Engagement`
  (CON01/CON02). Contractor tenants: the contractor employer entity plus `Contract`s at principal employers'
  sites (CTR01/CTR02).
- `Location.entity_id` (optional; migration assigns all existing locations to one default entity per org).
- Header context switcher: active entity (client) → location scope → period, persisted per user on the server
  (`GET/PUT /api/v2/me/context`). Consultant tenants must pick a client before scoped work (spec gate).

### Phase 2 roles (each workstream adds its own; see CONTRACTS_ROLES.md for phase 1)
- `karma_manager`, `karma_operator` in kind `karma` orgs (workstream C). Karma users act inside a client
  org only through a time-bound **support access grant** the client admin creates (workstream E builds the
  grant; C consumes it via `s.activeGrant(karmaUser, clientOrg)`).
- `compliance_author`, `compliance_checker`, `release_publisher` (workstream D) and `cms_editor`,
  `pricing_editor`, `billing_admin`, `platform_admin`, `privacy_admin`, `support_operator` (workstream E)
  live in the single kind `platform` org (seeded "Records platform (synthetic)").
- Demo personas: one per new role, `<role>.demo@records.example`, password `demo-password-2026`, listed in
  `docs/project/PRODUCT_WALKTHROUGH.md`.

### Approvals (workstream B)
`Approval {id, org_id, subject_type: bundle|return_generation|notice_pack|layout_release|rule_release,
subject_id, version_hash, status: pending|approved|rejected|changes_requested, requested_by, reviewer_id?,
decided_by, decided_at, note}`. Maker ≠ checker is enforced server-side. An approval binds the exact
artefact hash; regenerating creates a new version needing a new approval. Other workstreams (D's releases)
call `s.requestApproval(...)` / read status through B's API; until B lands, D implements its own
author/checker check on releases and switches over when B is merged.

### Audit (workstream E)
Middleware records every mutating API call (actor, org, method, route pattern, subject id, status, time,
request id) into an append-only audit log; ADM04 views and exports it. No request bodies are stored.

Delivered (E): `DATA_DIR/audit/<org_id>/<YYYY-MM>.jsonl`, one line per mutating call and per call made under a
support grant: `{seq, time, request_id, org_id, actor_id, actor_email, actor_role, actor_org_id, on_behalf_of,
grant_id, method, route, subject_id, status, error_code, duration_ms, action, detail, prev}`; `prev` is the sha256
of the previous line (genesis from org and month) and `<YYYY-MM>.head.json` holds the count and last hash, so an
edited, removed or truncated line is detected by `GET /audit/verify`. `GET /audit` (filters, newest first,
`limit`) and `GET /audit/export.csv` (formula-neutralised) read it: own org for `audit.read`, every org for
`audit.platform`. System entries (`actor_id: system`) record retention and deletion. Other workstreams need no
call: the router records every request. `s.auditSystem(orgID, action, subject, detail)` adds an explicit entry.

Support access (E): `SupportGrant {id, org_id, grantee_org_id, scope: read|prepare, reason, expires_at,
revoked_at}`; header `X-Records-Acting-Org`; `s.activeGrant(user, clientOrgID)`; capability `support.access`. A
grant's capabilities mirror the client's own auditor role (read) or preparer role (prepare) minus administration
capabilities; a read grant refuses every mutation. `GET /me` carries `acting`.

Credits (E): an org on a credits plan reserves credits when a pack is created (402 `insufficient_credits` /
`subscription_inactive`), is charged per register generated, released for failed or cancelled items and refunded
when the archive fails; `POST /billing/credits/estimate` prices a request first. Orgs without a credits plan keep
plan entitlements and the trial allowance. Payments: TEST MODE checkout, bank-transfer invoices recorded by the
platform billing administrator, and a `PaymentProvider` adapter (Razorpay) enabled only by
`RECORDS_RAZORPAY_KEY_ID/KEY_SECRET/WEBHOOK_SECRET` (go-live steps: GAPS PG-13).

## Workstreams and screens
- **A — Organisation and portfolios:** ORG01, ORG02 (complete), CON01, CON02, CTR01, CTR02, header context
  switcher, and fix PG-06 (client switcher).
- **B — Run steps, approvals and exceptions:** HOME04, RUN05 (complete mapping on v2 data: upload column
  mapping review with synonyms and saved mappings), RUN06 (complete), RUN07, RUN09, RUN10, RUN12, RUN15.
- **C — Managed service and returns workbench:** KAR01, KAR02, RET02, Karma roles and personas.
- **D — Governance and register builder:** GOV01, GOV02, GOV03, GOV04, GOV05.
- **E — Administration:** ADM01, ADM02, ADM04, ADM05, audit middleware, support access grants, privacy
  export/delete, retention settings.

## Workstream C notes (managed service, support access grants, return workbench)

**To B — service requests.** C owns `POST /api/v2/service/requests` (capability `service.request`, held by every
client role except auditors). Body `{type: prepare_registers|prepare_returns|advisory|notices|other, title?, notes,
subject: {entity_id?, location_id?, period?, bundle_id?}}` → 201 `{id, status: "new", ...}`. "Request a Karma advisor"
(RUN10) should call this endpoint with `type: "advisory"` instead of adding its own; `GET /api/v2/service/requests`
(workspace.read) lists the org's requests with their client-visible timeline. Each request is a case in the Karma
queue (KAR01/KAR02).

**Support access grants — E owns them; C consumes.** E's model (`admin_grants.go`, `store_admin.go`: `SupportGrant
{id, org_id (client), grantee_org_id, scope: read|prepare, reason, expires_at, revoked_at, ...}`, the
`X-Records-Acting-Org` request header, `s.activeGrant(user, clientOrgID)`, capability `support.access`, audit entries
with `on_behalf_of` and `grant_id`) is the only grant model; C does not add a second one (`store_grants.go` is not
created). C gives `karma_operator` the `support.access` capability, links a case to the client's active grant, and
in KAR02 "Open client workspace" sets the acting org in the browser (`api.js` sends `X-Records-Acting-Org` while
`session.acting` is set; C adds this unless E already has). The client-visible attribution "Karma operator X on
behalf of client Y" is read from E's audit entries for the grant and shown in the client's "Managed service
requests" view and in the case timeline.

**Returns desk — paths, queue, packs (C; to R and N).** Every return in the universe (`GET /api/v2/returns/universe`,
paginated, `platform/returns_universe.go`) is an `RDReturn {id: tpl:<form>|gen:<rule>|rm:<master row>, name, form, act,
act_code, state, frequency, mode: online|offline|hybrid, portal{name,url}, authority, filed_by, paths: [derived?, direct],
template, generator, fields[], tables[], generic_form, steps[], documents[], copies, signatures, due, penalty,
provenance, sources[], due_formula, kind, verified, form_version}`. Sources: workbench templates, return-file
generators, RETURNS_MASTER rows, then **R's `compliance.ReturnsUniverse()`** (ids `ru:<hash of key>`), matched against
the earlier sources by state, Act, form number and frequency (or name); a match gives the existing return R's due
formula, kind and threshold, the rest are added with a generic form (`generic_form`). **Returns form editor**
(`GET/PUT /returns/forms/{id}`, `POST …/submit`, `POST …/apply`, `platform/returns_forms.go`): fields, tables and
columns with dataset bindings (`library.ValidBinding`) and safe calculations (`library.ParseOp`), printed layout,
filing guide, due formula (`compliance.ParseDueFormula`), authority, and "verified against the notified form" with a
source. Saves are versions per org; a version is used only after B's approvals approve exactly that version
(subject `return_form`, maker ≠ checker) and it is applied; a verified version clears `generic_form`. Owner templates
keep their cells (fields relabelled and bound, not added or removed). The workbench opens a direct draft for any
universe id (`POST /workbench/drafts {form_id, path: derived|direct}`); derived drafts exist for templates with
bindings, and generator returns are derived from their calendar item. **N:** the queue (`GET /returns/queue`, sorted
overdue first, then by due date, filed last; filters location_id, act, authority, mode, status, readiness) reads
`penaltyExposure(penaltyFamilyForAct(act))` and sends chasers with `alertsNotify` (`POST /returns/queue/{id}/chase`,
in-app only, recorded in the return's filing history). Packs: `POST /returns/packs {return_ids}` →
`GET /returns/packs/{id}/download.zip` (INDEX.csv/html; online: upload files, FILING_GUIDE, ACKNOWLEDGEMENT_RECORD;
offline: RETURN, COVERING_LETTER and ACKNOWLEDGEMENT_SLIP as PDF, or HTML when no print engine is configured, and the
guide). Letters take designation from the return's authority and office/circle/district from A's location
jurisdiction; anything not on record (office postal address always, for now) is a marked `[VERIFY: …]` blank.

**Returns in their prescribed formats (C; to R).** R's researched formats (`compliance.ReturnFormats`) give a return its
form; a definition in `backend/platform/returnforms/*.json` (format: `_format.v1.json`) may also give it a portal
upload layout (`upload`: csv | txt | fixed | xml, one declarative writer that refuses values that do not fit rather
than cutting or rounding), a status `prescribed` (with source and checked date) and `missing_fields`. Definitions that
do not validate are reported, not used. `POST /workbench/drafts/{id}/outputs` returns the printed form (PDF, HTML when
no engine is configured), an XLSX working copy and the upload file with their checks (layout against the definition,
workbook and upload read back). Annual and half-yearly returns with bindings consolidate each month as the year-end
does. The harness (`returns_harness_test.go`, `RECORDS_RETURNS_MATRIX=<dir>`) runs every return on the demo data and
the synthetic C3 pack; matrices in `docs/evidence/phase2/returns-matrix/`.

## Workstream B notes (approvals, facts, requests, advisory, delivery, mapping)

**Approvals (all).** `GET/POST /api/v2/approvals`, `GET /approvals/{id}`, `POST /approvals/{id}/decision {decision: approve|reject|request_changes, note, expected_version_hash?}`, `POST /approvals/{id}/withdraw`, `GET /review/subjects/{type}/{id}` (review state preview → submitted → approved → released). Subject types bundle, return_generation, notice_pack are built in. **To D:** register `layout_release` / `rule_release` with `registerApprovalSubject(type, resolver)` (approvals.go; the resolver returns the current version hash) and call `s.requestApproval(a, approvalReq{...})`; maker ≠ checker and stale-version checks then apply. The bundle download gate reads both the org setting (`PUT /review/settings`) and D's published workflow toggle `require_approval_before_download`.
**To C.** RUN10 "Request a Karma advisor" calls C's `POST /api/v2/service/requests` `{type: "advisory", title, notes, subject: {bundle_id?, period}}`; B adds no service-request model.
**To F — component master.** `GET /api/v2/facts/classification` returns, per earning and deduction key, the org's s.2(y) decision and the owner's Component_Mapping_Master fields (`master: {salary_head, head_type, is_regular, pf_includible, esi_includible, mw_includible, bonus_related, leave_encashment, ot_related}`); `PUT /facts/classification/{key}` (fact.write) writes them with a note. Go: `s.componentMaster(orgID) map[key]ComponentMaster`. Nothing is inferred from a component's name.
**Owner mapping reference.** `backend/platform/ownerref/rr_mapping.v1.json` (INPUT_SCHEMA 131, SYNONYM_DICTIONARY 150, RECOGNITION_SCHEMA 25, Component_Mapping_Master columns; source sha256, provenance owner_supplied_unverified) and `GET /api/v2/mapping/reference`.

## Workstream S notes (header dictionary and learned synonyms; coordinates with B on R06.06/R06.08)

- **Learned synonyms.** On convert, every column decided by hand becomes an org synonym with
  `origin: "learned"`. A column counts as decided by hand when it was unmatched, ambiguous or a
  conflict, when the user overrode the proposal, or when the user left it unused (learned as
  `ignore`). Each learned synonym keeps:
  - a provenance: "learned from <user> on <date>, session <id>";
  - a confirmation count;
  - a confidence: 0.85, plus 0.03 per confirmation, capped at 0.95;
  - a history of every choice.

  `PUT /mapping/synonyms/{id}` edits it, `DELETE` forgets it, and `GET /mapping/synonyms?origin=learned|manual`
  filters the list. The convert response carries `learned: {new, items, note}`
  (backend/platform/mapping_learning.go).
- **Precedence.** Learned synonyms sit with org synonyms: below a saved template, above canonical
  names and the dictionaries.
  - An override of a learned proposal the user saw switches the leading field.
  - Two different choices for one header within the conflict window, from files staged before the
    first was converted, make the synonym ambiguous. The user is asked next time.
- **Per-client scope (for B, R06.08).** `Synonym.entity_id` is the active client entity when a
  consultant works in a client (`synonymScope`). A client-scoped synonym wins over an
  organisation-wide one, and other clients never see it. Manual synonyms created inside a client
  are client-scoped too. B's per-client template scoping should use the same `entity_id` rule.
- **Governed promotion.** The candidate queue is `GET /admin/header-dictionary/candidates` (platform
  org, `configuration.read`). Candidates are label and field pairs learned or submitted by at least
  `promotion_min_orgs` organisations (default 3, `RECORDS_SYNONYM_PROMOTION_MIN_ORGS`, settings
  schema `LearningSettingsSchema` for K). The queue shows only label, field and organisation count.
  - Approve or reject with `POST .../{id}/approve|reject` (`release.review`). Approval needs the
    threshold.
  - Approved pairs are stored as platform-org synonyms with `origin: "promoted"` and the provenance
    "promoted from tenant usage, reviewed by <user>". They then propose through the
    `records_dictionary` source for every tenant.
  - Nothing reaches another tenant before approval.

## Workstream D notes (governance, register builder, obligation library)

**Platform org.** `seed_platform.go`: `PlatformOrgID = "org_706c6174666f726d00000001"`, `PlatformOrgName`,
`EnsurePlatformOrg`, `SeedPlatform`; other workstreams add personas to `PlatformPersonas` from their own file. Every
`/gov/*` handler also refuses callers outside a kind `platform` org (`platform_only`), whatever their capabilities.

**API (all under /api/v2).** GOV01 `/gov/fields`, `/gov/test-datasets`, `/gov/orgs`, `/gov/layouts` (list, create
blank|copy), `/gov/layouts/import` (multipart xlsx: sheets, then a draft), `/gov/layouts/{id}` (GET, PUT autosave with
`expected_revision` → 409 `stale_revision`, DELETE archive), `/revisions/{rev}`, `/restore`, `/diff?from&to`
(revision | current | base | published), `/validate`, `/preview` (`format: pdf|png`, real renderer, synthetic data).
GOV02 `/gov/params?date`, `/gov/rules` CRUD (drafts only). GOV03 `/gov/sandbox/runs`. GOV04 `/gov/releases`,
`/{id}/submit|review|publish|rollback`, `/{id}/rollback-preview`, `/gov/publications`. GOV05 `/gov/config`,
`/gov/config/{id}`, public `GET /config/labels`. Owner sitemap: `/gov/rr/summary|obligations|obligation?key=|changes|
scope-rules|scope-test|matching/preview|assets|assets/zip|assets/{id}/preview|assets/{id}/layout|queue`; tenant
CL-RUN-04 `GET/POST /rr/template-resolver`, `GET /rr/template-status?key=` (`blocks_generation` when NOT_FOUND).

**Safe calculations.** The binding grammar gains `op.sum|diff|product:<numeric bindings>` and `op.count:att=<code>`
(`library/ops.go`, resolved in `statutory/ops.go`); nothing is evaluated as an expression. **Page setup**
(`statutory.PageSetup`, passed by `statutory.WithPageSetup(ctx)`): minimum size, margins, watermark zone; bundles of
builder formats use it via `govRenderPage` (the page setup of the version used). **Dry run** `(*statutory.Renderer).Inspect` returns cells and the
page plan without printing.

**Runtime layering.** Published builder formats are merged into a clone of the catalogue (`library.Clone` + `Merge`;
embedded catalogues never change); `s.libFor(orgID)` adds org-scoped formats (library, entry, preview, bundles and
applicability use it). Published rule versions layer over params.v1.json (`compliance.Overlay`,
`Engine.WithOverlay`); `s.comp` is a view over the layered engine. `returnsout` keeps the engine it was built with
(published rule versions do not reach return files until it reads `s.comp`). Template retirements stamp `valid_to`.

**For B.** `s.GovWorkflowToggle("require_approval_before_download")` returns the published GOV05 toggle. D's
release review (maker ≠ checker ≠ publisher, evidence bound to the content hash) is implemented in
`gov_releases.go` because B's approvals were not merged when it was built; B's approvals are org-scoped while
releases are platform-scoped, so unifying them (registering `layout_release` / `rule_release` subjects) is left for
phase 3.

**Obligation library.** `backend/rrlib/obligations.v1.json` encodes REGISTER_MASTER (1,519), RETURNS_MASTER (134),
APPLICABILITY_MATRIX, STATE_ACT_COVERAGE, RECOGNITION_SCHEMA and TEMPLATE_INVENTORY (2,170) from the owner's
workbook (`tools/owner_rr/build_obligations.py`; source sha256 recorded; owner_supplied_unverified; the xlsx is not
committed). Each obligation is linked to a library format when the form number and state match (HIGH); others are
REVIEW / LOW / NOT_FOUND and appear in the resolver queue (OPS-TPL-01) and the tenant resolver (CL-RUN-04).

**Date-wise versions.** Every publication carries `effective_from` (YYYY-MM-DD) and optional `effective_to`.
`POST /gov/releases/{id}/publish` takes `effective_from` (default: first day of next month), `effective_to` and
`acknowledge_locked_packs`; a past date over locked final packs of that format (H's `FinalPackLock`) answers 409
`backdated_over_locked_packs` with `locked_packs` until acknowledged. Publishing clips the version in force to the
day before and supersedes later-starting ones; rollback restores both. `GET /gov/releases/{id}/publish-preview
?effective_from=` returns the default date, the timeline and the locked packs per layout. A wage period uses the
version in force on its first day (else one that starts inside it): `s.govEntryFor(orgID, formatID, period)` is used
by bundles (`renderItem`) and the library preview (`?period=`); the library listing shows the version in force
today. Release items carry `timeline`, `changes_from_published` and `published_version`; `/gov/publications`
carries `effective_from`, `effective_to`, `layout_id`, `replaces_base`.

**Editing a published format.** `POST /gov/layouts/{id}/edit-published` `{publication_id, expected_revision}` starts a
new draft revision from that version's draft (409 `history_pruned` if gone); `/diff?from=published` and the submit
step show what changed against it.

**PG-17 (formats with no data bindings).** A bundle item whose layout has no column or header bound to employee or
wage data (only serial, signature, location, org, period or hand-filled columns) fails as blocked with code
`NO_DATA_BINDINGS` ("Layout has no data bindings … open it in the register builder") instead of printing an empty
register as done. `GET /gov/library/needs-bindings?q=` lists those catalogue formats (62 of 701 by this rule; the gap
row counted 94 with a looser definition) with the fixing draft's `layout_id`. `POST /gov/layouts` with
`{start: "copy", format_id, replace: true}` drafts a fix under the same format id (one open fix per format; a second
gets 409 `already_fixing` with `layout_id`); once published it overrides the catalogue entry from its effective date
(`library.Catalogue.Override` on a clone). **Everything editable in the builder** (owner, 20 Oct 2026): see the
register-layout section of CONFIGURATION.md. New: column `width_mm`, `no_wrap` and `total`; constant bindings
`const:<text>`; `page.print_profile` and `page.split_wide`; wide registers print in parts (`statutory/panels.go`);
organisation layouts' `applies` (locations, contractors) applied in the layered `Resolve`; `GET /gov/orgs/{id}/locations`,
`POST /gov/layouts/{id}/clone`, `start: "layout"`, explicit `confirm_replace`; obligation unlink and not applicable;
change kind `layout_verify` with `POST /gov/rr/assets/gazette`, and `GET /gov/coverage` counting verified layouts as
official. **For Q:** D changed only `renderItem` in `bundles.go` (version lookup
and the blocker); bundle presets are Q's. A preset that includes such a format will show it as blocked.

## Workstream F notes (validation rules and masters)

**Catalogue.** `GET /api/v2/validation/rules` (public) returns every rule (130 owner rules with the owner's ids, flags, exception bucket, message and fix hint, plus Records extensions), families and `counts.plan_cumulative` per plan. Source: `backend/compliance/rules/catalogue.v1.json`; owner encoding `owner_rules.v1.json` with its sha256 manifest.
**Masters.** `GET /api/v2/masters`, `GET/PUT /masters/{component_mapping|statutory_rates|company_policy|mw_rates|designation_mw}`, `POST /masters/{name}/upload` (xlsx sheet or csv), `GET /masters/template.xlsx`; `GET /masters/mw_rates?seed=1&state=` lists the owner minimum-wage rows to seed from. Stored behind the `rulesMastersRepo` interface (file store today), so a PostgreSQL store can replace it without changing the handlers.
**From B — component master.** Validation reads Component_Mapping_Master as the uploaded master with B's RUN07 classification (`s.componentMaster`) overlaid per earning/deduction key; fields confirmed in RUN07 win. Validation does not write to B's classification; it changes only through `PUT /facts/classification/{key}`.
**Run and bundle gates.** A rule with `stop_run` that fails sets `run_blocked` and `stop_run_by` on the validation report. A failing `register_blocking` rule makes bundle generation fail for its `registers_blocked` with "blocked by validation rule <id>: <message>" (`s.bundleRegisterBlock`, bundles.go).

## Workstream H notes (scope, evidence and records, insights, tasks)

**Screens.** CL-SCOPE-01..05, DRW-WHY-01, DRW-REQ-01, CL-RUN-03, CL-EVD-01, CL-REC-01..03, CL-REP-02, CL-REP-04, lock as
final on CL-REP-01, CL-INS-01..04, ADM-SCORE-01, ADM-ANOM-01, CL-TASK-01..03. Navigation: `frontend/src/v2/scope-nav.js`
(owner-sitemap items appended to the Prepare, Records and Work groups and to Organization/setup for the two settings
screens; MENU_CONFIG labels unchanged). Pages: `frontend/src/v2/pages/owner/`, code-split.

**Obligation source.** Registers come from D's `rrlib` (REGISTER_MASTER); `backend/platform/scope_library.v1.json` adds
only INPUT_SCHEMA, APPLICABILITY_MATRIX and STATE_ACT_COVERAGE (same workbook sha256; the loader refuses a mismatch).
A scope version joins, per location: owner register rows (status from establishment type, headcount threshold — met
when the matching registration is on file — and scenario), the engine's `Resolve` reasons for the matched library
format (act, state, form number), the returns calendar, licence/registration records from APPLICABILITY_MATRIX, and
display proof for each notice the notices engine applies. In Labour Code periods an old-law owner row of a repealed Act
is `superseded` (D-015); a return the calendar does not compute is `not_computed`, never "needs facts".

**API (all org-scoped, location-scoped, capability-checked).** `GET /scope/inputs`, `POST|GET /scope/versions`,
`GET /scope/versions/{id}`, `GET /scope/matrix`, `GET /scope/items/{id}[/why|/data-required]`,
`GET|POST /scope/overrides`, `POST /scope/overrides/{id}/revoke`, `GET|POST /scope/requests`,
`POST /scope/requests/{id}/withdraw`, `POST /scope/requests/{id}/decision`, `GET|POST /scope/applicability`,
`GET /scope/applicability/runs`; `POST|GET /evidence`, `GET /evidence/vault`, `GET /evidence/{id}/download`,
`GET /records`, `GET /records/binder.zip`, `GET /binder/tree`, `GET /packs`, `GET|POST /bundles/{id}/lock`,
`GET /binder/export.zip`; `GET|POST /insights/score`, `GET|POST /insights/score/config`, `GET|POST /insights/anomalies`,
`POST /insights/anomalies/{id}/ack`, `GET|POST /insights/anomalies/config`, `GET /insights/recommendations[.xlsx]`,
`POST /insights/recommendations/tasks`, `GET /insights/trends`; `GET|POST /tasks`, `GET|PATCH /tasks/{id}`,
`POST /tasks/{id}/comments|attachments`, `GET /tasks/sla`, `POST /tasks/sla/run`, `GET /tasks/chasers`,
`POST /tasks/chasers/{id}/read`. Lists take `limit` (≤ 500) and `offset` and return `next_offset`.

**Overrides and bundles.** An active hold/exclude on an obligation with a library format turns that format's item into
`held_by_scope_override` / `excluded_by_scope_override` in `not_rendered` when a bundle is created (`scopeApplyOverrides`,
one line in bundles.go). Exclusions need reason, notes and an evidence file; holds need evidence only for an exemption.

**To C — OPS-SCOPE-01.** Scope disputes are `ScopeChangeRequest`s. Karma decides them with
`POST /scope/requests/{id}/decision {status: under_review|accepted|rejected, note}` while acting in the client org under
its support grant; the capability is `scope.review` (karma_manager, karma_operator, support_operator). Accepting
"should not apply" records an exclusion bound to the request's evidence; accepting "should apply" revokes the active
override. `Repository.ListScopeRequestsAll(status)` lists requests across orgs for the queue; filter by active grants.

**Score.** `raw = start − Σ deduction[severity] × open findings − min(overdue_return × overdue returns, overdue_cap) −
min(missing_record × records without evidence, missing_cap)`; `score = max(0, min(raw, stop_run_cap while a blocking
finding is open, critical_cap while a critical finding is open))`. Defaults (owner screen spec): start 100; critical 10,
high 5, medium 2, low 1; stop-run cap 40; critical cap 59; overdue return 3 (cap 15); missing record 2 (cap 10). Engine
severity critical/error/warning/info counts as critical/high/medium/low; critical cannot be remapped. Findings are the
validation report at the org's plan tier (F's rule results); higher-tier findings are listed as not counted. Every
snapshot stores its config version and components, per company, location, Act and domain. Anomalies are warnings only.

**Tasks.** Due date from severity (critical 2, high 5, medium 10, low 20 days); a due-soon chaser the day before; a
daily overdue chaser to the owner (level 1); after 3 days overdue, administrators are chased (level 2). Chasers are
in-app only. Only the owner or a holder of `task.manage` closes a task. Finding tasks auto-close when a recomputed
snapshot of the same period no longer has the finding.

## Workstream N notes (compliance calendar, reminders, outbox, penalty reference)

**Screens.** CL-CAL-01 Compliance calendar, CL-CAL-02 Reminder settings, CL-CAL-03 Outbox, CL-CAL-04 Penalty reference
(`frontend/src/v2/alerts-nav.js`, pages in `pages/alerts/`), the "Due and overdue" widget on HOME02 and MySpace intents
`due_week`, `overdue_all`, `penalty` (`chat-alerts.js`). Capabilities: `alerts.read` and `alerts.subscribe` (every tenant role),
`alerts.configure`, `alerts.outbox`, `alerts.run` (tenant administrators).
**API.** `GET /alerts/calendar?from&to&view=month|year&location_id&entity_id&kind`, `GET /alerts/summary?days`, `GET|PUT /alerts/settings`,
`GET|PUT /alerts/preferences`, `GET /alerts/reminders`, `GET /alerts/outbox`, `GET /alerts/runs`, `POST /reminders/run`,
`GET|POST|DELETE /alerts/feed`, public `GET /alerts/calendar.ics?token=` (revocable; sha256 stored), `GET /alerts/penalties?family&q`.
**Sources, not copies.** The calendar is recomputed from the returns calendar (+ C's filing state), bundles and pack locks (H), notices
packs, location registrations (`registration_valid_to`, contractor `licence_valid_to`, BOCW end date), datasets, B's information
requests and H's tasks. Task due-soon and in-app chasers stay with H; N adds only email/WhatsApp copies of task reminders.
**In-app.** Reminders are E's notifications with `kind: "reminder"` and the new optional `user_ids` (addressed members only).
**Outbox mode.** `Notifier` adapters (SMTP, WhatsApp Cloud API) are configured only with every `RECORDS_SMTP_*` / `RECORDS_WHATSAPP_*` key
and `RECORDS_NOTIFY_LIVE=1`; until then messages stay "not sent — channel not configured" (GAPS PG-25). Storage: `DATA_DIR/alerts.json`
behind `alertsRepo`. Scheduler: `RECORDS_REMINDER_INTERVAL` (off when unset); idempotent per item, recipient, stage, channel and day.
**Return priority (shared with C's returns queue).** `ReturnPriorityScore(PriorityInput{DaysUntil, PenaltyFamily, Readiness,
Online}, PriorityWeights)` in `alerts_priority.go`: score = 100 × Σ weight × component / Σ weight over urgency (1 overdue, else
1 − days/horizon), exposure (1 sourced PF/ESI interest or damages, 0.7 other sourced, 0.4 unsourced), readiness (1 data pending,
0.2 ready) and mode (1 offline, 0.5 online); bands high ≥ 70, medium ≥ 40. Weights and horizon are org settings
(`ReminderSettings.priority`); `GET /alerts/priority/returns` lists open returns ranked. Return items in the calendar carry `priority`.
**Data-gap chasers.** T's readiness ledger (`readinessCalendar`, bridged in `alerts_bridges.go`) becomes `data_gap` items and the
`data_gap` reminder type; a gap that names the return it blocks marks that return `data_pending`. Links go to the MySpace card.
**Settings registry (K).** `GET /alerts/settings/schema` and `GET /alerts/internal/settings/schema` describe every key, default and
range (`AlertsSettingsSchema()`); `PUT /alerts/settings` and `PUT /alerts/internal/settings` store them versioned.
**Internal alerts (platform and Karma).** On V's parameter review (V owns cycles, quarterly items and close-outs; bridged in
`alerts_bridges.go`): lead-time, due-day, daily overdue and escalation alerts for each open minimum-wage cycle and each quarter's
checklist, to `compliance_author`, `karma_manager`, `karma_operator`, `platform_admin` (settings: recipients, lead days, escalation
days and roles, per-state rate owner, quarterly close days N). The first alert opens an H task for the owner (rates and release
links); later alerts go into its history; V's close-out closes it. A published cycle notifies each tenant org with a location in the
state ("Revised minimum wages for <state> effective <date>; re-validate <period>"), listed at `GET /alerts/mw-notices` with
`POST /alerts/mw-notices/{id}/revalidate` (validation.run). `s.AlertsMWPublished(key, state, effective, period)` may be called by any
publishing path. Screen CL-CAL-05 Internal alerts; capabilities `alerts.internal`, `alerts.internal.configure` (platform admin).
**To R.** Set `ownerPenaltyMatrixLoader` (alerts_penalties.go) to return the G_PENALTY_MATRIX rows; the penalty screen then shows them
beside the public-source entries as owner_supplied_unverified.

## Workstream O2 notes (amendments after lock)

**Model.** `PackAmendment {id, original_bundle_id, amended_bundle_id, number, reason, reference_kind, reference, dataset_id,
original_dataset_id, changes{rows_added, rows_removed, rows_changed, fields_changed, employees_changed, examples}}`
(`store_amend.go`, `fileState.Amend`). `POST /packs/{id}/amend` (pack.lock) works only on a pack H has locked as final, needs a
reason, a reference kind (late_data | arrears | court_direction | inspector_direction | authority_direction | error_correction), a
reference and a changed dataset version holding the pack's periods with at least one changed row; it creates a new bundle with the
original's request on that dataset. The original bundle, ZIP and lock are never touched. `GET /packs/{id}/amendments` (chain,
`delivery_target` = latest approved version, delivery history per version, `flagged_returns` = filed/acknowledged returns of the
original's locations and periods marked `may_need_revision` with a link); `GET /amendments/{id}`.
**Printing.** The amended bundle carries `origin.amends`; every page footer reads "Amended version N of <original>, dated …,
reason …" (`amendStatusText`, one line in `renderItem`) and the ZIP gains `AMENDMENT.txt` with the change summary (one hook in
`assembleZip`).
**To B.** Approval subject `pack_amendment` (registered from `amend.go`): version hash binds the amended manifest, reason and
reference; maker ≠ checker and delivery's `approval_required` apply unchanged.
**To C.** `flagged_returns` is computed from the returns calendar status; the workbench may show the same flag from it.
**Screens.** Repository: "Amend" (locked original, `pack.lock`) and "Versions" on each bundle row (`components/owner/PackAmend.vue`);
O2-NTC-01 Notice display proof (`/records/workspace/notices/proof`) and O2-YE-01 Year-end consolidation (`/records/workspace/year-end`)
in the work group (`o2-nav.js`, `pages/o2/`).

**Display-notice proof.** `NoticeProof {id, location_id, item_id, lang, displayed_on, captured_at, fingerprint, sha256, status:
pending|accepted|rejected, review_note}` (`notice_proof.go`, `fileState.Proofs`; photos in `DATA_DIR/notice-proofs/<org>/<id>.bin`).
`GET /notices/proofs/coverage[?location_id]`, `GET /notices/proofs[?status&location_id]`, `POST /notices/proofs` (multipart, evidence.write:
hDetectKind then decode and re-encode, so no EXIF/XMP/ICC survives; capture date read from EXIF first; longer side ≤ 1600 px; JPG or PNG
only), `POST /notices/proofs/{id}/review {decision: accept|reject, note}` (pack.lock; reject needs a reason; the uploader cannot review),
`GET /notices/proofs/{id}/photo`. Coverage per applicable notice (notices engine `Decide`): proven | expiring | expired | renewal_needed |
pending_review | rejected | missing. `renewal_needed` = the notice's content fingerprint (its templates' merge fields and lists: wage rates,
holidays, address …) differs from the one at upload. **To K:** cycle and expiring window are registry keys `notices.proof_cycle_days`
(default 365) and `notices.proof_reminder_days` (default 30), org-settable with `organization.manage`. **To N:** missing, expiring,
expired, changed and rejected proofs are calendar items of kind `notice` (`nproof:<location>:<item>`, one line in `buildCalendar`), so
N's reminder rules, lead days and outbox apply. **To H:** inspection packs (`request.inspection` set) carry the accepted photographs as
`annexure/display-proof/<location>/<item>_<lang>_<date>.<ext>` with `INDEX.txt` (one hook in `assembleZip`).

**Year-end consolidation.** `GET /yearend/overview?basis=fy|cy&year=&location_id=` (repository.read): twelve months per location with the
chosen source (newest locked pack covering the month, or its approved amendment's dataset, else the newest dataset holding rows; earlier
consolidations are never read), completeness (`missing_months`, `unlocked_months`, `amended_months`, monthly registers `never_generated`),
year-on-year figures (distinct and average headcount, Σ gross, Σ net, Σ OT hours, Σ leave days, free-tier findings) with change and per cent,
annual registers (Q's `annual` filter) and year-end returns (C's workbench forms: calendar-year forms end in December, other annual forms
in March, half-yearly in June and December). `POST /yearend/builds {basis, year, location_ids?}` (output.create) stores a consolidated
dataset (`origin: consolidated`, provenance per month) and starts the annual-register bundle for the year's last month with origin
`{preset: annual, filter: annual}`; `GET /yearend/builds`. Returns open in the workbench with `POST /workbench/drafts {form_id, location_id,
period}`, which picks the consolidated dataset (most rows). **To Q:** two quick presets of kind `yearend` (`yearend_registers`,
`yearend_returns`) whose summary is the last financial year's completeness and whose action opens the year-end screen.
## Workstream P notes (layered applicability)

Model and sources: `docs/research/APPLICABILITY_MODEL.md`. Per-Act appropriate government: `backend/compliance/sphere.v1.json`
(provenance records_research_unverified). `compliance.ResolveLayered` groups registers as Company-level / Location /
Contractor with `why[]` per register. API: `/applicability/sphere`, `/entities/{id}/applicability-defaults`,
`/locations/{id}/applicability-settings`, `/entities/{id}/applicability-layers?period=`.

**To A.** P stores its defaults and location overrides in its own entity doc `applicability_layers` (no change to your
`profile`/`settings` docs; they are read as fallbacks: industry tags, AG default, headcounts; settings `ag_overrides`).
Additive UI: one card in `CompanySettings.vue`, one card in `LocationDetail.vue`, a tab "Applicability" (route
`CL-APP-01`, `/organizations/:id/applicability`) in `CompanyTabs.vue`/`routes.js`/`pages.js`; the tab list assertion in
`tests/v2-org-portfolio.test.js` gained 'Applicability'. Contractors are read from the location profile and
`Location.Contractor`.
**To F.** `workforce.Employee` gains `mw_scheduled_employment` and `mw_appropriate_government` (central|state), as
optional Employees columns of the upload (with mapping synonyms). Call
`compliance.ResolveEmployeeMW(emp, loc, "YYYY-MM-DD", nil)` → `{act, government, government_source, area ("Central" or
the State), scheduled_employment, scheduled_source, zone, zone_source, skill, skill_source, basis}`; pass a
`*MWLocationDefault` (from `compliance.MWDefaultFor`) to use the location's per-Act decision and industry. When
`loc.AGByAct` is set it is used; otherwise `loc.AppropriateGovernment`, else State.
**To T.** Take the scope from `LayeredResult.groups[].registers[]` with status `applicable` or `to_confirm`;
`format_ids` lists the library formats (empty when no format renders the owner row).
**To H.** `Resolve` honours `Location.AGByAct` (json "-", never stored) when set; with no map nothing changes.

## Workstream F — Code on Wages 50% rule: restructure on wages.complymgmt.ai (hand-off)

**What.** Wherever the s.2(y) / 50% finding appears (check `PLAT_WAGE_DEFINITION`, rule `COW-001`), the card "Restructure on wages.complymgmt.ai — 3 steps" (`frontend/src/v2/components/WagesRestructure.vue`): (1) download the restructuring workbook, (2) open the wages site and upload it, (3) bring the returned structure back, which re-validates. Records sends nothing to the other site.
**Where it is shown.** Validation results (with the finding group, and in "More findings are available" below Platinum), RestructurePanel, advisory (B: AdvisoryStep under the restructuring section), insights recommendations and the anomaly report (H: new category `excluded_pay`, fed by the engine finding; saved anomaly configurations get new default categories appended), MySpace (intent "restructure my wages" → card `restructure`). **Readiness ledger:** no screen exists yet; its owner should render `<WagesRestructure :dataset-id :period :affected />` next to the s.2(y) row.
**API.** `GET /api/v2/restructure/handoff` (public: url, host, steps, tier_required), `GET /restructure/workbook.xlsx?dataset_id&period` (validation.run, Platinum; sheets Read me / Employees / Components / Component structure; employee codes only), `POST /restructure/import` (fact.write; the "Component structure" sheet as xlsx or csv; each changed row becomes the organisation's component decision, the same record RUN07 writes, note "brought back from <host>").
**Address.** CMS block `wages.url` (ADM01) when published, else `RECORDS_WAGES_URL`, else `https://wages.complymgmt.ai`; http(s) only. **To I:** when the module connector for wages.complymgmt.ai lands, the card should take its entitlement and deep link from the connector and keep the manual three steps as the fallback.
**Tier.** Below Platinum the card shows "available on Platinum" with the link; the workbook download is refused (402) server-side.
**Fix included.** With the real engine `s.comp` is the governance view, which did not pass `WithWageClassification` / `WithMasters` through; RUN07 decisions and validation masters were silently ignored. The view now delegates both (wages_handoff.go); the round-trip test runs on the real engine.
**Plan statement (D-020).** Reports below Platinum carry `not_on_plan` (per family: rules not included and the plans that include them) and `plan_statement` ("… This is not a full check."), shown in the results and the MySpace validation card.
**Categories.** Every rule has `category` (statutory | arithmetic | logical | data_quality | cross_domain); reports carry `categories` summaries, findings carry `category`, `GET /validation/rules` returns `categories` with per-plan counts.

## Workstream V notes (parameter freshness and review cycles)

**Data.** `backend/compliance/freshness.v1.json` (one entry per parameter family and jurisdiction: as_of,
covered_through, last_verified, next_expected_revision, cycle, research result, conflicts), `mw_calendar.v1.json`
(minimum-wage revision calendar: cycle, basis, last notification seen, effective date held, for 36 states/UTs and the
Central sphere) and `rules/research.v1.json` (researched rows, provenance `records_research_unverified`, sources with
sha256, conflicts with owner values, unreachable sites). Generated by `tools/freshness/build_freshness.py`; report in
`docs/research/FRESHNESS_REPORT.md`. Go: `compliance.FreshnessEntries/FreshnessFor/FreshnessStatus/FreshnessView`,
`compliance.MWCalendar/MWCycleStatus/QuarterlyReviewItems`, `compliance.Research()`.

**API.** Public `GET /freshness` (no tenant data). Platform org only: `GET /admin/freshness` (`freshness.read`),
`POST /admin/freshness/review` (`freshness.review`), `GET /admin/freshness/reviews`, `POST /admin/freshness/reviews/close`
(JSON or multipart with `file`; minimum wages close as `published` with a published GOV04 release carrying
`min_wage.monthly` rows for the state, or `no_revision`; quarterly items as `updated` or `confirmed_unchanged`; a https
source is always required), `POST /admin/freshness/quarterly/run`, `GET|PUT /admin/freshness/settings`. Screen
ADM-FRESH-01 `/records/workspace/admin/freshness` (administration › platform, governance › govern).

**To F (validation).** `ValidationReport.freshness` lists the families a run used, with status and `stale_for_period`.
Two small hooks in F's files: `c.noteFresh` in `c.use` (validate.go) and, in `mwFloor` (rules_mw.go), a researched row
is consulted only after the owner tables have no row in force on the date (step 2b), before params.v1.json. Owner rows
always win; a research row prints "[researched rate, not owner-verified]".

**To N (alerts).** One close-out route only: freshness close-outs live at `POST /admin/freshness/reviews/close`
(`handleFreshnessClose`, freshness_reviews.go); N's `/alerts/freshness/{id}/close` (`handleAlertFreshnessClose`) closes
N's checklist entries and should not record a second parameter close-out. Wire N's sources to V:
`alertsMWRevisionSource = func(s *Server) []MWRevisionExpectation` from `s.FreshnessMWExpectations()` (state, label,
expected date, source, status, item id; a watched date no longer listed has been closed here) and
`alertsFreshnessSource` from `FreshnessReviewFamilies()`. V also posts in-app "Parameter due for review" notifications
(kind `reminder`) to the platform org once a week per due/stale family (`s.FreshnessReviewNotify`) and one per
quarterly batch (`s.FreshnessQuarterlyEnsure`, idempotent; safe for N's scheduler to call).

**D-022 (20 Oct 2026).** All conflicts resolved: notified Karnataka (22 May 2026) and Haryana rates prevail in `mwFloor` step 2a (owner rows kept for history); the EPFO extension is applied as the effective due date in `addUniverse` (returns_universe.go, original date in the note; R's conflict test updated); switch date 21 Nov 2025.

**To R / N (returns calendar).** Conflict VC-014: EPFO extended the September 2026 ECR / PF remittance to 31 Oct 2026
(circular 13.10.2026, secondary); the owner calendar row has 15 Oct 2026. Not changed by V.

**To K (settings).** Review settings (upcoming N days, overdue M days, quarter start months, per-state cycle overrides)
are stored in `DATA_DIR/freshness_reviews.json` behind `freshnessReviewStore` until the settings registry carries them;
keys `upcoming_days`, `overdue_days`, `quarter_start_months`, `cycles`.

## Workstream T notes (tailored input template, register readiness ledger)

**Template.** `GET /templates/input.xlsx?scope=…`, `POST /templates/input.xlsx`, `GET|POST /templates/requirements`, `POST /templates/check`
(`template_tailored.go`, details in `INPUT_TEMPLATE.md`). Applicable outputs whose layout has no data bindings (PG-17) are listed as
`unbound_layouts`, never asked for in the template.
**Readiness ledger.** `GET /readiness/ledger` (read), `POST /readiness/refresh` (stores the scope's snapshot, announces outputs that became
possible: in-app notification `kind: readiness` and an assistant message with card `readiness_unlock` in the user's MySpace conversation),
`GET /readiness/question` (next small group), `POST /readiness/answers` (new dataset version, provenance "supplied in chat by <user>",
through B's `applyAnswers`), `POST /readiness/declarations` ("none this period" per event sheet, location and month; each stored as a
`RecordEvidence` with `subject_type: declaration`), `POST /readiness/requests` (B's `InfoRequest` with `bundle_id` empty and `dataset_id`
set; answered and accepted through B's `/requests/{id}/answer|decision` unchanged). State in `DATA_DIR/readiness/<org>.json`.
**To N — reminders.** `s.readinessCalendar(orgID, inWindow, today)` returns pending readiness groups as `missing_data` calendar items
(id `rdy:<dataset>:<group>`, due seven days after the group was first seen, link to the dataset page); N's `alertsReadinessSource`
bridge (alerts_bridges.go) turns them into `data_gap` items, so N's rules, stages and channels apply unchanged. Its chat links
(`/myspace/records?readiness=<dataset>:<group>`) open "Complete my data" in MySpace. Groups sent as requests are chased through the request (`alertsRequests`).
**To B.** Requests created from the ledger have no bundle: the requests screen should open them from the dataset
(`/records/workspace/data?dataset=<id>`) when `bundle_id` is empty; N's request reminders already link there for such requests
(one line in `alertsRequests`).

## Workstream R notes (state coverage, returns universe)

**Register coverage.** `backend/rrlib/coverage.v1.json` (schema `records-state-coverage-v1`, regenerated by
`go test ./rrlib -run TestCoverageFile -update`, which also writes `docs/research/COVERAGE_BY_STATE.md`) resolves every
REGISTER_MASTER obligation: `status` (printable_ready | central_form_fallback | owner_generic_template |
linked_not_printable | review_needed | missing), `method`, `format_id`, `bound_columns`, `rule_id`,
`central_sphere_format` and, for missing rows, the reason and what was tried. Go: `rrlib.Resolve(lib, formats, j)` /
`ResolveWith(..., check)`, `rrlib.LoadJurisdictions()`. Rules and blockers with their sources (URL, retrieval date,
sha256) are in `backend/rrlib/jurisdictions.v1.json`.
**To D.** The matcher's HIGH needs form number and state but not the Act: 412 of its 673 HIGH links point to another
Act's format. Coverage requires the Act; the resolver queue can read `coverage.v1.json` for a deterministic link and
its method. `rrlib.ActCode` now maps POSH (was code_oshwc), EoC 2017, Child Labour and Employment Exchanges, and
`normState` aliases the A&N, J&K and DNH&DD spellings.
**Formats added.** `library/catalogue.researched.v1.json` (origin `researched_official`: six Puducherry CLRA forms from
labour.py.gov.in) and `library/catalogue.ownertpl.v1.json` (origin `owner_template_v3`: 2,065 layouts of the owner's
Register Template Library v3, generic, not official specimens), both built by `tools/coverage/build_layouts.py` and
merged in `library.Load()`. Both are old-law (`valid_to` 2025-11-20).

**Returns universe.** `backend/compliance/returns_universe.v1.json` (372 obligations keyed jurisdiction|Act|form|filer,
from the owner's PanIndia Returns Universe v1 sheets A-F plus RETURNS_MASTER; built by
`tools/owner_rr/build_returns_universe.py`; report `docs/research/RETURNS_UNIVERSE.md`). Every due text carries a
formula (`compliance.ParseDueFormula`; grammar in `returns_universe.go`). `ReturnsCalendar` adds universe items
(origin `owner_universe_rule`) where they add a date, corroborates an item of the same Act on the same date, and
reports obligations whose applicability Records cannot tell as unsupported. Dated extensions
(`extensions`, e.g. EPFO's 31 Oct 2026 for the September 2026 ECR, VC-014) are written into the `conflict` of the
item they concern; the owner's calendar row is not changed.
**Prescribed return formats (to C).** `backend/compliance/returns_formats.v1.json` (built by
`tools/returns_formats/build_formats.py`; `compliance.ReturnFormats()`) holds return formats transcribed from the
notified rules in the returns form editor's structure (`spec` = `RFSpec`), each with its rule, source URL, retrieval
date and sha256, plus the portal upload files and the returns whose format was not obtained.
`platform/returns_formats_researched.go` lays them over desk returns that have neither a generator nor an owner
template (`rdApplyResearched`, matched by Act, state and form number; the return keeps its name and form). Such
returns have `form_status: researched_unverified`; they count as verified only after the editor's maker-checker
verification. `form_status` (verified | generator | owner_template | researched_unverified | owner_fields | generic)
is in every `/returns/universe` item. Coverage: `docs/research/RETURNS_FORMATS.md`
(`go test ./platform -run TestReturnsFormatsReport -rfupdate`).
**To N (penalties).** The owner's G_PENALTY_MATRIX is in `backend/compliance/penalty_matrix.v1.json` (schema
`records-penalty-matrix-v1`, 23 rows, verbatim text, `act_code` per row, provenance owner_supplied_unverified,
workbook sha256). N's penalty library can read it with `encoding/json`; it is not legal advice.

## Workstream F — value states, calculation traces, leave law per location, central minimum wages

**To B — value states on the upload path (BRD R07.05–R07.09).** `workforce.ParseValueState(cell) (value, state)` reads a cell as uploaded: blank → `blank`; `0`/`0.00` → `zero`; `NA`, `N/A`, `not applicable` → `not_applicable`; `withheld` → `withheld`; `unavailable`, `not available`, `NAV` → `unavailable`; a leading `?` or trailing `(unverified)` → `unverified` (value kept). Store the value as today and, when the state is not the one the text implies (not_applicable, withheld, unavailable, unverified), record it in `MonthRecord.ValueStates[field]` with canonical field keys (`gross`, `total_deductions`, `net_paid`, `days_payable`, `days_worked`, `rate_of_wages`, `ot_hours`, `earn.<key>`, `deduct.<key>`). Validation then treats each state as itself: blank is missing (REGI-098), not applicable is not missing, withheld and unavailable make the rules that need the value **not checked** with the reason, and a rule that passes on unverified values is **partly checked** ("values not yet verified: gross (E1 2026-08)").
**Calculation traces (R09.08).** Findings of computed checks (gross, deductions and net arithmetic, employee PF, employee ESI, minimum wage rate and pro-rata, overtime) carry `trace`: formula, operands (field, value, value state, record source · field), parameters (key, value, effective dates, provenance status, rule id), intermediate steps, rounding stage and precision, result. Shown under "How this was calculated" in the validation results; the advisory workbook (`GET /api/v2/advisory/report.xlsx`, B) gains a "Calculation traces" sheet in its detailed versions.
**Leave law per location.** `rules_leave_regime.go` picks the leave law for each location and period from its establishment type: factory → Factories Act s.79 to 20 Nov 2025, OSH&WC Code s.32 from 21 Nov 2025; shop/commercial → the state's S&E row (owner leave matrix); contractor site → the site's type, else "leave law not known". New rule LEAVE-007 (leave due paid on leaving).
**Central-sphere minimum wages.** Employees whose appropriate government is the Centre (P's `ResolveEmployeeMW`) are checked against `rules/central_mw.v1.json`. **To V (freshness):** new source files `backend/compliance/rules/central_mw.v1.json` and `backend/compliance/rules/central_mw.SOURCE_MANIFEST.json`, produced by `tools/central_mw/encode_central_mw.py`; revisions are due every 1 April and 1 October (the October 2026 VDA rests on one secondary table; April 2025 – March 2026 is not on file).

## Workstream Y notes (contractor compliance for principal employers)

**Model.** An engagement is A's `Contract` in a contractor tenant. The principal employer reads it through A's
`principal_employer` role (scoped to its sites); no other principal-employer role exists. Roles and capabilities (`roles.go`,
block "phase 2: contractor compliance"): `cc.read` (principal_employer, contractor_admin, contractor_preparer, contractor_user),
`cc.portal` uploads (contractor_admin, contractor_preparer, contractor_user), `cc.review` accept/reject (principal_employer only, so
the contractor never approves its own documents), `cc.invite` and `cc.configure` (contractor_admin). New role `contractor_user`
(workspace `contractor_portal`): an invited external user who sees and uploads only for the contracts on its access list.
**API (under /api/v2).** `GET /cc/dashboard?period=`, `GET /cc/contracts/{id}?period=` (items, reasons, six-month trend, advisory
recommendation hold | release_with_conditions | release, documents), `GET /cc/report.pdf|report.xlsx?period=` (advisory print path:
pinned fonts, Karma K, Chromium; XLSX formula-neutralised), `GET /cc/portal/contracts?period=`, `POST /cc/contracts/{id}/documents`
(multipart `file`, `period`, `item_key` and the item's fields: amount + paid_on, valid_from/valid_to, headcount, reference; H's
`hDetectKind` and evidence byte store), `GET /cc/documents/{id}/download`, `POST /cc/documents/{id}/review {decision, note}`,
`POST /cc/contracts/{id}/invite {email, name, initial_password}`.
**Checks.** Per item: present, for the period, valid (validity covers the month), not rejected; pending until its due day. CLRA
licence in force (an uploaded licence's validity and worker limit override the site profile) and deployed ≤ limit; PF and ESI challans
against employee deductions plus employer contributions in the wage records (employees' share only when employer figures are absent);
minimum wages via F's engine (`Validate` at premium tier, family `wages_minimum`) on the contract workers; wages paid by the due day.
**To K.** Settings are entries of K's registry, area "Contractor compliance": `cc.checklist_enabled`, `cc.due_days`, `cc.wage_due_day`,
`cc.challan_tolerance_inr`, `cc.expiry_warn_days`, `cc.rag_thresholds`, `cc.hold_on_red` (org value: `cc.configure`). They are
appended to `settingDefs` from `ccompliance_store.go`'s init; no edit to K's files.
**To N.** Calendar kind `contractor_item` (reminder kind `contractor_items`) from `ccCalendarItems` (one line in `buildCalendar`, one
case in `alertsReminderKindOf`). Items are addressed to the contractor's team, the invited users of that contract and the site's
principal employer; N's run delivers in-app live and email/WhatsApp into the outbox.
**One principal-employer account across contractor tenants.** A company tenant's administrator issues a one-time link code
(`POST /cc/pe/link-codes`, `cc.pe.manage`; 7 days; sha256 stored); the contractor's administrator redeems it choosing the contracts
to share (`POST /cc/links {code, contract_ids}`, `cc.invite`) — the consent. The company then reads only those contracts
(`GET /cc/pe/dashboard`, `/cc/pe/links/{id}/contracts/{cid}`, `/cc/pe/documents/{id}/download|review`, `/cc/pe/report.xlsx`; `cc.pe`).
Either side revokes (`DELETE /cc/pe/links/{id}` or `/cc/links/{id}`); access ends at once. Issue, consent and revocation are in
both tenants' audit logs. Screen CTR07.
**Statutory files, not typed figures.** A PF challan upload carries the EPFO ECR 2.0 text file (`ecr`; 11 fields per line separated
by `#~#`: UAN, name, gross, EPF, EPS, EDLI wages, EPF, EPS and EPF-EPS difference remitted, NCP days, refunds) and an ESI challan the
ESIC monthly contribution file (`esic_file`, the portal template as XLSX or CSV); the amount is their total, and each member is
reconciled per worker (UAN or IP number) with the wage records. Malformed files are refused with each problem named by line or row.
ESI shares use the governed `esi.employee_rate` / `esi.employer_rate` (rounded up to the rupee). The challan or TRRN receipt is the
proof file; its PDF is not parsed.
**Bulk (U).** Kind `contractor_documents`: one row per engagement, month and item with the stated details; the proof file follows on
the portal (the item shows "proof file not uploaded yet"). PF and ESI rows are refused (they need the files).
(today one principal-employer login per contractor tenant); ECR file parsing (amounts are stated by the uploader).

**F — grouped findings (PG-L08). To B (upload path):** set `Dataset.MappedFields` to the canonical fields the column mapping bound (`emp.<field>`, `month.<field>`, `earn.<key>`, `deduct.<key>`, `attendance`, `earnings`). With it, a repeated finding on an unbound field says "Column not mapped: …"; without it, the engine infers it only when no record of the upload has the field ("Column not mapped or empty: …"). `POST /validations` groups by default (`count`, `employees`, `members`, `cause` on the finding; `findings_before_grouping` on the report); send `"group": false` for individual findings. Advisory, insights and scores still receive individual findings.

**F — grouped findings streamed (26 October 2026).** A grouped `POST /validations` is built while findings are emitted: `workforce.GroupedValidator.ValidateGrouped(ds, locs, periods, tier, GroupOptions{Min, Spill})` writes every finding and every member of a group as JSON lines to the spill. The report carries `export_id`, and a grouped finding in it no longer carries `members`. `GET /validations/exports/{export_id}.csv` returns every finding, one row per employee; `?group=<finding id>` returns one group. Exports belong to the organisation (404 otherwise), are kept 24 hours and at most 20 per organisation. Findings, ids, order, counts and blocks are identical to `GroupFindings(Validate(...))`. An engine without the interface falls back to that path. `"group": false` is unchanged.

## Workstream K notes (settings, providers, two-factor sign-in)

**To U (OCR).** Read the OCR provider through `s.OCRSettings() (OCRSettings, bool)` (`platform/providers_send.go`):
`ok=false` means nothing is stored and the engine keeps its own defaults; otherwise honour `Enabled` (off = do not run
OCR), `Mode` (`default` = the in-deployment engine, `vision` = the model endpoint), `Languages` (Tesseract codes such
as `eng+hin+kan`), and for vision `VisionURL` with `VisionKey` (already resolved from its env/file reference; never log
or return it). Vision mode sends client documents to a third party and is off unless the owner approved the provider.
**To everyone sending messages.** Use `s.alertsNotifiers()["email"|"whatsapp"]` and `s.smsNotifier()`; they read the
stored providers (environment as fallback) and send only when `RECORDS_NOTIFY_LIVE=1`. Links use `s.publicBaseURL()`.
**Two-factor sign-in.** `POST /auth/login` answers `{mfa_required, challenge, methods}` for enrolled users; the client
finishes with `POST /auth/mfa/verify {challenge, code}` (TOTP, recovery or emailed/SMS code; `POST /auth/mfa/otp`).
Account screen CL-SEC-01 (`/auth/mfa`, `/auth/mfa/enrol`, `/enrol/confirm`, `/recovery-codes`, `/disable`;
`/auth/mfa/reset/{user}` for administrators). A route may answer 403 `mfa_enrolment_required` when the organisation
blocks unenrolled required users.

## Workstream U notes (bulk uploads, intake formats, OCR, upload limits)

**Bulk imports.** `/bulk/{kind}/template.xlsx|imports|imports/{id}|errors.csv|results.csv|commit` for 11 kinds
(`docs/project/BULK_UPLOADS.md`). A new kind registers a `bulkKind` (`bulk_import.go`) whose `Plan` calls the owner's
validators and saves through the repository it is given (`FileStore.Batch`, `store_bulk.go`, all-or-nothing). Row cap:
the lower of the kind's own cap and `uploads.max_rows`. `hBuildTask` (H) validates a task without saving it.
**Every tabular upload** passes `intakeServe` (`intake_formats.go`) before its handler: password-protected files,
control totals, .xls/.xlsb/.ods conversion, DOCX/HTML/PDF tables and OCR. A handler receives an .xlsx; `intakeInfo(r)`
gives the intake summary. Add a new upload route to `intakeRoutes`.
**Limits** are K settings (Uploads area, sensitive): `uploads.max_bytes|max_columns|max_rows|max_cells`; read
`s.uploadLimits(orgID)` (columns, rows, cells) and `s.kUploadMax(orgID)` per organisation (D-028) and pass the limits to the reader (`readXLSX(data, lim)`, `readXLSXSheets(data, want, lim)`, `csvToRaw(data, lim)`, `mapStageRows(…, lim.Rows)`); without them the defaults apply. Never constants. Column mapping (B) now follows `uploads.max_rows` (was 5,000).
**Staged mapping cells (to B).** `PutMappingSession` writes `Raw`/`Cells` to `DATA_DIR/mapping/<org>/<id>.cells.gz`
(`store_mapping_cells.go`); `MappingSession(org, id)` returns them; `ListMappingSessions` returns metadata only (no
cells) — load a session by id when you need its cells (`batchSessions` does). Data rows share the raw rows' memory, so
change a cell through `Raw` and `Cells` together.
**OCR.** Values read by OCR carry confidence and provenance; flagged values block conversion of their mapping upload
(`ocr_unconfirmed`) until confirmed (`/intake/ocr`). K's provider (`s.OCRSettings()`) wins when stored: off, languages,
or vision mode.
**To the AI workstream (vision model).** When the open-source vision model (e.g. Qwen2.5-VL 7B) is deployed, expose it
as an OpenAI-compatible `POST …/v1/chat/completions` over HTTPS that accepts a user message with a text part and an
`image_url` part (`data:image/png;base64,…`), `temperature: 0`, and returns the reply in `choices[0].message.content`;
U's prompt asks for JSON `{"rows": [[…], …]}` with the header row first. Records sends the bearer key from the provider
reference. Then run, and paste the numbers into BULK_UPLOADS.md §5:
`python3 -I tools/ocr_bench/make_scans.py /tmp/ocrbench 5` and
`RECORDS_OCR_BENCH_DIR=/tmp/ocrbench RECORDS_OCR_BENCH_VLM_URL=https://…/v1/chat/completions RECORDS_OCR_VLM_KEY=… RECORDS_OCR_BENCH_VLM_MODEL=<name> go test ./platform -run TestOCRBenchmark -v`
(Tesseract runs too when it is installed). Tell U the endpoint and the results; U then sets
`intake.ocr_vlm_url` / the OCR provider through maker-checker.

## Workstream AI notes (self-hosted models, the AI service; D-026, AI.md)

**The AI service.** `POST /svc/ai/v1/{classify-document, extract, check-format, check-completeness, map-headers,
classify-allowance, qa, summarise}` on Z's shared host (SERVICES.md §2.3; spec `backend/aisvc/openapi.json`, also at
`GET /svc/ai/v1/openapi.json`). Every response is `{result, status, confidence, reasons[], citations[],
needs_human_confirmation, label, model, latency_ms}`. Go callers use `aisvc.Client` over `svc.Client`. Refusals:
`409 ai_off` (use the rule-based path), `429` rate limit, `403` scope, tenant or `on_behalf_of`. Records' `/ai/*` screen
routes call this service through the host (`s.aiService()`), never a model.
**To Document Review.** Orchestrate `documents/classify` → `documents/extract` (images) → `documents/check-format` (the
library format's columns) → `documents/check-completeness` (required fields, expected employees). Only
`check-completeness` is rule-based (`needs_human_confirmation: false`); everything else needs a person to confirm.
**To U (OCR).** The OCR provider's vision mode now carries `vision_url` as an OpenAI-compatible base (…/v1; `ocrVLM`
appends `/chat/completions` when missing) and `vision_model` (`OCRSettings.VisionModel`, default
`qwen2.5-vl-7b-instruct`). The AI service's `documents/extract` and the Data page's scan reader use the same vision
model; U's Tesseract intake stays the default for uploaded scans. The `ai-vision` compose profile serves the model; benchmark numbers are in AI.md.
**To B and F (classification).** `POST /ai/classify {name, key?, dataset_id?, period?}` suggests the component, its
s.2(y) treatment with clause and its PF and ESI treatment with citations (`aicorpus/allowances.v1.json`); the facts step
shows it as "AI suggestion" and "Use this suggestion" only fills the decision form. Saving the decision stays
`PUT /facts/classification/{key}` (client-scoped), and the payroll name is learned as a synonym (S).
## Workstream DR notes (Document Review service)

Full description: `docs/project/DOC_REVIEW.md`. **To every module:** call `/svc/docreview/v1` on Z's framework with an
account in `RECORDS_SVC_ACCOUNTS_FILE` (scope `docreview:*`, the Records organisations as tenants, a webhook secret for
callbacks): `open` a submission with a checklist, `upload`, `review` (or a `review` job), `status`, `remarks`. Participants
answer on the MySpace card (`doc_review`); an external user invited by email gets role `docreview_guest`. **Uses Z's
services:** reconciliation and validation through Records' client at the submission's verified tier. **To the AI
workstream:** implement `DRClassifier` and call `Server.SetDocReviewClassifier`; answers need a confidence and reasons
and never override the uploader's label. **To everyone:** the MySpace transcript routes now need `myspace.use`, granted
to every role holding `workspace.read` (`platform/zzz_myspace_caps.go`) and to the external roles `contractor_user` and
`docreview_guest`. **Y:** `POST|GET /api/v2/cc/contracts/{id}/document-review` uses the service through the client
(`docreview_cc.go`).

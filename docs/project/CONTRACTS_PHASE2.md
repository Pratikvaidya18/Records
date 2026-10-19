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
- Commit trailers as usual; push to `claude/records-baseline-and-pilot`.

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

## Workstream B notes (approvals, facts, requests, advisory, delivery, mapping)

**Approvals (all).** `GET/POST /api/v2/approvals`, `GET /approvals/{id}`, `POST /approvals/{id}/decision {decision: approve|reject|request_changes, note, expected_version_hash?}`, `POST /approvals/{id}/withdraw`, `GET /review/subjects/{type}/{id}` (review state preview → submitted → approved → released). Subject types bundle, return_generation, notice_pack are built in. **To D:** register `layout_release` / `rule_release` with `registerApprovalSubject(type, resolver)` (approvals.go; the resolver returns the current version hash) and call `s.requestApproval(a, approvalReq{...})`; maker ≠ checker and stale-version checks then apply. The bundle download gate reads both the org setting (`PUT /review/settings`) and D's published workflow toggle `require_approval_before_download`.
**To C.** RUN10 "Request a Karma advisor" calls C's `POST /api/v2/service/requests` `{type: "advisory", title, notes, subject: {bundle_id?, period}}`; B adds no service-request model.
**To F — component master.** `GET /api/v2/facts/classification` returns, per earning and deduction key, the org's s.2(y) decision and the owner's Component_Mapping_Master fields (`master: {salary_head, head_type, is_regular, pf_includible, esi_includible, mw_includible, bonus_related, leave_encashment, ot_related}`); `PUT /facts/classification/{key}` (fact.write) writes them with a note. Go: `s.componentMaster(orgID) map[key]ComponentMaster`. Nothing is inferred from a component's name.
**Owner mapping reference.** `backend/platform/ownerref/rr_mapping.v1.json` (INPUT_SCHEMA 131, SYNONYM_DICTIONARY 150, RECOGNITION_SCHEMA 25, Component_Mapping_Master columns; source sha256, provenance owner_supplied_unverified) and `GET /api/v2/mapping/reference`.

# Connectors (workstream I, decision D-021)

Status 20 October 2026: built and tested against local fakes: backend, the Integrations screen (CL-INT-01), the
Home module cards, the subscribe prompts on the returns overview, the readiness ledger and the inspection pack,
and the MySpace intents. Screens: `docs/evidence/phase2/screens/I`. No vendor account was created and no vendor or
module API was called.

## Architecture

`backend/platform/connectors*.go`:

| File | Content |
|---|---|
| `connectors.go` | `Connector` interface (id, kind `hrms` / `module`, configuration schema, test), registry, per-org configuration, secret references, sync history, schedule, routes |
| `connectors_intake.go` | pulled records → the upload path: mapping → `buildCanonical` → `parseUpload` → new dataset version → validation and readiness check |
| `connectors_hrms.go` | generic adapters: drop folder (SFTP/CSV), REST JSON engine, e-mail intake (design stub) |
| `connectors_vendors.go` | named shells: Keka, Darwinbox, greytHR, Zoho People, SAP SuccessFactors, Oracle HCM Cloud |
| `connectors_modules.go` | module connectors, `ModuleEntitlements`, hand-off token, summary cards, subscribe prompts |
| `connectors_wages.go` | wages.complymgmt.ai module on `backend/wagebridge`, with F's three-step fallback |

Storage: `DATA_DIR/connectors.json` behind `connectorsRepo` (replaceable by PostgreSQL in phase 3).

Capabilities (`roles.go`, block "phase 2: connectors"): `connector.read`, `module.read` and `module.open` for every
tenant role; `connector.manage` for tenant administrators; `module.entitle` for the platform and billing
administrators. Every route declares a capability; mutating calls are recorded by E's audit middleware, and
scheduled syncs by `auditSystem` (`connector.sync`).

### Routes (`/api/v2`)

`GET /connectors`, `GET /connectors/{id}`, `PUT|DELETE /connectors/{id}/config`, `POST /connectors/{id}/test`,
`POST /connectors/{id}/sync`, `GET /connectors/{id}/syncs`; `GET /modules`, `GET /modules/prompts?need=inspection|licence|challan|restructuring`,
`GET /modules/{id}`, `POST /modules/{id}/handoff`, `GET /modules/{id}/subscriptions`, `PUT /modules/{id}/subscriptions/{org}`
(platform org only), public `GET /modules-handoff/keys`; `GET /modules/wages_restructuring/restructure`,
`POST /modules/wages_restructuring/proposals`, `POST …/proposals/{id}/review`, `POST …/proposals/{id}/apply`.

### Secrets

A configuration stores references only: `env:RECORDS_CONN_<ORGTAG>_<NAME>` or `setting:connectors.<name>`.
`<ORGTAG>` is the first 8 hex digits of sha256("records-connector-env:" + org id), shown in the catalogue as
`env_prefix`, so one tenant cannot reference another tenant's or the platform's variables. A secret value in
`settings`, or any unknown field, is refused. `setting:<key>` references resolve through K's settings registry
(`connectors_settings.go`): the registry value must itself be an env reference for the organisation
(`integrations.hrms_secret_ref`, set by a tenant administrator); a plain value is never used as a secret. The
module and platform addresses are registry settings too (`integrations.module_platform_url`, `module_payroll_url`,
`platform_entitlements_url`, `platform_pricing_url`, `platform_subscribe_url`), ahead of the env variables.

### Intake (BRD R05 API inputs)

- Each resource (employees, attendance, payroll) is mapped with the connector's template: the adapter's default
  field map (identity for Records column names, vendor field names for shells), or a saved RUN06 mapping
  template (`mapping_template_id`), plus per-field `field_map` overrides and `defaults` (period, location).
- Incremental: per-resource cursor (last file for the drop folder; latest `updated_field` sent as `since_param`
  for REST). Idempotency ledger: sha256(resource | key) → sha256(record); unchanged records are counted, not
  re-imported. No changes → no new version.
- Changed records are merged over the connector's last dataset into a NEW version (`parent_id`, provenance
  `connector <name> <sync id>`, origin `api`); an attendance-only change keeps the stored payroll figures.
- All or nothing: any record error fails the sync with row-level errors; cursor, ledger and dataset are unchanged
  and the next sync retries. Retries: 3 attempts on 429 / 5xx / network errors with backoff.
- Reconciliation per resource: reported by the source (`.count` control file, `total_path`) vs fetched vs
  unchanged + changed vs accepted / rejected.
- After a successful sync: validation at the org's plan tier and T's readiness check against the scope.
- Outbound policy: https only, no loopback / private / credentialled addresses (`RECORDS_CONNECTORS_ALLOW_LOCAL=1`
  for local fakes only), 30 s client timeout, 10 MB response cap, 1,000 pages, 200,000 records.

## Adapter status

| Adapter | Status | Notes |
|---|---|---|
| SFTP / CSV drop folder | Available | Reads `DATA_DIR/connector-drop/<ORGTAG>/<folder>`; Records opens no SFTP session (no SFTP client pinned): an SFTP server or sync agent writes there |
| REST JSON | Available | Endpoints, paging (page / offset / cursor / next link), since parameter, auth (bearer, header, basic, OAuth2 client credentials) configured |
| E-mail attachment intake | Design stub | Needs the owner's mail-provider and mailbox decision (GAPS PG-25) |
| Keka | Shell | Employees, attendance: public docs, unverified. Payroll: needs vendor API spec |
| Darwinbox | Shell | All endpoints: needs vendor API spec (tenant-specific docs) |
| greytHR | Shell | Employees: public docs, unverified. Attendance, payroll: needs vendor API spec |
| Zoho People | Shell | Employees, attendance: public docs, unverified. Payroll (Zoho Payroll): needs spec |
| SAP SuccessFactors | Shell | EmpEmployment, EmployeeTime (OData v2): public docs, unverified. Payroll (ECP): needs spec |
| Oracle HCM Cloud | Shell | workers: public docs, unverified. Time, payroll: needs spec |

A shell refuses to pull a "needs vendor API spec" resource until the endpoint is supplied in `resources_override`.

## Module connectors

| Module | Product | Need |
|---|---|---|
| `platform_inspections` | ComplyMgmt.ai experience platform | inspection (item 1) |
| `platform_licences` | ComplyMgmt.ai experience platform | licence (item 4) |
| `payroll_challans` | ComplyMgmt.ai Payroll Compliance | challan (item 3) |
| `wages_restructuring` | wages.complymgmt.ai | restructuring |

Entitlement: local plan data (subscriptions recorded by the platform billing administrator; Platinum includes
restructuring) until `RECORDS_PLATFORM_ENTITLEMENTS_URL` is set, then the platform API
(`POST {url}` `{org_id, module}` → `{subscribed, plan, valid_until}`, bearer `RECORDS_PLATFORM_ENTITLEMENTS_TOKEN`,
cached 5 minutes). Not subscribed → a prompt with value, plan and price (CMS blocks `module.<id>.plan` /
`module.<id>.price`; else the pricing page), Subscribe and Request a demo links. Summary cards: `POST
{RECORDS_MODULE_<KEY>_API_URL}/v1/records/summary`, strict decoding, allow-listed card ids, counts only.

### Hand-off token (`complymgmt-module-handoff-v1`)

```
<kid>.<base64url(JSON claims)>.<base64url(Ed25519 signature)>
signature over: "complymgmt-module-handoff-v1:" + kid + "." + payload
claims: {iss:"records", aud:<module id>, sub:<user id>, org:<org id>, ent?, loc?, per?(YYYY-MM), ctx?(need), jti, iat, exp}
exp − iat = 120 s; ids only, no names, e-mail or identity numbers
```

The link is `<module url>/records-handoff#token=<token>` (fragment: not sent to servers or in Referer). Modules
verify with the key from `GET /api/v2/modules-handoff/keys`, check `aud`, `exp`, the TTL bound and consume `jti`
once. Key: `RECORDS_MODULE_HANDOFF_KEY` (32-byte Ed25519 seed, base64) and `RECORDS_MODULE_HANDOFF_KID`.
Without a key, "Open" returns 503 `handoff_not_configured` with the plain module address.

### Wages module on wagebridge

With `RECORDS_MODULE_WAGES_API_URL` / `_TOKEN` set: Register (opaque `row-…` tokens, location ids and only the
provider's advertised fields: basic, gross, deduction, paid days) → Propose (maker: `source.write`) → Review
(a different user with `approval.decide`; maker ≠ checker enforced by the bridge) → Apply (the candidate is
rebuilt, then stored as a new dataset version "restructuring scenario"; the original is never changed).
Provider transport: `GET /v1/capabilities`, `POST /v1/proposals` (`wagebridge.DecodeResponse`, strict). Without
the API: F's three steps (`/restructure/handoff`, `/restructure/workbook.xlsx`, `/restructure/import`).

## Go-live steps for the owner

1. Per client and vendor: API access (client id / secret / API key, tenant host) and the vendor's API
   specification; confirm or replace each "public docs, unverified" endpoint and the field maps; supply payroll
   endpoints. Set secrets as `RECORDS_CONN_<ORGTAG>_*` on the server (or in settings once K lands).
2. SFTP: decide between an SFTP server writing to the drop folder (no code change) and a pinned SFTP client in
   Records (new dependency, licence check).
3. Module addresses and APIs: `RECORDS_MODULE_PLATFORM_URL`, `RECORDS_MODULE_PAYROLL_URL` (no default is known),
   `RECORDS_MODULE_<KEY>_API_URL` / `_API_TOKEN`; the platform entitlement API and token; subscribe / pricing
   URLs (`RECORDS_PLATFORM_SUBSCRIBE_URL`, `RECORDS_PLATFORM_PRICING_URL`); module plans and prices in the CMS.
4. Generate the hand-off Ed25519 key, set it, and implement verification and `jti` replay protection in each module.
5. wages.complymgmt.ai: agree the real API contract (capabilities, proposal request / response, evidence,
   rule versions, authentication of the provider), and a durable store for the bridge (it is in memory: a restart
   loses open proposals). MFA for the reviewer step waits for the OTP / MFA provider decision.
6. E-mail intake: mail provider and mailbox approval.

## Frontend

`frontend/src/v2`: `connectors-nav.js` (CL-INT-01 under organisation setup), `connectors.js`,
`pages/integrations/Integrations.vue` (catalogue, configure with secret references, test, sync now, result with
counts, provenance, validation and readiness, history; read-only without `connector.manage`),
`components/integrations/ModuleCards.vue` (Home), `ModulePrompt.vue` (returns overview: challan; readiness ledger:
licence; inspection pack: inspection; Open with hand-off when subscribed, otherwise Subscribe, Request a demo as
a Karma service request, plans and prices), `chat-modules.js` + `ChatModule.vue` (MySpace intents
`module_challan`, `module_licence`, `module_inspection`). `pages/integrations/WageRestructuring.vue` (CL-INT-02): send a dataset period, review the changes with
the Code on Wages s.2(y) 50% test and the PF / ESI effect before → after (`GET /modules/wages_restructuring/proposals/{id}/analysis`,
computed by the same Restructure engine as F's report; ESI today = gross less overtime, bonus, arrears and leave
encashment, under the Code = the 50%-rule wages, against the ESI ceiling in force), approve (a different person),
apply as a new dataset version; F's three steps when the wages API is not connected.
Tests: `tests/v2-integrations.test.js`.

## Not done

- Licence-expiry prompts are shown on the readiness ledger generally, not tied to a specific expiring licence item.

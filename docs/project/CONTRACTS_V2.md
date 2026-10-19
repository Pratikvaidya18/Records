# Records v2 contracts: complete product build

The shared Go types are in `backend/workforce/types.go`. They are the single source of truth for data shapes. This document defines package ownership, the HTTP API, the visual style and the synthetic demonstration data.

## Ownership (one owner per path; the integrator wires `backend/main.go`)

| Workstream | Owns |
|---|---|
| A Catalogue | `tools/catalogue/**`, `backend/library/**` (Go loader + embedded `catalogue.v2.json`) |
| B Statutory renderer | `backend/statutory/**` |
| C Compliance engine | `backend/compliance/**` |
| D Platform API | `backend/platform/**` |
| E Frontend | `frontend/src/site/**`, `frontend/src/app/**`, `frontend/src/v2/**`, `frontend/tests/v2-*.test.js` |
| F Research | `docs/research/**` |
| Integrator | `backend/main.go`, `backend/workforce/**`, `frontend/src/main.js`, `frontend/src/EntryApp.vue`, `frontend/e2e/**`, `docs/project/**` |

## HTTP API (v2): all JSON, all under `/api/v2`, served by package `platform`

Sessions use an HttpOnly cookie `records_session` (SameSite=Strict). Every mutating request needs the header `X-CSRF-Token`, matching the token returned by `/me`, login and register. Every non-auth route needs a session and is scoped to the session's org. Requests for another org's resources return 404.

| Method | Path | Body | Response |
|---|---|---|---|
| POST | /auth/register | `{name,email,password,org_name,org_kind}` | 201 `{user,org,csrf}`. Password ≥ 10 chars. Email unique. |
| POST | /auth/login | `{email,password}` | 200 `{user,org,csrf}` or 401 |
| POST | /auth/logout | — | 204 |
| GET | /me | — | `{user,org,csrf,subscription}` or 401 |
| GET | /plans | — | public. `{plans:[{id,name,tier,price_inr_month,price_basis,includes[],limits{}}],tiers:[{tier,name,checks[]}]}` |
| GET/POST | /locations | Location (no id) | list / 201 created |
| PUT/DELETE | /locations/{id} | Location | 200 / 204 |
| GET | /datasets | — | list (summary: id,name,origin,periods,employee_count) |
| POST | /datasets/sample | `{template:"demo"}` | 201 Dataset summary. Loads the built-in synthetic dataset and creates its locations if missing. |
| POST | /datasets/upload | multipart `file` (xlsx/csv in the Records input template) | 201 summary, or 422 `{errors:[{sheet,row,column,message}]}` |
| GET | /datasets/{id} | — | full Dataset |
| GET | /templates/input.xlsx | — | the Records input template (sheets: Locations, Employees, Monthly, Attendance, Events) |
| GET | /library | query `act_code,state,regime,q` | `{formats:[FormatEntry without columns],counts:{by_act,by_state}}` |
| GET | /library/{id} | — | full FormatEntry |
| GET | /library/{id}/preview.pdf | — | blank format rendered with the Karma style and watermark |
| GET | /regime | `?period=YYYY-MM` | `{period,regime,commencement:{date,provenance}}` |
| GET | /parameters | `?date=YYYY-MM-DD` | effective parameters with provenance |
| POST | /validations | `{dataset_id,periods[],location_ids[],tier}` | ValidationReport. Tier above the subscription → 402 `{required_tier}`. Free always allowed. |
| POST | /restructure | `{dataset_id,period}` | RestructureReport (Platinum only) |
| POST | /applicability | BundleRequest | `{items:[Applicability]}` |
| POST | /bundles | BundleRequest | 202 `{id,status:"queued",total}` |
| GET | /bundles | — | list |
| GET | /bundles/{id} | — | `{id,status:queued/running/done/failed/partial,done,total,items:[{format_id,location_id,period,status,pages,missing_count,error}],request}` |
| GET | /bundles/{id}/download.zip | — | ZIP: `README.txt`, `index.csv`, and `<Location>/<Act>/<Period>/<Form>.pdf` + `.xlsx`. Needs an entitlement unless the plan is a trial within its limit. |
| GET | /bundles/{id}/items/{n}.pdf | — | inline PDF for preview |
| POST | /checkout | `{plan_id,tier,months}` | **TEST MODE**. Creates an order `{id,amount,status:"paid_test"}` and an entitlement. Clearly labelled; no real payment. |
| GET | /orders | — | list of test-mode orders/invoices |
| GET | /myspace/conversation | — | `{messages:[{id,role,source?,text,card?,created_at}],limit:100}`: the caller's own MySpace transcript in this org (last 100). Capability `workspace.read`. |
| POST | /myspace/messages | `{role:"user"\|"assistant",text,source?:"typed"\|"menu"\|"rail",card?:object}` | 201 message. Text ≤ 4000 chars, card a JSON object ≤ 16 KB (413 above). Per user and org; never shared. |
| DELETE | /myspace/conversation | — | 204: clears the caller's own transcript only. |

Errors: `{error, code}` with the appropriate status. No route may return a 2xx with a hidden failure.

## Visual style (product UI and outputs)

The UI and outputs should look like **Karma, not blue SaaS**. The palette comes from the owner's sample PDF and K mark:

- Karma orange `#E6671A`: primary actions and accents, used sparingly. Hover `#C9560F`.
- Karma indigo `#34337F`: logo only, plus at most small secondary marks. **Never large blue areas.**
- Charcoal text `#1F2328` and secondary `#5A6270`. Rules `#D9DCE1`. Page `#FFFFFF`, soft surface `#F7F6F4`.
- Header band on statutory outputs: warm peach `#FBEDE3`. Table borders are thin `#BFC3C9`. Text is black.
- Fonts: Liberation Sans for outputs (pinned, already in `backend/render/fonts`) with Noto Sans Kannada. UI uses the system sans stack (no unlicensed web fonts).
- Watermark: `formats/brand/karma-k-watermark.png` (authentic, from the owner's sample), centred, about 4–6% opacity, behind the table. It must never obscure values.
- **Statutory outputs must look like the printed register**: exact title lines, rule reference, header block with blanks filled, numbered column headings and grid table. The Karma look is limited to the warm header band, the watermark and a small footer line "Prepared with Records by Karma · page x of y".

## Effective dating (owner instruction, research-corroborated)

- Before 21 Nov 2025: pre-code Acts and their state rules/forms (CLRA, S&E, Factories, BOCW, MW, PoW, ER, MB, PG, Bonus).
- From 21 Nov 2025: the four Labour Codes (S.O. 5319–5322(E), 21 Nov 2025). Central rules were reportedly notified in May 2026, and state rules vary. Formats and calculations are selected by the **wage period**. A period split by the date is flagged, never silently merged.
- EPF wage ceiling: ₹15,000 before 17 Sep 2026, ₹25,000 from 17 Sep 2026 (S.O. 5109(E), corroborated by secondary sources).
- Each parameter carries a `Provenance` whose status is official_verified, corroborated_secondary, owner_supplied_unverified or engineering_default.

## Validation tiers

Free checks are mandatory and are never hidden behind a paywall.

| Tier | Contents |
|---|---|
| Free (mandatory) | Identity, duplicates, missing vs zero, arithmetic (gross = Σ earnings; total deductions = Σ deductions; net = gross − deductions), attendance days within the calendar, dates (DOJ ≤ period, DOL), attendance code totals vs days worked, negative values. |
| Basic | Statutory field completeness per applicable format (missing facts per register). PF base and contribution using the effective-dated ceiling and rates. ESI eligibility and contribution. Consistency between PF/ESI numbers and deductions. |
| Premium (deep) | Minimum wage compliance against effective-dated state/category rate tables (only where a sourced table is loaded; otherwise reported as "unchecked: table not loaded"). OT computation (double rate) vs OT hours. Equal remuneration flags. PT slab and LWF applicability by state (only where sourced). Leave/attendance reconciliation. |
| Platinum (restructuring) | Code on Wages s.2(y) 50% rule. Excluded components beyond 50% of total remuneration are added back to wages. Recomputes the PF/ESI/gratuity base impact per employee and proposes a restructure. Proposals only, with caveats. |

## Synthetic demonstration dataset ("demo")

**Karma Demo Manufacturing Pvt Ltd** (fictitious) has 4 locations:

1. Bengaluru HQ office, Karnataka, shop/commercial.
2. Pune plant, Maharashtra, factory.
3. Chennai contractor site, Tamil Nadu, contractor_site, with principal employer and contractor.
4. Gurugram sales office, Haryana, shop/commercial.

It has 28 employees across the locations and several periods: 2025-10 (pre-code), 2025-12 (post-code), 2026-08 (PF ceiling ₹15k) and 2026-09 (wage period that straddles the 17 Sep 2026 ceiling change). It includes daily attendance, leave, OT, fines/advances/damages events, one Kannada and one Tamil name, and deliberately planted issues:

- A gross that does not reconcile.
- A missing UAN.
- Pay below a sample minimum-wage table (only in a table marked sample/unverified).
- An employee whose allowances exceed 50% of remuneration.

All names and numbers are invented and clearly labelled synthetic.

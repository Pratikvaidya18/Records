# Layered applicability model (workstream P)

Status: built 20 October 2026. Research reading and owner library data; **not legal advice, pending legal review**.
Code: `backend/compliance/sphere.go` + `sphere.v1.json` (per-Act appropriate government), `backend/compliance/layered.go`
(`ResolveLayered`), `backend/compliance/layered_employee.go` (`ResolveEmployeeMW`), `backend/platform/applicability_layers.go`
(API), UI in `frontend/src/v2/org/` (`ApplicabilityDefaults.vue`, `LocationApplicability.vue`, `LayeredApplicability.vue`).

## 1. The problem

The owner: "type of establishment and their respective registers can vary at company level, location level etc.;
appropriate government can also change at company level, location etc. ... Even companies covered under Central labour
will have Central labour registers and, for a few Acts, state-level registers also." Later: one company can be a factory
at some sites, S&E at others, a CLRA principal employer at some and a contractor at others (several at one site); and
the scheduled employment, with it the minimum-wage government, can differ by employee at one location.

Before: `Resolve` worked per location with one switch `Location.AppropriateGovernment` that moved only CLRA, BOCW, ISMW
(and the OSH Code) to Central formats; entity industry was not used.

## 2. The model

### 2.1 Settings are layered

| Level | What it holds | Where stored |
|---|---|---|
| Company (entity) defaults | establishment types, industry (fixed list, incl. central-sphere industries), appropriate-government default (`derived` / `state` / `central`), central-sphere flag **with its basis**, headcounts (direct, contract, inter-state migrant, women; a number or a band such as `20-49`, `1000+`), branches in more than one State (derived from the locations unless set) | entity doc `applicability_layers.defaults` |
| Company fallbacks | compliance profile (A): industry tags, AG default, current headcount, contract labour, migrant workers, women count | entity doc `profile` (read only) |
| Per-Act overrides | company settings (CL-COMP-03): act code, optional location, government, reason | entity doc `settings` (read only) |
| Location overrides | any default above, plus the minimum-wage scheduled employment and **contractor engagements** | entity doc `applicability_layers.locations[<id>]` |
| Location record | types and AG on the location (A), headcount (stored count or band), industry tags, contractors on the profile or `Location.Contractor` | location + profile (read only) |
| Contractor engagement | name; "this company is the contractor here" with the principal employer; its own appropriate government and basis; contract and migrant headcounts | inside the location overrides |
| Employee | `mw_scheduled_employment`, `mw_appropriate_government` (central / state) — upload columns and employee master | `workforce.Employee` |

Every effective value carries its source: `location_override` ("Overridden here"), `location_record` ("Set on this
location"), `company_default` / `company_profile` ("Inherited from company"), `derived`, `contractor_engagement`,
`employee`, `not_set`. A location's headcount comes only from the location (override or record); the company headcount
is company-wide and is used for company-level registers.

### 2.2 Appropriate government is decided per Act

`SphereTable.Decide` gives every Act a government, in this order:
1. Act always State (S&E, PT, LWF, NFH, Factories, EC) or always Central (EPF, ESI) — overrides cannot change these.
2. A recorded override (this location first, then company-wide); a contractor engagement's government is applied as
   overrides for CLRA, ISMW, BOCW, MW, PW, ER, Code on Wages and OSH Code for that engagement only.
3. An establishment type the Act leaves to the State (OSH Code: factory, plantation, motor transport, beedi and cigar).
4. When the location has a central-sphere industry (or the central-sphere flag, read as CPSU / Central Government): the
   Act's own list. Central only if the Act names that industry; otherwise State — even when the blanket default says
   "central" (the reason says the blanket default was not applied).
5. A condition the Act names: branches in more than one State (Payment of Gratuity Act; Code on Social Security).
6. The blanket default (`central` / `state`), otherwise State.

The result is passed to `Resolve` as `Location.AGByAct` (not stored). `scopeCentralSphere` reads it when set; with no
map the old single-switch behaviour is unchanged (`TestResolveUnchangedWithoutAGByAct`, all earlier Resolve tests pass).
The Central Ease of Compliance forms follow the wage and contract-labour Acts (`eoc` is Central when any of MW, PW, ER,
CLRA, ISMW, BOCW is Central).

### 2.3 Registers at three levels

| Level | Owner library rows (REGISTER_MASTER) | Library formats (Resolve) |
|---|---|---|
| Company — one set per entity, listing the locations that bring it | `state_scope = Common` (EPF, ESI, Bonus, Gratuity, MB, ER, Standing Orders, POSH, Employment Exchange, Child Labour, WC, Apprentices) | Acts kept by the employer: pf, esi, bonus, pg, mb, er, iesoa, eecnv, ec, apprentices, posh, clpra, code_ss, code_ir |
| Location: `<name> (<State>)` | State rows kept by Employer / PE / Occupier (S&E, Factories, MW, PW, BOCW, CLRA Register of Contractors); Central EoC forms at a location whose wage Acts are Central | everything else |
| Contractor: `<name>` at `<site>` | State rows with `maintained_by = Contractor` (CLRA, ISMW), repeated per contractor / engagement | CLRA and ISMW formats except the register of contractors; OSH Code formats only for contractor sites |

A library format that renders an owner row (HIGH match of the obligation library's matching engine) is attached to that
row (`format_ids`); others are listed on their own. Contractor groups appear only where a contractor register applies or
an engagement is recorded. At a site where another company is the principal employer, PE registers do not apply.

### 2.4 Why each register applies

Each register carries `why[]` factors with outcome `met | not_met | unknown | info | superseded` and the source:
- **Establishment type** — owner `establishment_type` against the effective types.
- **Industry** — owner `industry_applicability`; `All` always; `Scheduled Employment` taken as met with a confirm note;
  an unset industry never filters. Industry → owner tags: manufacturing/textiles/pharma/food → Manufacturing, Processing;
  it_ites → IT; construction/real_estate → Construction / Real Estate.
- **Headcount threshold** — owner `headcount_threshold` against the right count: CLRA contract labour, ISMW migrant
  workmen, MB women, otherwise persons employed (direct + contract; a known direct count alone is a lower bound). Text
  shows the headcount used and its source. Below → does not apply; a band straddling the threshold → to confirm.
- **Appropriate government** — the per-Act decision and its reason; State rows do not apply where the Act is Central
  (the Central formats come from Resolve). For MW, employees' own governments are counted (2.5).
- **Regime by date** (D-015/D-017) — wage months ending on/before 20-11-2025: old law; after: an old-law row of a repealed
  Act is `superseded` by its Code (formats come from Resolve: State final rules, else the Central Code format); S&E, PT,
  LWF, NFH, POSH, Child Labour and Apprentices Acts continue; 2025-11 is the transition month.

Status: `applicable`, `to_confirm`, `not_applicable`, `superseded`, `format_not_supplied`.

### 2.5 Minimum wages per employee

`compliance.ResolveEmployeeMW(employee, location, date, default?) → {act (mw before 21-11-2025, code_wages after),
government, government_source, area ("Central" or the State), scheduled_employment, scheduled_source, zone, zone_source,
skill, skill_source, basis}`. Defaults: the location's per-Act decision (or `AppropriateGovernment`, else State) and the
location's scheduled employment (override, else its industry label). An employee value wins (`source: employee`). In
`ResolveLayered`, when a location has employees under the other government, that government's wage formats are added
(synthetic location `<id>#mw`) and the State MW rows say which employees they list.

## 3. Per-Act sphere table (sphere.v1.json)

Provenance `records_research_unverified`. "Checked" = definition text located in a public copy during the session's
search; rows marked "not checked" are the research reading and must be checked against the official text.

| Act | Kind | Section | Central for | Source | Checked |
|---|---|---|---|---|---|
| CLRA 1970 | follows AG | s.2(1)(a) (IDA list) | Central Govt, CPSU, railways, banking, insurance, mines, oil fields, major ports, air transport, cantonment, Central Act corporation | audit.hrylabour.gov.in Contract_Labour_Act.pdf | yes |
| BOCW 1996 | follows AG | s.2(1)(a) | as IDA; notified PSUs | indiacode 9608 | yes |
| ISMW 1979 | follows AG | s.2(1)(a) | Central Govt, railways, cantonment, major ports, mines, oil fields, banking, insurance | comply4hr ISMWA | yes |
| Minimum Wages 1948 | follows AG | s.2(b) | Central Govt, railways, mines, oil fields, major ports, Central Act corporation (**not banks**) | indiacode 19025 | not checked |
| Payment of Wages 1936 | follows AG | s.2(i) | railways, air transport, mines, oil fields | indiacode 19010 | yes |
| Equal Remuneration 1976 | follows AG | s.2(a) | Central Govt, railways, banking, mines, oil fields, major ports, Central Act corporation | samadhan.labour.gov.in | yes |
| Maternity Benefit 1961 | follows AG | s.3(a) | mines (and circus performances) — **a bank or port is State** | indiacode 19024 | yes |
| Industrial Disputes 1947 | follows AG | s.2(a) | IDA list | indiacode 5780 | yes |
| IE (Standing Orders) 1946 | follows AG | s.2(b) | Central Govt control, railways, major ports, mines, oil fields | indiacode 19636 | yes |
| Payment of Bonus 1965 | follows AG | s.2(5) (IDA) | IDA list (Forms A/B/C are central rules in either case) | labour.gov.in | yes |
| Payment of Gratuity 1972 | follows AG | s.2(a) | Central Govt, CPSU, railways, major ports, mines, oil fields; **branches in more than one State** | indiacode 20959 | yes |
| EPF 1952 | always Central | EPF Scheme 1952 | — | epfindia.gov.in | not checked |
| ESI 1948 | always Central | ESI (Central) Regulations 1950 | — | esic.gov.in | not checked |
| State S&E Acts | always State | each State Act | — (D-017) | India Code | not checked |
| State PT Acts | always State | Art. 276; State Act | — | India Code | not checked |
| State LWF Acts | always State | State Act | — | India Code | not checked |
| State NFH Acts | always State | State Act | — | India Code | not checked |
| Factories 1948 | always State | s.112, s.8 | — (no source found saying otherwise) | India Code | not checked |
| Employee's Compensation 1923 | always State | s.20 | — | India Code | not checked |
| Code on Wages 2019 | follows AG | s.2(d) | Central Govt, CPSU, railways, mines, oil fields, major ports, air transport, telecom, banking, insurance, Central Act corporation | indiacode 15793 | yes (Bill / LS text) |
| IR Code 2020 | follows AG | s.2(a) | as Code on Wages | India Code | not checked |
| SS Code 2020 | follows AG | s.2(3) | as Code on Wages; **branches in more than one State** | legitquest | yes |
| OSH Code 2020 | follows AG | s.2(1)(d) | as Code on Wages; **State for factories, plantations, motor transport, beedi and cigar** (clause (ii), explanation) | dgfasli.gov.in; LiveLaw commentary | yes |

Exact source URLs are in `sphere.v1.json` (`source_url`) and shown on the location screen.

## 4. Worked examples (all in `backend/compliance/layered_test.go`)

1. **Private multi-state retailer** — Bengaluru store (shop), Hosur plant (factory), Pune warehouse (commercial +
   contractor site, contractor "Synthetic Loaders Co", 45 contract labour), company industry retail. Company-level:
   EPF, ESI, Bonus A, Gratuity Form F (Central: branches in more than one State). Bengaluru: Karnataka Form T with format
   `ka-se-t`. Hosur: Factories rows do not apply — industry retail is outside "Manufacturing, Processing" (set the
   location's industry). Pune: S&E Form Q and CLRA Register of Contractors (PE); Contractor group: CLRA register of
   persons employed, threshold 20 met with 45.
2. **Central sphere: bank branches and a port** — bank (industry banking, blanket default central). Branch: ER Central,
   MB State, S&E State; Karnataka S&E Form T and Karnataka MW rows apply (MW Act does not name banks). Port (location
   industry override major_ports): MW and CLRA Central; Maharashtra S&E applies; Maharashtra MW rows do not; Central MW
   Form X and EoC Form B apply; contractor: Central CLRA Form XIII instead of the State's. Company ER register: Central at
   both.
3. **Default overridden at one location** — company retail; the bakery unit overrides industry food_processing and
   direct headcount 35: its Factories rows apply (format `tn-fac-22`) and the screen shows "Overridden here" while the
   outlet shows "Inherited from company".
4. **Threshold boundary** (CLRA 20, contract labour): 19 → does not apply; 20 → applies; 10-19 → does not apply; 20-49 →
   applies; 15-30 → to confirm; not supplied → to confirm.
5. **Regime by date** — 2025-10 Tamil Nadu Factories Form 22 applies; 2026-01 it is superseded by code_oshwc, Tamil Nadu
   S&E Form R still applies (D-017), Common EPF superseded by code_ss.
6. **Owner scenario: Pune factory, Mumbai office, port with a contractor, employees** — Pune: Factories Form 12 (format
   `mh-fac-12`) and Maharashtra MW apply, S&E does not; Mumbai: S&E Form Q, no Factories; Port: Maharashtra S&E applies,
   Central MW Form X applies for P001/P002 (Central scheduled employment, from the location), Maharashtra MW applies and
   lists P003 (employee override State); contractor "Synthetic Port Services" (engagement Central): Central CLRA Form
   XIII applies, State CLRA does not. P001: central, area Central, scheduled employment "Employment in major ports" from
   the location; P003: state, source employee, area Maharashtra. Pune F001: state, scheduled employment from the industry.
7. **Company as the contractor at a client's site** — the client's Register of Contractors does not apply; group
   "Contractor: Synthetic Projects Ltd (this company) for Synthetic Client Ltd" with the CLRA registers.

## 5. API

`GET /api/v2/applicability/sphere` (organization.read) — the table. `GET|PUT /entities/{id}/applicability-defaults`
(organization.read / organization.manage; `{data, version}`, 409 on a stale version, 422 with messages).
`GET|PUT /locations/{id}/applicability-settings` (location.read / location.manage; returns effective values with sources,
per-Act decisions, the MW default, engagements). `GET /entities/{id}/applicability-layers?period=YYYY-MM`
(organization.read) — `LayeredResult {regime, regime_note, company, locations[{effective, governments, engagements,
mw_default, employees[]}], groups[{level, title, registers[{key, source, name, form_id, act_code, jurisdiction,
format_ids, status, level, why[], government, locations}]}], counts}`. Employees come from the latest dataset.

## 6. Open items

- Labour Code thresholds (e.g. OSH Code factory 20/40, contract labour 50) are not in the owner library: not applied to
  Code formats (factor says so).
- OSH Code: a location with a factory type is State for the whole Code; a per-format split for a central-sphere site
  that also has a factory is not modelled.
- Apprentices Act appropriate government (4+ States, CPSU) and Employment Exchanges Act are not in the table; their
  Central formats stay off unless an override says Central.
- Rows marked "not checked" in section 3 must be checked against the official text; the whole table needs legal review.
- Scheduled employment is free text; matching it to the State or Central minimum-wage schedules (F's MW masters) is
  F's next step via `ResolveEmployeeMW`.
- Mobile: the register table scrolls sideways inside its card (same as other tables).

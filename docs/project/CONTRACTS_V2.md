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
| GET | /bundles/{id}/download.zip | — | ZIP named `<Client>_<Acts>_<Period>_bdl<4 hex>.zip` (Acts: Wages, SS, OSH, IR first, then the others alphabetically; `Content-Disposition` carries it, and `zip_name` is in the bundle view). Root: `00_Index.xlsx`, `00_Index.pdf` (one row per item, including failed, blocked and not-applicable ones), `00_README.txt`, `index.csv`, `validation-summary.json`, `advisory.pdf` when the Chromium printer is configured. Registers: `<YYYY-MM Month>/<State>/<Location>/<Act, full name with year>/<NN>_<Form No> - <Register name>[ (Contractor - <name>)].pdf` + `.xlsx`. NN is the statutory order of the form within its Act folder; a register kept per contractor shares its form's NN and is ordered by contractor name. A failed item has no file, only an index row. `combined_location_pdf: true` in the POST /bundles body adds `<Month>/<State>/<Location>/00_All registers.pdf` (off by default; needs `pdfunite` on the server). A bundle prepared before this layout keeps its old paths and the name `records-bundle-<id>.zip`. Needs an entitlement unless the plan is a trial within its limit. |
| GET | /bundles/{id}/advisory.pdf | — | Attachment `advisory.pdf`: the mandatory (free) register advisory printed from that bundle's validation summary. Capability `output.read`. Same scope, approval and trial charge as the ZIP. 503 `pdf_engine_unavailable` when Chromium is not configured and the ZIP has no copy. |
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
- Karma indigo `#34337F`: logo only, plus at most small secondary marks. **Never large blue areas.** On statutory registers it is the single 1pt rule across the top of every page and the small footer marker (it replaced a grey rule with a short orange accent).
- Charcoal text `#1F2328` and secondary `#5A6270`. Rules `#D9DCE1`. Page `#FFFFFF`, soft surface `#F7F6F4`.
- Header band on statutory outputs: warm peach `#FBEDE3`. Table borders are thin `#BFC3C9`. Text is black.
- Fonts: Liberation Sans for outputs (pinned, already in `backend/render/fonts`) with Noto Sans Kannada. UI uses the system sans stack (no unlicensed web fonts).
- Watermark: `formats/brand/karma-k-watermark.png` (authentic, from the owner's sample), centred, behind the table, printed at CSS opacity 0.75 over the PNG's own 10/255 (~3.9%) alpha (about 2.9% on the page); the Karma Pack XLSX header picture is the template's own image, copied unchanged. It must never obscure values. It is on for every client unless a system administrator turns it off for that organisation: `GET /admin/branding`, `GET|PUT /admin/orgs/{id}/branding` `{"watermark_enabled": bool}` (capability `branding.manage`, `platform_admin` in the platform organisation only; audited). New register packs and blank previews follow the setting; the Karma Pack XLSX header picture is left out too.
- **Statutory outputs must look like the printed register**: exact title lines, rule reference, header block with blanks filled, numbered column headings and grid table. The Karma look is limited to the warm header band, the watermark and a small footer line "Prepared with Records by Karma · page x of y". Registers print no disclaimer ("not legally certified") and no source-verification label ("Official source verified", "Karma format - not yet verified vs official", "Status: …"); the footer carries only data warnings (anomalies, renamed place, omitted trainees). Those statements stay in the bundle README and the catalogue.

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

## Returns calendar and generated return files

> Prepared from your data for upload; Records does not file returns. Verify on the portal before submission.

Package `returnsout` (contract types `ReturnOutputRequest/Result/File`, `ReturnFieldRule`, `ReturnMemberLine` and the `ReturnGenerator` interface in `backend/workforce/types.go`) turns one calendar item into its upload or statement files. Generating or downloading never changes the recorded filing status.

| Method | Path | Capability | Body | Response |
|---|---|---|---|---|
| GET | /returns | `return.read` | query `from,to` (YYYY-MM, ≤ 36 months) | `{from,to,items:[ReturnDue],unsupported:[{location_id,location_name,state,obligation,reason}],note}` |
| POST | /returns/{id}/status | `return.write` | `{status:"prepared"\|"filed"\|"acknowledged"\|"due",reference,note}` | the item |
| POST | /returns/{id}/generate | `output.create` | `{dataset_id?, epf_ceiling?}` (empty body allowed). `dataset_id` defaults to the org's latest dataset. `epf_ceiling` ("15000.00" or "25000.00") picks one basis for a straddling wage month. | 200 generation (below). 404 unknown/out-of-scope item; 422 `format_not_supported` `{supported_obligations}`; 422 `no_dataset`; 400 `invalid_epf_ceiling`/`state_mismatch`; 429 `renderer_busy` (PT statements). |
| GET | /returns/{id}/generation | `output.read` | — | the latest stored generation for the item (same shape), or 404 |
| GET | /returns/{id}/files/{name} | `output.read` | — | the file (`Content-Disposition: attachment`, `X-Content-SHA256`, `X-Records-Note`). Charged like a bundle download: once per generation (same item, dataset and basis) against the trial allowance unless an entitlement is active; 402 `trial_limit_reached`; a read-only role can download only an already-charged file (403 otherwise). |

`location_user` callers see, generate and download only their own locations' items (others are 404).

`ReturnDue`: `{id,location_id,location_name,state,obligation,authority,act_code,period,due_date,status,computed_status,reference?,note?,updated_at?,provenance:{source,status,note},origin,period_basis?,corroborations?:[Provenance],conflict?,portal_only?,format_note?}`. `origin` is `sourced_rule` (researched rule), `owner_pack_rule` (owner's returns universe) or `owner_calendar` (owner's dated 2026 calendar; `period_basis:"due_month"`, so `period` is the due month). `conflict` is set on both items when sources disagree; `format_note:"portal only, no printable format"` marks portal-only returns. Only `sourced_rule` items for EPF, ESI, Karnataka/Maharashtra PT and LWF have a generated file; the frontend should show "Generate file" only for those (`format_not_supported` otherwise).

Generation response:

```json
{
  "return": {"…": "ReturnDue"},
  "generation_id": "rgn_…", "rule_key": "pf_ecr", "dataset_id": "ds_…", "dataset_name": "…", "epf_ceiling": "", "created_at": "…",
  "format": "epf_ecr_2_0 | esic_mc_upload | pt_statement_karnataka | pt_statement_maharashtra | lwf_statement_maharashtra | lwf_statement_karnataka",
  "format_title": "…", "format_version": "returnsout-1.0",
  "status": "ready | ready_with_warnings | blocked",
  "files": [{"name": "ECR_2026-08_Pune-plant.txt", "content_type": "text/plain; charset=utf-8", "size": 796, "sha256": "…",
             "kind": "upload | statement | statement_xlsx", "variant": "" , "lines": 9, "description": "…",
             "download_url": "/api/v2/returns/{id}/files/ECR_2026-08_Pune-plant.txt"}],
  "lines": [{"employee": "KD024", "name": "…", "variant": "", "included": false, "values": {}, "blocked": ["no UAN"], "notes": []}],
  "findings": [{"id","tier":"output","check":"RET_ECR_MEMBER_WITHHELD","severity","blocking","employee","location_id","period","field","observed","expected","message","rule":{"source","status","note"}}],
  "field_rules": [{"field": "epf_wages", "rule": "…", "provenance": {"source", "status", "note"}}],
  "parameters": [{"key","value","effective_from","provenance"}],
  "totals": {"members": "9", "epf_contri_remitted": "…"},
  "note": "Prepared from your data for upload; Records does not file returns. Verify on the portal before submission.",
  "filing_status_unchanged": "…"
}
```

Files per format: EPF — `ECR_<period>_<location>.txt` (ECR 2.0 `#~#` text) plus the owner's template filled (`ECR_….xlsx` K-EPF-ECR1952 up to wage month 2026-06, `FormVII_….xlsx` C-EPF-VII from 2026-07); a straddling month (2026-09) gives one pair per ceiling basis (`variant: "ceiling 15000.00"`, names end `_ceiling15000`). ESI — `ESIC_MC_….xlsx` (portal columns, text cells) and `ESIC_MC_statement_….xlsx` (owner template K-ESI-MC). PT — statutory-style statement `PT_<State>_….pdf/.xlsx` and the owner's slab-wise `…_slabwise.xlsx` (K-PT-STMT). LWF — `LWF_Maharashtra_….xlsx` (K-LWF-STMT); Karnataka is blocked (no sourced amounts). A member with a missing fact is withheld from the file with a finding; no missing value is written as 0. Field rules, sources and provenance: `backend/returnsout/README.md`. Owner calendar encoding: `backend/compliance/README.md` ("Owner returns pack").

## Statutory display notices and abstracts (notices packs)

Source: the owner-supplied "Records — Abstracts & Notices pack v1.0" in `formats/notices_karma_v1.0` (36 items, 83
language versions, mail-merge templates; `SOURCE_MANIFEST.json` holds every file's SHA-256). Package
`backend/notices` loads and verifies it, applies README §6 (which notices apply), fills the templates and converts
them with the pinned LibreOffice (D-016). Package `platform` (`notices.go`, `notices_upload.go`, `notices_demo.go`)
stores notice data and runs pack jobs.

**Billing:** the pack is a free add-on included with the one-year Records subscription (pack README). Generating
and downloading notices packs is **never charged** against the trial allowance or an entitlement; it only requires
a signed-in member of the org with the capability below. `GET /notices/packs/{id}` returns `"charged": false`.

| Method | Path | Capability | Body | Response |
|---|---|---|---|---|
| GET | /locations/{id}/notice-data | `location.read` | — | `{location_id,location,data:{fields,lists},stored,origin,updated_at?,updated_by?,schema:{groups,fields,lists},languages,effective:{fields:{key:{value,source}},lists,list_sources},applicability:{state,sphere,employees,items:[{item_id,title,jurisdiction,display_rule,reason,draft,old_law,poster_a3,languages:[{lang,lang_name,text_status,why,template,include,skipped?}]}],gaps},holiday_calendar:{value,label,provenance_status,source,year,holidays_for_state},generator:{available,pdf,pdf_note?,fonts_missing?,soffice_sha256?}}`. `location_user` sees only its locations (404 otherwise). |
| PUT | /locations/{id}/notice-data | `location.manage` | `{fields:{key:value},lists:{list:[{col:value}]}}` (replaces the stored data) | 200 same as GET; 422 `validation_failed {errors[]}` for unknown keys, bad enums/dates/numbers, over-long text or lists (> 200 rows) |
| POST | /notices/packs | `output.create` | `{location_ids:[1..20], include_old_law?:bool, include_draft?:bool, languages?:["en","kn",…]}` | 202 `{id,status:"queued",total}`; 403 `out_of_scope` (location_user); 422 unknown location / language; 429 `too_many_active_packs` (same per-org cap as bundles, 3 active); 503 `notices_unavailable` when the pack is not configured |
| GET | /notices/packs | `output.read` | — | `{packs:[…]}` (without files), scoped like bundles |
| GET | /notices/packs/{id} | `output.read` | — | `{id,status:queued/running/done/partial/failed,done,failed,total,request,locations:[{location_id,location_name,state,status,error?,folder,pdf,pdf_note?,report:[ReportRow],gaps,notices}],files:[{n,path,kind:docx/pdf/poster_pdf/report,item_id,lang,display_order,pages,sha256,size,location_id}],engine,charged:false,…}` |
| GET | /notices/packs/{id}/download.zip | `output.read` | — | ZIP: `<Location>/NN_<item>_<slug>_<LANG>_A4.docx` + `.pdf` (+ `_A3_poster.pdf` for wall abstracts), `<Location>/GENERATION_REPORT.csv`, `MANIFEST.json` (sha256, size, location name and address of every file), `README.txt`. `X-Content-SHA256`. Never charged. |
| GET | /notices/packs/{id}/files/{n} | `output.read` | — | one file (`n` from `files[]`), integrity-checked; PDFs inline, others as attachment. Never charged. |

`ReportRow`: `{n,item_id,title,lang,text_status,reason,files,blank_fields,status:generated/docx_only/skipped/gap/note,note}`.
`text_status` is the pack's wording verbatim (e.g. "Unofficial translation – verify", "Official text").

Notice data (`backend/notices/fields.go`): the pack's MASTER_TEMPLATE columns. Fields: establishment, applicability
(`sphere` Central/State, `employees_count`, `women_employed`, `shift_working`, `include_old_law`, `clra_applicable`,
`ismw_applicable`, `include_draft_rule_notices`, `extra_languages`), hours and holidays (`holidays_source`:
`own_list` or `karma_calendar_2026` = the pack's 2026 state calendar, labelled owner_supplied_unverified), wages,
authorities (Inspector-cum-Facilitator, old-law inspector, SS r.53(4) authorised officer), contract labour, POSH
Internal Committee order, display dates. Lists: `wage_rates`, `fines`, `rest_days`, `comp_holidays`, `shifts`,
`workers`, `icc`, `holidays`. Blank values default from the location/organisation (name, address, city,
registrations, manager, headcount), the latest dataset (active workers, women employed) or the calendar; otherwise
they print as blank lines. Every MERGEFIELD of the 83 templates maps to one of these sources
(`TestFieldMappingCoverage`). The input template carries the optional sheets `Notices` and `Notice_<List>`;
uploads without them are unchanged; uploading them needs `location.manage`. The independent checker is
`qa/verify_notices.py`.
Every generated page gets one extra footer line added by Records ("Location: <name> · <address> · generated by
Records <date>") below the pack's own source/status footer, so each printed notice identifies its location even on
prescribed forms that print no address (Form XII, Form N). Blank table rows keep the template's fill-in lines with
their serial numbers cleared; rows are added when the data is longer than the template; A3 posters keep at least 4
fill-in rows and are re-set at a smaller type scale if the filled text would run onto a second page.

# returnsout — generated return files

**Prepared from your data for upload; Records does not file returns. Verify on the portal before submission.**

`returnsout.Generator` (wired in `backend/v2wiring.go`, served by `POST /api/v2/returns/{id}/generate`) turns one returns-calendar item into its upload or statement files, computed from the org's dataset with exact decimal arithmetic (`math/big.Rat` through the compliance helpers in `compliance/exported.go`) and the effective-dated parameters in `compliance/params.v1.json`.

Rules that hold for every format:

- A missing fact is never written as 0. The member's line is withheld, the reason is listed in `lines[].blocked`, and a `*_MEMBER_WITHHELD` finding is raised.
- Every field rule carries a source and a provenance status (`field_rules`): `official_verified`, `corroborated_secondary`, `owner_supplied_unverified` or `engineering_default`. Nothing is `official_verified`, because epfindia.gov.in, esic.in and egazette could not be fetched from the build environment (proxy 403 / DNS).
- Owner templates (Karma Returns Pack v0.9) are read from `formats/returns_karma_v0.9`. Each one is checked against `SOURCE_MANIFEST.json` (sha256) and filled in place with openpyxl by `template_fill.py`, the same pattern as `statutory/xlsx_fill.py`. Text cells use data_type `s` and no formulas are written. Rows are inserted when there are more members than the template's data area.
- Generating a file never changes the filing status.

## EPF — ECR 2.0 text and owner template (`pf_ecr`)

There is one line per member, with 11 fields joined by `#~#`, in this order: UAN, member name, gross wages, EPF wages, EPS wages, EDLI wages, EPF contribution (EE), EPS contribution, EPF-EPS difference (ER), NCP days and refund of advances. The file has no header and uses LF line ends.

| Field | Rule | Provenance |
|---|---|---|
| layout, order, `#~#`, whole numbers | EPFO ECR file format (employers), ECR 2.0 field list | corroborated_secondary (EPFO PDFs known from search excerpts; scribd / laabam / peoplevio) |
| UAN | 12 digits, otherwise withheld | corroborated_secondary |
| member name | name with spaces collapsed; only A–Z, space and `.`, otherwise withheld (for example a Kannada-script name) | engineering_default |
| gross wages | month gross rounded half-up to the rupee | engineering_default |
| EPF wages | min(round(basic + DA), ceiling in force). DA is required when other records of the month carry it; when none does, the dataset is taken to have no DA, as `pfWages` in the validator does | ceiling from params (corroborated_secondary) |
| EPS wages | EPF wages; 0 when the member was 58 on or before day 1 of the month. A member who turns 58 inside the month is withheld. A missing DOB gives a warning, and EPS is then computed as for a member under 58 | corroborated_secondary (EPFO file format) |
| EDLI wages | EPF wages (capped) | corroborated_secondary (ECR 2.0 FAQ) |
| EE | 12% of EPF wages, nearest rupee (50 paise up) | params `epf.employee_rate` (EPF Scheme para 29(4)) |
| EPS contribution | 8.33% of EPS wages, nearest rupee | params `epf.eps_rate` |
| EPF-EPS difference | EE − EPS | corroborated_secondary (sources split on direct 3.67% vs residual; the residual is used) |
| NCP days | days in month − days payable; must be whole and ≥ 0 | corroborated_secondary |
| refund of advances | `deductions.pf_advance_refund`. It is 0 when no record of the month carries the key (with a warning) and is withheld when some records carry it but this one does not | engineering_default |

Other rules:

- **Excluded members.** `deduct.pf = 0` with wages above the ceiling marks an excluded employee: no line is written and an info finding is raised. `deduct.pf = 0` within the ceiling withholds the line.
- **Payroll differences.** A payroll PF deduction that differs from the computed EE gives a warning; the file shows the computed amount.
- **Ceiling change (wage month 2026-09).** The ceiling rises from ₹15,000 to ₹25,000 on 17 Sep 2026, inside the month. As in the compliance validator, Records does not choose a basis: it produces one file per basis (`_ceiling15000`, `_ceiling25000`) with a `RET_ECR_STRADDLE` warning, or only the basis chosen with `epf_ceiling`. The reported EPFO FAQ method (16/30 and 14/30 apportionment) is not implemented, because its worked examples conflict (KPMG flash alert, staffnews, psuconnect).
- **Owner template.** Wage months up to 2026-06 use `K-EPF-ECR1952`. From 2026-07, the owner's pack prescribes `C-EPF-VII` (Form VII, EPF Scheme 2026, G.S.R. 525(E)), which has 14 columns. Column 1 is the location's `pf_code`. Columns 12–14 (principal employer and engagement period) are left blank with a warning for contract workers, and a refund of advances gets a warning because Form VII has no column for it. Provenance: owner_supplied_unverified. The `#~#` text keeps the ECR 2.0 layout, with a `RET_EPF_SCHEME_2026` warning to confirm the portal's current layout.

## ESI — monthly contribution (`esi`)

| Item | Rule | Provenance |
|---|---|---|
| columns | IP number (10 digits), IP name, days paid/payable, total monthly wages, reason code for zero working days, last working day | corroborated_secondary; exact header wording engineering_default |
| eligibility | gross less OT, bonus, arrears and leave encashment ≤ ₹21,000 (as in the validator). Coverage continues within the contribution period (Apr–Sep / Oct–Mar). An above-ceiling member with payroll ESI and no earlier month in the data is included with a warning | params + corroborated_secondary |
| days | days payable, fractions rounded up | corroborated_secondary (single source) |
| total monthly wages | month gross, 2 decimals | engineering_default (format) |
| reason code / last working day | 0, or 2 (left service) with DD/MM/YYYY when the date of leaving falls in the month. Zero days with no date of leaving is withheld | reason list corroborated_secondary; numbering engineering_default |
| contributions (summary only) | EE 0.75% rounded up (0 when the average daily wage ≤ ₹176), ER 3.25% rounded up | params |

Files:

- `ESIC_MC_<period>_<location>.xlsx` has the portal columns, with all cells as text. Save it as `.xls` (Excel 97-2003) before upload.
- `ESIC_MC_statement_….xlsx` is the owner's `K-ESI-MC` template, with Sl. No., the portal columns and the computed EE/ER.

## Professional tax — Karnataka and Maharashtra (`pt_karnataka`, `pt_maharashtra`)

- **Slab amounts.** Per employee, from params `pt.slabs[state]`: Karnataka ≥ ₹25,000 → ₹200 (₹300 in February); Maharashtra is gendered (men ₹175 / ₹200 / ₹300, women exempt up to ₹25,000). Gross not supplied, or a gender other than M/F for Maharashtra, withholds the employee.
- **Statement.** `PT_<State>_<period>_<location>.pdf/.xlsx`, rendered by the statutory renderer, lists the gross, the slab amount, the payroll deduction and the slab applied. The total is withheld while any row is not computed.
- **Owner template.** `…_slabwise.xlsx` fills `K-PT-STMT`: per slab the rate, number of employees, tax deductible, tax deducted (payroll) and the difference.

## Labour welfare fund (`lwf_maharashtra`, `lwf_karnataka`)

- **Maharashtra.** ₹25 employee + ₹75 employer per employee per half-year, from the owner's pack row MH-LWF-HY (params `lwf.*[Maharashtra]`, owner_supplied_unverified). Employees on the period's last-month record are counted, unless they left before its last day. Category exclusions are not modelled and get a warning. The output fills `K-LWF-STMT`.
- **Karnataka.** No sourced amounts, so the result is blocked. Nothing is assumed.

## Verification

- Unit tests (`returnsout_test.go`, `templates_test.go`) cover hand-worked cases: ceiling boundaries, 50-paise rounding, the October 2026 ceiling, the straddle month and choosing its basis, a missing UAN, a non-Latin name and a missing basic, age 58 (before the month, on day 1, inside the month, unknown DOB), refund of advances, an excluded member, payroll differences, ESI OT exclusion, continuation, zero-day reason codes, rounding up of days, PT slabs including February, the Maharashtra gender slabs and a withheld total, the LWF statement, template cells read back with openpyxl, row insertion beyond the template's capacity, and no formulas.
- `qa/verify_ecr.py DATASET_JSON LOCATIONS_JSON ECR_DIR` is an independent Python check that shares no code with this package. It recomputes every ECR line from the dataset. Use `RECORDS_QA_ECR_OUT=<dir> go test ./platform -run TestGenerateReturnFiles` to export the demo dataset and every demo ECR file.

## Professional tax deduction statement — any other state (`pt_state`)

- **What it is.** "Professional Tax deduction statement — <State> — <Month YYYY>": one row per employee with a wage row at the location (code, name, gross, PT deducted, remarks), with totals, employer, establishment and address, the PT registration when the location has one, the state and the wage month. PDF and XLSX from the statutory renderer, landscape. Labelled "Statement prepared from client data; not a government form." It carries no form number, rule citation or due date of its own.
- **When it is offered.** `RuleKey` falls back to `pt_state` (`compliance.PTStatementFor`) for a PT item of a state other than Karnataka and Maharashtra (those keep `pt_karnataka` / `pt_maharashtra`) when the item is either an owner-calendar "Monthly PT Remittance/Return" row (wage month = the month before the due month, an engineering default flagged with `RET_PT_WAGE_MONTH_ASSUMED`) or a printable owner-pack PT rule with a monthly, quarterly or half-yearly schedule (e.g. TN-PT-RET-GCC: April–September summed). Annual returns, PTEC, employer-tax and rows without a stated frequency are not offered. GET /returns marks offered items with `generator`.
- **Amounts.** PT deducted is `deductions.pt` as supplied — never computed: Records holds no sourced slab for these states, so there is no slab column. Zero is a supplied value; a blank or invalid PT withholds that employee's amount (blank cell, `RET_PT_MEMBER_WITHHELD`) and the PT total (`RET_PT_TOTAL_PARTIAL`). No PT column in any wage row blocks the statement (`RET_PT_COLUMN_MISSING`). Employees of the location with no wage row are listed in `RET_PT_NO_WAGE_ROW`; codes not in Employees in `RET_PT_UNKNOWN_EMPLOYEE`.
- **No PT in this state.** From repo data only: Haryana (the researched "Not applicable" entry) and Odisha from 1 April 2026 (owner pack OD-PT-ABOLISHED, repealed). No item is offered; a direct `pt_state` request returns a blocked "(no PT in this state)" result with `RET_PT_NOT_LEVIED` and no file.

## Not yet generated

- Annual, half-yearly or quarterly PT returns in their prescribed forms (KA Form 5, MH III-B annual, TN Form-14/15, Kerala half-yearly, MP/Sikkim quarterly), PTEC, and slab computation outside Karnataka and Maharashtra.
- Karnataka LWF (amounts not sourced) and other states' LWF.
- TN Factories Form 22: the owner's template holds only the heading and a layout note, so there is nothing to fill; the workbench lists it as an unsupported format.

## Return workbench (RET02) — annual and half-yearly returns

`workbench_schema_gen.py` reads the owner templates of CLRA XXIV/XXV, ISMW XXIII/XXIV, MW Form III, Bonus Form D, TN Factories Form 22, MH S&E Form R and the Central Labour Code returns (OSH Form XVII and XVIII, SS Form XXIII and XXVI) with openpyxl at build time into `workbench_schema.v1.json` (fields, repeatable tables, Men/Women/children/Total sum checks, template sha256). The platform (`backend/platform/workbench.go`) prefills fields from the workspace where a binding exists, keeps saved versions, checks required fields, number/date formats and totals, and `FillWorkbench` fills the owner's template through `workbench_fill.py`: every value is text (data_type "s"), never a formula; table rows are inserted when more are entered than the template holds. Rebuild the schema after a template changes (a sha256 mismatch refuses to fill). Prepared from your data; Records does not file returns.

# Package `compliance`

This package implements `workforce.Compliance`: the `Regime`, `Validate`, `Resolve` and `Restructure` methods. It also exposes `Engine.Parameters(date)` and `Engine.Commencement()` for `GET /parameters` and `GET /regime`, and `Catalogue` / `ChecksForTier` for `GET /plans`.

```go
e := compliance.MustNew()          // loads embedded params.v1.json
var c workforce.Compliance = e
```

All data used in tests is synthetic.

## Principles

- **Exact arithmetic.** All arithmetic uses `math/big.Rat` on plain decimal strings. Money is shown at scale 2, rounded half away from zero. No `float64` is used.
- **Blank is not zero.** An empty string means *not supplied*. A check that needs a blank value is not run for that record, and the report says so; the value is never assumed to be 0. A blank gross, total deductions or net paid is itself a `FREE_MISSING` finding.
- **Effective dating.** Parameters are looked up by the dates of the wage month. When a parameter changes inside a month (for example the EPF ceiling on 17 Sep 2026), the engine flags it and does not choose silently.
- **Honest provenance.** Every parameter and rule carries `workforce.Provenance`. No entry is marked `official_verified`, because the official sites (epfindia, esic, labour.gov.in, indiacode) could not be reached from the build environment. A test enforces this.

## Regime

| Wage month | `Regime()` |
|---|---|
| Ends before 2025-11-21 | `pre_code` |
| Starts on or after 2025-11-21 | `labour_code` |
| Contains 2025-11-21 (2025-11) | `transition`. `Validate` emits a `FREE_PERIOD_REGIME` warning asking for the period to be split, and `Resolve` offers both format sets, flagged. |
| Malformed | `unknown` |

## Tiers and counting

The checks of every tier are run. Findings from tiers above the requested tier are only **counted** in `LockedByTier`; their details, unchecked reasons and parameters are not shown. Free checks are always shown in full.

`ChecksRun` counts the evaluations in the visible tiers, where one evaluation is one check on one record, employee, group or period. An evaluation passes when it produces no finding above `info`. `Unchecked` lists the checks that could not run and gives the reason.

Finding IDs are deterministic: `CHECK:period:location:employee:field`, with `#n` added when the same ID occurs more than once. `Source` is copied from `MonthRecord.Source`. Severity `critical` means `Blocking=true`.

## Checks catalogue

| Code | Tier | Rule | Source / provenance | Severity | Inputs | Remedy |
|---|---|---|---|---|---|---|
| FREE_PERIOD_REGIME | free | Wage month is pre-code, Labour Code or transition | S.O. 5319–5322(E) · corroborated_secondary | warning (transition), critical (bad period) | period | Split 2025-11 at 21 Nov or document the regime |
| FREE_IDENTITY | free | Code present; employee exists; name present; period valid | data integrity · engineering_default | critical / error | employee_code, emp.name, period | Add/correct the employee |
| FREE_DUPLICATE | free | One row per employee/location/period | data integrity · engineering_default | critical | keys | Remove/merge the duplicate |
| FREE_MISSING | free | Gross, total deductions and net supplied | blank ≠ zero · engineering_default | error | gross, total_deductions, net_paid | Supply the value |
| FREE_NUMBER_FORMAT | free | Numeric cells are plain decimals | engineering_default | critical | all numbers | Correct the cell |
| FREE_GROSS_SUM | free | gross = Σ supplied earnings (exact) | PoW Act s.5/7; CoW ss.17–18 · engineering_default | error | earnings.*, gross | Correct gross/components |
| FREE_DEDUCT_SUM | free | total = Σ supplied deductions | same | error | deductions.* | Correct |
| FREE_NET | free | net = gross − total deductions | same | error | gross, total, net | Correct |
| FREE_DAYS_RANGE | free | Day counts ≤ days in month (leap years honoured); no attendance after the month end | calendar | error | days_*, weekly_offs, holidays, leave, attendance | Correct |
| FREE_ATTENDANCE_COUNT | free | days_worked = #P + 0.5×#HD | engineering_default | error | attendance, days_worked | Reconcile the muster roll |
| FREE_DATES | free | DOJ after period end; DOL before period start but paid | engineering_default | error | doj, dol, gross, days_worked | Correct dates |
| FREE_NEGATIVE | free | No negative values | engineering_default | error | all numbers | Use deductions for recoveries |
| BASIC_PF_BASE | basic | base = min(basic+DA, ceiling in force); a month straddling a ceiling change is flagged when wages exceed the old ceiling; blank PF → info | EPF Act s.6, Scheme paras 26/29; S.O. 5109(E) · corroborated_secondary | warning / info | basic, da, period | Split the period / document the policy |
| BASIC_PF_AMOUNT | basic | deduct.pf = round(12% × base, nearest rupee, 50p up). In a straddle month either ceiling is accepted. Uncapped → info. 0 above the ceiling → info (excluded employee?) | same | error (below), warning (above) | deductions.pf | Recompute |
| BASIC_ESI_ELIGIBILITY | basic | ESI wages (gross − OT − bonus − arrears − leave encashment) ≤ 21000 → ESI expected. Average daily wage ≤ 176 → employee share nil. Above the ceiling with ESI → info (continuation) | ESI Act/Rules r.50–51 · corroborated_secondary | error (warning if the location has no ESI code) | gross, earnings, deductions.esi, days_payable | Deduct ESI or record the reason |
| BASIC_ESI_AMOUNT | basic | deduct.esi = ceil(0.75% × gross, rupee) | same | warning (±₹1), error | gross, deductions.esi | Recompute |
| BASIC_STATUTORY_IDS | basic | UAN (12 digits) when PF > 0; ESI number when ESI > 0 | corroborated_secondary | error / warning | emp.uan, emp.esi_no | Record the IDs |
| BASIC_REGISTER_FIELDS | basic | father/spouse, gender, DOJ, designation present (once per employee) | register columns · corroborated_secondary | warning | employee facts | Complete the Employees sheet |
| PREM_MIN_WAGE | premium | Monthly rate ≥ table; daily rate ≥ table ÷ 26; earned basic+DA ≥ table × days_payable ÷ days in month | **SAMPLE table** · engineering_default | warning, prefixed `[SAMPLE TABLE – not a notified rate]` | state, skill_category, rate, basis, basic, da, days_payable | Pay at least the notified minimum |
| PREM_OT | premium | ot_wages ≥ ot_hours × (basic+DA) ÷ days_payable ÷ 8 × 2 (±₹1) | Factories Act s.59; CoW s.27 · corroborated_secondary; hourly basis engineering_default | error (under), info (over), warning (hours missing) | ot_hours, ot_wages, basic, da, days_payable | Pay OT at twice the ordinary rate |
| PREM_EQUAL_PAY | premium | Same period + location + designation + rate basis: average-rate gap between genders > 10% | ER Act s.4; CoW s.3 · threshold engineering_default | warning | gender, designation, rate | Document an objective reason or correct |
| PREM_PT | premium | deduct.pt = state slab (Karnataka, Maharashtra) | State PT Acts · corroborated_secondary | warning | state, gross, gender, deductions.pt | Deduct per slab |
| PREM_LWF | premium | — | No sourced rates | always unchecked | — | — |
| PREM_LEAVE | premium | #L in attendance = Σ leave_days | engineering_default | error / warning | attendance, leave_days | Reconcile |
| PLAT_WAGE_DEFINITION | platinum | CoW s.2(y) 50% rule (see Restructure) for labour-code/transition months; pre-code months unchecked | CoW s.2(y) · corroborated_secondary | warning | earnings.* | Restructure or compute PF/ESI/gratuity on deemed wages |

## Parameters (`params.v1.json`)

| Key | Value | Effective | Jurisdiction | Status | Source |
|---|---|---|---|---|---|
| labour_codes.commencement | 2025-11-21 | — | Central | corroborated_secondary | S.O. 5319–5322(E); ksandk.com; KPMG flash |
| epf.wage_ceiling | 15000.00 | 2014-09-01 → 2026-09-16 | Central | corroborated_secondary | G.S.R. 609(E) 2014; moneylife |
| epf.wage_ceiling | 25000.00 | from 2026-09-17 | Central | corroborated_secondary | S.O. 5109(E); BDO; newsonair; corporateprofessionals; owner |
| epf.employee_rate | 12% (nearest rupee, 50p up) | — | Central | corroborated_secondary | EPF Act s.6; Scheme para 29(4) (thetaxtalk) |
| epf.employer_rate | 12% (EPS 8.33% capped + EPF 3.67%) | — | Central | corroborated_secondary | bankbazaar; zoho |
| epf.eps_rate | 8.33% | — | Central | corroborated_secondary | EPS 1995 para 3 |
| esi.wage_ceiling | 21000.00 | from 2017-01-01 | Central | corroborated_secondary | vikaspedia; taxclue |
| esi.employee_rate | 0.75% (ceil rupee) | from 2019-07-01 | Central | corroborated_secondary | taxclue; petpooja (rounding sources conflict) |
| esi.employer_rate | 3.25% (ceil rupee) | from 2019-07-01 | Central | corroborated_secondary | taxclue; mercans |
| esi.employee_exempt_avg_daily_wage | 176.00 | — | Central | corroborated_secondary | petpooja et al. (one source says 137) |
| code_wages.exclusion_cap | 50% | from 2025-11-21 | Central | corroborated_secondary | CoW 2019 s.2(y); taxmann; livelaw |
| ot.multiplier | 2 | — | Central | corroborated_secondary | Factories Act s.59(1); CoW s.27 |
| ot.hours_per_day | 8 | — | Central | engineering_default | hourly-rate divisor |
| equal_pay.gap_threshold | 10% | — | Central | engineering_default | screening only |
| pt.slabs | <25000: 0; ≥25000: 200 (Feb 300) | from 2025-04-01 | Karnataka | corroborated_secondary | KTPTCE (Amendment) Act 2025; lexplosion; ascent-hr; ksandk |
| pt.slabs | M: ≤7500 0, ≤10000 175, >10000 200 (Feb 300); F: ≤25000 0, >25000 200 (Feb 300) | from 2023-04-01 | Maharashtra | corroborated_secondary | zoho; kredily; bankbazaar (one source says March) |
| min_wage.monthly | **SAMPLE** KA 14000/15000/16000/17500; MH 13500/14500/15500/17000; TN 13000/14000/15000/16500; HR 11500/12500/14000/15500 (unskilled/semi/skilled/highly) | from 2025-04-01 | 4 states | engineering_default, note "SAMPLE – replace with notified rates" | none: illustrative |
| min_wage.daily_divisor | 26 | — | Central | engineering_default | — |

Professional tax for Tamil Nadu (a half-yearly local-body tax) and Haryana has no sourced data, and neither does LWF for any state. These checks are reported in `Unchecked`.

## Rounding policies

| Item | Policy | Status |
|---|---|---|
| EPF/EPS contributions | nearest rupee, 50 paise up (`nearest_rupee_half_up`) | corroborated_secondary (Scheme para 29(4)) |
| ESI contributions | next higher rupee (`ceil_rupee`); a ±₹1 difference is a warning | corroborated_secondary, sources conflict |
| Displayed money | 2 dp, half away from zero | engineering_default |
| Arithmetic checks (gross/deductions/net) | exact, no tolerance | engineering_default |
| OT | expected value at 2 dp; ±₹1 tolerance | engineering_default |

## Restructure (Code on Wages s.2(y))

- **Wages as paid** = basic + DA. Retaining allowance has no input key.
- **Exclusions counted in the 50% proviso:**
  - HRA (f)
  - conveyance (d)
  - OT (h)
  - bonus (a)
- **Other allowances** (special, other_allowance, incentive and unknown keys) are not in the exclusion list, so they are treated as **wages** under the plain reading. This is an engineering policy and is caveated.
- **Left out of the monthly test:** arrears and leave encashment.
- **The calculation:**
  - excess = max(0, exclusions − 50% × total).
  - wages per Code = basic + DA + other allowances + excess.
  - PF bases are capped at the ceiling in force on the first day of the month.
  - employer PF delta = 12% × base per Code − 12% × base now, each rounded to the rupee.
- **Output:** a proposal text per employee plus a caveat list. Proposals only.

## Resolve

The function works through each location, filtered by `LocationIDs` and `Zones`, and each month from `PeriodFrom` to `PeriodTo`.

1. **Match the format.** A format is a candidate when all of these hold:
   - Its state is the location's state or `Central`.
   - Its act code is in `ActCodes`, when given.
   - It is in `FormatIDs`, when given.
   - It matches the inspection preset.
   - `ValidFrom`/`ValidTo` overlap the month.
2. **Check the establishment type.** If the location has no recognised establishment type, or the format declares none, the result is `insufficient_evidence`. If the types do not intersect, the format is dropped, or reported `not_applicable` when it was named in `FormatIDs`.
3. **Check the regime.** The format's regime must match the month's regime; a transition month gets both, flagged. A format regime of `""` or `any` always matches. This lets state S&E, PT and LWF forms, whose Acts are not repealed by the Codes, be marked as such.
4. **Report missing formats.** Suppose a state/act group has only pre-code formats and the month is a Labour Code month. The result is then one `format_not_supplied` item with `FormatID = "format_not_supplied:<act>:<state>"` and the reason "Labour Code format for <state>/<act> not in library". The reverse case, a pre-code month with only Labour Code formats, is handled the same way.

Inspection presets:

| Preset | Formats included |
|---|---|
| `labour` | act codes clra, se, factories, bocw, mw, pow, er, mb, code_wages, code_oshwc |
| `pf` | inspections containing pf, the pf act, and wage registers |
| `esi` | inspections containing esi, the esi act, wage registers, and the accident book |
| `pt` / `lwf` / `factory` / `bocw` | that inspection or act |
| anything else | formats whose inspections contain that value |

## Known limitations

- No parameter is `official_verified`. Each one should be re-verified against the Gazette, EPFO and ESIC before production use.
- The EPF Scheme 2026 and the Code on Social Security (Central) Rules 2026 were reported in secondary sources. Their rates are assumed unchanged.
- How the 2026-09 EPF ceiling straddle is treated is pending EPFO guidance. The engine accepts either ceiling and warns.
- The minimum-wage table is a **SAMPLE**. Findings against it are screening warnings, not compliance conclusions. Variable DA revisions and zone-wise rates are not modelled.
- The OT hourly rate uses basic + DA ÷ days payable ÷ 8. Statutory "ordinary rate" definitions and state rules differ.
- ESI: the following are not modelled:
  - contribution-period continuation, which is reported as info
  - the ₹25,000 ceiling for persons with disability
  - coverage of the establishment, which is inferred from `registrations.esi_code`
- EPF: the following are not modelled:
  - the 10% rate for some establishment classes
  - EDLI and admin charges
  - international workers
  - the excluded-employee status, which is reported as info
- PT exemptions are not modelled: senior citizens, disability, and parents of disabled children.
- Equal-pay screening compares average rates only. It cannot judge "same or similar work".
- `BASIC_REGISTER_FIELDS` checks dataset facts only. Per-format missing columns come from the renderer.

## Proposed contract additions (not made; `workforce/types.go` is integrator-owned)

1. Add `FormatEntry.Regime` value `"any"` to the documented set, for state Acts that survive the Codes (S&E, PT, LWF). `Resolve` already honours it.
2. Add an optional `Earnings` key `retaining` (retaining allowance), which is part of wages under s.2(y) and the EPF Act.
3. Add an optional `RestructureLine.GratuityBaseDelta`. It is currently described in the proposal text.
4. Add an optional `Location.Registrations["esi_code"]` convention to the contract. The engine uses it to decide whether a missing ESI deduction is an error or a warning.

## Researched returns sheet (returns calendar)

`returns_researched.v1.csv` lists returns read from official sources (State Acts and Rules, Gazettes, India Code, EPFO, State tax/labour sites), one row per obligation: jurisdiction (Central or a State/UT), Act, `act_code`, era (`pre_code`, `code`, `continuing`), form, title, frequency, the cycle-end `periods` with `offset_months`/`due_day` (comma lists when the two half-years differ), the due rule in words, authority, applicability, `applicable_from`/`applicable_to`, legal status, verification and the source URL. `returns_researched.go` embeds and validates it at start-up (unique ids, known jurisdictions and enums, a source on every row, unverified rows must name the unverified fields, pre-Code rows need `applicable_to`, `rule_key` must be a sourced due rule, the schedule may name fewer cycles than the frequency allows, e.g. a half-yearly return only for January–June, never more) and adds it to `ReturnsCalendar` after the owner pack. The evidence for each row (quoted rule text, sha256 of the file read) is in `docs/research/RETURNS_RESEARCHED_SOURCES.csv`.

- **Only verified, in-force, periodic rows are dated.** Items have origin `researched_rule` and provenance status `official_verified`. Draft, not-in-force, unverified and event rows are listed in `unsupported` with the reason and source. No form number or date is filled in where the source did not give one.
- **Code-era cutoff.** A `pre_code` row is dated only for cycles starting before the Codes' commencement (21-11-2025); a cycle straddling it carries `format_note` "covers wages up to … only", later cycles are reported once as repealed. A `code` row is dated only for cycles ending on or after `applicable_from` (the date the State rules took effect).
- **Same obligation as a sourced rule.** A row with `rule_key` (e.g. EPF ECR, ER-I, MH LWF) agreeing with that rule's date is added to its `corroborations`; a different date is listed as a second item with `conflict` set on both. A row giving the same date and form as an owner-pack item, or the same date and kind (annual / half-yearly) as an owner-calendar entry of the same Act, corroborates it instead of listing the return twice.
- **Generators.** The sheet adds no generators; generated files remain only for the existing rule keys (PF ECR, ESI, PT KA/MH, LWF MH/KA).

## Owner returns pack (returns calendar)

`returns_pack.v1.json` encodes the owner's Karma Returns Pack workbook `03_Calendar_and_Universe/Karma_Returns_Universe_and_Calendar_v1.0.xlsx`. It is regenerated with `python3 -I tools/returns_pack/convert_pack.py <pack>/Returns backend/compliance/returns_pack.v1.json`; the workbook's sha256 is recorded in the file. `returns_pack.go` adds it to `ReturnsCalendar`. Every item it adds has provenance status `owner_supplied_unverified` and cites the sheet row.

The three sheets are encoded as follows:

- **Universe_Statutory (79 rows).** Each row is kept verbatim. `SCHEDULES` in the converter is a hand-written reading of each due-date text, one entry per return id, so every interpretation can be reviewed; 48 rows get one or more schedules. The other rows are listed in `unsupported` with the reason: event-driven, register, draft rules not in force, insufficient evidence, or not machine-readable.
  - **Establishment filter.** Contract-labour returns (CLRA/ISMW/OSH contract labour) apply only to locations with `contractor_site` or a CLRA licence; Factories returns only to factories; S&E returns only to shops/commercial.
  - **Facts Records does not hold.** Returns for trade unions, aggregators and international workers are listed as not computed, with the reason.
  - **Portal-only returns.** These carry `portal_only: true` and `format_note: "portal only, no printable format"`.
  - **Rows with two dates.** Bihar, Gujarat and Mizoram OSH annual returns give two dates in the notified text; both instances are listed, each with `conflict` set.
- **Calendar_2026 (650 dated rows).** States are normalised. Each row becomes an `owner_calendar` item with `period_basis: "due_month"`, because the calendar states no wage period. CLRA, Factories and S&E rows use the same establishment filter.
- **Universe_All_Jurisdictions.** Of these rows, 238 are neither statutory rows nor calendar rows. They are listed in `unsupported` as obligations with no due-date rule.

When a pack row or calendar entry concerns the same obligation as a researched rule, the two are compared. The mapping is `packEquivalent`, plus `calendarRule` for calendar rows: EPF ECR, ESI, KA/MH PT monthly and KA/MH LWF.

- **Same due date.** The pack is recorded in the item's `corroborations`.
- **Different date.** Both items are kept, and each states the conflict in `conflict`.

`TestOwnerPackConflicts` fixes the complete list for the demo states (2025-10 to 2026-12). Today the only conflict is Maharashtra PT for wage months 2025-12 and 2026-01: the researched rule gives the end of the following month (before the March 2026 change, single secondary source), while the owner's calendar gives the 15th (2026-01-15 and 2026-02-15).

The engine keeps the three existing `unsupported` notes for Tamil Nadu PT/LWF and Haryana LWF. They now also point to the owner-pack items.

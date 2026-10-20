# Input template: complete, tailored, and the Karma template reconciliation

Owner question (19 October 2026): "what about the Karma template? has that been finalised and filtered according to the
registers' requirement, asking only to fill those details, else it's overwhelming for them."

Answer: the input template is now built per scope. The complete template (278 columns over 8 data sheets) stays available;
the default download is a tailored workbook that asks only for the columns the registers and returns in the client's scope
need, required columns first, with a README that says, for every column, which forms need it.

## 1. How the tailored template is built (workstream T, `backend/platform/template_tailored.go`)

1. **Scope**: entity (client), locations, period or period range, optional Acts, inspection type or quick-bundle preset
   (`labour`, `factory`, `clra`, `pf`, `esi`, `pt_lwf`, `bocw`), format ids, and the validation tier (default: the org's plan).
2. **Applicable outputs**: the same `Resolve` the bundle uses (published builder formats included through `libFor`), then
   H's scope overrides (`scopeApplyOverrides`): held or excluded registers are dropped and listed in `skipped_by_override`.
3. **Fields**: every column and header binding of each applicable format is mapped to the input column that supplies it
   (`tplBindingCols`: `emp.*` → Employees, `month.*`/`earn.*`/`deduct.*`/`rate.*`/`leave.*` → Monthly, `att.day:n`/`att.in:n` →
   Attendance (the whole month), `event.*` → Events, `acc.*` → Accidents, `mat.*` → Maternity, `bonus.*` → Bonus, `loc.*` →
   Locations; computed `calc.*` and `op.*` bindings map to their operands; signatures and hand-filled columns need nothing).
4. **Validation**: the columns read by active, implemented rules at the chosen tier whose scope matches (state, establishment
   type, Act family gated on the applicable Acts) are added as `optional` with `checked_by`. A check never adds an event sheet
   or a migrant-worker column on its own.
5. **Classification**: `required` (an applicable output cannot be produced without it), `conditional` (only for some employees
   or events: leavers, PF/ESI members, contract and migrant workers, overtime, piece work, earnings or deductions not paid, and
   every column of the Events, Accidents, Maternity and Bonus sheets — "fill only if this happened"), `optional` (checks only).
   Row keys the upload parser needs are always included. Each column keeps `needed_by` (form labels) and `checked_by` (rule ids).
6. **Workbook**: only the needed sheets and columns, ordered keys → required → conditional → optional; Locations pre-filled
   with the scope's locations; event sheets have no example row; README lists column, plain-words label, requirement,
   "needed for: Form XIII, Form XVI …", type and notes. Header names are the canonical input names, so the upload parser is
   unchanged.

API (all `source.read`, computations without storage):
`GET /api/v2/templates/input.xlsx?scope=<json>` or `?location_ids=…&period=…&preset=…&tier=…` (tailored),
`GET /api/v2/templates/input.xlsx` or `?complete=1` (complete, unchanged), `POST /templates/input.xlsx` (JSON scope),
`GET|POST /templates/requirements` (the requirement set as JSON), `POST /templates/check {dataset_id, scope}` (upload check:
per output, the required columns blank in the dataset, e.g. "Form T … cannot be produced: 'designation' blank for 12 employees";
conditional and optional columns are never demanded).

UI: `TemplateBuilder.vue` on the data upload step (Data page and the run Sources step) and in MySpace ("Download my template");
scope defaults from the header context switcher; "You need to fill N columns for M registers and returns" with expandable lists;
consultant and contractor portfolios get one download per client or employer. `UploadReadiness.vue` shows the upload check on
the upload step and the dataset page.

## 2. Column counts on the synthetic demo data (pre-Code period October 2025 unless stated)

"To fill" = row keys + required columns. Attendance counts its 31 day columns.

| Scope | Outputs | Columns | To fill | Only if it applies | Optional (checks) | Sheets |
|---|---|---|---|---|---|---|
| Complete template | all | 278 | — | — | — | 8 |
| Bengaluru shop (S&E only), free | 14 | 164 | 67 | 76 | 21 | Locations, Employees, Monthly, Attendance, Events, Maternity, Bonus — no Accidents, no factory or CLRA columns |
| Bengaluru shop, premium | 14 | 168 | 67 | 76 | 25 | same; 4 more check-only columns |
| Gurugram shop, free | 12 | 156 | 62 | 62 | 32 | as Bengaluru |
| Pune factory, free | 10 | 146 | 66 | 51 | 29 | adds Accidents |
| Chennai contractor site, free | 16 | 172 | 72 | 75 | 25 | adds Accidents, principal employer and contractor |
| Chennai, CLRA preset | 11 | 121 | 68 | 23 | 30 | no Maternity, Bonus or Accidents |
| Pune + Chennai, free | 24 | 180 | 77 | 84 | 19 | |
| All four locations, free | 46 | 190 | 81 | 99 | 10 | |
| All four locations, August 2026 (Labour Codes), free | 17 | 205 | 123 | 70 | 12 | adds in/out times (Labour Code attendance) |

## 3. Reconciliation with the owner's Karma template

Sources read (owner-supplied specifications, not client data; read-only, no macros run, not committed):
the Karma Registers Pack Part 3 master fill-in workbook (`Karma_Registers_Master_Formula_v1.xlsx`: data sheets Setup,
Employees, Wages, Attendance, Times, Leave, OT, Events, Contractors), the Control Panel middle layer
(`Registers_Engine_Control_Panel1.xlsx`: Middle_Employee 68, Middle_Earnings 118, Middle_AttLeave 126, Middle_Accident 18
columns), INPUT_SCHEMA (131 rows, already crosswalked in `backend/platform/ownerref/rr_mapping.v1.json`),
`Registers_Engine_Matrices_V1.xlsx` (RequiredFields_V1) and `Registers_Engine_Implementation_Spec_v2.xlsx`
(Canonical_Middle_Layer: Employee, Earnings, Attendance & Leave, Accident).

**Result: the Karma template is not a single finalised column set.** The owner material carries two layouts — the 4-sheet
middle layer (330 columns, data domains Employee / Earnings / AttLeave / Accident, as in `data_domains_required` of
REGISTER_MASTER) and the 9-sheet master fill-in (about 270 columns including 62 in/out time columns). Neither is filtered by
register; both ask for every column. Records' input template covers the register-relevant content of both under canonical
names, and the tailored template is the per-register filtering the owner asked for. RequiredFields_V1 (7 register keys) agrees
with the tailored result for those forms (e.g. Form B wages: employee, location, month, gross, earnings, deductions, net pay).

### 3.1 Master fill-in workbook → Records columns

| Karma sheet.column | Records column | Note |
|---|---|---|
| Employees: code, name, surname, gender, father, dob, nationality, education, doj, designation, department, location, nature_work, mobile, uan, pan, esic, addr_present, addr_perm, service_book, doe, exit_reason, ident_mark, nominee | employee_code, name, surname, gender, father_or_spouse, dob, nationality, education_level, doj, designation, department, location_name, nature_of_work, mobile, uan, pan, esi_no, address, permanent_address, service_book_no, dol, termination_reason, identification_marks, nominee | same meaning |
| Employees.category (HS/S/SS/US) | skill_category (highly_skilled / skilled / semi_skilled / unskilled) | **difference**: codes; a mapping lookup converts |
| Employees.emptype (P/T/FT/T/B) | nature (permanent / temporary / contract / apprentice) | **difference**: fixed-term and badli have no Records value |
| Employees.aadhaar, bank_ac | aadhaar_masked, bank_account_masked | **difference**: Records accepts masked numbers only |
| Employees.bank, ifsc | bank_name, bank_ifsc | same |
| Employees.shift, wage_period_type | Monthly.shift, Monthly.wage_period_kind | **difference**: per month in Records |
| Employees.contractor (contractor code) | Employees.contractor (contractor name as on the location) | **difference**: code vs name |
| Employees.token, lwf (LWF no.), remarks | — | **difference**: no Records column (token and LWF number are not bound by any catalogue form) |
| Wages: month, code, units, ot_hours, rate_basic, rate_da, rate_allow, basic, da, hra, allow, ot_wages, pf, esi, pt, lwf, society, itax, insurance, advance, fine, damage, other_ded, net, pay_date, txn | period, employee_code, units_worked, ot_hours, rate_basic, rate_da, rate_allowances, earn_basic, earn_da, earn_hra, earn_other_allowance, earn_ot_wages, deduct_pf, deduct_esi, deduct_pt, deduct_lwf, deduct_society, deduct_tds, deduct_insurance, deduct_advance, deduct_fines, deduct_damage, deduct_other, net_paid, payment_date, payment_ref | same |
| Wages.days ("Days Worked / Payable") | days_worked and days_payable | **difference**: one Karma column, two Records columns |
| Wages.gross, total_ded ("blank = auto sum") | gross, total_deductions | **difference**: Records requires the stated amounts and reconciles them (never auto-sums) |
| Wages.min_basic, min_da | — | **difference**: Records takes minimum rates from the minimum-wage master, not from the upload |
| Wages.special_basic, other_earn | — | **difference**: no exact Records component (nearest: earn_other_allowance) |
| Wages.er_pf (employer share) | — | **difference**: the data model has employer contributions; the input template has no column yet |
| Attendance d1..d31 | Attendance d1..d31 | same layout; codes P/A/L/WO/H/HD |
| Times dN_in, dN_out (62 columns) | Attendance tN "HH:MM-HH:MM" (31 columns) | **difference**: one combined column per day |
| Leave (one row per employee per **year**): el_open/added/availed/close, ml_*, ol_* | Monthly leave_opening/leave_earned/leave_el/leave_closing, leave_sl_*, leave_other_* (per **month**) | **difference**: yearly vs monthly grain |
| Leave cr_* (compensatory rest), leave_from/leave_to | — | **difference**: no Records column |
| Leave.leave_wages | Monthly.earn_leave_wages | same |
| OT (one row per occasion): date, extent, hours, normal_hours, ot_rate, earnings, paid_date | Monthly ot_dates, ot_extent, ot_hours, normal_hours, ot_rate, earn_ot_wages, ot_payment_date (one row per month, lists) | **difference**: grain |
| Events: type (Fine/Damage/Advance/Loan), code, date, particulars, showcause, witness, amount, instalments + instalment_amt, first, last, realised | Events: type (fine/damage/advance), employee_code, date, particulars, showed_cause, heard_by, amount, installment, first_recovery, last_recovery, realised_on | **difference**: "Loan" type not accepted; instalment count and amount in one text column; first/last as dates, not months |
| Contractors (code, name, address, nature, location, licence, from, to, max workers) | Locations principal_employer, contractor, nature_of_work, reg_clra_licence; CLRA per contractor on the location profile | **difference**: Records keeps contractors on the location/contract records, not in the upload |
| Setup (establishment name, address, employer/manager, registration no., state, establishment type, headcount, contractor and principal employer headers) | Locations location_name, address, manager_name, reg_*, state, establishment_types, headcount, contractor, principal_employer | same (the tailored template pre-fills Locations) |
| Setup owner name, PAN/TAN of employer, department header | — | **difference**: not in the input template |

### 3.2 Middle layer / INPUT_SCHEMA (131 rows)

Crosswalk in `rr_mapping.v1.json` (`records_target`): 78 rows map to a Records column; 53 have no target. The unmapped
ones are working-hours and rest-interval fields (8), PF/ESI/LWF applicability flags and registration details (9),
nominee details beyond the name (5), derived fields (age, tenure, completed_15_years), month/year split (Records uses one
YYYY-MM period), first_name (Records keeps one full name), loan EMI and recovery-type fields, leave date ranges and
compensatory-off balances, the CL/SL/festival balances given as ranges, and five accident fields that Records derives from the
employee master (injured person's name/address, sex, age, insurance number, entered-by). Records-only columns (not in either
Karma layout): blood_group, place_of_birth, family_details, pension_scheme, posting/pay-scale/promotion details, the 13
inter-State migrant workman columns, engaged_via, holidays and weekly_offs counts, the maternity benefit and bonus register
sheets.

### 3.3 Open items for the owner
- Confirm which Karma layout is the client-facing one (middle layer or master fill-in); Records can offer a Karma-named
  header option, but parsing keeps the canonical names.
- Decide whether to add columns for employer PF share, LWF number, token number, compensatory rest and leave date ranges
  (each needs a register binding first, otherwise the tailored template never asks for them).
- Yearly leave sheet and per-occasion OT rows: keep Records' monthly grain (current) or accept the Karma grain on upload.

## 4. Register readiness ledger (after upload, on the dataset page, Home and MySpace)

`backend/platform/readiness_ledger.go`, UI `ReadinessLedger.vue` and `ReadinessChat.vue`.

- **Applicable as per onboarding**: N registers, M returns: the requirement engine's outputs (onboarding locations, types and
  registrations, scope overrides), plus applicable layouts not yet bound to data (pending on Karma, "nothing to fill").
- **Possible with the data you gave**: outputs whose required columns are all filled, each with Generate.
- **Pending**, grouped by the missing input: "designation blank for 12 employees → Form XIII, Form T" (fix: answer in MySpace, send a
  request, upload a corrected file), "nature_of_work not recorded for 1 location" (fix: complete the location record), "no accident data
  for 2 location-months → Form 30" (fix: none this period, kept as evidence; or fill the Accidents sheet only if it happened), "layout not
  yet bound" (Karma). Conditional and optional columns never make an output pending.
- **Incremental unlock**: each refresh is compared with the last for the same scope; "3 more registers are now possible: …" appears on the
  ledger, in the notifications centre and in the MySpace conversation.
- **Conversational completion**: MySpace "Complete my data" asks one small group at a time (one column at one location, at most 25 rows,
  with the organisation's existing values to pick from; or Yes/No for events); answers become a new dataset version, the original upload is
  never changed.

Demo data (Bengaluru shop, October 2025, free checks): 33 registers applicable, 20 possible, 13 pending in 12 groups (4 layouts not yet
bound; aadhaar, blood group, nature of work and permanent address for the ID card and Form M; normal hours for the overtime registers;
leave closing balances for Form N; fines/advances and maternity data, which a "none this period" declaration settles).

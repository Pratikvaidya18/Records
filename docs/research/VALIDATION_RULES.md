# Validation rules

Generated from `backend/compliance/rules/catalogue.v1.json` by `TestRuleDocs` (run `RECORDS_UPDATE_DOCS=1 go test ./compliance -run TestRuleDocs`). Do not edit by hand.

**287 rules**: 130 owner rules (canonical ids from the owner's rule workbooks) and 157 Records extensions (origin `records_extension`).

| Tier | Rules in the tier | Rules a plan at this tier runs |
|---|---|---|
| free | 113 | 113 |
| basic | 87 | 200 |
| premium | 84 | 284 |
| platinum | 3 | 287 |

| Family | Rules |
|---|---|
| Identity and employee master (`identity_master`) | 23 |
| Arithmetic (`arithmetic`) | 14 |
| Logic and dates (`logical_dates`) | 16 |
| Attendance and working time (`attendance_time`) | 23 |
| Minimum wages (`wages_minimum`) | 9 |
| Payment of wages (`wages_payment`) | 10 |
| Deductions and fines (`deductions_fines`) | 12 |
| Provident fund (EPF) (`pf_epf`) | 18 |
| ESI (`esi`) | 11 |
| Professional tax (`professional_tax`) | 5 |
| Labour welfare fund (`lwf`) | 4 |
| Bonus (`bonus`) | 9 |
| Gratuity (`gratuity`) | 6 |
| Maternity (`maternity`) | 10 |
| Leave (`leave`) | 13 |
| Overtime (`overtime_hours`) | 6 |
| Equal remuneration (`equal_remuneration`) | 3 |
| Contract labour (`contract_labour`) | 5 |
| Inter-State migrant workmen (`migrant`) | 5 |
| Child and adolescent labour (`child_adolescent`) | 6 |
| Women and night work (`women_night_shift`) | 1 |
| Code on Wages wage definition (`code_on_wages_definition`) | 10 |
| Register completeness (`register_completeness`) | 21 |
| Returns and reconciliation (`returns_reconciliation`) | 20 |
| Anomalies and risk (`cross_period_anomaly`) | 9 |
| Data quality (`data_quality`) | 18 |

| Implementation status | Rules |
|---|---|
| implemented | 278 |
| not_applicable | 1 |
| not_checkable | 5 |
| payroll_engine | 3 |

| Rule provenance status | Rules |
|---|---|
| corroborated_secondary | 74 |
| engineering_default | 82 |
| owner_supplied_unverified | 131 |

## Result states

Each rule reports one outcome per run: **passed** (evaluated on every applicable record, no finding above info), **failed**, **partial** (passed where it could run; other records not checked, reasons listed — not a pass), **not checked** (inputs or parameters missing, with the reason), **not applicable** (nothing in scope it applies to, with the reason), **locked** (tier above the plan: it ran, only counts are shown) or **inactive** (owner active_flag = N). Unknown, not run and unsupported never count as passed. Family and overall counts reconcile: rules = passed + failed + partial + not checked + not applicable + locked + inactive.

## Owner flags

* **stop_run_flag = Y** (INTE-001, INTE-002, MAPP-021, MAPP-023, PAYR-026): a failure sets `run_blocked` on the report; bundle generation refuses every register for the affected location and period with the rule id and message.
* **register_blocking_flag = Y**: a failure blocks the registers in `registers_blocked` (matched to formats by Act and title, e.g. "PF Register" → EPF formats) for the affected location and period; the bundle item fails with the rule id and message.
* **active_flag = N**: listed, not run (RETN-141..143, which are also payroll-engine scope).
* **severity "N/A (Payroll Engine)"** (RETN-141..143): reported "not applicable: payroll engine scope", never passed.
* Rules from Rule_Library_V2 only (33) have no flag columns: they run with active Y, stop N, blocking N, and their exception bucket is derived from the rule group (marked `exception_bucket_derived` in owner_rules.v1.json).

## Tier mapping

Owner integrity, payroll arithmetic, mapping, completeness, consistency, readiness, attendance and component-mapping rules (INTE, PAYR, MAPP, DATA, XDOM, REGI, ATTE, COMP, SEPA) are **Free** — mandatory checks are never premium-only. Statutory PF, ESI, payment, contract-labour and returns-readiness rules (PF, ESI, PAYM, CONT, RETN) are **Basic**. Minimum wages, PT, LWF, leave, overtime, bonus, state-specific (STAT) and risk analytics (RISK) are **Premium**. Records' Code on Wages s.2(y) restructuring rules are **Platinum**.

## Severity mapping

Owner Critical → critical (blocking), High → error, Medium → warning, Low → warning (owner severity is kept on the rule).

## Rules

| ID | Origin | Family | Bucket | Title | Tier | Severity | Flags | Legal reference | Provenance | Effective | Implementation | Status |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| INTE-001 | owner | identity_master | Identity/Master | Employee identifier missing | free | critical | stop-run; blocks: ALL | Records data integrity | owner_supplied_unverified |  | vctx.freeChecks (check FREE_IDENTITY) | implemented |
| INTE-002 | owner | identity_master | Identity/Master | Employee name missing | free | critical | stop-run; blocks: ALL | Records data integrity | owner_supplied_unverified |  | ruleINTE002 | implemented |
| INTE-003 | owner | identity_master | Identity/Master | Location/site code missing | free | error |  | Records data integrity | owner_supplied_unverified |  | ruleINTE003 | implemented |
| INTE-004 | owner | identity_master | Identity/Master | Work state missing | free | error |  | Constitution of India First Schedule (states and union territories) | owner_supplied_unverified |  | ruleINTE004 | implemented |
| INTE-005 | owner | identity_master | Identity/Master | DOJ missing | free | error |  | Employee register formats (date of joining column) | owner_supplied_unverified |  | ruleINTE005 | implemented |
| INTE-006 | owner | identity_master | Identity/Master | Gender missing | free | error |  | Records canonical model (gender M/F/T; owner O accepted as T) | owner_supplied_unverified |  | ruleINTE006 | implemented |
| INTE-007 | owner | identity_master | Identity/Master | Father/Spouse name missing | free | error |  | Employee and wage register formats (father's/husband's name column) | owner_supplied_unverified |  | ruleINTE007 (check BASIC_REGISTER_FIELDS) | implemented |
| INTE-008 | owner | identity_master | Identity/Master | Designation missing | free | error |  | Employee and MW register formats (designation column) | owner_supplied_unverified |  | ruleINTE008 | implemented |
| INTE-009 | owner | identity_master | Identity/Master | Department missing | free | error |  | Employee and factory register formats (department column) | owner_supplied_unverified |  | ruleINTE009 | implemented |
| INTE-010 | owner | identity_master | Identity/Master | PAN missing or invalid | free | error |  | Income-tax Act 1961 s.139A (PAN format) | owner_supplied_unverified |  | ruleINTE010 | implemented |
| INTE-011 | owner | identity_master | Identity/Master | UAN missing or invalid | free | error |  | EPF Scheme 1952 para 36B (UAN) | owner_supplied_unverified |  | ruleINTE011 | implemented |
| INTE-012 | owner | identity_master | Identity/Master | ESIC IP number missing | free | error |  | ESI Act 1948 s.2(14) | owner_supplied_unverified |  | ruleINTE012 | implemented |
| INTE-013 | owner | identity_master | Identity/Master | Bank account missing | free | error |  | Code on Wages 2019 s.15 (bank payment); wage register formats | owner_supplied_unverified |  | ruleINTE013 | implemented |
| INTE-014 | owner | identity_master | Identity/Master | Mobile number missing/invalid | free | error |  | Employee register formats (mobile) | owner_supplied_unverified |  | ruleINTE014 | implemented |
| INTE-015 | owner | identity_master | Identity/Master | Duplicate PAN detected | free | error | blocks:  | Income-tax Act 1961 s.139A(7) | owner_supplied_unverified |  | ruleINTE015 | implemented |
| INTE-016 | owner | identity_master | Identity/Master | Duplicate UAN detected | free | error | blocks: PF Register | EPF Scheme 1952 para 36B (one UAN per member) | owner_supplied_unverified |  | ruleINTE016 | implemented |
| INTE-017 | owner | identity_master | Identity/Master | Duplicate ESIC IP | free | error | blocks: ESI Register | ESI (General) Regulations reg. 11 | owner_supplied_unverified |  | ruleINTE017 | implemented |
| INTE-018 | owner | identity_master | Identity/Master | Duplicate bank account | free | error | blocks: Wage Register | Code on Wages 2019 s.15 | owner_supplied_unverified |  | ruleINTE018 | implemented |
| INTE-019 | owner | logical_dates | Identity/Master | Exit date before joining date | free | error |  | Records data integrity | owner_supplied_unverified |  | ruleINTE019 | implemented |
| INTE-020 | owner | child_adolescent | Identity/Master | Possible child labour violation | free | warning |  | Factories Act 1948 s.2(c) child (<15), s.67; CALPRA 1986 s.3 | owner_supplied_unverified |  | ruleINTE020 | implemented |
| MAPP-021 | owner | data_quality | Mapping | Mapping profile missing | free | critical | stop-run; blocks: ALL | Records ingestion contract (V06) | owner_supplied_unverified |  | ruleMAPP021 | implemented |
| MAPP-022 | owner | data_quality | Mapping | Low synonym coverage | free | error |  | Records ingestion contract (V06) | owner_supplied_unverified |  |  | not_checkable: not checkable in this build: the Records input template is a fixed mapping, and mapping-profile, synonym and header metadata from the classic mapping workspace are not passed to validation |
| MAPP-023 | owner | data_quality | Mapping | No data loaded | free | error | stop-run; blocks: ALL | Records ingestion contract (V03) | owner_supplied_unverified |  | ruleMAPP023 | implemented |
| MAPP-024 | owner | data_quality | Mapping | Bad header structure | free | warning |  | Records ingestion contract (V03) | owner_supplied_unverified |  |  | not_checkable: not checkable in this build: the Records input template is a fixed mapping, and mapping-profile, synonym and header metadata from the classic mapping workspace are not passed to validation |
| MAPP-025 | owner | data_quality | Mapping | OCR file detected | free | warning |  | Records ingestion contract (V04) | owner_supplied_unverified |  |  | not_applicable: Records does not accept OCR or scanned inputs in this build, so no file carries an OCR flag |
| PAYR-026 | owner | arithmetic | Payroll | Negative gross earnings | free | critical | stop-run; blocks: ALL Wage Registers | Payment of Wages Act 1936 s.13A register; Code on Wages 2019 s.50 | owner_supplied_unverified |  | rulePAYR026 | implemented |
| PAYR-027 | owner | arithmetic | Payroll | Payroll math mismatch | free | error | blocks: Wage Register | Payment of Wages Act 1936 s.7; Code on Wages 2019 s.18 | owner_supplied_unverified |  | vctx.freeChecks (check FREE_NET) | implemented |
| PAYR-028 | owner | arithmetic | Payroll | Negative deductions | free | error |  | Payment of Wages Act 1936 s.7 | owner_supplied_unverified |  | rulePAYR028 | implemented |
| PAYR-029 | owner | attendance_time | Payroll | Invalid paid days | free | error |  | Gregorian calendar | owner_supplied_unverified |  | vctx.freeChecks (check FREE_DAYS_RANGE) | implemented |
| PAYR-030 | owner | attendance_time | Payroll | Invalid LOP days | free | error |  | Records data integrity | owner_supplied_unverified |  | rulePAYR030 | implemented |
| PAYR-031 | owner | attendance_time | Payroll | Days exceed month length | free | warning |  | Records data integrity | owner_supplied_unverified |  | rulePAYR031 | implemented |
| PAYR-032 | owner | arithmetic | Payroll | Negative net pay | free | error | blocks: Wage Register, Wage Slip | Payment of Wages Act 1936 s.7(3) | owner_supplied_unverified |  | rulePAYR032 | implemented |
| PAYR-033 | owner | arithmetic | Payroll | Unexplained arrears | free | warning |  | Wage register (arrears with the period they relate to) | owner_supplied_unverified |  | rulePAYR033 | implemented |
| PAYR-034 | owner | deductions_fines | Payroll | Advance recovery without reference | free | warning |  | Payment of Wages Act 1936 s.12; register of advances | owner_supplied_unverified |  | rulePAYR034 | implemented |
| PAYR-035 | owner | arithmetic | Payroll | Deductions exceed gross | free | error | blocks: Wage Register | Payment of Wages Act 1936 s.7(3) | owner_supplied_unverified |  | rulePAYR035 | implemented |
| COMP-036 | owner | code_on_wages_definition | Component Mapping | Salary head 'basic' not mapped for PF/ESI/MW inclusion. Validation accuracy reduced. | free | warning |  | Component_Mapping_Master (owner); Code on Wages 2019 s.2(y) | owner_supplied_unverified |  | ruleCOMP | implemented |
| COMP-037 | owner | code_on_wages_definition | Component Mapping | Salary head 'da' not mapped for PF/ESI/MW inclusion. Validation accuracy reduced. | free | warning |  | Component_Mapping_Master (owner); Code on Wages 2019 s.2(y) | owner_supplied_unverified |  | ruleCOMP | implemented |
| COMP-038 | owner | code_on_wages_definition | Component Mapping | Salary head 'hra' not mapped for PF/ESI/MW inclusion. Validation accuracy reduced. | free | warning |  | Component_Mapping_Master (owner); Code on Wages 2019 s.2(y) | owner_supplied_unverified |  | ruleCOMP | implemented |
| COMP-039 | owner | code_on_wages_definition | Component Mapping | Salary head 'special_allowance' not mapped for PF/ESI/MW inclusion. Validation accuracy reduced. | free | warning |  | Component_Mapping_Master (owner); Code on Wages 2019 s.2(y) | owner_supplied_unverified |  | ruleCOMP | implemented |
| COMP-040 | owner | code_on_wages_definition | Component Mapping | Salary head 'conveyance_allowance' not mapped for PF/ESI/MW inclusion. Validation accuracy reduced. | free | warning |  | Component_Mapping_Master (owner); Code on Wages 2019 s.2(y) | owner_supplied_unverified |  | ruleCOMP | implemented |
| COMP-041 | owner | code_on_wages_definition | Component Mapping | Salary head 'medical_allowance' not mapped for PF/ESI/MW inclusion. Validation accuracy reduced. | free | warning |  | Component_Mapping_Master (owner); Code on Wages 2019 s.2(y) | owner_supplied_unverified |  | ruleCOMP | implemented |
| COMP-042 | owner | code_on_wages_definition | Component Mapping | Salary head 'other_allowance' not mapped for PF/ESI/MW inclusion. Validation accuracy reduced. | free | warning |  | Component_Mapping_Master (owner); Code on Wages 2019 s.2(y) | owner_supplied_unverified |  | ruleCOMP | implemented |
| PAYM-043 | owner | wages_payment | Payment | Payment date missing. | basic | error |  | Payment of Wages Act 1936 s.13A; Code on Wages 2019 s.50 | owner_supplied_unverified |  | rulePAYM043 | implemented |
| PAYM-044 | owner | wages_payment | Payment | Wages appear paid after due date (configurable). | basic | error |  | Company_Policy_Master wage_payment_due_day | owner_supplied_unverified |  | rulePAYM044 | implemented |
| PAYM-045 | owner | wages_payment | Payment | Payment mode missing. | basic | warning |  | Payment of Wages Act 1936 s.6; Code on Wages 2019 s.15 | owner_supplied_unverified |  | rulePAYM045 | implemented |
| PAYM-046 | owner | wages_payment | Payment | Bank payment indicated but bank account missing. | basic | error |  | Code on Wages 2019 s.15 | owner_supplied_unverified |  | rulePAYM046 | implemented |
| PAYM-047 | owner | wages_payment | Payment | Cash wage payment observed for large headcount. Higher documentation risk. | basic | warning |  | Code on Wages 2019 s.15 (documentation risk) | owner_supplied_unverified |  | rulePAYM047 | implemented |
| ATTE-048 | owner | attendance_time | Attendance | Daily attendance missing | free | critical | blocks: Muster Roll, Attendance Register | Muster roll formats | owner_supplied_unverified |  | ruleATTE048 | implemented |
| ATTE-049 | owner | attendance_time | Attendance | Attendance reconciliation failed | free | error |  | Records data integrity (muster roll vs wage register) | owner_supplied_unverified |  | ruleATTE049 | implemented |
| ATTE-050 | owner | attendance_time | Attendance | No weekly offs recorded | free | error |  | Factories Act 1948 s.52; OSH Code s.26; S&E Acts (weekly holiday) | owner_supplied_unverified |  | ruleATTE050 | implemented |
| ATTE-051 | owner | attendance_time | Attendance | Holidays not captured in attendance. | free | warning |  | State National and Festival Holidays Acts | owner_supplied_unverified |  | ruleATTE051 | implemented |
| ATTE-052 | owner | attendance_time | Attendance | OT hours appear inconsistent with presence days. | free | error |  | Factories Act 1948 s.64(4) (total hours a day) | owner_supplied_unverified |  | ruleATTE052 | implemented |
| ATTE-053 | owner | attendance_time | Attendance | Night shift allowance without shift coding. | free | warning |  | Attendance register (shift) | owner_supplied_unverified |  | ruleATTE053 | implemented |
| PF-054 | owner | pf_epf | PF | PF base missing | basic | critical | blocks: PF Register | EPF Scheme 1952 para 29 | owner_supplied_unverified |  | rulePF054 | implemented |
| PF-055 | owner | pf_epf | PF | UAN missing for PF member | basic | critical | blocks: PF Register | EPF Scheme 1952 para 36B | owner_supplied_unverified |  | vctx.basicChecks (check BASIC_STATUTORY_IDS) | implemented |
| PF-056 | owner | pf_epf | PF | UAN format invalid | basic | error |  | EPFO UAN format | owner_supplied_unverified |  | rulePF056 | implemented |
| PF-057 | owner | pf_epf | PF | PF calculation mismatch | basic | error |  | EPF Scheme 1952 para 29 | owner_supplied_unverified |  | vctx.basicChecks (check BASIC_PF_AMOUNT) | implemented |
| PF-058 | owner | pf_epf | PF | Employer PF mismatch | basic | error |  | EPF & MP Act 1952 s.6; EPS 1995 para 3 | owner_supplied_unverified |  | rulePF058 | implemented |
| PF-059 | owner | pf_epf | PF | Basic appears unusually low vs gross with regular allowances. PF wage-base assessment risk. | basic | warning |  | EPF & MP Act s.2(b) basic wages; Supreme Court, RPFC v Vivekananda Vidyamandir (2019) | owner_supplied_unverified |  | rulePF059 | implemented |
| PF-060 | owner | pf_epf | PF | PF base restricted to Basic despite regular allowances. | basic | warning |  | EPF & MP Act s.2(b); Component_Mapping_Master pf_includible | owner_supplied_unverified |  | rulePF060 | implemented |
| PF-061 | owner | pf_epf | PF | PF base appears fixed irrespective of paid days. | basic | error |  | EPF Scheme 1952 para 29 (contribution on wages actually earned) | owner_supplied_unverified |  | rulePF061 | implemented |
| PF-062 | owner | pf_epf | PF | PF applicable but PF deduction missing for covered employees. | basic | error |  | EPF Scheme 1952 para 26 | owner_supplied_unverified |  | rulePF062 | implemented |
| PF-063 | owner | pf_epf | PF | Negative PF deduction. | basic | warning |  | EPF Scheme 1952 para 29 | owner_supplied_unverified |  | rulePF063 | implemented |
| ESI-064 | owner | esi | ESI | ESI base missing | basic | critical | blocks: ESI Register | ESI Act 1948 s.39 | owner_supplied_unverified |  | ruleESI064 | implemented |
| ESI-065 | owner | esi | ESI | ESIC IP missing | basic | critical | blocks: ESI Register | ESI Act 1948 s.2(14) | owner_supplied_unverified |  | vctx.basicChecks | implemented |
| ESI-066 | owner | esi | ESI | ESI calculation mismatch | basic | error |  | ESI (Central) Rules 1950 r.51 | owner_supplied_unverified |  | vctx.basicChecks (check BASIC_ESI_AMOUNT) | implemented |
| ESI-067 | owner | esi | ESI | Employer ESI mismatch | basic | error |  | ESI (Central) Rules 1950 r.51(a) | owner_supplied_unverified |  | ruleESI067 | implemented |
| ESI-068 | owner | esi | ESI | ESI not deducted below ceiling | basic | error |  | ESI Act 1948 s.2(9); ESI (Central) Rules r.50 | owner_supplied_unverified |  | vctx.basicChecks (check BASIC_ESI_ELIGIBILITY) | implemented |
| ESI-069 | owner | esi | ESI | ESI deducted above ceiling; review continuation rules for the contribution period. | basic | warning |  | ESI Act 1948 s.2(9) proviso (contribution period) | owner_supplied_unverified |  | ruleESI069 | implemented |
| ESI-070 | owner | esi | ESI | ESI base appears inconsistent with component mapping. | basic | warning |  | ESI Act 1948 s.2(22) wages; Component_Mapping_Master esi_includible | owner_supplied_unverified |  | ruleESI070 | implemented |
| PROF-071 | owner | professional_tax | PT | PT state missing | premium | error |  | State PT Acts | owner_supplied_unverified |  | rulePROF071 | implemented |
| PROF-072 | owner | professional_tax | PT | PT slab mismatch | premium | error |  | State PT Acts | owner_supplied_unverified |  | vctx.premiumChecks (check PREM_PT) | implemented |
| PROF-073 | owner | professional_tax | PT | Negative PT deduction. | premium | warning |  | State PT Acts | owner_supplied_unverified |  | rulePROF073 | implemented |
| LABO-074 | owner | lwf | LWF | LWF config missing | premium | error |  | State LWF Acts | owner_supplied_unverified |  | ruleLABO074 | implemented |
| LABO-075 | owner | lwf | LWF | LWF timing appears inconsistent with periodicity. | premium | warning |  | State LWF Acts (contribution months) | owner_supplied_unverified |  | ruleLABO075 | implemented |
| LABO-076 | owner | lwf | LWF | LWF amount mismatch with slab. | premium | warning |  | State LWF Acts | owner_supplied_unverified |  | vctx.lwfChecks (check PREM_LWF) | implemented |
| MINI-077 | owner | wages_minimum | Min Wages | MW category unmapped | premium | error | blocks: MW Registers | Minimum Wages Act 1948; Designation_to_MW_Map | owner_supplied_unverified |  | ruleMINI077 | implemented |
| MINI-078 | owner | wages_minimum | Min Wages | MW zone missing | premium | error |  | State minimum-wage notifications (zones) | owner_supplied_unverified |  | ruleMINI078 | implemented |
| MINI-079 | owner | wages_minimum | Min Wages | Below minimum wage | premium | error | blocks: MW Registers, MW Return | Minimum Wages Act 1948 s.12; Code on Wages 2019 s.6 | owner_supplied_unverified |  | vctx.premiumChecks (check PREM_MIN_WAGE) | implemented |
| MINI-080 | owner | wages_minimum | Min Wages | High count of unmapped designations; MW validation coverage weak. | premium | warning |  | Designation_to_MW_Map coverage | owner_supplied_unverified |  | ruleMINI080 | implemented |
| MINI-081 | owner | wages_minimum | Min Wages | MW rate master missing effective rate for this month. | premium | warning |  | State minimum-wage notifications | owner_supplied_unverified |  | ruleMINI081 | implemented |
| LEAV-082 | owner | leave | Leave | Leave policy unmapped | premium | error |  | State S&E Acts (leave); owner Leave Policy Matrix | owner_supplied_unverified |  | ruleLEAV082 | implemented |
| LEAV-083 | owner | leave | Leave | Negative leave balance | premium | error | blocks: Leave Register | Leave registers | owner_supplied_unverified |  | ruleLEAV083 | implemented |
| LEAV-084 | owner | leave | Leave | Leave accrual mismatch | premium | warning |  | State S&E Acts (earned leave); owner Leave Policy Matrix | owner_supplied_unverified |  | ruleLEAV084 | implemented |
| LEAV-085 | owner | leave | Leave | Leave encashment paid without separation/annual basis. Classification risk. | premium | error |  | Company leave policy (encashment) | owner_supplied_unverified |  | ruleLEAV085 | implemented |
| LEAV-086 | owner | leave | Leave | Repeated monthly leave encashment detected; may be treated as regular allowance. | premium | critical |  | Company leave policy (encashment) | owner_supplied_unverified |  | ruleLEAV086 | implemented |
| LEAV-087 | owner | leave | Leave | Encashment days exceed available leave balance. | premium | error |  | Leave registers | owner_supplied_unverified |  |  | not_checkable: leave encashment days are not captured in the canonical model (only the amount, earn.leave_encashment) |
| BONU-088 | owner | bonus | Bonus | Suspicious monthly bonus | premium | warning |  | Payment of Bonus Act 1965 (annual statutory bonus) | owner_supplied_unverified |  | ruleBONU088 | implemented |
| BONU-089 | owner | bonus | Bonus | Bonus not paid to eligible | premium | error |  | Payment of Bonus Act 1965 ss.8, 10 | owner_supplied_unverified |  | ruleBONU089 | implemented |
| OVER-090 | owner | overtime_hours | Overtime | OT data incomplete | premium | error |  | Factories Act 1948 s.59 OT register; Code on Wages s.27 | owner_supplied_unverified |  | vctx.premiumChecks | implemented |
| OVER-091 | owner | overtime_hours | Overtime | OT rate not at 2x | premium | warning |  | Factories Act 1948 s.59; Code on Wages 2019 s.27 | owner_supplied_unverified |  | vctx.premiumChecks (check PREM_OT) | implemented |
| SEPA-092 | owner | logical_dates | Separation | Payroll entries found after exit date. | free | error |  | Records data integrity | owner_supplied_unverified |  | ruleSEPA092 | implemented |
| SEPA-093 | owner | logical_dates | Separation | Exit recorded but FnF status missing. | free | warning |  | Full and final settlement records | owner_supplied_unverified |  |  | not_checkable: FnF status is not captured in the canonical model |
| SEPA-094 | owner | logical_dates | Separation | Notice pay recovery without notice period metadata. | free | warning |  | Notice pay recovery (standing orders / contract) | owner_supplied_unverified |  | ruleSEPA094 | implemented |
| CONT-095 | owner | contract_labour | CLRA | Contractor ID missing | basic | error | blocks: ALL CLRA Registers | CLRA 1970 s.12; Central Rules r.75 | owner_supplied_unverified |  | ruleCONT095 | implemented |
| CONT-096 | owner | contract_labour | CLRA | PE site code missing | basic | error | blocks: Register of Contractors | CLRA 1970 s.7; Central Rules r.74 | owner_supplied_unverified |  | ruleCONT096 | implemented |
| REGI-097 | owner | register_completeness | Readiness | Critical fields missing for register generation | free | error | blocks: ALL | Register generation readiness | owner_supplied_unverified |  | ruleREGI097 | implemented |
| REGI-098 | owner | register_completeness | Readiness | Wage data incomplete | free | error | blocks: ALL Wage Registers | Register generation readiness | owner_supplied_unverified |  | vctx.freeChecks (check FREE_MISSING) | implemented |
| REGI-099 | owner | register_completeness | Readiness | Payment date missing | free | error | blocks: Wage Registers | Payment of Wages Act 1936 s.13A; Code on Wages 2019 s.50 | owner_supplied_unverified |  | ruleREGI099 | implemented |
| RISK-100 | owner | cross_period_anomaly | Risk | Possible PF avoidance pattern | premium | warning |  | EPF & MP Act s.2(b) (wage structuring risk) | owner_supplied_unverified |  | ruleRISK100 | implemented |
| RISK-101 | owner | cross_period_anomaly | Risk | ESI ceiling gaming risk | premium | warning |  | ESI Act s.2(9) (ceiling clustering risk) | owner_supplied_unverified |  | ruleRISK101 | implemented |
| RISK-102 | owner | cross_period_anomaly | Risk | Fixed salary for variable attendance | premium | warning |  | Records anomaly screening | owner_supplied_unverified |  | ruleRISK102 | implemented |
| STAT-103 | owner | wages_minimum | MW | MH MW zone missing | premium | error |  | Maharashtra minimum-wage notifications (Zone I/II/III) | owner_supplied_unverified |  | ruleSTAT103 | implemented |
| STAT-104 | owner | wages_minimum | MW | KA MW zone missing | premium | error |  | Karnataka minimum-wage notifications (zones) | owner_supplied_unverified |  | ruleSTAT104 | implemented |
| STAT-105 | owner | register_completeness | S&E | S&E registration missing | premium | error |  | Maharashtra Shops and Establishments (Regulation of Employment and Conditions of Service) Act 2017 s.6 | owner_supplied_unverified |  | ruleSTAT105 | implemented |
| STAT-106 | owner | leave | Leave | KA EL accrual mismatch | premium | warning |  | Karnataka Shops and Commercial Establishments Act 1961 s.15 | owner_supplied_unverified |  | ruleSTAT106 | implemented |
| STAT-107 | owner | leave | Leave | MH EL accrual mismatch | premium | warning |  | Maharashtra S&E Act 2017 s.18 | owner_supplied_unverified |  | ruleSTAT107 | implemented |
| STAT-108 | owner | attendance_time | Working Hours | Excessive working hours | premium | error |  | Factories Act 1948 s.54/s.56; State S&E Acts | owner_supplied_unverified |  | ruleSTAT108 | implemented |
| STAT-109 | owner | overtime_hours | OT | Quarterly OT limit exceeded | premium | error |  | Factories Act 1948 s.64/s.65 (quarterly OT) | owner_supplied_unverified |  | ruleSTAT109 | implemented |
| STAT-110 | owner | women_night_shift | Night Shift | Night shift compliance for women | premium | warning |  | Factories Act 1948 s.66(1)(b); OSH&WC Code 2020 s.43 | owner_supplied_unverified |  | ruleSTAT110 | implemented |
| DATA-121 | owner | register_completeness | Completeness | High missing address rate | free | warning |  | Employee register (address column) | owner_supplied_unverified |  | ruleDATA121 | implemented |
| DATA-122 | owner | register_completeness | Completeness | Low nominee coverage | free | warning |  | PF/gratuity nomination registers | owner_supplied_unverified |  | ruleDATA122 | implemented |
| DATA-123 | owner | register_completeness | Completeness | Incomplete attendance | free | error |  | Muster roll | owner_supplied_unverified |  | ruleDATA123 | implemented |
| DATA-124 | owner | register_completeness | Completeness | Missing payroll records | free | error |  | Wage register completeness | owner_supplied_unverified |  | ruleDATA124 | implemented |
| DATA-125 | owner | register_completeness | Completeness | Working hours incomplete | free | warning |  | Hours of work register | owner_supplied_unverified |  | ruleDATA125 | implemented |
| XDOM-131 | owner | returns_reconciliation | Consistency | Master-Payroll headcount mismatch | free | error |  | Records data integrity | owner_supplied_unverified |  | ruleXDOM131 | implemented |
| XDOM-132 | owner | returns_reconciliation | Consistency | Master-Attendance mismatch | free | error |  | Records data integrity | owner_supplied_unverified |  | ruleXDOM132 | implemented |
| XDOM-133 | owner | returns_reconciliation | Consistency | Payroll-Attendance days mismatch | free | error |  | Records data integrity | owner_supplied_unverified |  | ruleXDOM133 | implemented |
| XDOM-134 | owner | returns_reconciliation | Consistency | Earnings after exit | free | warning |  | Records data integrity | owner_supplied_unverified |  | vctx.freeChecks (check FREE_DATES) | implemented |
| XDOM-135 | owner | returns_reconciliation | Consistency | CLRA not applied for contract workers | free | warning |  | CLRA 1970 (registers for contract labour) | owner_supplied_unverified |  | ruleXDOM135 | implemented |
| RETN-141 | owner | returns_reconciliation | Returns | PF ECR filing date missing | basic | info | inactive | EPF Scheme 1952 para 38 | owner_supplied_unverified |  |  | payroll_engine: not applicable: payroll engine scope (MOVED TO PAYROLL COMPLIANCE ENGINE — Not part of Registers & Returns Engine) |
| RETN-142 | owner | returns_reconciliation | Returns | ESI challan date missing | basic | info | inactive | ESI (General) Regulations reg. 31 | owner_supplied_unverified |  |  | payroll_engine: not applicable: payroll engine scope (MOVED TO PAYROLL COMPLIANCE ENGINE — Not part of Registers & Returns Engine) |
| RETN-143 | owner | returns_reconciliation | Returns | PT late payment | basic | info | inactive | State PT Acts | owner_supplied_unverified |  |  | payroll_engine: not applicable: payroll engine scope (MOVED TO PAYROLL COMPLIANCE ENGINE — Not part of Registers & Returns Engine) |
| RETN-144 | owner | returns_reconciliation | Returns | Bonus payment date missing | basic | warning |  | Payment of Bonus Act 1965 s.19; Bonus return Form D | owner_supplied_unverified |  | ruleRETN144 | implemented |
| RETN-145 | owner | returns_reconciliation | Returns | CLRA return data gap | basic | error |  | CLRA Central Rules r.82 (returns) | owner_supplied_unverified |  | ruleRETN145 | implemented |
| RETN-146 | owner | returns_reconciliation | Returns | Factory return data gap | basic | error |  | Factories Act 1948 s.110 (annual return) | owner_supplied_unverified |  | ruleRETN146 | implemented |
| RETN-147 | owner | returns_reconciliation | Returns | Employment exchange data gap | basic | warning |  | Employment Exchanges (CNV) Act 1959 ER-1 | owner_supplied_unverified |  |  | not_checkable: vacancy data for the ER-1 return is not captured in the canonical model |
| RETN-148 | owner | returns_reconciliation | Returns | Late accident reporting | basic | error |  | ESI (General) Regulations reg. 68 (Form 12 within 24 hours) | owner_supplied_unverified |  | ruleRETN148 | implemented |
| RETN-149 | owner | returns_reconciliation | Returns | Gratuity forms pending | basic | critical |  | Payment of Gratuity (Central) Rules 1972 Forms F/G/H | owner_supplied_unverified |  | ruleRETN149 | implemented |
| RETN-150 | owner | returns_reconciliation | Returns | ER return data incomplete | basic | warning |  | Equal Remuneration Rules 1976 Form D | owner_supplied_unverified |  | ruleRETN150 | implemented |
| ID-002 | records_extension | identity_master | Identity/Master | Employee code unique in the employee master | free | error |  | Records data integrity | engineering_default |  | ruleID002 | implemented |
| ID-006 | records_extension | identity_master | Identity/Master | Masked Aadhaar not shared by different people | free | warning |  | Records data integrity (Aadhaar stored masked only) | engineering_default |  | ruleID006 | implemented |
| ID-008 | records_extension | identity_master | Identity/Master | Same person under two employee codes | free | warning |  | Records data integrity | engineering_default |  | ruleID008 | implemented |
| ID-011 | records_extension | identity_master | Identity/Master | Month record location matches the employee master | free | warning |  | Records data integrity | engineering_default |  | ruleID011 | implemented |
| ID-013 | records_extension | identity_master | Identity/Master | Father/spouse name differs from the employee's own name | free | warning |  | Records data integrity | engineering_default |  | ruleID013 | implemented |
| ARITH-001 | records_extension | arithmetic | Payroll | Gross = Σ earnings (exact to the paisa) | free | error |  | Payment of Wages Act 1936 s.13A register; Code on Wages 2019 s.50 register | engineering_default |  | vctx.freeChecks (check FREE_GROSS_SUM) | implemented |
| ARITH-002 | records_extension | arithmetic | Payroll | Total deductions = Σ deductions | free | error |  | Payment of Wages Act 1936 s.7; Code on Wages 2019 s.18 | engineering_default |  | vctx.freeChecks (check FREE_DEDUCT_SUM) | implemented |
| ARITH-004 | records_extension | arithmetic | Payroll | Earned component = monthly rate × days payable ÷ divisor | free | warning |  | Minimum Wages Act 1948 / Code on Wages 2019 (pro-rata of a monthly rate) | engineering_default |  | ruleARITH004 | implemented |
| ARITH-006 | records_extension | arithmetic | Payroll | OT wages = OT hours × OT rate | free | error |  | Factories Act 1948 s.59 OT register; Code on Wages 2019 s.27 / OSH Code s.27 | engineering_default |  | ruleARITH006 | implemented |
| ARITH-007 | records_extension | arithmetic | Payroll | Earned-leave closing = opening + earned − availed | free | error |  | Factories Act 1948 s.79 / OSH Code s.32 leave register; S&E Act leave registers | engineering_default |  | ruleARITH007 | implemented |
| ARITH-008 | records_extension | arithmetic | Payroll | Leave account by type closes correctly | free | error |  | S&E Act / Factories Act leave registers | engineering_default |  | ruleARITH008 | implemented |
| ARITH-009 | records_extension | arithmetic | Payroll | Bonus net payable = bonus − puja/interim bonus paid | free | error |  | Payment of Bonus Act 1965 s.17; Payment of Bonus Rules Form C | engineering_default |  | ruleARITH009 | implemented |
| ARITH-010 | records_extension | arithmetic | Payroll | Journey allowance = outward + return fare | free | warning |  | Inter-State Migrant Workmen Act 1979 s.15 | corroborated_secondary |  | ruleARITH010 | implemented |
| DATE-001 | records_extension | logical_dates | Consistency | Wage period regime (pre-code / Labour Code / transition month) | free | warning |  | S.O. 5319–5322(E), 21 Nov 2025 | corroborated_secondary |  | vctx.freeChecks (check FREE_PERIOD_REGIME) | implemented |
| DATE-004 | records_extension | logical_dates | Consistency | No attendance before joining | free | error |  | Records data integrity (muster roll) | engineering_default |  | ruleDATE004 | implemented |
| DATE-006 | records_extension | logical_dates | Consistency | Date of birth before date of joining | free | error |  | Records data integrity | engineering_default |  | ruleDATE006 | implemented |
| DATE-007 | records_extension | logical_dates | Consistency | Date of birth plausible | free | warning |  | Records data integrity | engineering_default |  | ruleDATE007 | implemented |
| DATE-008 | records_extension | logical_dates | Consistency | Payment date not before the wage period | free | error |  | Payment of Wages Act 1936 s.5; Code on Wages 2019 s.17 | engineering_default |  | ruleDATE008 | implemented |
| DATE-009 | records_extension | logical_dates | Consistency | Days payable within the days employed | free | error |  | Records data integrity | engineering_default |  | ruleDATE009 | implemented |
| DATE-010 | records_extension | logical_dates | Consistency | Fine, damage and advance dates inside employment and not after the period | free | error |  | Payment of Wages Act 1936 ss.8, 10, 12 registers; Code on Wages 2019 ss.19–21 | engineering_default |  | ruleDATE010 | implemented |
| DATE-011 | records_extension | logical_dates | Consistency | Accident dates consistent | free | error |  | ESI (General) Regulations reg. 66 accident book; Factories Act 1948 s.88 | engineering_default |  | ruleDATE011 | implemented |
| DATE-012 | records_extension | logical_dates | Consistency | Maternity dates in order | free | error |  | Maternity Benefit Act 1961 ss.6–8; Code on Social Security 2020 ss.62–64 | engineering_default |  | ruleDATE012 | implemented |
| DATE-013 | records_extension | logical_dates | Consistency | No month record after the month of leaving | free | warning |  | Records data integrity | engineering_default |  | ruleDATE013 | implemented |
| DATE-014 | records_extension | logical_dates | Consistency | Bonus paid after the accounting year closes | free | error |  | Payment of Bonus Act 1965 s.19 | engineering_default |  | ruleDATE014 | implemented |
| DATE-015 | records_extension | logical_dates | Consistency | Migrant recruitment and displacement dates in order | free | warning |  | Inter-State Migrant Workmen Act 1979 ss.12, 14 | engineering_default |  | ruleDATE015 | implemented |
| ATT-002 | records_extension | attendance_time | Attendance | Days worked = count(P) + 0.5 × count(HD) | free | error |  | Records data integrity (muster roll vs wage register) | engineering_default |  | vctx.freeChecks (check FREE_ATTENDANCE_COUNT) | implemented |
| ATT-003 | records_extension | attendance_time | Attendance | Weekly offs = count(WO) | free | error |  | Records data integrity (muster roll) | engineering_default |  | ruleATT003 | implemented |
| ATT-004 | records_extension | attendance_time | Attendance | Holidays = count(H) | free | error |  | Records data integrity (muster roll) | engineering_default |  | ruleATT004 | implemented |
| ATT-005 | records_extension | attendance_time | Attendance | Days payable not more than days not absent | free | warning |  | Records data integrity | engineering_default |  | ruleATT005 | implemented |
| ATT-006 | records_extension | attendance_time | Attendance | No time in/out on a day marked absent or on leave | free | error |  | Records data integrity (attendance register) | engineering_default |  | ruleATT006 | implemented |
| ATT-007 | records_extension | attendance_time | Attendance | Time in/out well formed | free | error |  | Records data integrity (attendance register) | engineering_default |  | ruleATT007 | implemented |
| ATT-008 | records_extension | attendance_time | Attendance | Weekly holiday: no seven consecutive working days | premium | error |  | Factories Act 1948 s.52; OSH&WC Code 2020 s.26; State S&E Acts | corroborated_secondary |  | ruleATT008 | implemented |
| ATT-010 | records_extension | attendance_time | Attendance | Normal daily hours within the limit | premium | error |  | Factories Act 1948 s.54; OSH&WC Code 2020 s.25(1)(a) | corroborated_secondary |  | ruleATT010 | implemented |
| ATT-011 | records_extension | attendance_time | Attendance | Weekly hours within 48 | premium | error |  | Factories Act 1948 s.51; OSH&WC Code 2020 s.25(1) | corroborated_secondary |  | ruleATT011 | implemented |
| ATT-012 | records_extension | attendance_time | Attendance | Rest interval after five hours | premium | error |  | Factories Act 1948 s.55 | corroborated_secondary |  | ruleATT012 | implemented |
| ATT-013 | records_extension | attendance_time | Attendance | Work on a weekly off or holiday needs a substitute holiday | premium | warning |  | Factories Act 1948 s.52(1) proviso; OSH&WC Code 2020 s.26(2) | corroborated_secondary |  | ruleATT013 | implemented |
| ATT-014 | records_extension | attendance_time | Attendance | Work on a national holiday | premium | warning |  | State National and Festival Holidays Acts (e.g. Karnataka 1963, Tamil Nadu 1958) | corroborated_secondary |  | ruleATT014 | implemented |
| ATT-015 | records_extension | attendance_time | Attendance | Half day not recorded with a full-day time | free | warning |  | Records data integrity (attendance register) | engineering_default |  | ruleATT015 | implemented |
| MW-002 | records_extension | wages_minimum | Min Wages | Piece-rated earnings at least the time-rated minimum | premium | warning |  | Minimum Wages Act 1948 s.17; Code on Wages 2019 s.6 | engineering_default |  | ruleMW002 | implemented |
| MW-003 | records_extension | wages_minimum | Min Wages | Minimum-wage revision inside the wage period | premium | warning |  | Minimum Wages Act 1948 s.3/s.5 (revision notification); Code on Wages 2019 s.8 | engineering_default |  | ruleMW003 | implemented |
| PAY-001 | records_extension | wages_payment | Payment | Wages paid within the time limit | basic | error |  | Payment of Wages Act 1936 s.5(1); Code on Wages 2019 s.17(1) | corroborated_secondary |  | rulePAY001 | implemented |
| PAY-002 | records_extension | wages_payment | Payment | Final wages within two days of leaving | basic | error |  | Payment of Wages Act 1936 s.5(2); Code on Wages 2019 s.17(2) | corroborated_secondary |  | rulePAY002 | implemented |
| PAY-004 | records_extension | wages_payment | Payment | Payment mode valid and bank payments referenced | basic | warning |  | Payment of Wages Act 1936 s.6; Code on Wages 2019 s.15 | corroborated_secondary |  | rulePAY004 | implemented |
| PAY-005 | records_extension | wages_payment | Payment | Wage period not longer than a month | basic | error |  | Payment of Wages Act 1936 s.4; Code on Wages 2019 s.16 | corroborated_secondary |  | rulePAY005 | implemented |
| PAY-006 | records_extension | wages_payment | Payment | Overtime paid with the wages | basic | warning |  | Payment of Wages Act 1936 s.5; Code on Wages 2019 s.17 | corroborated_secondary |  | rulePAY006 | implemented |
| DED-001 | records_extension | deductions_fines | Deductions | Total deductions within 50% of wages (75% with co-operative society deductions) | basic | error |  | Payment of Wages Act 1936 s.7(3); Code on Wages 2019 s.18(2) | corroborated_secondary |  | ruleDED001 | implemented |
| DED-002 | records_extension | deductions_fines | Deductions | Fines within 3% of wages | basic | error |  | Payment of Wages Act 1936 s.8(5); Code on Wages 2019 s.19(3) | corroborated_secondary |  | ruleDED002 | implemented |
| DED-003 | records_extension | deductions_fines | Deductions | Fine only after show-cause | basic | error |  | Payment of Wages Act 1936 s.8(4); Code on Wages 2019 s.19 | corroborated_secondary |  | ruleDED003 | implemented |
| DED-004 | records_extension | deductions_fines | Deductions | No fine on an employee under 15 | basic | error |  | Payment of Wages Act 1936 s.8(5); Code on Wages 2019 s.19 | corroborated_secondary |  | ruleDED004 | implemented |
| DED-005 | records_extension | deductions_fines | Deductions | Fine recovered within 90 days | basic | error |  | Payment of Wages Act 1936 s.8(6) | corroborated_secondary |  | ruleDED005 | implemented |
| DED-006 | records_extension | deductions_fines | Deductions | Fine not recovered by instalments | basic | error |  | Payment of Wages Act 1936 s.8(6); Code on Wages 2019 s.19 | corroborated_secondary |  | ruleDED006 | implemented |
| DED-007 | records_extension | deductions_fines | Deductions | Damage/loss deduction only after show-cause | basic | error |  | Payment of Wages Act 1936 s.10(1A); Code on Wages 2019 s.20 | corroborated_secondary |  | ruleDED007 | implemented |
| DED-008 | records_extension | deductions_fines | Deductions | Damage deduction not more than the damage recorded | basic | error |  | Payment of Wages Act 1936 s.10(1); Code on Wages 2019 s.20 | corroborated_secondary |  | ruleDED008 | implemented |
| DED-009 | records_extension | deductions_fines | Deductions | Fine deduction backed by the register of fines | basic | error |  | Payment of Wages Act 1936 s.8(8) register of fines; Code on Wages 2019 s.19 | corroborated_secondary |  | ruleDED009 | implemented |
| DED-010 | records_extension | deductions_fines | Deductions | Damage deduction backed by the register | basic | error |  | Payment of Wages Act 1936 s.10(2) register; Code on Wages 2019 s.20 | corroborated_secondary |  | ruleDED010 | implemented |
| DED-012 | records_extension | deductions_fines | Deductions | Advance recovery starts after the advance | basic | error |  | Payment of Wages Act 1936 s.12 | engineering_default |  | ruleDED012 | implemented |
| PF-001 | records_extension | pf_epf | PF | PF base = min(basic + DA, ceiling in force); ceiling straddle flagged | basic | warning |  | EPF Scheme 1952 paras 26, 29; S.O. 5109(E) 17 Sep 2026 | corroborated_secondary |  | vctx.basicChecks (check BASIC_PF_BASE) | implemented |
| PF-004 | records_extension | pf_epf | PF | EPF coverage: 20 or more employees need a PF code | basic | warning |  | EPF & MP Act 1952 s.1(3)(b); Code on Social Security 2020 First Schedule | corroborated_secondary |  | rulePF004 | implemented |
| PF-005 | records_extension | pf_epf | PF | PF deducted at a location with no PF code | basic | warning |  | EPF Scheme 1952 para 36 (establishment code) | engineering_default |  | rulePF005 | implemented |
| PF-007 | records_extension | pf_epf | PF | International worker flagged | basic | info |  | EPF Scheme 1952 para 83; EPS 1995 para 43A | engineering_default |  | rulePF007 | implemented |
| PF-008 | records_extension | pf_epf | PF | EPS membership after age 58 | basic | warning |  | Employees' Pension Scheme 1995 para 6 | corroborated_secondary |  | rulePF008 | implemented |
| PF-009 | records_extension | pf_epf | PF | EPS share = 8.33% of capped wages (nil from 58) | basic | error |  | Employees' Pension Scheme 1995 para 3(2) | corroborated_secondary |  | rulePF009 | implemented |
| PF-011 | records_extension | pf_epf | PF | EDLI = 0.5% of capped wages | basic | error |  | EDLI Scheme 1976 para 8 / EPF & MP Act s.6C | corroborated_secondary |  | rulePF011 | implemented |
| PF-012 | records_extension | pf_epf | PF | PF wages not more than gross | basic | error |  | Records data integrity (ECR EPF wages ≤ gross wages) | engineering_default |  | rulePF012 | implemented |
| ESI-003 | records_extension | esi | ESI | ESI coverage: 10 or more employees need an ESI code | basic | warning |  | ESI Act 1948 s.1(4)–(5) and state notifications | corroborated_secondary |  | ruleESI003 | implemented |
| ESI-004 | records_extension | esi | ESI | ESI deducted at a location with no ESI code | basic | warning |  | ESI (General) Regulations reg. 10B (employer code) | engineering_default |  | ruleESI004 | implemented |
| ESI-005 | records_extension | esi | ESI | ESI coverage continues to the end of the contribution period | basic | error |  | ESI Act 1948 s.2(9) proviso; ESI (Central) Rules r.50 | corroborated_secondary |  | ruleESI005 | implemented |
| ESI-006 | records_extension | esi | ESI | Low-wage employees pay no employee ESI share | basic | error |  | ESI Act 1948 s.42(1) | corroborated_secondary |  | ruleESI006 | implemented |
| PT-002 | records_extension | professional_tax | PT | No PT where the state does not levy it | premium | error |  | Constitution Art. 276; State PT Acts | corroborated_secondary |  | rulePT002 | implemented |
| PT-003 | records_extension | professional_tax | PT | PT within ₹2,500 a financial year | premium | error |  | Constitution of India Art. 276(2) | corroborated_secondary |  | rulePT003 | implemented |
| LWF-003 | records_extension | lwf | LWF | Employer LWF contribution vs the state rate | premium | warning |  | Maharashtra Labour Welfare Fund Act 1953 s.6BB | owner_supplied_unverified |  | ruleLWF003 | implemented |
| BON-001 | records_extension | bonus | Bonus | Bonus marked eligible above the salary limit | premium | warning |  | Payment of Bonus Act 1965 s.2(13) | corroborated_secondary |  | ruleBON001 | implemented |
| BON-003 | records_extension | bonus | Bonus | Bonus at least 8.33% | premium | error |  | Payment of Bonus Act 1965 s.10 | corroborated_secondary |  | ruleBON003 | implemented |
| BON-004 | records_extension | bonus | Bonus | Bonus not more than 20% | premium | warning |  | Payment of Bonus Act 1965 s.11 | corroborated_secondary |  | ruleBON004 | implemented |
| BON-005 | records_extension | bonus | Bonus | Bonus = percentage × capped salary of the accounting year | premium | error |  | Payment of Bonus Act 1965 ss.10, 12 | corroborated_secondary |  | ruleBON005 | implemented |
| BON-006 | records_extension | bonus | Bonus | Bonus paid within eight months of the year end | premium | error |  | Payment of Bonus Act 1965 s.19 | corroborated_secondary |  | ruleBON006 | implemented |
| BON-007 | records_extension | bonus | Bonus | Bonus not above the percentage of the capped base | premium | warning |  | Payment of Bonus Act 1965 s.12 | corroborated_secondary |  | ruleBON007 | implemented |
| BON-008 | records_extension | bonus | Bonus | Minimum bonus ₹100 | premium | error |  | Payment of Bonus Act 1965 s.10 | corroborated_secondary |  | ruleBON008 | implemented |
| GRAT-001 | records_extension | gratuity | Gratuity | Gratuity due on leaving after five years | premium | warning |  | Payment of Gratuity Act 1972 s.4(1); Code on Social Security 2020 s.53(1) | corroborated_secondary |  | ruleGRAT001 | implemented |
| GRAT-002 | records_extension | gratuity | Gratuity | Four years and 240 days: possible eligibility (interpretation) | premium | info |  | Payment of Gratuity Act 1972 s.2A (case law) | corroborated_secondary |  | ruleGRAT002 | implemented |
| GRAT-003 | records_extension | gratuity | Gratuity | Fixed-term employee: gratuity after one year | premium | warning |  | Code on Social Security 2020 s.53(1) proviso | corroborated_secondary | 2025-11-21 | ruleGRAT003 | implemented |
| GRAT-004 | records_extension | gratuity | Gratuity | Gratuity at least 15/26 × last wage × years | premium | error |  | Payment of Gratuity Act 1972 s.4(2); Code on Social Security 2020 s.53(2) | corroborated_secondary |  | ruleGRAT004 | implemented |
| GRAT-005 | records_extension | gratuity | Gratuity | Gratuity within the statutory ceiling | premium | warning |  | Payment of Gratuity Act 1972 s.4(3) | corroborated_secondary |  | ruleGRAT005 | implemented |
| GRAT-006 | records_extension | gratuity | Gratuity | Gratuity paid within 30 days | premium | error |  | Payment of Gratuity Act 1972 s.7(3) | corroborated_secondary |  | ruleGRAT006 | implemented |
| MAT-001 | records_extension | maternity | Maternity | Maternity case recorded for a woman | premium | error |  | Maternity Benefit Act 1961 s.5; Code on Social Security 2020 s.60 | corroborated_secondary |  | ruleMAT001 | implemented |
| MAT-002 | records_extension | maternity | Maternity | 80 days' work in the 12 months before delivery | premium | warning |  | Maternity Benefit Act 1961 s.5(2); Code on Social Security 2020 s.60(2) | corroborated_secondary |  | ruleMAT002 | implemented |
| MAT-003 | records_extension | maternity | Maternity | Medical bonus at least ₹3,500 | premium | error |  | Maternity Benefit Act 1961 s.8 (notification Dec 2011); Code on Social Security 2020 s.64 | corroborated_secondary |  | ruleMAT003 | implemented |
| MAT-004 | records_extension | maternity | Maternity | No discharge during maternity absence | premium | error |  | Maternity Benefit Act 1961 s.12; Code on Social Security 2020 s.65 | corroborated_secondary |  | ruleMAT004 | implemented |
| MAT-005 | records_extension | maternity | Maternity | Post-delivery benefit paid within 48 hours of proof | premium | error |  | Maternity Benefit Act 1961 s.6(5) | corroborated_secondary |  | ruleMAT005 | implemented |
| MAT-006 | records_extension | maternity | Maternity | Pre-delivery benefit paid in advance | premium | error |  | Maternity Benefit Act 1961 s.6(5) | corroborated_secondary |  | ruleMAT006 | implemented |
| MAT-007 | records_extension | maternity | Maternity | Maternity leave not more than eight weeks before delivery | premium | error |  | Maternity Benefit Act 1961 s.5(3); Code on Social Security 2020 s.60(3) | corroborated_secondary |  | ruleMAT007 | implemented |
| MAT-008 | records_extension | maternity | Maternity | Maternity leave within 26 weeks | premium | warning |  | Maternity Benefit Act 1961 s.5(3); Code on Social Security 2020 s.60(3) | corroborated_secondary |  | ruleMAT008 | implemented |
| MAT-009 | records_extension | maternity | Maternity | Crèche at 50 or more employees | premium | info |  | Maternity Benefit Act 1961 s.11A; Code on Social Security 2020 s.67 | corroborated_secondary |  | ruleMAT009 | implemented |
| MAT-010 | records_extension | maternity | Maternity | Maternity benefit paid with a maternity record | premium | warning |  | Maternity Benefit Act 1961 s.5; register Form 10 | corroborated_secondary |  | ruleMAT010 | implemented |
| LEAVE-001 | records_extension | leave | Leave | Leave codes in attendance = leave days | premium | error |  | S&E / Factories leave registers | engineering_default |  | vctx.premiumChecks (check PREM_LEAVE) | implemented |
| LEAVE-002 | records_extension | leave | Leave | Earned leave accrues at least one day per 20 days worked | premium | warning |  | Factories Act 1948 s.79(1); OSH&WC Code 2020 s.32(1)(vii) | corroborated_secondary |  | ruleLEAVE002 | implemented |
| LEAVE-003 | records_extension | leave | Leave | Earned-leave balance within the carry-forward cap | premium | warning |  | Factories Act 1948 s.79(5); OSH&WC Code 2020 s.32(1)(vii) | corroborated_secondary |  | ruleLEAVE003 | implemented |
| LEAVE-004 | records_extension | leave | Leave | Leave availed within the balance | premium | error |  | Factories Act 1948 s.79; S&E leave registers | engineering_default |  | ruleLEAVE004 | implemented |
| LEAVE-005 | records_extension | leave | Leave | Opening balance = previous month's closing | free | error |  | Records data integrity (leave register continuity) | engineering_default |  | ruleLEAVE005 | implemented |
| OT-004 | records_extension | overtime_hours | Overtime | Overtime consent under the OSH Code (flag) | premium | info |  | OSH&WC Code 2020 s.27 | corroborated_secondary | 2025-11-21 | ruleOT004 | implemented |
| OT-005 | records_extension | overtime_hours | Overtime | OT dates are days at work | free | error |  | Records data integrity (OT register vs muster roll) | engineering_default |  | ruleOT005 | implemented |
| OT-006 | records_extension | overtime_hours | Overtime | Σ OT extent = OT hours | free | error |  | Records data integrity (OT register) | engineering_default |  | ruleOT006 | implemented |
| EQ-001 | records_extension | equal_remuneration | Equal Remuneration | Same designation, different gender: rate gap flagged | premium | warning |  | Equal Remuneration Act 1976 s.4; Code on Wages 2019 s.3 | engineering_default |  | vctx.premiumChecks (check PREM_EQUAL_PAY) | implemented |
| EQ-002 | records_extension | equal_remuneration | Equal Remuneration | Same skill category, different gender: rate gap flagged | premium | warning |  | Equal Remuneration Act 1976 s.4; Code on Wages 2019 s.3 | engineering_default |  | ruleEQ002 | implemented |
| EQ-003 | records_extension | equal_remuneration | Equal Remuneration | Same designation across the state, different gender | premium | warning |  | Equal Remuneration Act 1976 s.4; Code on Wages 2019 s.3 | engineering_default |  | ruleEQ003 | implemented |
| CLRA-001 | records_extension | contract_labour | CLRA | Contractor licence at the threshold | basic | error |  | CLRA 1970 ss.1(4), 12; OSH&WC Code 2020 ss.45–47 | corroborated_secondary |  | ruleCLRA001 | implemented |
| CLRA-004 | records_extension | contract_labour | CLRA | Contract workers paid at least the direct workers' rate | premium | warning |  | Contract Labour (R&A) Central Rules 1971 r.25(2)(v)(a) | corroborated_secondary |  | ruleCLRA004 | implemented |
| CLRA-005 | records_extension | contract_labour | CLRA | Wage disbursement witnessed by the principal employer (flag) | basic | info |  | CLRA 1970 s.21(2); Central Rules r.73 | corroborated_secondary |  | ruleCLRA005 | implemented |
| MIG-001 | records_extension | migrant | Migrant | Inter-State migrant's home state differs from the work state | basic | error |  | Inter-State Migrant Workmen Act 1979 s.2(1)(e); OSH&WC Code 2020 s.2(1)(zf) | corroborated_secondary |  | ruleMIG001 | implemented |
| MIG-002 | records_extension | migrant | Migrant | Displacement allowance at least 50% of monthly wages (min ₹75) | premium | warning |  | Inter-State Migrant Workmen Act 1979 s.14 | corroborated_secondary | 2025-11-20 | ruleMIG002 | implemented |
| MIG-003 | records_extension | migrant | Migrant | Displacement allowance paid at recruitment | premium | warning |  | Inter-State Migrant Workmen Act 1979 s.14(1) | corroborated_secondary | 2025-11-20 | ruleMIG003 | implemented |
| MIG-004 | records_extension | migrant | Migrant | Journey allowance covers the fare | premium | error |  | Inter-State Migrant Workmen Act 1979 s.15; OSH&WC Code 2020 s.61 | corroborated_secondary |  | ruleMIG004 | implemented |
| MIG-005 | records_extension | migrant | Migrant | Migrant register particulars present | basic | warning |  | ISMW Central Rules Form XIII; OSH Code migrant worker register | engineering_default |  | ruleMIG005 | implemented |
| CHILD-001 | records_extension | child_adolescent | Child/Adolescent | No child employed: age at joining at least 14 | free | critical |  | Child and Adolescent Labour (P&R) Act 1986 s.3 | corroborated_secondary |  | ruleCHILD001 | implemented |
| CHILD-002 | records_extension | child_adolescent | Child/Adolescent | Adolescent employed (14–18): hazardous work and register check | basic | warning |  | Child and Adolescent Labour (P&R) Act 1986 s.3A | corroborated_secondary |  | ruleCHILD002 | implemented |
| CHILD-003 | records_extension | child_adolescent | Child/Adolescent | No overtime for adolescents | basic | error |  | Child and Adolescent Labour (P&R) Act 1986 s.7(5) | corroborated_secondary |  | ruleCHILD003 | implemented |
| CHILD-004 | records_extension | child_adolescent | Child/Adolescent | No night work for adolescents | basic | error |  | Child and Adolescent Labour (P&R) Act 1986 s.7(4) | corroborated_secondary |  | ruleCHILD004 | implemented |
| CHILD-005 | records_extension | child_adolescent | Child/Adolescent | Adolescent spread-over within six hours | basic | error |  | Child and Adolescent Labour (P&R) Act 1986 s.7(3) | corroborated_secondary |  | ruleCHILD005 | implemented |
| COW-001 | records_extension | code_on_wages_definition | Component Mapping | Code on Wages s.2(y): exclusions above 50% added back to wages | platinum | warning |  | Code on Wages 2019 s.2(y) first proviso; Code on Social Security 2020 s.2(88) | corroborated_secondary | 2025-11-21 | vctx.platinumChecks (check PLAT_WAGE_DEFINITION) | implemented |
| COW-002 | records_extension | code_on_wages_definition | Component Mapping | PF computed on the deemed wages | platinum | warning |  | Code on Wages 2019 s.2(y); Code on Social Security 2020 ss.2(88), 16 | corroborated_secondary | 2025-11-21 | ruleCOW002 | implemented |
| COW-003 | records_extension | code_on_wages_definition | Component Mapping | Unclassified pay components | platinum | info |  | Code on Wages 2019 s.2(y) clauses (a)–(k) | engineering_default | 2025-11-21 | ruleCOW003 | implemented |
| REG-002 | records_extension | register_completeness | Readiness | Wage register facts present | basic | warning |  | Payment of Wages / Minimum Wages / Code on Wages wage registers | engineering_default |  | ruleREG002 | implemented |
| REG-004 | records_extension | register_completeness | Readiness | Time in/out for every day present | basic | warning |  | Labour Code attendance registers (time in/out columns) | engineering_default |  | ruleREG004 | implemented |
| REG-005 | records_extension | register_completeness | Readiness | Overtime register particulars | basic | warning |  | Factories Form 10 / MW overtime register / Code on Wages register | engineering_default |  | ruleREG005 | implemented |
| REG-006 | records_extension | register_completeness | Readiness | Register of fines particulars | basic | warning |  | Payment of Wages register of fines (Form I); Code on Wages register | engineering_default |  | ruleREG006 | implemented |
| REG-007 | records_extension | register_completeness | Readiness | Register of damage/loss particulars | basic | warning |  | Payment of Wages register of deductions (Form II) | engineering_default |  | ruleREG007 | implemented |
| REG-008 | records_extension | register_completeness | Readiness | Register of advances particulars | basic | warning |  | Payment of Wages register of advances (Form III) | engineering_default |  | ruleREG008 | implemented |
| REG-009 | records_extension | register_completeness | Readiness | Accident register particulars | basic | warning |  | ESI accident book (Form 11); Factories register of accidents | engineering_default |  | ruleREG009 | implemented |
| REG-010 | records_extension | register_completeness | Readiness | Maternity register particulars | basic | warning |  | Maternity Benefit register (Form 10); Code on Social Security register | engineering_default |  | ruleREG010 | implemented |
| REG-011 | records_extension | register_completeness | Readiness | Bonus register particulars | basic | warning |  | Payment of Bonus Rules Form C | engineering_default |  | ruleREG011 | implemented |
| REG-012 | records_extension | register_completeness | Readiness | Reason for leaving recorded | basic | warning |  | Employee registers (date and cause of termination) | engineering_default |  | ruleREG012 | implemented |
| REG-013 | records_extension | register_completeness | Readiness | Establishment registration recorded | basic | warning |  | Factories Act 1948 s.6; State S&E Acts (registration certificate) | engineering_default |  | ruleREG013 | implemented |
| REG-014 | records_extension | register_completeness | Readiness | Date of birth recorded | basic | warning |  | Employee registers (age / date of birth column) | engineering_default |  | ruleREG014 | implemented |
| RECON-001 | records_extension | returns_reconciliation | Returns | ECR: NCP days derivable | basic | warning |  | EPFO ECR 2.0 file format (NCP days) | engineering_default |  | ruleRECON001 | implemented |
| RECON-002 | records_extension | returns_reconciliation | Returns | ESI monthly contribution: days paid and zero-day reason | basic | warning |  | ESIC monthly contribution upload format | engineering_default |  | ruleRECON002 | implemented |
| RECON-003 | records_extension | returns_reconciliation | Returns | Declared headcount matches the wage register | basic | warning |  | Records data integrity (establishment returns report headcount) | engineering_default |  | ruleRECON003 | implemented |
| RECON-005 | records_extension | returns_reconciliation | Returns | PF register total = ECR employee share total | basic | error |  | EPF Scheme 1952 para 29; EPFO ECR 2.0 | corroborated_secondary |  | ruleRECON005 | implemented |
| RECON-006 | records_extension | returns_reconciliation | Returns | PT deducted at a location with a PT registration | basic | warning |  | State PT Acts (employer registration) | engineering_default |  | ruleRECON006 | implemented |
| ANOM-001 | records_extension | cross_period_anomaly | Risk | Gross jump month on month with no rate change | premium | warning |  | Records anomaly screening (V07) | engineering_default |  | ruleANOM001 | implemented |
| ANOM-002 | records_extension | cross_period_anomaly | Risk | Headcount drop at a location | premium | warning |  | Records anomaly screening (V07) | engineering_default |  | ruleANOM002 | implemented |
| ANOM-003 | records_extension | cross_period_anomaly | Risk | Employee missing from a period without leaving | premium | warning |  | Records anomaly screening (V07) | engineering_default |  | ruleANOM003 | implemented |
| ANOM-004 | records_extension | cross_period_anomaly | Risk | Rate of wages reduced | premium | warning |  | Records anomaly screening (V07) | engineering_default |  | ruleANOM004 | implemented |
| ANOM-005 | records_extension | cross_period_anomaly | Risk | PF stopped without exit | premium | warning |  | Records anomaly screening (V07) | engineering_default |  | ruleANOM005 | implemented |
| ANOM-006 | records_extension | cross_period_anomaly | Risk | Nil net pay while working | premium | warning |  | Records anomaly screening (V07) | engineering_default |  | ruleANOM006 | implemented |
| DQ-001 | records_extension | data_quality | Mapping | Numeric fields are plain decimals | free | critical |  | Records data integrity (V05) | engineering_default |  | vctx.freeChecks (check FREE_NUMBER_FORMAT) | implemented |
| DQ-002 | records_extension | data_quality | Mapping | One row per employee, location and period | free | critical |  | Records data integrity (V05) | engineering_default |  | vctx.freeChecks (check FREE_DUPLICATE) | implemented |
| DQ-004 | records_extension | data_quality | Mapping | No negative amounts, days or hours | free | error |  | Records data integrity (V05) | engineering_default |  | vctx.freeChecks (check FREE_NEGATIVE) | implemented |
| DQ-005 | records_extension | data_quality | Mapping | Money in rupees and paise (at most 2 decimals) | free | error |  | Records data integrity (V05) | engineering_default |  | ruleDQ005 | implemented |
| DQ-006 | records_extension | data_quality | Mapping | Day counts in half-day steps | free | warning |  | Records data integrity (V05) | engineering_default |  | ruleDQ006 | implemented |
| DQ-007 | records_extension | data_quality | Mapping | Earning and deduction keys are recognised | free | warning |  | Records canonical model (EarningKeys, DeductionKeys); legacy UNMAPPED_COLUMN | engineering_default |  | ruleDQ007 | implemented |
| DQ-008 | records_extension | data_quality | Mapping | Attendance codes recognised | free | error |  | Records canonical model (attendance codes) | engineering_default |  | ruleDQ008 | implemented |
| DQ-009 | records_extension | data_quality | Mapping | Enumerated values valid | free | error |  | Records canonical model (enumerations) | engineering_default |  | ruleDQ009 | implemented |
| DQ-010 | records_extension | data_quality | Mapping | Dates well formed (YYYY-MM-DD) | free | error |  | Records data integrity (V05: no guessed dates) | engineering_default |  | ruleDQ010 | implemented |
| DQ-011 | records_extension | data_quality | Mapping | Identifier formats | free | warning |  | EPFO UAN, ESIC IP number, Income-tax PAN and RBI IFSC formats | engineering_default |  | ruleDQ011 | implemented |
| DQ-012 | records_extension | data_quality | Mapping | Aadhaar stored masked | free | critical |  | Aadhaar Act 2016 s.29; Aadhaar (Data Security) Regulations 2016; DPDP Act 2023 (minimisation) | engineering_default |  | ruleDQ012 | implemented |
| DQ-013 | records_extension | data_quality | Mapping | Month record period listed in the dataset | free | warning |  | Records data integrity (legacy PERIOD_MISMATCH) | engineering_default |  | ruleDQ013 | implemented |
| DQ-014 | records_extension | data_quality | Mapping | Optional numeric facts parse | free | error |  | Records data integrity (V05) | engineering_default |  | ruleDQ014 | implemented |

## Cross-map: owner rules → implementation → tests

Each owner rule id with the function that implements it, the Records rules folded into it, and its tests (`backend/compliance/rules_cases_*_test.go`, table-driven, run by `TestRuleCases`; `TestRuleCoverage` enforces a passing and a failing case for every runnable rule).

| Owner rule | Group | Implementation | Folded Records rules | Tests | Status |
|---|---|---|---|---|---|
| INTE-001 | Integrity | vctx.freeChecks | ID-001, ID-014 | TestRuleCases/INTE-001 | implemented — Also flags identifiers with control characters or stray spaces, and an invalid wage period, as invalid format. |
| INTE-002 | Integrity | ruleINTE002 | ID-010 | TestRuleCases/INTE-002 | implemented — Invalid format = digits in the name or a placeholder (test, NA, xxx). |
| INTE-003 | Integrity | ruleINTE003 |  | TestRuleCases/INTE-003 | implemented — establishment_code = the location id; a code not among the locations supplied is invalid. |
| INTE-004 | Integrity | ruleINTE004 | ID-012 | TestRuleCases/INTE-004 | implemented |
| INTE-005 | Integrity | ruleINTE005 |  | TestRuleCases/INTE-005 | implemented |
| INTE-006 | Integrity | ruleINTE006 | ID-009 | TestRuleCases/INTE-006 | implemented |
| INTE-007 | Integrity | ruleINTE007 | REG-001 | TestRuleCases/INTE-007 | implemented — The former BASIC_REGISTER_FIELDS check is split into INTE-005..008; its findings keep check code BASIC_REGISTER_FIELDS for INTE-007 only. |
| INTE-008 | Integrity | ruleINTE008 |  | TestRuleCases/INTE-008 | implemented |
| INTE-009 | Integrity | ruleINTE009 |  | TestRuleCases/INTE-009 | implemented |
| INTE-010 | Integrity | ruleINTE010 |  | TestRuleCases/INTE-010 | implemented |
| INTE-011 | Integrity | ruleINTE011 |  | TestRuleCases/INTE-011 | implemented |
| INTE-012 | Integrity | ruleINTE012 |  | TestRuleCases/INTE-012 | implemented — esic_applicability = ESI deducted in scope, or ESI wages within the ceiling at a location with an ESI code. |
| INTE-013 | Integrity | ruleINTE013 |  | TestRuleCases/INTE-013 | implemented |
| INTE-014 | Integrity | ruleINTE014 |  | TestRuleCases/INTE-014 | implemented — Mobile is normalised (spaces, +91 removed) before the ^[6-9][0-9]{9}$ test. |
| INTE-015 | Integrity | ruleINTE015 | ID-005 | TestRuleCases/INTE-015 | implemented |
| INTE-016 | Integrity | ruleINTE016 | ID-003 | TestRuleCases/INTE-016 | implemented |
| INTE-017 | Integrity | ruleINTE017 | ID-004 | TestRuleCases/INTE-017 | implemented |
| INTE-018 | Integrity | ruleINTE018 | ID-007 | TestRuleCases/INTE-018 | implemented — Masked account numbers are compared together with the IFSC. |
| INTE-019 | Integrity | ruleINTE019 | DATE-003 | TestRuleCases/INTE-019 | implemented |
| INTE-020 | Integrity | ruleINTE020 |  | TestRuleCases/INTE-020 | implemented |
| MAPP-021 | Mapping_Quality | ruleMAPP021 |  | TestRuleCases/MAPP-021 | implemented — Datasets loaded through the Records input template (origin upload/sample/api) use the template's fixed mapping profile; any other origin has no profile. |
| MAPP-022 | Mapping_Quality |  |  | TestRuleCatalogue (status) | not_checkable: not checkable in this build: the Records input template is a fixed mapping, and mapping-profile, synonym and header metadata from the classic mapping workspace are not passed to validation |
| MAPP-023 | Mapping_Quality | ruleMAPP023 |  | TestRuleCases/MAPP-023 | implemented — rows_loaded = month records in the validation scope. |
| MAPP-024 | Mapping_Quality |  |  | TestRuleCatalogue (status) | not_checkable: not checkable in this build: the Records input template is a fixed mapping, and mapping-profile, synonym and header metadata from the classic mapping workspace are not passed to validation |
| MAPP-025 | Mapping_Quality |  |  | TestRuleCatalogue (status) | not_applicable: Records does not accept OCR or scanned inputs in this build, so no file carries an OCR flag |
| PAYR-026 | Payroll_Arithmetic | rulePAYR026 |  | TestRuleCases/PAYR-026 | implemented |
| PAYR-027 | Payroll_Arithmetic | vctx.freeChecks | ARITH-003 | TestRuleCases/PAYR-027 | implemented — Owner tolerance ±₹1: a difference above ₹1 is an error; a non-zero difference within ₹1 is a warning (exactness, V08). |
| PAYR-028 | Payroll_Arithmetic | rulePAYR028 |  | TestRuleCases/PAYR-028 | implemented |
| PAYR-029 | Payroll_Arithmetic | vctx.freeChecks | ATT-001 | TestRuleCases/PAYR-029 | implemented |
| PAYR-030 | Payroll_Arithmetic | rulePAYR030 |  | TestRuleCases/PAYR-030 | implemented — LOP days are read from leave_days LOP when supplied. |
| PAYR-031 | Payroll_Arithmetic | rulePAYR031 |  | TestRuleCases/PAYR-031 | implemented |
| PAYR-032 | Payroll_Arithmetic | rulePAYR032 |  | TestRuleCases/PAYR-032 | implemented |
| PAYR-033 | Payroll_Arithmetic | rulePAYR033 |  | TestRuleCases/PAYR-033 | implemented — An arrears reference is any remark naming the arrears (the word 'arrear' or a period). |
| PAYR-034 | Payroll_Arithmetic | rulePAYR034 | DED-011 | TestRuleCases/PAYR-034 | implemented |
| PAYR-035 | Payroll_Arithmetic | rulePAYR035 |  | TestRuleCases/PAYR-035 | implemented |
| COMP-036 | Component_Classification | ruleCOMP |  | TestRuleCases/COMP-036 | implemented |
| COMP-037 | Component_Classification | ruleCOMP |  | TestRuleCases/COMP-037 | implemented |
| COMP-038 | Component_Classification | ruleCOMP |  | TestRuleCases/COMP-038 | implemented |
| COMP-039 | Component_Classification | ruleCOMP |  | TestRuleCases/COMP-039 | implemented |
| COMP-040 | Component_Classification | ruleCOMP |  | TestRuleCases/COMP-040 | implemented |
| COMP-041 | Component_Classification | ruleCOMP |  | TestRuleCases/COMP-041 | implemented |
| COMP-042 | Component_Classification | ruleCOMP |  | TestRuleCases/COMP-042 | implemented |
| PAYM-043 | Payment_Timeliness | rulePAYM043 |  | TestRuleCases/PAYM-043 | implemented |
| PAYM-044 | Payment_Timeliness | rulePAYM044 |  | TestRuleCases/PAYM-044 | implemented |
| PAYM-045 | Payment_Mode | rulePAYM045 |  | TestRuleCases/PAYM-045 | implemented |
| PAYM-046 | Payment_Mode | rulePAYM046 | PAY-007 | TestRuleCases/PAYM-046 | implemented |
| PAYM-047 | Payment_Mode | rulePAYM047 |  | TestRuleCases/PAYM-047 | implemented |
| ATTE-048 | Attendance | ruleATTE048 | REG-003 | TestRuleCases/ATTE-048 | implemented |
| ATTE-049 | Attendance | ruleATTE049 | ARITH-005 | TestRuleCases/ATTE-049 | implemented |
| ATTE-050 | Attendance | ruleATTE050 |  | TestRuleCases/ATTE-050 | implemented |
| ATTE-051 | Attendance | ruleATTE051 |  | TestRuleCases/ATTE-051 | implemented — Holiday calendar = the owner's NFH matrix: a fixed national/state holiday falls in the month but no holiday is recorded. |
| ATTE-052 | Attendance | ruleATTE052 |  | TestRuleCases/ATTE-052 | implemented |
| ATTE-053 | Attendance | ruleATTE053 |  | TestRuleCases/ATTE-053 | implemented |
| PF-054 | PF | rulePF054 |  | TestRuleCases/PF-054 | implemented |
| PF-055 | PF | vctx.basicChecks | PF-003 | TestRuleCases/PF-055 | implemented |
| PF-056 | PF | rulePF056 |  | TestRuleCases/PF-056 | implemented |
| PF-057 | PF | vctx.basicChecks | PF-002 | TestRuleCases/PF-057 | implemented |
| PF-058 | PF | rulePF058 | PF-010 | TestRuleCases/PF-058 | implemented |
| PF-059 | PF | rulePF059 |  | TestRuleCases/PF-059 | implemented |
| PF-060 | PF | rulePF060 |  | TestRuleCases/PF-060 | implemented |
| PF-061 | PF | rulePF061 |  | TestRuleCases/PF-061 | implemented |
| PF-062 | PF | rulePF062 | PF-006 | TestRuleCases/PF-062 | implemented |
| PF-063 | PF | rulePF063 |  | TestRuleCases/PF-063 | implemented |
| ESI-064 | ESI | ruleESI064 |  | TestRuleCases/ESI-064 | implemented |
| ESI-065 | ESI | vctx.basicChecks |  | TestRuleCases/ESI-065 | implemented — Former ESI half of BASIC_STATUTORY_IDS; findings now carry check code ESI-065. |
| ESI-066 | ESI | vctx.basicChecks | ESI-002 | TestRuleCases/ESI-066 | implemented |
| ESI-067 | ESI | ruleESI067 | ESI-007 | TestRuleCases/ESI-067 | implemented |
| ESI-068 | ESI | vctx.basicChecks | ESI-001 | TestRuleCases/ESI-068 | implemented |
| ESI-069 | ESI | ruleESI069 |  | TestRuleCases/ESI-069 | implemented |
| ESI-070 | ESI | ruleESI070 |  | TestRuleCases/ESI-070 | implemented |
| PROF-071 | Professional_Tax | rulePROF071 |  | TestRuleCases/PROF-071 | implemented |
| PROF-072 | Professional_Tax | vctx.premiumChecks | PT-001 | TestRuleCases/PROF-072 | implemented |
| PROF-073 | Professional_Tax | rulePROF073 |  | TestRuleCases/PROF-073 | implemented |
| LABO-074 | Labour_Welfare_Fund | ruleLABO074 |  | TestRuleCases/LABO-074 | implemented |
| LABO-075 | Labour_Welfare_Fund | ruleLABO075 | LWF-002 | TestRuleCases/LABO-075 | implemented |
| LABO-076 | Labour_Welfare_Fund | vctx.lwfChecks | LWF-001 | TestRuleCases/LABO-076 | implemented |
| MINI-077 | Minimum_Wages | ruleMINI077 |  | TestRuleCases/MINI-077 | implemented |
| MINI-078 | Minimum_Wages | ruleMINI078 |  | TestRuleCases/MINI-078 | implemented |
| MINI-079 | Minimum_Wages | vctx.premiumChecks | MW-001 | TestRuleCases/MINI-079 | implemented |
| MINI-080 | Minimum_Wages | ruleMINI080 |  | TestRuleCases/MINI-080 | implemented |
| MINI-081 | Minimum_Wages | ruleMINI081 |  | TestRuleCases/MINI-081 | implemented |
| LEAV-082 | Leave | ruleLEAV082 |  | TestRuleCases/LEAV-082 | implemented — leave policy grade = the state leave policy in the owner's matrix (or the Company_Policy_Master). |
| LEAV-083 | Leave | ruleLEAV083 | LEAVE-006 | TestRuleCases/LEAV-083 | implemented |
| LEAV-084 | Leave | ruleLEAV084 |  | TestRuleCases/LEAV-084 | implemented |
| LEAV-085 | Leave_Encashment | ruleLEAV085 |  | TestRuleCases/LEAV-085 | implemented |
| LEAV-086 | Leave_Encashment | ruleLEAV086 |  | TestRuleCases/LEAV-086 | implemented |
| LEAV-087 | Leave_Encashment |  |  | TestRuleCatalogue (status) | not_checkable: leave encashment days are not captured in the canonical model (only the amount, earn.leave_encashment) |
| BONU-088 | Bonus | ruleBONU088 |  | TestRuleCases/BONU-088 | implemented |
| BONU-089 | Bonus | ruleBONU089 | BON-002 | TestRuleCases/BONU-089 | implemented |
| OVER-090 | Overtime | vctx.premiumChecks |  | TestRuleCases/OVER-090 | implemented — Former first two branches of PREM_OT; findings now carry check code OVER-090. |
| OVER-091 | Overtime | vctx.premiumChecks | OT-001, OT-002 | TestRuleCases/OVER-091 | implemented |
| SEPA-092 | Separation_FnF | ruleSEPA092 | DATE-005 | TestRuleCases/SEPA-092 | implemented |
| SEPA-093 | Separation_FnF |  |  | TestRuleCatalogue (status) | not_checkable: FnF status is not captured in the canonical model |
| SEPA-094 | Separation_FnF | ruleSEPA094 |  | TestRuleCases/SEPA-094 | implemented — The canonical model has no notice-period fields, so any notice-pay recovery lacks them. |
| CONT-095 | Contract_Labour | ruleCONT095 | CLRA-003 | TestRuleCases/CONT-095 | implemented |
| CONT-096 | Contract_Labour | ruleCONT096 | CLRA-002 | TestRuleCases/CONT-096 | implemented |
| REGI-097 | Register_Readiness | ruleREGI097 |  | TestRuleCases/REGI-097 | implemented |
| REGI-098 | Register_Readiness | vctx.freeChecks | DQ-003 | TestRuleCases/REGI-098 | implemented — FREE_MISSING (gross, total deductions, net) plus paid days. |
| REGI-099 | Register_Readiness | ruleREGI099 | PAY-003 | TestRuleCases/REGI-099 | implemented |
| RISK-100 | Risk_Analytics | ruleRISK100 |  | TestRuleCases/RISK-100 | implemented |
| RISK-101 | Risk_Analytics | ruleRISK101 |  | TestRuleCases/RISK-101 | implemented |
| RISK-102 | Risk_Analytics | ruleRISK102 |  | TestRuleCases/RISK-102 | implemented |
| STAT-103 | State_Specific | ruleSTAT103 |  | TestRuleCases/STAT-103 | implemented |
| STAT-104 | State_Specific | ruleSTAT104 |  | TestRuleCases/STAT-104 | implemented |
| STAT-105 | State_Specific | ruleSTAT105 |  | TestRuleCases/STAT-105 | implemented |
| STAT-106 | State_Specific | ruleSTAT106 |  | TestRuleCases/STAT-106 | implemented |
| STAT-107 | State_Specific | ruleSTAT107 |  | TestRuleCases/STAT-107 | implemented |
| STAT-108 | State_Specific | ruleSTAT108 | ATT-009 | TestRuleCases/STAT-108 | implemented |
| STAT-109 | State_Specific | ruleSTAT109 | OT-003 | TestRuleCases/STAT-109 | implemented |
| STAT-110 | State_Specific | ruleSTAT110 | WOMEN-001, WOMEN-002 | TestRuleCases/STAT-110 | implemented |
| DATA-121 | Data_Completeness | ruleDATA121 |  | TestRuleCases/DATA-121 | implemented |
| DATA-122 | Data_Completeness | ruleDATA122 |  | TestRuleCases/DATA-122 | implemented |
| DATA-123 | Data_Completeness | ruleDATA123 |  | TestRuleCases/DATA-123 | implemented |
| DATA-124 | Data_Completeness | ruleDATA124 | RECON-004 | TestRuleCases/DATA-124 | implemented |
| DATA-125 | Data_Completeness | ruleDATA125 |  | TestRuleCases/DATA-125 | implemented |
| XDOM-131 | Cross_Domain | ruleXDOM131 |  | TestRuleCases/XDOM-131 | implemented |
| XDOM-132 | Cross_Domain | ruleXDOM132 |  | TestRuleCases/XDOM-132 | implemented |
| XDOM-133 | Cross_Domain | ruleXDOM133 |  | TestRuleCases/XDOM-133 | implemented |
| XDOM-134 | Cross_Domain | vctx.freeChecks | DATE-002 | TestRuleCases/XDOM-134 | implemented |
| XDOM-135 | Cross_Domain | ruleXDOM135 | CLRA-006 | TestRuleCases/XDOM-135 | implemented |
| RETN-141 | Return_Readiness |  |  | TestRuleCatalogue (status) | payroll_engine: not applicable: payroll engine scope (MOVED TO PAYROLL COMPLIANCE ENGINE — Not part of Registers & Returns Engine) |
| RETN-142 | Return_Readiness |  |  | TestRuleCatalogue (status) | payroll_engine: not applicable: payroll engine scope (MOVED TO PAYROLL COMPLIANCE ENGINE — Not part of Registers & Returns Engine) |
| RETN-143 | Return_Readiness |  |  | TestRuleCatalogue (status) | payroll_engine: not applicable: payroll engine scope (MOVED TO PAYROLL COMPLIANCE ENGINE — Not part of Registers & Returns Engine) |
| RETN-144 | Return_Readiness | ruleRETN144 |  | TestRuleCases/RETN-144 | implemented |
| RETN-145 | Return_Readiness | ruleRETN145 |  | TestRuleCases/RETN-145 | implemented |
| RETN-146 | Return_Readiness | ruleRETN146 |  | TestRuleCases/RETN-146 | implemented |
| RETN-147 | Return_Readiness |  |  | TestRuleCatalogue (status) | not_checkable: vacancy data for the ER-1 return is not captured in the canonical model |
| RETN-148 | Return_Readiness | ruleRETN148 |  | TestRuleCases/RETN-148 | implemented |
| RETN-149 | Return_Readiness | ruleRETN149 |  | TestRuleCases/RETN-149 | implemented — Form filing is not captured: an eligible leaver is reported not checked for that employee, never passed. |
| RETN-150 | Return_Readiness | ruleRETN150 |  | TestRuleCases/RETN-150 | implemented |

### Differences between the owner's files

Where `Latest/validation_rules.xlsx` and the Implementation workbooks differ for the same id, the Latest file is used. Fields that differ:

| Rule | Fields differing (Latest wins) |
|---|---|
| INTE-003 | fix_hint |
| INTE-004 | message, fix_hint |
| INTE-005 | message, fix_hint |
| INTE-006 | message, fix_hint |
| INTE-007 | logic, message, fix_hint |
| INTE-008 | logic, message, fix_hint |
| INTE-009 | logic, message, fix_hint |
| INTE-010 | logic, message, fix_hint |
| INTE-011 | logic, message, fix_hint |
| INTE-012 | logic, message, fix_hint |
| INTE-013 | logic, message, fix_hint |
| INTE-014 | logic, message, fix_hint |
| INTE-015 | condition_type, message, fix_hint, register_blocking_flag |
| INTE-016 | condition_type, message, fix_hint, register_blocking_flag |
| INTE-017 | condition_type, logic, message, fix_hint, register_blocking_flag |
| INTE-018 | condition_type, logic, message, fix_hint, register_blocking_flag |
| INTE-019 | condition_type, logic, message, fix_hint |
| INTE-020 | condition_type, logic, message, fix_hint |
| MAPP-021 | message, fix_hint |
| MAPP-022 | condition_type, logic, message, fix_hint |
| MAPP-023 | condition_type, logic, message, fix_hint, stop_run_flag, register_blocking_flag |
| MAPP-024 | condition_type, logic, message, fix_hint |
| MAPP-025 | condition_type, message, fix_hint |
| PAYR-026 | message, fix_hint |
| PAYR-027 | condition_type, logic, message, fix_hint, register_blocking_flag |
| PAYR-028 | message, fix_hint |
| PAYR-029 | message, fix_hint |
| PAYR-030 | message, fix_hint |
| PAYR-031 | condition_type, message, fix_hint |
| PAYR-032 | message, fix_hint, register_blocking_flag |
| PAYR-033 | condition_type, logic, message, fix_hint |
| PAYR-034 | condition_type, logic, message, fix_hint |
| PAYR-035 | condition_type, message, fix_hint, register_blocking_flag |
| ATTE-048 | logic, message, fix_hint, stop_run_flag |
| ATTE-049 | condition_type, fields_used, logic, message, fix_hint |
| ATTE-050 | condition_type, logic, message, fix_hint |
| PF-054 | condition_type, logic, message, fix_hint, stop_run_flag |
| PF-055 | condition_type, fields_used, logic, message, fix_hint, stop_run_flag |
| PF-056 | condition_type, message, fix_hint |
| PF-057 | condition_type, fields_used, logic, message, fix_hint |
| PF-058 | condition_type, fields_used, logic, message, fix_hint |
| ESI-064 | condition_type, logic, message, fix_hint, stop_run_flag |
| ESI-065 | condition_type, fields_used, logic, message, fix_hint, stop_run_flag |
| ESI-066 | condition_type, fields_used, logic, message, fix_hint |
| ESI-067 | condition_type, fields_used, logic, message, fix_hint |
| ESI-068 | condition_type, logic, message, fix_hint |
| PROF-071 | message, fix_hint |
| PROF-072 | condition_type, logic, message, fix_hint |
| LABO-074 | condition_type, fields_used, logic, message, fix_hint |
| MINI-077 | condition_type, logic, message, fix_hint, exception_bucket, register_blocking_flag |
| MINI-078 | logic, message, fix_hint, exception_bucket |
| MINI-079 | condition_type, fields_used, logic, message, fix_hint, exception_bucket, register_blocking_flag |
| LEAV-082 | logic, message, fix_hint |
| LEAV-083 | message, fix_hint, register_blocking_flag |
| LEAV-084 | condition_type, logic, message, fix_hint |
| BONU-088 | logic, message, fix_hint |
| BONU-089 | condition_type, fields_used, logic, message, fix_hint |
| OVER-090 | condition_type, logic, message, fix_hint |
| OVER-091 | condition_type, fields_used, logic, message, fix_hint |
| CONT-095 | message, fix_hint, exception_bucket, register_blocking_flag |
| CONT-096 | logic, message, fix_hint, exception_bucket, register_blocking_flag |
| REGI-097 | logic, message, fix_hint, exception_bucket, register_blocking_flag |
| REGI-098 | logic, message, fix_hint, exception_bucket, register_blocking_flag |
| REGI-099 | logic, exception_bucket, register_blocking_flag |
| RISK-100 | logic, message, fix_hint, exception_bucket |
| RISK-101 | fields_used, logic, message, fix_hint, exception_bucket |
| RISK-102 | logic, message, fix_hint, exception_bucket |

## Owner tables: per-state coverage

Encoded by `tools/owner_data/extract_tables.py` from the owner's workbooks (status owner_supplied_unverified; sources and sha256 in `backend/compliance/rules/SOURCE_MANIFEST.json`). Conflicting sources are all kept with a conflict id; the engine applies the lowest candidate and says so, never picking one silently.

| State | Minimum-wage rows (periods) | Conflicting MW rows | LWF | Leave policy (EL/CL/SL, carry-forward) | NFH (fixed dates + festival) |
|---|---|---|---|---|---|
| Andaman & Nicobar Islands | 12 (2025-01-01, 2025-07-01, 2026-01-01) | 0 | not applicable | — | — |
| Andhra Pradesh | 264 (2025-01-01, 2025-10-01, 2026-04-01) | 16 | 30 / 70, Yearly | 15/12/12, CF 60 | 01-26, 05-01, 08-15, 10-02 + 4 |
| Arunachal Pradesh | 12 (2016-04-01, 2025-01-01) | 0 | not applicable | — | — |
| Assam | 16 (2025-01-01, 2025-06-01, 2026-01-01) | 0 | not applicable | 18/8/7, CF 45 | 01-26, 05-01, 08-15, 10-02 + 0 |
| Bihar | 13 (2025-01-01, 2025-10-01, 2026-04-01) | 0 | not applicable | 18/12/12, CF 45 | 01-26, 05-01, 08-15, 10-02 + 4 |
| Chandigarh | 112 (2025-01-01, 2025-10-01) | 0 | 5 / 20, Monthly | 18/7/7, CF 30 | 01-26, 08-15, 10-02 + 4 |
| Chhattisgarh | 36 (2025-01-01, 2025-11-01, 2026-04-01) | 0 | 15 / 45, Half Yearly | 18/8/NA, CF 45 |  + 0 |
| Dadra and Nagar Haveli and Daman and Diu | 15 (2025-01-01, 2025-04-01, 2026-04-01) | 12 | not applicable | 18/7/7, CF 63 | 01-26, 05-01, 08-15, 10-02, 12-19 + 2 |
| Delhi | 12 (2025-01-01, 2025-10-01) | 0 | 0.75 / 2.25, Half Yearly | 15/12/12, CF 45 |  + 0 |
| Goa | 570 (2025-01-01, 2025-10-01, 2026-04-01) | 0 | 60 / 180, Half Yearly | 15/6/9, CF 45 | 01-26, 05-01, 08-15, 10-02, 12-19 + 2 |
| Gujarat | 243 (2025-01-01, 2025-10-01, 2026-04-01) | 0 | 6 / 12, Half Yearly | 18/7/7, CF 63 | 01-26, 08-15, 10-02 + 0 |
| Haryana | 46 (2025-01-01, 2025-07-01, 2026-01-01, 2026-04-01) | 0 | 35 / 70, Monthly | 18/7/7, CF 30 | 01-26, 08-15, 10-02 + 5 |
| Himachal Pradesh | 488 (2025-01-01, 2025-04-01) | 0 | not applicable | 18/7/7, CF 30 | 01-26, 08-15, 10-02 + 0 |
| Jammu and Kashmir | 10 (2022-10-17, 2025-01-01) | 0 | not applicable | 30/14/NA, CF 90 | 01-26, 08-15, 10-02 + 4 |
| Jharkhand | 36 (2025-01-01, 2025-10-01) | 0 | not applicable | 18/12/12, CF 45 | 01-26, 08-15, 10-02 + 0 |
| Karnataka | 748 (2025-01-01, 2025-04-01, 2026-04-01, 2026-05-22) | 0 | 50 / 100, Yearly | 18/NA/12, CF 45 | 01-26, 05-01, 08-15, 10-02, 11-01 + 0 |
| Kerala | 440 (2025-01-01, 2025-10-01, 2026-04-01) | 0 | 50 / 50, Monthly | 12/12/12, CF 24 | 01-26, 05-01, 08-15, 10-02 + 9 |
| Ladakh | 8 (2022-11-02, 2025-01-01) | 0 | not applicable | — | — |
| Lakshadweep | — | 0 | not applicable | — | — |
| Madhya Pradesh | 12 (2025-01-01, 2025-10-01, 2026-04-01) | 0 | 10 / 50, Half Yearly | 30/14/NA, CF 90 |  + 0 |
| Maharashtra | 2811 (2025-01-01, 2025-07-01, 2026-01-01, 2026-07-01) | 326 | 25 / 75, Half Yearly | 5/8/NA, CF 45 | 01-26, 05-01, 08-15, 10-02 + 0 |
| Manipur | 70 (2025-01-01, 2025-03-12) | 0 | not applicable | 18/12/NA, CF 45 |  + 0 |
| Meghalaya | 8 (2025-01-01, 2025-04-01) | 0 | not applicable | 16/12/12, CF 30 | 01-26, 05-01, 08-15, 10-02 + 0 |
| Mizoram | 8 (2023-04-01, 2025-01-01) | 0 | not applicable | — | — |
| Nagaland | 74 (2019-06-14, 2025-01-01) | 0 | not applicable | 16/12/12, CF 30 |  + 0 |
| Odisha | 12 (2025-01-01, 2025-10-01, 2026-04-01) | 0 | 10 / 20, Half Yearly | 18/NA/15, CF 30 |  + 0 |
| Puducherry | 212 (2024-09-20, 2025-01-01) | 0 | not applicable | 12/12/12, CF 24 | 01-26, 05-01, 08-15, 10-02 + 3 |
| Punjab | 16 (2025-01-01, 2025-09-01, 2026-05-01) | 0 | 5 / 20, Monthly | 18/7/7, CF 30 | 01-26, 08-15, 10-02 + 4 |
| Rajasthan | 8 (2023-01-01, 2025-01-01) | 0 | not applicable | 30/NA/NA, CF 30 |  + 0 |
| Sikkim | 412 (2022-07-11, 2025-01-01) | 0 | not applicable | 20/12/12, CF 60 |  + 0 |
| Tamil Nadu | 1696 (2025-04-01, 2025-09-11, 2026-04-01) | 0 | 20 / 40, Yearly | 12/12/12, CF 45 | 01-26, 05-01, 08-15, 10-02 + 5 |
| Telangana | 166 (2025-01-01, 2025-10-01) | 0 | 2 / 5, Yearly | 15/12/12, CF 60 | 01-26, 05-01, 08-15, 10-02 + 4 |
| Tripura | 148 (2025-01-01, 2025-10-01) | 0 | not applicable | 5/1/14, CF 56 |  + 0 |
| Uttar Pradesh | 6 (2025-01-01, 2025-10-01) | 0 | not applicable | 15/10/15, CF 45 |  + 0 |
| Uttarakhand | 30 (2025-01-01, 2025-04-01, 2026-04-01) | 0 | not applicable | 18/8/NA, CF 45 | 04-14, 08-15, 10-02 + 0 |
| West Bengal | 42 (2025-01-01, 2025-07-01, 2026-01-01) | 0 | 3 / 30, Half Yearly | 14/10/14, CF 28 |  + 0 |

# Registers & Returns Engine — Complete Architecture Blueprint

**ComplyMgmt.ai | Powered by Karma Management Global Consulting Solutions**
**Version 3.0 | February 2026**

---

## 1. Engine Overview

The Registers & Returns Engine is the production backbone of ComplyMgmt.ai that transforms raw client HR/payroll data into statutory-compliant registers and returns across all Indian labour laws. The engine handles **984+ register types** across **36 states/UTs**, **16+ acts**, and **33+ return filings**.

### Core Flow

```
RAW DATA → INTAKE → MAPPING → MIDDLE LAYER → VALIDATION → PREVIEW → GENERATE → PUBLISH
   ↓          ↓         ↓           ↓              ↓           ↓          ↓          ↓
 Client    Detect &   Synonym    4 Canonical    150+ Rules   Ready/     Fill      Output
 Excel/    Classify   Match &    Tables:        Check:       Not Ready  Templates  Files
 CSV/PDF   Files      Wizard     Employee(68)   Audit Report per state  per Form   + Score
                                 Earnings(118)  + Score      + Act
                                 AttLeave(126)
                                 Accident(18)
```

---

## 2. Input Layer — What the Client Provides

### 2.1 Four Data Domains

| Domain | Typical Source | Key Fields | Record Grain |
|--------|--------------|------------|--------------|
| **Employee Master** | HRMS export | emp_code, name, DOB, DOJ, address, PAN, UAN, ESIC, bank details, designation, department, working hours | One row per employee per month |
| **Earnings/Payroll** | Payroll system | emp_code, basic, DA, HRA, allowances, gross, PF, ESI, PT, TDS, deductions, net pay, payment date | One row per employee per month |
| **Attendance/Leave** | Biometric/HRMS | emp_code, day_1 to day_31 (P/A/WO/H/L), leave balances (EL/CL/SL/FL open/credit/availed/close), maternity data | One row per employee per month |
| **Accident** | Incident reports | emp_code, accident date/time/place/cause/nature, witness details, notice details | One row per incident |

### 2.2 Data Quality Expectations

- Employee Master: **100% coverage** for all active employees
- Earnings: **100% match** with Employee Master active headcount
- Attendance: **100% match** with Employee Master active headcount
- Accident: **event-driven** — only when incidents occur

---

## 3. Mapping Layer — Translating Client Data

### 3.1 Auto-Mapping via Synonyms

The engine maintains a **500+ synonym dictionary** that maps common client header variations to canonical field names. Examples:

- "Employee Code" / "Emp No" / "Staff ID" / "Badge Number" → `emp_code`
- "Basic Salary" / "Basic Pay" / "Basic Wages" → `basic`
- "Take Home" / "Net Amount" / "In Hand" → `net_wages_paid_salary`

**Algorithm:** `NormalizeKey(header)` → lowercase, strip punctuation → lookup in dictionary → return canonical field or BLANK.

### 3.2 Manual Mapping Wizard

For unmapped columns, the wizard presents the canonical field list for the relevant data domain and lets the user type the correct mapping. Mappings are saved per company+version for reuse.

### 3.3 Transform Rules

Some fields require transformation during mapping:
- Date formats: `DD/MM/YYYY` → `YYYY-MM-DD`
- Gender codes: `Male/Female` → `M/F/O`
- Amount formatting: Remove commas, currency symbols
- Enum normalization: `Permanent/Regular/Confirmed` → `Permanent`

---

## 4. Middle Layer — The Canonical Schema

### 4.1 Four Canonical Tables

| Table | Fields | Purpose |
|-------|--------|---------|
| **Middle_Employee** | 68 fields | Employee demographics, IDs, statutory registrations, working hours, nominees |
| **Middle_Earnings** | 118 fields | All pay components, deductions, OT, arrears, recovery details |
| **Middle_AttLeave** | 126 fields | Day-wise attendance (31 days × 2 formats), leave balances (6 types × 4 states), maternity fields |
| **Middle_Accident** | 18 fields | Accident notice, injury details, witness information |

### 4.2 State/Location Resolution

The `Derive_State_Location` resolver maps `loc_code` → `state`, `city`, `zone` using a configurable lookup table. This is critical because:
- **Registers are state-specific** (different forms per state)
- **Minimum wages vary by state + zone**
- **PT slabs differ by state**
- **S&E Act rules differ by state**

---

## 5. Validation Layer — 150+ Rules

### 5.1 Rule Categories

| Category | Rules | Purpose |
|----------|-------|---------|
| Integrity (INTE) | 20 | Employee ID, name, statutory IDs present and valid |
| Mapping Quality (MAPP) | 5 | Mapping profile exists, synonym coverage adequate |
| Payroll Arithmetic (PAYR) | 10 | Gross/Net/Deductions math checks |
| Component Classification (COMP) | 7 | Salary heads properly mapped |
| Payment Timeliness (PAYM) | 5 | Payment date present and within due date |
| Attendance (ATTE) | 6 | Daily attendance present, reconciliation checks |
| PF (PF) | 10 | UAN present, PF calculation @12%, wage base checks |
| ESI (ESI) | 7 | IP number present, ESI @0.75%/3.25%, ceiling checks |
| Professional Tax (PROF) | 3 | State-wise slab verification |
| Labour Welfare Fund (LABO) | 3 | LWF configuration and deduction checks |
| Minimum Wages (MINI) | 5 | Skill mapping, zone, and rate compliance |
| Leave (LEAV) | 6 | Balance checks, accrual verification, encashment |
| Bonus (BONU) | 2 | Statutory bonus compliance |
| Overtime (OVER) | 2 | OT hours vs amount consistency |
| Separation/FnF (SEPA) | 3 | Exit date processing, FnF status |
| Contract Labour (CONT) | 2 | Contractor ID, PE site code |
| Register Readiness (REGI) | 3 | Critical fields for register generation |
| State-Specific (STAT) | 8 | State-wise zone, leave, working hour rules |
| Data Completeness (DATA) | 5 | Coverage thresholds for key fields |
| Cross-Domain (XDOM) | 5 | Master-Payroll-Attendance reconciliation |
| Return Readiness (RETN) | 10 | Filing deadline and data completeness for returns |
| Risk Analytics (RISK) | 3 | Pattern detection for PF/ESI avoidance |

### 5.2 Severity Levels

| Severity | Meaning | Count | Engine Behavior |
|----------|---------|-------|-----------------|
| **Critical** | Data cannot be processed | ~10 | `stop_run=Y` — halts entire pipeline |
| **High** | Register may be inaccurate | ~57 | `register_blocking=Y` — blocks specific register |
| **Medium** | Data quality concern | ~34 | Flags in Audit Report, generates with warning |
| **Low** | Informational | ~1 | Logged only |

### 5.3 Compliance Score

```
Score = 100 - (Critical_Count × 10) - (High_Count × 3) - (Medium_Count × 1)
Minimum = 0, Maximum = 100
Grade: A (90-100), B (75-89), C (60-74), D (40-59), F (<40)
```

---

## 6. Applicability Engine — What Applies Where

### 6.1 Decision Criteria

The engine determines which registers and returns are applicable based on:

1. **State** — derived from `loc_code` → determines which state-specific act forms to use
2. **Establishment Type** — Factory / Shop / Contractor / Construction / Mine / Plantation
3. **Appropriate Government** — Central (Railways, Mines, Banks, Insurance, etc.) vs State
4. **Industry** — Manufacturing, IT/ITES, Construction, Healthcare, Retail, Logistics, etc.
5. **Headcount Thresholds** — PF (20+), ESI (10+), Bonus (20+), CLRA (20+ contract), Gratuity (10+), Standing Orders (100+)
6. **Scenario Flags** — Contract labour present? Women employees? OT worked? Interstate migrants?

### 6.2 Applicability Logic

```
FOR each register in REGISTER_MASTER:
    IF register.state_scope = 'Common' OR register.state_scope = employee.state:
        IF register.establishment_type = 'Any' OR matches setup.establishment_type:
            IF register.headcount_threshold <= active_headcount:
                IF register.scenario_type = 'Any' OR matches detected scenario:
                    → APPLICABLE
```

---

## 7. Register Generation

### 7.1 Template-Based Generation

Each register output follows the actual government-prescribed format:
- **State-specific headers** (e.g., "The Maharashtra Minimum Wages Rules, 1963")
- **Form number and rule reference** (e.g., "Form II, Rule 27(1)")
- **Establishment details** populated from setup
- **Employee data rows** populated from Middle Layer via REGISTER_FIELD_MAP

### 7.2 Output Types

| Output Type | Extension | Use Case |
|-------------|-----------|----------|
| Excel | .xlsx | Primary — editable, printable |
| PDF | .pdf | For submission to authorities |
| Combined Register | .xlsx | Ease of Compliance (Form A-E) |

### 7.3 Generation Status

| Status | Meaning |
|--------|---------|
| **Generated** | All required fields present, no blocking exceptions |
| **Generated with Exceptions** | Generated but some rows have warnings (highlighted in yellow) |
| **Skipped — Data Missing** | Required fields absent, cannot generate |
| **Skipped — Template Missing** | No output template available |
| **Not Applicable** | Register not applicable for this establishment |

---

## 8. Returns Engine — Labour Law Returns ONLY

### 8.1 Engine Scope Separation

| Engine | What It Handles | Filing Authority |
|--------|----------------|-----------------|
| **Payroll Compliance Engine** | PF ECR, ESI Challan/Form 5, PT Returns, LWF Returns | EPFO, ESIC, State Tax Depts, LWF Boards |
| **Registers & Returns Engine** | Labour law returns: CLRA, Factory, MW, Bonus, ER, MB, Employment Exchange, BOCW, ISMW, ID Act, POSH, Payment of Wages, Apprentices | Labour Commissioner, Chief Inspector of Factories, Employment Exchange, BOCW Board, District Officer |

**Rule:** If the filing goes to EPFO/ESIC/Tax Department/LWF Board → **Payroll Compliance Engine**. If it goes to Labour Commissioner/Factory Inspector/Employment Exchange → **Registers & Returns Engine**.

### 8.2 Key Differences from Registers

| Aspect | Registers | Returns |
|--------|-----------|---------|
| Purpose | Internal record-keeping | Filing with government authorities (Labour Dept) |
| Frequency | Monthly (ongoing) | Quarterly / Half-Yearly / Annual / Event-based |
| Deadline | Maintained continuously | Specific due dates with penalties |
| Format | State-specific forms | Government-prescribed forms to Labour authorities |
| Penalty | For non-maintenance | For late filing + prosecution possible |

### 8.3 Returns Covered (31 returns)

**High Priority (auto-generate from middle layer):**
- CLRA Half-Yearly Return (Form XXV) — per contractor
- CLRA Annual Return (Form XXIV) — by PE
- Factory Annual Return (Form 27/varies) — 12-month consolidated
- Minimum Wages Annual Return (Form III)
- Payment of Bonus Annual Return (Form D) — needs accounting input
- Equal Remuneration Annual Return (Form D)
- Payment of Wages Annual Return (Form IV-A)
- State S&E Annual Returns (Form P/U/XX etc.)
- Unified Annual Return (Future — Labour Codes)

**Medium Priority (semi-auto):**
- Maternity Benefit Annual Abstract (Form K/B)
- BOCW Annual Return (Form VIII) — needs cess data
- ISMW Half-Yearly Return (Form XVI)
- Factory Half-Yearly Return (where applicable)

**Separate Input Required (not from payroll middle layer):**
- Employment Exchange ER-1/ER-2 — vacancy data from HR
- POSH Annual Report — IC Committee report
- Apprenticeship Quarterly Return — apprentice data
- ID Act Notices — event-driven, legal input

### 8.4 Return Processing Logic

Each return has specific data sources and calculation logic:

- **Factory Return**: Pulls from ALL 4 middle layers — most data-intensive return
- **CLRA Return**: Filters by emp_type=Contract + contractor_id, aggregates per contractor
- **MW Return**: Maps designation → MW skill category, compares actual wages vs MW rates
- **Bonus Return**: Needs accounting input (Available Surplus) PLUS payroll middle layer
- **ER Return**: Simple gender × designation aggregation from Employee + Earnings
- **MB Abstract**: Filters gender=F, identifies maternity leave from AttLeave domain

### 8.5 Due Date Calendar

The engine generates a compliance calendar with:
- Filing deadlines per return per period
- Reminder notifications (T-7, T-3, T-1 days)
- Late penalty calculations if deadline missed
- Status tracking (Filed / Pending / Overdue)
- **Note:** PF/ESI/PT/LWF calendar items are in the Payroll Compliance Engine

---

## 9. Coverage Analysis

### 9.1 Current State

| Metric | Count |
|--------|-------|
| States/UTs covered | 36 |
| Acts covered | 16+ |
| Register types in master | 984 |
| Output templates available | 233 |
| Templates with HIGH match | 187 |
| Templates still missing | 171 |
| Returns defined | 31 (labour law only — PF/ESI/PT/LWF are Payroll Compliance Engine) |
| Returns with full logic | 15 |
| Validation rules | 150 |
| Canonical fields | 330+ |
| Synonym mappings | 500+ |

### 9.2 Gap Analysis — Templates Needed

Priority 1 (Critical missing):
- Central Ease of Compliance Forms A-E (5 templates)
- Common acts: Equal Remuneration Form D, Maternity Form A, Bonus Forms A/B/C
- Factory Act forms per state: Form 17 (Adult Workers), Form 20 (Leave), Form 29 (Muster Roll)

Priority 2 (State-specific gaps):
- Arunachal Pradesh, Manipur, Meghalaya, Mizoram, Nagaland, Sikkim, Tripura — all registers
- Uttarakhand, Chandigarh, Puducherry, J&K, Ladakh — all registers
- Andaman & Nicobar, Dadra Nagar Haveli, Lakshadweep — all registers

---

## 10. Technology Architecture (for Next.js Implementation)

### 10.1 Database Collections

```
registers_master          → 984+ register definitions
returns_master            → 33+ return definitions
applicability_rules       → Establishment/industry/headcount rules
canonical_schema          → 330+ field definitions
synonym_dictionary        → 500+ header mappings
validation_rules          → 150+ rules
register_field_maps       → Column mapping per register type
template_library          → 233+ template files
processing_runs           → Run history per company/period
audit_reports             → Exception logs per run
generation_logs           → What was generated/skipped
compliance_scores         → Score history
filing_calendar           → Return due dates and status
```

### 10.2 API Endpoints

```
POST   /api/registers/run/setup          → Initialize run
POST   /api/registers/run/upload          → Upload client files
POST   /api/registers/run/map             → Execute auto-mapping
POST   /api/registers/run/validate        → Run validation rules
GET    /api/registers/run/preview         → Get register preview
POST   /api/registers/run/generate        → Generate output files
GET    /api/registers/run/download/:id    → Download generated register
GET    /api/registers/audit/:runId        → Get audit report
GET    /api/registers/score/:runId        → Get compliance score
GET    /api/returns/calendar              → Get filing calendar
POST   /api/returns/generate/:type        → Generate return file
```

### 10.3 Admin CMS Pages

```
/admin/registers/master         → Edit register master list
/admin/registers/templates      → Upload/manage templates
/admin/registers/rules          → Edit validation rules
/admin/registers/synonyms       → Edit synonym dictionary
/admin/returns/master           → Edit returns master
/admin/returns/logic            → Edit return calculation logic
/admin/applicability            → Edit applicability matrix
```

---

*This document is the single source of truth for the Registers & Returns Engine. All development, testing, and deployment should reference this architecture.*

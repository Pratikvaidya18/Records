# Registers and returns under the four Codes' central rules

Prepared 18 October 2026. The status legend and the method limit are as in `LABOUR_CODES_STATUS.md`: no gazette PDF could be opened, because WebFetch failed with DNS errors on every host.

**Column lists: none obtained.** No source reached through search reproduced the printed column headings of any central-rules form. Secondary sources give conflicting field counts for Form I: "31 particulars" (calcguru) against "36 fields" (another guide). They also give conflicting partial field lists. For example, Complianceage's excerpt begins "employee code, name, surname, gender, father's/mother's/spouse name, date of birth, place of birth…". Following the instruction to emit entries only for forms whose columns were actually obtained, `labour_code_forms.json` therefore contains **zero FormatEntry records** in `entries` and lists every form under `not_obtained`, with its metadata.

**Next step to unblock:** read the gazette PDFs G.S.R. 342(E)–345(E) of 8 May 2026 (egazette.gov.in), or the PRS mirrors `prsindia.org/files/bills_acts/bills_parliament/2026/Wages_Rules_2026.pdf` and `.../IR_Rules_2026.pdf`, from an environment with working fetch. Then transcribe each form's headings into the FormatEntry shape.

## Wages (Central) Rules, 2026: G.S.R. 343(E), 8 May 2026 (corrigendum G.S.R. 629(E), 15 Jul 2026)

Rule 51(1) requires registers to be kept electronically or physically in the appended forms and preserved for 5 years from the last entry. Status: corroborated_secondary (Taxmann, Legal500, Lawspedia r. 51 page, taxslabs, Acuity Law).

| Form | Title | Frequency | Maintained by | Notes | Columns |
|---|---|---|---|---|---|
| Form I | Employee Register | continuous (one row per employee) | Employer | Field count conflicts (31 v 36). Fields confirmed by at least one source: employee code, name, surname, gender, father's/mother's/spouse name, DOB, place of birth, DOJ, category (HS/S/SS/US), type of employment, UAN, PAN, Aadhaar, ESIC IP no., bank details, date of exit. These are single_secondary each. | not obtained |
| Form IV | Register of Wages, Overtime, Advances, Fines and Deductions for Damage or Loss | per wage period | Employer | Fines are entered here (s. 18) and so are deductions (s. 18/19), with advance recovery instalments of at most 50% of wages per period (single_secondary). One guide says the form has "thirty-three columns" (single_secondary). | not obtained |
| Form V | Wage slip | per wage period, at or before payment | Employer | Electronic or physical | not obtained |
| Form IX | Attendance Register-cum-Muster Roll | per wage period (daily marks) | Employer | — | not obtained |

Substantive rules relevant to formats (corroborated_secondary):

- Normal working day is 8 hours for daily-rated employees.
- Weekly hours are capped at 48.
- OT for hours beyond the normal working day is paid at not less than twice the normal rate of wages.
- Prior notice for recovery of damages goes to the employee, not the inspector.

## OSH (Central) Rules, 2026: G.S.R. 345(E), 8 May 2026 (one source says 9 May)

The rule text, as quoted on staffnews.in from the gazette, reads: "Every employer of establishment shall maintain: (i) employee register in FORM XIII; (ii) attendance register-cum-muster roll in FORM XIV; (iii) register for wages, over time and deduction in FORM XV". Wage slips go out in Form XVI, electronically, on or before the payment date. Registers may be electronic and must be kept 5 calendar years. Status: single_secondary (staffnews quoting the gazette) plus Legal500 for retention and electronic form.

| Form | Title | Frequency | Columns |
|---|---|---|---|
| Form XIII | Employee register | continuous | not obtained |
| Form XIV | Attendance register-cum-muster roll | per wage period | not obtained |
| Form XV | Register for wages, overtime and deduction | per wage period | not obtained |
| Form XVI | Wage slip | per wage period | not obtained |

**Unresolved overlap:** both the Wages Rules (I/IV/IX/V) and the OSH Rules (XIII/XIV/XV/XVI) prescribe employee, attendance and wage registers. Whether one set satisfies both, and whether the forms differ in content, could not be established. A third source (taxclue, on SS Rules r. 53) cross-refers to Wages Forms I, IX and IV and adds Form XXII (women employees). That reading may be based on the draft.

## Social Security (Central) Rules, 2026: G.S.R. 344(E), 8 May 2026

| Item | Form | Status |
|---|---|---|
| Registers (employees, attendance, wages) by cross-reference to Wages Forms I, IX and IV; register of women employees Form XXII | r. 53 (per taxclue) | single_secondary; may reflect draft numbering |
| Annual Employment Information Return (replaces quarterly ER-I) | Form XXVI | single_secondary (carajput) |
| Accident reporting and compensation claims, electronic and physical; 12% p.a. simple interest if compensation is unpaid 30 days after falling due | numbers not obtained | corroborated_secondary (Mondaq/Nishith Desai) for substance |
| Maternity benefit register/forms | not obtained | unresolved |
| Gratuity forms (nomination, application, notice) | not obtained | unresolved |
| Accident book (ESI) | Pre-code ESI (General) Regulations Form 11. Whether SS Rules re-prescribe it is not known. | unresolved |

## Industrial Relations (Central) Rules, 2026: G.S.R. 342(E), 8 May 2026

| Item | Form | Status |
|---|---|---|
| Memorandum of settlement (conciliation or otherwise) | Form I | single_secondary (SCC Online) |
| Trade-union dispute application to Industrial Tribunal (within 1 year) | Form II | single_secondary (SCC Online) |
| Model Standing Orders, 2026 (mines, manufacturing, service sector) | Schedule | corroborated_secondary |
| Grievance Redressal Committee (20+ workers; equal representation, max 10 members) | no register form found | corroborated_secondary (substance) |
| Periodic employer register or return under IR | none found | unresolved |

IR registers have little relevance to the monthly wage/attendance bundle. No IR forms should be added to the catalogue until the text is read.

## What this means for the catalogue (Workstream A)

- Central labour-code forms apply only to central-sphere establishments. None of the 4 demo locations is evidently central-sphere, so the absence of these columns does not block the demo.
- For state-sphere locations after 21 Nov 2025, pre-code state formats remain the operative formats until final state rules (see `LABOUR_CODES_STATUS.md` §5).
- Do not synthesise Form I/IV/IX/XIII–XVI columns from secondary descriptions. Mark these formats `format_not_supplied` until they are transcribed from the gazette.

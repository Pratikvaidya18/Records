# Live-data regression (D-019), 2026-10-19/20

Workstream L. Real client files from the owner's transfers were run through the product on a separate local
instance (port 8110, own data directory, built from the current tree) inside the session container only. Nothing
derived from the files is in this repository: this page holds anonymised aggregate counts, generic header
categories and rule identifiers only. Clients are aliased Client-1 … Client-7. All working copies, converted files
and the instance data directory were deleted at the end of the run.

**Mode.** The binary only starts with `RECORDS_DEVELOPMENT_MODE=synthetic-only` (main.go has no other mode), so
the instance ran in that mode with `RECORDS_SEED_DEMO=off` and TEST MODE checkout (platinum entitlement, no
payment). No security control was changed for the run. Legacy `.xls`/`.xlsb` files were converted to `.xlsx` with
LibreOffice headless under a private profile with macro execution disabled; workbooks were read with openpyxl
`read_only`; no PDF or image was opened (they were only offered to the upload endpoint).

**Interruptions.** The shared disk filled twice during the run (other workstreams' scratch data); uploads that hit
`500 storage error` were retried and are not counted as product failures. The transfer copy was deleted mid-run at
the owner's instruction, and the owner asked to wrap up early, so steps marked **not run** below were not done.

## Inputs

| Alias | Content (generic) | Files | Sheets offered |
|---|---|---|---|
| Client-1 | Monthly salary registers (8 months, 3–5 entities per workbook), maternity list, 12 monthly attendance registers | 22 | 70 |
| Client-2 | Combined register-input workbook (payroll, leave, joiners, transfers, maternity), 2 months | 2 | 9 |
| Client-3 | Salary register and leave register, 2 months | 4 | 21 |
| Client-4 | Salary registers (two payroll groups), leave data, leave trackers, HR reports (joiners, exits, assignments, contact, disability), HR MIS CSV | 21 | 56 |
| Client-5 | Wage sheets per site and signed timesheets (PDF), 2 months | 35 | 71 |
| Client-6 | Salary, master, leave and gratuity files, rosters per site, muster rolls (PDF/JPG), 2 months | 121 | 376 |
| Client-7 | Employee master and leave CSV exports, ESIC template workbooks | 115 | 115 |

## 1. Intake (POST /api/v2/mapping/uploads, every sheet uploaded separately)

Accepted = staged with a header row and rows. "Before" is the build at the start of the run; "after" includes the
reader fix in commit `2564191`.

| Alias | Sheet uploads accepted (before → after) | Workbooks with ≥1 sheet accepted | Rows staged | Header row differs from the row a reviewer would pick |
|---|---|---|---|---|
| Client-1 | 47/70 → 48/70 (69%) | 12/22 | 90,573 | 42/48 |
| Client-2 | 5/9 → 5/9 (56%) | 1/2 | 4,311 | 1/5 |
| Client-3 | 13/21 → 15/21 (71%) | 4/4 | 17,096 | 0/15 |
| Client-4 | 8/56 → 43/56 (77%) | 13/21 | 13,587 | 9/43 |
| Client-5 | 21/71 → 37/71 (52%) | 16/35 | 802 | 16/37 |
| Client-6 | 5/376 → 264/376 (70%) | 59/121 | 11,558 | 232/264 |
| Client-7 | — → 21/115 (18%) | 21/115 | 140 | 0/21 |
| **All** | **99/718 → 433/718 (60%)** | 126/320 | 138,067 | 300/433 |

Rejections after the fix, by reason (sheet uploads):

| Reason | Count | Clients | Assessment |
|---|---|---|---|
| Sheet wider than 128 columns (`xlsxMaxCols`) — real salary registers have 181–191 columns, register exports 244–247 | 91 | 1, 6, 7 | Limit too low for real payroll (PG-L02) |
| Not an .xlsx/.csv (PDF timesheets/muster rolls, JPG scans, and 2 password-protected workbooks saved as .xlsx) | 77 | 5, 6 | Expected for PDF/JPG; the encrypted workbooks get a misleading "upload an .xlsx" message (PG-L07) |
| No header row in the first 10 rows (blank or note sheets, title blocks deeper than 10 rows) | 39 | 3, 5, 6 | Mostly correct; some real tables start at row 11+ |
| Selected sheet not found — sheet names with leading/trailing spaces cannot be selected | 23 | 2, 3, 5, 6 | Product bug (PG-L03) |
| More than 5,000 data rows | 14 | 1, 2, 4 | Monthly attendance and leave sheets of mid-size employers exceed it (PG-L02) |
| File over 10 MB upload limit (connection reset before the error reaches the client on large files) | 7 | 4 | Limit, and the reset hides the message (PG-L02) |
| Worksheet part over 32 MiB decompressed | 4 | 4 | Limit (PG-L02) |
| Sheet has a header but no rows | 30 | 2, 7 | Correct |

Fixed during the run (commit `2564191`, synthetic tests `xlsx_live_regression_test.go`):
- 70 of 130 real `.xlsx` workbooks carry `xl/printerSettings/printerSettingsN.bin` and were refused as
  "macro-enabled" (334 sheet uploads). Printer-settings parts are now accepted; VBA, OLE embeddings and ActiveX
  parts are still refused.
- HR report exports write `<c t="s"></c>` for blank cells; the reader failed with "bad shared string index"
  (4 workbooks). Such cells are now blank.

**Header-row detection.** The upload takes the first row with ≥2 non-empty cells. On 300 of 433 accepted sheets
that is a title/period/company row above the real header (Client-1 salary registers: header found one row too high
on every month except one; Client-6 rosters: several rows too high). The columns are then named after the title row and
almost nothing maps. There is no way to choose the header row on the v2 upload (PG-L01).

## 2. Mapping proposals

Per column, over all accepted sheets (status from the upload response):

| Alias | Columns | Proposed | Ambiguous | Conflict | Unresolved | Proposed by source (canonical / curated / owner dictionary / records dictionary) |
|---|---|---|---|---|---|---|
| Client-1 | 2,392 | 244 (10%) | 60 | 130 | 1,958 | 111 / 21 / 50 / 62 |
| Client-2 | 86 | 35 (41%) | 2 | 12 | 37 | 19 / 5 / 3 / 8 |
| Client-3 | 239 | 107 (45%) | 12 | 4 | 116 | 31 / 8 / 25 / 43 |
| Client-4 | 1,540 | 184 (12%) | 39 | 16 | 1,301 | 38 / 11 / 68 / 67 |
| Client-5 | 281 | 23 (8%) | 110 | 0 | 148 | 18 / 1 / 1 / 3 |
| Client-6 | 6,638 | 1,553 (23%) | 196 | 23 | 4,866 | 72 / 2 / 57 / 1,422 |
| Client-7 | 536 | 50 (9%) | 0 | 0 | 486 | 10 / 0 / 15 / 25 |

Low rates for Clients 1, 4, 5 and 6 are mostly the header-row problem above (the "headers" are title text). On
sheets whose header was found correctly (e.g. Client-1 December, Client-2 payroll, Client-3 salary) 40–45% of
columns were proposed; the remainder were rate columns ("… (R)", "…_R"), employer contributions, reimbursements and
client-specific allowances. Template and synonym sources: see the template reuse result below.

Problems found by inspection (generic header text only):
- **Many-to-one components** (PG-L04): a register with several allowances (children education, food coupon, shift,
  night shift, weekend, on-call, referral bonus, retention bonus, notice pay, gratuity, hold salary, loan …) has
  each proposed as `earn_other_allowance` / `deduct_other` by the records dictionary; all of them then become a
  "conflict" with no target (26 conflicts on one Client-1 sheet, 10 on Client-2). There is no "sum these columns"
  mapping, so either the components are dropped (gross ≠ Σ earnings, see ARITH-001 below) or a reviewer picks one.
- **Wrong or doubtful proposals**: "VPF" → `deduct_pf` (voluntary PF is not the statutory employee share);
  "Cost centre" → `department`; "Gratuity", "Hold salary", "Notice period payment" and "Telephone reimbursement" →
  `earn_other_allowance` (gratuity and reimbursements are excluded from wages; hold salary is not an allowance);
  "Loan" / "Transport recovery" → `deduct_other`; "Location" and "Site" both → `location_name` (conflict); "Pay
  days" and "Total paid days" both → `days_payable`.
- **Missed obvious fields**: "NETGROSSTOTAL" (gross), "Deductions" (total deductions — marked ambiguous), "ELWF"
  (employee LWF), "State", "LOP/LWP" days.
- **Values not proposals**: a wage-month column holding `10` or `Sep` is proposed as `period` but cannot convert
  (needs a default or transform).

## 3. Conversion (Client-3 only; others not run)

Client-3, salary register, two months; reviewer decisions: accept proposals, pick one column per conflict, map
"Deductions" → total deductions, default the period, keep the location column (8 sites created with states).

| Step | Month 1 | Month 2 |
|---|---|---|
| Rows → employees / month records | 412 → 411 / 411 | 414 → 413 / 413 |
| First dry run errors | 200: dates not YYYY-MM-DD (DOJ 101, DOB 99) — source dates are `dd/mm/yyyy` text | 1: UAN not 12 digits |
| Resolution | DOJ/DOB unmapped (a `DD/MM/YYYY` date transform exists but no suggestion is made — PG-L05) | UAN unmapped |
| Convert time | 2.0 s | 1.8 s |
| Template | saved (35 mappings) | re-upload with the template: 36 columns from the template, drift "23 new in file, 0 missing" (the 23 are columns the template left unmapped, so drift is always reported — PG-L06) |

A "TOTAL =>" footer row at the bottom of the register was dropped by the parser without an error (good). Multi-sheet
merge, blank-vs-zero handling and attendance-code recognition were **not run** (no attendance file converted).
Conversion for Clients 1, 2, 4, 5, 6 and 7: **not run**.

## 4. Validation (Client-3, both months)

| Tier | Checks run | Findings month 1 / 2 | Time |
|---|---|---|---|
| Free | 18,619 / 18,517 | 2,640 / 3,057 | 0.2 s |
| Basic | 26,698 / 26,147 | 5,393 / 6,175 | 0.2–0.3 s |
| Premium | 30,318 / 29,807 | 5,870 / 6,634 | 0.3–0.4 s |
| Platinum | same as Premium | 5,870 / 6,634 | 0.2–0.3 s |

No crash, no run block (no `stop_run` rule failed). Findings by family (month 1, Premium): identity/master 1,397
errors; register completeness 412 errors + 833 warnings; attendance 411 critical; arithmetic 410 errors; wages
payment 411 errors + 410 warnings; PF 425 warnings + 7 errors; returns reconciliation 405 warnings + 5 errors;
minimum wages 419 errors + 40 warnings; ESI 193 warnings + 50 critical + 15 info; PT 13 warnings; deductions 3
errors; others < 10.

Assessment of the high-volume rules on this real layout:
- INTE-005 (DOJ missing, every employee) and REG-014: caused by the date-format conversion gap, not by the data.
- ARITH-001 (gross ≠ Σ earnings, 410/411): caused by components that could not be mapped (many-to-one gap). The rule
  is right, but it reports the mapping gap 410 times instead of once.
- ATTE-048 (daily attendance missing, **critical** on every employee) when only a salary register was supplied, and
  REGI-099 / PAYM-043 (payment date missing) per employee: correct but one finding per employee per rule floods the
  report; a per-file summary would be clearer (PG-L08).
- MINI-077 (MW category unmapped, every employee) and MINI-078 (MW zone missing): expected without a designation →
  skill master; they then block registers (below).
- PF-057 on ~10 rows reported an employee PF equal to the PF wage ceiling, i.e. the column proposed as PF held PF
  wages for those rows — data/mapping, not a rule fault.
- Unchecked: minimum wage and PT for several states (no sourced minimum-wage or PT tables for four of the
  client's states; PT for a fifth), NFH calendars, Component_Mapping_Master absent.

## 5. Applicability and bundles (Client-3)

Applicability: 239 register items applicable over 8 locations, 0.02 s. Bundle: **0 of 239 rendered, 239 failed**
in 485 s (month 1) and 628 s (month 2); download returned 409. Failure reasons: register-blocking rules MINI-077
(MW category unmapped), REGI-099 (payment date missing), ATTE-048 (daily attendance missing), and "draft rendering
blocked: named fields need repair" (66). The block is known from the validation before rendering, yet each item
takes ~2 s to fail and the run occupies a bundle slot for 8–10 minutes (PG-L09). Output reconciliation against the
input: **not run** (nothing rendered). Clients 1, 2, 4–7: **not run**.

## 6. Returns (Client-3)

| Return | Month 1 | Month 2 |
|---|---|---|
| EPF ECR (monthly) | 8/8 locations generated | 8/8 |
| ESI contribution (monthly) | 8/8 generated | 8/8 |
| Professional tax (monthly), one state | **500 generation_failed** (2 items) | **500** (2) |
| Half-yearly PT return (state) | 422 format not supported | — |

ECR text files: 8 files, 403 member lines, every line with 11 `#~#` fields (structure check in the run; the
dataset had 411 employees, 8 without a valid UAN were left out). `qa/verify_ecr.py` against an exported dataset:
**not run**. The PT 500 is logged as PG-L10.

## Timings (Client-3)

Upload 0.9–1.4 s per sheet (Client-1 attendance sheets of ~5,000 rows: 9–29 s); dry-run convert < 0.1 s; convert
~2 s; validation ≤ 0.4 s per tier; applicability 0.02 s; bundle failure 8–10 min; return generation < 1 s each.

## Defects

Fixed (commit `2564191`, `backend/platform/xlsx.go`, tests `backend/platform/xlsx_live_regression_test.go`):
printer-settings parts refused as macros; empty shared-string cells refused.

Logged in GAPS_AND_BLOCKERS.md: PG-L01 header-row detection and override (B); PG-L02 intake limits too low for real
payroll (B); PG-L03 sheet names with surrounding spaces cannot be selected, and an unrelated bad sheet blocks a
selected one (B); PG-L04 many-to-one component mapping and wrong dictionary proposals (B, S); PG-L05 date-format
suggestion (B); PG-L06 template drift counts unmapped columns (B); PG-L07 encrypted workbook message (B); PG-L08
per-employee finding floods (F); PG-L09 bundles of fully blocked registers run for minutes (Q/B); PG-L10 PT
generation 500 on real data (returns).

## Not run

Conversion, validation, bundles and returns for Clients 1, 2, 4, 5, 6, 7; attendance-code recognition;
multi-sheet merge; blank-vs-zero checks; output reconciliation; `qa/verify_ecr.py`; comparison with the clients'
output formats and the combined data template tracker (the transfer copy was deleted before this step).

## Synthetic look-alike run (2026-10-21)

The real files are deleted and are not recreated. Instead `tools/synthetic_live/generate.py` writes a deterministic
pack (`qa/synthetic-live/`, 1.2 MB, 46 files, every person, code and amount made up) that reproduces the shapes
recorded above for Client-1 … Client-7: title rows (1–7) above headers, 190- and 247-column registers, ten allowance
columns and arrears columns, generic header variants (NETGROSSTOTAL, GROSS_DEDUCTION, VPF, ELWF, Mnth, "Deductions",
Location + Site, Paid Days …), dd/mm/yyyy text dates, a numeric wage month, a TOTAL footer row, sheet names with
leading/trailing spaces, printer-settings parts, blank shared-string cells, a 5,050-row attendance sheet with
P/A/WO/H/HD/CL/SL/PL/OD codes, password-protected workbooks (OLE container stubs) and image-only scans (PDF, JPG).
`qa/synthetic-live/manifest.json` records what intake must do with each file and the reviewer decisions per client.

**How to run.** `go test ./platform -run TestSyntheticLive` checks every manifest expectation, a Client-3
conversion (dates, sums, footer, grouped validation) and the template header row. The end-to-end run is
`qa/synthetic_live/run_pipeline.py BASE_URL qa/synthetic-live OUT` against a synthetic-only instance with TEST MODE
checkout and the pinned Chromium PDF engine (`RECORDS_PDF_ENGINE=chromium`, `RECORDS_CHROMIUM_PATH`,
`RECORDS_CHROMIUM_SHA256`); without the engine every register is reported "draft rendering blocked".
Build: branch head after merging the new upload limits (512 columns, 100,000 rows, 50 MB, now settings).

### Intake (45 uploads, all as the manifest expects)

| Client | Uploads | Accepted | Refused (reason) |
|---|---|---|---|
| Client-1 | 7 | 7 (incl. the 190-column register, header in row 4, and the 5,050-row attendance sheet) | — |
| Client-2 | 6 | 5 | 1 header-only sheet (`no_rows`) |
| Client-3 | 5 | 3 | 2 blank sheets (`no_header`) |
| Client-4 | 4 | 4 (blank shared-string cells read as blank; header below a title block and a blank row; legend block above a tracker) | — |
| Client-5 | 6 | 2 (header in row 8 under a 7-row title block) | 2 scans (`ocr_unavailable`: no OCR provider configured), 2 two-row summary sheets (`no_rows`; the sheet with a leading space is found) |
| Client-6 | 11 | 7 (rosters with header in row 6, 140-column export) | 2 password-protected workbooks (`unsupported_file`, PG-L07 message still generic), 2 scans (`ocr_unavailable`) |
| Client-7 | 6 | 4 (247-column CSV exports) | 1 header-only CSV (`no_rows`), 1 513-column CSV over the 512-column setting (`invalid_upload`) |

Against the first live run: the column, row and size refusals (PG-L02), header-row misses (PG-L01), sheet names
with spaces (PG-L03), printer-settings and blank shared-string refusals are gone. With no sheet chosen, a workbook
whose largest sheet is a leave sheet stages that sheet rather than the payroll sheet (PG-L11).

### Mapping, conversion and templates

| Client | File | Header row | Columns | Proposed / by source | Reviewer decisions | Conversion |
|---|---|---|---|---|---|---|
| Client-1 | December register | 1 | 80 | 39 (canonical 13, records dictionary 18, curated 5, owner dictionary 3) | 13 (10 allowances summed into other allowance, NETGROSSTOTAL → gross, VPF unused, PAY_DAYS → days payable) | 40 employees; 2 sums (arrears, other allowance) |
| Client-1 | November register (2 title rows) | 3 | 63 | 39 from the template | same | 40 employees |
| Client-1 | April register (190 columns, 3 title rows) | 4 | 190 | 39 from the template | same | 40 employees |
| Client-1 | December register + attendance (intake batch, two files merged) | — | — | — | days 1–31 mapped; CL/SL/PL → L and OD → P by lookup (PG-L13) | 40 employees, 2 files, 1,240 attendance cells: P 797, WO 168, L 147, A 45, H 42, HD 41 |
| Client-2 | Payroll Sep / Oct | 1 | 35 | 25 / 26 from the template | 6 (Site → location, Location unused, VPF unused, 3 allowances summed) | 90 + 90 employees |
| Client-3 | Register Sep / Oct | 1 | 47 | 33 / 35 from the template | 6 (Deductions → total deductions, month columns replaced by a default, DD/MM/YYYY date transform on DOJ/DOB, 3 allowances summed) | 60 + 60 employees; TOTAL footer row left out |
| Client-4 | Register (title block + blank row) | 4 | 21 | 19 | 7 (paid days, payment date with a date transform, skill, payment mode with a lookup "Bank" → bank_transfer, reimbursement unused, 2 allowances summed) | 50 employees |
| Client-5 | Crew wages | 8 | 11 | 5 | 8 | **refused**: no total-deductions column (the sheet has PF and net payable only), PG-L12 |
| Client-6, Client-7 | rosters, masters, leave exports | — | — | — | — | not converted: no wage register in these packs (as in the real files; the salary file is the password-protected one) |

Defect found and fixed here: a mapping template remembered header row 1 from December and forced it on November and
April, whose headers are in rows 3 and 4, so nothing matched. The remembered row is now used only while it still
carries the template's columns; otherwise the row carrying most of them is taken (commit `25a8065`,
`TestSyntheticLiveTemplateFollowsTitleRows`). Template drift still reports columns the template leaves unmapped as
"new in file" (149 on the April register; PG-L06 open).

### Validation (grouped)

Findings before → after grouping (rule, location and period), per tier; validation takes ≤ 0.1 s per tier.

| Dataset | Free | Basic | Premium | Platinum |
|---|---|---|---|---|
| Client-1 Dec | 230 → 45 | 445 → 75 | 549 → 105 | 616 → 115 |
| Client-1 Dec with attendance merged | 234 → 51 | 449 → 81 | 614 → 135 | 681 → 145 |
| Client-1 Apr (190 columns) | 232 → 47 | 447 → 77 | 546 → 114 | 546 → 114 |
| Client-2 Sep | 594 → 72 | 1,289 → 136 | 1,387 → 147 | 1,387 → 147 |
| Client-3 Sep | 320 → 40 | 520 → 72 | 622 → 109 | 622 → 109 |
| Client-4 Oct | 410 → 26 | 770 → 50 | 782 → 62 | 782 → 62 |

Largest families (Premium, before grouping): identity/master (UAN, PAN, bank, mobile absent in these layouts),
register completeness, wages payment (payment date), minimum wages (MW category unmapped where no skill column),
attendance (daily attendance missing — it disappears when the attendance file is merged). No crash, no run block.

### Bundles and output check

All bundles finished `partial`; the failed items are the registers blocked by validation rules (payment date, daily
attendance, MW category, ESIC IP) — decided before rendering, so a run takes 40–100 s instead of failing item by
item. Every rendered register was opened (openpyxl): employee codes found in the outputs are all dataset codes (0
unknown), and they cover every employee of the dataset except where a location's registers were all blocked.

| Dataset | Registers | Rendered | Blocked/failed | Time | Employees in outputs / dataset |
|---|---|---|---|---|---|
| Client-1 Dec | 48 | 15 | 33 | 41 s | 40 / 40 |
| Client-1 Dec with attendance | 48 | 21 | 27 | 51 s | 40 / 40 |
| Client-1 Nov | 122 | 34 | 88 | 74 s | 40 / 40 |
| Client-1 Apr | 89 | 22 | 67 | 57 s | 40 / 40 |
| Client-2 Sep / Oct | 94 | 23 | 71 | 47–53 s | 90 / 90 |
| Client-3 Sep / Oct | 110 | 27 | 83 | 53 s | 34 / 60 (two locations fully blocked) |
| Client-4 Oct (payment date, skill and mode supplied) | 65 | 53 | 12 (daily attendance) | 102 s | 50 / 50 |

### Returns

| Dataset | EPF ECR | ESI | PT (monthly) | `qa/verify_ecr.py` |
|---|---|---|---|---|
| Client-1 | generated; every line withheld "no UAN" (the register layout has no UAN column) | generated | generated (3) | no ECR lines to check |
| Client-2 | generated; every line withheld "days payable not supplied" (no paid-days column) | generated | generated (3) | no ECR lines to check |
| Client-3 | generated (4 locations) | generated | generated (1); half-yearly state PT return: format not supported | **41 PASS, 0 FAIL** (each month) |
| Client-4 | generated (2 locations) | generated | generated (1) | **21 PASS, 0 FAIL** |

The PT 500 of the live run (PG-L10) did not recur. Labour welfare fund files were generated for Client-1 December.

### Defects from the synthetic run

Fixed: template header row (commit `25a8065`). Logged: PG-L11 (auto-picked sheet), PG-L12 (total deductions
required when a register has none), PG-L13 (leave and on-duty attendance codes). Still open from the live run:
PG-L06 (template drift), PG-L07 (password-protected message). Not covered by the pack: files over 100,000 rows or
50 MB (too large to commit; the generator can be extended locally), OCR of the scans (no provider configured).

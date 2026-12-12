# Records — Abstracts & Notices pack  v1.0 (2026-10-18)
Karma Management Global Consulting Solutions · free add-on with the one-year Records subscription. Not legal advice; no legal sign-off is claimed.

## 1. What is in this folder
- **MASTER_TEMPLATE.xlsx** — the fill-in workbook: Establishments (one row per location), Wage_Rates, Rest_Days, Comp_Holidays, Shifts, Workers, Fines, ICC, Holidays, Holiday_Calendar_2026, MailMerge_Data (auto), Lists, Instructions.
- **Blank_Pack/** — every notice / abstract in every available language, ready to print and fill by hand (DOCX + PDF; A3 poster PDFs for wall abstracts). Folder order: Old_Laws | Labour_Codes → jurisdiction → Act → language.
- **MailMerge_Templates/** — the same notices as Word mail-merge templates (MERGEFIELDs named as the MailMerge_Data columns).
- **Sample_Output/** — a complete generated set for four FICTITIOUS sample locations (SAMPLE_MASTER.xlsx + GENERATION_REPORT.csv) — for demonstration only; rates and authority details are illustrative.
- **tools/** — the build pipeline (python): content, renderer, master template, generator, QA, catalogue, docs, build_all.
- **INDEX.xlsx** — file index, applicability rules, mail-merge field list, catalogue, status legend, QA summary, gaps.
- **CATALOG.csv** — research + production catalogue; column in_production_pack drives the build.
- **NOTICE_CROSSWALK.csv** — every notice row of the research COVERAGE_MATRIX (and display forms in FORMS_INDEX) classified: display item in pack / display item not in pack (reason) / filing-intimation notice / instrument row.
- **QA_REPORT.csv / QA/** — render check of every file (page-1 PNG of every PDF in QA/page1_png).
- **SHA256SUMS.txt, Records_Abstracts_Notices_v1.0.zip** — checksums and the zipped pack.

## 2. Coverage (this version)
- Items: 39 · language versions: 86 · Blank_Pack PDFs: 115 (incl. 32 A3 posters) · mail-merge templates: 86
- By jurisdiction: All India 20, Andhra Pradesh 7, Central 26, Gujarat 2, Karnataka 7, Ladakh 1, Maharashtra 8, Mizoram 1, Rajasthan 3, Tamil Nadu 6, Telangana 1, Uttar Pradesh 4
- By language: Bengali 2, English 38, Gujarati 2, Hindi 17, Kannada 5, Malayalam 2, Marathi 6, Odia 2, Punjabi 2, Tamil 5, Telugu 5
- By text status: Unofficial translation – verify 30; Karma format of prescribed particulars 18; Karma format of prescribed particulars; Unofficial translation – verify 13; Official text (form structure) 10; Official text (from gazette scan; verify against gazette) 3; Official text 2; Karma format of prescribed particulars; summary prepared by Karma (not an official abstract) 1; Unofficial translation – verify; summary prepared by Karma (not an official abstract) 1; Draft rules – not in force; Official text (from gazette scan; verify against gazette) 1; Draft rules – not in force; Unofficial translation – verify 1; Official text (from gazette scan; verify against gazette); Karma format of prescribed particulars 1; Draft rules – not in force; Official text (form structure) 1; Official text (verbatim extracts) 1

## 3. Text status (footer of every page)
Each page footer shows: source and rule/form · applicable period · language · text status · pack version/date · item ID.
- **Official text** — verbatim text of the official source (text layer)
- **Official text (form structure)** — official form layout / headings; content is filled per establishment
- **Official text (from gazette scan; verify against gazette)** — OCR of the official gazette scan; numerals and clause labels corrected against the parallel English text
- **Official text (verbatim extracts)** — verbatim extracts of the Code and rules selected to meet a word-count rule (UP r.63)
- **Karma format of prescribed particulars** — the rule prescribes the particulars but no wording/form; layout is Karma's
- **Unofficial translation – verify** — Karma translation; must be verified before display; not an official text
- **summary prepared by Karma (not an official abstract)** — plain-language summary of the Act; used where no official abstract exists
- **Draft rules – not in force** — notice under rules published in draft only

## 4. Route A — generate with the script (recommended)
1. Fill MASTER_TEMPLATE.xlsx (row 3 onwards; row 2 explains each column). Blank cells print as blank lines — never as placeholder text.
2. Run:  `python3 tools/generate.py filled --master MASTER_TEMPLATE.xlsx --out Output/`  (add `--a3` for A3 posters).
3. Output/<est_id>/ contains every applicable notice for that location as DOCX + PDF, numbered in display order, plus GENERATION_REPORT.csv (why each notice applies, which fields were left blank, gaps).
Requirements: Python 3.10+, python-docx, openpyxl, Pillow, LibreOffice (soffice) and poppler-utils; Noto Sans Indic fonts (fonts-noto-core).
Rebuild the whole pack:  `python3 tools/build_all.py`  (reads CATALOG.csv, rebuilds the template, blank pack, merge templates, sample output, QA, index, checksums and ZIP).

## 5. Route B — Excel + Word only (no script)
1. Fill MASTER_TEMPLATE.xlsx in Excel 2019 / Microsoft 365 and SAVE (MailMerge_Data recalculates: one flat row per establishment; uses TEXTJOIN and AGGREGATE).
2. Open the required template in MailMerge_Templates/ (pick by item and language — see INDEX.xlsx › Applicability_Rules and Pack_Index).
3. Word › Mailings › Select Recipients › Use an Existing List › MASTER_TEMPLATE.xlsx › sheet MailMerge_Data$.
4. Edit Recipient List › Filter est_id "is not blank" (or tick the locations wanted) › Finish & Merge › Edit Individual Documents › save as DOCX/PDF and print.
Table rows are fixed fields (e.g. wage_rates_1_category … wage_rates_6_total_month; holidays_1_date … holidays_26_type). If a location has more rows than a template holds, use Route A.
If holidays_source = "Karma calendar 2026 (state)" and the Holidays sheet has no rows for that location, MailMerge_Data takes the state list from Holiday_Calendar_2026.

## 6. Which notices apply (generator rules)
- **Every establishment**: Code on Wages s.50(2) notice (English + Hindi; regional version for the state language), holiday list notice
- **Appropriate Government = Central**: Wages (C) Rules r.6 rest-day notice; r.15 fines notice (only if Fines rows); OSH (C) Rules Form XII, r.73 display notice, r.67/68 holiday notice; SS (C) Rules r.53(4) authorised-officer notice; Form XIV maternity abstract (women employed); Model Standing Orders notice (300+ workers); old-law notices only if include_old_law = Yes
- **10 or more employees**: POSH Act s.19(b) notice
- **Maharashtra**: S&E Form M; Form N if shift working; draft OSH notices only if opted in
- **Tamil Nadu**: S&E r.16(4)(a) notice; draft OSH notices only if opted in
- **Andhra Pradesh (state sphere)**: OSH (AP) r.32(4) display notice, Form VII, r.25(1)(a) weekly holiday notice; SS (AP) Form XII if women employed
- **Uttar Pradesh (state sphere)**: OSH (UP) r.63(1) abstract (Hindi + English) and r.63(4) entrance sign board
- **Rajasthan / Gujarat / Ladakh / Mizoram (state sphere)**: state OSH rules display / periods-of-work forms
- **Karnataka**: S&E Form P (English; Kannada text not in the rules copy read); draft OSH notices only if opted in
- **Gujarat**: S&E Form K (English; Gujarati text not in the English Gazette part)
- **Telangana**: S&E Form XXIV (English; Telugu text not in the English rules)

## 7. Display and printing
- Print A4 notices at 100 %; wall abstracts (posters) also come as A3 PDFs. Display at a conspicuous place / main entrance and in the languages the rule requires (see footer and INDEX).
- Keep the notices clean and legible and replace them whenever any particular (rates, hours, inspector, holidays) changes.
- Before display: verify unofficial translations, wage rates, holiday dates and authority details against the current notifications.

## 8. QA performed
- Every PDF rendered (page 1 → PNG in QA/page1_png); checked for embedded Indic fonts, no fallback fonts, no placeholder text ({{ }}, «», None), version stamp and status footer present, watermark present, non-empty page.
- Every DOCX checked for placeholder braces, footer stamp and watermark; mail-merge templates checked for MERGEFIELDs and rendered once for QA.
- Official text verified against the source text layer (verbatim check, see QA_REPORT.csv rows "VERBATIM").
- Result: 503 checks, 503 PASS, 0 FAIL (see QA_REPORT.csv)

## 9. Known gaps and limitations
- Code on Wages / OSH Code: no official abstract text is prescribed in the Central rules — the s.50(2) notice uses the mandated particulars plus a Karma summary (labelled in the footer).
- Old-law abstracts not retrieved as official text: MW Act/Rules abstract, Payment of Wages s.25 abstract, Maternity Benefit s.19 abstract, Gratuity Form U, CLRA r.79 / ISMW r.54 approved forms, Factories Act s.108, Child Labour s.12, BOCW.
- Equal Remuneration Rules 1976 Form D: a register (substituted in 2017 by Form B of the Ease of Compliance Rules) — no display item exists.
- No official Kannada, Tamil or Telugu texts located; regional versions are unofficial translations (footer: "Unofficial translation – verify"). Official Marathi only in the MH 2026 gazettes; official Hindi in the Central gazettes (OCR).
- Karnataka, Tamil Nadu and Maharashtra OSH notices are under DRAFT rules (not in force) — excluded by default from generated output (include_draft_rule_notices = Yes to print).
- TN Form S official layout not retrieved; TN notice uses the r.16(4)(a) particulars. KA Form P is the English form in the 1963 rules; the Kannada text was not in that copy.
- AP Form XII (maternity abstract): official English only; Telugu not published in the source. UP r.63 abstract Hindi: Central rules Hindi text from the Gazette scan (rules 44–46, 48–50, 52–53, 56–58); Hindi text of Code ss.18/23/24 not yet sourced.
- Further states with final OSH rules now covered by their notice-of-periods-of-work / display forms: Rajasthan (Forms 15, 21), Gujarat (Form 12), Ladakh (Form 15), Mizoram (Form XI) — English only. UP Form 13 (day-wise landscape layout) pending. Display forms under DRAFT rules (Chandigarh, DNH&DD, Kerala, Lakshadweep, MP, Nagaland, Odisha, Punjab, Tripura, Uttarakhand) are listed in NOTICE_CROSSWALK.csv, not built.
- Other states (no state item yet): state-specific notices (S&E / state Labour Code rules) not yet in the pack; the generator prints central / all-India notices and lists the gap in GENERATION_REPORT.csv.
- Holiday lists: the Holiday_Calendar_2026 sheet is Karma's compliance calendar — verify against each state's 2026 notification.
- Hosts blocked from the research box (official sites; archive.org mirrors used where available): Karnataka govt domains, labour.ap.gov.in, labour.gujarat.gov.in, lc.kerala.gov.in, wblc.gov.in, labdirodisha, labour.bihar.gov.in, labour.delhi.gov.in, uplabour.gov.in, hrylabour.gov.in, pblabour.gov.in, clc.gov.in, shramsuvidha.gov.in, tngazette, egazette.maharashtra.gov.in, dgms.gov.in.

## 10. Version
Records Abstracts & Notices v1.0, built 2026-10-18. Change the version in tools/render_prod.py (VERSION, VDATE) and run tools/build_all.py to re-issue.

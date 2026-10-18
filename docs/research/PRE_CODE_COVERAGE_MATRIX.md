# Pre-code coverage matrix (28 states + 8 UTs × acts)

Prepared 18 October 2026. The detail is in `PRE_CODE_COVERAGE_MATRIX.csv`, which has 468 rows (36 jurisdictions × 13 act codes). This page summarises it. It is intended for wage periods **before 21 Nov 2025**. It is also intended for state-sphere periods after that date until each state's final code rules, because old rules continue to the extent they are consistent with the Codes (see `LABOUR_CODES_STATUS.md` §4–5).

## How to read it

- `corpus_coverage` is computed **mechanically** from file names under `formats/source/**` (431 files). It is **not** a review of contents. Folder aliases used: `Chhatisgarh`→Chhattisgarh, `Orissa`→Odisha, `New Delhi`→Delhi.
- Act classification of corpus files is heuristic. The rules are:
  - "Equal Remuneration" → `er`.
  - "Maternity" → `mb`.
  - "ACCIDENT BOOK" → `esi_accident_book`.
  - All other files in the `CLRA/` folder → `clra`. The exception is TN Form 15 leave-with-wages, which goes to `factories`.
  - Files in the `S & E/` folder → `se` for leave, ID, Delhi Form H, Karnataka Form F/H, Maharashtra Form O and Part I/II, and TN Form Q. Everything else → `mw`.
  - Files in `Factory Format/` → Maharashtra `factories`, because the file names carry "Mah"/"Pune".
  - Files in `BOCW/` → generic `bocw`. No state can be identified, so these are `generic_only` everywhere.
- **Observation (inference):** most files in the owner's "S & E" folders (Form I fines, II deductions, IV overtime, V muster roll, X wages, XI wage slip) follow the **Minimum Wages Rules** numbering pattern, not S&E Act numbering. Genuine S&E registers in the corpus are mostly leave/ID formats, Delhi Form H (Rule 14), Karnataka Forms F/H, Maharashtra Form O and Muster-roll-cum-wages Part I/II, and TN Form Q/R. Karnataka "Form T" and Gujarat "Forms A–D" look like state combined/ease-of-compliance registers. Their legal basis is unresolved.
- `prescribed_forms_reference` gives the central or pattern reference. Per-state prescribed numbers were **not** researched this session beyond what the corpus names show. These references are `unresolved` except where marked, so they are leads and not verified facts.
- PT and LWF applicability per state is `unresolved`, except that Haryana and Delhi have no PT (corroborated_secondary).

## Grid

Key: `Y (n)` = n owner files present; `g` = only a generic, state-unspecified set exists (BOCW); `-` = no owner format; `n/a` = not applicable (no PT levy).

| State/UT | se | clra | factories | bocw | mw | pow | er | mb | pg | bonus | pt | lwf | esi_accident_book |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| Andhra Pradesh | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Arunachal Pradesh | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Assam | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Bihar | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Chhattisgarh | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Goa | - | Y (9) | - | g | - | - | Y (1) | Y (1) | - | - | - | - | Y (1) |
| Gujarat | Y (1) | Y (7) | - | g | Y (4) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Haryana | Y (1) | Y (10) | - | g | Y (7) | - | Y (2) | Y (2) | - | - | n/a | - | Y (1) |
| Himachal Pradesh | - | Y (10) | - | g | - | - | Y (1) | Y (1) | - | - | - | - | Y (1) |
| Jharkhand | - | Y (10) | - | g | - | - | Y (1) | Y (1) | - | - | - | - | Y (1) |
| Karnataka | Y (3) | Y (11) | - | g | Y (7) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Kerala | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Madhya Pradesh | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Maharashtra | Y (5) | Y (9) | Y (6) | g | - | - | Y (3) | Y (3) | - | - | - | - | Y (1) |
| Manipur | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Meghalaya | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Mizoram | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Nagaland | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Odisha | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Punjab | - | Y (10) | - | g | - | - | Y (1) | Y (1) | - | - | - | - | Y (1) |
| Rajasthan | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Sikkim | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Tamil Nadu | Y (1) | Y (10) | Y (1) | g | Y (5) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Telangana | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Tripura | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Uttar Pradesh | Y (1) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | - | - | Y (1) |
| Uttarakhand | - | - | - | g | - | - | - | - | - | - | - | - | - |
| West Bengal | - | Y (10) | - | g | - | - | Y (1) | Y (1) | - | - | - | - | Y (1) |
| Andaman and Nicobar Islands (UT) | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Chandigarh (UT) | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Dadra and Nagar Haveli and Daman and Diu (UT) | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Delhi (UT) | Y (2) | Y (10) | - | g | Y (6) | - | Y (2) | Y (2) | - | - | n/a | - | Y (1) |
| Jammu and Kashmir (UT) | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Ladakh (UT) | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Lakshadweep (UT) | - | - | - | g | - | - | - | - | - | - | - | - | - |
| Puducherry (UT) | - | - | - | g | - | - | - | - | - | - | - | - | - |

Cells: {'present': 117, 'none': 315, 'generic_only': 36}; generic (no state) files: {'er': 1, 'bocw': 6, 'mb': 1}

## What "pan-India" still needs

1. **Whole jurisdictions with no owner formats at all: 15.** These are Arunachal Pradesh, Manipur, Meghalaya, Mizoram, Nagaland, Sikkim, Tripura, Uttarakhand, Andaman & Nicobar, Chandigarh, DNH&DD, Jammu & Kashmir, Ladakh, Lakshadweep and Puducherry.
2. **Act-level gaps everywhere:**
   - Payment of Wages (separate PoW registers, where a state prescribes them).
   - Payment of Bonus (Forms A/B/C/D, central rules, so one set would cover every state).
   - Payment of Gratuity (no register; notices/nominations only).
   - PT and LWF returns/registers.
   - Factories in every state except Maharashtra (TN has only a leave form).
   - State-specific BOCW sets.
3. **Partial states:**
   - Goa, Himachal Pradesh, Jharkhand, Punjab and West Bengal have the CLRA set plus MB/ER/accident book, but **no S&E or MW set**.
   - Maharashtra has no separate MW-pattern registers in the S&E folder. It uses Muster-roll-cum-wages Part I/II, which needs confirming as satisfying MW/PoW.
   - Gujarat CLRA uses combined Forms A–D (employees, wages, deductions, attendance) plus XIV, XV and XIX. Whether Form C also covers fines, advances and overtime is unresolved.
4. **ER Form D and the ESI accident book** are effectively single central formats copied into every folder. They could be catalogued once, with state = "Central".
5. **Verification debt:** every `present` cell needs a content review against the state rule, because file names are not proof of the correct form edition.

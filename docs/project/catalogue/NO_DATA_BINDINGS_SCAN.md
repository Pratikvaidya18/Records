# Formats the bundle would refuse for want of data bindings (FLX-01 scan, 14 Dec 2026)

Bihar's Code on Wages Form IV was refused on staging 2bcae11 (Flexability bundle bdl_1e687f1796db088d773f62f7) with
"Draft rendering blocked: 1 named fields or constraints need repair": its Karma pack sheet had lost its column table, so the
catalogue entry had one column bound to the serial number and govNoDataBindings refused it (NO_DATA_BINDINGS). It is rebuilt from the
official Gazette form by tools/catalogue/bihar_form_iv.py.

The same scan over the whole library (713 formats) found 29 more entries with no column or header field that reads employee or wage data, that are not
establishment-level or hand-entry registers. None of them is applicable for any state, period (Oct 2025 to Jun 2027) or establishment type under
the current rules, so no bundle can reach them, and TestNoApplicableFormatIsRefusedForWantOfDataBindings fails if one ever becomes applicable.
They are left as they are because their column tables cannot be rebuilt without inventing statutory content: the source is a draft or an
unverified Karma sheet whose headings are OCR placeholders (Column1, Column2 ...), or the sheet carries the columns of a different form. Each needs the
official text of the form before it can be bound; until then the Central form stays in use.

| State | Form | Title | State rules class | Source status |
|---|---|---|---|---|
| Andaman and Nicobar Islands | Form III | Register Of Establishment | draft | DRAFT rules (3rd-party copy, OCR) - not in force |
| Arunachal Pradesh | Form X | Register Of Accident And Dangerous Occurences | unknown | Karma format - not yet verified vs official |
| Arunachal Pradesh | Form XI | Register Of Leaves With Wages | unknown | Karma format - not yet verified vs official |
| Arunachal Pradesh | Form XXXIII | Register Of Women Employees | unknown | Karma format - not yet verified vs official |
| Assam | Form VI | Register Of Trade Unions | draft | DRAFT rules (3rd-party copy, OCR) - not in force |
| Central | Form XII | Register Of Contractors | n/a | Official source verified |
| Chhattisgarh | Form 26 | Homeworker'S Employment Register | unknown | Karma format - not yet verified vs official |
| Chhattisgarh | Form VI | Register Of Trade Unions | unknown | Karma format - not yet verified vs official |
| Goa | Form XI | Register Of Wages, Overtime And Deductions.= | draft | DRAFT rules (3rd-party copy, OCR) - not in force |
| Haryana | Form 19 | Register Of Agreements | draft | Karma format - not yet verified vs official |
| Jammu and Kashmir | Form XXXIV | Register Of Agreements | draft | Karma format - not yet verified vs official |
| Jharkhand | Form VIII | Register Of Workers Employed In An Establishment, Wages, Ove | unknown | Karma format - not yet verified vs official |
| Jharkhand | Form X | Register For Accidents And Dangerous Occurrences | unknown | Karma format - not yet verified vs official |
| Kerala | Form VIII | Register Of Gratuity | draft | DRAFT rules - not in force |
| Kerala | Form XXXIV | Compounding Or Composition Register | draft | Karma format - not yet verified vs official |
| Kerala | Form XXXVIII | Register Of Cess | draft | Karma format - not yet verified vs official |
| Ladakh | Form 19 | Leave With Wages Register | final | Karma format - not yet verified vs official |
| Lakshadweep | Form 31 | Register Of Journey Allowance | draft | DRAFT rules (archive mirror) - not in force |
| Odisha | Form IX | Attendance Register Cum Muster Roll | draft | DRAFT rules (3rd-party gazette copy) - not in force |
| Odisha | Form XXII | Attendance Register Cum Muster Roll | draft | Karma format - not yet verified vs official |
| Odisha | Form XXIII | Register For Wages, Overtime And Deductions | draft | Karma format - not yet verified vs official |
| Puducherry | Form IX-A | Attendance Register-Cum-Muster Roll | draft | DRAFT rules (3rd-party copy, OCR) - not in force |
| Puducherry | Form XXII | Attendance Register Cum Muster Roll | unknown | Karma format - not yet verified vs official |
| Puducherry | Form XXIII | Register For Wages, Overtime And Deductions | unknown | Karma format - not yet verified vs official |
| Telangana | Form II | Register For Certified Standing Orders | unknown | Karma format - not yet verified vs official |
| Telangana | Form IV | Register Of Beneficiaries | unknown | Karma format - not yet verified vs official |
| Telangana | Form VIII | Form Viii (A) -Attendance Register Cum Muster Roll | unknown | Karma format - not yet verified vs official |
| Telangana | Form VIII | Form Viii (C) - Log-Book For Home Workers Of Beedi& Cigar | unknown | Karma format - not yet verified vs official |
| Uttarakhand | Form 11 | Overtime Register | draft | Karma format - not yet verified vs official |

Separately, the statutory renderer refuses one format on layout alone: the Odisha Code on Wages Form IX draft (101 columns, 2586 pt needed against 1135 pt).

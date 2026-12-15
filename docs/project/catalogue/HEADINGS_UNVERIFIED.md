# Formats refused for want of verified column headings (retest df68447, 15-16 Dec 2026)

These library formats print placeholder ("Column3") or OCR-garbled headings on the Karma pack sheet, and the official Gazette or rules text of the form has not been read. Records refuses them (not_applicable with the reason; the renderer blocks HEADINGS_NOT_VERIFIED) instead of printing invented or garbled headings. Each needs the official text of the form before it can be rebuilt (tools/catalogue/retest_headings.py is the pattern).

Where a state's final-rules sheet is refused, the Central Code form of the same register takes its place with the Central fallback reason (compliance.Resolve, refusedFinalKinds). Where the state's own other sheet already serves the register (Bihar and Ladakh Wages Form I vs Form IV; AP VIII vs AP Forms VIII/IX) nothing is lost.

| State | Act | Form | Title | Columns |
|---|---|---|---|---|
| Andaman and Nicobar Islands | code_oshwc | Form VIII | EMPLOYEE REGISTER | 21 |
| Andhra Pradesh | code_oshwc | Form VIII | Register of Workers employed in an establishment, Wages, Overtime, Fin | 10 |
| Andhra Pradesh | code_oshwc | Form X | Register of Accidents and Dangerous Occurrences | 15 |
| Andhra Pradesh | code_oshwc | Form XI | Register for Leave with Wages | 15 |
| Arunachal Pradesh | code_oshwc | Form VIII | Register of Workmen Employed | 15 |
| Arunachal Pradesh | code_wages | Form I | Register of wages | 10 |
| Bihar | code_oshwc | Form XXVIII | Health Register | 2 |
| Bihar | code_ss | Form III | Register of Proceedings | 26 |
| Bihar | code_wages | Form I | Register of Wages, Overtime, Fine, Deduction for damage and loss | 10 |
| Chhattisgarh | code_oshwc | Form 10 | Register of Workers employed in an Establishment, Wages, Overtime, Fin | 10 |
| Chhattisgarh | code_oshwc | Form 13 | Register for Leave with Wages | 15 |
| Chhattisgarh | code_oshwc | Form 26 | Homeworker's Employment Register | 5 |
| Haryana | code_oshwc | Form 8 | Register of Workers Employed in an establishment, Wages, Overtime, FIn | 10 |
| Haryana | code_wages | Form I | Register of Wages, Overtime, Fine, Deduction for damage and loss | 10 |
| Himachal Pradesh | code_ss | Form XVIII | Form XVIII A -Register of Employees, Attendance cum Muster Roll | 10 |
| Himachal Pradesh | code_wages | Form I | Register of Wages, Overtime, fine and Deduction for damage and loss | 10 |
| Jharkhand | code_oshwc | Form XI | Register for Leave with Wages | 15 |
| Jharkhand | code_wages | Form I | Register of Attendance, Wages, Overtime, Fine, Deduction | 10 |
| Kerala | code_oshwc | Form V | Health Register | 34 |
| Ladakh | code_wages | Form I | Register of Wages, Overtime, Fine, Deduction for damage and loss | 10 |
| Meghalaya | code_wages | Form IV | Register of Wages, Overtime, Fine, Deduction for damage and Loss | 10 |
| New Delhi | code_wages | Form I | Register of Wages, Overtime, FIne, Deduction for damage and Loss | 16 |
| Odisha | code_wages | Form I | Register of Wages, Overtime, Fine, Deduction for damage and loss | 10 |
| Puducherry | code_oshwc | Form IX | Register of Employees employed in an establishment, Wages, Overtime, F | 10 |
| Puducherry | code_oshwc | Form XII | REGISTER FOR LEAVE WITH WAGES | 1 |
| Puducherry | code_oshwc | Form XXV | Health Register | 14 |
| Rajasthan | code_oshwc | Form 33 | Register of Home-workers | 30 |
| Sikkim | code_oshwc | Form 8 | Register of Workers employed in an establishment, wages, overtime, fin | 10 |
| Telangana | code_oshwc | Form XI | Register for Leave with Wages | 15 |
| Telangana | code_ss | Form XXXXII | Register of Women Employees | 5 |
| Telangana | code_wages | Form I | Register of Wages, Overtime, Fine, Deduction for damage of loss | 10 |
| Uttarakhand | code_oshwc | Form 11 | Overtime Register | 8 |

32 formats. Restored from the Gazette instead: Jharkhand OSH&WC Form VIII, Kerala OSH&WC Form XXXIV, Kerala SS Form XXXVIII, A&N OSH&WC Form III, Central ISMW Form XII. Uttarakhand IR Form G: its only damaged heading was 'Serial No.' printed back to front, restored by tools/catalogue/retest_followup.py. 'Sl. No.' read back from the rotated pack heading on 5 sheets (AR OSH III, CG OSH 5, HR SS 19, BR and HR Wages IV).

# State Labour Code rules: status read in the Gazette (9 Dec 2026)

`code_rules.final` decides whether a state's own Code formats replace the
Central ones (compliance/resolve.go, decision D-015). The entries below were
read in the official Gazette text and are recorded with provenance
`official_verified`. They override the Karma pack's file-name status for that
state and Code. Everything else stays as the pack states it
(`owner_supplied_unverified`).

| State | Code | Final rules | Notification / Gazette | In force | sha256 of the copy read |
|---|---|---|---|---|---|
| Gujarat | Wages | Code on Wages (Gujarat) Rules, 2021 | KHR/2021/128/LVD/10/2020/555709/M(2), 5 Oct 2021, Gazette Ex. Part I-L | from the Code's commencement, r.1(3): 21-11-2025 | 57d4d4123d5107c4906c8e10ca9fa5fca08559236fc50d1c73b41ff47cfce416 (ifp.gujarat.gov.in Code_Wages_2.pdf) |
| Gujarat | IR | Industrial Relations (Gujarat) Rules, 2021 | KHR-2021-129-IDA-122020-539471-M(2), 5 Oct 2021 | r.1(3): 21-11-2025 | 7c1004a682c01052388b50b9bf8081a48f351f01657bd28b68f6f06edc8f955a (ifp.gujarat.gov.in Industrial_Relation_2.pdf) |
| Gujarat | SS | Code on Social Security (Gujarat) Rules, 2023 | GR/2023/158/PGA/172021/24659/M3, 30 Dec 2023, Gazette Ex. No. 306 Part IV-A | r.1(3): 21-11-2025 | a69e61d4e8f7b0e09613f3c64b59361ca41ba36cbba18f90f18f9474f302493d (Gazette scan) |
| Gujarat | OSH | Gujarat OSH&WC Rules, 2025 | GR/2025/76/FAC/142021/68396/M3, 6 Jun 2025, Gazette Ex. No. 87 Part IV-A | r.1(4): 21-11-2025 | d6967360a5e4f45f1921cf178a1080879e9b2dd81f53b1c7fb842b6ee373e8d3 (Gazette scan) |
| Maharashtra | Wages | Maharashtra Wage Rules, 2026 | COW-0126/C.R.09/Lab7, 5 Nov 2026, Gazette Ex. Part I-L No. 98 | on publication, r.1(3): 05-11-2026 | 356b60569b10ed0ed98270f0d63ac2d318369f95fa9e86097476ee7ac4c89e5f (Gazette, archive copy) |
| Maharashtra | IR | Maharashtra Industrial Relations Rules, 2026 | IRC-012026/C.R.06/LABOUR-2, 1 Dec 2026, Gazette Ex. Part I-L No. 103 | on publication: 01-12-2026 | 9ccbe07981aaba74490b5a53dec410b6e360eb1002cf012bad555e6c0f102247 (mahakamgar.maharashtra.gov.in Act_Rules2026.pdf) |
| Maharashtra | SS | Social Security (Maharashtra) Rules, 2026 | Miscellaneous-2026/C.R.03/LABOUR-11, 1 Dec 2026, same Gazette No. 103 | on publication: 01-12-2026 | same file |
| Delhi | Wages | Code on Wages (Delhi) Rules, 2026 | F. No. Lab./L013/1/2026-Legal/6172-6178, 20 Nov 2026, Delhi Gazette Ex. Part IV No. 348, e-Gazette SG-DL-E-03122026-278390 | on final publication, r.1(3): 03-12-2026 | 327d2dd2beee4d3f64ae422c16190a48973a557b3b1561b582f59a0ece450e48 (egazette.gov.in 278390.pdf) |

The copies read are kept outside the repo, on the build box at
`/workspace/records/catalogue-gaps-t34u/sources/state_rules/`.


## Other state Acts read in the Gazette (parameters, not Code rules)

| State | Act | Value | Notification / Gazette | In force | sha256 of the copy read |
|---|---|---|---|---|---|
| Karnataka | Karnataka Labour Welfare Fund Act, 1965, s.7A(2) | LWF contribution per employee per year: employee Rs 50, employer Rs 100 (Government Rs 50); params `lwf.employee_contribution` / `lwf.employer_contribution` [Karnataka] | Karnataka Labour Welfare Fund (Amendment) Act, 2024 (Karnataka Act No. 05 of 2025), Notification DPAL 60 SHASANA 2024 dt 10-01-2025, Karnataka Gazette Extra-ordinary Part IV-A No. 19 dt 10-01-2025 | s.1(2) "at once": 10-01-2025 | b7707e1a057b002b6bac9edf99e685877f718824ce74f5859d4295589ea01793 (klwb.karnataka.gov.in "Govt Gazette copy Lwf 50&100" PDF, scanned; read from the page images) |

Read for finding AI-T-02 (All-India sweep on staging 2bcae11, 14 Dec 2026). The
rates before 10-01-2025 (Rs 20 / Rs 40 / Rs 20, substituted by this Act) are
not recorded as parameters: their own effective date was not re-read, so a
contribution year that ends before 10-01-2025 stays blocked rather than
assumed. The copy read is kept on the build box at
`/workspace/records/allindia-sweep-fixes-20261214/sources/`.

## Not changed (still draft or unverified)
- Maharashtra OSH: draft (pack). Karnataka: draft under all four Codes.
- Tamil Nadu, Telangana, Haryana, West Bengal: draft status from trackers
  only. The Gazette has not been read, so the status stays disabled.
- Uttar Pradesh: the pack's OSH and SS dates are unchanged. Trackers say
  Wages and IR are final too, but the Gazette has not been read.

## What prints now
- **Gujarat SS:** Form XXXII (rule 82(1)(a)) is rebuilt from the Gazette
  (21 items) and replaces Central Form XXII from Nov 2025.
- **Maharashtra SS:** Form XX (rule 77(1)(a)(iv); the pack called it "X") is
  rebuilt from the Gazette and replaces Central Form XXII from Dec 2026.
- **Gujarat Wages:** the rules prescribe Forms I (wages, overtime, fines,
  deductions; rules 17 and 42(1)–(3)), IV (employee register, rule 42(3)) and
  V (wage slip, rule 43). All three are in the library, rebuilt from the
  English Gazette PDF, rules status final. From November 2025 they replace
  the Central wages set. The rules do not prescribe a separate
  attendance-cum-muster. Pratik decided on 11 Dec 2026 (E2E O-09) to include
  Form IX for Gujarat: `tools/catalogue/gujarat_form_ix.py` adds a Gujarat
  Form IX with the Central Form IX columns and layout and a note that the
  Gujarat Rules do not themselves prescribe it; Central Form IX is not
  selected beside it.
  The notification asks for a Gujarati version; that text was not in the
  English PDF, so the sheets stay English.
- **Maharashtra Wages:** the rules prescribe Forms I, IV, IX and V (rules
  40-41). Each carries the same items, order and numbering as the Central
  form, so `tools/catalogue/state_wage_sets.py` adds the four Maharashtra
  sheets over the Central layout with the state's titles and rule references
  (rules status final). From the first full month after 05-11-2026 (December
  2026) they replace the Central wages set. The pack's draft Form VII sheet
  stays unused.
- **Delhi Wages:** rules 50-51 prescribe Forms I, IV, IX, X (bonus register)
  and V. Forms I, IV, IX and V match the Central forms item by item and are
  added the same way; Form X is built from the Gazette columns (1-15 with
  9A). From January 2027 (the first full month after 03-12-2026) the Delhi
  set replaces the Central wages set. Sheets built this way are generated
  (PDF and XLSX), never filled from the Central pack workbook.
- **Gujarat IR and OSH, Maharashtra IR:** no state sheet in the
  library. The Central formats print, with the reason "final rules in force …
  but no state format in the library".
- A state sheet now replaces the Central set only when its rules status is
  final. Draft or held sheets never do, even after the final rules are in
  force.

## Gujarat Factories Act and Telangana CLRA registers (df35729)
They are old-law formats. The Gujarat OSH&WC Rules 2025 expressly supersede
the Gujarat Factories Rules 1963 and the CLRA (Gujarat) Rules 1972 from
21-11-2025. In Telangana, the CLRA Act 1970 is repealed by the OSH Code. For
a Nov 2026 wage period, Records therefore lists the Labour Code formats and
not the old-law ones. That is deliberate (D-015). Telangana's state Code
sheets are draft, so Central formats are used. Printing the old-law registers
again for periods after 20-11-2025 is a policy decision for Pratik. It is
not enabled.

## Rest-day and holiday pay (PAY-007)
- **Maharashtra (from 2026-11-05) and Delhi (from 2026-12-03):** r.6(4)
  proviso (iii) of each state's Code on Wages rules. A rest day that is worked
  (with a substituted rest day) is paid "at the overtime rate, which shall not
  be less than twice the normal rate(s) of wages". The same proviso names the
  monthly rate ÷ 26 for a six-day week. Read in the Gazette copies above
  (MH Gazette Ex. Part I-L No. 98, p.32-33; Delhi e-Gazette 278390, p.43).
  Parameter `wages.rest_day_work_multiplier` = 2, official_verified.
- **Other states and earlier periods:** the Central floor of 2 is an
  engineering default set by the owner. It has not been read in the Central
  rules or any other state's rules.
- **Holidays:** `wages.holiday_work_multiplier` = 2 is an engineering
  default. Each state's National and Festival Holidays law sets this pay and
  some allow ordinary wages plus a substituted holiday. No state text has
  been read for it yet.
- A company can set a higher figure in Company_Policy
  (`rest_day_pay_multiplier`, `holiday_pay_multiplier`). A lower company
  figure is ignored.

## Central: Code-era bonus and overtime parameters
Copies in the Records work folder `sources/central/` (not committed; public
Gazette PDFs). All entries are `official_verified` in
`backend/compliance/params.v1.json`, jurisdiction Central.

| Parameter | Value | From | Gazette text read | sha256 of copy |
|---|---|---|---|---|
| bonus.eligibility_salary_max | 21000 | 2025-11-21 | S.O. 4711(E), 25 Aug 2026, CG-DL-E-25082026-275747 (deemed from 21-11-2025) | 992562df47a37f8873aacea73807e1ed8364939de44f711c62f88168f3a1b15b |
| bonus.calc_ceiling | 7000 (or the Central Govt minimum wage, if higher) | 2025-11-21 | S.O. 4710(E), 25 Aug 2026, CG-DL-E-25082026-275741 | e5c782fc9dcef917b1c7017a9044301feb9a23272420fd103d7db003765643a1 |
| bonus.min_pct / min_amount / min_days_worked | 8.33% / ₹100 / 30 days | 2025-11-21 | Code on Wages 2019 s.26(1), Gazette Ex. Part II Sec. 1 No. 48, 8 Aug 2019 (egazette 210356) | 0819c6b8942ce380ecd9c2bc31daf6c0d441034cde020fb499c57dfcbab451bd |
| bonus.max_pct | 20% | 2025-11-21 | Code on Wages s.26(3), (5) | as above |
| bonus.payment_months | 8 | 2025-11-21 | Code on Wages s.39(1) | as above |
| ot.quarterly_max | 144 h | 2026-05-08 | OSH&WC (Central) Rules 2026 r.69(4) proviso, G.S.R. 345(E), CG-DL-E-09052026-272379, p.192 | e70b1398caedc1f28f0e135bbed9fd942d5435669eeffdef04ef2050b3665fae |
| ot.code_daily_divisor | 26 | 2026-05-08 | same rules, r.69(3): daily wages = 1/26 of monthly wages | as above |
| ot.code_fraction_rounding | 30 min step | 2026-05-08 | same rules, r.69(2): 15-30 min = 30 min; over 30 min = 1 h | as above |

Notes:
- These are Central rules. For state-sphere establishments without their own
  final figure, Records uses them as interim practice (D-015), and the OT
  1/26 check reports a warning, not an error.
- Gujarat OSH&WC Rules 2025 r.25(B)(4): 125 h a quarter for building and
  construction work only. Not encoded (no sector split in the parameter).
- Maharashtra and Delhi Wage Rules r.3(2) also use 26 (daily rate × 26 =
  monthly rate). The minimum-wage divisor stays the Central engineering
  default of 26, which is the same figure.
- S.O. 4710 names the Central Government's minimum wage; Code s.26(2) says
  the appropriate Government's. BON-007 still uses the location's minimum
  wage when it is higher. This is an open question for Pratik.
- Joiners and leavers: BON-005 and BON-007 now use the months employed in
  the accounting year (wages earned, s.26(1)) instead of always 12.

## Maharashtra SS gratuity: Form XIII (14 Dec 2026)
- **Source:** Social Security (Maharashtra) Rules, 2026, Notification No.
  Miscellaneous-2026/C.R.03/LABOUR-11, 1 Dec 2026, Maharashtra Govt Gazette
  Ex. Part I-L No. 103 (same copy as above, sha256 9ccbe079…2247). Rule 1(2):
  in force on publication, 01-12-2026. Chapter VI (Gratuity) is rules 70-75;
  the notification supersedes the Payment of Gratuity (Maharashtra) Rules, 1972.
- **Gratuity forms in the rules:** XI nomination (r.71, employee), XII
  application (r.72(1), employee/nominee/legal heir), **XIII notice for
  payment/rejecting claim (r.72(2), employer)**, XIV application for direction
  (r.72(4)), XV summons/notice, XVI notice of order for payment, XVII
  application for recovery, XVIII/XIX complaints and appeals. Rule 77 lists the
  registers an employer keeps (Wages Rules Forms I, IX, IV; Form XX women; XXI
  cess). It prescribes **no register of gratuity**.
- **What prints:** `karma-lc-maharashtra-code-ss-xiii-notice-for-payment-of-gratuity`
  (`tools/catalogue/mh_ss_gratuity.py`), valid from 2026-12-01, rules status
  final. One page per employee who left service in the wage period (date of
  leaving) or was paid gratuity in it (earning `gratuity`), with Form XIII
  items 1(a)-4(f) as numbered columns. 4(c) uses the new `calc.service_period`
  (years and months from date of joining to date of leaving, both days
  counted). 4(d) prints basic + DA. Items the employer completes by hand
  (reasons for rejection, place/date/time, proportion for a nominee or legal
  heir) print blank. A November 2026 period does not list it; December does.
- The draft rules (5 May 2026) numbered this rule 73(2). The final rules
  number it 72(2), and the form now says so.
- **Not added:** a Maharashtra "register of gratuity" (the rules have none),
  and Forms XI/XII (filled by the employee). No old Payment of Gratuity Act
  (Maharashtra) form was in the library, so nothing was end-dated.

## State draft rules (14 Dec 2026, D-030)
Before a state's final Code rules are in force, the state sheets checked against its draft rules print in place of
the Central sheet of the same register. The list, with each draft's notification, date, Gazette, publication date,
source and the check made on every sheet, is `backend/library/state_drafts.v1.json`; sheets listed under `not_used` say
why (form number differs from the draft, draft text not readable, no data binding yet). Delhi Wages waits for the
final Gazette (03-12-2026) because the 2021 draft text was not read. Ladakh OSH uses a new leave-with-wages sheet
built from the Gazette Form-19 (S.O. 238 of 30-07-2026, rule 43(1)); the older Ladakh "Form 19" sheet, which has
accident columns, is not used.

## Ladakh Wages Form I and Mizoram OSH Form II (14 Dec 2026)
Two Karma pack sheets of final, in-force sets are not offered as employer registers. The Ladakh Code on Wages sheet numbered Form I (10 columns, headings Column1 to Column7) is not a Ladakh form: rule 42(1) of the Code on Wages (Ladakh) Rules, 2026 (S.O. 231, Gazette SG-LD-E-04082026-1787) prescribes Form I as the Employee Register, Form IV as the wages register and Form IX as the muster roll. Mizoram OSH Form II is kept by the registering officer (Mizoram OSH&WC Rules, 2026, rule 4(7)-(8)), not the employer. Both stay in the library as reference copies (preferred = false) with the reason in their notes; see backend/library/gazette_corrections.go.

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
  deductions), IV (employee register) and V (wage slip). Only Form IV is in the
  library. It is rebuilt to the official 30 columns but held back (rules status
  `held-final-form-set-incomplete`), so the Central wages set keeps serving
  Gujarat until Forms I and V are added. Otherwise D-015 would drop the
  Central wages register and wage slip.
- **Maharashtra Wages:** the rules prescribe Forms I, IV, IX and V (rules
  40-41). The pack's sheet is from the draft and is not used. The Central
  forms print, with a reason saying the state's form is not in the library.
- **Gujarat IR and OSH, Maharashtra IR, Delhi Wages:** no state sheet in the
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

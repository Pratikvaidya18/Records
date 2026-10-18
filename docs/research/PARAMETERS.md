# Statutory parameters (effective-dated)

Prepared 18 October 2026. The machine-readable form is `parameters.json`. The status legend and the method limit are as in `LABOUR_CODES_STATUS.md`. **Only rows marked `engine_usable: true` should be loaded as anything other than "unchecked: table not loaded".**

## EPF / EPS / EDLI

| Parameter | Value | Effective | Source | Status |
|---|---|---|---|---|
| Wage ceiling | ₹15,000/month | 1 Sep 2014 – 16 Sep 2026 | EPFO FAQ and WageCeiling.pdf (epfindia.gov.in) | official_verified |
| Wage ceiling | **₹25,000/month** | **from 17 Sep 2026** | **S.O. 5109(E)**, cited in a PIB release (PRID 2313829). Cabinet approval 16 Sep 2026 (PIB PRID 2310973; labour.gov.in PDF). Effective 17 Sep 2026 (PIB Goa PRID 2313790). | **official_verified** (PIB/MoLE). The gazette text itself was not read. BDO, KPMG and CA Club corroborate. |
| September 2026 split | 1–16 Sep at ₹15k, 17–30 Sep at ₹25k, one return | — | EPFO FAQ as summarised by HRTailor | single_secondary |
| Employee rate | 12% of basic + DA + retaining allowance | — | EPFO FAQ | official_verified |
| Employer rate | 12% split: 8.33% EPS (capped at the ceiling: max ₹1,250 → ₹2,083) and 3.67% EPF | — | EPFO FAQ; PIB PRID 2313829 | official_verified |
| EDLI | 0.5% employer | — | EPFO FAQ | official_verified |
| Admin charges | 0.5% of EPF wages "subject to minimum prescribed" | — | EPFO FAQ | rate official_verified; the ₹500 minimum is unresolved |

The CONTRACTS_V2 statement on the EPF ceiling is **confirmed**: ₹15,000 before 17 Sep 2026 and ₹25,000 from 17 Sep 2026 under S.O. 5109(E). Its evidence is upgraded from "corroborated secondary" to official press-release support.

## ESI

| Parameter | Value | Effective | Status |
|---|---|---|---|
| Wage ceiling | ₹21,000/month (₹25,000 for persons with disability) | 1 Jan 2017 | corroborated_secondary. No 2026 revision found; proposals of ₹25k/₹30k are unnotified as of Jun 2026. |
| Employee contribution | 0.75% | 1 Jul 2019 | corroborated_secondary |
| Employer contribution | 3.25% | 1 Jul 2019 | corroborated_secondary |

## Code on Wages s. 2(y): the 50% rule

The first proviso to s. 2(y), Code on Wages 2019, reads as enacted:

> "Provided that, for calculating the wages under this clause, if payments made by the employer to the employee under clauses (a) to (i) exceeds one-half, or such other per cent. as may be notified by the Central Government, of the all remuneration calculated under this clause, the amount which exceeds such one-half, or the per cent. so notified, shall be deemed as remuneration and shall be accordingly added in wages under this clause:"

- **Status: corroborated_secondary.** The closing phrase "shall be deemed as remuneration and shall be accordingly added in wages under this clause" was found verbatim through exact-phrase search in several independent sources (Aparajitha's MoLE recommendation letter, Taxmann, the L&S Corporate Amicus of Apr 2021, KPMG Feb 2026). The indiacode PDF (`indiacode.nic.in/bitstream/123456789/15793/1/aA2019-29.pdf`) surfaced but **could not be opened**. Re-check it verbatim before quoting the text in product UI.
- Only clauses (a) to (i) count towards the one-half test. Gratuity (j) and retrenchment compensation (k) are excluded from the test but form part of "all remuneration" (secondary).
- A second proviso uses clauses (d), (f), (g) and (h) for equal-wage computation (L&S, secondary).
- No notification of a different percentage was found, so 50% applies from 21 Nov 2025. This is in line with Platinum restructuring in CONTRACTS_V2.

## Overtime

| Regime | Rule | Status |
|---|---|---|
| Codes (from 21 Nov 2025) | At least twice the normal rate of wages. The Code on Wages OT section is recalled as s. 14, which is unverified. OSH Code s. 27 also requires twice the rate, with the worker's consent. Wages (Central) Rules 2026 set an 8-hour normal day for daily-rated employees and a 48-hour week. OT is computed on "normal rate of wages", which follows the s. 2(y) wage definition. | corroborated_secondary; section number s. 14 unresolved |
| Quarterly OT cap | 125 h (draft) v. 144 h (reported final) | unresolved |
| Pre-code | Factories Act s. 59: twice the ordinary rate. MW rules: state-specific. | unresolved (recalled) |

## Professional tax

| State | Slab | Effective | Status |
|---|---|---|---|
| Karnataka | Below ₹25,000/month: nil. ₹25,000 and above: ₹200/month, with ₹300 in February (the February figure rests on one source). | 1 Apr 2025 (threshold) | corroborated_secondary (threshold); Feb ₹300 single_secondary; annual total ₹2,500 v ₹2,400 conflict. The KTPTCE (Amendment) Act 2026, in force 1 Apr 2026, changes the deemed-return compliance, **not the slab**. |
| Maharashtra | Men: up to ₹7,500 nil; ₹7,501–10,000 ₹175; above ₹10,000 ₹200 (₹300 in Feb). Women: up to ₹25,000 nil; above that ₹200 (₹300 in Feb). | Current FY 2026-27; start date not obtained | corroborated_secondary |
| Tamil Nadu (Greater Chennai Corporation, half-yearly) | Up to ₹21,000: nil; ₹21,001–30,000: ₹180; ₹30,001–45,000: ₹425; ₹45,001–60,000: ₹930; ₹60,001–75,000: ₹1,025\*; above ₹75,000: ₹1,250\* | 2nd half FY 2024-25 (GCC circular 20 Jan 2025) | single_secondary (AscentHR reporting the circular); \* values recalled, unresolved. Local-body levy, so other TN bodies may differ. |
| Haryana | Not levied | — | corroborated_secondary (one outlier source says it is levied) |

## Labour Welfare Fund

| State | Employee / Employer | Frequency | Status |
|---|---|---|---|
| Maharashtra | ₹25 / ₹75 (raised from ₹12/₹36, about Mar 2024) | Half-yearly (June, December) | corroborated_secondary; exact revision date unresolved |
| Karnataka | ₹50 / ₹100 (plus ₹50 from the state government) | Annual | corroborated_secondary; coverage at 10+ employees from Jan 2026 is single_secondary |
| Tamil Nadu | ₹20 / ₹40 | Annual (by 31 Jan) v. half-yearly: conflict | unresolved |
| Haryana | Flat ₹31/₹62 per month v. 0.2% of wages capped at ₹35 (employer twice that, capped at ₹70) per month | Monthly | unresolved |

## Minimum wages (the 4 demo states)

| State | Category | Rates | Effective | Notified | Status |
|---|---|---|---|---|---|
| Haryana | All employments (basic, monthly) | Unskilled ₹15,220.71; semi-skilled ₹16,780.74; skilled ₹18,500.81; highly skilled ₹19,425.85 | 1 Apr 2026 | about 9 Apr 2026, reportedly under CoW s. 8(3); 100% CPI neutralisation; brick kilns excluded | corroborated_secondary (Hono, SGCMS, greytHR). Outlook Money has a typo. |
| Maharashtra | Shops & commercial establishments, Zone I | Basic: unskilled ₹10,021, semi-skilled ₹10,856, skilled ₹11,632. VDA ₹4,134. Unskilled total ₹14,155 (₹14,862.75 if HRA ₹707.75 is added; the treatment is unresolved). Zone II/III unskilled basic ₹9,425/₹8,828. | 1 Jul – 31 Dec 2026 | 5 Aug 2026 | corroborated_secondary; highly skilled not obtained |
| Karnataka | Shops & commercial | Conflicting: Zone I unskilled reported as ₹16,137.03, ₹23,376.43 or ₹25,714.07 | 22 May 2026, or 1 Apr 2026 – 31 Mar 2027 | 22 May 2026; challenged in the Karnataka HC (interim protection reported, LiveLaw) | **unresolved: do not load** |
| Tamil Nadu | Shops & commercial | DA ₹7,353/month; basic by category not obtained | 1 Apr 2026 – 31 Mar 2027 | 18 Feb 2026, No. Z3/3459/2026 | DA corroborated_secondary; full rate not obtained |

For CONTRACTS_V2 Premium checks, only Haryana and Maharashtra Zone I (shops) are loadable, and both are corroborated_secondary rather than official. Karnataka and Tamil Nadu should report "unchecked: table not loaded".

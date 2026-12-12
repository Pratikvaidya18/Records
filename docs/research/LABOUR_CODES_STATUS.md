# Labour Codes: commencement, rules and transition status

Workstream F (research). Prepared 18 October 2026. This is not legal advice, and every fact carries a status:

| Status | Meaning in this pack |
|---|---|
| `official_verified` | The fact appears in a document on an official domain (labour.gov.in, pib.gov.in, epfindia.gov.in, egazette.gov.in, indiacode.nic.in) that the search tool surfaced. **The full document text was not opened** (see the method limit below). |
| `corroborated_secondary` | Two or more independent secondary sources (law firms, Big-4, legal publishers, compliance services) agree. |
| `single_secondary` | Only one secondary source supports it, or the sources are not independent. |
| `unresolved` | The sources conflict, or nothing was found. Do not encode this as fact. |

**Method limit (important).** In this container WebFetch failed with `getaddrinfo ENOTFOUND` for **every** host tried: indiacode.nic.in, prsindia.org, bdo.in, kpmg, cyrilshroff.com and taxguru.in. Curl to government sites is blocked by policy. All evidence therefore comes from WebSearch result pages and the excerpts they surfaced. No gazette PDF was read in full. Exact column lists could not be obtained, and every "official_verified" item should be re-read against the gazette PDF before release. See `SOURCES.md`.

## 1. Commencement of the four Codes (21 November 2025)

| Code | Commencement notification | Date | Scope commenced | Status |
|---|---|---|---|---|
| Code on Social Security, 2020 | S.O. 5319(E) | 21 Nov 2025 | Ss. 1–14, parts of ss. 15–16, ss. 17–141, s. 143 (except what S.O. 2060(E) of 3 May 2023 had already brought into force), ss. 144–163 and several items of s. 164 (repeal/savings). This is described as partial commencement. | corroborated_secondary (SCC Online, TaxGuru, EY, BDO, KS&K) |
| Industrial Relations Code, 2020 | S.O. 5320(E) | 21 Nov 2025 | Reported as the whole Code. The secondary sources differ, and the full text was not seen. | corroborated_secondary (date/S.O.); scope single_secondary |
| Occupational Safety, Health and Working Conditions Code, 2020 | S.O. 5321(E) | 21 Nov 2025 | "the provisions of the Code" under s. 1(2). No excepted section is visible in the scanned copy. | official_verified (labour.gov.in `e-noti-osh-1.pdf`, via search excerpt; scan partly garbled) |
| Code on Wages, 2019 | S.O. 5322(E) | 21 Nov 2025 | Ss. 1–41, parts of ss. 42, 67 and 69, and ss. 43–66 and 68, except the provisions already in force under S.O. 4604(E) of 18 Dec 2020 (Central Advisory Board) | corroborated_secondary |

Government position: the four Codes were implemented "with effect from 21st November 2025" (PIB/MoLE, official_verified via search excerpt).

## 2. Central rules (May 2026)

All four sets were finalised from drafts pre-published on 30 Dec 2025: G.S.R. 930(E) IR, 934(E) OSH and 935(E) SS. The Wages draft number was not obtained. The MoLE Annual Report 2025-26 confirms the 30.12.2025 pre-publication (official_verified via excerpt).

| Rules | Notification | Date | In force | Status |
|---|---|---|---|---|
| Industrial Relations (Central) Rules, 2026 | G.S.R. 342(E) | 8 May 2026 | On publication | corroborated_secondary (staffnews, PRS, Taxmann). Replaces the ID (Central) Rules 1957 and the IESO (Central) Rules 1946 (PRS, single_secondary). |
| Wages (Central) Rules, 2026 (originally titled "Code on Wages (Central) Rules, 2026") | G.S.R. 343(E); corrigendum G.S.R. 629(E) of 15 Jul 2026 changed the short title | 8 May 2026 | On publication (r. 1(2)) | corroborated_secondary (Taxmann, Simpliance, Legal500, Lawspedia). Reported to supersede 17 earlier rule-sets (Taxmann, single_secondary). |
| Social Security (Central) Rules, 2026 | G.S.R. 344(E) | 8 May 2026 | On publication | corroborated_secondary (staffnews, Taxmann, digitalpolicyalert) |
| Occupational Safety, Health and Working Conditions (Central) Rules, 2026 | G.S.R. 345(E) | 8 May 2026. One law-firm note says 9 May. | On publication | G.S.R./date corroborated_secondary; the 8 v 9 May conflict is unresolved |

Central rules bind establishments for which the Central Government is the "appropriate Government": railways, mines, major ports, banks, insurance, telecom and central PSUs. **Most private establishments in the demo dataset fall under state rules**, which are listed below. This applicability point is corroborated_secondary (Legal500, taxslabs, Nishith Desai).

## 3. State and UT rules (status as found, 18 Oct 2026)

There is no single authoritative list. The most recent tracker found (ksmg.co, about Oct 2026) and the L&S (lkslaw) tracker disagree with older trackers (beaconfiling, praans, incorpx). A PDICAI report of 20 May 2026 said state rules were "yet to be notified in 31 states". **Treat every row as needing gazette confirmation before the regime switch is encoded per state.**

| # | State/UT | Final code rules notified? | Date(s) | Citation | Status |
|---|---|---|---|---|---|
| 1 | Andhra Pradesh | Yes, all 4 (ksmg) | OSH rules 6 or 7 Aug 2026 (the sources conflict) | AP Gazette (number not obtained) | corroborated_secondary (status); date unresolved |
| 2 | Arunachal Pradesh | Yes, all 4 (ksmg) | not obtained | — | single_secondary |
| 3 | Assam | Conflicting: draft only (L&S) v. final for at least one code (Apr 2026 snapshot) | — | — | unresolved |
| 4 | Bihar | Yes, all 4 | ~30 Jun – 1 Jul 2026 (IR rules in Bihar Gazette Extraordinary 1 Jul 2026) | Bihar Gazette (Extra.) | corroborated_secondary (sgcms, ksmg, L&S) |
| 5 | Chhattisgarh | Conflicting (draft v. final for at least one code) | — | — | unresolved |
| 6 | Goa | Draft only | Draft 1 Jan 2026; drafts reported again Jul 2026 | — | single_secondary |
| 7 | Gujarat | Yes, all 4 (ksmg; Feb 2026 tracker) | Date conflicting (1 Dec 2024 v. 21 Nov 2025) | — | status corroborated_secondary; date unresolved |
| 8 | Haryana | No, draft. Fresh draft Code on Wages (Haryana) Rules 2026 dated 4 May 2026, objections to 4 Jun 2026. beaconfiling claims final (conflict). | — | Haryana Gazette (draft) | corroborated_secondary (draft); final unresolved |
| 9 | Himachal Pradesh | Draft only | — | — | single_secondary |
| 10 | Jharkhand | Conflicting (2021 draft v. final for at least one code) | — | — | unresolved |
| 11 | Karnataka | No. Draft Code on Wages (Karnataka) Rules 2026 notified 23 Jan 2026, objections to 8 Mar 2026; "revised rules awaited" (KS&K). beaconfiling claims final (conflict). | — | Karnataka Gazette (draft) | corroborated_secondary (draft) |
| 12 | Kerala | Draft only | — | — | single_secondary |
| 13 | Madhya Pradesh | Conflicting (older tracker: final all 4; recent trackers: none) | — | — | unresolved |
| 14 | Maharashtra | No (ksmg, L&S, Maharashtra labour dept page). Draft Maharashtra Code on Wages Rules 2026 released 28 Apr 2026, No. COW-0126/C.R.09/Lab7. beaconfiling claims final from 1 Mar 2026 (conflict). | — | Draft | corroborated_secondary (draft) |
| 15 | Manipur | not found | — | — | unresolved |
| 16 | Meghalaya | not found (did not pre-publish drafts per an older MoLE note) | — | — | unresolved |
| 17 | Mizoram | Final under 1 code (ksmg) | — | — | single_secondary |
| 18 | Nagaland | not found (did not pre-publish per an older MoLE note) | — | — | unresolved |
| 19 | Odisha | not found / conflicting | — | — | unresolved |
| 20 | Punjab | Draft (Apr 2026 snapshot) | — | — | single_secondary |
| 21 | Rajasthan | Partly: OSH rules final 30 Jun 2026; ksmg says 3 codes; others say Wages/IR/SS are still draft | 30 Jun 2026 (OSH) | — | OSH single_secondary; count unresolved |
| 22 | Sikkim | not found | — | — | unresolved |
| 23 | Tamil Nadu | No final found. Draft Code on Wages (TN) Rules 2022 exists; state MW rules still being amended (Dec 2025 draft). | — | — | single_secondary (no final) |
| 24 | Telangana | Draft only | — | — | corroborated_secondary |
| 25 | Tripura | Some final rules (sgcms headline lists Tripura) | — | — | single_secondary |
| 26 | Uttar Pradesh | Conflicting (3 codes final, OSH draft v. all draft) | — | — | unresolved |
| 27 | Uttarakhand | Final under 2 codes (ksmg); draft IR rules 2026 circulating | — | — | single_secondary |
| 28 | West Bengal | Draft (Khaitan Jul 2026 bulletin); PDICAI May 2026: no draft | Draft Jul 2026 | — | single_secondary |
| 29 | Andaman & Nicobar Islands (UT) | not found | — | — | unresolved |
| 30 | Chandigarh (UT) | not found | — | — | unresolved |
| 31 | Dadra & Nagar Haveli and Daman & Diu (UT) | not found | — | — | unresolved |
| 32 | Delhi (NCT) | Draft only (L&S) | — | — | single_secondary |
| 33 | Jammu & Kashmir (UT) | Final under 1 code (ksmg) | — | — | single_secondary |
| 34 | Ladakh (UT) | Final, all 4 (ksmg) | — | — | single_secondary |
| 35 | Lakshadweep (UT) | Final under 3 codes (ksmg) | — | — | single_secondary |
| 36 | Puducherry (UT) | not found | — | — | unresolved |

For the four demo states (Karnataka, Maharashtra, Tamil Nadu, Haryana), **no final state code rules were found**. All four appear to be at draft stage.

## 4. Repeal, savings and transition

Repealed Acts (repeal effective 21 Nov 2025 with commencement; corroborated_secondary unless noted):

- **Code on Wages s. 69(1):** Payment of Wages Act 1936, Minimum Wages Act 1948, Payment of Bonus Act 1965 and Equal Remuneration Act 1976. The s. 69(1) text was seen in a search excerpt (advocatekhoj/indiacode PDF listed).
- **OSH Code s. 143:** Factories Act 1948, CLRA 1970, BOCW (RE&CS) Act 1996, Inter-State Migrant Workmen Act 1979 and other sectoral Acts (Mines, Plantations, Dock Workers, Working Journalists, Motor Transport Workers, Sales Promotion Employees, Beedi & Cigar Workers, Cine-Workers). The section text was not retrieved, so this list is unresolved as to exact wording.
- **Code on Social Security s. 164:** EPF & MP Act 1952, ESI Act 1948, Maternity Benefit Act 1961, Payment of Gratuity Act 1972, Employees' Compensation Act 1923, Employment Exchanges Act, BOCW Cess Act, Unorganised Workers' SS Act and Cine-Workers Welfare Fund Act. The text was not retrieved, so this is unresolved as to exact wording.
- **IR Code s. 104:** Trade Unions Act 1926, Industrial Employment (Standing Orders) Act 1946 and Industrial Disputes Act 1947. The text was not retrieved, so this is unresolved as to exact wording.
- **Not repealed:** state laws such as the State Shops & Establishments Acts, State Profession Tax Acts and State Labour Welfare Fund Acts. **S&E, PT and LWF registers and returns continue unchanged across 21 Nov 2025.** This follows structurally, because the Codes repeal only central Acts. It is corroborated_secondary.

Savings and transition:

- **s. 69(2) Code on Wages** (corroborated_secondary). Anything done under the repealed Acts, including notifications, appointments, orders and directions, is deemed done under the corresponding Code provisions and continues until superseded, to the extent it is not inconsistent with the Code. **s. 69(3)** applies s. 6 of the General Clauses Act 1897, which preserves accrued rights, liabilities and pending proceedings.
- **MoLE FAQ (Jan 2026, labour.gov.in PDF):** "old rules will remain in force till final notification of new rules under the Code, to the extent these are in line with Codes". The labour.gov.in FAQ PDF surfaced in search, and the wording is quoted by Taxmann and Business Today, so this is corroborated_secondary. The sources cite GCA s. 6 or s. 24 as the basis.
- **Practical reading** (inference, flagged as such): registers kept under the old Acts and state rules are the correct record for wage periods **before 21 Nov 2025**. Under s. 6 GCA, liabilities and inspections for those periods continue to be judged under the old law. For periods **from 21 Nov 2025 until a state's final code rules**, the old state rules and forms continue in that state where they are consistent with the Codes. **Content** must follow the Codes, for example the s. 2(y) definition of wages and OT at twice the normal rate.
- **EPF-specific nuance** (single_secondary): one source says a notification dated 29 May 2026 under Chapter III of the SS Code re-confirmed the ₹15,000 ceiling, and that no ESI ceiling notification has been issued under Chapter IV, so ₹21,000 continues by savings. This is superseded for EPF by S.O. 5109(E) (see `PARAMETERS.md`).

## 5. Implications for register formats by period

| Wage period | Central-sphere establishment | State-sphere establishment (most private employers) |
|---|---|---|
| Ends on or before 20 Nov 2025 | Pre-code central rules forms (e.g. CLRA Central Rules XIII–XXIII, MW Central Rules) | Pre-code state forms (MW/PoW/CLRA/Factories/BOCW/MB state rules) plus S&E/PT/LWF |
| Straddles 21 Nov 2025 (Nov 2025) | **Flag; never silently merge.** Split days 1–20 and 21–30. | Same |
| 21 Nov 2025 – 7 May 2026 | Old central rules continue to the extent consistent (MoLE FAQ) | Old state rules continue to the extent consistent |
| From 8 May 2026 | Wages (Central) Rules Forms I, IV, IX, V; OSH (Central) Rules Forms XIII–XVI; SS/IR central forms | Old state forms continue **until that state's final rules date per code**, then state code forms |
| Any period | — | S&E, PT and LWF state forms unchanged |

**Recommendation to the integrator and Workstream C:** CONTRACTS_V2 keys the regime on 21 Nov 2025 globally. That date is correct for **substantive law** (wage definition, OT, repeal). It does **not** by itself switch the **format set**. Format selection should be keyed by `(state, code, final_rules_date)`. That date is 8 May 2026 for central-sphere establishments, and for the demo states it is still "none" (drafts only). Pre-code formats should remain applicable post-21 Nov 2025 in those states, with an "old rules continue to the extent consistent with Codes" provenance note and status `corroborated_secondary`.

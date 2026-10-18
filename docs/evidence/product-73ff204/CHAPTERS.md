# Video chapters — build 73ff204, recorded 2026-10-18 20:15 UTC

| Time | Chapter |
|---|---|
| 00:00 | Title, build and date |
| 00:06 | PR-01 discover: landing, coverage and pricing |
| 00:09 | PR-01: ComplyMgmt.ai Records: statutory registers and returns prepared from the payroll data a company already has |
| 00:12 | PR-01: Live counts from the format library: owner-supplied register formats across Acts and states (a library count, not a coverage claim) |
| 00:15 | PR-01: Coverage: every format in the library by Act and state, before signing up |
| 00:17 | PR-01: Validation tiers: Free mandatory checks, Basic, Premium deep checks, Platinum Wage Code restructuring. Prices are illustrative |
| 00:22 | PR-02 register and onboard: account, own location, demo company |
| 00:27 | PR-02: Registration: a company account (consultants, contractors and managed-service teams are also supported) |
| 00:30 | PR-02: Each establishment is added with its state and type: these decide which Acts and register formats can apply |
| 00:33 | PR-02: Data: download the Records input template, upload it, or load the synthetic demo company to explore |
| 00:35 | PR-02: Demo company loaded: 4 more locations in Karnataka, Maharashtra, Tamil Nadu and Haryana, 28 invented employees, 4 wage months |
| 00:40 | PR-03 data, library and the blank statutory format |
| 00:44 | PR-03: Workspace overview: ready to prepare, missing information, awaiting review and upcoming returns — every number opens its list |
| 00:48 | PR-03: The dataset keeps employees, monthly wages, attendance and events exactly as supplied, including a Kannada name |
| 00:51 | PR-03: Format library filtered to Karnataka: the owner-supplied register formats the engine can fill |
| 00:53 | PR-03: Each format lists its printed columns and which data field fills each one; unbound columns are shown as needing data |
| 00:58 | PR-04 validation tiers, test-mode checkout and Platinum restructuring |
| 01:03 | PR-04: Free mandatory checks find the planted error: KD013 gross 24112.90 does not equal the sum of earnings 23612.90 |
| 01:06 | PR-04: Deeper tiers ran too, but only their counts are shown on the Free plan |
| 01:09 | PR-04: Premium checks need a Premium plan: the server refuses (402) and the page offers an upgrade — mandatory checks stay free |
| 01:12 | PR-04: Billing runs in TEST MODE: a test order and entitlement are created, no real payment is taken |
| 01:16 | PR-04: Premium: KD020 is below the minimum wage — labelled SAMPLE TABLE because Tamil Nadu notified rates are not yet loaded |
| 01:19 | PR-04: September 2026 straddles the EPF ceiling change (₹15,000 → ₹25,000 from 17 Sep 2026): flagged so the split is a deliberate decision |
| 01:22 | PR-04: Checks that cannot run without a sourced table are listed as not checked — never counted as passed |
| 01:25 | PR-04: Platinum: Code on Wages 50% rule — KD005 allowances exceed half of remuneration, the excess becomes wages and the PF impact is shown |
| 01:30 | PR-05 bundles: labour inspection for one location, PF pack across periods, zone pack |
| 01:36 | PR-05: Labour inspection pack for Bengaluru, September 2026: the registers that apply and why — pre-code Karnataka formats stay operative until its final Code rules |
| 01:39 | PR-05: Generation runs as a real job: progress counts registers actually rendered |
| 02:01 | PR-05: All 12 registers generated with their page counts and missing facts — ID cards render one per employee |
| 02:04 | PR-05: Exact preview: every register in the bundle with its pages and missing facts, opened from the same generated files |
| 02:09 | PR-05: The generated register itself: the printed statutory layout with the Karma K watermark used on prints, filled from the data |
| 02:14 | PR-05: A PF inspection pack across Oct 2025 – Sep 2026 for every location: wage and employee registers only, each period with its own regime |
| 02:18 | PR-05: Bundles can also be cut by zone, Act or format — for example the South zone only |
| 02:22 | PR-06 own data: upload with an error, correct it, validate and bundle by zone |
| 02:27 | PR-06: A client upload with an impossible payment date (31 Sep): rejected with the exact sheet, row and column — nothing is saved |
| 02:30 | PR-06: The corrected file is accepted: 3 Hyderabad employees for September 2026, with its source hash kept |
| 02:34 | PR-06: Mandatory checks on the uploaded data: totals, attendance and dates reconcile |
| 02:38 | PR-06: South zone labour pack: Bengaluru, Chennai and Hyderabad registers for the selected period, each from its own state formats |
| 03:36 | PR-06: Zone bundle generated: Karnataka, Tamil Nadu and Telangana registers in one ZIP, organised by location, Act and period |
| 03:40 | PR-07 denied access: another organisation cannot open this bundle |
| 03:46 | PR-07: Tenant isolation: a user from another organisation opening this bundle link gets "not found" — the API answers 404 |
| 03:50 | PR-08 returns and reminders: due dates with sources, record filing evidence |
| 03:55 | PR-08: Returns overview: PF ECR, ESI, professional tax and LWF due dates per location, each with the source of its due-date rule |
| 03:59 | PR-08: Recording filing evidence: the challan or acknowledgement reference is entered by the user — Records does not file returns |
| 04:02 | PR-08: States and obligations not yet researched are listed as not computed — no due date is guessed |
| 04:04 | PR-09 people and access: add a preparer; the server enforces each role |
| 04:10 | PR-09: People and access: an administrator adds a preparer. No email is sent; the administrator hands over the initial password |
| 04:14 | PR-10 roles: auditor is read-only, a location user sees one location |
| 04:18 | PR-10: Auditor: an evidence-only menu — repository, inspection packs and previews; every change is refused by the server (403) |
| 04:24 | PR-10: Location user: the same workspace limited by the server to Bengaluru HQ office — other locations do not exist for this user |
| 04:29 | PR-11 MySpace: one place for upcoming returns, missing information and jobs |
| 04:33 | PR-11: MySpace Records: the cross-workspace home with upcoming returns, missing information, approvals and processing jobs |

# Scenario matrix

Owner: QA workstream G. Every scenario the product supports today, mapped to the test that covers it; planned scenarios name the owning workstream. Tests run against a private stack (see `docs/project/RUNBOOK.md`, "QA scenario suites"). All data is synthetic.

Status: **automated** (a test asserts it), **automated (expected failure)** (a `test.fail` that records a known gap and will flag when fixed), **planned** (no test yet; owner in brackets), **blocked** (reason given).

## Counts

| Area | Automated | Expected failure | Planned | Blocked |
|---|---|---|---|---|
| Product journeys | 18 | 0 | 0 | 0 |
| a. Sign-up, sign-in, session | 12 | 0 | 0 | 2 |
| b. Onboarding | 16 | 0 | 0 | 0 |
| b2. Onboarding at scale | 11 | 1 | 0 | 0 |
| c. Data | 18 | 0 | 0 | 0 |
| d. Validation | 8 | 0 | 0 | 0 |
| e. Applicability and regimes | 8 | 1 | 0 | 0 |
| f. Bundles | 15 | 0 | 1 | 0 |
| g. Returns | 11 | 0 | 0 | 0 |
| h. Notices | 7 | 0 | 0 | 0 |
| i. MySpace chat | 8 | 0 | 0 | 0 |
| i0. Golden journey | 12 | 0 | 0 | 0 |
| i2. Mapping loop | 7 | 0 | 0 | 0 |
| j. Roles | 12 | 0 | 0 | 0 |
| k. Tenancy | 7 | 0 | 0 | 0 |
| l. Billing | 18 | 1 | 0 | 0 |
| m. Library and coverage | 6 | 0 | 0 | 0 |
| n. Responsive and accessibility | 0 | 0 | 5 | 0 |
| o. Resilience | 0 | 0 | 2 | 0 |
| o. Resilience and scale | 1 | 0 | 0 | 0 |
| p. Public site | 5 | 0 | 0 | 0 |

Scenario rows: 210 (two of them are data-driven matrices: SC-M1 = 540 tests, SC-M2 = 701 tests). Sitemap screens: 106. Workflow states: 25. Security baseline: 26. Latency budgets: 6.

Golden journey (release gate, run first and alone): `frontend/e2e/golden-journey.spec.js` (12 steps) and its API twin `backend/platform/golden_flow_test.go`.

Automated Playwright tests in `frontend/e2e/scenarios`: **1,413** (mapping-loop 7, auth 12, onboarding 16, onboarding-scale 16, data 18, validation 8, regimes 7, bundles 15, returns 11, notices 7, roles 12, tenancy 7, billing 7, payments 11, library-public 10, myspace 8, matrix 1,241).


## a. Sign-up, sign-in, session

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-001 | Visitor / user | Private stack | Submit the empty sign-up form; mismatch passwords | Each field names its problem; no request sent | `frontend/e2e/scenarios/auth.spec.js` › SC-001 | automated |
| SC-002 | Visitor / user | Private stack | Sign up as a company | Lands on onboarding; role company_admin; 3 trial downloads | `frontend/e2e/scenarios/auth.spec.js` › SC-002 | automated |
| SC-003 | Visitor / user | Private stack | Sign up with an existing email (different case) | 409 shown on the email field with a Sign in link | `frontend/e2e/scenarios/auth.spec.js` › SC-003 | automated |
| SC-004 | Visitor / user | Private stack | Sign in with a wrong password; unknown account | 'Email or password is incorrect', password cleared and focused; 401 for both | `frontend/e2e/scenarios/auth.spec.js` › SC-004 | automated |
| SC-005 | Visitor / user | Private stack | Fail 5 times, then use the right password; wait Retry-After | 429 with Retry-After ≤ 30 s, message shown; after the lock the right password signs in | `frontend/e2e/scenarios/auth.spec.js` › SC-005 | automated |
| SC-006 | Visitor / user | Private stack | Sign out; open a protected page; replay the old cookie | Redirect to sign-in with ?next; cookie HttpOnly SameSite=Strict; replay → 401 | `frontend/e2e/scenarios/auth.spec.js` › SC-006 | automated |
| SC-007 | Visitor / user | Private stack | Sign in from ?next; try off-site next values | Returns to the asked page; //evil, https://evil, /\evil go to MySpace | `frontend/e2e/scenarios/auth.spec.js` › SC-007 | automated |
| SC-008 | Visitor / user | Private stack | End the session on the server, then click in the app | Sent to sign-in, no crash | `frontend/e2e/scenarios/auth.spec.js` › SC-008 | automated |
| SC-009 | Visitor / user | Private stack | POST without / with a forged X-CSRF-Token; strip the header in the browser | 403 csrf; the form shows the server message and stays usable; nothing saved | `frontend/e2e/scenarios/auth.spec.js` › SC-009 | automated |
| SC-010 | Visitor / user | Private stack | Tamper the session cookie | Treated as signed out | `frontend/e2e/scenarios/auth.spec.js` › SC-010 | automated |
| SC-011 | Visitor / user | Private stack | Submit the empty sign-in form | Field messages; no request | `frontend/e2e/scenarios/auth.spec.js` › SC-011 | automated |
| SC-012 | Visitor / user | Private stack | Register with a short password, bad email, karma/platform kinds | 400 weak_password / invalid_email / invalid_org_kind | `frontend/e2e/scenarios/auth.spec.js` › SC-012 | automated |
| SC-013 | User | — | Leave a session idle 12 h (absolute TTL) | Session expires | — | blocked: the server has no clock override for E2E; covered by Go tests of sessionTTL; idle timeout is a §3 phase-3 item |
| SC-014 | User | — | Reset a forgotten password | Reset link / OTP | — | blocked: needs owner permission for e-mail/SMS (CL-AUTH-01 OTP) |

## b. Onboarding

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-020 | company admin | — | Sign up as company | Role company_admin, workspace company, kind shown in onboarding | `frontend/e2e/scenarios/onboarding.spec.js` › SC-020 | automated |
| SC-021 | consultant admin | — | Sign up as consultant | Role consultant_admin, workspace consultant, kind shown in onboarding | `frontend/e2e/scenarios/onboarding.spec.js` › SC-021 | automated |
| SC-022 | contractor admin | — | Sign up as contractor | Role contractor_admin, workspace contractor, kind shown in onboarding | `frontend/e2e/scenarios/onboarding.spec.js` › SC-022 | automated |
| SC-023 | Visitor | — | Open sign-up | Exactly 3 kinds; managed service not offered | `frontend/e2e/scenarios/onboarding.spec.js` › SC-023 | automated |
| SC-024 | Company admin | New org | Add a shop location in Karnataka with a zone | Saved with type, state and zone | `frontend/e2e/scenarios/onboarding.spec.js` › SC-024 | automated |
| SC-025 | Company admin | New org | Add a commercial location in Kerala with a zone | Saved with type, state and zone | `frontend/e2e/scenarios/onboarding.spec.js` › SC-025 | automated |
| SC-026 | Company admin | New org | Add a factory location in Gujarat with a zone | Saved with type, state and zone | `frontend/e2e/scenarios/onboarding.spec.js` › SC-026 | automated |
| SC-027 | Company admin | New org | Add a contractor_site (PE and contractor required) location in Odisha with a zone | Saved with type, state and zone | `frontend/e2e/scenarios/onboarding.spec.js` › SC-027 | automated |
| SC-028 | Company admin | New org | Add a bocw_site location in Rajasthan with a zone | Saved with type, state and zone | `frontend/e2e/scenarios/onboarding.spec.js` › SC-028 | automated |
| SC-029 | Company admin | New org | Submit empty/invalid location fields; POST unknown states and types | Each field error named; select offers 36 states/UTs; API 422; 'karnataka ' normalised | `frontend/e2e/scenarios/onboarding.spec.js` › SC-029 | automated |
| SC-030 | Company admin | New org | Add a Delhi (NCT) location | Stored as catalogue state New Delhi | `frontend/e2e/scenarios/onboarding.spec.js` › SC-030 | automated |
| SC-031 | Company admin | New org | Builder scope By zone with and without zones | Zones listed; disabled with '(no zones set)' | `frontend/e2e/scenarios/onboarding.spec.js` › SC-031 | automated |
| SC-032 | Company admin | New org | Duplicate name; edit zone; delete with confirmation | 409 shown; edit saved; delete needs confirm | `frontend/e2e/scenarios/onboarding.spec.js` › SC-032 | automated |
| SC-033 | Company admin | New org | Load the demo company from step 1 | 'You are set up', 28 employees, 4 states | `frontend/e2e/scenarios/onboarding.spec.js` › SC-033 | automated |
| SC-034 | Company admin | New org | Try to skip steps | Continue disabled until a location exists | `frontend/e2e/scenarios/onboarding.spec.js` › SC-034 | automated |
| SC-035 | Company admin | New org | POST a location with state 'Delhi' | Stored as New Delhi and gets Delhi formats (fixed, PG-15) | `frontend/e2e/scenarios/onboarding.spec.js` › SC-035 | automated |

## c. Data

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-040 | Preparer / admin | Own org | Download the input template from Data | openpyxl opens it with every input sheet | `frontend/e2e/scenarios/data.spec.js` › SC-040 | automated |
| SC-041 | Preparer / admin | Own org | Upload a valid workbook (2 periods) | 201, counts, dataset opens, sha256 source hash | `frontend/e2e/scenarios/data.spec.js` › SC-041 | automated |
| SC-042 | Preparer / admin | Own org | Upload with payment_date 2026-09-31 | 422 Monthly row 3 payment_date; nothing saved | `frontend/e2e/scenarios/data.spec.js` › SC-042 | automated |
| SC-043 | Preparer / admin | Own org | Upload with a formula in gross | 'formulas are not accepted; paste values only' | `frontend/e2e/scenarios/data.spec.js` › SC-043 | automated |
| SC-044 | Preparer / admin | Own org | Rename the Employees sheet | 'unknown sheet' and 'sheet Employees is required' | `frontend/e2e/scenarios/data.spec.js` › SC-044 | automated |
| SC-045 | Preparer / admin | Own org | Duplicate employee code | 'duplicate employee code (also on row 2)' | `frontend/e2e/scenarios/data.spec.js` › SC-045 | automated |
| SC-046 | Preparer / admin | Own org | Drop the net_paid column | 'required column is missing' | `frontend/e2e/scenarios/data.spec.js` › SC-046 | automated |
| SC-047 | Preparer / admin | Own org | Unknown state in Locations | 'unknown state or union territory' | `frontend/e2e/scenarios/data.spec.js` › SC-047 | automated |
| SC-048 | Preparer / admin | Own org | Unmasked Aadhaar | Rejected at the cell | `frontend/e2e/scenarios/data.spec.js` › SC-048 | automated |
| SC-049 | Preparer / admin | Own org | Workbook with a vbaProject part; .xlsm | 'macro-enabled workbooks are not accepted'; page refuses .xlsm | `frontend/e2e/scenarios/data.spec.js` › SC-049 | automated |
| SC-050 | Preparer / admin | Own org | File over 10 MB | Page stops it with the real limit; API 413 too_large (fixed, PG-16) | `frontend/e2e/scenarios/data.spec.js` › SC-050 | automated |
| SC-051 | Preparer / admin | Own org | Upload a PDF | Page refuses; API 415 | `frontend/e2e/scenarios/data.spec.js` › SC-051 | automated |
| SC-052 | Preparer / admin | Own org | Upload with an error, then corrected | Second upload accepted | `frontend/e2e/scenarios/data.spec.js` › SC-052 | automated |
| SC-053 | Preparer / admin | Own org | Optional sheets Accidents, Maternity, Bonus, Notices | Imported; notice data stored for the location | `frontend/e2e/scenarios/data.spec.js` › SC-053 | automated |
| SC-054 | Preparer / admin | Own org | Dataset list and detail: tabs, search, filter | Counts and filters correct | `frontend/e2e/scenarios/data.spec.js` › SC-054 | automated |
| SC-055 | Preparer / admin | Own org | Kannada, Tamil, Hindi, Bengali, Telugu names | Kept exactly and searchable | `frontend/e2e/scenarios/data.spec.js` › SC-055 | automated |
| SC-056 | Preparer / admin | Own org | Leave an earning blank | Absent in the dataset, never 0.00 | `frontend/e2e/scenarios/data.spec.js` › SC-056 | automated |
| SC-057 | Preparer / admin | Own org | Monthly-only CSV for an existing location; unknown location | 201 with 3 employees; 422 with row and column | `frontend/e2e/scenarios/data.spec.js` › SC-057 | automated |

## d. Validation

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-060 | Reviewer / finance | Demo or own data | Free checks Aug 2026 (demo) | FREE_GROSS_SUM KD013 24112.90 vs 23612.90; locked counts by tier | `frontend/e2e/scenarios/validation.spec.js` › SC-060 | automated |
| SC-061 | Reviewer / finance | Demo or own data | Basic on the Free plan | 402 required_tier basic; upsell; 'Run Free checks instead' works; premium/platinum 402; bad tier 400 | `frontend/e2e/scenarios/validation.spec.js` › SC-061 | automated |
| SC-062 | Reviewer / finance | Demo or own data | Restructure on the Free plan | Button disabled with Upgrade link; API 402 platinum | `frontend/e2e/scenarios/validation.spec.js` › SC-062 | automated |
| SC-063 | Reviewer / finance | Demo or own data | Basic Sep 2026 | BASIC_PF_BASE straddle (ceiling 25000.00 from 2026-09-17); none in Aug | `frontend/e2e/scenarios/validation.spec.js` › SC-063 | automated |
| SC-064 | Reviewer / finance | Demo or own data | Premium Sep 2026 | TN minimum wage marked SAMPLE TABLE; 'Not checked' lists uncovered states | `frontend/e2e/scenarios/validation.spec.js` › SC-064 | automated |
| SC-065 | Reviewer / finance | Demo or own data | Premium on own Haryana + Bihar data | Haryana 15220.71 corroborated finding; Bihar listed as not checked | `frontend/e2e/scenarios/validation.spec.js` › SC-065 | automated |
| SC-066 | Reviewer / finance | Demo or own data | Platinum restructure Sep 2026 | KD005 31500/17000, excess 1250.00, employer PF Δ 180.00 | `frontend/e2e/scenarios/validation.spec.js` › SC-066 | automated |
| SC-067 | Reviewer / finance | Demo or own data | Free checks on a clean upload | All checks pass; no invented findings | `frontend/e2e/scenarios/validation.spec.js` › SC-067 | automated |

## e. Applicability and regimes

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-080 | Preparer | Own Karnataka + Bihar dataset | S&E pack Bengaluru Oct 2025 through the UI, download | Only pre-code se-karnataka formats; old-law reason; ZIP checked; figures in PDF | `frontend/e2e/scenarios/regimes.spec.js` › SC-080 | automated |
| SC-081 | Preparer | Own Karnataka + Bihar dataset | Nov 2025 Bengaluru bundle | Old-law and Code formats; 'transition month … split the period'; regime transition | `frontend/e2e/scenarios/regimes.spec.js` › SC-081 | automated |
| SC-082 | Preparer | Own Karnataka + Bihar dataset | Sep 2026 Karnataka | Central Code format (fallback); state drafts not used; PDF figures | `frontend/e2e/scenarios/regimes.spec.js` › SC-082 | automated |
| SC-083 | Preparer | Own Karnataka + Bihar dataset | Sep 2026 Bihar (own location) | Bihar final-rule formats, not the Central fallback; Nov 2025 Bihar not yet in force | `frontend/e2e/scenarios/regimes.spec.js` › SC-083 | automated |
| SC-083b | Preparer | Own Karnataka + Bihar dataset | Bihar Form IV carries the employees | Expected failure PG-17: catalogue entry has one column, no bindings | `frontend/e2e/scenarios/regimes.spec.js` › SC-083b | automated (expected failure) |
| SC-084 | Preparer | Own Karnataka + Bihar dataset | Continuing S&E after the Codes | Karnataka Form T and Bihar Form IX in Sep 2026 | `frontend/e2e/scenarios/regimes.spec.js` › SC-084 | automated |
| SC-085 | Preparer | Own Karnataka + Bihar dataset | Applicability step regime per period | Pre-code / Transition month / Labour Codes badges (label fixed) | `frontend/e2e/scenarios/regimes.spec.js` › SC-085 | automated |

## f. Bundles

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-090 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | Labour preset | Applicable list matches API; bundle within preset | `frontend/e2e/scenarios/bundles.spec.js` › SC-090 | automated |
| SC-091 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | PF preset | As above | `frontend/e2e/scenarios/bundles.spec.js` › SC-091 | automated |
| SC-092 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | ESI preset | As above | `frontend/e2e/scenarios/bundles.spec.js` › SC-092 | automated |
| SC-093 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | Factory preset | As above | `frontend/e2e/scenarios/bundles.spec.js` › SC-093 | automated |
| SC-094 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | BOCW preset on a bocw_site, Oct 2025 | As above | `frontend/e2e/scenarios/bundles.spec.js` › SC-094 | automated |
| SC-095 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | PT and LWF presets | 'No formats matched'; generate → 422 no_applicable_formats (PG-18) | `frontend/e2e/scenarios/bundles.spec.js` › SC-095 | automated |
| SC-096 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | By Act (mw) | Every item act_code mw | `frontend/e2e/scenarios/bundles.spec.js` › SC-096 | automated |
| SC-097 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | By location and by zone | ZIP holds exactly those sites | `frontend/e2e/scenarios/bundles.spec.js` › SC-097 | automated |
| SC-098 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | Period range Aug–Sep 2026 | One item per period in its own folder | `frontend/e2e/scenarios/bundles.spec.js` › SC-098 | automated |
| SC-099 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | ZIP structure via Delivery | README, index.csv rows = total, hashes, paths, XLSX opens, missing counts | `frontend/e2e/scenarios/bundles.spec.js` › SC-099 | automated |
| SC-100 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | Preview → Open PDF | PDF opens from the same file | `frontend/e2e/scenarios/bundles.spec.js` › SC-100 | automated |
| SC-101 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | Unknown bundle id | 'Bundle not found.'; no download | `frontend/e2e/scenarios/bundles.spec.js` › SC-101 | automated |
| SC-102 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | Trial: 4 bundles, download 3 then the 4th | 402 trial_limit_reached with upgrade link; re-download of a charged bundle free | `frontend/e2e/scenarios/bundles.spec.js` › SC-102 | automated |
| SC-103 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | Item PDF of an uncharged bundle after the trial | 402 shown in the page | `frontend/e2e/scenarios/bundles.spec.js` › SC-103 | automated |
| SC-104 | Preparer | Demo data, Basic plan (trial org for SC-102..104) | Four bundles at once | Fourth 429 too_many_active_bundles, Retry-After 30 | `frontend/e2e/scenarios/bundles.spec.js` › SC-104 | automated |
| SC-105 | Preparer | API without the Chromium pin | Generate a bundle | Item failed with its reason | — | planned (G): private-stack resilience suite deferred while the shared box is overloaded; failed-item reasons are shown in SC-207 attendance-blocked items |

## g. Returns

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-110 | Preparer / admin | Demo data | Filters: range, location, status; >36 months | List narrows; counts; 400 bad_range | `frontend/e2e/scenarios/returns.spec.js` › SC-110 | automated |
| SC-111 | Preparer / admin | Demo data | Prepared → filed → acknowledged without/with reference → reopen | Statuses; 400 reference_required; reopen clears the reference (fixed) | `frontend/e2e/scenarios/returns.spec.js` › SC-111 | automated |
| SC-112 | Preparer / admin | Demo data | Generate the KA EPF ECR Aug 2026 and download | ECR 2.0, 11 fields per #~# line, line count = members; filing status unchanged | `frontend/e2e/scenarios/returns.spec.js` › SC-112 | automated |
| SC-113 | Preparer / admin | Demo data | ESIC MH Aug 2026 | XLSX files open | `frontend/e2e/scenarios/returns.spec.js` › SC-113 | automated |
| SC-114 | Preparer / admin | Demo data | PT KA and MH Aug 2026 | PDF statements | `frontend/e2e/scenarios/returns.spec.js` › SC-114 | automated |
| SC-115 | Preparer / admin | Demo data | LWF MH Dec 2025; LWF KA Dec 2025 | MH statement; KA blocked with its reason | `frontend/e2e/scenarios/returns.spec.js` › SC-115 | automated |
| SC-116 | Preparer / admin | Demo data | KA PF Sep 2026 (straddle) | Two bases (15000/25000); one basis on request; invalid ceiling refused | `frontend/e2e/scenarios/returns.spec.js` › SC-116 | automated |
| SC-117 | Preparer / admin | Demo data | Portal-only obligation | Says portal only; no Generate; API 422 (display fixed) | `frontend/e2e/scenarios/returns.spec.js` › SC-117 | automated |
| SC-118 | Preparer / admin | Demo data | Owner calendar vs researched rule (MH PT Jan 2026) | Both items show 'Sources disagree' (fixed) | `frontend/e2e/scenarios/returns.spec.js` › SC-118 | automated |
| SC-119 | Preparer / admin | Demo data | Not computed list; owner-calendar ER-1 | Reasons listed; no file button | `frontend/e2e/scenarios/returns.spec.js` › SC-119 | automated |
| SC-120 | Preparer / admin | Demo data | Download a return file on the trial; regenerate | Charged once per generation | `frontend/e2e/scenarios/returns.spec.js` › SC-120 | automated |

## h. Notices

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-130 | Admin | Demo data | Edit notice data and save | Saved exactly; kept after reload | `frontend/e2e/scenarios/notices.spec.js` › SC-130 | automated |
| SC-131 | Admin | Demo data | 301-character district; -3 employees; unknown key; bad date | 422 named per field; browser blocks negative number | `frontend/e2e/scenarios/notices.spec.js` › SC-131 | automated |
| SC-132 | Admin | Demo data | Pune pack (Maharashtra) | ST-MH-SE-01/02 (Form M/N) generated with Marathi | `frontend/e2e/scenarios/notices.spec.js` › SC-132 | automated |
| SC-133 | Admin | Demo data | Bengaluru pack (Karnataka) | English, Hindi, Kannada; ZIP passes qa/verify_notices.py; MANIFEST, README, report | `frontend/e2e/scenarios/notices.spec.js` › SC-133 | automated |
| SC-134 | Admin | Demo data | Only English selected | Only English files; unknown language 422 | `frontend/e2e/scenarios/notices.spec.js` › SC-134 | automated |
| SC-135 | Admin | Demo data | Trial org downloads 4 packs | charged:false; allowance unchanged | `frontend/e2e/scenarios/notices.spec.js` › SC-135 | automated |
| SC-136 | Admin | Demo data | API without the LibreOffice pin | DOCX only, pdf_note shown, generator.pdf false | `frontend/e2e/scenarios/notices.spec.js` › SC-136 | automated |

## i. MySpace chat

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-240..263 | Preparer | Demo data, one bundle | 24 phrasings incl. typos (valdiate, repositry), Hinglish (kab hai, banao, galti dikhao, kya missing hai) and an off-topic line | Each maps to its card: returns, applicability, validation, missing, explain, upload, bundles, summary, runstart, fallback | `frontend/e2e/scenarios/myspace.spec.js` › SC-240..263 | automated |
| SC-264 | Preparer | Demo data | 'prepare registers' then chips | Asks period and location; ends in an applicability card for Pune, Sep 2026 | `frontend/e2e/scenarios/myspace.spec.js` › SC-264 | automated |
| SC-265 | Preparer | Demo data | 'validate' then type 'Aug 2026' | Clarify then validation card | `frontend/e2e/scenarios/myspace.spec.js` › SC-265 | automated |
| SC-266 | Preparer | Demo data | Rail return → Mark as filed | Inline card, filed with reference (404 fixed, PG-22) | `frontend/e2e/scenarios/myspace.spec.js` › SC-266 | automated |
| SC-267 | Preparer | Demo data | Sidebar items on MySpace and elsewhere | Inline on MySpace; navigates elsewhere | `frontend/e2e/scenarios/myspace.spec.js` › SC-267 | automated |
| SC-268 | Preparer | Demo data | Ctrl-click a menu item | New tab opens the page; conversation unchanged | `frontend/e2e/scenarios/myspace.spec.js` › SC-268 | automated |
| SC-269 | Preparer | Demo data | Reload | History under 'Earlier' | `frontend/e2e/scenarios/myspace.spec.js` › SC-269 | automated |
| SC-270 | Preparer | Demo data | Clear history (Keep, then Delete) | Only this user's transcript deleted; stays cleared | `frontend/e2e/scenarios/myspace.spec.js` › SC-270 | automated |

## j. Roles

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-140 | company_admin | Own org, members added | Open MySpace and read the sidebar | Exactly the MENU_CONFIG menu items whose server-known capabilities are granted, in order | `frontend/e2e/scenarios/roles.spec.js` › SC-140 | automated |
| SC-141 | preparer | Own org, members added | Open MySpace and read the sidebar | Exactly the MENU_CONFIG menu items whose server-known capabilities are granted, in order | `frontend/e2e/scenarios/roles.spec.js` › SC-141 | automated |
| SC-142 | reviewer | Own org, members added | Open MySpace and read the sidebar | Exactly the MENU_CONFIG menu items whose server-known capabilities are granted, in order | `frontend/e2e/scenarios/roles.spec.js` › SC-142 | automated |
| SC-143 | auditor | Own org, members added | Open MySpace and read the sidebar | Exactly the MENU_CONFIG menu items whose server-known capabilities are granted, in order | `frontend/e2e/scenarios/roles.spec.js` › SC-143 | automated |
| SC-144 | location_user | Own org, members added | Open MySpace and read the sidebar | Exactly the MENU_CONFIG menu items whose server-known capabilities are granted, in order | `frontend/e2e/scenarios/roles.spec.js` › SC-144 | automated |
| SC-145 | company_user | Own org, members added | Open MySpace and read the sidebar | Exactly the MENU_CONFIG menu items whose server-known capabilities are granted, in order | `frontend/e2e/scenarios/roles.spec.js` › SC-145 | automated |
| SC-146 | Demo personas | Own org | Same check for admin/preparer/reviewer/auditor/location demo users (read only) | Each sees its menu | `frontend/e2e/scenarios/roles.spec.js` › SC-146 | automated |
| SC-147 | Each non-admin role | Own org | 10 mutations (locations, notice data, members, checkout, sample, validations, bundles, notices, return status, generate) | 403 with the capability when not granted; success when granted | `frontend/e2e/scenarios/roles.spec.js` › SC-147 | automated |
| SC-148 | location_user | Own org | Locations, dataset, bundles, returns, notice data, packs, sample, UI | Only Bengaluru; others 404/403 out_of_scope | `frontend/e2e/scenarios/roles.spec.js` › SC-148 | automated |
| SC-149 | auditor | Own org | Data, documents, notices, returns, notice data, people, locations pages | Actions disabled or hidden (Returns and Locations fixed) | `frontend/e2e/scenarios/roles.spec.js` › SC-149 | automated |
| SC-150 | auditor on a trial org | Own org | Download an uncharged bundle | 403; allowance unchanged | `frontend/e2e/scenarios/roles.spec.js` › SC-150 | automated |
| SC-151 | admin | Own org | Change a role; demote/remove self; location user without locations | Saved; 403/409; 400 invalid_location_ids | `frontend/e2e/scenarios/roles.spec.js` › SC-151 | automated |

## k. Tenancy

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-160 | Second organisation | Org A has data of every kind | Org B tries bundle, ZIP, item PDF, list | 404 (422 for a pack naming A's location); nothing leaks into lists | `frontend/e2e/scenarios/tenancy.spec.js` › SC-160 | automated |
| SC-161 | Second organisation | Org A has data of every kind | Org B tries dataset, location read/update/delete, validation and bundle with A's ids | 404 (422 for a pack naming A's location); nothing leaks into lists | `frontend/e2e/scenarios/tenancy.spec.js` › SC-161 | automated |
| SC-162 | Second organisation | Org A has data of every kind | Org B tries return status, generate, generation, file, calendar | 404 (422 for a pack naming A's location); nothing leaks into lists | `frontend/e2e/scenarios/tenancy.spec.js` › SC-162 | automated |
| SC-163 | Second organisation | Org A has data of every kind | Org B tries notices pack, ZIP, file, notice data read/write, pack with A's location | 404 (422 for a pack naming A's location); nothing leaks into lists | `frontend/e2e/scenarios/tenancy.spec.js` › SC-163 | automated |
| SC-164 | Second organisation | Org A has data of every kind | Org B tries MySpace conversation and clear | 404 (422 for a pack naming A's location); nothing leaks into lists | `frontend/e2e/scenarios/tenancy.spec.js` › SC-164 | automated |
| SC-165 | Second organisation | Org A has data of every kind | Org B tries members list, patch, delete | 404 (422 for a pack naming A's location); nothing leaks into lists | `frontend/e2e/scenarios/tenancy.spec.js` › SC-165 | automated |
| SC-166 | Second organisation | Org A has data of every kind | Org B tries A's dataset and notice-data links in the browser | 404 (422 for a pack naming A's location); nothing leaks into lists | `frontend/e2e/scenarios/tenancy.spec.js` › SC-166 | automated |

## l. Billing

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-170 | Admin / finance | Demo data | Buy Basic for 1 month in Billing | 201, 28 × ₹20 × 1 + 18% = ₹660.80, TEST-INV number, tier basic | `frontend/e2e/scenarios/billing.spec.js` › SC-170 | automated |
| SC-171 | Admin / finance | Demo data | Buy Premium for 3 months | Hand-worked amount, entitlement premium | `frontend/e2e/scenarios/billing.spec.js` › SC-171 | automated |
| SC-172 | Admin / finance | Demo data | Buy Platinum for 12 months | Hand-worked amount, entitlement platinum | `frontend/e2e/scenarios/billing.spec.js` › SC-172 | automated |
| SC-173 | Admin / finance | Demo data | Same Idempotency-Key twice; different body | Replayed order; 409 idempotency_key_reused; bad key 400 | `frontend/e2e/scenarios/billing.spec.js` › SC-173 | automated |
| SC-174 | Admin / finance | Demo data | headcount 1 and 100 in the request; invalid plans | Server headcount 28 used unless higher; 422 per code | `frontend/e2e/scenarios/billing.spec.js` › SC-174 | automated |
| SC-175 | Admin / finance | Demo data | 402 → Compare plans → buy Premium → rerun | Premium checks run | `frontend/e2e/scenarios/billing.spec.js` › SC-175 | automated |
| SC-176 | Admin / finance | Demo data | Billing total before purchase | Expected failure PG-19: page shows unit price × months | `frontend/e2e/scenarios/billing.spec.js` › SC-176 | automated (expected failure) |

## l. Billing (online payment, fake gateway)

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-220 | Admin | Private API with synthetic Razorpay keys and a fake gateway | Payment config with gateway keys | online, razorpay, key id, bank transfer | `frontend/e2e/scenarios/payments.spec.js` › SC-220 | automated |
| SC-221 | Admin | Private API with synthetic Razorpay keys and a fake gateway | Order → signed checkout callback (twice) | Amount = quote in paise; paid invoice; credits once | `frontend/e2e/scenarios/payments.spec.js` › SC-221 | automated |
| SC-222 | Admin | Private API with synthetic Razorpay keys and a fake gateway | Forged signature; malformed reference | 400, nothing credited | `frontend/e2e/scenarios/payments.spec.js` › SC-222 | automated |
| SC-223 | Admin | Private API with synthetic Razorpay keys and a fake gateway | Webhook first, replay, then browser | One invoice, credited once | `frontend/e2e/scenarios/payments.spec.js` › SC-223 | automated |
| SC-224 | Admin | Private API with synthetic Razorpay keys and a fake gateway | Webhook bad signature; no event id | 401; 400 | `frontend/e2e/scenarios/payments.spec.js` › SC-224 | automated |
| SC-225 | Admin | Private API with synthetic Razorpay keys and a fake gateway | payment.failed | Intent failed; nothing credited | `frontend/e2e/scenarios/payments.spec.js` › SC-225 | automated |
| SC-226 | Admin | Private API with synthetic Razorpay keys and a fake gateway | Amount or currency mismatch | amount_mismatch; nothing credited | `frontend/e2e/scenarios/payments.spec.js` › SC-226 | automated |
| SC-227 | Admin | Private API with synthetic Razorpay keys and a fake gateway | Refund | Credits taken back | `frontend/e2e/scenarios/payments.spec.js` › SC-227 | automated |
| SC-228 | Admin | Private API with synthetic Razorpay keys and a fake gateway | Gateway down | 502 gateway_unavailable | `frontend/e2e/scenarios/payments.spec.js` › SC-228 | automated |
| SC-229 | Admin | Private API with synthetic Razorpay keys and a fake gateway | Other org verifies | 404 | `frontend/e2e/scenarios/payments.spec.js` › SC-229 | automated |
| SC-230 | Admin | Private API with synthetic Razorpay keys and a fake gateway | No keys (main stack) | Not configured; 503 | `frontend/e2e/scenarios/payments.spec.js` › SC-230 | automated |

## m. Library and coverage

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-180 | Prospect / preparer | — | Library filters state, regime, Act, search | Counts equal the API | `frontend/e2e/scenarios/library-public.spec.js` › SC-180 | automated |
| SC-181 | Prospect / preparer | — | Format detail | Columns and 'need data' count | `frontend/e2e/scenarios/library-public.spec.js` › SC-181 | automated |
| SC-182 | Prospect / preparer | — | Blank preview PDF | Renders (fixed: was 502 INVALID_PERIOD); anonymous 401 | `frontend/e2e/scenarios/library-public.spec.js` › SC-182 | automated |
| SC-183 | Prospect / preparer | — | Coverage counts | By state and Act equal /library counts | `frontend/e2e/scenarios/library-public.spec.js` › SC-183 | automated |
| SC-184 | Prospect / preparer | — | Unknown format id | Not found | `frontend/e2e/scenarios/library-public.spec.js` › SC-184 | automated |
| SC-M2 (701) | — | Catalogue files | Every catalogue format via /library/{id} | Same identity, known Act/state, valid regime, unique column keys, valid bindings | `frontend/e2e/scenarios/matrix.spec.js` › SC-M2 <format id> | automated |

## e. Applicability and regimes

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-M1 (540) | Preparer | Demo dataset | 36 states/UTs × 5 establishment types × Oct 2025 / Nov 2025 / Sep 2026 | Every applicable format: own state or Central, fits the type, matches the regime of the period, has a reason | `frontend/e2e/scenarios/matrix.spec.js` › SC-M1 <state> · <type> · <period> | automated |

## n. Responsive and accessibility

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-280 | Any | — | 390×844 phone: landing, sign-in, MySpace, data, documents, returns — no horizontal scroll | No overflow / reachable / visible focus / no serious violations | — | planned (G): not run — the shared box was overloaded (coordinator stop); @axe-core/playwright not added yet |
| SC-281 | Any | — | 820×1180 iPad portrait, same screens | No overflow / reachable / visible focus / no serious violations | — | planned (G): not run — the shared box was overloaded (coordinator stop); @axe-core/playwright not added yet |
| SC-282 | Any | — | Keyboard-only run (Tab/Enter/Space) to a generated bundle | No overflow / reachable / visible focus / no serious violations | — | planned (G): not run — the shared box was overloaded (coordinator stop); @axe-core/playwright not added yet |
| SC-283 | Any | — | Visible focus on every interactive element | No overflow / reachable / visible focus / no serious violations | — | planned (G): not run — the shared box was overloaded (coordinator stop); @axe-core/playwright not added yet |
| SC-284 | Any | — | axe-core scan of the main screens | No overflow / reachable / visible focus / no serious violations | — | planned (G): not run — the shared box was overloaded (coordinator stop); @axe-core/playwright not added yet |

## o. Resilience

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-290 | Preparer | Private stack | S | Error state with Retry / item failure reason | — | planned (G): deferred by the coordinator's stop on full runs (helpers startApi/stop exist in lib.js) |
| SC-291 | Preparer | Private stack | A | Error state with Retry / item failure reason | — | planned (G): deferred by the coordinator's stop on full runs (helpers startApi/stop exist in lib.js) |

## o. Resilience and scale

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-292 | Preparer | Private API | 500/1,000-employee dataset: upload, validate, bundle with timings | Within budget | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-206 | automated (1,000 employees: upload 0.87–2.9 s) |

## b2. Onboarding at scale

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-200 | Company admin | Private API (fresh DATA_DIR) | Bulk upload 1 location | 201 | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-200 | automated |
| SC-201 | Company admin | Private API (fresh DATA_DIR) | Bulk upload 1,000 mixed locations | All types and 12 states; multi-type site | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-201 | automated |
| SC-202 | Company admin | Private API (fresh DATA_DIR) | Bulk upload 10,000 locations | 201 in ~19 s; list 0.2 s | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-202 | automated |
| SC-203 | Company admin | Private API (fresh DATA_DIR) | Re-upload the same file | Nothing duplicated (422 per row) | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-203 | automated |
| SC-204 | Company admin | Private API (fresh DATA_DIR) | Re-upload is an idempotent success | Expected failure PG-20 | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-204 | automated (expected failure) |
| SC-205 | Company admin | Private API (fresh DATA_DIR) | Bad rows | Per-row report, nothing saved; missing column | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-205 | automated |
| SC-206 | Company admin | Private API (fresh DATA_DIR) | Employees for 1,000 locations | 1,000 employees across 1,000 locations | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-206 | automated |
| SC-207..212 | Company admin | Private API (fresh DATA_DIR) | Bundle per type: S&E, factory, contractor, BOCW, multi-type, factory under the Codes | Expected Acts apply and are generated | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-207..212 | automated |
| SC-213 | Company admin | Private API (fresh DATA_DIR) | Several contractors on a site | Kept on the profile | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-213 | automated |
| SC-214 | Company admin | Private API (fresh DATA_DIR) | Appropriate government central vs state | Central CLRA formats vs state ones | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-214 | automated |
| SC-215 | Company admin | Private API (fresh DATA_DIR) | ISMW site vs plain contractor site | ISMW formats or explicit gap only for the ISMW site | `frontend/e2e/scenarios/onboarding-scale.spec.js` › SC-215 | automated |

## p. Public site

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-190 | Visitor | — | Landing CTAs and 'See how it works' | Each reaches its page/anchor | `frontend/e2e/scenarios/library-public.spec.js` › SC-190 | automated |
| SC-191 | Visitor | — | Pricing | Four tiers from /plans, illustrative | `frontend/e2e/scenarios/library-public.spec.js` › SC-191 | automated |
| SC-192 | Visitor | — | Help | Readable without sign-in | `frontend/e2e/scenarios/library-public.spec.js` › SC-192 | automated |
| SC-193 | Visitor | — | Crawl internal links | No broken route or anchor; no page errors | `frontend/e2e/scenarios/library-public.spec.js` › SC-193 | automated |
| SC-194 | Visitor | — | Unknown address | Back to the landing page | `frontend/e2e/scenarios/library-public.spec.js` › SC-194 | automated |

## Product journeys

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| PR-01 | Demo personas | Shared stack | Discover | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-01 | automated |
| PR-02 | Demo personas | Shared stack | Register and onboard | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-02 | automated |
| PR-03 | Demo personas | Shared stack | Data, library, blank format | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-03 | automated |
| PR-04 | Demo personas | Shared stack | Validation tiers, checkout, Platinum | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-04 | automated |
| PR-05 | Demo personas | Shared stack | Bundles | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-05 | automated |
| PR-06 | Demo personas | Shared stack | Own data with an error | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-06 | automated |
| PR-07 | Demo personas | Shared stack | Denied access | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-07 | automated |
| PR-08 | Demo personas | Shared stack | Returns and reminders | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-08 | automated |
| PR-09 | Demo personas | Shared stack | People and access | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-09 | automated |
| PR-10 | Demo personas | Shared stack | Roles | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-10 | automated |
| PR-11 | Demo personas | Shared stack | MySpace | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-11 | automated |
| PR-12 | Demo personas | Shared stack | Notices | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-12 | automated |
| PR-13 | Demo personas | Shared stack | Consultant and contractor (A) | See docs/project/PRODUCT_WALKTHROUGH.md | `frontend/e2e/product-journey.spec.js` › PR-13 | automated |
| PR-14 | Phase-2 personas | Shared stack | Review and delivery (B) | Owner journey | `frontend/e2e/review-delivery.spec.js` › PR-14 | automated |
| PR-15 | Phase-2 personas | Shared stack | Map your own file (B) | Owner journey | `frontend/e2e/review-delivery.spec.js` › PR-15 | automated |
| PR-16 | Phase-2 personas | Shared stack | Managed service (C) | Owner journey | `frontend/e2e/managed-service.spec.js` › PR-16 | automated |
| PR-17 | Phase-2 personas | Shared stack | Governance (D) | Owner journey | `frontend/e2e/governance-journey.spec.js` › PR-17 | automated |
| PR-18 | Phase-2 personas | Shared stack | Administration (E) | Owner journey | `frontend/e2e/admin-journey.spec.js` › PR-18 | automated |

## i2. Mapping loop (RUN05/RUN06)

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| SC-300 | Preparer | Own org with one location | Upload a client CSV with non-canonical headers | Proposals by source: dictionary, canonical, suggestion; unmatched and ambiguous left open; precedence listed | `frontend/e2e/scenarios/mapping-loop.spec.js` › SC-300 | automated |
| SC-301 | Preparer | Own org with one location | Decide the ambiguous column, leave one unused, add an org synonym | Synonym becomes the proposal source | `frontend/e2e/scenarios/mapping-loop.spec.js` › SC-301 | automated |
| SC-302 | Preparer | Own org with one location | Convert; save as template v1 | Dataset with the mapped figures; template v1 | `frontend/e2e/scenarios/mapping-loop.spec.js` › SC-302 | automated |
| SC-303 | Preparer | Own org with one location | Upload a similar file | 100% header-overlap match offered; every column pre-mapped from the template | `frontend/e2e/scenarios/mapping-loop.spec.js` › SC-303 | automated |
| SC-304 | Preparer | Own org with one location | Upload a revised file (renamed, dropped, added) | Drift lists missing_in_file and new_in_file; only those columns need a decision; synonym reused | `frontend/e2e/scenarios/mapping-loop.spec.js` › SC-304 | automated |
| SC-305 | Preparer | Own org with one location | Save v2, compare v1/v2, restore v1 | Changes listed; v3 equals v1; stale version 409 | `frontend/e2e/scenarios/mapping-loop.spec.js` › SC-305 | automated |
| SC-306 | Preparer | Own org with one location | Convert the revised file and validate | Dataset with both employees; no arithmetic findings | `frontend/e2e/scenarios/mapping-loop.spec.js` › SC-306 | automated |

## i0. Golden journey (release gate)

| ID | Persona | Preconditions | Steps | Expected result | Test | Status |
|---|---|---|---|---|---|---|
| GJ-01 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Sign up; bulk-onboard 2 companies, 4 locations (factory, S&E office, contractor site with 2 contractors, central-sphere site), contractors, registrations; upload again | Counts 2/4/3; entity, state and appropriate government per location; contractors on the profile; re-upload all unchanged | `frontend/e2e/golden-journey.spec.js` › GJ-01; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-01 | automated |
| GJ-02 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Tailored template; upload a client CSV; add organisation synonyms; try a synonym for an ambiguous header; save a template | Dictionary proposals; synonyms become the source; ambiguous label 422; template gate complete | `frontend/e2e/golden-journey.spec.js` › GJ-02; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-02 | automated |
| GJ-03 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Upload a revised file (renamed, dropped, added) | Template matched ≥ 80%; drift lists the changes; only the new columns undecided; converted with provenance | `frontend/e2e/golden-journey.spec.js` › GJ-03; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-03 | automated |
| GJ-04 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Validate at Free, Basic, Premium, Platinum | Every figure reconciles; deeper tiers listed as not run; checks grow with the tier; no zone, registration or arithmetic finding contradicted by the data | `frontend/e2e/golden-journey.spec.js` › GJ-04; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-04 | automated |
| GJ-05 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Generate scope; read applicability and the why view | Acts per location; Central CLRA formats at the central-sphere site, Tamil Nadu formats at the state site; why names triggers and regime | `frontend/e2e/golden-journey.spec.js` › GJ-05; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-05 | automated |
| GJ-06 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Preview the month for all locations and the contractor pack per contractor; render one contractor's pack; open its CLRA Form XXVII (the API twin renders the whole month) | All 4 locations and 3 contractors; equal packs for the two contractors at one site; own folder; the register lists only that contractor's workers; rows and totals reconcile | `frontend/e2e/golden-journey.spec.js` › GJ-06; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-06 | automated |
| GJ-07 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Generate every return of the month; run qa/verify_ecr.py | ECR, ESIC and PT totals reconcile; LWF 422 not supported; 8 ECR member lines verified independently | `frontend/e2e/golden-journey.spec.js` › GJ-07; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-07 | automated |
| GJ-08 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Notices pack for all locations | Files for every location; ZIP downloads | `frontend/e2e/golden-journey.spec.js` › GJ-08; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-08 | automated |
| GJ-09 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Advisory report in each version (payroll, compliance, management), JSON and PDF; an unknown version | Cited paragraphs with recommendations, penalties with sources, next steps with owners; no employee data for management; each PDF; 400 for an unknown version | `frontend/e2e/golden-journey.spec.js` › GJ-09; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-09 | automated |
| GJ-10 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Request missing bank IFSC; another member answers; accept | 8 items; new dataset version v2 with the answers; the original unchanged | `frontend/e2e/golden-journey.spec.js` › GJ-10; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-10 | automated |
| GJ-11 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Deliver before approval; self-approve; approve as the reviewer; deliver by link; download | 409; 403 maker-checker; approved; shared page; download hash = bundle hash; one link receipt | `frontend/e2e/golden-journey.spec.js` › GJ-11; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-11 | automated |
| GJ-12 | Company admin, preparer, reviewer, external recipient | Private stack, fresh org, synthetic group | Preparer tries to lock; the approver locks; lock again; export the binder; verify the audit chain | 403; 201 by the approver with the bundle hash; 409; every register and return in the binder with matching hashes; audit verifies; pack.lock recorded | `frontend/e2e/golden-journey.spec.js` › GJ-12; `backend/platform/golden_flow_test.go` › TestGoldenFlow/GJ-12 | automated |

## Owner sitemap screens (106 ids in the sitemap text; 104 in the crosswalk count)

Source: `docs/design/owner-rr/register and returns sitemap.txt` and `docs/project/SITEMAP_CROSSWALK.md`. A screen counts as automated where a scenario or journey exercises it; otherwise it is planned with its owning workstream.

| Scenario | Screen id | Screen | Owner | Covered by | Status |
|---|---|---|---|---|---|
| SC-S001 | CL-AUTH-01 | Login / OTP | E | auth.spec.js SC-004..011 (OTP blocked) | automated |
| SC-S002 | CL-TEN-01 | Tenant switcher | A | — | planned (A) |
| SC-S003 | CL-TEN-02 | Create group | A | — | planned (A) |
| SC-S004 | CL-USR-01 | Users and roles | E | roles.spec.js SC-140..151 | automated |
| SC-S005 | CL-NTF-01 | Notifications centre | E | — | planned (E) |
| SC-S006 | CL-ACT-01 | Activity log | E | admin-journey.spec.js PR-18 | automated |
| SC-S007 | CL-COMP-01 | Companies list | A | product-journey PR-13 | automated |
| SC-S008 | CL-COMP-02 | Add/edit company | A | — | planned (A) |
| SC-S009 | CL-COMP-03 | Company settings | A | — | planned (A) |
| SC-S010 | CL-LOC-01 | Locations list | A | onboarding.spec.js SC-024..035 | automated |
| SC-S011 | CL-LOC-02 | Bulk upload locations | A | onboarding-scale.spec.js SC-200..205 | automated |
| SC-S012 | CL-LOC-03 | Location detail | A | onboarding-scale.spec.js SC-213..215 | automated |
| SC-S013 | CL-LOC-04 | Jurisdiction mapping | A | — | planned (A) |
| SC-S014 | CL-LOC-05 | Location mapping resolver | A | — | planned (A) |
| SC-S015 | CL-PROF-01 | Compliance profile | A | — | planned (A) |
| SC-S016 | CL-PROF-02 | Thresholds and applicability inputs | A | — | planned (A) |
| SC-S017 | CL-POL-01 | Policies | A | — | planned (A) |
| SC-S018 | CL-POL-02 | Wage structure notes | A | — | planned (A) |
| SC-S019 | CL-SCOPE-01 | Scope builder | H | — | planned (H) |
| SC-S020 | CL-SCOPE-02 | Scope matrix | H | matrix.spec.js SC-M1 (engine level) | automated |
| SC-S021 | CL-SCOPE-03 | Obligation detail | H | — | planned (H) |
| SC-S022 | DRW-WHY-01 | Why applicable drawer | H | regimes.spec.js (reasons, API level) | automated |
| SC-S023 | DRW-REQ-01 | Data required drawer | H | — | planned (H) |
| SC-S024 | CL-SCOPE-04 | Scope overrides | H | — | planned (H) |
| SC-S025 | CL-SCOPE-05 | Scope change requests | H | — | planned (H) |
| SC-S026 | CL-RUN-00 | Instructions | existing | — | planned (existing) |
| SC-S027 | CL-RUN-01 | Control panel home | existing | validation/bundles suites (run stepper) | automated |
| SC-S028 | CL-RUN-02 | Run setup | existing | regimes.spec.js SC-085 | automated |
| SC-S029 | CL-RUN-03 | Applicability config | H | regimes.spec.js SC-080..085 (read only) | automated |
| SC-S030 | CL-RUN-04 | Template resolver | D | — | planned (D) |
| SC-S031 | CL-RUN-05 | Upload intake | B | data.spec.js SC-040..057, mapping-loop.spec.js SC-300 | automated |
| SC-S032 | CL-RUN-06 | Synonyms dictionary | B | mapping-loop.spec.js SC-301, SC-304 | automated |
| SC-S033 | CL-RUN-07 | Mapping manager | B | mapping-loop.spec.js SC-300..306 | automated |
| SC-S034 | CL-RUN-08 | Middle layer – employee | B | — | planned (B) |
| SC-S035 | CL-RUN-09 | Middle layer – earnings | B | — | planned (B) |
| SC-S036 | CL-RUN-10 | Middle layer – attendance/leave | B | — | planned (B) |
| SC-S037 | CL-RUN-11 | Middle layer – accident | B | — | planned (B) |
| SC-S038 | CL-RUN-12 | Derive state/location | B | — | planned (B) |
| SC-S039 | CL-RUN-13 | Rule library (run overrides) | F | — | planned (F) |
| SC-S040 | CL-RUN-14 | Run validations | F | validation.spec.js SC-060..067 | automated |
| SC-S041 | CL-RUN-15 | Audit report | F | — | planned (F) |
| SC-S042 | CL-RUN-16 | Register preview | existing | bundles.spec.js SC-100 | automated |
| SC-S043 | CL-RUN-17 | Register preview detail | existing | library-public.spec.js SC-181..182 | automated |
| SC-S044 | CL-RUN-18 | Generate pack (credit-gated) | existing+E | bundles.spec.js SC-090..104 | automated |
| SC-S045 | CL-RUN-19 | Generation log | existing | bundles.spec.js SC-099 (index.csv) | automated |
| SC-S046 | CL-RUN-HIS-01 | Run history | existing | — | planned (existing) |
| SC-S047 | CL-DQ-01 | Data quality and reconciliation report | F | — | planned (F) |
| SC-S048 | CL-EVD-01 | Evidence vault | H | — | planned (H) |
| SC-S049 | CL-MAP-LIB-01 | Mapping templates library | B | mapping-loop.spec.js SC-302..305 | automated |
| SC-S050 | CL-REP-01 | Repository | existing | bundles.spec.js, roles.spec.js SC-149 | automated |
| SC-S051 | CL-REP-02 | Register viewer | H | — | planned (H) |
| SC-S052 | CL-REP-03 | Pack review and approval | B | review-delivery PR-14 | automated |
| SC-S053 | CL-REP-04 | Binder export centre | H | — | planned (H) |
| SC-S054 | CL-RET-01 | Returns calendar | existing | returns.spec.js SC-110..120 | automated |
| SC-S055 | CL-RET-02 | Return workspace | C | managed-service PR-16 | automated |
| SC-S056 | CL-RET-03 | Returns evidence vault | C | — | planned (C) |
| SC-S057 | CL-RET-04 | Returns summary dashboard | C | — | planned (C) |
| SC-S058 | CL-REC-01 | Records workspace | H | — | planned (H) |
| SC-S059 | CL-REC-02 | Upload/replace evidence | H | — | planned (H) |
| SC-S060 | CL-REC-03 | Records binder download | H | — | planned (H) |
| SC-S061 | CL-INS-01 | Compliance score dashboard | H | — | planned (H) |
| SC-S062 | CL-INS-02 | Anomaly/variance report | H | — | planned (H) |
| SC-S063 | CL-INS-03 | Recommendations | H | — | planned (H) |
| SC-S064 | CL-INS-04 | Trends and benchmarking | H | — | planned (H) |
| SC-S065 | CL-TASK-01 | Tasks home | H | — | planned (H) |
| SC-S066 | CL-TASK-02 | Task detail | H | — | planned (H) |
| SC-S067 | CL-TASK-03 | SLA and escalations | H | — | planned (H) |
| SC-S068 | CL-BILL-01 | Plan and subscription | E | billing.spec.js SC-170..176 | automated |
| SC-S069 | CL-BILL-02 | Credits wallet | E | payments.spec.js SC-221..227 | automated |
| SC-S070 | CL-BILL-03 | Usage and consumption report | E | — | planned (E) |
| SC-S071 | CL-BILL-04 | Checkout | E | billing.spec.js, payments.spec.js | automated |
| SC-S072 | CL-BILL-05 | Invoices and GST | E | payments.spec.js SC-223 | automated |
| SC-S073 | CL-BILL-06 | Payment status and receipts | E | payments.spec.js SC-221..229 | automated |
| SC-S074 | CL-BILL-07 | Billing settings | E | — | planned (E) |
| SC-S075 | ADM-DASH-01 | Admin dashboard | E | admin-journey PR-18 | automated |
| SC-S076 | ADM-REL-01 | Release manager | D | governance-journey PR-17 | automated |
| SC-S077 | ADM-AUD-01 | Change log | E | admin-journey PR-18 | automated |
| SC-S078 | ADM-LIB-01 | Master obligation library | D | matrix.spec.js SC-M2 (catalogue) | automated |
| SC-S079 | ADM-LIB-02 | Obligation editor | D | — | planned (D) |
| SC-S080 | ADM-VAR-01 | Variant builder | D | — | planned (D) |
| SC-S081 | ADM-SCOPE-01 | Scope rule config | D | — | planned (D) |
| SC-S082 | ADM-TPL-01 | Template asset library | D | — | planned (D) |
| SC-S083 | ADM-TPL-02 | Template matching config | D | — | planned (D) |
| SC-S084 | ADM-TPL-03 | Template mapping studio | D | governance-journey PR-17 | automated |
| SC-S085 | ADM-TPL-04 | Template test bench | D | governance-journey PR-17 | automated |
| SC-S086 | ADM-TPL-05 | Template versioning and retirement | D | — | planned (D) |
| SC-S087 | ADM-RULE-01 | Rules master library | F | — | planned (F) |
| SC-S088 | ADM-RULE-02 | Rule pack assignment | F | — | planned (F) |
| SC-S089 | ADM-SCORE-01 | Compliance score config | H | — | planned (H) |
| SC-S090 | ADM-ANOM-01 | Anomaly categories config | H | — | planned (H) |
| SC-S091 | ADM-PRC-01 | Plans and subscription config | E | admin-journey PR-18 | automated |
| SC-S092 | ADM-PRC-02 | Credit SKU manager | E | — | planned (E) |
| SC-S093 | ADM-PRC-03 | Credit consumption rules | E | — | planned (E) |
| SC-S094 | ADM-INV-01 | Invoice config | E | — | planned (E) |
| SC-S095 | OPS-CC-01 | Control centre dashboard | C | managed-service PR-16 | automated |
| SC-S096 | OPS-ONB-01 | Onboarding queue | C | — | planned (C) |
| SC-S097 | OPS-SCOPE-01 | Scope exceptions queue | C | — | planned (C) |
| SC-S098 | OPS-TPL-01 | Template resolver queue | C | — | planned (C) |
| SC-S099 | OPS-MAP-01 | Mapping approval queue | C | — | planned (C) |
| SC-S100 | OPS-DATA-01 | Data gap chaser queue | C | — | planned (C) |
| SC-S101 | OPS-VAL-01 | Stop-run failures queue | C | — | planned (C) |
| SC-S102 | OPS-RISK-01 | High risk findings queue | C | — | planned (C) |
| SC-S103 | OPS-RET-01 | Returns overdue queue | C | — | planned (C) |
| SC-S104 | OPS-CLIENT-01 | Client timeline and notes | C | — | planned (C) |
| SC-S105 | OPS-QA-01 | QA and reproduction | C | — | planned (C) |
| SC-S106 | OPS-BILL-01 | Billing support queue | C | — | planned (C) |

## Owner workflow ("Register and Returns Workflow")

| State | Scenario | Owner | Covered by | Status |
|---|---|---|---|---|
| LIB-0..2 | Library draft → review → publish (maker ≠ checker) | D | governance-journey PR-17 | automated |
| CL-0 | Tenant created | A | auth.spec.js SC-002 | automated |
| CL-1 | Company created (KYC) | A | product-journey PR-13 | automated |
| CL-2 | Locations uploaded (hard gate: no scope without locations) | A | onboarding-scale.spec.js SC-200..205, onboarding.spec.js SC-034 | automated |
| CL-3 | Profile and policies (soft gate) | A | — | planned (A) |
| CL-4 | Scope built from a release | H | — | planned (H) |
| CL-5 | Scope overrides with evidence | H | — | planned (H) |
| CL-6 | Billing activated; generation blocked without plan/credits | E | bundles.spec.js SC-102..103, payments.spec.js | automated |
| RUN-0/1 | Run created and set up (period required) | existing | regimes.spec.js SC-085 | automated |
| RUN-2 | Applicability resolved; exclusions need reasons | existing+H | regimes.spec.js, matrix.spec.js SC-M1 | automated |
| RUN-3 | Template readiness (NOT_FOUND blocks preview) | D | regimes.spec.js SC-083b (catalogue gap surfaces as empty register) | automated |
| RUN-4 | Upload intake; parse must succeed | existing+B | data.spec.js SC-041..057 | automated |
| RUN-5 | Mapping approved; reused as a template next month (delta-only prompts) | B | mapping-loop.spec.js SC-300..306 | automated |
| RUN-6 | Middle layer built | B | — | planned (B) |
| RUN-7 | Location/state derived | B | onboarding-scale SC-206 (location names resolve) | automated |
| RUN-8 | Rules locked for the run | F | — | planned (F) |
| RUN-9 | Validations executed; stop-run blocks Clean generation | F | validation.spec.js; onboarding-scale SC-207 (attendance rule blocked an item) | automated |
| RUN-10 | Register readiness computed (missing fields) | existing | bundles.spec.js SC-099 missing counts | automated |
| RUN-11 | Credit precheck; insufficient → checkout | E | bundles.spec.js SC-102 | automated |
| RUN-12/13 | Generation running / generated (reserve, deduct on success) | existing+E | bundles.spec.js SC-090..104 | automated |
| RUN-14 | Locked as final (admin/reviewer, comment in exceptions mode) | H | — | planned (H) |
| RET-0..2 | Return not started → draft prepared → filed (ack required when evidence required) | existing | returns.spec.js SC-111..120 | automated |
| RET-3 | Evidence verified by Ops | C | managed-service PR-16 | automated |
| REC-0..3 | Records/notices evidence missing → uploaded → expiring → replaced | H | notices.spec.js covers notices packs only | automated |
| BILL-0..4 | Subscription inactive → trial → active → credit purchase → consumption | E | billing.spec.js, payments.spec.js, bundles.spec.js SC-102 | automated |

## Security baseline (ENGINEERING_STANDARDS §3)

| ID | Control | Covered by | Status |
|---|---|---|---|
| SEC-01 | argon2id hashing | auth (Go tests) | automated (Go) |
| SEC-02 | Lockout keyed by account+IP | auth.spec.js SC-005 | automated |
| SEC-03 | Session rotation on login | — | planned (phase 3) |
| SEC-04 | Idle and absolute session timeouts | — | planned (phase 3) |
| SEC-05 | MFA/OTP | — | blocked: owner provider approval |
| SEC-06 | Every route declares a capability (test-enforced) | roles.spec.js SC-147 (API matrix) | automated |
| SEC-07 | Tenant isolation on every resource | tenancy.spec.js SC-160..166 | automated |
| SEC-08 | Location scoping server-side | roles.spec.js SC-148 | automated |
| SEC-09 | Maker ≠ checker | governance-journey PR-17, review-delivery PR-14 | automated (other suites) |
| SEC-10 | Strict JSON decoding (unknown fields rejected) | — | planned (phase 3) |
| SEC-11 | Size limits and upload allowlist | data.spec.js SC-050, SC-051 | automated |
| SEC-12 | Macro/active-content rejection | data.spec.js SC-049 | automated |
| SEC-13 | Zip-bomb and cell caps | — | planned (phase 3) |
| SEC-14 | Formula neutralisation / rejection | data.spec.js SC-043 | automated |
| SEC-15 | Security headers (CSP, HSTS, nosniff, frame-ancestors, Referrer/Permissions-Policy) | — | planned (phase 3) |
| SEC-16 | Secure, HttpOnly, SameSite cookies | auth.spec.js SC-006 (HttpOnly, SameSite) | automated |
| SEC-17 | Rate limits per IP/user/org on auth, uploads, generation, public endpoints | auth SC-005 (login only) | planned (others) |
| SEC-18 | Job caps | bundles.spec.js SC-104 | automated |
| SEC-19 | PII masking (Aadhaar, bank, PAN last 4) | data.spec.js SC-048 (Aadhaar) | automated (Aadhaar only) |
| SEC-20 | No PII in logs | — | planned (phase 3) |
| SEC-21 | Tamper-evident audit | admin-journey PR-18 | automated (other suite) |
| SEC-22 | Encryption at rest/in transit; backups | — | planned (phase 3) |
| SEC-23 | Secrets via env; gitleaks in CI | — | planned (phase 3) |
| SEC-24 | Pinned renderers (sha256), no network | notices SC-136 (unpinned → no PDF) | automated |
| SEC-25 | CSRF on every mutation | auth.spec.js SC-009 | automated |
| SEC-26 | Payment signatures and webhook idempotency | payments.spec.js SC-222..224 | automated |

## Latency budgets (ENGINEERING_STANDARDS §4)

Measured budgets need the reference container, a 1,000-employee dataset and 50 concurrent users (`qa/perf/`, phase 3). Single-run timings from this suite are recorded in the scenario artifacts (`scale-timings.jsonl`).

| ID | Budget | Status |
|---|---|---|
| LAT-01 | Authenticated read API (single resource) p95 ≤ 120 ms | planned (phase 3) |
| LAT-02 | List API p95 ≤ 200 ms | planned (phase 3) (10,000 locations listed in 0.19–0.22 s once, SC-202) |
| LAT-03 | Upload + parse 1,000-employee workbook ≤ 4 s | planned (phase 3) (single run 0.87–2.9 s, SC-206) |
| LAT-04 | Full validation 1,000 employees ≤ 3 s | planned (phase 3) |
| LAT-05 | Bundle of 30 registers ≤ 60 s, first item ≤ 5 s | planned (phase 3) (16 registers took 38 s on the dev box) |
| LAT-06 | Landing LCP ≤ 2.0 s; JS ≤ 250 KB gzip | planned (phase 3) |

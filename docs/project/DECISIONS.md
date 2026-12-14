# Records — decision log

Each decision records the date, context, choice, alternatives and who owns any open question. Decisions marked **Pending owner** need a named business, legal or security approver; engineering defaults are recorded but are not approvals.

| ID | Date | Decision | Reason / evidence | Status |
|---|---|---|---|---|
| D-001 | 2026-10-18 | The handover `source/` tree is the code baseline. It is imported unmodified into the repository root (commit `fab4b21`), with handover requirements in `docs/handover/` and the visual prototype in `docs/visual-reference/`. | `git ls-remote` showed only `main` at the initial README commit `824ab4d`; nothing to merge or preserve beyond that README. All 340 manifest entries hash-verified (`MANIFEST.json` SHA-256 `3503fb71…`). | Engineering, done |
| D-002 | 2026-10-18 | Work happens on branch `records/baseline-and-pilot`. Nothing is pushed until the owner explicitly authorises a push. | Handover forbids unverified publication; system policy requires branch work. | Awaiting owner authorisation to push |
| D-003 | 2026-10-18 | Keep the stack (Go API, Vue 3/Quasar/Vite, PostgreSQL). No rewrite. | Baseline builds and its suites run in this container (see `BASELINE_EVIDENCE.md`). No evidence that reuse is unsound. | Engineering, done |
| D-004 | 2026-10-18 | The PyMuPDF-based legacy renderer (`backend/render`) is **not** provisioned or run. PyMuPDF is not installed in this container. Tests that invoke it stay excluded. | Dependency hold in `DEPENDENCIES.md` (version, security and licence review outstanding). | Pending owner: dependency approval |
| D-005 | 2026-10-18 | Form T source-output and preview workers remain disabled; no pin is relaxed or invented. | `PENDING_SOURCE_WORKER_FREEZE`; worker bundles absent from handover. | Blocked on external bundle |
| D-006 | 2026-10-18 | Native PostgreSQL verification uses a disposable local PostgreSQL 16.15 cluster on loopback (`127.0.0.1:55432`) with a development-only password. Not a deployment and holds no client data. | Needed to turn "native tests skipped" into executed evidence. | Engineering |
| D-007 | 2026-10-18 | Add a second PDF engine, `RECORDS_PDF_ENGINE=chromium`, alongside the held PyMuPDF path. openpyxl (not held) still fills the Gazette workbook. Go reads that workbook and writes controlled, escaped HTML that reproduces the `direct_pdf.py` page plan, with pinned fonts embedded as `data:` URIs and a strict CSP. Headless Chromium prints it to PDF. The PDF fails closed unless page count, page sizes and embedded font names match. If the variable is unset, behaviour is unchanged. | PyMuPDF is held (AGPL/commercial licence, security review). Chromium is BSD-licensed, already present, and shapes Kannada with HarfBuzz so text stays searchable. No pin was relaxed. Known differences are listed in `backend/render/README.md`. | **Pending owner**: production dependency approval for Chromium, and the PyMuPDF decision (B-03) |
| D-008 | 2026-10-18 | Output rows print quantity fields without the exact-scale zero padding: `26.000000` → `26`, and `750.500000` → `750.50`, with rates keeping at least 2 decimals. Canonical facts keep scale 6. This never rounds. | The independent verifier found that the register printed `26.000000` days and `1000.000000` rates. Those values are numerically exact but not faithful to the source or readable. | Engineering default. **Pending** form reviewer confirmation of the printed number format |
| D-009 | 2026-10-18 | The first vertical slice targets the existing **CLRA Form XVII draft** template (labelled unqualified), not Karnataka Form T. | The approved bilingual Form T specimen and the worker bundles are absent (B-01, B-02). Form XVII is the only register template already in the source. | Engineering. Form T stays the first qualification target once B-01/B-02 are resolved |
| D-010 | 2026-10-18 | The container runs Chromium without its internal sandbox only under an explicit operator acknowledgement (`RECORDS_CHROMIUM_NO_SANDBOX=acknowledged-controlled-html`), which the demo compose file sets. Without it, rendering fails closed. | Docker's default seccomp profile blocks the user namespaces the sandbox needs for a non-root user. This was verified: "No usable sandbox", with every item failed closed. The alternatives (`--cap-add SYS_ADMIN`, `seccomp=unconfined`) loosen the whole container. Chromium only prints Go-generated, escaped, script-free HTML under a strict CSP with networking disabled. The container is non-root, read-only and has no-new-privileges. Manifests record `chromium_sandbox: false`. | **Pending security review.** For production, prefer a custom seccomp profile that permits the sandbox. |
| D-011 | 2026-10-18 | Register formats follow each state's final Labour Code rules date. Calculations follow the Codes from 21 Nov 2025. | Research (MoLE FAQ): existing rules and forms continue, to the extent consistent with the Codes, until a state's final rules. For the four demo states only drafts were found. | Engineering, based on research. **Pending legal review.** Format selection superseded by D-015 (owner instruction). |
| D-012 | 2026-10-18 | The PF/ESI inspection packs contain wage registers, muster-cum-wage rolls and employee registers, plus PF/ESI statements and the accident book (ESI). They do not include fines, advances, deductions, overtime or leave registers. | Output review showed the earlier preset pulled in every Payment of Wages register. | Engineering. **Pending SME confirmation.** |

## D-013 Owner UI/UX menus bundle is the navigation authority (2026-10-18)
The owner supplied `Records_UI_UX_Menus_Bundle_2026-10-18.zip` after reporting the sidebar was wrong.
It is stored at docs/design/Records_UI_UX/ and supersedes docs/visual-reference for menus, routes,
tokens and typography. Phase 1 implements the public, MySpace, company/consultant/contractor, review
and audit menus with server-enforced roles and capabilities (docs/project/CONTRACTS_ROLES.md). The
50 specified screens are either wired to a real API or render the spec's Unavailable state with a
reason; no screen shows invented data. Karma operations, governance/builder and platform
administration roles are phase 2. No member invitation email is sent (needs permission).

## D-014 MySpace is chat-first with a rule-based NLP assistant (2026-10-19)
The owner asked for MySpace to be "majorly chat based and bit of menu based work happening in middle" and
confirmed "yes rule based NLP". The assistant parses intents and entities (period, location, zone, inspection
type) with deterministic rules, and answers only with cards built from the workspace API. Actions that change
data or spend entitlements (generating a bundle) require an explicit click. Conversations are stored per user
and org on the server. No AI service is connected: that would send client data to a third party and needs
separate permission. The UI says so under the composer.

## D-015 Register format regime follows the owner's Karma Registers Pack guide (2026-10-19)
Source: the owner-supplied Karma Registers Pack v1.0, `Registers/README.md` §3 and §4 (Karma Registers v1.0
18-10-2026). Quoted: "the Codes commenced 21-11-2025. Central Code Rules (CoW G.S.R. 343(E), IR 342(E), SS 344(E),
OSH 345(E)) apply from 08-05-2026 and superseded the old central rules. Where a state has not finalised its Code
rules, use the Central Code format as interim practice (stated in the footer/period text) and keep old-law
registers for historical periods." and "months ending on/before 20-11-2025 = old law".
This is the owner's instruction, recorded as such. It is not legal advice and nothing here is legal verification.

Implemented in `backend/compliance/resolve.go` (`Resolve`, `basisFor`), replacing D-011's behaviour of keeping
pre-code state formats after the Codes when no state final rules were recorded:
- Wage months ending on/before 20-11-2025: old-law formats. 2025-11 (contains 21-11-2025) stays a transition month
  offering both sets, flagged, as before.
- Later months, per state and Code: the state's own Labour Code formats once its final rules are in force on or
  before the first day of the wage month (`code_rules.final`, jurisdiction = state, category = Code act code).
  Otherwise the Central Code format, with "Central fallback — interim practice per owner guide" and the exact
  reason (no final rules recorded / state draft not used / final but not yet in force / final from a later date) on
  every applicability row. State draft formats are listed as `not_applicable` ("State draft not used"). Old-law
  formats do not apply; an old-law Act whose Code has no applicable format is reported as `format_not_supplied`.
- The 13 state final-rules dates are taken from the pack's file-name statuses and sheets, provenance
  `owner_supplied_unverified` (`params.v1.json`; table in `docs/research/KARMA_PACK_COVERAGE.md`). Where no date is
  printed, the date is used only when the label says "in-force-on-publication" and the rules line states the gazette
  or notification date (Bihar CoW 01-07-2026, Uttarakhand IR 25-08-2026). Not treated as in force: Mizoram SS
  ("final-not-yet-in-force-date-to-be-notified"), Ladakh OSH ("final", no date), Tripura OSH ("unclear ...").
  A final date inside a wage month (Bihar OSH 19-12-2025) applies from the next full month.
- Central old-law formats apply to central-sphere establishments; for state locations only the Payment of Bonus
  formats apply (pack note: "Payment of Bonus Rules 1975 are central rules applicable in all states").
- Tests: `backend/compliance/regime_karma_test.go`, updated `TestResolvePrePostCode`, `TestResolveAfterStateFinalRules`.

Open for the owner: (1) the guide files State Shops & Establishments registers under old laws, so they stop after
20-11-2025 although S&E Acts are state Acts the Codes do not repeal; (2) central-sphere establishments are not
modelled on a location; (3) the Central Code formats state "applicable from 08-05-2026" but are used as interim
practice from 21-11-2025, as the pack's master workbook does. **Pending legal review.**


## D-016 Notices pack: LibreOffice headless, pinned by SHA-256, for DOCX → PDF (2026-10-19)
Statutory display notices and abstracts come from the owner-supplied "Records — Abstracts & Notices pack v1.0"
(`formats/notices_karma_v1.0`, free add-on with the subscription). Its Word mail-merge templates are filled in Go
(`backend/notices`); the PDFs are made by LibreOffice headless, the same engine the pack itself was built and
QA-rendered with. The pack's Python tools are never executed.

- Pin: `RECORDS_SOFFICE_PATH` (absolute path of the executable, symlinks resolved) and `RECORDS_SOFFICE_SHA256`
  (64 lowercase hex) are both mandatory, as for Chromium (D-007). The binary is hashed at start-up and re-hashed
  before every run. Pin the ELF `program/soffice.bin` rather than the `soffice` shell wrapper, so the pin covers the
  code that runs; as with Chromium it covers the main executable only, so the installation must be root-owned and
  read-only. Without both variables, or on a mismatch, packs still contain the filled DOCX files and every row of
  `GENERATION_REPORT.csv` says "PDF engine unavailable: …" (no PDF is produced from an unpinned binary).
- Run: `soffice.bin --headless --norestore --nolockcheck -env:UserInstallation=file:///<tmp>/profile --convert-to pdf
  --outdir <tmp>/out <files>`, one run per location, in a fresh temporary directory with its own profile and
  fontconfig cache, a minimal environment (no proxy variables, `HOME`/`TMPDIR` inside the temp dir), a timeout
  (4 min + 20 s per file) and a process-group kill. A first run on a fresh profile may only initialise it (exit 81);
  it is retried once.
- Inputs: only DOCX files generated by `backend/notices` from templates whose SHA-256 matches
  `formats/notices_karma_v1.0/SOURCE_MANIFEST.json`. When the pack is loaded every template is rejected if it has a
  macro/OLE/ActiveX part, an external relationship, altChunk/attachedTemplate/subDoc, or any field other than
  MERGEFIELD; the merge inserts XML-escaped text runs only. Network: nothing in the inputs can reference a remote
  resource and no proxy is configured for the process; production should additionally run the API without egress
  (container `--network none` for the converter or an egress-denying policy).
- Fonts: LibreOffice sees only the font directories given by `RECORDS_NOTICE_FONT_DIRS` (default: the repository's
  pinned `backend/render/fonts` — Liberation Sans, Noto Sans Kannada — plus the system Noto, DejaVu and Liberation
  directories), through a private `fonts.conf`. A language whose Noto script font is not visible is not rendered and
  the report says so. Every PDF is checked with poppler before it is shipped: it opens; 1–12 pages, all A4 (or A3 for
  posters); every font embedded and from the allowed families (Liberation Sans, Noto, DejaVu Sans for ₹ and ▼); the
  Noto font of every Indic script present in the text is embedded (no missing-glyph boxes); no «field», {{ }},
  MERGEFIELD or U+FFFD in the text. A failed check drops that PDF and keeps the DOCX, with the reason in the report.
- In this container `fonts-noto-core` is **not installed** (`fc-list` shows only Noto Color Emoji), so Hindi, Marathi,
  Tamil, Telugu, Gujarati, Bengali, Malayalam, Punjabi and Odia are skipped with that reason; English and Kannada
  (repository font) render. Install `fonts-noto-core` (or point `RECORDS_NOTICE_FONT_DIRS` at pinned Noto copies) to
  render every language.

Alternatives: reproducing the pack layout in the Chromium HTML engine (a second layout to maintain, drifting from the
owner's templates); docx-to-PDF in Go (no complete, maintained library); the pack's Python generator (not executed:
untrusted supplied code). **Pending owner**: production dependency approval for LibreOffice and fonts-noto-core.

## D-017 State Shops & Establishments, PT and LWF formats continue after the Labour Codes (2026-10-19)
The Labour Codes repeal 29 central labour laws; they do not repeal state Shops & Establishments, Professional Tax
or Labour Welfare Fund Acts, and the owner's Returns pack files these under "Continuing_Acts". The D-015 rule
therefore keeps these state formats in use after 20-11-2025 (reason "Continuing state Act"). Combined registers
that also stood in for repealed central forms (e.g. Karnataka Form T "in lieu of" MW/PW forms) stay in use with a
note asking the compliance reviewer to confirm. Owner confirmation requested.

## D-018 Owner transfer received; apparent real client data quarantined (2026-10-19)
The owner's TransferNow transfers (20261018qLmD29WE, 20261016Vodl7SCO) were downloaded into the session
scratchpad only. They contain reference material (minimum wage notifications and matrices 2024–2026, LWF, leave
and NFH matrices, gazette notifications 2026, holiday notifications, Labour Code registers by state), code
repositories (weprocess, rulekit, regilite, register_processing, excel_mapper, xlmap, sniptag, comply-wage-tests)
and a large set of judgment creatives. `weprocess-main/media/` holds what appear to be REAL client files (PAN and GST
PDFs, contracts, leave files, employee master CSVs with names, addresses and dates of birth). Under the mandate
("synthetic data until real-data handling is approved") these are not opened, used, copied or committed; only the
column-header layout of the master template is used as a field reference. Only derived, sourced reference tables
(owner_supplied_unverified, with source file and sha256) are committed — never the owner's raw workbooks or PDFs.
The owner should remove client data from shared bundles and confirm deletion of the scratchpad copy at session end.

## D-019 Owner approves a live-data regression on the transferred client files, with safeguards (2026-10-19)
The owner (Pratik Vaidya) approved using the real client files in the transfers (salary and attendance registers,
employee masters, raw returns data, e.g. `Raw Data for the Returns - Dentsu`, `weprocess-main/media/`) for a
regression test of the product. Safeguards, which supersede D-018 only for this purpose: the files are processed
only inside the private session container, on a separate local instance with its own data directory; nothing
derived from them (files, rows, names, codes, amounts, screenshots, video) is committed, pushed or published; only
anonymised aggregate results go to the repository (file counts, parse and mapping hit rates, error categories,
pass/fail per step); macros and embedded content are never executed; working copies and the instance's data
directory are deleted when the run ends. Reference material in the transfers (notifications, matrices, calendars,
holiday lists, register formats) remains usable as owner-supplied, unverified sources as before.

## D-020 Modular monolith first, then scale readiness, then only heavy services (2026-12-12)
Records stays one Go program. The order is: (1) a modular monolith, with boundaries the compiler checks and no
behaviour change; (2) Phase 2, scale readiness, so more than one API server can run safely; (3) extract only
heavy services, for example a PDF render worker. No microservices. Phase 1 (commit `14d2c6b`, 12 Dec 2026) split
the large files and extracted `internal/identity` and `internal/dpdp`; the plan and the gaps are in
[layer2-modular-plan.md](../architecture/layer2-modular-plan.md). The date is that of the plan commit. The conversation in which the owner agreed the order was not re-read for this entry.

## D-021 Tamil Nadu Form II, XVIII-E and XVIII-F are fixed-row hand-entry copies (2026-12-14)
The Gazette copy of these forms gives no usable headings, so Records prints a one-page reference copy of the form's
grid with empty ruled rows and a hand-entry note, and does not guess headings or fill it from data. The row count is
fixed per form: Form II 25 (A4 portrait), XVIII-E 13 and XVIII-F 13 (A4 landscape), in
`backend/statutory/hand_entry_rows.go` (`48bcf7a` added the rows; `4559c14` fixed the counts). The first version filled
whatever room was left on the page, so the landscape forms showed 14 rows instead of 13. Evidence:
[VALIDATION_AND_ACCEPTANCE.md](../handover/VALIDATION_AND_ACCEPTANCE.md#staging-verification-record-14-december-2026).

## D-022 A signed-out visitor to Help does not call /me (2026-12-14)
The 401 from `GET /api/v2/me` on `/records/help` was the session probe of a visitor who was not signed in, which the
browser logs as a console error. The server now sets a readable cookie `records_signed_in` (1 or 0, no secret) and
the web app skips the probe only when it is 0. `/me` still answers 401 to API clients (`48bcf7a`).

## D-023 Limiter state lives in Postgres, in one global UNLOGGED table (2026-12-14)
Sign-in window, lockout and shared-link limits were per process, so with N servers an attacker had N times the
budget and a restart cleared it. They now use `identity.LimiterStore` backed by `records.rate_limit`, which is global
(keyed before any tenant is known, so no tenant column and no row-level security), stores SHA-256 digests of the
keys and is UNLOGGED (a crash only resets counters). An in-memory store is used without a database (`08fc48c`).

## D-024 Sign-in speed: write only the sections that changed (2026-12-14)
A staging sign-in took a median 8.92 s because every save re-projected every tenant and a sign-in saved three
times. `projection_sig.go` fingerprints each tenant's core rows and issued-output rows per process and skips an
unchanged section; fingerprints change only after the commit and are cleared on a revision conflict (`9435345`).
Staging median is now 2.41 s. The document split (D-026) is planned to remove the sign-in saves altogether.

## D-025 Object storage without an SDK, off unless configured (2026-12-14, merged as `faf1ac7`)
The object-storage work (branch `feat-phase2-objects-20261214`) signs S3 requests with about 100 lines of standard-library SigV4 (checked
against the AWS documented example and a real MinIO), so `go.mod` gains no dependency. With `RECORDS_OBJECT_STORE`
unset nothing changes. Keys are `tenant/<org>/...`, writes are dual (object store then disk) until the disk
fallback is turned off, and downloads stay proxied through the API so the approval gate still applies. Notice-pack
state moves to `records.notice_state` with a row lock. A later fix (`faf1ac7`) makes the import on first start safe when servers use separate disks: a populated `notices.json` is imported once, an empty seed left by a server without the file is replaced under a row lock, and an empty state never overwrites a populated `notices.json`. Status: merged to `main` on 14 December 2026 as `faf1ac7` and deployed to staging with `2bcae11` at 13:47 IST, with the object storage settings unset.

## D-026 Document split uses a row lock and stop-then-start deploys (2026-12-14, merged as `a0eef81` and `2bcae11`)
The document split (branch `feat-phase2-docsplit-20261214`) serialises writers with `SELECT ... FOR UPDATE` on the document row instead of
relying on optimistic retries, which ran out under load in a test. Sessions, users and several side stores move
to their own tables. Deploys must stop the old server before starting the new one, because an old server's
projection deletes the new one's session rows, and a rollback signs everyone out unless the users rollback script
is run first (`backend/storage/docsplit_rollback_users.sql`). Status: merged to `main` on 14 December 2026 as `a0eef81` and `2bcae11` and deployed to staging at 13:47 IST by stop-then-start. A rollback to `9435345` needs `backend/storage/docsplit_rollback_users.sql` first, with all servers stopped.

## D-027 Process: three consecutive clean rounds, owner's go, fast-forward merges, manual staging deploys (2026-12-11)
Before a merge to `main`: three consecutive clean check rounds (previously ten), each on the exact commit; any
failure is fixed (the code, or a test that expects the wrong behaviour) and the count restarts. A merge needs the
owner's explicit go and is fast-forward only; `main` is never force-pushed. After the merge, staging is deployed by
hand with a rollback tag and the feature is tested there as a user would use it. See
[CONTRIBUTING.md](../../CONTRIBUTING.md) and the [runbook](RUNBOOK.md#staging-deploy-health-and-rollback).

## D-028 /records/api/* returning HTML is expected (2026-12-14)
The web app calls `/api/v2` at the site root, and health checks use `/api/health`. A request to `/records/api/...` is
served the web app's HTML page. This is not a fault and is not to be "fixed".

## D-029 Old Acts ticked for a Labour Code month select the Code that replaced them (2026-12-14, RB-71)
Staging bug (Flexability, 14 Dec 2026): ticking Contract Labour (R&A), Equal Remuneration, Maternity Benefit and Payment of Bonus
for Oct 2026 refused with "no format is applicable". The Act filter in `compliance/resolve.go` kept only formats whose Act
code was ticked; every old-Act format is pre_code and was dropped for a Code month, and the Code formats were already filtered out.
**Rule now:** a ticked repealed Act also selects the Code(s) in `successorOf` (multi-valued); the reason on each such row says the
Act was repealed and replaced and that the whole Code set is included. Months before 21-11-2025 keep the old-law formats.
A guard test (`TestEveryOldLawActIsContinuingOrHasSuccessor`) fails if any Act code with old-law formats in the library is neither
in `continuingActs` nor in `successorOf`.

**Repeal sections checked 14 Dec 2026** (text read at legislations.in; confirm against India Code before relying on it in a filing):
- Code on Wages 2019 s.69(1): Payment of Wages Act 1936, Minimum Wages Act 1948, Payment of Bonus Act 1965, Equal Remuneration Act 1976.
- Code on Social Security 2020 s.164(1): Employees' Compensation Act 1923, ESI Act 1948, EPF & MP Act 1952, Employment Exchanges
  (Compulsory Notification of Vacancies) Act 1959, Maternity Benefit Act 1961, Payment of Gratuity Act 1972, Cine-Workers Welfare
  Fund Act 1981, BOCW Welfare Cess Act 1996, Unorganised Workers' Social Security Act 2008.
- OSH Code 2020 s.143(1): Factories 1948, Plantations Labour 1951, Mines 1952, Working Journalists 1955 and 1958, Motor Transport
  Workers 1961, Beedi and Cigar Workers 1966, Contract Labour (R&A) 1970, Sales Promotion Employees 1976, Inter-State Migrant
  Workmen 1979, Cine-Workers and Cinema Theatre Workers 1981, Dock Workers 1986, BOCW 1996.
- Industrial Relations Code 2020 s.104(1): Trade Unions Act 1926, Industrial Employment (Standing Orders) Act 1946, Industrial
  Disputes Act 1947.
- **Not in any of these lists, so still in force:** the Apprentices Act 1961 and the Child and Adolescent Labour (Prohibition and
  Regulation) Act 1986 (and the state Acts se, pt, lwf). Added to `continuingActs`; the comment there now covers Central Acts too.
  The owner pack stamps valid_to 2025-11-20 on these sheets only because they sit in the "Old laws up to 20-11-2025" folder, so for
  continuing Acts that exact stamp is ignored. They are also in `allStateActs` (Central rules in every state; no state formats exist
  in the library), otherwise their register never applied to a state-sphere site, before or after the Codes. **Owner to confirm.**
- **Added mappings:** `eecnv` -> code_ss (SS s.164(1)(d)). `eoc` (Ease of Compliance registers, 2017: Forms A-E for employees,
  wages, loans/recoveries, attendance, leave) -> code_wages + code_oshwc; not code_ss, because its leave form names the Mines,
  Sales Promotion and Working Journalists Acts (all OSH) and nothing ties the forms to the Social Security Acts. `common` (the pack's
  shared Form X register of wages) -> code_wages. **Unverified (owner to confirm):** the exact list of Acts the EoC Rules 2017 cover,
  and the `common` mapping.

**Other changes in the same fix:** a site where nothing applies now gets a reason row (CLRA-03); the ISMW refusal names the missing
`ismw` type (CLRA-05); the OSH Code worker registers (employees, attendance, wages, leave) are kept once per contractor at a site,
as CLRA registers were (CLRA-04; **owner to confirm the split**). A state whose final Code sheets lack a register kind that the
Central set has (Uttar Pradesh holds only a Health Register; Bihar and Mizoram lack some kinds) keeps D-015 (no Central form in its
place) but now reports "form must be added to the library" for each missing kind; no form is invented.

**Shops & Establishments on contractor sites (CLRA-07).** The 38 state S&E formats are tagged establishment types shop/commercial, so a
site typed only contractor_site never matched and a ticked S&E returned no row at all. Matching is **unchanged** (whether a contractor
site counts as commercial premises is the owner's decision). The engine now returns one not_applicable row per location, period and
ticked Act when that Act has in-scope formats but none match the location's types; for S&E it says to add 'commercial' if the site is an
office or commercial premises. S&E stays a continuing state Act (not repealed by the Codes), so it applies in Labour Code months once the
type matches. Test: TestSEOnContractorSiteExplainsTheEstablishmentType.

**CLRA-05 and the S&E successor hint (D-029 follow-up, 2026-12-14).**
- ISMW formats are admitted only by the location type "ismw" (scopeTypeMatch), whatever other types they are tagged with. The not-applicable
  reason now says so ("Inter-State Migrant Workmen formats need the establishment type ismw; this location is typed ..."), in both the
  explicit-format and the Act-ticked paths, and no longer claims the formats "apply to contractor_site". Matching is unchanged.
- The "tick the Code that replaced the Act" hint in the nothing-applies reason is now given only for Acts that have a successor Code. For
  S&E (and other continuing Acts: pt, lwf, apprentices, clpra) the reason says the Act was not repealed by the Labour Codes, so no Code
  replaces it, and, when the library holds no format of the Act for the state or the Centre, that the state's form must be added.
- **Form XIX (accidents and dangerous occurrences) stays one per site.** OSH Central Rules r.75: "The registers of accident and dangerous
  occurrences required by sub-clause (v) of clause (a) of section 33 of the Code shall be maintained in FORM-XIX"; the form (See rule 75)
  has "Name of the Establishment" in its header and an employer signature column. OSH Code s.33(a): "An employer of an establishment shall
  maintain register ... containing such particulars of workers as may be prescribed", and s.2(1)(u) defines the employer as a person who
  employs workers "directly or through any person ... in his establishment". Unlike rules 74/76 (employee, wages, leave: per worker) the
  accident register is an establishment event register, and the old CLRA Central formats in the library (XII-XXIII) contain no accident
  register at all, so there is no per-contractor CLRA precedent either. No code change. **Unverified:** whether an inspector would expect a
  contractor to keep its own accident register under the OSH Code (the rules text does not say so); owner / Audit Compliance to confirm.

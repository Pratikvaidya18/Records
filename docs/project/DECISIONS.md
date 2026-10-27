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

## D-020 Validation tiers stay as built; recorded departure from BRD R10 (2026-10-20)
BRD R10 asks that mandatory statutory and correctness checks run in the core workflow regardless of plan. The
owner decided to keep the current tiering: Free runs integrity, payroll arithmetic, mapping, completeness,
consistency, attendance and component-mapping rules; Basic adds PF, ESI, payment, contract-labour and
returns-readiness rules; Premium adds minimum wages, PT, LWF, leave, overtime, bonus, state rules and risk
analytics; Platinum adds Code on Wages s.2(y) restructuring. This is a recorded departure from R10.02
(BRD_TRACEABILITY.md); the product must still state plainly on Free results which checks were not run.

## D-021 Scope split between Records and sister modules (2026-10-20)
Built inside Records: contractor compliance for principal employers, employee documents (wage slips, employment
cards, service certificates, leave cards), digital signing and bound-register printing, amendments after lock,
display-notice proof, year-end consolidation, and HRMS/payroll connectors. Delivered through connectors to sister
ComplyMgmt.ai modules, with a subscribe prompt when the client is not subscribed: inspection handling and
licences/registrations (main experience platform), statutory payments and challans (Payroll Compliance module),
wage restructuring (wages.complymgmt.ai).

## D-022 Owner rulings on PF rounding, rate conflicts and missing state forms (2026-10-20)
1. PF is computed on EPF wages rounded to the rupee, matching the ECR file. The validator change from the Go
   quality review (`compliance.EPFWages`) stands.
2. Where a researched value conflicts with an owner row, the value that is officially notified and in force wins:
   the Karnataka minimum wages of the final notification of 22 May 2026 (VC-001 to VC-012) and the Haryana
   highly-skilled figure as notified (VC-013). The owner rows are kept for history but no longer used. For the
   Labour Codes the commencement date in force, 21 Nov 2025, is the switch date; the Central rules publication
   (8 May 2026) is recorded as a fact only. The EPFO extension of the September 2026 PF due date to 31 Oct 2026
   is applied as the effective due date.
3. The owner has shared all source material held. Register forms still missing for the north-east states, J&K,
   Ladakh, Uttarakhand and the UTs stay on the owner's generic templates and are listed as blocked (PG-28); no
   further owner input is expected.

## D-023 PDF signing is built in-house on the Go standard library (2026-10-20)
Owner item 6(a) asks for PAdES signatures on output PDFs from a pluggable signer. The only maintained, permissively
licensed Go PDF signing library found, `github.com/digitorus/pdfsign` (BSD-2-Clause), requires Go 1.25 or later in
every tagged release (v0.9.0 and v1.0.0-rc1 to rc5). The repository builds with Go 1.24.7 and its module is set to
Go 1.23. The library would also raise the shared `golang.org/x/crypto` and `golang.org/x/text` versions for every
workstream. It was therefore not adopted.

Instead Records signs by incremental update itself. `backend/pdfdoc` reads classic cross-reference PDFs (Chromium
print output and Records' own updates; cross-reference streams are refused, not guessed), extracts pages and appends
updates. `backend/signing` builds a detached CMS SignedData with encoding/asn1: SubFilter `ETSI.CAdES.detached`,
signed attributes content-type, message-digest and ESS signing-certificate-v2, signing time in `/M`. It adds a
visible block on the last page (name, designation, date, reason "Authorised signatory", SHA-256 of the unsigned
document) and verifies byte ranges, digest, signature and bytes added after signing. Every signature is checked with
poppler `pdfsig` in the tests ("Signature is Valid"; "Digest Mismatch" after tampering).

Providers come only from the environment (`RECORDS_SIGN_PROVIDER`): `pkcs12` or `pem` (a local certificate for UAT
and testing, reported as "test certificate: not a recognised DSC"), `service` (a Class 3 DSC signing service or an
Aadhaar eSign ASP behind a small JSON contract: digest in, CMS out), or `esign_asp` (reported as needing an ESP/ASP
agreement). No account or credential was created. Without a provider, Sign is disabled and the reason is shown.
Tests use throwaway self-signed certificates generated in the test. Not yet done: timestamps (PAdES B-T) and LTV
data (B-LT), and trust in the CCA India root chain, which a PDF reader with that root shows.
**Pending owner**: choice of DSC / eSign provider and the signatory for production.

## D-024 Statutory appointment letters, register signing capacity and page numbering through a volume (2026-10-20)
Owner rule: every output strictly in the statutory format; nothing invented.
- **Letters of appointment.** Built only where a statute or rules prescribe the format. The OSH Code s.6(1)(f)
  format is in rule 6 of the OSH (Central) Rules, 2026 (G.S.R. 345(E), 8 May 2026). Its sixteen particulars are
  transcribed word for word in `formats/source/researched/central/osh-central-rules-2026-rule-6.txt`, and the catalogue
  entry `res-central-code-oshwc-rule-6-letter-of-appointment` (origin `researched_gazette_copy`) pins its sha256. The text comes from a third-party reproduction of the Gazette, because egazette.gov.in
  could not be reached. It needs checking against the official copy. The format applies from 8 May 2026 through the
  applicability engine: Central formats are the interim practice for states without final OSH rules (D-015). It
  is editable in the register builder like any catalogue format.
  No state appointment-order format is in the owner's packs or the researched sources, so none is built:
  - **Final OSH rules, own format not supplied:** Andhra Pradesh, Bihar, Mizoram, Rajasthan, Uttar Pradesh. Their
    rule-6 equivalent applies, and no letter is generated there until the form is supplied.
  - **Himachal Pradesh:** a secondary source cites "Form 4"; the text was not obtained.
  - **State S&E rules:** no prescribed appointment-order form was found.
  - **Old law:** the CLRA Form XIV employment card already serves contract workmen.
- **Signing registers.** A finished bundle is signed register by register, in the capacity the form prescribes.
  The form's own signature line decides it: Employer, Manager, Occupier, Contractor, or the Principal employer's
  representative. A form with no signature line is signed as the employer who maintains it, and says so.
  A contractor's form is not signed by the principal employer, nor the reverse; it is listed with that reason.
  Signed copies are a numbered version beside the bundle. The signatory's name and designation come from the
  settings `signing.signatory_name` and `signing.signatory_designation`.
- **Page numbering.** The print profile `bound_register_volume` numbers pages through the year in one bound volume per
  register, location, contractor and year (200 pages). The opening certificate opens each volume, and each month
  continues on the next page. The ledger (`GET /register-volumes`) keeps every month's pages, so a reprint with the
  same page count keeps them. A reprint of another length voids its old range and takes new pages. A month that
  does not fit opens the next volume. Per-document numbering stays available in the other profiles.
**Pending owner / legal**: check rule 6 against the Gazette copy, supply state OSH appointment formats, and confirm
the signing capacity of forms that print no signature line.

## D-025 Every register is signed; the signed register is kept with the employer (2026-10-20)
Owner ruling: signature is enforced on every register, and the signed register is kept with the employer.
- **Signature block.** In the catalogues, 2,559 of 2,691 register formats have no captured signature line, usually
  because the footer was not captured from the form. Every register now prints a signature block. A form whose
  signature line is captured prints it unchanged. Any other form prints a seal box, a "Name, designation and date"
  line and "Signature of the Employer", or the capacity chosen in the register builder.
  - **Builder property:** "Signatory capacity" (employer, manager, occupier, contractor, principal employer's
    representative), validated by the catalogue and the builder.
  - **CSV:** `docs/research/REGISTER_SIGNATORIES.csv` lists every register format with its capacity and whether it
    came from the form (132) or the default (2,559). It is regenerated by `TestWriteSignatoryCSV` with
    `RECORDS_WRITE_SIGNATORY_CSV`.
- **Enforcement.** A bundle cannot be locked as final or delivered until every register in it is signed:
  - digitally, through the configured provider (D-023, D-024); or
  - "signed by hand", with the scan of the signed pages uploaded and the signer named.
  `GET /bundles/{id}/signatures` lists the unsigned registers, which the pack page shows as a blocker. The sensitive
  setting `signing.enforcement` (default `enforce`) may be set to `warn` only through a second approver. The
  package's tests of other flows run with `warn`; the gate's own tests run with `enforce`.
- **Kept with the employer.** The latest signed copy of each register (format, location, contractor, period),
  digital or a hand-signed scan, is the employer's register of record (`GET /registers-of-record`). It is kept
  for the organisation's retention period, with no end date while none is set or a legal hold applies, and is
  listed on the inspection pack page.
- **Owner's own download links (unchanged):** pack download links (`/pack-links`) are the requester's own
  downloads, not shares, and are not gated. Delivery links to others are gated.


## D-026 Self-hosted open-source AI, behind one AI service; AI never decides (2026-10-21)
Owner instruction: implement AI properly with open-source models on the owner's own infrastructure; no employee or
client data may go to an external AI API. This supersedes the "no AI service is connected" part of D-014; the
rule-based assistant stays the first path.
- **Serving.** OpenAI-compatible servers inside the deployment: llama.cpp server b6800 (MIT) on CPU and vLLM v0.11.0
  (Apache-2.0) on GPU, both optional compose profiles pinned by image digest, on an internal network with no route out
  (`deploy/compose.yaml`, models fetched by revision and sha256 with `deploy/ai/fetch-models.sh`). Records reaches
  them only through `backend/aiclient`, which refuses hosted AI APIs and plain http outside the deployment.
- **Models** (licences read from each repository on 20 Oct 2026; sizes and sha256 in `DEPENDENCIES.md`):
  chat Qwen2.5-7B-Instruct for production on GPU (or GGUF Q4_K_M on a large CPU) and Qwen2.5-1.5B-Instruct GGUF
  Q4_K_M for CPU and UAT, both Apache-2.0; vision Qwen2.5-VL-7B-Instruct (Apache-2.0); embeddings BAAI bge-m3 (MIT),
  chosen over multilingual-e5 (MIT, the documented alternative) for its 8k-token context and multilingual training that includes Hindi and other Indian languages. Not used: Qwen2.5-3B and
  Qwen2.5-VL-3B (Qwen Research Licence, non-commercial) and Qwen2.5-72B (Qwen Licence). GGUF quantised builds on CPU.
  The CPU evaluation here used Qwen2-VL-2B-Instruct (Apache-2.0) as a small stand-in for the vision model.
- **One AI service.** `/svc/ai/v1` on the shared service framework (SERVICES.md §2.3; OpenAPI and Go client in
  `backend/aisvc`) offers document type classification, extraction with vision, format checks against the library,
  completeness checks, header mapping, allowance classification (s.2(y), PF, ESI), grounded Q&A and summaries. Every
  response carries confidence, reasons, citations and a "needs human confirmation" flag. Records' own screens call it
  through the same host and client as any other module (service account, tenant, audit, rate limit, jobs for the slow
  operations), acting for the signed-in user.
- **Never authoritative.** Answers cite Records sources and are withheld when a number is not in a cited source;
  mapping and allowance suggestions are labelled "AI suggestion" and apply only when a person chooses them (and are
  then learned per client like any manual decision); advisory summaries are "AI draft, review before issue" until a
  person accepts them; every value read by vision needs confirmation. Statutory amounts and treatments come from the
  governed parameters, the validation engine and a cited treatment table, never from the model.
- **Guardrails.** Provider `providers.ai` and the OCR provider's vision mode (maker-checker, per environment);
  `ai.org_enabled` per organisation; `ai.rate_per_user_hour`, `ai.rate_per_org_hour`; audit entries with SHA-256 of
  prompt and response only; retrieved text fenced as data; read-only fixed tool list run as the asking user;
  an evaluation set with pass thresholds (`TestAIEvaluation`, skipped without a model server). See `docs/project/AI.md`.
**Pending owner**: hardware for production (GPU or a large CPU host), approval of the model licences listed, and
review of the allowance treatment table (`backend/platform/aicorpus/allowances.v1.json`) by a compliance adviser.

## D-027 Two-factor sign-in prompts, it does not block (2026-10-21)
Owner ruling: users for whom two-factor is required (administrators, approvers and holders of sensitive
capabilities, per `security.mfa_policy`) are prompted to enrol on every screen but are not blocked from working.
`security.mfa_enforce_unenrolled` stays off. Turning it on remains possible later as a sensitive setting with a
second approver.

## D-028 Upload size: 50 MB by default; only Karma raises it for an organisation (2026-10-21)
Owner ruling: the default upload size stays 50 MB (`uploads.max_bytes`). Karma's internal system administrators may
raise it for a particular organisation from the platform panel (Settings and decisions → Payroll upload size → One
organisation, with the organisation picker), within the key's range (1–200 MB), with a reason, a second approver
(sensitive key) and audit. Tenants never raise their own: their administrators see the effective limit and where it
comes from ("set by Karma for your organisation" or "platform default") read-only, and may file "Request a higher
limit" as a managed-service request. Every upload path (data upload, column mapping, bulk imports, the intake check)
and the browser pre-checks resolve the value per organisation: organisation value, then environment, then platform,
then the default. The column, row and cell caps (`uploads.max_columns/max_rows/max_cells`) stay platform and
environment settings: the workbook reader applies them process-wide, and a per-organisation value would need the
limits passed through every reader call (follow-up for workstream U).

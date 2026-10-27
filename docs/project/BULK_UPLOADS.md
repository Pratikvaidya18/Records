# Bulk uploads

Owner instruction (Pratik Vaidya, 20 October 2026): "bulk upload facility everywhere, wherever applicable".
Workstream U. Code: `backend/platform/bulk_import.go` (framework), `bulk_kinds_org.go`, `bulk_kinds_work.go`
(import types), `store_bulk.go` (atomic batch), `intake_formats.go` (file formats, passwords, control totals);
`frontend/src/v2/components/BulkUploadCard.vue` and `IntakeFormats.vue`. Tests: `bulk_import_test.go`,
`intake_formats_test.go`, `frontend/tests/v2-bulk-upload.test.js`.

## 1. Inventory

Every create or edit screen and API, whether bulk applies, and why. "Existing" means a bulk path already
existed before this workstream; "New" means it is built here.

| Screen (spec id) | Single-item API | Bulk | Why | Endpoint and template |
|---|---|---|---|---|
| Data upload (RUN04) — employees and monthly wages, attendance, leave balances | `POST /datasets/upload` | Existing | The workbook is the bulk path for employees, monthly wages, attendance and leave balances | `POST /datasets/upload`, `GET /templates/input.xlsx` |
| Employee master changes — joins, exits, transfers, pay scale changes | none (re-upload of the whole workbook) | **New** | Month-to-month changes touch many employees; re-uploading the full dataset to change a few fields is error-prone | `/bulk/employee_changes/…`, sheet `Changes` |
| Locations (CL-LOC-01/02) | `POST /locations`, `PUT /locations/{id}/profile` | Existing | A's location upload and onboarding workbook | `POST /entities/{id}/locations/upload`, `POST /onboarding/imports`, `GET /templates/onboarding.xlsx` |
| Companies, establishments, contractors per location (ORG01, CL-LOC-02) | `POST /entities`, profile contractors | Existing | A's onboarding workbook (Entities, Locations, Contractors sheets) | `POST /onboarding/imports` |
| Registrations and licences with expiry dates | `PUT /locations/{id}/profile` | **New** | Licence numbers and renewal dates are kept in spreadsheets for dozens of sites; the onboarding sheet needs the whole location row, this needs only code, key, number, expiry | `/bulk/registrations/…`, sheet `Registrations` |
| People and access (ADM01 members) | `POST /members`, `PATCH /members/{id}` | **New** | Onboarding a client team or re-scoping location users is many rows; the last-administrator rule is checked over the whole file | `/bulk/members/…`, sheet `Members` |
| Support access grants (E) | `POST /support/grants` | No | Time-bound, security-sensitive consent given one grantee at a time with a reason; a file of grants would weaken that consent | — |
| Contractor client sites and engagements (CTR01) | `POST /contracts`, `PUT /contracts/{id}` | **New** | A contractor serves many principal employers' sites, each with a work order and licences | `/bulk/contracts/…`, sheet `Contracts` |
| Worker assignments to contracts (CTR02) | `POST /contracts/{id}/assignments` | No (already a list) | The single action already takes many employee codes in one call | — |
| Consultant client list and engagements (CON01) | `POST /clients`, `PUT /clients/{id}/engagement` | **New** | A consultant moving a practice onto Records has tens to hundreds of clients | `/bulk/clients/…`, sheet `Clients` |
| Wage structure / component classification (RUN07, B) | `PUT /facts/classification/{key}` | **New** | Thirty earning and deduction heads with the Component_Mapping_Master fields are easier to decide in a sheet | `/bulk/classification/…`, sheet `Components` |
| Validation masters (F) | `PUT /masters/{name}` | Existing | F's master upload | `POST /masters/{name}/upload`, `GET /masters/template.xlsx` |
| Organisation synonyms (RUN05 mapping) | `POST /mapping/synonyms` | **New** | A payroll vendor's header list is a column of labels | `/bulk/synonyms/…`, sheet `Synonyms` |
| Client file mapping (RUN05) | `POST /mapping/uploads` | Existing | B's mapping upload; now also takes .xls, .xlsb, .ods, DOCX, HTML and text PDF tables | `POST /mapping/uploads` |
| Scope holds and exclusions (CL-SCOPE, H) | `POST /scope/overrides` | **New** | Disputes and closures often cover one obligation across many sites | `/bulk/scope_overrides/…`, sheet `Overrides` |
| Scope change requests (H) | `POST /scope/requests` | No | Each request is an argued case with its own evidence and decision | — |
| Tasks (CL-TASK-01) | `POST /tasks` | **New** | Audit action lists and compliance plans arrive as spreadsheets | `/bulk/tasks/…`, sheet `Tasks` |
| Return filing evidence — "mark filed" with acknowledgement numbers (RET02, C) | `PUT /returns/{id}/filing` | **New** | After a filing run the acknowledgement numbers for many returns are known at once; the template can be prefilled with the open returns | `/bulk/return_filings/…`, sheet `Filings`, `?prefill=1` |
| Return evidence files (acknowledgement PDFs) | `POST /returns/{id}/evidence` | No | Each PDF belongs to one return; C's rule that marking filed needs the acknowledgment PDF stays (see open items) | — |
| Missing-information answers (RUN09, B) | `POST /requests/{id}/answer` | **New** | A request can ask for a field for hundreds of employees; the template is prefilled with the caller's open items | `/bulk/info_answers/…`, sheet `Answers`, `?prefill=1` |
| Approvals (B), delivery links, advisory | `POST /approvals/...` | No | Maker-checker decisions are made one artefact at a time on purpose | — |
| Managed service cases (KAR01, C) | `POST /service/cases/{id}/…` | Existing | C's bulk case action | `POST /service/cases/bulk` |
| Register layouts (GOV01, D) and layout bindings | `PUT /gov/layouts/{id}` | Existing | D's layout import from a workbook; bindings are edited on the layout with revisions and review, so a separate binding file would bypass the builder's checks | `POST /gov/layouts/import` |
| Rules, releases, configuration (GOV02–05, D) | `POST /gov/rules`, … | No | Platform content under maker / checker / publisher review; few items | — |
| Pricing, credit packs, CMS (ADM02/05, E) | admin drafts and publish | No | One versioned document per area, edited as a whole and published after review; a handful of rows | — |
| Reminder rules and recipients (N) | `PUT /alerts/settings`, `PUT /alerts/preferences` | No | One settings document per organisation; recipients are chosen by role and each person sets their own preferences | — |
| Company settings, policies, wage structure notes (ORG02, A) | `PUT /entities/{id}/…` | No | One document per company | — |
| Notice data per location | `PUT /locations/{id}/notice-data` | No (candidate) | Few fields per site, mostly the same across sites; revisit if owners ask | — |
| Bundles, quick bundles, presets | `POST /bundles`, presets | No | Generation, not data entry; presets already cover many locations | — |

## 2. The framework (one for every import type)

| Feature | How |
|---|---|
| Template | `GET /bulk/{kind}/template.xlsx`: the data sheet (required columns marked `*`) with a synthetic example row, and a README sheet (purpose, rules, limits, control totals, every column with its meaning). Return filings and information answers can be prefilled with the caller's open items (`?prefill=1`). |
| Parsing | The workbook reader's limits (zip-bomb, part, cell and size caps); macro-enabled packages refused; any formula or error cell makes its row an error; 25 MB per file; row cap per kind (200 to 20,000). CSV accepted. |
| Formats | Through the intake gate (section 4): .xls, .xlsb, .ods converted; DOCX, HTML and text PDF tables read. |
| Preview (dry run) | `POST /bulk/{kind}/imports` (202) starts a job; `GET …/{id}` gives status, progress (`processed` of `rows`), counts and the first 500 row results, errors first: add / update / unchanged / error with the changed fields or the messages. |
| Reports | `GET …/{id}/errors.csv` (rows to correct) and `…/results.csv` (every row), formula-neutralised. |
| Commit | `POST …/{id}/commit` (202, then `done`): the file is planned again against the current data; if the result differs from the preview, nothing is saved and the new preview is shown. Otherwise every change is saved in one atomic batch (`FileStore.Batch`): one write to disk, and any failure undoes every row. |
| Idempotent | Rows are matched by a natural key (email, code, label, location + key, request + employee + field, title + location + period); uploading the same file again reports every row unchanged. Duplicate keys inside a file are errors. |
| Async | Validation and commit run as jobs on a two-worker pool with a 10-minute limit; the card polls and shows progress. |
| Audit | E's middleware records the upload and commit requests; on success an entry `bulk.<kind>.commit` with the counts is added with the user's identity (and the support grant, if any). |
| Capabilities | Each route carries the capability of the single-item action (`access.manage`, `contract.write`, `location.manage`, `client.manage`, `source.write`, `fact.write`, `mapping.write`, `scope.manage`, `task.write`, `return.write`, `collection.respond`); location scope is checked per row. |
| Rules | Each row is checked by the owner's validator: `checkRoleAndLocations` (members), `normaliseContract` + `contractSyncSite` (A), `normaliseEntity` / `normaliseEngagement` / `diffEntity` (A), the onboarding registration keys and `ApplyOnboardingPlan` (A), `normCell` on the input template's Employees columns (datasets), `compliance.ValidWageClass` + `ComponentMaster.clean` + `cleanNote` (B), `mapLabel` / `targetIndex` / `ambiguousHeader` (B), H's override rules and `hCheckEvidenceRef`, `hBuildTask` (H; split out of `hNewTask` so a task can be validated without saving), `requestable` + `normCell` + `uanRe` (B). |
| UI | `BulkUploadCard` on People and access, Locations, Data, Returns, Contracts (CTR01), Clients (CON01), Facts (RUN07), Mapping (RUN05), Requests (RUN09), Scope overrides and Tasks: template download, file and expected-rows field, supported-file list, progress, counts, preview table with an errors-only filter, error and results downloads, commit. It hides itself where the caller's organisation or role does not offer the kind. |

## 3. Import types built

| Kind | Key | Rows | Notes |
|---|---|---|---|
| `members` | email | 500 | New members need an initial password (hashed only at commit); existing members get role and locations; the last administrator cannot be removed. |
| `contracts` | site + work order | 5,000 | Contractor organisations only; the site gets the principal employer and licence, as on the form. |
| `registrations` | location + registration key | 20,000 | Number and expiry (`registration_valid_to`), one write per site. |
| `clients` | client code | 5,000 | Consultant organisations only; client entity and engagement with preparer / reviewer by email (maker ≠ checker). |
| `employee_changes` | employee code | 20,000 | join, exit, transfer, rate (pay scale), update on the newest dataset, saved as a new dataset version (the parent is kept). |
| `classification` | component key | 200 | s.2(y) class and clause, Component_Mapping_Master fields, note. |
| `synonyms` | header label | 5,000 | Private to the organisation; a label mapped elsewhere must be deleted first. |
| `scope_overrides` | scope item | 5,000 | Holds and exclusions on the newest scope; evidence id required where H requires it. |
| `tasks` | title + location + period | 5,000 | New tasks; existing ones are left unchanged. |
| `return_filings` | return id | 5,000 | Filing date, acknowledgement number, filed by, notes; "Mark Filed" only where the acknowledgment PDF is attached. |
| `info_answers` | request + employee + field (+ period) | 20,000 | Only the assignee; optional submit per request. |

Latency (10,000-row employee change file, test `TestBulkEmployeeChanges10k`, development container, streaming reader):
checked in 0.6 s and saved in 0.7 s; a 1,000-row file in 0.08 s and 0.13 s (budget: 1,000 employees parsed in ≤ 4 s).

## 4. Intake on every upload path (BRD R05)

`intakeServe` runs before the handler of every tabular upload route: `/datasets/upload`,
`/entities/{id}/locations/upload`, `/onboarding/imports`, `/mapping/uploads`, `/masters/{name}/upload`,
`/gov/layouts/import`, `/restructure/import`, `/templates/check` and every `/bulk/{kind}/imports`.

| Item | Behaviour |
|---|---|
| R05.11 password-protected | Encrypted OOXML (CFB `EncryptedPackage`), legacy XLS with `FilePass`, encrypted ZIP entries and PDFs with `/Encrypt` → 422 `password_protected` with how to remove the password. Records never asks for or keeps a file password. |
| R05.17 control totals | Data rows per sheet and sums of money columns (header words such as gross, net, wage, basic, amount; never date, code, days) are returned as `intake.control_totals` and in the `X-Records-Intake` header. Optional form fields `expected_rows` (`120` or `Employees=100;Monthly=1200`) and `expected_totals` (`Gross Wages=1500000.00;Monthly.Net Pay=…`) are compared; a mismatch → 422 `control_totals_mismatch`, nothing saved. |
| R05.03 legacy XLS, XLSB, ODS | Converted to .xlsx by the pinned LibreOffice (`RECORDS_SOFFICE_PATH`, `RECORDS_SOFFICE_SHA256`, re-hashed before each run) in a fresh profile with macro execution disabled, no network, 90-second limit, process group killed on timeout. Without the pin → 422 `conversion_unavailable` ("save the file as .xlsx"). |
| R05.04 DOCX | Tables from `word/document.xml` (macro parts refused), one sheet per table. |
| R05.05 HTML | `<table>` cells, scripts and styles ignored, entities decoded. |
| R05.06 text PDF | `pdftotext -layout` (200 pages max), then a column detector from the header line; a header repeated on a new page continues the table; `intake.source_pages` gives the page of each run of rows. |
| R05.07 / R05.08 OCR, handwriting | Scans and images are read by OCR (section 5). Without the pinned engine → 422 `ocr_unavailable`. |
| Supported-input list | `GET /intake/formats` (public), shown in Help and in every bulk card. |

## 5. OCR (owner-approved, 20 October 2026)

| Item | Behaviour |
|---|---|
| Engine | Tesseract 5.3.4 (Apache-2.0), pinned binary and language-pack checksums (`DEPENDENCIES.md`, `deploy/Dockerfile`); eng by default, hin, kan, tam, tel, mar, guj, ben through the setting `intake.ocr_languages`; single-threaded, so the same scan always reads the same. Image-only PDFs are rasterised at 300 dpi (20 pages). |
| Table | Words → lines → phrases (split at gaps over about two characters) → columns from the header line; one sheet per page. |
| Provenance | Every cell: value, confidence (0–100), engine, page, "read by OCR"; kept per upload in `DATA_DIR/ocr/<org>/<id>.json` and returned as `intake.ocr`. |
| Needs confirmation | A cell under `intake.ocr_min_confidence` (85 by default, sensitive), every cell of a page whose mean confidence is under it, and every value read by the language model. Such a file is refused by every path except column mapping (`ocr_needs_confirmation`); its mapping upload (and batch) cannot be converted (`ocr_unconfirmed`) until a person confirms or corrects each flagged value on the mapping screen (OcrReview card; `GET /intake/ocr`, `POST /intake/ocr/{id}/confirm`, audit entry `intake.ocr.confirm`). Corrections are written into the mapping upload's cells. |
| Second provider | A vision-language model behind an OpenAI-compatible HTTPS endpoint (`intake.ocr_vlm_url`, sensitive; e.g. Qwen2.5-VL 7B, Apache-2.0), used with `ocr_engine=vlm` (handwriting) or, when `intake.ocr_vlm_for_hard_scans` is on, for pages Tesseract reads with low confidence. All its values need confirmation. Not deployed here. |

Benchmark (`tools/ocr_bench/make_scans.py` → 5 synthetic salary sheets, 13 rows × 9 columns each, 585 cells per
variant; `RECORDS_OCR_BENCH_DIR=… go test ./platform -run TestOCRBenchmark`; this container, one CPU thread):

| Variant | Cells exact | Wrong and not flagged | Time per page |
|---|---|---|---|
| Printed PNG (300 dpi) | 96.2% | 0 | 0.9 s |
| Printed, image-only PDF | 95.6% | 0 | 1.7 s (incl. rasterising) |
| Skewed 1.5–3°, noise, blur | 96.1% | 1 | 0.9 s |
| Handwriting style (jittered italic glyphs, noise) | 1.4% | 0 (whole pages flagged) | 1.4 s |
| Vision-language model | not measured | — | no endpoint in this environment |

Wrong values are almost always flagged; the one unflagged error on skewed pages is why every OCR'd file goes through
the confirmation screen rather than straight to a dataset when anything is flagged.

## 6. Upload limits (owner-approved, 20 October 2026)

| Setting (area "Uploads", all sensitive: maker ≠ checker) | Default | Range |
|---|---|---|
| `uploads.max_bytes` file size | 50 MB (was 10 MB; 25 MB for bulk and intake) | 1–200 MB |
| `uploads.max_columns` per sheet | 512 (was a fixed 128) | 64–4,096 |
| `uploads.max_rows` per sheet (data rows) | 100,000 (was a fixed 50,000) | 1,000–1,000,000 |
| `uploads.max_cells` per workbook | 26,000,000 (was a fixed 2,000,000) | 1–100 million |

Per organisation (D-028): like `uploads.max_bytes`, the column, row and cell caps resolve organisation → environment →
platform → default, and only Karma's platform administrators set an organisation's value (second approver, audit). The
resolved caps are passed into the workbook and CSV readers at every upload call site (data upload, column mapping,
location and onboarding uploads, masters, governance layout import, the owner template inventory, wages hand-off,
contractor ESIC files, bulk imports and the intake check), so one organisation's override never affects another
(`TestUploadColumnCapPerOrganisation`). Files that are not an organisation's upload use the defaults.
The settings screen shows each with help, range checks and a preview of what the proposed limit allows (sheet size,
rows at full width, a 250-column register, memory at the cap). Upload screens read the live values
(`settings.js uploadLimits`): the data upload states the caps, and the bulk upload card refuses an oversized file before
sending it (vitest "upload screens read the live upload caps"). The router reloads the caps before every tabular upload.

To make such files readable the worksheet reader now streams the decompressed sheet and scans it without
`encoding/xml` per cell, and keeps one string per row; control totals read the file a row at a time.
Measured on a synthetic 250-column × 100,000-row register (`TestLargeRegister250x100k`): the .xlsx is **130 MB** (so
it needs `uploads.max_bytes` raised from the 50 MB default; real exports with repeated values compress better), read in
14–19 s, control totals in 16–21 s (two runs on a shared container), peak heap 2.0 GB. Handler work after reading (mapping session storage, conversion)
is measured end to end below.

End to end (`RECORDS_SCALE_TESTS=1 go test ./platform -run TestMappingScale250x100k`): a synthetic 250-column ×
100,000-row register (identity, basic, 240 allowance heads summed into one field, gross, deductions, net; 62 MB as
.xlsx) through column mapping, conversion, validation and a bundle preview. Before the fix the mapping upload was
refused (a fixed 5,000-row cap) and, with the cap lifted, its staged cells added about 900 MB to `platform.json` until
the disk ran out. Staged cells now live in a compressed sidecar (`store_mapping_cells.go`), data rows share the raw
rows' memory, and the mapping row cap follows `uploads.max_rows`:

| Step | Time | Peak heap |
|---|---|---|
| Mapping upload (intake check, read, stage, store) | 38 s | 1.6 GB |
| Convert to a dataset (100,000 employees) | 26 s | 2.0 GB |
| Validation, free tier (F's engine), before | 2 min 41 s – 2 min 59 s | 3.4–3.7 GB |
| Validation, free tier, grouped while emitted (26 October 2026) | 17–21 s | 1.14–1.28 GB (3 runs) |
| Bundle preview (quick bundle, this month's registers) | 0.02 s | 0.8 GB |

`platform.json` after conversion: 46 MB (the dataset; staged cells are removed on conversion). Upload and conversion
stay near the reading figure. Validation streams: each finding is grouped as it is emitted, groups at the PG-L08
threshold spill their per-employee rows to a file (`GET /validations/exports/{export_id}.csv`), and the report holds
the 83 grouped findings in place of 902,007 individual ones. The engine alone (`RECORDS_SCALE_TESTS=1 go test
./compliance -run TestValidateScale100k`) peaks at 0.80–0.87 GB heap and 930 MB process RSS (from 2.0–2.9 GB). With
`RECORDS_SCALE_UNCHUNKED=1` it also runs the unchunked engine and checks that the report hash and the 902,000 member
rows are identical.

## 7. Open items

- Validation of a 100,000-employee month: done (about 20 s, below 1.3 GB; see §6). The report still lists one
  register block per employee (200,008 blocks, 50 MB of JSON). Datasets still live in `platform.json` (46 MB for this
  one), rewritten on every store write until phase 3 PostgreSQL.
- Handwriting: waiting for the AI workstream's vision endpoint (contract in CONTRACTS_PHASE2.md, workstream U notes).
- Bulk "mark filed" keeps C's rule that the acknowledgment PDF must be attached first; a bulk PDF attach (zip of
  PDFs named by return id) would complete it.
- Employee transfers: the bulk change sets the home location and records the move in the posting details. When
  the dated site assignments of R07.14 (`employee_transfers.go`) are merged, the transfer rows should write an
  assignment through `transfersAssignments` instead.
- Jobs and previews are held in memory (30 minutes); a restart loses an uncommitted preview (the file is
  uploaded again). Persisting them belongs with the PostgreSQL store in phase 3.
- A hub page listing every bulk import in one place is not built; each card sits on its own screen.

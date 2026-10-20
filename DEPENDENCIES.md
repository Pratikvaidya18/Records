# Dependencies and configuration

## Core application

- `backend/go.mod` and `go.sum` pin Go modules. `interim-registers/storage` resolves to the included `backend/storage` module using the existing local replace directive.
- `backend/storage/go.mod` and `go.sum` describe the pgx-based repository. The database is not provisioned or wired into the executable.
- `frontend/package-lock.json` pins npm dependencies. Install with `npm ci`; installed packages are not committed.
- Required `go:embed` JSON, SQL, renderer scripts, workbook and font assets are included.
- PDF signing (workstream O1, D-023) adds no new module and no binary. `backend/pdfdoc` (PDF reader, page
  extraction, incremental update) and `backend/signing` (CMS / PAdES signer and verifier) use the Go standard
  library. PKCS#12 files are read with `golang.org/x/crypto/pkcs12` from `golang.org/x/crypto` v0.37.0, already pinned
  in `go.mod` (BSD-3-Clause). Tests use poppler `pdfsig` (already present for the output verifier) when available, and
  `openssl` only to export a throwaway PKCS#12 test file; neither is needed at run time.

## OCR for scanned uploads (workstream U)

| Component | Version (Ubuntu 24.04 package) | Licence | Pin |
|---|---|---|---|
| Tesseract OCR engine | `tesseract-ocr` 5.3.4-1build5 (`libtesseract5` 5.3.4-1build5, Leptonica 1.82.0) | Apache-2.0 (Leptonica BSD-2-Clause) | `/usr/bin/tesseract` sha256 `9f831cab7525c3dab04af41bda35182af7ea1df9dceeaaa2f3bf207ac45c06a5`; checked by the image build and, at run time, by `RECORDS_TESSERACT_PATH` + `RECORDS_TESSERACT_SHA256` before every run |
| Language packs (tessdata) | `tesseract-ocr-{eng,osd,hin,kan,tam,tel,mar,guj,ben}` 1:4.1.0-2 | Apache-2.0 | manifest `/app/tessdata.sha256` (`RECORDS_TESSDATA_MANIFEST`); eng `7d4322bd…70b2`, hin `4c73ffc5…2825`, kan `bd31e6b6…61d8`, tam `d02fbec2…12c6ec`, tel `d10691fd…ab5`, mar `0ba3f2d1…cb61`, guj `fa696586…df34`, ben `31163084…5964`, osd `9cf5d576…00ff` |
| poppler-utils (`pdftoppm`, `pdftotext`) | 24.02.0-1ubuntu9.10 | GPL-2.0-or-later, run as a separate program (no linking) | package version pinned in `deploy/Dockerfile` |
| LibreOffice (legacy .xls / .xlsb / .ods conversion) | as installed by the operator | MPL-2.0 | `RECORDS_SOFFICE_PATH` + `RECORDS_SOFFICE_SHA256` (same pin as notices) |

Optional second OCR provider: a vision-language model (for example Qwen2.5-VL 7B Instruct, Apache-2.0) served by the
operator behind an OpenAI-compatible HTTPS chat-completions endpoint, set in the settings registry
(`intake.ocr_vlm_url`, sensitive; model `intake.ocr_vlm_model`; bearer key from `RECORDS_OCR_VLM_KEY`). Records ships no
model weights and makes no call unless the endpoint is set. Every value the model reads needs a person's confirmation.
Tesseract runs single-threaded (`OMP_THREAD_LIMIT=1`): deterministic, and multi-threaded runs stalled in the sandbox.

## Experimental Form XVII and summary renderer

The existing experimental source imports Python 3, openpyxl and PyMuPDF. Its earlier implementation documents openpyxl 3.1.5 and PyMuPDF 1.26.6. The PyMuPDF dependency remains unqualified: an approved version, security review and distribution/licensing review are required before provisioning or running this renderer. This handoff does not recommend installing or executing that path. Preserve all font licence notices. No LibreOffice runtime is used by the current direct renderer.

## Optional Form T workers: unavailable in this handoff

Operator configuration replaces machine-specific absolute paths:

- Synthetic preview: `RECORDS_FORM_T_PREVIEW_WORKER_ROOT`, `RECORDS_FORM_T_PREVIEW_PYTHON`
- Source output: `RECORDS_FORM_T_SOURCE_OUTPUT_WORKER_ROOT`, `RECORDS_FORM_T_SOURCE_OUTPUT_PYTHON`

Each value must be an absolute path. An unset or invalid configuration fails closed. These variables locate dependencies; they do not override any worker, compiler, native-engine or interpreter hash. Existing hash checks are unchanged.

The preview expects `run_worker.py`, `author_workbooks.mjs`, `readback_workbooks.mjs`, `validate_saved.py`, `DEPENDENCY_PINS.json` and `WORKER_PINS.json`, together with their pinned template/compiler/native-tool dependencies. Source output additionally expects `preserve_template_package.py`, `sanitize_derivative_metadata.py` and `verify_pdf_structure.py`. Those worker bundles are not included. The source-output freeze pin remains unresolved, so setting paths alone cannot enable it.

`RECORDS_FORM_T_SOURCE_READINESS=enabled` and `RECORDS_FORM_T_COMPLETE_SOURCE=enabled` expose bounded synthetic source-review features. `RECORDS_FORM_T_SOURCE_OUTPUT=enabled` also requires the unavailable pinned source-output worker. Do not bypass these checks or substitute illustrative output for a failed source-driven job.

## Optional legacy evidence bridge

`RECORDS_EVIDENCE_BRIDGE` and `RECORDS_EVIDENCE_PYTHON` must identify separately reviewed absolute paths. The bridge is not bundled. Its live UI test requires that service; ordinary CSV/XLSX intake does not.

## Test-only external dependencies

- The Form T source service's mock lifecycle fixtures are included at `backend/internal/formtsourceoutput/testdata/synthetic-source`. They contain clearly synthetic identities, small illustrative amounts and source lineage. They are not native PDF/XLSX outputs or evidence of layout acceptance.
- `RECORDS_ORIGINAL_TEMPLATE_TESTS=1` also requires `RECORDS_ORIGINAL_TEMPLATE_DIR` for separately supplied blank input workbooks. Otherwise that optional test is skipped.
- Python privacy-vector regeneration needs the separately maintained `privacy-next` source. The included frozen vectors can still be tested without it; regeneration skips when absent.
- `RECORDS_TEST_DSN` is a test database connection string, not a production setting. Never commit its value. Native PostgreSQL tests skip without an explicitly configured database.
- `jsqr` **1.4.0** (npm, Apache-2.0, pure JavaScript, no dependencies; tarball sha256
  `b5299b37917a1fe7a8cab9dd5cc6b8accf82663add80abe5bf7761a921cc6602`, integrity
  `sha512-dxLob7q65Xg2DvstYkRpkYtmKm2sPJ9oFhrhmudT1dZvNFFTlroai3AWSpLey/w5vMcLBXRgOJsbXpdN9HzU/A==`): frontend dev
  dependency, used only by `frontend/tests/v2-mfa-qr.test.js` to prove the server's two-factor enrolment QR codes decode
  to the exact `otpauth://` address. It is never bundled into the application.
- Native renderer and native Form T checks remain opt-in. Their environment flags and fixture requirements are defined in the relevant test source. A skipped test is not a passing integration.

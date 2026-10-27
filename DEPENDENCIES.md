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

## Self-hosted AI models and servers (workstream AI, D-026)

Optional. Nothing here is needed unless AI is switched on (`providers.ai`, or the `RECORDS_AI_*` variables); without it
every feature keeps its rule-based path. Records' only client is `backend/aiclient` (Go standard library, no new
module). Every model runs on the owner's infrastructure; `aiclient.CheckEndpoint` refuses hosted AI services.
Licences were read on 20 Oct 2026 from each repository's `LICENSE` file or, where the repository has none, its model
card front matter; the sha256 values are the Git LFS object ids of the pinned revision, re-computed locally for the
files that were downloaded (marked *verified locally*). `deploy/ai/fetch-models.sh` downloads by revision and refuses
any file whose sha256 differs.

| Component | Version / revision | Licence (where read) | Size | sha256 |
|---|---|---|---|---|
| llama.cpp server, CPU (container) | `ghcr.io/ggml-org/llama.cpp:server-b6800` | MIT (`LICENSE` at tag b6800) | image | index digest `sha256:175302c5a84cf79aab7aea6b9b036f914d31d78bb007b7fed0d2ee33cf5d1a72` |
| llama.cpp release binaries used for the evaluation | `llama-b6800-bin-ubuntu-x64.zip` (build 0398752d) | MIT | 13,098,492 B | `1acbf4a98ef27642f09b121def84144dde77b773f1dd6bfd6f131a370c81f7cf` (verified locally) |
| vLLM, GPU (container, optional) | `vllm/vllm-openai:v0.11.0` | Apache-2.0 (`LICENSE` at tag v0.11.0) | image | index digest `sha256:014a95f21c9edf6abe0aea6b07353f96baa4ec291c427bb1176dc7c93a85845c` |
| Chat, CPU / UAT: Qwen2.5-1.5B-Instruct GGUF Q4_K_M | `Qwen/Qwen2.5-1.5B-Instruct-GGUF` @ `91cad511…` | Apache-2.0 (`LICENSE` in repository; base model `Qwen/Qwen2.5-1.5B-Instruct` `LICENSE` Apache-2.0) | 1,117,320,736 B | `6a1a2eb6d15622bf3c96857206351ba97e1af16c30d7a74ee38970e434e9407e` (verified locally) |
| Chat, production: Qwen2.5-7B-Instruct GGUF Q4_K_M (CPU) | `Qwen/Qwen2.5-7B-Instruct-GGUF` @ `bb5d59e0…`, 2 parts | Apache-2.0 (`LICENSE` in repository) | 3,993,201,344 B + 689,872,288 B | part 1 `dfce12e3862a5283ccfb88221b48480e58745165de856439950d0f22590580db`, part 2 `539cf93f78e887edea1c04e2d7d8cdaca9d01dae9c9025bcb8accbe29df3d72a` |
| Chat, production: Qwen2.5-7B-Instruct (GPU, vLLM, bf16 safetensors) | `Qwen/Qwen2.5-7B-Instruct` @ `a09a35458c702b33eeacc393d103063234e8bc28` | Apache-2.0 (`LICENSE` in repository) | about 15.2 GB (4 shards) | record per shard at go-live (not downloaded here) |
| Vision OCR: Qwen2.5-VL-7B-Instruct GGUF Q4_K_M + projector Q8_0 | `ggml-org/Qwen2.5-VL-7B-Instruct-GGUF` @ `508edd0a…` | Apache-2.0 (model card front matter of `Qwen/Qwen2.5-VL-7B-Instruct`, which has no `LICENSE` file; same in the GGUF repository) | 4,683,072,032 B + 853,119,712 B | model `9258bf05b12686d097ff3b6b18d968ab393649780aa2b3cd67fec43d50554392`, mmproj `2ddb555391bae966e412deab9e07b58afa18bcc06930ba0f1c78a3695ab9e506` |
| Vision, evaluation stand-in on this CPU: Qwen2-VL-2B-Instruct GGUF Q4_K_M + projector Q8_0 | `ggml-org/Qwen2-VL-2B-Instruct-GGUF` @ `bb307c03…` | Apache-2.0 (`LICENSE` in `Qwen/Qwen2-VL-2B-Instruct`) | 986,046,944 B + 709,883,360 B | model `5745685d2e607a82a0696c1118e56a2a1ae0901da450fd9cd4f161c6b62867d7`, mmproj `a0ad91f00a7a80dcf84d719a61b00ee2e07b71794f4ee2dfa81a254621a8c418` (both verified locally) |
| Embeddings: BAAI bge-m3 GGUF Q8_0 | `gpustack/bge-m3-GGUF` @ `2d48f173…` (conversion of `BAAI/bge-m3` @ `5617a9f6…`) | MIT (model card front matter of both repositories) | 634,553,760 B | `950f4a8e5e19477a6d3c26d2f162233c20002c601f75e4b002e3239997821167` (verified locally) |

Not used, on purpose: Qwen2.5-3B-Instruct and Qwen2.5-VL-3B-Instruct carry the *Qwen Research License* (non-commercial),
and Qwen2.5-72B-Instruct the *Qwen License* (commercial terms with a user threshold); both were read from the
repositories on 20 Oct 2026. `multilingual-e5` (MIT) is the documented alternative to bge-m3. The bge-m3 GGUF is a
third-party conversion; the owner may prefer converting the original weights with llama.cpp's `convert_hf_to_gguf.py`
and pinning the result instead.

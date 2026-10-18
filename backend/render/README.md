# Experimental draft renderer

This package contains the earlier direct-PDF Form XVII and data-quality summary renderer. It is separate from source-driven Form T generation.

The experimental source uses Python 3, openpyxl and PyMuPDF for controlled draft geometry from the saved workbook. The PyMuPDF dependency remains unqualified. An approved version and security/licensing review are required before provisioning or running this path. Required workbook and font assets are included, and original font licence notices are retained. The code uses Unix process control and Python Unix modules.

Template IDs and renderer/dependency hashes remain pinned. Exact decimal validation and numeric width checks can block generation. No silent rounding, shrinking or fabricated output is introduced by this handoff.

The supplied specimen workbook includes labelled dummy examples and illustrative rule text. It is not an approved legal source. Draft pagination, language support, source Arial substitution and Kannada search/copy remain bounded limitations. This package does not resolve the exact bilingual Form T requirement.

See the root [STATUS.md](../../STATUS.md), [DEPENDENCIES.md](../../DEPENDENCIES.md) and [VERIFICATION.md](../../VERIFICATION.md). Earlier test receipts outside this package are not current handoff verification.

## PDF engine selection

`RECORDS_PDF_ENGINE` selects the PDF writer explicitly:

| Value | Behaviour |
| --- | --- |
| unset / empty | `pymupdf` (historical default; unchanged, so nothing changes silently) |
| `pymupdf` | `helper.py` fills the workbook and calls `direct_pdf.render` (PyMuPDF, **on hold** pending review) |
| `chromium` | `helper.py <dir> --xlsx-only` writes `draft.xlsx` and `runtime.json` only; `direct_pdf.py` is not staged and `fitz` is never imported. Go reads the exact returned `draft.xlsx`, builds a controlled HTML grid and prints it with headless Chromium |
| anything else | blocked: `PDF_ENGINE_UNAVAILABLE` (field `RECORDS_PDF_ENGINE`) |

Chromium mode requires `RECORDS_CHROMIUM_PATH`: an absolute path to an existing executable regular file (symlinks are resolved and the resolved file is run and hashed). Otherwise generation fails closed before any work with `PDF_ENGINE_UNAVAILABLE` (field `RECORDS_CHROMIUM_PATH`). `RECORDS_CHROMIUM_SHA256` (64 lowercase hex) is **mandatory**. It is verified when the engine is selected and again immediately before Chromium runs, and a missing or mismatched pin blocks with `PDF_ENGINE_UNAVAILABLE` (field `RECORDS_CHROMIUM_SHA256`). Only the main executable is hashed. Chromium's shared libraries, `.pak` resources, ICU data and crash handler are not covered by the pin, so deployments must install Chromium in a root-owned, read-only directory. Chromium is started with `--virtual-time-budget` so the embedded fonts load before printing. Without it, about 1 run in 6 printed Kannada before its font was ready. The verifier now rejects that case, because shaped Kannada requires the embedded Noto Sans Kannada font.

Chromium flags: `--headless --disable-gpu --no-pdf-header-footer --disable-extensions --disable-background-networking --host-resolver-rules="MAP * ~NOTFOUND" --disable-crash-reporter --disable-breakpad --no-first-run --no-default-browser-check --user-data-dir=<temp> --print-to-pdf=<dir>/draft.pdf file://<dir>/draft.html`. `--no-sandbox` is added **only** when the process runs as uid 0 (as in this development container). Production must run as a non-root user so the Chromium sandbox stays enabled; the manifest records `chromium_sandbox`. Chromium runs with the same 90 s context, process-group SIGKILL and `WaitDelay` pattern as the Python helper, with a private HOME/XDG/TMPDIR inside the temp directory.

### Integrity controls in chromium mode

- Font files copied to the temp dir are verified against the same SHA-256 pins as `direct_pdf.py` `PINNED` (`PINNED_FONT_MISMATCH` otherwise; a test keeps both pin lists identical). The *verified bytes* are embedded as `data:` URIs, so Chromium never re-reads a file after verification.
- HTML: every cell value, footer and sheet name is HTML-escaped; no user CSS; no scripts; CSP `default-src 'none'; style-src 'unsafe-inline'; font-src file: data:`. Font stack `"RecLatin"` (Liberation Sans) then `"RecKannada"` (Noto Sans Kannada), so Kannada is shaped by Chromium/HarfBuzz and remains Unicode text.
- Layout checks mirror `direct_pdf.py` and map to the same codes: `LAYOUT_AMOUNT_WIDTH` and `CELL_TEXT_OVERFLOW` become `BlockedError` with field `SHEET!A1` (as `layoutFailure` does for Python); `UNSUPPORTED_GLYPH`, `INVALID_TEXT`, `FORMULA_NOT_ALLOWED`, `UNEXPECTED_SHEET` and `PINNED_FONT_MISMATCH` are renderer failures. Glyph coverage and text widths use the pinned fonts' own `cmap`/`hmtx` (unkerned advances, as `fitz.Font.text_length`).
- PDF postconditions (fail closed): starts with `%PDF-`, has `%%EOF`, no object streams, number of `/Type /Page` objects **and** the page-tree `/Count` equal the planned page count, every `MediaBox` is A4- or A3-landscape within 1 pt and the A4 count equals the status-page count, and every embedded `/BaseFont` is a subset of Liberation Sans / Noto Sans Kannada (no silent system-font fallback: `PDF_FONT_NOT_PINNED`).
- Manifest: `pdf_engine` records `name`, `selected_by` and, for Chromium, `chromium_version` (from `--version`), `chromium_sha256`, `chromium_sha256_pinned`, `chromium_sandbox`, `html_sha256`, `html_grid_version`, `planned_pages`. `runtime` gains `page_map`, `font_sha256`, `cells_written`, `shaped_cells`, `pdf_sha256`, `html_sha256`, `pdf_embedded_fonts`. `qualification` stays `UNQUALIFIED_DRAFT_ONLY`; PyMuPDF mode now also records `pdf_engine.name = pymupdf`.

### Geometry: same as direct_pdf.py

Same sheets and chunking (DRAFT_STATUS rows 1–10 on A4 landscape 841.89×595.28 pt; each FORM_XVII_* rows 1–32 × 25 columns on A3 landscape 1190.55×841.89 pt; DATA_QUALITY_SUMMARY header row 1 repeated with 16 data rows per page × 7 columns on A3). Margin 22 pt; column widths `width×5.25` stretched to the printable width; rows `height or 15` × `scale = min(hfit, vfit, 1.5)`; merged ranges anchored at their top-left cell; solid fills; border lines of `0.35×scale` centred on cell edges; font size `sz×scale` (default 11); bold; horizontal left/center/right; text inset `1.5×scale`, top-aligned; Latin line height 1.1, Kannada 1.15; same footers and `PDF page N` / `Form page i of n` positions. The Go xlsx reader reproduces openpyxl semantics (column widths keyed by `<col min>`, default width 13, missing cells use style 0) and `TestXLSXReaderMatchesOpenpyxlPython` checks it against openpyxl for both templates.

### Known differences from direct_pdf.py

- Chromium lays pages out in CSS pixels: page boxes come out as 841.92×594.96 pt (A4) and 1191.12×841.92 pt (A3), i.e. up to ~0.6 pt off; content is still placed in the planned point coordinates.
- Latin line breaking is computed in Go with the PyMuPDF `insert_textbox` greedy algorithm and emitted as explicit lines (kerning/ligatures off, so Chromium widths equal the measured advances). The overflow test is `lines × fontsize × 1.1 > box height`; PyMuPDF's exact first-baseline/descender arithmetic may differ by a fraction of a line, and the baseline inside a line box can differ by < 1 pt.
- Kannada cells are wrapped by Chromium after HarfBuzz shaping. The `CELL_TEXT_OVERFLOW` pre-check uses *unshaped* advances (PyMuPDF used Story with `scale_low=1`), so it is an estimate; overflowing Kannada text would be visible, not clipped. No ActualText spans are needed because Chromium emits ToUnicode maps; extraction of conjuncts is viewer dependent.
- Italic flags are ignored in both engines (only regular/bold pinned faces exist).
- PDF metadata: Title is set; Author/Subject are not (Chromium does not map HTML meta to PDF info). Producer is `Skia/PDF`. PDF bytes are not reproducible run-to-run (creation date); the HTML (`html_sha256`) is deterministic.
- Date-formatted numeric cells fail closed (`XLSX_DATE_CELL_UNSUPPORTED`) instead of being stringified as Python datetimes; none occur in current workbooks.

### Tests

- `go test ./render/ -skip 'Real|Python'`: unit tests for HTML generation (escaping, CSP, merged-cell geometry, page chunking, Kannada as text, layout blockers, engine selection, PDF postconditions); no Python or Chromium needed. Tests that would run `direct_pdf.py`/PyMuPDF (`TestRenderIntegration`, `TestFormulaLiteral`, `TestPaginationKannadaFixtures`, `TestLargePaginationFixture`) remain gated by `RENDER_INTEGRATION` / `RENDER_PAGINATION` / `RENDER_LARGE` and must not be enabled while PyMuPDF is on hold.
- `RECORDS_RENDER_PYTHON=1 go test ./render/ -run Python`: Go reader vs openpyxl (runs `helper.py --xlsx-only`; never imports fitz).
- `RECORDS_PDF_ENGINE_TEST_CHROMIUM=/path/to/chrome go test ./render/ -run Chromium`: generates both templates via Chromium, checks page count, manifest and `pdftotext` text (incl. Kannada). `RENDER_SAMPLE_DIR` saves the PDFs.

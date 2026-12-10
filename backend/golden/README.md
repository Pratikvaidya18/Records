# golden — behaviour-preservation safety net (detangle plan D0)

Tests only. Before and after every mechanical split PR (D1–D14 in `detangle-20261210/PLAN.md`) this must give identical results.

| test | what it does | baseline (committed) |
|---|---|---|
| `TestGoldenRegisters` | renders **every catalogue format** (library.Load) for two fixed locations (Bengaluru/KA, Mumbai/MH) on a fixed 12-employee × 2-month dataset (`fixtures_test.go`; no clock, env or DB). Digest per format+location: SHA-256 of the whitespace-normalised planned HTML (the text that would be printed), SHA-256 of the XLSX package parts (ignoring `docProps/core.xml` timestamps), count of missing facts, or the blocking error text. | `testdata/render_digests.json` |
| `TestGoldenKeyRegistersNonBlank` | non-blank check on 9 key registers (Karnataka Form T muster/wages, S&E Form T I/II and VI slip, Maharashtra CLRA Part I and XIX slip, central Code on Wages IV and V), both locations: no blocking error, every employee of the location printed, and wage figures (registers/slips) or attendance marks P/WO (muster rolls) present in the planned print text. | — (assertions) |
| `TestGoldenKeyRegistersRealPDF` | opt-in (`RECORDS_PDF_ENGINE_TEST_CHROMIUM=/path/to/chrome`, needs `pdftotext`): prints 3 of those through the pinned Chromium engine and runs the same checks on the PDF text layer, plus `%PDF` header and ≥ 1 page. | — (assertions) |
| `TestGoldenValidation` | runs `compliance.Engine.Validate` (platinum tier, both periods) on the same fixture; compares checks run/passed, unchecked list, rule-outcome count and every finding (check, severity, employee, location, period, field, observed, expected, message). | `testdata/validation_findings.json` (hash + summary); readable copy `testdata/validation_report.json` |

```
cd backend
go test -timeout 30m ./golden                       # compare with baselines
GOLDEN_UPDATE=1 go test -timeout 30m ./golden       # rewrite baselines — review the diff, never in a split PR
GOLDEN_FORMATS='^clra-haryana' go test ./golden     # subset (cannot be combined with UPDATE)
GOLDEN_WORKERS=4 …                                  # parallel renders (default 6; 2 with GOLDEN_PDF)
GOLDEN_PDF=1 go test ./golden                       # also print through Chromium; digest = pdftotext text + page count
                                                    # (baseline testdata/render_digests_pdf.json, created with GOLDEN_UPDATE=1 GOLDEN_PDF=1)
GOLDEN_DUMP=/tmp/a go test ./golden                 # write full artefacts; run on two commits, then diff -r /tmp/a /tmp/b
```

Needs `formats/source` (skips if absent), `python3` with openpyxl for the XLSX layer (same as production), and `pdftotext` + Chrome only for `GOLDEN_PDF`. A full run renders 712 formats × 2 locations and spawns one python process per render, so it takes minutes, not seconds; `-short` skips it.

Report-only checkers live in `../tools` (not wired into CI; the CI hookup follows PR #16, which owns `.github/workflows`):
`go run ./tools/archcheck` (import rules in `tools/archcheck/arch.rules`) and `go run ./tools/sizecheck` (files > 800, functions > 150, `init` > 50 lines, `.vue` > 500). Both exit 0 unless `-strict`.

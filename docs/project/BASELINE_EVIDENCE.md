# Baseline reproduction evidence — 18 October 2026

Environment: Linux cloud container (16 CPU, 15 GiB), running as uid 0. Go 1.24.7, Node 22.22.0 / npm 10.9.4, Python 3.13.16, PostgreSQL 16.15, Playwright Chromium build 1194. PyMuPDF **not installed** (held dependency, D-004). openpyxl 3.1.5 is installed.

These results come from this session's runs against commit `fab4b21` (the unmodified import). Historical figures in `VERIFICATION.md` are not repeated here as evidence.

## Source identity

| Check | Result |
|---|---|
| Remote state before work | `origin/main` = `824ab4d` (README only). No other branches. |
| Manifest verification | 340/340 listed files match size and SHA-256. No unlisted or missing files. `MANIFEST.json` SHA-256 `3503fb71ae71acdbf096ccf228a4c95484270c1ba0d2a450fa3dd4c2f75965ee` matches the handover notes. |

## Installs (network, clean)

| Command | Result |
|---|---|
| `cd backend && go mod download && go build -buildvcs=false ./...` | Pass |
| `cd frontend && npm ci` | Pass, 113 packages, 0 vulnerabilities reported. `EBADENGINE` warning: lockfile requires Node `^22.22.2 \|\| ^24.15.0`, but the container has 22.22.0. This is the first clean network install recorded for this snapshot. |

## Tests

| Suite | Command | Result |
|---|---|---|
| Go root + packages | `go test -buildvcs=false -skip 'TestApplicationRealRendererSyntheticSequence\|TestApplicationGoPrivacy' ./...` | 14 packages ok, **1 failure**: `TestEvidenceFailedPersistencePreservesPriorIndex` |
| Root-cause of that failure | Re-run with `setpriv` dropping `CAP_DAC_OVERRIDE` | **Pass.** The test relies on a read-only directory, and root ignores directory permissions. Environmental, not a product defect. Fixed in the test: it now detects the condition and **skips** with a reason (see WORKLOG). |
| Storage module unit | `cd backend/storage && go test ./...` | Pass. `TestPostgres` skipped (no DSN). |
| **Storage native PostgreSQL** | Schema applied by `records_owner` in one transaction. Runtime role `records_runtime` granted only USAGE, SELECT/INSERT and UPDATE(revision). Then `RECORDS_TEST_DSN=… go test -race -count=1 -v ./...` | **Pass, including `TestPostgres`** (isolation, CAS conflict, rollback, reconnect, immutability, site containment). The constructor privilege checks accepted the constrained role. First executed native evidence for this module. Caveat: the immutability sub-test would also pass on missing privileges alone. A trigger-level test is still owed (see open items). |
| Frontend build | `npm run build` | Pass. Chunk warning: 558.8 kB JS. |
| Frontend DOM | `vitest run --maxWorkers=1 --no-file-parallelism --exclude '**/*live*' --exclude '**/flow.test.js'` | **464/464 pass, 22 files**, first run (no cache cleaning needed). |
| Frontend live API suites | The same runner on `tests/flow.test.js` plus `tests/*live*.test.js` against the real synthetic API on 127.0.0.1:8080 | 9 files pass (18 tests), 3 files skipped (Form T env-gated), **1 fail**: `source-evidence-live`. That test needs the external evidence bridge, which is not bundled (gap G14, blocked). First recorded run of the live suites. |

## Not run (held or blocked)

- Tests that invoke `backend/render` with PyMuPDF: `TestApplicationRealRendererSyntheticSequence`, `TestApplicationGoPrivacy` and any render path that reaches `direct_pdf.py`. Held under D-004.
- Native Form T preview/source-output workers. Bundles are absent and the pin is pending (D-005).
- Original blank-template opt-in tests. `RECORDS_ORIGINAL_TEMPLATE_DIR` has not been supplied.

# Records — work log and resume point

Read this first when resuming. Newest entries at the top. Decisions are in `DECISIONS.md`, reproduced evidence in `BASELINE_EVIDENCE.md`, the pilot slice in `PILOT_SLICE.md`, and open gaps in `GAPS_AND_BLOCKERS.md`.

## How to resume

1. `git checkout records/baseline-and-pilot` (local branch; see D-002 for push status).
2. Follow `RUNBOOK.md` to start PostgreSQL (optional), the synthetic API and the Vite server.
3. Run the checks listed under "Verification commands" in `RUNBOOK.md`.
4. Continue from "Next concrete steps" below.

## Workstreams and file ownership (session of 2026-10-18)

| Workstream | Owner | Files owned | Status |
|---|---|---|---|
| Integration, journey E2E, bundle delivery, docs | Lead/integrator | `backend/outputs*.go`, `backend/main.go` (Finding fields), `backend/validate.go` (keyed literal only), `frontend/src/App.vue`, `frontend/src/MappingColumnReview.vue` (label only), `frontend/src/style.css`, `frontend/e2e/**`, `frontend/playwright.config.js`, `qa/verify_pilot_outputs.py`, `docs/project/**` | In progress |
| Rendering engine without the held dependency | Rendering worker (separate workstream) | `backend/render/**` | See PILOT_SLICE.md |
| Header modes in guided intake (gap G03) | Frontend worker (separate workstream) | `frontend/src/GuidedIntake.vue`, `frontend/tests/guided-intake-header-modes.test.js` | Done: 5 new tests. DOM suite 469/469. Live API accepted `none` and reviewed `multi`. |
| Independent review | Review worker (separate workstream, did not author the code) | Read-only | Scheduled after integration |

The workers are separate workstreams in the same container. They are not independent human QA, legal or form reviewers. Their reviews are recorded as **engineering review**, and human acceptance stays pending.

## Log

### 2026-10-18

- Imported the verified snapshot (commit `fab4b21`). Reproduced the baseline (see `BASELINE_EVIDENCE.md`).
- Ran the storage module against real PostgreSQL 16 for the first time. Pass.
- Fixed a test portability issue: `TestEvidenceFailedPersistencePreservesPriorIndex` now skips with a reason when directory permissions are not enforced (root). It passes as an unprivileged process.
- Added `GET /api/batches/{id}/outputs/{v}/bundle.zip`. It returns the exact stored PDF, the XLSX, `manifest.json`, a limitations notice and `SHA256SUMS`. It is deterministic per version and refuses tampered or missing artifacts (`backend/outputs_bundle.go`, tests in `outputs_bundle_test.go`). Added the UI link "Download ZIP package".
- Output blockers now carry `employee_id` and the source evidence path (file/sheet/row/hash). The UI shows field, employee, output row and source. Before this change, a blank DA showed only "Supply this named field".
- Headerless columns now read "Column A · no header" instead of "Blank header (A)". Added styles for the header-mode review panels.
- Added Playwright journeys `frontend/e2e/pilot-journey.spec.js` (PJ-01 happy path, PJ-02 missing data). They run against the real API and browser, with on-screen captions and optional video.
- Added the independent output verifier `qa/verify_pilot_outputs.py`. It locates columns by Gazette heading, checks cells against the source CSV and hand-worked totals, extracts PDF text with poppler and verifies ZIP integrity.
- Found gap PG-01 (see `GAPS_AND_BLOCKERS.md`): output-specific required facts are checked only at output preparation, not on the checks screen.

# Records — work log and resume point

Read this first when resuming. Newest entries at the top. Decisions are in `DECISIONS.md`, reproduced evidence in `BASELINE_EVIDENCE.md`, the pilot slice in `PILOT_SLICE.md`, and open gaps in `GAPS_AND_BLOCKERS.md`.

> **Note of 14 December 2026.** This log is the resume point of October 2026 and has not been continued. Work now
> happens on short-lived branches off `main` (see [CONTRIBUTING.md](../../CONTRIBUTING.md)), not on
> `records/baseline-and-pilot`. The current status is in section 0 of [TRACKER.md](TRACKER.md), and the runbook
> for staging deploys is [RUNBOOK.md](RUNBOOK.md).

## How to resume

1. `git checkout records/baseline-and-pilot` (local branch; see D-002 for push status).
2. Follow `RUNBOOK.md` to start PostgreSQL (optional), the synthetic API and the Vite server.
3. Run the checks listed under "Verification commands" in `RUNBOOK.md`.
4. Continue from "Next concrete steps" below.

## Workstreams and file ownership (session of 2026-10-18)

| Workstream | Owner | Files owned | Status |
|---|---|---|---|
| Integration, journey E2E, bundle delivery, docs | Lead/integrator | `backend/outputs*.go`, `backend/main.go` (Finding fields), `backend/validate.go` (keyed literal only), `frontend/src/App.vue`, `frontend/src/MappingColumnReview.vue` (label only), `frontend/src/style.css`, `frontend/e2e/**`, `frontend/playwright.config.js`, `qa/verify_pilot_outputs.py`, `docs/project/**` | In progress |
| Rendering engine without the held dependency | Rendering worker (separate workstream) | `backend/render/**` | Done; review fixes applied by integrator |
| Header modes in guided intake (gap G03) | Frontend worker (separate workstream) | `frontend/src/GuidedIntake.vue`, `frontend/tests/guided-intake-header-modes.test.js` | Done: 5 new tests. DOM suite 469/469. Live API accepted `none` and reviewed `multi`. |
| Engineering review | Review worker (separate workstream, did not author the code) | Read-only | Done: `REVIEW_099543b.md` |

The workers are separate workstreams in the same container. They are not independent human QA, legal or form reviewers. Their reviews are recorded as **engineering review**, and human acceptance stays pending.

## Log

### 2026-10-18 (later)

- Chromium PDF engine integrated (D-007). PJ-01 and PJ-02 pass through the real UI, API and renderer.
- The independent verifier found padded quantities (`26.000000`), fixed by D-008. It now reports 109/109.
- Engineering review of `099543b` by a separate review pass: see `REVIEW_099543b.md`. All medium findings are fixed in `80e1c25`. While fixing them we found and fixed a Kannada font-loading race: 1 in 6 runs failed before the fix, 25/25 passed after.
- **Digest note:** the helper change, the quantity display and the engine identity change preparation digests. Re-requesting an existing output creates a new version instead of reusing the old one. Stored versions still verify against their own manifests.
- New gap PG-06: the queue and history screens have no client switcher.
- Walkthrough video recorded from build `491ad49` (`docs/evidence/pilot-491ad49/`).
- Test tooling note: Playwright 1.64 expects ffmpeg revision 1013, but the container has 1011, which cannot encode its VP9 input. For video capture only, `PLAYWRIGHT_BROWSERS_PATH` points to a scratch directory where `ffmpeg-1013/ffmpeg-linux` links to the system ffmpeg. `playwright install` was not run.

## Next concrete steps (Wave C, then D)

1. Run the storage repository in the executable behind an explicit `RECORDS_STORAGE=postgres` switch. There must be no JSON fallback, and synthetic-only mode stays. Prove restart persistence and isolation with the same PJ-01 journey.
2. Add a development identity adapter on top of `backend/access`, so reviewer and maker are distinct principals. Then add denied-access and self-approval tests to the journey.
3. Add correction and re-approval to the journey: change a source value, show the approval invalidated, regenerate v2, review again.
4. Add a client switcher on queue/history (PG-06) and a persona selector clearly labelled review-only.
5. Get owner decisions on B-01..B-08, especially the Form T specimen and the push/hosting authorisation.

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

## 2026-10-18 — owner UI/UX bundle
- Review fixes landed (a62c171, 26ab9ce; record in REVIEW_V2.md). Returns backend b5ee5fe.
- Owner bundle stored (7b6c9d6); contract CONTRACTS_ROLES.md; D-013.
- In flight: frontend shell/menus per MENU_CONFIG; backend roles, capabilities, members, personas.
- Next: update product-journey E2E to new routes + persona journeys; rerun all suites; record final video.

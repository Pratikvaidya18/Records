# Release report — tip a70e218 (20 Oct 2026)

Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

Synthetic data only.

**Tested tip: a70e218** = this round's commit ee499bf ("Release round: deployable image, suites current with the merged features, challan due-date intent") merged with `origin/claude/records-baseline-and-pilot` at b103688 (merge 3383714), plus a70e218 (state coverage file regenerated; the merged library had one more format). The docs commit that adds this report changes no code.

Where a result is for ee499bf (before the O1/Y/I/A merges) it says so: the race-detector runs, the Docker image, the speed check and the video. Go tests, vitest, the golden journey and the 1,413 scenario tests were rerun on the merged tip.

Every run used a fresh worktree and a private stack (API 8080/8081/8090, Vite 5197/5190), never the shared 8080/5173 servers. Go caches were under `/dev/shm`.

Machine: 4 vCPU Intel Xeon @ 2.10 GHz, 15 GB RAM, Linux 6.18, Go 1.24.7, Node 22.22, Playwright 1.64.1, Chromium 1194 (pinned by SHA-256), LibreOffice for notices.

## Summary

| Area | Result |
|---|---|
| `go vet ./...` | clean |
| `go test -p 1 ./...` (Chromium PDF engine) | **25/25 packages pass** on the tip (rrlib after the coverage regeneration; ee499bf also 25/25) |
| `go test -race -p 1 ./platform` | **pass, 0 data races** (25.8 min, ee499bf) |
| `go test -race -p 1 ./compliance` | **pass, 0 data races** (35 s, ee499bf) |
| vitest (runbook command, live and flow excluded) | **781/781 pass** on the tip (57 files; ee499bf 776/776) |
| vitest live suites (API on 8080) | 18 pass, 1 blocked (G14), 3 opt-in; opt-in Form T suites on an API with the Form T flags: 2 pass, 1 blocked (external worker) |
| Golden journey (`npm run test:golden`) | **12/12 pass** on the tip (1.6 min) |
| Scenario suites (`npm run test:scenarios`) | **1,413/1,413 pass** on the tip (11.2 min; includes 2 `test.fail` records of open gaps, which pass while the gap exists) |
| Release walkthrough (RW-01..RW-11, recorded on ee499bf) | **11/11 pass** |
| Speed (real Chromium, demo data, ee499bf) | first register 3.3 s, 30 registers 26.0 s (budget LAT-05: ≤ 5 s and ≤ 60 s) |
| Docker image `deploy/Dockerfile` (ee499bf) | **built and smoke-tested** (health 200, demo login 200, one-register bundle done, ZIP downloaded) |
| Walkthrough video | `docs/evidence/release-ee499bf/records-product-walkthrough.mp4` (4:02, 1440×900, H.264, 10.1 MB, 43 chapters) |

## 1. Go

- `go vet ./...`: clean.
- `go test -p 1 -count=1 ./...` with `RECORDS_PDF_ENGINE=chromium` and the pinned Chromium: all 25 packages pass on ee499bf (`docs/evidence/release-ee499bf/go-test.txt`). On the merged tip `rrlib` failed `TestCoverageFile` (the coverage file did not include a format the employee-documents workstream added); a70e218 regenerates it and the package passes; the other 24 packages pass.
  - Without the Chromium settings the root package's three "held renderer" tests (`TestApplicationRealRendererSyntheticSequence`, `TestApplicationGoPrivacyPreparePreviewReview`, `TestApplicationGoPrivacyCurrentDenials`) fail with 403: they default to the PyMuPDF engine, which is held (D-004) and not installed. The runbook skipped them; it now also gives the command that runs them with the Chromium engine, where they pass.
- Race detector, one package at a time:
  - `./compliance`: pass, no data race (35 s).
  - `./platform`: pass, no data race (1,550 s). The first run on this round found no data race but two waits that expired under `-race` (`TestEmployeeDocsOnDemoDataGenerateSignVerify` waited 4 s for an employee-documents run; `TestGoldenFlow` waited 15 s for a bundle and, from a subtest, failed its parent). The waits are now 90 s deadlines that return as soon as the job ends, and the golden flow fails its own subtest. The full rerun passed, including the timing-budget test `TestBulkEmployeeChanges10k` (4 s for 1,000 rows), which the race detector can exceed on a busier machine.

## 2. Frontend unit tests (vitest)

- Runbook command (`--maxWorkers=1 --no-file-parallelism`, live and flow excluded): 57 files, 781 tests on the tip (776 on ee499bf), all pass. The v2-ia "run stepper" test, reported earlier as known failing, passes on this build.
- Live suites against a fresh API on 127.0.0.1:8080: `flow.test.js` and 9 `*live*` files pass (18 tests).
  - `source-evidence-live`: fails because it needs the operator-configured source-evidence bridge, which is not in the repository (gap G14, blocked since the baseline).
  - The three Form T suites are opt-in (`FORM_T_*_QA_BASE_URL`). Run against a second private API started with `RECORDS_FORM_T_SOURCE_READINESS`, `RECORDS_FORM_T_COMPLETE_SOURCE` and `RECORDS_FORM_T_SOURCE_OUTPUT` enabled: readiness and complete-source pass; source-output is blocked with "The pinned source-output pipeline is unavailable" because the external worker is not frozen into the repository (`workerPinsSHA = "PENDING_SOURCE_WORKER_FREEZE"`, `RECORDS_FORM_T_SOURCE_OUTPUT_WORKER_ROOT`). Owner: the Form T source-output workstream.

## 3. Browser tests (Playwright)

- Golden journey, alone on a fresh stack: 12/12. It now follows the merged request and approval rules: answers are **validated** into a new dataset version, resolving is refused until a pack is regenerated from it, and the regenerated pack is the one approved (an approval of a pack built from superseded inputs is refused, R12.04).
- Scenario suites: first pass on the tip 1,367 passed, 34 failed, 12 not run. None was a test to weaken; each was triaged:

| Failures | Cause | Resolution |
|---|---|---|
| 15 data-page uploads, template download | The Data page gained a second upload card (bulk employee changes) and the template is now a "complete template" link | Locators scoped to the "Upload a dataset" card; one test also mutated a shared location row (fixed) |
| 6 menu tests (SC-140..145) | Later workstreams append screens (notifications, employee documents, year-end) to the MENU_CONFIG menus by design | MENU_CONFIG screens still checked exactly against the server's capabilities; appended screens excluded from that comparison |
| SC-175, SC-061 | A second "Compare plans" link (Platinum restructuring card) | First link (the paywall) used; every such link checked to point to Billing |
| SC-183 | Counts now shown with Indian digit grouping (1,039) | Expected numbers formatted the same way |
| SC-300 | The new Records header dictionary maps "Conv Allow" | Unknown header renamed; records_dictionary added to the precedence list |
| SC-240..263 | "pf challan kab hai" opened the challans module prompt instead of due dates | **Product fix** (assistant intent weights) with a unit test |
| SC-080, SC-083 | Owner-template Karnataka S&E layouts; the Bihar Code Form IV (no bindings, PG-17) is now refused before rendering instead of printed empty | Expectations follow; PG-17 stays open (SC-083b) |
| SC-094 | A BOCW site without wage data: every register refused by rule MAPP-023, bundle status `blocked` | Expected `blocked` with the rule; `blocked` added to the terminal statuses |
| SC-095 | PT and LWF are no longer offered as register presets; the page explains and links to Returns (PG-18) | Test checks the explanation and the API's 422 |
| SC-064, SC-065 | Tamil Nadu and Bihar minimum wages now come from owner tables; Haryana from a researched row under D-022 | Assertions cite the table or row actually used |
| SC-066 | R08.06: an unclassified component (special allowance) stops the 50% rule | Test classifies it first; figures re-derived independently (excess 2,250.00, employer PF Δ 180.00) |
| SC-067 | Owner data-completeness rules report fields the synthetic file does not carry | Only those rules are allowed; anything else fails |
| SC-151 | Nested groups with the same name in the add-person form | First group used; noted as an accessibility nit |

  Second pass on a fresh API: **1,413 passed, 0 failed** (10.0 min, ee499bf), and again on the merged tip a70e218: **1,413 passed, 0 failed** (11.2 min); golden journey on the tip 12/12. The `test.fail` records still open: SC-083b (PG-17) and SC-176 (PG-19).
- Release walkthrough (`frontend/e2e/release-walkthrough.spec.js`, RW-01..RW-11): 11/11; it is the source of the video.

## 4. Speed check

Real pinned Chromium, demo company, Sep 2026, one bundle of 30 registers across the 4 demo locations (9 formats, 36 pages), cold (no reuse), on the machine above with load average 2.3 before the run (6.8 just after):

| Measure | Result | Budget (LAT-05) |
|---|---|---|
| Time to first register | 3.3 s | ≤ 5 s |
| Time for 30 registers | 26.0 s | ≤ 60 s |

The same request again took 0.6 s / 2.6 s because unchanged registers are reused (identical inputs), which is not a cold measure. Earlier on this box a 127-register month for the golden-journey group took about 14 minutes under heavy shared load; the 30-register measure above is the release figure.

## 5. Deployable build

- Docker 29.8 was available. `deploy/Dockerfile` did **not** build before this round:
  1. without a `.dockerignore` the host `node_modules` replaced the one `npm ci` installed ("cannot replace to directory … node_modules with file");
  2. the web stage did not copy `docs/design/Records_UI_UX` (menu configuration and design tokens the workspace imports).
  Fixed in ee499bf (`deploy/Dockerfile.dockerignore`, one COPY line). Base images were pulled through a registry mirror (Docker Hub rate-limited this host); the build ran with the proxy build args and the CA secret, about 2 minutes once cached; image `records-demo:ee499bf`, 3.8 GB.
- Smoke test on the image (same settings as `deploy/compose.yaml`: read-only root, tmpfs, no-new-privileges, 1 GB shm): `GET /api/v2/plans` 200; demo admin login 200; a one-register bundle (Form V wage slip) done in 41 s including the first Chromium start; ZIP 200 (129 KB). There is no dedicated health endpoint; `/api/v2/plans` is the health check. `docker compose config` validates.
- Known: the image has no LibreOffice, so display notices come out as DOCX only (logged at start-up).

## 6. Walkthrough video

`docs/evidence/release-ee499bf/records-product-walkthrough.mp4` (sha256 in `records-product-walkthrough.sha256`, chapters in `CHAPTERS.md`), produced as the earlier pilot videos were: the Playwright journey records the real UI against the real API, compliance engine, Chromium renderer and signing (a throwaway UAT certificate), then `qa/make_product_video.py` adds title cards and chapters. Demo data only. It covers onboarding; upload and mapping with the header-row picker and column sums; validation with grouped findings; registers and the register builder (copy from a template, verified status); the returns desk and the form editor; approvals; contractor compliance (principal employer and contractor); employee documents and signing with verification; year-end; settings. Recording needed a Playwright ffmpeg for 1.64 (the box had build 1011; the system ffmpeg was linked as 1013).

## 7. UAT

`docs/project/UAT_TESTING.md`: Docker Compose steps from `deploy/`, demo logins per role (including principal employer and contractor user), a checklist per area with expected results, where to report issues. Synthetic data only.

## 8. Open items (not fixed in this round)

- G14 source-evidence bridge and the frozen Form T source-output worker: external components, not in the repository.
- PG-17 (Bihar Code Form IV has no bindings, refused), PG-19 (billing total before purchase), PG-27 (blocked layouts) remain as logged in `docs/project/GAPS_AND_BLOCKERS.md`.
- The CSV header-row number on the mapping screen counts non-blank lines (a blank line above the header is not counted); minor.
- Add-person form: nested "Locations this person may see" groups share a name (accessibility nit).
- Four workstreams (O1, Y, I, A) were still pushing during this round; commits after b103688 are not covered by this report.

# Go backend quality review (pre-release)

Owner: Pratik Vaidya, Karma Management Global Consulting Solutions Pvt Ltd. Review date 2026-10-20, base
`1b90a7d` merged with the branch head of the same day. Scope: `backend/` (module `interim-registers`), with
most attention on `platform` and `compliance`. Synthetic data only.

## 1. Tools and versions

| Tool | Version | Run |
|---|---|---|
| Go toolchain | go1.24.7 linux/amd64 | `go vet`, `go test -race -p 1`, `go test -fuzz` |
| staticcheck | 2025.1.1 (v0.6.1) | `staticcheck ./...` |
| govulncheck | v1.1.4 | `govulncheck ./...` |
| errcheck | v1.9.0 | `errcheck ./...` |
| gosec | v2.22.4 | `gosec -quiet ./...` |
| ineffassign | v0.1.0 | `ineffassign ./...` |

Packages were tested one at a time. Race runs covered compliance, statutory, notices, returnsout, library,
rrlib and platform. Each fuzz target ran for 60 s.

## 2. Findings and fixes

| # | Class | Package | Finding | Fix (commit) | Regression test |
|---|---|---|---|---|---|
| 1 | State-name spelling | rrlib, platform (scope, template resolver, returns reference), compliance (returns pack), notices | The owner's tables spell New Delhi, Jammu & Kashmir, Andaman & Nicobar and Dadra Nagar Haveli & Daman Diu differently from the location catalogue. Because names were compared as raw strings, locations in those UTs lost all 42 owner register rows in scope versions and the template resolver. A New Delhi location also lost the returns pack's Delhi rows (69 calendar items against 63). | One key, `workforce.StateKey`, is used by every state-keyed lookup, including the minimum-wage key (`2accfe6`). | `workforce/statekey_test.go`, `rrlib/statekey_test.go`, `compliance/returns_statekey_test.go`, `platform/scope_statekey_test.go` |
| 2 | Unbounded request body | platform (gov layouts import, template ZIP) | `ParseMultipartForm` had no `MaxBytesReader` in front of it, so extra parts were spooled to temporary files with no limit. | The whole request is capped at the documented limit (`15c3a68`). | `platform/gov_upload_limit_test.go` |
| 3 | Logic order (staticcheck SA4006 / ineffassign) | platform/gov_sandbox.go | The run verdict was set before library changes were validated. A release with a failing obligation edit still got a "passed" run, which review accepts as evidence. | The library check now runs before the verdict (`b0bc997`). | `platform/gov_sandbox_library_test.go` |
| 4 | Data race | platform/bundles.go | `jobRunner.update` copied the items slice but not `Origin`. Workers then wrote `Origin.Reused` and `FirstDoneAt` through the pointer shared with `GET /bundles/{id}`. This produced 7 race reports across credits, scope, lock-as-final, tenancy, CLRA and template tests. | The origin is copied as well (`05f0321`). | `platform/bundle_update_race_test.go`. The platform `-race` run is clean. |
| 5 | Test under race | compliance | The 3 s latency budget failed under `-race`, which slows code several-fold. | The budget is skipped under the race build tag (`ae189b1`). | n/a |
| 6 | Duplicated logic that drifted (wage base) | compliance, returnsout, platform | The ECR rounds EPF wages to the rupee and computes the employee share on the rounded wage. The validator and the advisory analysis used the unrounded wage. Example: basic 10004.40 gives ECR 1200 but validator 1201, so one of them always flagged the payroll. The validator also kept its own copy of the ESI excluded-earnings list. The demo generator used gross including overtime for ESI coverage, which planted an unlisted ESI error (KD014, 2026-08). | `compliance.EPFWages` is the single definition, the validator reads `ESIExcludedEarnings`, and the demo follows the same rules (`1b0baf6`). | `compliance/pf_wage_rounding_test.go`, `platform/crosspath_test.go` |
| 7 | Duplicated logic (NFH) | compliance | ATT-014 sliced the "MM-DD" holiday entry and the period without guards and ignored the employment dates. NFH-001 guarded both. | Both rules now use `nfhDay` (`b990597`). | `compliance/nfh_day_test.go` |
| 8 | Decimal handling | compliance/decimal.go | Found by `FuzzParseDec`: a 38-digit amount was accepted, but its two-decimal rendering was refused when read back. | The integer part is limited to 18 digits (`276e18e`). The corpus is kept. | `compliance/testdata/fuzz/FuzzParseDec` |
| 9 | Money as float | compliance | Owner-table LWF, leave and minimum-wage numbers went through `big.Rat.SetFloat64`, which keeps the binary approximation, and LWF is compared by equality. No current value is affected; this is latent. | `ruleRat` converts through the shortest decimal form (`d5c318e`). | `compliance/rule_rat_test.go` |
| 10 | Date and time zone | platform (returns calendar, return workspace, returns summary, Karma ops queue) | "Today" was taken from the UTC clock. Between 00:00 and 05:30 IST, a return due the day before still showed as "due" while the alerts (IST) already showed it as overdue. | `statutoryNow` (IST) is used for due and overdue status (`bd68f50`). | `platform/clock_ist_test.go` |
| 11 | Input parser (fuzz) | platform/input.go | Found by `FuzzNormCell`. An Excel time of 0.99999 was stored as "24:00", and a numeric cell holding NaN produced a garbage time. | The time is capped at 23:59 and NaN is refused (`4a10af5`). Both inputs are kept in the corpus. | `platform/testdata/fuzz/FuzzNormCell` |

The fuzz targets and the cross-path test were added in `e8237b2`, `276e18e` and `1b0baf6`:

- **Compliance fuzz targets:** `FuzzParseDec`, `FuzzPeriodBounds`, `FuzzValidateRecord` (the full rule set over fuzzed records).
- **Platform fuzz targets:**
  - `FuzzReadXLSX`, which includes the location-workbook sheet reader and the canonical upload parser.
  - `FuzzCSVUpload`.
  - `FuzzNormCell`, covering every input column's date, integer, decimal, time and text parser.
  - `FuzzParseMoney` (round trip).
  - `FuzzMappingHeader` (idempotent header normaliser).
  - `FuzzListCursor` (`svcPage` and `hPage` bounds).
- **Cross-path test:** `TestCrossPathWageFiguresAgree` runs the demo dataset through four paths and requires the same employee gross, net, PF wages and ESI figures from each:
  - validation;
  - the wage-register cells (Karnataka, Maharashtra, Tamil Nadu and Haryana wage registers, via `Renderer.Inspect`);
  - the ECR and ESIC uploads;
  - the advisory restructuring.

  It covers 83 employee-months.

**Owner decision embedded in fix 6.** The validator now expects the employee PF share computed on EPF wages rounded to the rupee, which is what the ECR carries. The existing case for basic 12345.67 changes its expected value from 1481 to 1482. If the owner's payroll practice is "12 % of the unrounded wage", the ECR rule (`returnsout/ecr.go`) must change instead. The two must not differ again.

## 3. Tool findings triaged as not bugs

- **govulncheck:** 42 reachable standard-library advisories at go1.24.7, fixed in 1.24.8 to 1.26.9. Several are fixed only on the 1.25 and 1.26 lines (net/http, crypto/tls, net/url). There are no reachable advisories in third-party modules (11 imported and 31 required modules are unreachable). This is not a code defect; the action is to build with the current Go release (see section 4).
- **staticcheck, 39 findings:**
  - 1 real (SA4006 in the sandbox, fixed as #3).
  - SA4000 in `compliance/returns_test.go:61` is intentional: it checks that `ReturnID` is deterministic.
  - SA4006 in `mapping_v2.go:301` and `ops.go:631`: initial values that are overwritten, so style only.
  - 18 U1000 unused identifiers (dead code; standards §2 calls for removal in the phase-3 sweep).
  - Style only: ST1005, ST1012, ST1013, ST1018 and S1011.
- **ineffassign, 6 findings:** the 3 above plus `template_tailored.go:1053` (`pool`), `render/html_grid.go:247` (`rest`) and a test. Values are overwritten before use; style only.
- **errcheck:** 311 findings, 234 of them in tests. Of the 77 in production code:
  - 41 are deferred `Close`, `Remove` or `RemoveAll` on read paths or cleanup.
  - 9 are `json.Unmarshal` or `Marshal` clones of the code's own values, which cannot fail.
  - The rest are `Close` on error paths, `w.Write` of a response already committed, and csv writes whose error surfaces at `Flush`.
  - The two `Sscanf` calls in the holiday rules were replaced (#7).
  - The write paths that matter (store temp-file write, sync, close and rename; audit head; SMTP data) already check their errors.
- **gosec:**
  - G304 (47): every path is built from ids checked by `validID` or from configuration. False positive.
  - G204 (8): pinned helper binaries (Chromium, LibreOffice, python with fixed scripts) run without a shell, with arguments built by the code. False positive.
  - G115 (2): argon2 key length from a stored hash bounded to 64, and a style index bounded by `ParseUint(…, 32)`. False positive.
  - G104 (38): the same set as errcheck.
- **Pagination:** `svcPage`, `hPage`, `reviewSlice` and the alerts pager were all checked for off-by-one errors and overflow (also fuzzed). No defect.
- **Goroutines:** every background loop (bundle workers, quick scheduler, notices, retention sweeper, alerts ticker, onboarding validation) stops on `Close`. Outbound sends (SMTP, WhatsApp) and long jobs have deadlines. No defect.
- **Authorisation:** `TestEveryRouteDeclaresCapability` still fails only for `POST /quick-bundles/preview` and `POST /bundle-presets/{id}/preview`. Their owner is fixing these; verified only, not changed.

## 4. What remains (with owners)

| Item | Owner |
|---|---|
| Build and run with the current Go release (go1.26.x, or at least the latest 1.25 patch) to clear the 42 standard-library advisories. `deploy/Dockerfile` uses the floating `golang:1.24-bookworm`, and the 1.24 line does not receive every fix. | Deploy / phase-3 security |
| `decodeJSON` (126 handlers) accepts unknown fields. With `DisallowUnknownFields` added, every platform test still passes (checked during this review, not committed). However, 193 frontend mutation calls send form objects that were not audited, so the switch needs the UI suite first. | Workstream E with the frontend owners, phase 3 |
| Other "today" and default-period computations still use the UTC date: notices, evidence expiry, tasks SLA, portfolio, scope default period, admin credits month. Move them to `statutoryNow` (or a per-tenant zone) together. | Owners of those files, phase 3 |
| Quick-bundle tests failing on the base and the head independently of this review: `TestScheduledPresetIdempotent`, `TestReuseUnchangedItemsFromPreviousVersion`, `TestBundleWorkersBounded`, and the two preview routes in `TestEveryRouteDeclaresCapability`. | Quick-bundle workstream (Q) |
| Failing on the current head before this merge: `TestUploadRejectsFormulasMacrosAndBadValues` ("pdf upload 422") and `TestGovObligationLibraryTemplatesAndResolver` ("no NOT_FOUND Karnataka registers"). The latter follows the wider template matching in rrlib. | Datasets owner; workstream D |
| `TestTplRoundTripUploadsAndGenerates` times out under `-race` (a 26 s run that waits for a bundle). Give its wait a race-aware budget. | Template workstream |
| `gofmt -l` lists `platform/alerts_test.go`, `bundle_quick_test.go`, `datasets.go`, `gov.go` and `scope_h_test.go`. | Their owners (CI gate) |
| 18 unused identifiers (staticcheck U1000) and the style findings above. | Phase-3 code-quality sweep |
| PF/ESI "validation" agreement is checked on amounts (findings). The validator does not expose employee-level totals; if a validation summary screen shows totals, add it to the cross-path test. | Workstream F |

## 5. Shared files touched

The fixes in files owned by other workstreams were kept minimal:

- `platform/bundles.go` (Q: the origin copy);
- `platform/gov_sandbox.go`, `gov_layouts.go` and `gov_rr.go` (D: verdict order, body cap, state key);
- `platform/scope.go` (H: state key);
- `platform/returns.go`, `returns_workspace.go` and `ops.go` (C: IST date);
- `platform/returns_reference.go`;
- `platform/sample.go` and `dataset_test.go` (demo rules);
- `platform/input.go` (time cell);
- `compliance/*` (F);
- `rrlib/rrlib.go` (D). This merged with D's own alias list, which `workforce.StateKey` now covers.

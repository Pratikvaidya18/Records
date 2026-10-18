# Milestone 1 pilot slice: source workbook to reviewed draft register

Build `491ad49` (branch `claude/records-baseline-and-pilot`), recorded 18 October 2026. Synthetic data only.

This is a **bounded pilot**, not the complete product. It proves one existing-source journey end to end through the real UI, the real API and the real renderer. The output is the CLRA **Form XVII draft** template already in the source, labelled legally unqualified. **Karnataka Form T is not delivered**: its approved bilingual specimen and worker bundles are missing (B-01, B-02, D-009).

## What the journey does (and what is real)

| Step | Requirement IDs | Status | Evidence |
|---|---|---|---|
| Landing page (development preview) | R02 (partial) | Implemented, static copy; no pricing/checkout | screenshot 01 |
| Upload a client-format CSV; bytes hashed, every row/column retained | R05, V03 | Implemented + integrated (existing intake) | screenshots 02; PJ-01 |
| Header modes: single / none / reviewed multi-row | R05, G03 | **New in this slice** (UI on existing backend contract) | `guided-intake-header-modes.test.js`, live API check |
| Mapping: canonical/alias suggestions need review; manual override for `DA`, `Other Allowances` | R06, V06 | Implemented + integrated (existing) | screenshots 03–04 |
| Exact-decimal data-quality checks | R10, V05, V08 | Implemented + integrated (existing) | screenshot 05 |
| **Per-output readiness** before scope entry, naming each missing fact (field, employee, source row + file hash) | R11, V05, PG-01 | **New** | screenshot 12a; `output_readiness_test.go` |
| Preview total equals hand-worked value (91562.75) | V08 | Implemented (existing) | screenshot 06 |
| Explicit output scope (contractor, establishment, wage period, currency, scale) | R09, V01 | Implemented (existing) | screenshot 07 |
| Generate immutable PDF+XLSX with hashes | R13, V09 | **New PDF engine** (Chromium, D-007); workbook by existing openpyxl helper | screenshot 08 |
| PDF/XLSX/**ZIP** download; ZIP has manifest, limitations, SHA256SUMS | R14, V09 | ZIP **new** | `outputs/`, `independent-verification.txt` |
| Actual generated PDF shown and reconciled with the source | V08, V09 | Real stored bytes | screenshots 09, 09b, 09c |
| Reopen run from history; version restored from API | R15 | Implemented (existing) | video 00:56 |
| Version review recorded against exact version | R12, V10 | Implemented, **self-entered label** (no trusted identity) | screenshot 10 |
| Missing-data path: blank DA blocks Form XVII, never zero, no file produced | R07, R11, V05 | Implemented; blocker now names employee + source | screenshots 12, 12a |

## Scenario matrix

| ID | Persona | Scenario | Expected | Result |
|---|---|---|---|---|
| PJ-01 | Company preparer / reviewer | Happy path with manual mapping override → Form XVII draft | 3 employees; totals 91562.75 gross, 6498.16 deductions, 85064.59 net; Kannada name rendered; 2 PDF pages | Pass (Playwright + 109/109 independent checks) |
| PJ-02 | Company preparer | Same file, E102 DA blank | Readiness and preparation both block Form XVII naming `dearness_allowance`, `E102`, source row 3 + file hash; summary output still available; no artifact | Pass |
| Live API suites (existing) | — | 9 suites against a fresh API | Pass, except `source-evidence-live` (external bridge not bundled, G14) | 18 pass / 1 blocked / 3 env-skipped |

Not yet covered (no claim made): denied access, mapping conflict, processing failure/retry, and correction/re-approval. These need trusted identity and a persisted correction flow (Wave C). The baseline already has tests for the mapping-conflict UI (`flow.test.js`, `mapping-revision` tests), but they are not in this video.

## Independent checks

- `qa/verify_pilot_outputs.py` shares no code with the application. It finds Form XVII columns by their printed Gazette headings, compares every cell with the source CSV, checks totals against `expected-pilot-clra-2026-09.json` (worked out by hand), extracts PDF text with poppler, and verifies the ZIP against its own SHA256SUMS and the separately downloaded files. **109/109** on build `491ad49`.
- On its first run, the verifier caught a real output defect: days and rates printed as `26.000000` / `1000.000000`. This is fixed by D-008.
- Expected values: self-review by the implementing engineer. **Independent human QA sign-off is pending.**

## Walkthrough video

`docs/evidence/pilot-491ad49/records-pilot-walkthrough.mp4`: H.264, 1440×900, 87 s, 18 embedded chapters (listed in `CHAPTERS.md`). It was recorded by `qa/make_walkthrough_video.sh` from the same committed build that passed the tests. Captions only, no voiceover (deferred by the mandate). The title card shows build `491ad49` and the recording time.

Step-by-step guide (time → scenario/requirement):

1. 00:00 Title, build and date.
2. 00:05 Landing preview (R02).
3. 00:10 Upload and layout confirmation (R05).
4. 00:13–00:17 Suggestions, then the manual override of DA and Other Allowances (R06).
5. 00:20 Data-quality checks (R10); both outputs ready for scope.
6. 00:23 Preview total 91562.75 = expected (V08).
7. 00:28 Explicit output scope (R09).
8. 00:33 Immutable version with hashes (R13).
9. 00:39–00:50 The generated PDF itself: draft cover, rows, deductions and net equal expected (V09).
10. 00:56 Reopened from history (R15).
11. 01:00 Version review, unverified label (R12, PG-05).
12. 01:03 History.
13. 01:12–01:23 PJ-02: readiness blocks Form XVII for E102 DA, then the preparation blocker with the source evidence (R11).

## How to reproduce

See `RUNBOOK.md`: start the API with the Chromium engine and pin, start Vite, then run `npx playwright test` and `qa/verify_pilot_outputs.py`. Run `qa/make_walkthrough_video.sh <dir>` to re-record.

## Explicitly not in this slice

Trusted identity/MFA, PostgreSQL in the running app, private object storage, payments and entitlements, returns, CMS, the persona dashboards, OCR/DOCX/PDF intake, AI mapping, jurisdiction applicability, Form T, legal qualification and a hosted review URL. See `GAPS_AND_BLOCKERS.md`.

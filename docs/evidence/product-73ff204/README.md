# Product walkthrough evidence — build 73ff204 (2026-10-18)

`records-product-walkthrough.mp4` (4:39, 1440×900, H.264, 52 chapters; sha256 in
`records-product-walkthrough.sha256`) is a screen recording of the real application,
captured by Playwright while the journey tests ran against the real Go API, compliance
engine and Chromium statutory renderer. No frame is mocked. Synthetic demo company only;
payments are TEST MODE; outputs are not legally certified. No audio (deferred by the spec).
Chapters: `CHAPTERS.md`. Screenshots 01–32 in `screenshots/`.

| ID | Journey | Result |
|---|---|---|
| PR-01 | Landing (ComplyMgmt.ai Records), coverage, pricing | pass |
| PR-02 | Register, onboard, own location, demo company | pass |
| PR-03 | Workspace overview, dataset (incl. Kannada name), library, format detail | pass |
| PR-04 | Free checks find planted error; Premium refused (402); test-mode Platinum; min wage, EPF ceiling 15k→25k from 17 Sep 2026, not-checked list, Code on Wages 50% restructuring | pass |
| PR-05 | Labour inspection pack (Bengaluru), processing → preview → register PDF; PF pack Oct 2025–Sep 2026; zone option | pass |
| PR-06 | Upload with an impossible date rejected with sheet/row/column; corrected upload; validate; South-zone bundle | pass |
| PR-07 | Another organisation opening the bundle link gets "not found" (404) | pass |
| PR-08 | Returns overview with sourced due dates; record filing evidence with reference | pass |
| PR-09 | People and access: admin adds a preparer (no email sent) | pass |
| PR-10 | Auditor: evidence-only menu, no actions; location user sees one location | pass |
| PR-11 | MySpace Records | pass |
| PJ-01/02 | Classic mapping workspace pilot (Form XVII draft; blank DA blocks output) | pass |

Other results on the same commit and fresh data (`*.txt` here):
- Go: `go vet` clean; all packages pass (two root tests that need network access through the proxy are skipped, as in the runbook).
- Frontend vitest: 535 pass, 3 skipped, 1 fail — `source-evidence-live`, known gap G14 (external evidence bridge not in the handover).
- Independent bundle verifier (`qa/verify_bundle.py`, shares no code with the app) on the ZIP downloaded in PR-05: **93/93**.

Not shown because not built (they render "Unavailable" in the app): approvals, facts and
classification, advisory, secure delivery, consultant/contractor portfolios, Karma service
queue, register builder and governance, administration consoles (GAPS PG-12).
Superseded by ../product-e21f62c (video removed from the tree; still in git history at 64d9269).

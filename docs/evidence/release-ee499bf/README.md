# Release evidence — build ee499bf (20 Oct 2026)

Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

`records-product-walkthrough.mp4` (4:02, 1440×900, H.264, 43 chapters in `CHAPTERS.md`, sha256 in
`records-product-walkthrough.sha256`) is a Playwright screen recording of the real application while the release
walkthrough journey (`frontend/e2e/release-walkthrough.spec.js`, RW-01..RW-11, 11/11 passed, `walkthrough-e2e.txt`) ran
against the real Go API, compliance engine, Chromium statutory renderer and in-house PDF signing with a throwaway UAT
certificate. Synthetic demo company only; payments are TEST MODE; no output is legally certified; Records does not
file returns. No audio.

Same commit: `go-vet.txt`, `go-test.txt` (25/25 packages), `go-race-platform.txt`, `go-race-compliance.txt`,
`vitest.txt` (776/776; on the merged tip `vitest-tip.txt` 781/781), `scenarios-tip.txt` and `golden-tip.txt` (merged tip), `docker-build.txt` and `docker-smoke.txt`. Full results: `docs/project/RELEASE_REPORT.md`.

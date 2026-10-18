# Independent review of v2 (3c8674d..b4e2941), 2026-10-18

Reviewer: independent engineering review (no tracked files modified). Fixes by the platform
workstream (26ab9ce) and the integrator (a62c171). Each fix has a test that fails
on the reviewed code.

| # | Finding | Severity | Status | Fix / test |
|---|---------|----------|--------|------------|
| 1 | Small XLSX upload amplifies to GBs of memory | Critical | Fixed | 2M-cell cap incl. padding, duplicate sheet targets rejected, only the five data sheets parsed — `TestXLSXAmplificationBounded` |
| 2 | Item PDFs downloadable without paying | High | Fixed | items charged per bundle like the ZIP — `TestItemPDFChargedLikeZip` |
| 3 | 30-day muster rolls drop day 31; MH factories day 14 unbound | High | Fixed | renderer extends day grid to the month (`TestDayThirtyOneIsNotDropped`); builder binds merged "Hours worked on 14"; lint `TestDayColumnsContiguous` over all 432 formats |
| 4 | Ordinary text ("Onsite=Gate 2") fails print safety scan | Medium | Fixed | scan markup and `<style>` only — `TestCheckPrintableHTMLAllowsEscapedText` |
| 5 | Checkout trusts client headcount | Medium | Fixed | server-side headcount — `TestCheckoutHeadcountServerSide`; test-mode payments now behind `RECORDS_TEST_MODE_PAYMENTS` |
| 6 | No per-org compute limits; whole-file store rewrites | Medium | Partly fixed | 3 active bundles per org, 2 concurrent previews — `TestActiveBundleCapAndPreviewSemaphore`. Per-entity storage remains open (PG-07 durability) |
| 7 | compose publishes on all interfaces; sandbox/shm | Medium | Fixed | loopback port, `shm_size`, explicit secure-cookie setting, entrypoint warning without the D-010 acknowledgement |
| 8 | Blank DA read as zero | Low–Med | Fixed | skipped or assumption stated — `TestBlankDANotZero` |
| 9 | MH shops minimum wage applied to a factory | Low | Fixed | `applies_to` on params — `TestMinWageEstablishmentScope` |
| 10 | Lockout keyed by email; registration reveals existence | Low | Partly fixed | lockout keyed by email+IP — `TestLockoutKeyedByEmailAndIP`; enumeration and registration rate limit open as PG-08 (needs email verification, which needs permission to send email) |

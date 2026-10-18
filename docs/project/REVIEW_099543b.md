# Engineering review of commit 099543b

The reviewer was a separate engineering pass that wrote none of the reviewed code. It worked read-only and ran tests on a scratch copy. This is **engineering review**, not independent human QA, security certification or legal/form review, all of which remain pending.

| # | Severity | Verdict | Finding | Resolution (commit `80e1c25`) |
|---|---|---|---|---|
| 1 | Medium | Confirmed | Readiness counted preparation-only blockers (e.g. two establishments) as invisible "data-check" findings | Fixed. These blockers are now named with their message. Regression test `TestOutputReadinessNamesPreparationOnlyBlockers` fails on the old code and passes on the new. |
| 2 | Medium | Plausible | The PDF engine was not part of the hashed manifest, so an output from one engine could be reused for a request to the other | Fixed. `pdf_engine` (name, Chromium pin, grid version) is now in the preparation manifest. |
| 3 | Medium | Plausible | The Chromium pin was optional, there was a time-of-check/time-of-use gap, and only the main executable was covered | Pin made mandatory and re-verified immediately before exec. Coverage limited to the main executable is documented, and deployments must use a root-owned read-only install. |
| 4 | Low–Medium | Plausible → **confirmed during the fix** | `verifyPDF` did not require the Kannada font | Fixed (Kannada font required when shaped; Latin font required; Type3 rejected). The new check exposed a **real intermittent defect**: in about 1 run in 6, Kannada printed before its font loaded. Fixed with `--virtual-time-budget`; 25/25 stress runs then passed. |
| 5 | Low | Plausible | XLSX reader bounds did not limit work (huge merges) | Fixed. Rows, columns and merge area are refused at parse time, covered by a test. |
| 6 | Low | Plausible | Digest change not stated | Stated in `WORKLOG.md`. Changed helper/rows/engine mean new preparation digests: re-requesting an old output creates a new version, while stored versions keep verifying against their own manifests. |
| 7 | Low | Plausible | Stale readiness across batches; `file://` escaping; CSP `file:`; IP-literal egress; paths in manifest | All fixed. |
| 8 | — | — | Test gaps | Readiness, pin, font and bounds tests added. The integration test still only logs when `pdftotext` is missing (open). |

Items the reviewer checked and found sound: HTML escaping and CSP, process-group cleanup, default engine unchanged, `quantityDisplay` never changes a value, readiness is read-only (byte-identical batch), bundle integrity and determinism, GuidedIntake payloads vs the backend contract, blocker row indexing.

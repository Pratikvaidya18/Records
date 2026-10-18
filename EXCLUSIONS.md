# Package scope and exclusions

Included: application source, tests, configuration, schemas/catalogue metadata, required embedded assets, original licence notices, blank starter downloads and reviewed synthetic fixtures.

Excluded:
- Installed npm packages and vendored Go implementation copies
- Frontend build output, compiled API binaries and caches
- Runtime stores, uploaded client files, generated private output, credentials and environment values
- Historical logs, browser handoffs, restart receipts, private result snapshots and environment-specific QA launch scripts
- External Form T worker/runtime bundles and their native output artifacts

`EXCLUDED_FILES.json` lists excluded paths relative to the supplied application snapshot, with reasons. It contains no file contents or machine paths.

## Handoff-only changes

- New business/technical README, development status, dependency and verification documents
- Portable operator configuration for the two pinned Form T worker locations; existing integrity checks retained
- Source-output mock-test fixture paths made relative, with the three inspected synthetic JSON dependencies included
- Optional original-blank-template test path moved to `RECORDS_ORIGINAL_TEMPLATE_DIR`
- Machine-specific paths removed from first-party documentation; historical test claims clearly labelled
- Original implementation and audit records remain unchanged outside this package

No outputs were recreated, passed off as accepted, or promoted to statutory status. No production-readiness claim was added. Required binary source assets remain byte-for-byte identical to their supplied versions.

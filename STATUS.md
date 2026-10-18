# Development status

Snapshot date: 18 October 2026.

## Available for engineering review

The API and workspace contain synthetic intake, mapping, exact-decimal data-quality checks, source-readiness review, missing-input collection, reusable template controls and history. Protected service interfaces and PostgreSQL repository code exist as separate implementation slices. Their presence does not mean the development executable uses them.

## Blocking gaps

- **PostgreSQL not integrated:** the executable uses local JSON/file storage. The nested storage module and SQL schemas require real integration and PostgreSQL verification.
- **Source-driven Form T PDF blocked:** external worker files, runtime dependencies and release pins are not supplied. The source-output worker pin is still `PENDING_SOURCE_WORKER_FREEZE`. No pin was relaxed or invented for this handoff.
- **Exact bilingual Form T unresolved:** source templates, language fidelity, formatting, pagination and prescribed-form acceptance remain separate qualification work. No rejected output is presented as an accepted or golden artifact.
- **Production controls incomplete:** trusted identity/session wiring, authoritative scope/privacy adapters, durable storage, operational security, payments/entitlements and release controls are not complete.
- **Legal qualification absent:** catalogue metadata, sample rules, source review and generated draft artifacts do not establish statutory compliance, signature, filing or acceptance.

## Separate renderer boundary

`backend/render` is the earlier experimental Form XVII/data-quality path. Its source, specimen workbook and pinned fonts are retained so the Go source remains coherent. Its existence does not unblock the Form T worker or prove exact bilingual Form T output. The PyMuPDF dependency remains unqualified and requires an approved version plus security/licensing review before the renderer is provisioned or run.

## Evidence standard

Only checks recorded in VERIFICATION.md apply to this packaged snapshot. Older package documents retain implementation history and may reference external evidence that is not included. Synthetic tests are software checks, not client-data, rendered-browser, legal or production acceptance.

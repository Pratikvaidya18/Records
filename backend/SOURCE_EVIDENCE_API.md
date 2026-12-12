> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Development-only quarantined source evidence

This optional adapter is disabled by default. It never creates or changes an
application Table, Batch, canonical fact, preview, register or approval. All
results remain accepted=false, with formula/cache and canonical gates closed.
The localhost legacy development app is not authenticated tenant access. Only
synthetic fixtures may be used through its HTTP/UI routes. Actual payroll was
inspected privately through the isolated adapter, not exposed by this service.

## Trusted operator configuration

- RECORDS_DEVELOPMENT_MODE=synthetic-only
- RECORDS_EVIDENCE_PYTHON: absolute path to the reviewed Python interpreter
- RECORDS_EVIDENCE_BRIDGE: absolute path to reviewed evidence_bridge_cli.py
- DATA_DIR: the existing private development data directory

No HTTP field can select those paths or raise limits. Source store is always
DATA_DIR/source-evidence; reference/selection index is
DATA_DIR/source-evidence-index.json. The bridge has a separate nonblocking
single-request slot plus an OS-level transaction lock spanning index load through
save, including across overlapping processes sharing DATA_DIR. It does not take
the main application-store mutex while parsing. A busy bridge returns429; other application routes remain independent.
Interpreter output is limited to3MiB, input bodies and source bytes are bounded,
errors use fixed codes, stderr is discarded, and commands receive no inherited
credentials. The inner adapter enforces its own process/network/disk limits.

## Routes

All routes require an explicit client_id query string. This is synthetic namespace
isolation only, not authenticated authorization. Unknown query parameters reject.
Responses have Cache-Control:no-store. Never store returned private cell data in
localStorage, telemetry, console logs, or shared browser state.

POST /api/source-evidence?client_id=synthetic&period=2024-06
- multipart/form-data, exactly one part named file; <=8MiB
- currently OLE/BIFF8 only; regular CSV/XLSX intake is unchanged
- returns201 and the adapter aggregate receipt with evidence_id, source_sha256,
  manifest_sha256, coverage, limits, required_review_gates, accepted=false and
  mode=synthetic-development-review-only
- same client/period/source retry returns200 with the existing verified receipt
- rejection422 has code, accepted=false, canonical_admission=forbidden, mode

GET /api/source-evidence?client_id=synthetic
- returns references[] containing evidence_id, client_id, period, source_sha256,
  manifest_sha256, created_at
- reference list has no cell data or original filenames

GET /api/source-evidence/{id}?client_id=synthetic
- returns the verified aggregate receipt, bound to the persisted immutable hashes

GET /api/source-evidence/{id}/cells?client_id=synthetic&sheet_index=1&offset=0&limit=100
- sheet_index is physical one-based; offset is explicit-cell ordinal, not row
- limit1–500, >=0 offset; at most2MiB of cell JSON
- returns cells[] with physical row/column/coordinate, typed value, separate style
  and formula/cache evidence, biff_source offset/hash, accepted=false
- also returns source/parser/manifest hashes, total, returned, next_offset
- follow next_offset; a byte-limited page can contain fewer than limit cells

POST /api/source-evidence/{id}/selections?client_id=synthetic
- strict JSON, no extra fields, <=16KiB
- expected_manifest_sha256 and expected_source_sha256 from current receipt
- domain: employees | earnings | attendance_leave | accidents
- record_grain: employee | monthly | daily | event
- range: {sheet_index,first_row,last_row,first_column,last_column}, physical indices
- mapping_draft: {"1":"employee_id","2":"gross_wages"}; keys are physical column
  ordinals inside the selected rectangle; target vocabulary is existing /api/fields
  and empty string is explicitly unused; duplicate nonempty targets reject
- selection_purpose:8–256 characters describing the legitimate domain/table
- acknowledge_review_only:true

Returns201 with selection_id, evidence_id, period, source hash, immutable selection
fingerprint, unchanged request, count/provenance receipt and receipt_sha256,
current_cumulative_source_selected_cells, created_at,
status=quarantined_mapping_draft, accepted=false, canonical_admission=forbidden.
Exact retry rechecks original, manifest and all selected chunks, then returns the
identical immutable descriptor with200 plus the current cumulative source count.
The historical receipt remains unchanged; use current_cumulative_source_selected_cells
for the present union count. A stale source/manifest
precondition gives409. Invalid inputs give400; source/cap rejection gives422.

The receipt includes selected_explicit_cells, selected_formula_cells,
cumulative_source_selected_cells, source_total_explicit_cells,
source_exceeds_existing_application_cap, selection_content_sha256, parser hashes
and unchanged required_review_gates. It has no selected values. Across every
persisted selection for the same client and immutable source hash, including
reuploads/alternate periods, the union of selected physical cells must remain
<=100,000. Repeated/overlapping selections do not double-count; a second disjoint
selection cannot reset the cap. Full source remains quarantined and accounted for.
At most64 descriptors exist in the bounded private index.

GET /api/source-evidence/{id}/selections?client_id=synthetic
- lists this reference's persisted review-only handoff descriptors

## Required UI framing

Use “Quarantined evidence review” and “Save mapping draft for review.” Show source
hash, full source count, selected/cumulative counts, physical positions, and cache
trust/freshness explicitly. “Draft saved” cannot mean data admitted or table ready.
Do not provide an import/approve-cache/generate action for these references.
This bridge supplies an explicit handoff object for future reviewed admission;
that admission mechanism does not exist in this slice.

## Persistence caveat

Index schema2 requires reference/request/fingerprint/receipt/checksum agreement
and closed admission flags before lists or accounting can use saved descriptors.
Earlier development indexes require explicit review/reconstruction; no implicit
migration changes prior intent or source data. Reference/index writes are atomic
and prior persisted state survives a save error.
Original chunk stores are retained independently. If parsing succeeds but the
reference index cannot be saved, that new source remains quarantined and consumes
retention quota; it is not exposed or silently deleted. Operational reconciliation
of orphaned stores and authenticated per-tenant retention are future production
work, not automatic cleanup in this development bridge.

## Verification

Focused tests are TestEvidence* in source_evidence_test.go, including real synthetic
Python integration when RECORDS_EVIDENCE_REAL_CLI and RECORDS_EVIDENCE_REAL_PYTHON
are explicitly set. The adapter test_evidence_bridge_cli.py independently counts
50,000 selected cells in a100,100-cell synthetic source, rejects a second disjoint
selection exceeding100k, checks overlap, bounds, hashes and forged authority.
No source evidence test invokes the held renderer or browser.

## Verification boundary for v2 corrections

The v1 oversized-stdout defect is reproduced and fixed using a named bounded
buffer; actual oversized valid-JSON subprocess output is rejected at the output
limit. Positive replay/reload, API bounds, normal lock contention, real synthetic
subprocess integration, race, vet and build checks are rerun. Source replay and
persisted-descriptor validation corrections are implemented, but their independent
adversarial boundary regressions remain unverified. These positive results do not
qualify those unrun checks. Production and full hostile-store qualification remain
unavailable.

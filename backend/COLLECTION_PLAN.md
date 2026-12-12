> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Connected synthetic pack-input planning (development milestone)

This is an additive connection of `internal/collectionplan` to the loopback-only,
explicit `RECORDS_DEVELOPMENT_MODE=synthetic-only` legacy API and the Records
workspace. It is not exposed by the injectable protected application handler.
The catalog's example requirements are invented test cases, not laws, government
forms, saleable products or approved statutory packs. Real legal applicability,
entitlements, complete workforce coverage, identity and legal qualification remain
unavailable. Every result retains `test_only: true`, qualification `not_qualified`,
generator `unsupported` and `generatable: false`.

## Connected actions

- `GET /api/collection/catalog?client_id=...` returns the server-owned immutable
  catalog pin, pack membership and display labels. Every pack and register is
  explicitly named synthetic. No selection is made automatically.
- `POST /api/collection/plan?client_id=...` accepts only `catalog` pin,
  `selected_packs` pins, explicit `period`, and optionally `batch_id`,
  `expected_revision` and `expected_validation_version`. Unknown JSON properties,
  old/unknown versions and duplicate pins fail closed. Supplying applicability,
  qualification, entitlement, population, field-status or rule claims is rejected.
- `POST /api/collection/template.csv?client_id=...` accepts the same request plus
  `expected_snapshot_id` from the reviewed plan. It downloads only the deduplicated
  selected monthly fields as a blank CSV header. There are no fabricated employee
  rows or wage values. The catalog version/snapshot are carried in response headers
  and the filename. Unknown-applicability candidate columns are shown as such in
  the plan; a downloaded column is not proof it is legally required.
- `POST /api/collection/missing.csv?client_id=...` requires a batch and the same
  revision/snapshot checks. It emits one row per unresolved required field, with
  empty `requested_value`, an opaque record key, field state/reason and reference-only
  original filename/table/row coordinates. Confirmed personal values are not copied
  into editable cells. This is a collection review request, not an import contract.

The three POST planning/download actions above are read-only. The adapter uses the existing handler mutex
for a consistent snapshot, but does not mutate or persist batches, approvals,
source bytes, mappings, mapping-template versions, validation reports or outputs.
Unchanged requests produce the same snapshot. Any relevant source, validation,
catalog or selection change requires a fresh plan before download. A stale request
returns 409 and is never automatically retried by the UI.

## Evidence and readiness boundaries

The adapter rechecks a copy of the current batch with the existing data-quality
validator. It recognizes only reviewed, validated, explicitly monthly sources.
Per-field numeric/identity/unit/conflict blockers remain unresolved; fields with
confirmed evidence are preserved. Mapping suggestions, schema-only/header-only
sources, unvalidated edits, cached derived values, missing XLSX unit evidence and
daily aggregation cannot establish confirmed monthly fields. Duplicate field
sources remain unverified even where their visible text matches.
Field authority is counted across reviewed grains before monthly projection, so
a later daily-source conflict cannot leave an earlier monthly value confirmed.
The adapter version is part of every plan snapshot; behavior changes invalidate
previous downloads and response plans.

Expected source-row populations are derived from all reviewed source rows before
canonical success filtering. Invalid-identity rows retain opaque row identities
and original source references. Rejected rows cannot vanish to make a smaller
population ready. Any unreviewed, schema-only, daily or invalid-identity source
keeps population completeness unknown. The adapter is bounded to 20,000 source
rows per plan and rejects larger requests explicitly without truncating or
claiming readiness. This is separate from intake and chunk-upload capacity.

For otherwise complete synthetic inputs, `data_ready` describes the uploaded
monthly source-row population only. No external roster or full workforce coverage
is established. The actual legal denominator always remains null because the
catalog does not establish the complete legal universe, and the deliberately
unknown-applicability register remains visible. All four synthetic register examples
are listed irrespective of selected/purchased state. Three illustrative synthetic
applicability decisions allow the UI to exercise gaps and outside-selection
counters; none is an assessment of actual law. Purchased packs are always empty.

The original 331 source-slot library remains a source reference inventory; the
adapter uses only its separately defined canonical meanings. It does not promote
physical column positions or same-looking source labels into semantic fields.
Named mapping-template identity, source/version pins, history and restore behavior
are not changed. Existing source approval/review and output gates remain separate.

## Connected bounded transaction: apply reviewed missing values

`POST /api/collection/responses?client_id=...` accepts the same current
catalog/pack, batch/source/validation and snapshot pins plus
`updates: [{record_key, field_id, value}]`. Values must be explicit nonblank strings.
The UI exposes per-field entry and review acknowledgement, then one deliberate
Apply reviewed values action. A typed zero is valid; blank entries are skipped.
CSV response import remains unsupported and is not implied by the CSV download.

The server accepts only current `missing` or `unmapped` non-identity fields whose
three join fields are confirmed and whose record has exactly one reviewed monthly
source row. This narrowly bounded composition cannot repair invalid/unverified
values, resolve conflicting or multiple source authorities, change join keys,
resolve applicability or assert a complete workforce. Those require separate
source review/reimport. Up to 500 reviewed cells and 1 MiB per response are accepted.
The same 20,000 source-row plan bound applies. No partial acceptance occurs.
The UI pages missing requests in groups of 50, retains explicitly reviewed drafts
across pages, and submits at most 500 values in one atomic response.

Each accepted response appends a `collection_responses` receipt on the batch:
- Exact original request bytes (base64 encoded for byte-preserving JSON storage),
  request SHA-256, normalized idempotency hash and immutable receipt/content hash
- Original source/mapping digest, reviewed catalog/plan snapshot and old/new source
  revisions and validation version
- Server-resolved original table/row and opaque record keys for every supplied value

Original uploaded bytes, source rows, raw cells, headers, source mappings and named
mapping-template history are unchanged. Validation composes the explicit supplement
into a temporary per-row value view only after ordinary source-format checks. An
original nonblank value can never be replaced. Canonical facts retain both original
source references and supplemental receipt/field/hash lineage. Supplemented
canonical facts are always rebuilt through validation, never directly patched.

The whole candidate response is validated and replanned before it can commit. All
supplied fields must become confirmed in the candidate plan; malformed numbers,
unsupported currency/scale, impossible day totals or unresolved dependencies reject
the entire response. The source revision increments and stale preview/acknowledgement
are cleared. Disk persistence failure restores the original in-memory batch. Exact
successful retries are read-only and return the original receipt plus current run
state, including after process restart. Different requests must pass the current
revision/snapshot and unresolved-gap checks.

Every receipt is bound to the complete original source/mapping snapshot. A later
source/mapping change, corrupted receipt/raw bytes or duplicate supplemental
field authority fails closed and requires source review. Revalidation and cached
JSON/CSV preview paths check this binding. Existing immutable output downloads
remain independent. New preparation manifests include supplemental receipts when
present, but no document renderer was invoked or qualified by this increment.
Co-located hashes detect accidental corruption, not malicious administrator edits.

Future broader imports must add a separately qualified source-authority replacement
transaction for invalid/multi-source facts, preserve old evidence and ensure
current authenticated identity/privacy/entitlement gates. This manual fill-only
slice does not silently resolve those cases.

Server repository hooks remain needed for authenticated target scopes, current
entitlements, versioned reviewed rules/catalog, complete legal/roster decisions,
field-level source authority and qualified generator eligibility. These cannot be
supplied by the browser or inferred from this synthetic catalog.

## Verification and reproducibility

No output renderer is invoked by these tests. Run from backend with the verified
Go toolchain at `go`:

```
GOTOOLCHAIN=local GOCACHE=<operator-local-path> go test -race -run '^TestCollection' -count=1 .
GOTOOLCHAIN=local GOCACHE=<operator-local-path> go test -race ./internal/collectionplan -count=1
GOTOOLCHAIN=local GOCACHE=<operator-local-path> go vet . ./internal/collectionplan
GOTOOLCHAIN=local GOCACHE=<operator-local-path> go build -buildvcs=false .
```

Frontend evidence covers DOM/source behavior and actual API interaction, not a
rendered browser, accessibility audit or legal/production verification. Full test
receipts and immutable source hashes accompany the milestone handoff.

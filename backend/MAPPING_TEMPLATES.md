> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Named mapping templates: synthetic development contract

This additive collection is separate from the legacy `profiles` and
`mapping_profiles` stores. It supports explicit reuse, save-as-new, update,
history and restore-as-new-version. It is **not production authentication or a
production database deployment**. Use synthetic data only.

## Identity and storage

- Each template receives an opaque, server-generated random ID. Its stable
  `client_id` is copied from the source batch; neither client display names,
  usernames, template names, filenames nor header hashes are identifiers.
- `display_name` is versioned metadata. Duplicate names are allowed deliberately;
  show the opaque ID to distinguish them. A rename appends an updated version
  while preserving the ID. No client/user display-name or PII registry is added.
- Different templates with identical headers remain independent. Listing or
  comparing templates never automatically chooses one or changes a source.
- `Store.NamedTemplates` persists as `named_mapping_templates`, mapping ID to an
  oldest-to-newest immutable version array. Rules include original labels,
  positions/occurrences, mappings, row frequency, collapse rule, policy/schema,
  header/unit fingerprints, source kind and origin IDs/revision. Source rows and
  example values are excluded.
- Named writes use the existing handler mutex, deep rollback snapshot and JSON
  temporary-file/rename save. A failed save restores both batch and template
  state. This is a single-process development commit boundary, not PostgreSQL
  durability, authenticated tenancy or distributed concurrency control.
- Existing client IDs are preserved exactly, case-sensitively. The editable
  development `client_id` partition is not a permission boundary. A production
  integration must resolve trusted stable client and actor identities server-side.

## Read APIs

All routes require `?client_id=<existing stable client ID>`.

1. `GET /api/mapping-templates` returns `{templates: [latest versions], mode}`.
   Only the requested client's templates appear. Sort is display name, then ID.
2. `GET /api/mapping-templates/:id` returns
   `{template_id, current_version, versions: [oldest to newest]}`.
3. `GET /api/mapping-templates/:id/review?client_id=...&batch_id=...&table_id=...`
   returns the current template ID/version, display name, source/batch pin,
   `compatible`, `review_required`, `reasons`, `added_headers`,
   `missing_headers`, header/unit/source-kind/policy change flags and proposed
   rules. `mappings` is included **only** when source structure is compatible.
   The template and source must belong to the same exact client. Cross-client or
   missing IDs return 404 with no foreign metadata.

Unique normalized labels allow column reordering. Blank, duplicate or headerless
columns cannot become reusable positional semantics. Multi-row raw header
structure, source kind, unit/type/date-system evidence and policy/schema must
match. Equal labels cannot prove semantic units; every use still requires review.
There is no currency, grouping, rounding or date-serial conversion.

## Atomic populated-source mapping commit

Use the existing `PUT /api/batches/:id/mapping?client_id=...` with the current
top-level `expected_revision` and `save_profile: false`. Each table may include:

```json
{
  "table_id": "source-table-id",
  "mappings": {"column_1": "employee_id", "column_2": ""},
  "grain": "monthly",
  "collapse_repeated_payroll": false,
  "template_reference": {"id": "opaque-template-id", "version": 2},
  "template_action": {"mode": "none"}
}
```

- `template_reference` records which reviewed template version started the
  draft. Local edits to mappings/grain are allowed. It must still be the current
  head and compatible with the immutable source selection. Reusing it does not
  update the template. The result records `template_origin`.
- Omit the reference for genuinely manual mapping. Do not silently remove a
  stale/incompatible reference to retry a failed write.
- `template_action.mode = "none"` changes no template. Omit other action fields.
- `save_as_new` requires `display_name` and creates a new ID/version 1. Omit
  `template_id` and `expected_template_version`. An existing reference may be
  retained as origin; it does not become the new template's identity.
- `update_existing` requires `display_name`, `template_id` and
  `expected_template_version` equal to its current head. It appends N+1.
  Names remain metadata. A reference, when present, must name that same template.
- Updating a changed source format additionally requires
  `review_changed_format: true` after explicit comparison/review. Incompatible
  applied references are rejected regardless of that flag. Clear the reference
  deliberately and review manually before updating a changed format.
- Every saved template column requires a supported mapping or an explicit blank
  choice. Canonical targets cannot be duplicated. Populated sources need daily
  or monthly row frequency.
- Named reference/save/update plus `save_profile: true` is rejected. Dual legacy
  and named references are rejected. Existing legacy-only behavior is retained.
- All source mappings and all template actions are preflighted before mutation.
  Updating the same template from two tables in one commit is rejected. Different
  batches competing for one template head yield one commit and one conflict.
- A successful response includes each submitted table's `saved_template` when
  a new version was appended. Its `origin_revision` is the new batch revision.

## Schema-only template save

The normal mapping endpoint continues to reject `template_only` sources. Use
`POST /api/mapping-templates/from-source?client_id=...` with:

```json
{
  "batch_id": "schema-batch-id",
  "table_id": "schema-table-id",
  "expected_revision": 1,
  "source_selection_fingerprint": "current-source-selection-fingerprint",
  "mappings": {"column_1": "employee_id", "column_2": ""},
  "grain": "",
  "collapse_repeated_payroll": false,
  "review_confirmed": true,
  "template_action": {"mode": "save_as_new", "display_name": "Payroll schema"}
}
```

This route accepts only schema-only sources. It saves a template without changing
batch status, revision, mappings, validation or approval. Empty grain is allowed
only here; no daily/monthly assertion is invented. The response contains
`template`, `batch_id`, `batch_revision` and `processing_approved: false`.
Populated sources must use the atomic mapping commit instead.

Schema-only XLSX files have no populated-cell unit evidence. A later populated
file may therefore require fresh unit/format review rather than be declared
compatible. A header template never proves that future rows have safe units.

## Restore without rewriting history

`POST /api/mapping-templates/:id/restore?client_id=...` accepts:

```json
{"expected_template_version": 4, "source_version": 2}
```

It copies version 2 into a new version 5, preserving its rules and display name,
and records `parent_version: 4`, `restored_from_version: 2` and a new timestamp.
Previous versions and every batch/source/output remain unchanged. Restoring does
not apply a draft or approve a data run. Unsupported old policies remain visible
in history but cannot bypass current compatibility checks on reuse.

## Conflict handling and integration

Template errors include a stable `code`, especially `STALE_TEMPLATE_VERSION`,
`TEMPLATE_FORMAT_CHANGED` and `TEMPLATE_FORMAT_REVIEW_REQUIRED`. Keep local edits,
refresh the head and comparison, then require a deliberate retry. Never update an
expected version and resubmit automatically. Both batch and template-head checks
apply; refreshing one does not authorize bypassing the other.

`prepareNamedTemplateCommit` is pure preflight and returns a detached collection
and per-table references. The owning handler installs them only after all table
validation succeeds. `namedTemplateRoute` must run inside that same mutex and
rollback wrapper, because its schema-save/restore paths call `save()`.

No automatic legacy-family migration, production storage migration, user-level
authorization, deletion/archive, cross-client sharing or statutory approval is
implemented. The separate PostgreSQL adapter still needs a template entity and
reviewed migration before production integration; its legacy planner does not
yet inventory this new collection.

## Verification

Focused tests: `go test -mod=vendor . -run '^TestNamedTemplate' -count=1`.
They exercise identity/display-name separation, immutable copies, no source
samples, draft-only reuse, explicit format review, atomic multi-table failure,
cross-batch compare-and-swap, cross-client source/history isolation, JSON reload,
mapping/schema/restore persistence-failure rollback, schema-only non-approval
and prevention of silent legacy writes. Renderer paths are not part of this run.

> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Development mapping profiles and revision contract

All PUT /api/batches/:id/mapping writes require top-level `expected_revision` equal to the current batch's `revision`. This includes manual mappings, profile-derived mappings, and requests that do not save a profile. Missing, null or stale revisions return HTTP 409 before changing the batch, saved profiles, validation state or artifacts. There is deliberately no legacy omitted-revision bypass. Older clients and scripts must fetch the batch and include its current revision. Source selection is immutable after intake confirmation, so the batch revision binds the mapping to that confirmed source; changing source selection requires a new intake/batch.

The handler serializes revision checking and persistence under the development store lock. A successful mapping commit increments `revision`; profile versions record this new number as `origin_revision`. This is local development concurrency control, not authenticated tenancy or a production database transaction design.

Confirmed guided-intake tables expose `profile_suggestions` (at most one compatible latest version), `profile_review_reasons`, `structural_schema_fingerprint` and `source_selection_fingerprint`. Suggestions have:

- `id`, `version`
- `mappings` keyed by this table's current positional column keys
- `grain`, `collapse_repeated_payroll`
- `numeric_policy: "strict-decimal-v1/no-currency-transform"`
- `review_required: true`

Applying a suggestion populates a draft only. Explicit user review remains required. Submit its `{id,version}` as the table's `profile_reference`, retaining it even if the user edits the suggested mappings. The server additionally rejects stale/incompatible profile references with HTTP 409. A fully manual mapping omits this reference but still requires `expected_revision`.

After successful approval, `mapping_origin` retains the accepted reference. With `save_profile:true`, `saved_profile` identifies the newly appended immutable version on submitted tables only. Profiles contain labels and rules, never source rows/samples. Unique reordered labels can be matched; blank, duplicate or ambiguous labels cannot silently reuse mappings. Same-label unit/grain changes require human review and cannot be detected from labels alone.

Conflict recovery: retain local edits, fetch the latest batch, and present an explicit review/retry choice. Do not auto-resubmit against a fresh revision. Fetching a batch does not refresh its persisted intake-time profile suggestions. For a stale profile, start a new intake for current suggestions, or explicitly clear the reference and review the mappings as manual input. No live suggestion-refresh endpoint exists.

Strict numeric validation remains unchanged. Saved profiles introduce no currency, grouping, rounding or other transforms. Client namespaces remain development-only separation and do not establish authorization.

Verification: `mapping_revision_test.go` covers omitted/stale revisions, exact no-mutation rejection, immutable source and origin revision audit, and concurrent manual writes (one commit, one conflict). Existing profile tests cover immutable versions, client isolation, next-month/reordered suggestions, edited suggestion origins and stale multi-table atomic rejection. Full backend and race suites passed at integration; see `../../profile-next/integrated-qa/`.


## Header-mode fingerprint migration (17 October 2026)

Guided discovery now supports explicit `none`, `single`, and reviewed `multi` header modes; see HEADER_MODES_API.md. Structural fingerprint v3 and the reusable family identity bind effective header mode and canonical schema. Multi-row profiles additionally bind ordered raw components, including blanks and relative row spacing. Numeric policy and source-unit evidence remain required. Exact content selection fingerprints retain physical coordinates, source hashes and review/exclusion evidence separately.

Existing persisted profile family IDs are not rewritten or silently migrated. Historical saved batches and profile versions remain intact. A fresh import must receive explicit mapping/grain review and save under the new family identity. A caller must not reuse a cached old profile reference: reload suggestions and submit the current expected batch revision and current profile version. Missing/stale references fail; identical display labels do not bypass header-structure or unit drift.

Headerless inputs retain their first selected row as data and require fresh manual semantic mapping. Headerless, duplicate-label and blank-label profiles are not reusable positional templates. Compatible unique multi-row profiles are suggestions requiring review; they never alter selected ranges, approve mappings or drop a record. Legacy omitted header mode continues to mean single header, never auto-detection. This is an API/backend addition; no corresponding frontend control is claimed here.

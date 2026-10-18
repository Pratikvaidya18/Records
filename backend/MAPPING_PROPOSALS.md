> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Bounded deterministic field proposals

This is a synthetic-development integration into guided intake. It adds neither a production dictionary database nor AI/OCR. The legacy `POST /api/batches` alias path is unchanged; the current frontend uses guided `/api/intakes/discover` and confirmation.

## Resolution and review

After explicit source/table/header confirmation, `suggestSavedProfiles` runs first, followed by `suggestMappingProposals`. Each source column receives a persisted `mapping_proposals` entry. The resolver changes only this metadata, never source rows, mappings, row grain, numeric handling, profile versions or approval.

Precedence is:

1. Preserve any existing mapping key, including an empty binding.
2. Use the current compatible client-profile suggestion as display evidence. Every profile column remains authoritative for this proposal pass, including blanks. Applying it still uses the existing saved-profile control and its version-bound approval contract.
3. Withhold generic fallback when client-profile drift, incompatibility or a stale reference is known.
4. For remaining eligible unique labels, propose an exact supported canonical field or one of 20 narrow compiled local aliases.
5. Leave ambiguous and unsupported labels unresolved. Multiple columns targeting one canonical field become visible conflicts, never an order-based choice.

Generic Name, Salary, Amount and paid/present/working-day labels abstain. First/last names require a separately supported combination transform. Unsupported repository canonical identifiers are not imported. Headerless and blank labels require manual semantic mapping; duplicate normalized labels require positional review. Existing source confirmation/no-header requirements are unchanged.

The 150 repository synonym candidates are not activated: their 48 canonical identifiers differ from the app's 28 targets, with only `fines` sharing an exact identifier. The local alias list is intentionally separate and versioned as `mapping-proposals-v1`. Its version must change when semantics change. Adding aliases requires explicit target review and tests, not merely trusting a candidate's HIGH confidence label.

## Proposal evidence

Each entry contains `source_key`, original `label`, `status`, optional `target`/`candidate_targets`, `origin`, `rule_id`, `rule_version`, `reason`, `review_required`, `schema_version`, `source_selection_fingerprint`, and a client `profile_reference` where applicable. It contains no source sample rows. This is an immutable intake-time proposal snapshot retained alongside later reviewed mappings; matching a final value does not falsely certify that the proposal was explicitly accepted.

The Vue mapping screen shows unresolved, ambiguous and conflicting fields with reasons, displays provenance, and can deliberately copy eligible proposals to a draft. Both per-field and bulk use preserve existing draft keys, including intentional blanks, and cannot replace client-profile choices. Applying proposals issues no request and does not set grain or approval. Source/schema/rule-version mismatch, unsupported targets, target collisions, in-flight work and mapping conflicts prevent use. The existing field selectors remain available for deliberate manual changes.

Saving remains the existing `PUT .../mapping` contract: current `expected_revision`, latest compatible profile reference when used, unique supported targets and declared row grain. Existing 409 conflict handling retains edits and requires deliberate review/retry. Proposal metadata is not accepted as authorization and does not bypass validation or source-unit restrictions.

## Remaining boundaries

- Local JSON persistence stores the proposal snapshot and existing immutable client-profile versions. There is no managed synonym-rule database, client alias editing workflow, global rule promotion/review, tenant-authenticated dictionary service or effective-date policy.
- Client IDs remain synthetic namespace separation, not production identity or authorization. The resolver is not wired into the separate protected application source-staging path.
- Profiles still lack a separately reviewed source-purpose/domain identifier. Labels and spreadsheet format evidence cannot detect every semantic change; CSV has no spreadsheet unit metadata.
- No AI provider is called. Unknown mappings and missing source facts require user review. AI could later propose only unresolved mappings through a separately qualified privacy-aware adapter.
- Existing empty mapping targets still mean unused columns. This change distinguishes proposal states but does not require a durable semantic ignore reason or a new disposition API. Mandatory-field completeness continues through existing validation.
- No currency conversion, number parsing, name combination, header inference from values, record reshaping or legal applicability inference is introduced.
- The existing legacy alias function is not made equivalent to this guided resolver. Old API clients should use guided intake for these conservative proposal rules.

## Verification

Evidence is written under `app/qa/mapping-proposals/`. Backend tests cover aliases/provenance, ambiguity, collisions, preservation of mappings/blank dispositions/source data, reordered client-profile precedence, client isolation, known drift/stale references, headerless/blank labels, persisted HTTP snapshots, idempotency and unchanged revision/approval gates. Frontend tests cover draft-only explicit use, preservation and conflict guards. These checks do not establish production dictionary, authorization or statutory qualification.

The old real-API frontend fixtures omitted source currency and failed the already-existing `CURRENCY_COVERAGE_UNKNOWN` validation gate. Separately from resolver behavior, the explicitly synthetic INR demo CSVs and their test setup now declare Currency=INR and Money Scale=2 on the monetary source. No currency default/inference for real uploads, validation guard, or missing-currency negative test was changed. The original failed run is retained in the QA evidence.

## Reviewed learning extension (18 October 2026)

The new bounded synthetic dictionary slice supersedes this document's earlier
absence-of-client-learning limitation; see `MAPPING_SYNONYM_LEARNING.md`.
Labels known to a client dictionary or generic shared-candidate collection now
withhold generic fallback until explicit source context is reviewed. Existing
intake snapshots stay historical. Context-bound lookups honor current explicitly
selected client profiles/templates, then client rules, then conflict-checked
reviewed shared/local rules, then generic shared candidates. AI remains unavailable
and every proposal still needs manual confirmation. This adds no production
identity, legal classification, external model transmission or automatic shared
promotion.

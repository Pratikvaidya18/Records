> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Reviewed source-label learning: bounded synthetic development

This slice recognizes source fields only. `semantic_layer` is always
`source_field_recognition`; `legal_classification` is always `not_assessed`.
Mapping “Special Allowance” to `other_cash_allowances` does not establish its
inclusion in minimum wages, statutory wages, contributions, exemptions or any
legal policy. No wage calculation, legal classification, external AI call or
production identity/RBAC is implemented. All fixtures and local stores are synthetic.

## Resolution order and source context

1. Preserve explicit manual choices, including an intentional empty binding.
2. Preserve a compatible reviewed client template/profile, including unused columns.
3. Use an active client dictionary version for an exact declared source purpose,
   generic domain, data type, explicit unit and stable client source-profile key.
   Source kind, row grain/collapse, header structure, OOXML format/type/epoch,
   schema and numeric policy must also match. These facts are not guessed.
4. Use reviewed shared rules, including the existing narrow compiled local aliases.
5. Show generic shared candidates as unreviewed suggestions. Conflicting targets
   at the selected tier remain alternatives, with no winner selected by order.
   Lower-priority shared alternatives remain visible when a reviewed rule exists.
6. AI is explicitly `not_configured`; unresolved fields require manual confirmation.

Every outcome remains a proposal until the mapping is explicitly saved. A disabled,
revoked or format-drifted matching client rule withholds lower-priority fallback.
Known profile drift likewise remains blocked. Blank/duplicate/headerless labels
cannot become reusable client synonyms. Source values are neither inspected for
semantic guesses nor modified by the resolver. Per-column format evidence permits
reuse across different tables without using source filenames as identity.

The intake proposal pass recognizes that a learned label needs context and
withholds generic fallback. The mapping UI then requests context-bound suggestions;
it does not pick a client profile, units or purpose automatically. Existing
intake snapshots remain historical and are not rewritten on dictionary changes.

## Atomic confirmation and learning

`PUT /api/batches/:id/mapping?client_id=...` retains the existing current
`expected_revision` and mapping/profile/template contracts. Each table may include:

```json
{
  "table_id": "source-table",
  "mappings": {"column_1": "other_cash_allowances"},
  "grain": "monthly",
  "synonym_learning": [{
    "source_key": "column_1",
    "expected_target": "other_cash_allowances",
    "context": {
      "source_purpose": "monthly-payroll-export",
      "domain": "payroll",
      "data_type": "money",
      "unit": "INR:2/month",
      "profile_key": "reviewed-source-definition-1"
    },
    "actor": "Synthetic reviewer",
    "note": "Reviewed source definition and units",
    "review_confirmed": true,
    "share_generic_candidate": false,
    "generic_label_reviewed": false
  }]
}
```

Learning is opt-in and visible. The UI queues it alongside the final mapping and
provides a remove/turn-off control. The outer Save mapping action confirms both.
No unchecked default silently learns or shares a label. A changed draft target
requires re-review of the queued entry. Invalid context, unsupported fields,
missing generic-label review, stale dictionary heads, or any invalid later table
reject the entire mapping/template/learning operation. Persistence failure uses
the existing mutex, deep store snapshot and temp-file/rename rollback boundary.
This is single-process development atomicity, not a production database transaction.

Source kind must be CSV or XLSX; XLSX requires existing format evidence. Units and
purpose are explicit reviewer declarations, not independently verified facts.
Data type must match the supported raw canonical field type. Input values remain
subject to every existing validation/unit rule after mapping confirmation.

Each accepted rule has an opaque ID and immutable version, original label,
canonical target, exact client context, source/header/unit evidence, grain,
policy/schema, source batch/table/column/revision/selection pin, any applied
profile/template origin, actor label, time and note. Actor assurance is explicitly
`self_entered_development_label`. There are no source rows or sample values in
rule records. The source batch stores `synonym_learning_receipts` with rule IDs,
versions, learning status and optional shared-candidate references.

To correct an existing alias, additionally provide `rule_id` and
`expected_version`. The label and context must remain the same; a different context
is a separate rule. A new same-context rule fails instead of silently overriding
an existing version. Maximums: 100 learning entries/table, 1000 rule identities
per development client, 100 versions/rule, 5000 shared identities.

## Shared suggestions and privacy boundary

An explicit `share_generic_candidate: true` additionally requires
`generic_label_reviewed: true`. The reviewer must confirm that the label contains
no personal, client-identifying or proprietary material. A conservative additional
screen rejects digits, email/URL-like punctuation, controls and overlong labels;
it is not a PII detector and cannot certify an arbitrary label as safe.

The shared record contains only label, canonical target, generic domain/type and
nonidentifying dictionary identity/status/policy metadata. It contains no client
identifier, source/table/file identity, rows, values, reviewer, unit, source-purpose,
client profile, legal policy or provenance. Private client rules retain the
contribution reference separately. Equal generic candidates may be deduplicated
without exposing contributor counts or identities. Different target candidates
remain independent and visible as alternatives.

Learning never promotes a candidate to a reviewed shared rule. The pure
`reviewSharedSynonym` seam requires an explicit current version, reviewed/rejected
decision, reviewer label, note and confirmation, and appends a version plus a
private review record. It is intentionally not connected to a public HTTP route
or a claimed production reviewer role. An authorized production review adapter,
privacy review and qualified governance are still required.

Disabling/revoking/restoring a client rule does not alter source mappings, past
versions or previously contributed shared candidates. Removing a shared candidate
requires the separate shared-review/rejection seam; the UI discloses this boundary.
No shared candidate establishes another client's source meaning or legal treatment.

## Development API

All routes use the existing synthetic `client_id` namespace. It is not authorization.

- `GET /api/mapping-synonyms`: current own-client rules plus sanitized active shared
  suggestions. No foreign-client rules, history, source provenance or review actors.
- `GET /api/mapping-synonyms/:id`: own-client immutable version history; foreign IDs
  return 404 without metadata.
- `POST /api/mapping-synonyms/:id/status`: `expected_version`, `status` equal to
  `disabled` or `revoked`, `actor`, `note`, `review_confirmed`. Appends a version.
- `POST /api/mapping-synonyms/:id/restore`: `expected_version`, `source_version`,
  `actor`, `note`, `review_confirmed`. Copies a historical version to a new head;
  does not rewrite history, change a run, re-share or automatically apply anything.
- `POST /api/mapping-synonyms/suggestions`: read-only despite POST. Supply
  `batch_id`, `table_id`, `expected_revision`, `source_selection_fingerprint`,
  explicit `grain`, optional `collapse_repeated_payroll` (omitted/null means
  false: no collapse transform), optional current
  `draft_mappings`, optional compatible `template_reference` or `profile_reference`,
  and `columns: [{source_key, context}]`. The response pins the source/revision,
  context-qualified proposals, version references, alternative targets, review flag,
  non-legal layer and unavailable-AI status. It changes no persisted state.

Requests reject unknown fields (including legal-policy additions) within learning
payloads and the new endpoints. Conflicts require deliberate refresh/review; no
automatic retry updates expected revisions. Repeated new-rule saves are not blindly
idempotent: an existing label/context requires explicit current-version correction.
Mapping retries with the old revision fail as before. Current successful receipts
and store state survive JSON reload.

## UI and remaining boundaries

The mapping screen exposes context-bound lookup, draft-only suggestion use,
learning queue/removal, optional generic-label contribution review, saved receipts,
rule history, correction, disable/revoke and restore. Existing field selectors
remain authoritative; intentional blanks cannot be filled by suggestions. New
rules are learned only on mapping confirmation. Changes requested after a mapping
conflict must be reviewed and queued again if the plan was not retained by recovery.

This is the legacy synthetic application path, not the separately protected
application handler. SQL storage/migration planning, trusted identities, production
privacy admission, legal classification and reviewed shared-rule administration
remain unimplemented. A completed local mapping review is not a statutory approval.

Focused author tests are `TestSynonym*` and `tests/mapping-synonyms.test.js`.
Independent QA must use a frozen snapshot and positively selected mapping tests;
excluded source-evidence UI cases and the paused evidence bridge remain outside scope.

## Independent v1 findings and v2 corrections

The v1 independent review reproduced two edge cases: a persisted reviewed shared
rule could override a conflicting compiled reviewed local rule without exposing
both alternatives; and an explicit current client-profile reference could lose
to an absent/stale intake-time profile snapshot. v2 treats compiled and persisted
reviewed rules as one conflict-checked tier. An explicitly supplied current
profile reference refreshes only the detached comparison copy, preserving its
blank bindings and manual overrides. No source/batch snapshot is rewritten and
no profile is silently upgraded when the caller supplies no reference. The four
ordinary reproductions are retained as regression tests; the original v1 snapshot
and failing independent receipts remain unchanged.

## Independent v3 privacy-consent correction

Independent UI review also found that switching source columns retained the prior
label's generic-sharing checkbox. v3 resets both source review and generic-label
privacy approval whenever the selected source identity, exact label or source
selection changes. A new label cannot be queued for shared contribution under a
previous label's approval. The original failing UI receipt and v1/v2 snapshots
remain preserved; the focused reproduction is included as a regression test.


The optional suggestion collapse flag intentionally follows the existing safe
no-transform default. Missing/null never enables collapse and cannot match a
client rule saved with collapse enabled. The UI always sends an explicit boolean;
API callers choosing equality collapse must send true. A focused regression covers
omitted, null and explicit false/true against both saved rule variants.

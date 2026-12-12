> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Bounded header modes candidate

Synthetic development API contract, 17 October 2026. Focused header-mode patch integrated into app/backend after isolated independent QA. This adds structure choices to existing discovery/confirmation, not another importer, mapper, canonical validator or renderer.

## Exact gap addressed

Before this patch, both confirmation range guards required a single HeaderRow >= 1 and FirstDataRow > HeaderRow. An operator could not import the first row as data. Profile identity used unique display labels and existing unit evidence without a header-mode/raw-component structure binding.

## JSON contract

Existing omitted header_mode remains single-header behavior. Explicit header_mode values:

- single: header_row >= 1 and before first_data_row; header_rows and composition must be absent. The original label and physical header coordinate are preserved.
- none: header_row must be zero; header_rows/composition absent. first_data_row may be 1. Every row in the data range is data, including its first row. Keys remain column_N using physical one-based columns. Labels stay empty: the system never pretends the first employee's value is a label.
- multi: header_row must be zero. header_rows contains exactly 2 or 3 strictly increasing positive physical rows, all before first_data_row. composition requires confirmed=true, a nonblank reason, and a labels map containing exactly one entry for every selected column_N. Labels may intentionally be duplicate or blank; those remain non-reusable profiles. Composition is a user-reviewed display-label assignment, never an inference of business meaning or canonical approval.

All modes also require sheet_id, first_data_row, last_data_row, first_column, last_column and the existing source/file/sheet/grid hash confirmation. Multi-row values are never concatenated or filled automatically. Each SourceColumn carries every raw header component (including empty cells), its physical row/column, the reviewed label and stable positional key. An XLSX merged title is preserved at its actual anchor with empty neighboring cells; merged-range geometry is not interpreted or newly exposed. No fill-right/down is performed.

Header rows are accounted as structure; selected rows as data; all other nonempty cells require an existing whole-row exclusion with reason or another explicit selection. Gaps between header rows do not become implicitly included headers. Totals/footer and repeated raw component header rows in data require explicit exclusion or reviewed-data disposition with reason. Selected ranges cannot overlap. All header rows reject exclusion. No-header skipped leading records remain unaccounted and fail unless explicitly excluded with a reason.

The same existing intake route calls confirmSource and produces Table/Row objects for the existing mapping handler, validate and generation path. No change to legacy parseFile upload behavior; new modes require guided discovery. No external AI, OCR, document extraction, identity crosswalk or canonical transforms are added.

## Profiles and drift

Reusable profile family now binds client, unique reviewed labels and header structure. The structure binds effective mode, schema version and, for multi-row headers, ordered raw components including blanks and relative row spacing. Absolute row location and source data values are excluded from semantic profile identity. A changed period/title included in header composition conservatively prevents reuse; exclude period metadata with a reason when it is not a semantic header.

Structural fingerprint v3 includes that structure, canonical bindings, grain/collapse, numeric policy and existing source unit fingerprint. Unit evidence for blank/duplicate labels now retains positional identity rather than combining their units. Content-bound selection fingerprints separately retain exact coordinates, raw components, composition/reason, source hashes and dispositions.

Unique compatible multi-row profiles remain reviewed suggestions only. Profile selection does not change source ranges or remove records, approve mappings, activate grain, or perform transformations. Existing expected batch revision and stale latest-profile rejection remain. Headerless, blank and duplicate-label profiles are intentionally not reusable by positional guess; an explicit reviewed positional template contract remains future work. Prior persisted profile family hashes do not auto-migrate: re-review and save a new version/family. Existing source batches are not rewritten.

## Integration boundary

Only discovery.go, intake.go, profiles.go and formats.go implementation files changed in this integration. Existing tests with positional HeaderSelection literals are mechanically converted to keyed literals (assertions unchanged). New tests are in header_modes_test.go. No current frontend control was added; this is a guided API/backend candidate, not a delivered customer UI. Do not copy the entire candidate backend over current app because other integration work may have advanced. Apply the focused diff after independent review.

This is not production source admission, permission/privacy integration, broad format support, legal qualification or release readiness. Current capability is UTF-8 comma CSV and values-only XLSX under existing limits; no unrestricted workbook/layout claim.

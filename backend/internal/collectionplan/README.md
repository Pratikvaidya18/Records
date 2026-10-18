> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

> Development integration update: the synthetic-only legacy adapter now connects this package to `/api/collection/*` and the optional frontend pack panel. See [COLLECTION_PLAN.md](../../COLLECTION_PLAN.md) for the narrow public request, trust boundary, download behavior, verification and explicit merge/production limits. The package itself remains a pure planner; its internal Request must never be accepted as a public body. Historical candidate notes below describe the original unconnected package.

# Collection planner: isolated additive candidate

This package computes a deterministic, read-only collection proposal. It is not wired to an HTTP endpoint, parser, persistence layer, generator, or frontend. No production legal catalog or approved commercial pack is included. Every example and fixture is synthetic and explicitly `test_only`.

The wide source-column library is an internal reference inventory, not a questionnaire. Selecting one or several configurable packs produces a deduplicated field projection. Existing confirmed values are preserved; collection gaps include only unresolved required information and the keys needed to join it safely.

## API and trust boundary

`Build(Request) (Plan, error)` accepts a TRUSTED SERVER-ASSEMBLED SNAPSHOT. `Request` and `request.schema.json` describe an internal integration contract and test fixture format, not a public API body. `Build` checks structural/semantic consistency; it does not authenticate a caller, verify evidence against a repository, determine law, inspect actual values, or grant permissions.

A later public adapter must accept only authorized user scope/context, the requested reporting period, selected pack pins, and actual input/source or mapping-review actions. It must authenticate ownership and resolve these inputs server-side:

| Internal input | Required authority |
| --- | --- |
| Catalog pin, semantic field definitions, grain definitions, versioned register requirements and commercial pack membership | Server-controlled reviewed catalog repository |
| Complete requirement universe and evidence | Server-controlled jurisdiction/law coverage decision for every requested target; never a client toggle |
| Applicability and legal qualification | Server-controlled versioned decisions, tied to the exact register version, legal context, establishment, reporting period and current evidence |
| Generator support | Server-controlled qualified generator/version evidence |
| Purchased packs | Current server-side entitlement lookup, never a client-supplied payment boolean |
| Populations, record identities, field value presence/status, semantic versions and validation revision | Current server-side mapping/validation results and verified source authority |
| Per-record condition decisions | Current server-side rule evaluation; unresolved decisions stay unknown |
| Snapshot ID and validation version | Server-generated immutable snapshot/revision binding |

Do not allow a client to post `qualified`, `applicable`, `complete`, a catalog/rule definition, evidence IDs, confirmed field states, or purchased pack claims and pass them through to `Build`. Setting `test_only=false` does not approve a catalog. Production loading must reject test catalogs independently; this package preserves the label for visibility. A signed or stored evidence reference is not sufficient if stale, revoked, outside the scope, or resolved using an untrusted tenant identifier.

An empty catalog returns `ErrCatalogUnavailable` and no plan. Translate this to an explicit unknown/unavailable capability, never `0 applicable`, `all ready`, or a fabricated basic pack. Unknown catalog/pack/version references and conflicting definitions are rejected. No nationwide applicability rules are hardcoded.

## Input semantics

- Catalog and register pins identify exact versions. Each register also carries its distinct law and jurisdiction. Two laws' registers remain separate even when their input fields overlap.
- A target uses exact tenant, client, entity and establishment identities, plus an ISO-date half-open reporting interval `[start, end)`. No identifier trimming, case-folding, concatenated-key guessing, period inference, aggregation, or scope inheritance is performed.
- One field ID has one semantic definition/version/type/unit in a snapshot. Identical duplicate definitions are deduplicated; conflicting meanings, types or units fail. A source label is not a field ID or evidence of its meaning.
- Grains are explicit row families with required join fields. A monthly requirement cannot consume daily evidence unless a separate upstream, qualified transformation produces validated monthly evidence. Record keys are opaque upstream stable identities, not employee names.
- Population completeness is a separate, evidenced assertion. A complete zero-row population is allowed only with current evidence. Missing, incomplete or stale population evidence prevents readiness. Current partial populations can still yield gaps for their known records; stale populations cannot emit stale row requests.
- Field states are per target + grain + record + field. `confirmed` only satisfies a requirement when its value is present, semantic version and validation revision match, and evidence is present. `missing`, `invalid`, `unmapped`, `unverified`, `cached`, stale evidence and blank values never satisfy a requirement.
- Presence of a header, a template column, a mapping suggestion, a reusable profile or a cached formula value never establishes validated row values.
- `all_of` requires each listed field. `any_of` requires one of its fields; the output explicitly preserves the choice instead of requiring every alternative. Identical unresolved alternatives are deduplicated across registers.
- Optional clauses do not affect readiness or required collection. Conditional clauses use exact per-register, per-row decisions; false conditions require no data, and unknown/stale conditions produce decision gaps, not invented mandatory fields.

## Output semantics

`registers` enumerates every catalog register for every requested target, whether selected or purchased. Each result separately reports:

1. `applicability`: applicable, not applicable, unknown or unsupported.
2. `data_ready`: ready, incomplete, or unknown. Unknown means the population or requirement/condition basis is unresolved; explicit issues can still identify known missing fields.
3. `legally_qualified`: supplied qualified, not qualified, or unknown decision.
4. `generator`: supplied supported, unsupported, or unknown status.
5. `generatable`: data-ready AND applicable AND qualified AND generator-supported. This is planning eligibility, not permission to execute or release a statutory document.
6. `selected` and `purchased`: independent commercial states. A register can be applicable and data-ready without being purchased or selected.

The actual generation route must recheck current authorization, privacy, entitlements, qualified legal/template versions, validation revisions and output gates. This package never makes a generation request or grants delivery rights.

`summary.data_ready_applicable` is X for known-applicable register/target instances. `summary.known_applicable` is the known lower bound. `summary.applicable_total` is Y only if a trusted complete universe is supplied AND every enumerated applicability decision is known; otherwise it is JSON `null`. `summary.unknown_applicability` counts only unknown or unsupported enumerated register/target instances. When `unenumerated_applicability_unknown` is true, there may be additional unenumerated requirements; their number is unknown, not zero. Never display the catalog size as Y or infer "all ready" from X equaling the known lower bound.

`template_columns` is the union for selected packs, excluding known-inapplicable registers and optional clauses. It deduplicates semantic field + grain, and retains every requiring register/target/clause. Roles distinguish ordinary required fields, conditional fields, alternatives, applicability-unknown candidates and join keys. A reusable blank template may contain conditional candidates; this does not mean every candidate is mandatory for every row.

`gaps`, `alternatives`, and `decisions` are the delta proposal for SELECTED, known-applicable register instances. Unknown selected applicability creates an explicit decision gap. Applicable obligations outside selection remain visible in `registers` and summary counters; they do not silently expand the requested collection. Purchase status never hides known applicability or selected data gaps.

- `gaps`: one unresolved field per exact target/grain/record, with all requiring references.
- `alternatives`: explicit choose-one groups; do not flatten all options into mandatory fields.
- `decisions`: unresolved applicability, population, conditions or requirement specification that must be established before collection/readiness can be authoritative.
- `join_context`: identifies reusable confirmed join fields and unresolved join fields. Confirmed context can be prefilled/reference-only; it must not become an editable overwrite request.
- `metadata_keys`: scope, period, grain and opaque record identity to carry as authenticated routing metadata, not blindly accept from an upload.
- `preserve_confirmed`: exact field keys that remain confirmed in this snapshot. No raw source values or client PII are copied into a plan.
- `snapshot_id`, `catalog`, `validation_version`, `universe`, register decision versions/evidence and requirement pins preserve provenance. The server must retain the authoritative snapshot; the plan itself is not an evidence repository.

## Existing application integration contract

The current app's `main.go` canonical field list includes `employee_id`, `employee_name`, `establishment`, `period`, `date`, `gross_wages`, `attendance_days`, `leave_days`, currency/scale and the existing form fields. Those names may be used only after the server's reviewed semantic mapping and unit policy confirms them. The audit crosswalk separately identifies 331 physical reference source slots, e.g. `blank.accident.DataInput.A`. Those IDs and `column_N` runtime keys are not approved canonical meanings. Do not auto-promote them to `FieldDefinition`/requirements, merge same-looking columns, or treat a generic supplemental slot as semantic coverage.

Suggested adapter sequence, still to implement and independently verify:

1. Authenticate the client and permitted target scope. Resolve requested pack pins from the server's reviewed catalog. Do not invent production packs from the fixture names.
2. Load exact requirement versions, applicability/qualification decisions, universe completeness and entitlements for the selected reporting targets. Where evidence is unavailable, retain unknown/unavailable states.
3. Keep the existing source discovery, raw-cell preservation, user mapping approval and source-authority review. `Table.TemplateOnly`, `Approved`, column labels, `Mappings`, `ProfileSuggestions` and `ProfileReused` alone are insufficient to emit confirmed field states.
4. Adapt current `Batch.ValidationVersion`, per-row findings, explicit source scopes, exact canonical values and domain/grain lineage into field-level evidence. Derive evidenced populations independently of whether every field validated. Preserve per-field blocking failures; a row rejected by the current validator must not silently vanish from the expected population.
5. Call `Build` on the immutable server snapshot. Render `template_columns` by grain as a union template; show X and nullable Y with the above semantics. Keep unknown/unsupported decisions visible.
6. For gap upload or manual entry, carry opaque routing keys and the expected snapshot/validation revision. Reject cross-scope rows, stale plans, duplicate-key authority conflicts and attempts to overwrite confirmed data. Revalidate supplied cells and rebuild the plan. `Build` does not perform this merge or mutate source values.
7. Continue using existing client-scoped `MappingProfileVersion`/`ProfileReference` history for reuse/new/update flows in `profiles.go`. A saved mapping remains a reviewed suggestion; new source rows and changed units/grain need current validation. This package neither rewrites profiles nor equates a reusable template with data readiness. A future collection-template version should pin the catalog/pack versions and selected projection separately from the client's mapping-profile version.
8. Recheck the authoritative snapshot and server generation gates immediately before output. This candidate is not evidence that the whole application is connected or legally qualified.

No existing parser, main, frontend, storage or sealed source files were modified for this package.

## Example and verification

`testdata/example.request.json` is an executable, PII-free synthetic fixture. Its only selected register is applicable but unpaid, unqualified and unsupported. `employee_id` is confirmed for one synthetic record; `gross_wages` is missing. The expected plan contains one pay gap, reusable identity context, X=0 and Y=1 within that explicitly synthetic complete universe, and `generatable=false`.

`request.schema.json` uses JSON Schema draft 2020-12 for structural validation. `Build` additionally checks reference integrity, semantic conflicts, target/date consistency, evidence requirements and duplicate keys. The integration adapter must enforce the external authority/provenance rules above; JSON validation cannot do that.

From `app/backend`:

```sh
go test ./internal/collectionplan -count=1 -cover
go test -race ./internal/collectionplan -count=1
go vet ./internal/collectionplan
```

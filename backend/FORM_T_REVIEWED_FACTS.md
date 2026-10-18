> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Reviewed source-backed Form T facts: bounded synthetic milestone

This documents the original internal source-sensitive facts/readiness milestone. The separately opt-in local synthetic HTTP/UI layer is now documented in [FORM_T_SOURCE_READINESS_APP.md](FORM_T_SOURCE_READINESS_APP.md). Production admission and the accepted fixed-fixture renderer remain separate. No renderer, fixture fallback, generated wage default, deployment credential, browser retry, or restricted-data security acceptance is part of either milestone.

## What runs

The focused integration tests upload actual synthetic CSV/XLSX bytes through `/api/intakes/discover`, explicit physical header/range/exclusion confirmation, ordinary legacy mapping, and legacy validation. The new independent semantic review then produces source-sensitive facts before monthly canonical aggregation. Legacy findings/approval do not approve the new semantics; the builder never reads `Batch.Canonical` or `Fact.Sources`.

Files:
- `formt_reviewed_source.go`: detached literal admission, immutable review records, trusted synthetic adapter seams, current-lease resolver.
- `formt_reviewed_facts.go`: pure typed extraction, physical witnesses, exact date/full-grain identities, basic/DA component graph, counts-only readiness.
- `formt_reviewed_catalog.go`: 44 output-facing candidate requirements / 77 slots, plus two internal component definitions. This is not a production fact-definition or legal-equivalence catalog.
- `formt_reviewed_facts_test.go`: focused synthetic acceptance and source-sensitive examples.

## Internal hook contract

1. Construct `NewFormTReviewedSyntheticResolver(batch, intake, sourceRevision, scope, authority, trusted, lease)` from server-owned inputs. Only synthetic scope is accepted. It reparses retained original bytes with the strict existing CSV/XLSX parser, repeats confirmed selections/exclusions, checks every selected Table/Row/RawCell/format against the resulting selection, and retains detached original source bytes. Legacy/evidence-cache/supplement DTOs are not an alternate admission path.
2. Supply an independently configured `FormTReviewAuthority`, `FormTTrustedReviewResolver`, and `FormTFactsLease`. The original core tests use explicitly named synthetic adapters. The optional local demonstration now configures a distinct, narrowly registered synthetic profile in `formt_source_readiness_http.go`; it is not a production adapter. The trusted provider supplies physical-row scope, effective site-to-legal-establishment and source-employee-to-canonical-employee relations, complete selected membership, and reviewed code dictionaries. A site label, name, employee row number, or `Approved` flag supplies none of this authority.
3. Call `ReviewMappings` with current complete pins and typed physical selectors. Review receipts bind the pre-review source/selection/policy pins, exact table/column/semantic/grain/unit/date selectors, authority, reviewer/mandate/time, exact crosswalk receipt and dictionary set, complete review-payload digest, and predecessor. No self-referential digest exists. Receipts and their complete table-set token are immutable. Unchanged review retry is stable; changed review invalidates the previous pin set. Failed lease completion rolls back the local review change.
4. Call `WithReviewedFacts` or `WithReadiness` with the complete expected pins. Both re-resolve trusted dependencies and keep computation plus callback inside the configured purpose-specific current lease. Internal values and readiness counts have distinct purposes. An opaque HMAC readiness token is a concurrency precondition only; it is not authorization and is not accepted by any prepare/download operation.
5. `BuildReviewedFormTFacts` is the pure core. Its verified wrappers have private fields, and it rechecks retained snapshot/selection/admission/review bindings. It returns sensitive internal values and witnesses; only `PublicReadiness()` is the explicit counts allowlist. Never return the entire projection through a public route.

The resolver uses a local mutex and append-only in-memory review history. This is reproducible synthetic plumbing, not a durable, transactional or authenticated production source-admission service. Existing `Application.current`, sealed principals, all-site grants, complete privacy dependency closure and `VersionRepository` remain the intended future route. A current protected mapping-write/admission transaction, privacy inventory/flow acceptance, request parsing/CSRF boundary and durable receipt repository are still missing. The separate optional HTTP/UI layer does not fill any of these production gaps. See its explicit synthetic limits in the companion document.

## Supported facts and deliberate gaps

Source-backed supported definitions:
- Reviewed monthly employee identifier, employee name and payment-mode text.
- Explicitly reviewed monthly literal money components, including separate basic and DA, with source `INR` and scale `2` declarations. No symbol, heading, legacy name or currency-format inference.
- Explicit reviewed payable-days quantity with source unit `days` and at most three exact decimal places.
- Daily attendance code with a pinned dictionary and full ISO date. Long form uses a date cell; wide form uses distinct physical value columns and an explicitly reviewed column-to-date selector. One value cell cannot replicate into multiple dates.
- One registered transform: sum of distinct, separately witnessed basic and DA facts with identical full keys, periods, units/currency/scale. Its edges retain both component fact IDs, roles, mapping receipt and exact registered transform pin. A table's transform only considers that table's resolved members.

Unsupported requirements are explicit: effective-dated employee master semantics, scope-level employer/establishment text, positive events and period-covered no-event assertions, signatures/capture, overtime/event/wage/payment allocation, arrears, generic gross/deduction/net/component policies, aggregate controls and multi-employee rendering. No `NONE_CONFIRMED`, `NOT_APPLICABLE`, signature, fabricated event key, source SNO or canonical aggregate is created to close a gap. Unsupported candidate bindings produce diagnostics, never facts.

Effective crosswalk intervals must cover the entire reviewed month without overlapping alternatives; transfers, gaps and partial-month ambiguity are blocked. The builder accounts for every selected physical row and reconciles the resolved membership with the trusted explicit selection. This never claims whole-workforce coverage. Two employees remain two employees with a current-template-capacity blocker; there is no first-row truncation.

## Values, states and witness encoding

Only `PRESENT` and explicitly witnessed numeric `PRESENT_ZERO` facts are emitted. Missing/absent/blank/empty values produce missing evidence, never zero or a no-event assertion. Raw CSV lexemes, OOXML raw and lexical values, blank/presence/type distinctions, raw header cells, physical coordinates, format/epoch evidence, original/sheet/selection hashes, literal parser admission, mapping receipt and crosswalk receipt remain linked. Boolean, percent, date-serial, ambiguous formats, unsupported negatives and excessive precision do not become money/quantity. No rounding occurs.

Fact identity is SHA-256 over semantic ID/version + grain + full structured tenant/entity/site/legal-establishment/employee/month/date key. Site and legal-establishment identity are independently resolved. Typed decimals are exact strings, never JSON floating-point values. Component facts retain their own source keys and witnesses before the registered derived sum.

Canonical object hashing is Go `encoding/json`: typed-struct declaration order, lexicographically sorted string-map keys, UTF-8 and Go HTML escaping. It is explicitly not RFC 8785/JCS. The original-file hash is SHA-256 over exact uploaded bytes. Raw-representation hashes cover the retained `SourceCell` JSON; the value witness's typed hash covers `FormTTypedValue` JSON. Control-witness hashes cover the exact selected lexical JSON string. None of these hashes is a production authorization credential.

## Readiness truth table

Independent dimensions stay separate:
- Admission: `VERIFIED_SYNTHETIC` after literal reparse and configured review.
- Population: `UNKNOWN` for zero selected rows; `INCOMPLETE` for unresolved/mismatched membership; `COMPLETE_FOR_EXPLICIT_SELECTION` only for exact reviewed membership and complete physical-row resolution.
- Data: `BLOCKED` for unknown/incomplete population, duplicate full-grain keys, or invalid input issues; `PARTIAL` when supported facts exist and the preceding blockers do not. This milestone cannot claim complete source-backed Form T requirements.
- Compiler: `FIXTURE_ONLY_UNSUPPORTED_FOR_SOURCE` always.
- Preparation, legal qualification and statutory release: always false.

The 44 requirement records retain their 77 static output slots. Their instance denominator is the number of resolved selected members, or that number times actual calendar days for daily attendance. `population_denominator_known` and `count_basis` distinguish the complete explicit selection from a lower bound. Zero known members produces zero required/present/missing instances and UNKNOWN supported requirements; the builder never invents a one-person denominator.

`present` counts unique accepted facts. `missing` counts supported required instances lacking an accepted fact; it can include an invalid instance. `invalid_issue_count` counts diagnostics, not distinct missing instances, so it is not an additive partition. `unsupported_definition` and `unsupported` identify unimplemented semantics separately from missing supported source evidence. A registered basic/DA transform whose component is absent is a supported missing requirement. `not_in_month` counts invalid output calendar positions only; an invalid/out-of-month source day remains an input issue and is not reclassified as a calendar blank.

Public readiness includes only schema/definition pin, opaque readiness token, independent status dimensions, semantic/grain/status/reason counts and population counts. It omits source file/sheet names, source hashes, physical coordinates, employee IDs/values, record keys and internal facts. Callbacks must not log the internal projection with actual client data.

## Reproduction

Use the installed official Go toolchain:

```
cd backend
GOCACHE=<operator-local-path> go test -run '^TestFormTReviewed' -count=1 -v .
```

To retain the two synthetic example projections, set `RECORDS_SYNTHETIC_FACTS_QA_DIR` to an approved local output directory during that focused run. This writes only the deliberately synthetic examples in the test, never arbitrary uploaded client data.

The evidence covers source changes, reordered columns/physical rows, immutable/dependency-bound review receipts, stale pins, long/wide daily dates and calendar lengths, blanks versus explicit zero, exact currency/scale/unit/precision, XLSX literal/format evidence, selected membership, duplicate keys, disjoint tables, template-only inputs and the counts allowlist. It does not test production privacy/authentication, restricted sources, deployment, HTTP readiness, rendering, statutory law or live client data.

> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Pure synthetic establishment resolution

A runnable, standard-library-only package for exact, dated alias resolution. It is deliberately not mounted on an HTTP route and is not an identity provider, legal rules engine, authorization system or durable registry. The accepted protected collection handler is unchanged.

## Entry points

- `New(Snapshot)`: verify exact content digests, typed references, selected version validity, scope, bounds and review metadata; detach the immutable selected snapshot.
- `Registry.Advance(Snapshot)`: create a new detached view while retaining local history pins, rejecting observed ID/revision rebinding, kind changes and stale snapshot/version progression. The prior registry remains unchanged.
- `Registry.Resolve(Request)`: resolve every physical row by exact `(tenant, organization, source system, alias kind, alias lexeme, interval)`; preserve unresolved states and full given-row accounting.
- `Registry.SuggestPostal(...)`: return bounded exact postal geography suggestions with `requires_review=true`. Suggestions contain no establishment/entity assignment or legal result and cannot be supplied as an alias kind.
- `Registry.ResolveV1(Request)`: recompute, then produce physical-row/entity/site bindings only when all rows resolve, labels and canonical scopes are one-to-one and the represented site set exactly equals the supplied allowed set. This is a data projection, not an implementation of the protected `CollectionScopeResolver` or privacy authority.
- `Registry.Snapshot()`: return a detached copy. `EntityDigest`, `GeographyDigest`, `EstablishmentDigest`, `AliasDigest` and `SnapshotDigest` support explicit synthetic fixture/version construction.

`Snapshot.TestOnly` must be true. Result flags always remain test-only, legally unqualified and non-authorizing. No real legal rules are embedded.

## Version and date contract

`Ref` is `(opaque ID, revision, SHA-256 content digest)`. Record hashes include kind, scope, dates, evidence/review references and exact dependencies. Snapshot hashes include the complete selected view. Array ordering of records/evidence is normalized for reproducibility; aliases themselves are exact lexemes without case folding, trimming, abbreviation or fuzzy normalization.

A snapshot is an explicitly selected as-of view supplied by a trusted future integration. It is not an automatic latest-version query. All recorded timestamps precede its declared as-of timestamp. Reviewed entity, geography and establishment versions with the same identity must not overlap within that selected view. Overlapping reviewed alias evidence is deliberately permitted as input and produces an ambiguous row result. A selected view cannot retain an overlapping version alongside a revoked version of the same immutable ID; it must explicitly select a coherent current view. A revoked-only alias remains unverified, never resolved. IDs cannot change record kinds. Historical corrections require a new pinned snapshot; previously constructed registry objects remain detached and unchanged.

`Advance` retains every locally observed record pin, including versions omitted from later selected views. A newly introduced revision of an already observed identity must name the exact immediately preceding observed revision in `Supersedes`; a newly observed identity cannot claim an unavailable predecessor. It rejects rebinding an observed ID/revision, keeps IDs in one record kind, and rejects selection of an older interval that overlaps any later reviewed or revoked revision observed on that branch. Omitting the later revision does not restore the older one. Disjoint historical intervals remain selectable. A later proposed revision does not displace reviewed facts. These rules check factual version selection only; they do not establish legal effect or allocation across intervals.

Its history is bounded to 200,000 versions. Independent branches from one registry can both produce candidate next views; only a future durable CAS/approval transaction can select the authoritative one. Initial `New` validates a supplied selected view but cannot prove that a newer omitted version exists elsewhere. Constructing a fresh registry must not be used by an integration as a substitute for authoritative history/currentness checks.

The package does **not** enforce a database-wide append-only history, verify who reviewed evidence or consult a real clock/current-source repository. Structurally valid `reviewed` metadata is an upstream assertion, never approval minted by this package. A caller changing source references changes the result digest; only a trusted current repository/fence can decide whether that source reference is current. `ExpectedSnapshot` must match exactly.

Intervals are explicit half-open civil-date ranges. No date is taken from an upload timestamp, server timezone or postal code. Alias validity must be covered by the exact referenced establishment version, whose entity/geography dependencies must cover it. The source period must contain every supplied row interval.

A row crossing a canonical entity/establishment/geography version change is `interval_change_requires_allocation`, with explicit segments and no assigned canonical row. Monetary or attendance values are not accepted by the API, so there is no implicit proration. A row wholly within one version can resolve. Same-scope alias evidence changing while canonical versions remain identical retains its segment provenance without inventing a scope change.

## States and complete accounting

The result has exactly one row result for every structurally valid supplied physical row. Its mutually exclusive primary counts sum to total:

- resolved
- missing_alias
- ambiguous_alias
- unverified
- outside_allowed_scope
- interval_change_requires_allocation
- canonical_authority_collision
- candidate_limit_exceeded

Malformed requests, duplicate physical rows, absent dates, invalid references or impossible scopes reject the whole request rather than dropping records. `Complete` means only that every **given row** resolved without a collision. It is not whole-file, whole-workforce, legal-population, obligation-universe or site-population completeness and does not establish an access grant. `ResolveV1` additionally requires all supplied allowed sites to be represented.

`SubjectKey`, `Grain` and `SemanticFields` are explicit, trusted upstream join declarations. This package never discovers employee identity by names. For resolved rows, overlapping claims for the same scoped subject and semantic field at the same canonical entity/establishment are collisions, even across monthly/daily grains or differently named aliases. Different semantic fields can join without being treated as competing authority. Adjacent non-overlapping intervals do not collide. A collision removes the single canonical assignment and prevents v1 export; no row or value is merged. Downstream value validation and source-authority review remain required even after identity resolution.

An unresolved row blocks the complete v1 result. Do not disclose its source metadata or use a resolved subset as admitted protected input: unresolved admission needs the separately reviewed quarantine policy from the design.

## Bounds and immutability

- 20,000 rows per request
- 50,000 total selected entity/geography/establishment/alias versions
- 32 semantic fields per row, 32 evidence references per version
- 64 overlapping exact alias candidates per row or postal suggestions
- 100,000 total output segments; later physical rows remain explicit bounded cases rather than disappearing
- 200,000 total evidence references across the selected snapshot
- Bounded IDs/text/date syntax; no unsupported alias kinds, including PIN aliases

Resolution indexes exact aliases and collision keys. Registry construction and returned snapshots detach slices and pointers. Resolution is read-only and concurrent calls on a registry are supported; callers must not concurrently mutate request input slices while passing them to any Go function.

## Future injection, without selecting a provider

A future trusted adapter must, inside the existing current privacy/authorization lease:

1. Authenticate with the existing sealed-principal service and resolve the server-owned batch/source binding.
2. Retrieve an approved selected immutable establishment snapshot, source row descriptors and complete allowed-site set using authoritative ownership and source/registry mandates. Do not decode these from caller identity/alias claims.
3. Validate exact source/batch/snapshot pins and classification of all retained alias, location, entity and review dependencies.
4. Call `ResolveV1` only for its restricted compatibility shape. Verify physical-row coverage against the retained source; convert the returned rows to `CollectionScopeBinding`, binding the exact snapshot/result digest in the classified crosswalk's privacy lineage.
5. Let the existing protected handler independently recheck complete scope and source pins. Hold the current source/registry/grant/privacy lease through any permitted disclosure.

This package cannot implement steps 1–3 or the durable lease. It neither relaxes the v1 one-to-one rule nor adds geography/PIN data to the counts-only projection. Legal roles, per-Act/chapter definitions, exemptions and directed satisfaction/substitution edges remain in the separate design, not this executable component.

## Tests and denominator

Run from `backend/`:

```
GOTOOLCHAIN=local GOCACHE=<operator-local-path> \
go test -race -count=1 ./internal/establishmentscope
```

Exactly 16 top-level author test groups cover the bounded resolver contract; subtests provide individual examples. `testdata/synthetic-resolver-v1.json` is synthetic only. The broader design's 16 proposed acceptance requirements include legal rules and protected privacy behavior that this module does not implement. Do not treat 16 resolver groups as completion of those broader requirements.

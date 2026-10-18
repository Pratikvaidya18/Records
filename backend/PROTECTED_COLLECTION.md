> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Protected synthetic collection-count planning

This optional `NewHandler` route is a synthetic, read-only boundary test. There is
no production identity provider, directory, registry, privacy authority, crosswalk
provider or database configuration in the executable. Existing synthetic guards
remain mandatory. The normal demonstration mux and frontend do not call this route.

## Route and output

`POST /api/batches/{opaque-batch-id}/collection-plan` accepts one strict JSON object:

```
{
  "catalog": {"id":"synthetic-input-catalog","version":"1.0.0"},
  "selected_packs": [{"id":"synthetic-payroll","version":"1.0.0"}],
  "expected_source_revision": 1,
  "expected_batch_revision": 1,
  "expected_validation_version": 1
}
```

The 16 KiB request bound, unknown-field rejection, nested duplicate-key rejection,
current catalog/pack pins, and explicit revision preconditions are independent.
An explicitly unvalidated source may pin validation version zero; it does not
become confirmed. Client, tenant, site, entity, batch, period, actor, policy,
applicability and entitlement claims cannot be supplied in the body or query.
The path batch is only a lookup key. Errors are fixed messages without source data.

Output is a separately typed allowlist: schema/public synthetic catalog pin,
`test_only: true`, false legal/generator/complete-population/known-legal-denominator
flags, and selected canonical `field_id` values with aggregate counts for
confirmed/missing/invalid/unmapped/unverified/cached states. It contains no employee
values or identifiers, record keys, tenant/client/entity/site IDs, period, filenames,
sheet names, physical row references, source hashes, plan hashes, raw findings,
per-register obligations, entitlement counts or whole Batch. The ordinary
synthetic workspace's separate full-obligation display is unchanged; these
selected-field counts make no complete-obligation or whole-workforce claim.

All output is buffered and bounded to 64 KiB before one write inside the current
privacy/authorization lease. `Cache-Control: no-store` and JSON/no-sniff headers
are retained. No repository, private-object, global Store or original-source write
is performed. No renderer is called. The protected handler still has no collection
CSV/download, upload, missing-response, source-evidence or catalog-browsing route.
Existing prepare/review/dataset empty-body rules remain unchanged.

## Trusted dependency contract

`Application.CollectionScopes` is an optional `CollectionScopeResolver`:

```
ResolveCollection(context.Context, access.Principal, ScopeBinding)
    (CollectionScopeBinding, error)
```

Nil denies collection planning without changing the existing preparation routes.
The resolver runs only inside `Application.current`, after sealed-principal
authentication, server `ScopeRegistry.Resolve`, all-site authorization and the
current privacy fence. It receives a detached site list. It selects no identity
provider and cannot mint a principal or grants.

`CollectionScopeBinding` pins tenant, organization, batch, registry scope pin,
source digest/revision and crosswalk version. Its `Rows` must bind **every** physical
source table/row exactly once to canonical entity/site IDs. `CollectionScopeDigest`
provides an order-independent content digest for its required `PrivacyVersionRef`.
The exact crosswalk version must be in the projection's verified dependency closure.
Missing, extra, duplicate, unresolved or out-of-scope rows/sites and mismatched
scope/source pins fail closed. The represented site set must equal the registry's
nonempty complete site set, all of which were authorized. Uploaded establishment
labels never establish those IDs or membership.

This first slice requires a one-to-one correspondence between source establishment
labels and canonical entity/site scopes within the retained batch. Ambiguous aliases,
splitting one label across scopes, unresolved identities and sources the monthly
adapter cannot safely scope are denied rather than silently omitted. It does not
invent employee crosswalks, resolve source conflicts or qualify daily aggregation.

`ScopeBinding.SourceRevision` explicitly selects an immutable `VersionRepository`
version. Its exact snapshot hash, batch ID and organization must match the current
registry binding. This source revision is distinct from `Batch.Revision`,
`Batch.ValidationVersion`, and later repository review commits. Every request pins
all three source/batch/validation values, and any mismatch returns 409.

## Dedicated privacy coverage

`PolicyCurrentFence` additionally recognizes a private operation marker for this
route. A legacy/custom fence that does not establish this proof cannot authorize it.
The marker is never decoded from HTTP and is cleared when the callback ends.

Under the existing `PrivacyLeaseAuthority`:
- Every version in the complete dependency closure must carry the dedicated
  `CollectionPlanningPurpose` (`synthetic_collection_planning`). Preparation-only
  or source-only permission cannot authorize this projection.
- `CollectionProjectionRef(binding)` must be an explicit root whose dependencies
  include the exact source and the resolver's exact crosswalk version.
- Its authoritative classified inventory must contain exactly
  `collection.field_keys` and `collection.status_counts` and include the explicit
  `CollectionProjectionFlow` (`collection_private_http_response`).
- The actual existing privacy evaluator must approve the entire source/crosswalk/
  derivative/egress closure and current evidence. A field name or policy label in
  a request is never permission. Additional historical dependencies remain evaluated.

The injected authority must hold source/scope/crosswalk, inventory, grants/session,
policy/approval/evidence and disclosure current across the callback. Process-local
synthetic test locks prove the callback contract only; distributed production
fencing and real classification remain unwired. No privacy policy is selected or
relaxed by this module.

## Verification scope

Dedicated tests use synthetic registered batches, test-only sealed-principal and
membership adapters, a real `PolicyCurrentFence`/Go privacy evaluator with a
synthetic policy, a locked test lease/repository and a renderer stub. Preserve the
frozen collection and evidence milestones separately. Run only explicit test names;
several unrelated existing application/privacy tests invoke the held renderer.
Independent ordinary functional/authorization review is required after freeze.
Paused artifact/descriptor-corruption regressions are a different work item and
are not run or replaced by these tests.

This route is an injectable development slice, not real-client admission,
production authentication, qualified statutory applicability or an implementation
of protected writes/downloads. Those require separately reviewed contracts.

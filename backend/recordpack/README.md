> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Manifest-first Records pack candidate

17 October 2026. Isolated synthetic Go package. No application route, source writer, renderer, credential, database schema, legal catalogue or production deployment changed. No emails are sent. No PF legal checklist is supplied or implied.

## Implemented boundary

`Service.Assemble` resolves an explicit selection of exact ID/version/SHA-256 pins through an authoritative backend; it never queries a mutable latest-file link. It restricts one tenant/client/entity/site/act/jurisdiction, explicit half-open ISO date periods, optional record-family filters, and PDF/XLSX formats. Each selected artifact must already be successfully processed, synthetic, recipient/purpose-bound and disclosure-policy approved. An invalid or inaccessible selection fails the whole pack without revealing which foreign record existed. Failed/unprocessed items are never silently included.

The package reuses actual `storage.PrivateObjects` and `storage.Scope`. It opens existing private objects read-only, checks exact length and SHA-256, and limits selected payloads to 32 MiB. It does not regenerate, redact, rename or modify source/master bytes. A recipient requiring different fields needs a separately approved immutable derivative produced by the disclosure pipeline, not cosmetic masking during ZIP assembly.

The archive starts with `manifest.json`, followed by sorted deterministic entries. Paths use an ordinal plus SHA-256 and the allowlisted extension; source filenames, identifiers, act labels and object keys never become ZIP paths. Identical filenames and multiple exact versions cannot collide. The manifest lists exact pins/checksums, sizes, scope, period, format and disclosure-policy reference. It excludes private object keys and arbitrary source filenames.

An inspection request separately resolves an authoritative versioned catalogue matching authority, act and jurisdiction. Every requirement binds exact record type, entity, site, period and format. Unqualified/empty/mismatched catalogues, uncovered requested periods, missing period-format combinations and absent required records are explicit unresolved items. `InspectionReady` is only a synthetic catalogue-coverage result; `StatutoryRelease` is always false. It is never evidence of actual statutory adequacy, filing, signing, maintenance/display verification or authority acceptance. Broad month-range aggregation and multi-site combined packs remain unimplemented.

`Service.Propose` records an exact ZIP digest with verified recipient/purpose and a maximum 24-hour expiry using a trusted clock. The proposal store must atomically reject reused IDs and persist that protection across restarts. A proposal is neither permission to send nor an email transport, signed download URL or attachment. Redemption, recipient authentication at delivery, current reauthorization, delivery receipts and email approval/dispatch remain unimplemented.

## Required integration obligations

- `Backend.WithCurrent` must authenticate and hold a real revision/lease fence over complete source, assignment, scope, policy, field disclosure, recipient, transitive dependencies, entitlement and revocation state, including the synchronous byte-disclosure callback or proposal commit. Independent callback rechecks cannot replace this fence.
- `Resolve` and `Catalog` return trusted repository/catalogue facts, never browser-provided processed/qualified flags. Missing or expired authorization must deny protected metadata as well as bytes. `Authorize`, `Entitled` and `Disclosure` are mandatory and fail closed. Permission to read a master does not confer recipient disclosure.
- The backend must qualify final-byte hygiene and ensure every manifest field is permitted to this recipient/purpose. PDF embedded content/ActualText and Excel hidden/cached/relationship content need prior inspection of exact stored bytes. This assembler does not parse or sanitize PDF/XLSX contents.
- Sink completes bounded disclosure under the same fence. Do not retain its bytes for later unguarded disclosure. Production network backpressure/timeouts, coordinated multi-process revocation and independently verified policy/assignment evidence are required.
- `ProposalStore.Reserve` commits a unique, immutable, scope-bound proposal atomically. This candidate has only a synthetic fake store; it provides no durable replay store or live entitlement consumption.
- Selection and packing do not alter original versions or existing Audit reliance pins. Corrections require newly selected exact versions. Commercial suspension, evidence access, retained reliance and legal hold remain policy decisions rather than deleting history.

## References and status

Design follows PRODUCT_FLOW_v2 §§19/Audit reuse and immutable preview/publication boundaries, config-builder/DISCLOSURE_CONTROLS.md, privacy-review/PRIVACY_REQUIREMENTS.md, backend/APPLICATION_SLICE.md and SOURCE_INTEGRITY.md. These are design and integration requirements, not proof of full product completion.

Synthetic tests exercise deterministic manifest-first archives, traversal-like IDs, same-name versions, selection order, exact bytes/hash, mixed tenant/client/site, stale bytes, failed/unprocessed/non-synthetic artifacts, recipient mismatch, revoked access, field/entitlement denial, duplicate pins, invalid formats/periods, missing period/format/requirement, unqualified catalogues, proposal expiry and replay. No real data or external communication is used.

Run from backend:

    TMPDIR=<operator-local-path> GOPATH=<operator-local-path> GOCACHE=<operator-local-path> go test ./recordpack -count=1

Initial compilation with a new /tmp cache failed because /tmp was full. Reusing the available workspace cache and build directory produced PASS. This is environment recovery, not a waived failing test.

## Independent review correction: explicit family coverage

`Request.RecordTypes` is an explicit expected family set as well as a selection restriction. Every requested period × family × format must have an artifact; `requested-record-missing` identifies absent processed evidence. Every requested combination must also have a catalogue requirement; `inspection-record-unqualified` means catalogue coverage is unsupported/unknown, invalidates catalogue qualification and prevents inspection-ready status even if an artifact exists. These are separate from a confirmed legal not-applicable determination. This bounded schema has no qualified non-applicability evidence route, so absence, unsupported scope and excluded records can never be silently converted to not-applicable. A future such route needs explicit qualified evidence rather than an omission. Empty RecordTypes retains catalogue-defined families; it does not claim a global family inventory.

The regression checks missing artifact and catalogue together, each independently, and the fully covered positive control. As-of/cutoff and role-specific denominator snapshots remain separate design gaps; they are not supplied by an archive timestamp.
The requested matrix expresses the user's requested pack coverage, not a finding that the law requires every family/period/format combination. A request gap and a statutory obligation remain distinct.

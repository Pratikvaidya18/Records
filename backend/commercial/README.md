> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Records commercial domain: isolated reference implementation

This package is a non-integrated, in-memory reference implementation. No HTTP handlers, gateway credentials, accounts, live payment calls, deployment, or existing API routes are changed. No approved price list is bundled. Test rates are explicitly fixture-only.

## What is implemented

- Canonical immutable scope binding: tenant, legal organization, manifest hash, one YYYY-MM reporting period, explicit A/B/C/AB/AC/BC/ABC route selection and exact final-resource IDs, jurisdiction, currency, unique location and confirmed employment identities, form/return selections, coverage and terms versions, optional advisory.
- Duplicate identities are rejected. B requires confirmed cross-location identity scope and locations; employee-based prices require a confirmed nonempty employee population. A-only requires neither B/C forms nor employee/location counts; C-only requires its return manifest but no B purchase or artificial headcount. A-only uses only the separately configured assessment amount. Unsupported count-based models are omitted for empty populations; a configured package can cover a qualified nil return. Annual/multi-month scopes are deliberately unsupported rather than silently miscounted. Return strings must be upstream canonical family/registration/period/mode identifiers; their qualification remains an integration gate.
- Versioned, enabled and owner-approved rate catalog with explicit support coverage and validity dates. Unknown jurisdiction, missing rates, unsupported models/policies, invalid counts and arithmetic overflow block quoting. Basic validation is always free and requires no order. The application's safety/error-summary download must stay outside this paywall.
- Package, per-location, per-employee and hybrid alternatives; deterministic cheapest-first comparison, stable ID tie break and itemized advisory charge. Charges are exact integer currency minor units, so multiplication requires no rounding. The only supported amount policy is `all_in_minor_units`: supplied rates must already be final inclusive approved charges. No tax law, exchange conversion, percentage discount, minimum fee or external pricing inference is implemented. Do not use this policy to hide unknown taxes or fees.
- Quotes expire at the earlier of TTL/catalog expiry. Material scope changes require a new quote. Stored snapshots cannot be altered through returned slices. Order amount and currency are taken only from that snapshot, never from a client amount.
- Tenant/organization-bound idempotency keys, verified-event adapter boundary, exact payment amount/currency/account scope checks, replay fingerprinting and monotonic order revision enforcement. Refund is terminal even if delivered before the paid webhook. Verified order-bound refund/cancellation evidence revokes access even when its normalized revision is older than an applied paid event; stale terminal events and paid-then-cancelled conflicts set ReconciliationRequired. Such contradictions are reconciled manually; the package has no reactivation path. Refund takes precedence over cancellation. Cancellation is terminal; failed payments may later be paid by a verified later revision. Partial refunds are unsupported and must be reconciled outside this package before integration.
- Paid state alone cannot deliver a file. Trusted generation must report success and qualification/review, with an immutable artifact hash. Failed generation stays paid and non-delivered; generation can retry on the same order without a new charge. Re-download of that exact artifact/scope is free. Trusted qualified/reviewed same-scope artifact corrections use explicit predecessor matching, preserve lineage and do not rebill; the new version starts non-delivered. A changed manifest or other material correction requires a new quote; material corrections cannot reuse a narrower paid scope.
- Successful delivery is recorded separately after transport. A historical delivered flag is not erased by refund, but refunded orders deny all later downloads.
- Fixture catalogs can create orders only in `NewSandboxStore`; fixture status remains on orders. `NewStore` refuses fixture orders. There is no simulated live payment adapter in the shipped package; the JSON verifier exists only in tests.

## Mandatory release gates

The existing main API has no production authentication. Do not expose any of this domain until server-authenticated tenant/organization principals, authorization, qualified artifacts and review gates exist. A client-supplied Principal or qualification boolean is not security.

Replace the in-memory store with transactional durable storage, unique constraints and persisted quote/event/order snapshots before live charging. Integrate a vetted signature-verifying gateway adapter that validates merchant account, event timestamp and provider payment binding, and normalizes provider events into authoritative monotonic order revisions. Cancellation must describe the complete order, never just an abandoned payment attempt. Terminal evidence is conservatively honored even if an adapter violates its revision contract; this may deny a valid late settlement until reconciliation rather than expose revoked artifacts. Never use client checkout success to grant entitlement. Define reconciliation for late settlement after cancellation, chargebacks, partial refunds, duplicate checkout creation and provider event ambiguity. Idempotency protects the exact key and repeated active identical-scope checkout; overlapping existing final-resource scopes block for reconciliation rather than charge twice.

Owner approval/catalog provenance, legally reviewed terms, currency exponent validation, finance ledger/invoices/receipts/tax treatment, discounts/minimums, advisory fulfillment/cancellation terms, wage-check API authentication/limits/official rate provenance, annual returns and multi-month billing remain unimplemented integration work. Explicit administrator approval fields are configuration inputs, not an approval workflow or legal review.

No claim of production finance, tax, legal, statutory-output or commercial release readiness is made.

## Tests

From `app/backend`:

    GOCACHE=<operator-local-path> go test -race -cover ./commercial
    GOCACHE=<operator-local-path> go vet ./commercial

Tests cover price comparison/itemization, blocked/unknown catalogs, overflow, immutable quote copies, expiry and correction scope, tampered amount/currency, wrong tenant/organization, duplicate and conflicting replay, out-of-order events/refund, generation failure, review gate, cancellation/failure, re-download, fixture-production boundary, idempotency and 1,000 randomized comparison/order-invariance cases.

## Independent final-resource settlement

Resources in Scope are exact route-labelled final units: A assessment report, B published register artifact set, C prepared return package. The catalog base matches the exact non-A bundle (B, C or BC); selected A is separately itemized. Basic validation/error downloads remain outside this commercial package and cannot be charged.

Order creation reserves each declared final unit but consumes none. Verified payment does not consume units. FinalizeResource requires a paid exact scope, qualified accepted immutable artifact hash, completion receipt and idempotency key; it consumes that resource once. Replays cannot add consumption. PDF/XLSX are representations of the same resource, not separate billable units. Failed/unused resources are released; ReserveResource permits retry on the same paid order. ResourceDownload allows successfully completed routes independently while unfinished siblings remain inaccessible. Terminal payment events release unused reservations and deny all resource downloads.

The older RecordGeneration helper is retained only for single-resource internal compatibility; multi-resource routes must use explicit receipt-bearing FinalizeResource. It cannot mark sibling resources delivered. Corrections retain paid units; multi-resource correction workflows need individual-resource lineage support before release. Completion receipts must be supplied by trusted accepted-output workflow, never a client success flag.

This is a usage/entitlement ledger, not a financial invoice or settlement ledger. Upfront money remains an allocation awaiting contracted delivery. Failed resource release does not claim a monetary refund was issued. Route-level monetary allocations/refunds require an adopted allocation policy and durable finance integration. Existing overlapping purchased resources block for reconciliation; automatic prorated upgrades/credits are not implemented.

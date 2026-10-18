> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Source/API staging and optional Wages boundary

17 October 2026. In-process synthetic service evidence only. No provider is connected; no deployment, credentials or external request was performed.

## Implemented seam

`SourceStagingService.Stage` strictly decodes the existing `records.ingestion.v1` envelope, then enters a trusted `SourceStageTransaction.Update`. The transaction resolves an authenticated principal and opaque job to server-owned scope, connector, employee crosswalk and actual-source classification. It must hold current authorization/source fences and atomically CAS the whole SourceStage document. A complete staged document contains original bytes, ingestion state, every source receipt and row provenance, current Batch, blockers and previous candidate versions. Only test memory adapters exist.

`integration.Apply` remains the only pagination/delta/idempotency/revision engine. It produces the existing Table shape. The service copies these into the actual Batch type and runs the shared validator. All mappings remain unapproved; no facts, previews, actual-pay acceptance or legal/output eligibility are manufactured. Every correction resets dependent mappings/acknowledgements/previews while preserving earlier batches and raw receipts. Tombstones retain source evidence and block staging outputs for review. The service isolates one connector stream per API-source batch: combining streams/files requires a separately approved composition transaction; it cannot replace arbitrary existing file batches.

Payroll currency and money_scale are retained when declared in the provider-neutral schema. Missing values remain unknown; the seam never substitutes INR or borrows another source's currency. Schema changes require the ingestion engine's existing reviewed migration boundary.

## Optional Wages contract

`wagebridge.Service.Status` projects existing proposal, approval and prepared-result state through current read authorization. `proposed`, `scenario_approved` and `candidate_prepared` are separate. Even candidate_prepared has actual_payroll=false and statutory_eligible=false. Source/rule/capability freshness is rechecked; a historical prepared result does not demonstrate current adoption. This adds no calculations and uses the existing provider/pipeline contract only.

`AdoptionReceiptContract` describes future receiving-owner evidence, not an accepted receipt endpoint: exact proposal/source hashes, actual revision, scope, effective time, configuration/mapping/rule versions, accepted/rejected/review-needed lines and HR/revalidation evidence. Current source-owner authority, exact-version matching, complete population accounting, prerequisites and revalidation must be enforced within a durable adoption transaction before claiming implementation. The bridge's Apply remains scenario preparation and cannot modify payroll, contracts or invoices. Approved scenarios cannot enter SourceStagingService, whose classification is authoritative registry data.

External actual payroll is independent of Wages. This seam does not require a Wages purchase, proposal or adoption receipt for an accepted external-source route. Wages adoption evidence is required only for a scenario-implementation claim or an explicitly dependent qualified operation. WGI-001 existing identity/rights/direct access, WGI-002 existing-owner schema, WGI-003 receiving-payroll adoption, WGI-004 separate contract/invoice ownership, WGI-005 actual-source distinction and WGI-006 reassessment/history all remain retained requirements; this proof does not claim full integration.

## Deliberately blocked HTTP boundary

The protected `Application` accepts only its existing prepare/review/preview.pdf routes. It rejects source ingestion and Wages operations rather than forwarding them to development client_id namespaces. Neither SourceStageTransaction nor a receiving-owner adoption transaction has a production adapter. The existing VersionRepository commit alone does not prove atomic source receipts + ingestion state + intake/mapping + authoritative registry/read-set fencing. Do not connect these service methods to handlers until that transaction and current source-owner authority, privacy/minimal-field grants, real provider schema/capability/entitlement continuity and restart/concurrency tests exist. The demonstration executable remains unchanged.

UI wording: “HRMS/payroll API: integration not configured; use supported file intake.” “Optional Wages check/restructure: integration not configured; scenario approval is separate from payroll adoption.” Never label a provider-neutral fixture as a live provider.

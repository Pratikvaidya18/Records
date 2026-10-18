> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Direct return assembly candidate

Isolated Go package; no HTTP routes, application wiring, official filing, signatures/OTP, payments, providers, prices, or statutory form claims. No generated register is required. Run from backend:

    GOCACHE=<operator-local-path> go test -race ./returns
    GOCACHE=<operator-local-path> go vet ./returns

## Implemented contract

`Assemble(Request, currentSourceInventory)` accepts validated direct sources or optional exact register snapshots. The caller supplies an explicitly technically reviewed definition, filing interval, exhaustive non-overlapping required source intervals, exact source revisions and content hashes, tenant/organisation/site/registration, currency, extra fields and their schema. Monthly, quarterly, annual and event labels do not invent periods. Required intervals must exactly tile the filing interval. Each required interval has exactly one complete snapshot; upstream domain adapters must reconcile split-source fragments before admission.

Supported row grain is employee/month wage facts, with explicit event date for event requests. Event facts still cannot duplicate employee/month wages. This is deliberately not a general event transaction engine. Wages are signed int64 minor units; zero is present, nil/missing is blocked, overflow is blocked, and currency conversion is unsupported. The only aggregate operator is explicitly defined sum_minor_units. Headcount averages, unique populations, maxima, rates and financial/legal formulas are NOT inferred or silently approximated. Unsupported operators fail closed.

An empty period needs both a nil declaration and evidence reference, plus explicit definition permission. The upstream authorized validation adapter must verify that evidence. No empty upload is interpreted as nil. Entirely nil datasets retain their empty groups rather than inventing populations. Scope and source identity checks are data integrity checks, not authentication. Current inventory must be obtained under current access rights; keys must be tenant-safe source IDs. Revision/hash change or tombstone blocks a new preparation; historical stored packages are not rewritten.

`Store.Prepare` provides in-memory scoped immutable successors and unchanged-input idempotency. It is not durable storage, approval, or a trust boundary. `Store.Get` enforces exact scope equality and returns copied history; caller must perform current access checks and label historical source staleness. Current source changes do not erase historical data. No mutation, automatic approval refresh or amendment submission occurs. Trusted adapters must snapshot request and inventory atomically before calling; caller-owned mutable maps must not be concurrently modified.

Final integration binding: "resourceScopeC binds the filing period and pack." The current package series key includes exact tenant/organisation/site/registration, filing-period ID/start/end, definition ID and pack version. The content hash also pins all sources, rule effective interval/version, template version, technical review reference, extras, aggregates and groups. Quote/entitlement adapters must bind these exact values; no pricing or entitlement is granted here. Calendar deadlines must come only from qualified effective rule configuration; the source workbook's date text is never executed.

## Template-engine hook contract

Consume the exact returned Package.Request and Package.Groups at Package.Hash; do not re-query mutable sources while rendering. Pin renderer asset/dependency hashes and locale in a separate immutable artifact manifest linked to this package hash. Preserve source snapshots, per-row input fields and source hashes for lineage. A qualified adapter must additionally enforce source authorizations, population reconciliation, mapping revisions, independent checker and exact output approval. Recheck current sources/access at every consequential effect. Changes require a new immutable version and affected review. A filed predecessor must never be edited by refresh.

Only `IllustrativeAnnualPayrollReview(year)` is supplied: a synthetic internal annual paid-wages review, NOT a government return. It sums the explicitly supplied paid_wages minor units by contractor over 12 explicit months and requires a preparer note. It makes no average-headcount or gross/net equivalence assumption. Its calendar-year fixture is illustrative, not a legal reporting calendar. `PublishStatutory` always rejects, even if callers alter flags or claim qualification. The package does not accept externally claimed qualified definitions.

## Source trace and unused gaps

Recovered 09 PRD contains independent A/B/C routes, particularly profiles 437/438/440/471 and designed acceptance cases 096–104, 111–112. Full recovered text is inventoried by hash/line count in source_manifest.json; focused implementation does not constitute full-PRD execution or acceptance.

`source_metadata.unqualified.json` preserves ALL supplied RETURNS_MASTER (134 rows) and RETURNS_LOGIC (15 rows) as UNQUALIFIED, non-executable design metadata. Dates, penalties, rates, state variations, form identifiers, authority routes and "HIGH/READY" automation labels are not legally reviewed configuration. In particular the workbook itself contains proposed/draft material; nothing is activated from those assertions.

Unimplemented gaps: authority-reviewed legal sources and temporal applicability; real form binaries/layout/mappings; registration/jurisdiction qualification; daily headcount denominators and populations; attendance, accidents, leave and overtime; accounting surplus/set-on/set-off; vacancies; committee reports; apprentices; cess/payment evidence; opening/closing balance checks; population authority and record-maintenance duty tracking; source coordinates beyond snapshot/fact lineage; original-file storage; production security; durable version storage; artifact rendering; independent maker/checker; statutory/domain single-case ownership; preparation handoff and filing/acknowledgement lifecycle. These need independent reviewed contracts, not fabricated universal logic.

## Verification

Three top-level tests (happy/direct lifecycle; table-driven fail-closed cases; explicit period modes) with subtests cover direct C without B, register-fed equivalence, unchanged retry, immutable successors, exact scope retrieval, missing month, missing versus zero, nil evidence, source tombstones/staleness/tamper, overlapping periods, duplicates, tenant/organisation/site mixing, extras, missing contractor, overflow, unsupported headcount average and publication denial. Focused tests, race detector and vet pass. No main application integration or full repository suite was run for this isolated package.

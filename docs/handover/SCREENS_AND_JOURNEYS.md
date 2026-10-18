# Records Screens and Journeys Handover

Prepared 18 October 2026. This guide separates the desired product experience, the preserved visual prototype and the actual Vue component inventory. It is a source inspection and packaging guide, not a new browser test or production-readiness assessment. No new screenshots, renders, deployments or functional code changes were made for this component of the handover.

## Three different kinds of evidence

1. `PRODUCT_BRD_PRD.md` and `VALIDATION_AND_ACCEPTANCE.md` specify the intended complete product and its acceptance obligations. A requirement is not proof of implementation.
2. `../visual-reference/` contains the previously shared standalone synthetic journey prototype: HTML, CSS, browser-local JavaScript and fixed sample assets. Its root hash routes are intended for visual review. It does not call the Records backend.
3. `../source/frontend/` contains the actual Vue/Quasar source application in the implementation bundle. Component presence proves source exists, not that its API, authorization, legal correctness or end-to-end production behavior has passed acceptance. Read `TECHNICAL_BASELINE.md` and `CODE_GAP_MATRIX.csv` for the broader assessment.

The visual prototype's historical `#evidence` screen describes an earlier frozen application and two earlier output identifiers. It must not supersede the later component inventory below. Its older claim that original routes are included refers to the earlier hosted review, not this reduced visual-reference folder.

## Visual direction and navigation

The prototype uses a ComplyMgmt family direction with dark ink, orange primary actions, cream/white surfaces, Manrope headings and DM Sans body text. The existing family wordmark and fonts are bundled locally. This is a visual reference, not evidence that every family product has the same design or that all brand/font reuse rights have been reviewed. The original provenance document is retained; font-license notices require verification before production redistribution.

Serve `visual-reference/` as a local static folder and open `#landing`. A local HTTP server is preferable to `file://` because selected-ZIP assembly fetches bundled assets. There are no npm dependencies for this prototype. Its four persona selectors are company/group, consultant, Karma managed-service operator and admin/compliance author. Role switching is simulated and is not authentication.

The unchanged prototype contains three links to implementation routes: `/records`, `/myspace/records` and `/records/workspace`. They are deliberately unavailable in this standalone folder because the compiled original frontend and its wrappers were excluded. Use the real frontend's documented development setup to inspect those routes. Do not add an undocumented redirect or pretend the prototype implements them.

## Required frontend engineering and visual acceptance

The intended product should feel coherent with the ComplyMgmt Wages/Audits family and MySpace while serving Records' dense review workflows. Use only supplied and actually inspected references. The preserved Audit-family provenance is evidence for the copied visual assets; this handover does not claim to have inspected every Wages, Audits or MySpace screen. Do not invent an unseen reference or copy another product's commercial terms.

### Visual system and readability

Use subtle orange accents, charcoal/dark-ink text and white or soft neutral surfaces. Primary actions, errors, warnings and approved states must remain distinguishable without relying on color alone. Introduce restrained depth through shadows, elevation, inset borders/bezel treatment and clear surface hierarchy. Avoid a flat, bland presentation and avoid gaudy gradients, oversized decoration or unnecessary motion. The visual hierarchy must help users distinguish source facts, proposed mappings, mandatory blockers, advisory suggestions and approved output versions.

Use configurable design tokens for color, typography, spacing, radii, borders, shadows, elevation, control sizes and motion. Keep tokens shared across landing, workspace, administration and MySpace entry. Customer-facing label configuration must not alter canonical field meaning or legally required output headings. Do not scatter one-off hardcoded styles through feature components.

A normal interface text size around 16 CSS pixels is the proposed starting baseline, with readable line height, meaningful heading hierarchy and user-controlled zoom. Dense data tables may use a carefully tested compact mode, but default text must remain comfortably readable. This is an interface proposal, not a universal font-size rule for statutory printed registers; document output must follow its separately verified format and legibility constraints.

### Responsive and accessible operation

Design and test desktop, iPad/tablet touch, smaller mobile viewports and keyboard-only use. Touch controls need adequate target size and spacing; essential actions cannot depend on hover. Provide visible focus, logical focus order, accessible names, validation announcements, contrast checks and reduced-motion support. Dialogs must restore focus, and sticky headers/footers must not hide active fields or errors. Test browser zoom, portrait/landscape changes, long regional-language labels and on-screen keyboard behavior.

Keep mobile workflows usable without pretending that a wide statutory table can always fit a narrow screen. Offer deliberate horizontal scrolling, column selection, record-detail views and consistent context. Preserve the full underlying data and disclose any collapsed fields. A compact preview must not be confused with the exact printed/PDF format.

### Dense data review

Provide searchable, filterable and sortable tables with clear active filters, counts, drilldowns to source evidence and pagination or appropriately tested virtualization. Selection must have explicit page-versus-all-results scope. Show entity/client, site, reporting period and version context persistently when it prevents mistaken actions. Keep row identifiers and essential comparison columns visible without hiding warnings. Empty, zero, unknown, loading, unavailable and no-matching-results need distinct presentations.

Drilldowns must reveal the source row/column or page evidence, mapping decision and calculation trace described in the validation document. Summary totals must state their filter and population scope. Bulk actions must preserve authorization, selection and per-record error details; one failing record cannot silently disappear from a success count.

### Every control needs an implementation contract

For every actionable control, record its component/route, user intent, required role, API or local-state contract, request and response schema, validation, loading/disabled conditions, success state, error states, retry/cancel behavior and audit consequence. Cover Back, Cancel, Close, refresh, repeated clicks, expired sessions, stale versions, client switching and network loss. A button that only looks functional does not meet product acceptance.

Use server-confirmed job states and genuine completed/total work where available. If total work is unknown, use an honest indeterminate indicator and actual status text. Do not carry the prototype's fixed checkpoints, hardcoded fake progress, simulated success toasts or pretend payment results into the production application. Polling/streaming must stop on completion, cancellation or obsolete context; retries must be idempotent and errors must preserve recoverable work.

### Performance budgets and implementation checks

Adopt measurable frontend budgets before release, tied to named reference devices, network conditions and realistic table sizes. Suggested starting targets for agreement are visible interaction feedback within 100 ms, a warm local navigation response within 300 ms and a useful initial application shell within 2 seconds on the agreed test setup. These are proposed engineering targets, not achieved results, approved service commitments or substitutes for measured end-to-end API/job latency.

Also set and test bundle/asset size, layout stability, p95 filter/drilldown latency, large-table memory, maximum main-thread blocking, image/font loading and export-status responsiveness. Lazy-load heavy review tools where appropriate, paginate/virtualize large datasets with accessible fallbacks, and keep long extraction/rendering work off the UI thread. Include low-bandwidth and reference-iPad tests. Source maps, runtime errors, user-visible failures and performance telemetry must be useful without exposing payroll/identity data.

Frontend completion requires tested contracts and recoverable states, usable responsive layouts and measured performance in addition to visual similarity. Keep the prototype as design evidence and implement behavior in the actual source application.

## Prototype screen inventory

| Journey area | Hash route | What can be reviewed | What is not established |
|---|---|---|---|
| Public entry | `#landing` | Product story and navigation | Approved copy, production domain or actual service |
| Commercial choice | `#pricing` | Editable four-model pricing illustration | Approved pricing, taxes, subscriptions or entitlements |
| Entry | `#onboarding`, `#login` | Persona-oriented entry sequence | Account creation, sign-in or SSO |
| Overview | `#home`, `#queue` | MySpace dashboard, status drilldowns | Live assignments or operational metrics |
| Scope | `#context` | Entity/site, country/state, industry, establishment type, period and per-law government questions | Qualified applicability or complete global coverage |
| Intake | `#upload`, `#discovery` | Existing source, starter and proposed API choices; range confirmation | Real parsing of all required file formats |
| Progress | `#processing` | Failure, partial-source and retry states | Real background processing |
| Meaning | `#mapping` | Client conventions, synonyms, suggestions and manual confirmation | A live AI/mapping service or cross-client isolation |
| QA | `#readiness` | Critical gaps, correction and eligible exception handling | Statutory readiness or a waiver of missing facts |
| Advisory | `#advisory` | Source anomaly specimen and legal-review questions | A purchased expert service or legal opinion |
| Selection | `#forms` | Available/blocked document separation | Qualified statutory catalogue |
| Review/package | `#preview`, `#checkout` | Fixed specimen version, PDF/Excel choice and demo checkout | Dynamic regeneration, payment or filing |
| Retrieval | `#repository` | Act/state/site/period/type filters and selected ZIPs | Full repository, retention controls or real inspection readiness |
| Consultant | `#clients` | Separate demo-client navigation | Server-enforced client permissions |
| Returns | `#directreturn`, `#returns` | Independent return preparation and reminder-stage concepts | Verified deadlines, real reminders or submission |
| Managed service | `#service` | Preparation queue and handoff concept | Real service assignment or authorization |
| Authoring | `#admin` | Source, rule, sandbox, version and approval concept | Integrated production rule execution/publication |
| Evidence | `#evidence` | Historical relationship to source | Complete current implementation inventory |

The downloadable PDF, companion XLSX, anomaly PDF and ZIPs use fixed Demo Entity A / Bengaluru Demo Site 01 / September 2026 data. They were produced for the earlier standalone review, not by the source backend. Changing visible UI selections does not regenerate those files. All limitations and not-for-filing labels must remain attached.

## Actual frontend component inventory

The inspected implementation uses Vue and Quasar through Vite. `src/main.js` mounts `EntryApp.vue`, imports the shared styles and registers Quasar. `package.json` defines development, build, preview and Vitest scripts. These observations do not mean those scripts were rerun for this visual packaging task.

| Source file under `source/frontend/src/` | Observed role in source | Important boundary |
|---|---|---|
| `EntryApp.vue` | Entry navigation for `/records`, `/myspace/records`, `/records/workspace`; root maps to workspace | Sign-in is explicitly unconfigured; MySpace handoff uses fixed synthetic context; URL context does not grant identity or scope |
| `App.vue` | Queue/history and five-stage Run details → Source files → Map fields → Review checks → Preview; integrates the components below | API-dependent development workflow; not the entire target SaaS product |
| `GuidedIntake.vue` | Source layout discovery, sheet/table ranges, physical source review and confirmation | Requires intake/batch APIs and reviewed source boundaries |
| `MappingColumnReview.vue` | Per-column manual mapping and explicit unmapped review controls | Field selection is not proof of legal classification |
| `MappingTemplateControls.vue` | Named client mapping-template load/save/management controls | Requires template APIs, scope and version-conflict handling |
| `MappingSynonymControls.vue` | Reviewed label/synonym suggestions and decisions | Requires synonym APIs; safe scope and privacy still need acceptance evidence |
| `PackInputs.vue` | Pack input selection, missing-only collection requests and synthetic catalogue review | Collection workflow is distinct from authorization to send communications or qualified coverage |
| `SourceEvidenceReview.vue` | Quarantined retained-source review, unresolved gates, paging and physical-column mapping drafts | Quarantined evidence is not automatically trusted canonical data |
| `FormTSourceReadiness.vue` | Synthetic source upload/review, semantic requirements, planned output slots and one source witness | Scoped readiness experiment; does not establish a generalized statutory engine |
| `FormTCompleteSource.vue` | Complete synthetic example, selector review, body/scope requirements and witness inspection | Demonstrates a specific Form T source path; not all India registers or actual-company qualification |
| `FormTSyntheticPreview.vue` | Karnataka Form T synthetic artifact generation/status/review, provenance and acceptance controls | Synthetic/development preview with dedicated API capability; no statutory approval implied |
| `FormTSourceOutputReview.vue` | Source-bound Form T output review, artifact provenance, previews and exact-set acceptance | Scoped September 2026 source-output path; backend capabilities and source freshness matter |
| `RegisterLayoutBuilder.vue` | Layout metadata editing, version conflict handling, synthetic preview and development review request | Register authoring UI is not legal approval or full production renderer governance |
| `registerLayoutSchema.js` | Layout schema/types/languages, draft validation, synthetic samples and preview helpers | Structural validation cannot establish legal template correctness |
| `main.js`, `style.css`, `entry.css` | Application bootstrapping, workspace and entry presentation | They differ from the standalone prototype's plain `app.js`/`style.css` |

The source includes frontend test files for entry routes, intake, mapping, synonyms/templates, collection, source evidence, Form T paths and register layouts, including some live-API-labelled tests. Their filenames indicate intended coverage only. Verify execution results, fixtures, environment and assertions before claiming a test passes or a feature is integrated.

## Major role journeys and gaps to retain

### Company and company group

Target journey: landing → pricing → account/workspace → legal entity and establishment scope → source intake → mapping → canonical facts → applicability/computation → mandatory QA → missing-data collection → client approval → exact output → secure delivery → repository/MySpace/reminders. Groups add multiple entities and sites with different permissions, languages and legal scope. The prototype demonstrates this flow visually; the real frontend provides an API-dependent subset and dedicated development paths. Production billing, identity, complete jurisdiction qualification and complete multi-location authorization must not be inferred.

### Consultant with multiple clients

Target journey: portfolio → authorized client → assigned establishments/period → preparation → evidence request → reviewer/client approval → delivery → inspection history. The prototype has `#clients` and resets synthetic run state on switching. That does not prove tenant isolation, delegated authority, separate client mapping histories or secure cross-client operation. Test those against the backend and storage.

### Contractor at client sites

Target journey: contractor employer → contract/client site → worker assignments → appropriate-government/Act scope → inputs → calculations → site-specific output and audience masking → approval/delivery. The prototype's context includes a contractor establishment option, but there is no distinct complete contractor persona or dedicated contractor-mask implementation demonstrated by this static review. Preserve it as a full product requirement and explicit acceptance gap.

### Karma managed services

Target journey: assigned case queue → source/evidence triage → preparation → exception escalation → client review → exact-version delivery → retained service history. `#service` is a visual queue. Real engagement permissions, operator assignment, approval separation, service billing and audit responsibility need implementation evidence.

### Client approver and auditor

Target journey: secure invitation/access → exact fact and artifact set → visible unresolved issues → authorized decision or rejection → immutable receipt; later retrieve scoped inspection packs. The prototype offers review-step concepts, not a separate authenticated approver or auditor product. Source components include exact-version development review controls, which still require role, identity and policy validation.

### Compliance author and platform administrator

Target journey: source/legal research → applicability and computation rule → template/layout → sandbox cases → independent checker → effective-dated publication → impact analysis → safe rollback. `#admin` visualizes the desired authoring flow; `RegisterLayoutBuilder.vue` and source modules provide development building blocks. Production maker-checker authority, publication and legally verified catalogue coverage remain distinct acceptance questions. Pricing/CMS/label/workflow editors require their own permissions and screen traceability.

## Review scenarios to preserve during implementation

- A first upload, reuse of a mapping and a changed source layout must remain distinct journeys.
- A critical missing attendance fact cannot be acknowledged away; corrected source triggers revalidation.
- Zero, blank and not applicable remain distinct in every screen and output.
- An unknown allowance classification needs policy/legal evidence, not a plausible label mapping.
- Historical-period selection cannot silently reuse a different-period fixture or rule set.
- Source changes invalidate affected approvals and versions; legal qualification remains separate from a clean data check.
- Independent returns, repository selection and optional Excel exports preserve their own scope and provenance.
- Partial processing and retry must not create false completion, duplicate billing or accidental delivery.

## Packaging verification and limitations

The standalone index, JavaScript, CSS and all 11 asset files were copied unchanged. Their SHA-256 values and sizes appear in `visual-reference/COPIED_ASSET_MANIFEST.json`. Internal asset-manifest hashes and both ZIPs' member consistency were checked. Source/HTML/CSS references, spreadsheet cell XML, PDF text and ZIP members were inspected for synthetic scope and obvious sensitive content. The wordmark image was visually inspected. No credentials, private absolute paths or real employee/client records were found in the copied content checks.

This was a limited content and provenance check, not a comprehensive secret-scanning certification, font-license audit, browser test, security test or functional QA run. No new output renders were generated. The preserved fonts lack adjacent license notices in the inspected source; licensing and brand reuse must be verified before production redistribution.

Excluded from the visual folder: source-control history, hosting configuration, duplicate distribution files, old compiled application code and original-route wrappers. The current application source is delivered separately, avoiding a misleading second compiled application inside the design reference.

## Required clickable and recorded handover

WALKTHROUGH ACCEPTANCE IS REQUIRED, IN THIS ORDER
First deliver an accessible complete clickable walkthrough on an authorized review environment. Cover landing/pricing through every company, group/location, consultant, contractor, Karma operator, reviewer, finance and administrator journey. Supply a route/persona/scenario matrix, safe test accounts or an explicitly labelled review-only role selector, reproducible sample files and expected results. Demonstrate every relevant drill-down, mapping override, missing-data loop, statutory/advisory result, approval, real processing progress, exact preview, payment/entitlement simulation or authorized test mode, download, repository/inspection pack, returns reminder and configuration/publishing path. Distinguish implemented, simulated and blocked steps on screen. Provide instructions for opening the review on iPad without depending on a private assistant-only file link; ask before changing hosting visibility or access.

Then record a video walkthrough FROM THAT SAME WORKING BUILD. Provide a playable MP4, an opening build/date identifier, chapter timestamps and a written step-by-step guide mapped to requirement/scenario IDs. Include successful paths and representative missing-data, mapping conflict, denied access, processing failure/retry and correction/reapproval paths. Show the actual generated PDF/Excel/ZIP and reconcile its figures with the displayed source. Do not substitute animated renders, fixed screenshots or fabricated progress for execution. Use verified synthetic/dummy data, hide credentials and avoid unrelated client records. Check MP4 playback and legible text on iPad/mobile. Voiceover is deferred until the product is accepted; use clear on-screen captions meanwhile. A bounded pilot video is a milestone demo, not the final complete-portal walkthrough. Update the final complete walkthrough and video after remaining scope passes its acceptance gates.



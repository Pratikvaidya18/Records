# Records role-based menus and screen specification

Prepared 18 October 2026 · Design and implementation contract · Version 1.0

## 1. Purpose and evidence boundary

This is the proposed complete Records product navigation and screen specification. It is derived from the supplied `SCREENS_AND_JOURNEYS.md` and `PRODUCT_BRD_PRD.md` (R01–R18), not from a new browser test, production deployment or legal review. No business prices, tax treatment, statutory rates, legal deadlines or support claims are invented here.

Three evidence layers must remain visible during implementation:

1. **Proposed product:** the destinations, roles, capabilities and interactions in this specification and `MENU_CONFIG.json`.
2. **Preserved synthetic prototype:** hash routes such as `#landing`, `#mapping` and `#service`. These visualize a journey but use fixed synthetic assets and simulated roles/progress. They do not prove backend behavior. The historical prototype `#evidence` page is not the current implementation inventory.
3. **Reported actual source:** the supplied screen guide identifies Vue/Quasar entry paths `/records`, `/myspace/records`, `/records/workspace` and an API-dependent `App.vue` five-stage workspace: Run details → Source files → Map fields → Review checks → Preview. Entry sign-in is explicitly unconfigured; MySpace uses synthetic context. Component existence is not proof of passing integration, authorization or statutory acceptance.

All nested product routes below are **proposed**, except that the three named entry paths are reported present in source. Proposed screen contents at those paths still require implementation. Source component references mean “reported partial building block,” never “complete screen accepted.” This task did not execute the application or tests. `productionEnabled: false` is deliberately set for every screen in the design-only JSON; an integrator must bind, test and explicitly enable real destinations. This is not a request to disable an existing application.

The old standalone prototype links `/records`, `/myspace/records` and `/records/workspace` are unavailable within its reduced static folder. Do not conceal that boundary with undocumented redirects. Fixed Demo Entity A / Bengaluru Demo Site 01 / September 2026 specimen files do not regenerate when visible selections change and must retain synthetic/not-for-filing labels.

## 2. Navigation model

### Public and signed-in shells

Public header: Records home · Coverage · Pricing · Help · Sign in. Provide a responsive menu without hiding coverage or sign-in behind a persona selector. Onboarding follows authenticated creation/join authority; choosing a persona never grants a role.

Authenticated shell: product switcher/MySpace entry; persistent active client/company/site/period context; workspace-mode-specific left navigation; page title and meaningful breadcrumbs; contextual help; account/session menu. Include only authorized notifications. Navigation labels may be configured, but route IDs and canonical field meanings remain stable.

Use one shared preparation workbench across company, consultant, contractor and Karma contexts. The surrounding shell and permission scope change; field semantics and statutory gates do not. “New register run” and “Prepare a return” are separate primary actions. Returns must not be hidden inside a completed-register workflow.

The run stepper is **Context → Applicability → Sources → Source review → Map fields → Facts/classification → Mandatory checks → Documents → Approval → Processing → Preview → Delivery**. This is the expanded target design, not a claim that the existing five-stage source shell has these routes. Processing is also a durable job detail reachable at any stage; extraction and validation can run before final rendering. Collection and optional advisory are contextual branches; collection answers return through validation. A generated draft may be previewed before approval if visibly labelled; final delivery requires the configured exact-version gates. Artifact-level approval after rendering is supported where policy requires it.

### Context and switching rules

- Model group, legal employer, establishment, physical site, consultant client, contract, service case, billing customer and approver as separate identities.
- For processing, show authorized company/client, site or disclosed multi-site population, period, version and synthetic/draft/final status persistently. Disclose the population behind every total.
- Client/company/site switching resolves unsaved work explicitly, cancels obsolete subscriptions, resets incompatible selection and caches, then retrieves fresh server-authorized context. No late result from the old client may paint the new client's screen.
- Period changes show impacted source/rule/template versions and invalidate or supersede affected approvals. Never simply relabel a fixed fixture or historical output.
- Deep links use opaque resource identifiers where appropriate; the server checks membership, scope and capabilities. URL context is not identity or authorization.
- Back and breadcrumbs preserve filters and position where safe. Cancel means “discard local draft,” “cancel upload,” or “request job cancellation” according to the control; these are never interchangeable.

## 3. Roles and menu visibility

Roles are proposed bundles of separately granted capabilities. One person may have several roles; their menu is the union of eligible destinations, while every operation still checks the exact resource scope. A role label by itself grants nothing. Plan entitlements, menu visibility, legal qualification and authority to act are separate checks.


| Role | Scope and authority boundary |
|---|---|
| Company administrator | Company structure and granted workspace operations; approval and billing are separate grants. |
| Group administrator | Authorized company nodes and group views; no automatic cross-employer merged processing. |
| Company user | Authorized company work; no administrative privilege by default. |
| Location user | Only assigned establishments/sites and periods. |
| Preparer | Intake, mappings, facts and preparation; no automatic independent/client approval. |
| Independent reviewer | Assigned QA decisions; maker-checker separation applies. |
| Client approver | Exact assigned client snapshot decisions within documented authority. |
| Auditor / read only | Scoped documents, evidence and inspection review; export is separately granted. |
| Consultant administrator | Authorized engagements and client assignments; client source scope is separately checked. |
| Consultant preparer | Preparation for assigned clients; no portfolio-wide implied access. |
| Contractor administrator | Own employer and authorized contracts/client sites. |
| Contractor preparer | Assigned contract/site preparation and permitted audience previews. |
| Karma service manager | Authorized engagements, workload and assignments; not client approval by default. |
| Karma operator | Only assigned service cases and granted preparation actions. |
| Compliance author | Draft rules/templates and sandbox work; cannot self-check where separation required. |
| Compliance checker | Independent evidence and regression review; publication separately granted. |
| Release publisher | Authorized tested releases; required checker approval cannot be bypassed. |
| CMS / labels editor | Approved content and cosmetic labels; no legal rule or price authority. |
| Pricing / entitlements editor | Commercial drafts; no legal coverage publication or source access. |
| Finance / billing administrator | Invoices and granted commercial actions; no blanket source access. |
| Platform administrator | Configured platform controls; no implicit tenant payroll or publication access. |
| Privacy administrator | Authorized privacy, retention and hold workflows. |
| Support operator | Explicitly authorized, time-bounded support cases only. |

### Proposed menus by operating model

| Shell | Menus, in order | Context |
|---|---|---|
| Public navigation | **Records**: Records home (PUB01), Coverage matrix (PUB03), Pricing and plan comparison (PUB02), Help and product status (PUB06), Sign in and account recovery (PUB04) | none |
| MySpace | **MySpace**: MySpace Records (HOME01) | authorized memberships |
| Company / group workspace | **Work**: Workspace overview (HOME02), Work queue and history (HOME03), My approvals (HOME04); **Prepare**: Run details and scope (RUN01), Upload or connect source (RUN03), Input templates and synonyms (RUN06), Returns overview (RET01); **Records**: Documents and evidence repository (REP01), Inspection pack builder (REP02), Obligations, reminders and filing evidence (RET03); **Organization**: Companies and group (ORG01), Company profile and history (ORG02), Establishments and locations (ORG03), People and access (ORG04); **Account**: Billing, checkout and invoices (ADM03), Help and product status (PUB06) | group optional; company/site/period required for processing |
| Consultant workspace | **Portfolio**: Consultant client portfolio (CON01), Client engagement and handoffs (CON02); **Work**: Workspace overview (HOME02), Work queue and history (HOME03), My approvals (HOME04); **Prepare**: Run details and scope (RUN01), Upload or connect source (RUN03), Input templates and synonyms (RUN06), Returns overview (RET01); **Records**: Documents and evidence repository (REP01), Inspection pack builder (REP02), Obligations, reminders and filing evidence (RET03); **Client setup**: Companies and group (ORG01), Establishments and locations (ORG03), People and access (ORG04); **Account**: Billing, checkout and invoices (ADM03), Help and product status (PUB06) | client mandatory before scoped source work |
| Contractor workspace | **Contractor sites**: Contractor employers and client sites (CTR01), Worker assignments and audience views (CTR02); **Work**: Workspace overview (HOME02), Work queue and history (HOME03), My approvals (HOME04); **Prepare**: Run details and scope (RUN01), Upload or connect source (RUN03), Input templates and synonyms (RUN06), Returns overview (RET01); **Records**: Documents and evidence repository (REP01), Inspection pack builder (REP02), Obligations, reminders and filing evidence (RET03); **Employer setup**: Company profile and history (ORG02), Establishments and locations (ORG03), People and access (ORG04); **Account**: Billing, checkout and invoices (ADM03), Help and product status (PUB06) | contractor employer plus contract/client site plus period |
| Karma managed operations | **Managed services**: Karma service queue (KAR01), Managed-service case and escalation (KAR02); **Work**: Workspace overview (HOME02), Work queue and history (HOME03), My approvals (HOME04); **Prepare**: Run details and scope (RUN01), Upload or connect source (RUN03), Input templates and synonyms (RUN06), Returns overview (RET01); **Records**: Documents and evidence repository (REP01), Inspection pack builder (REP02), Obligations, reminders and filing evidence (RET03); **Help**: Help and product status (PUB06) | authorized engagement and assigned case |
| Review workspace | **Reviews**: My approvals (HOME04), Review and exact-version approval (RUN12), Exact preview and downloads (RUN14); **History**: Documents and evidence repository (REP01), Help and product status (PUB06) | assigned immutable snapshot |
| Auditor workspace | **Evidence**: Documents and evidence repository (REP01), Inspection pack builder (REP02), Review and exact-version approval (RUN12), Exact preview and downloads (RUN14); **Help**: Help and product status (PUB06) | authorized company/client/site/period |
| Compliance authoring | **Author**: Simple register and layout builder (GOV01), Legal sources and effective-dated rules (GOV02); **Govern**: Sandbox and regression evidence (GOV03), Review, publication and rollback (GOV04), Screen and workflow configuration (GOV05); **Coverage**: Coverage matrix (PUB03) | authorized rule/template scope and environment |
| Administration | **Commercial**: CMS and product labels (ADM01), Pricing and entitlement configuration (ADM02), Billing, checkout and invoices (ADM03); **Platform**: People and access (ORG04), Audit, privacy, retention and support access (ADM04), Processing operations (ADM05), Screen and workflow configuration (GOV05); **Help**: Help and product status (PUB06) | separately granted administration scope |

A menu membership is only a proposed placement. It never overrides `requiredCapabilities` or server authorization. Location users receive the company shell restricted to their assigned site; consultants and Karma operators get no organization/access administration merely by preparing work. Reviewer/auditor access to preview or repository does not automatically include download or delivery. Finance users need not see payroll. Unimplemented destinations must be visibly review-only/unavailable rather than clickable dead ends or simulated live success.

## 4. Shared visual and interaction specification

### Layout and accessibility

Use the supplied ComplyMgmt-family reference: dark ink/charcoal, restrained orange primary actions, cream/white surfaces, subtle borders, shadow/elevation and clear surface hierarchy. Manrope/DM Sans are reference typography only until bundled-font licensing and reuse are verified. Build shared tokens for color, typography, spacing, radii, controls, borders, shadows and motion. Start normal interface text near 16 CSS px; test compact tables independently. Statutory page typography follows its qualified output requirements.

- Desktop: persistent navigation and contextual work area; evidence drawer or split pane with user-adjustable size. Avoid cramped three-column layouts when source data needs width.
- iPad/tablet: collapsible navigation; touch-sized controls; explicit actions instead of hover-only affordances; full-screen evidence/preview when split view becomes unreadable; portrait/landscape tested.
- Mobile: record detail cards or deliberate horizontal table scrolling, column selection and retained context; disclose collapsed fields. Compact previews are not exact printed output.
- Keyboard/accessibility: visible focus; logical order; accessible names; error announcements; non-color status icons/text; tested contrast/zoom; reduced motion; dialog focus restoration. Sticky bars must not cover active fields or errors.

### Dense review tables

Search, filter, sort and paginate or use tested accessible virtualization. Show active filters, returned/total counts and selection scope (“this page” versus “all matching authorized results”). Keep stable row identifiers and key comparison columns visible. Summaries state their scope; bulk actions return per-item success/failure rather than hiding failed records. Offer source drilldown to file/sheet/page/row/column or image region, mapping history and calculation trace. Empty, explicit zero, unknown, unavailable, loading and no matching results are different states.

### Shared status vocabulary

Source: uploaded → scanned/parsed → reviewed → accepted; quarantine and partial failure stay explicit.
Mapping: proposed → manually reviewed → approved for scope; override/excluded/unmapped are separate.
Facts: absent, empty, zero, not applicable, unavailable, withheld, not verified and verified are distinct.
Applicability: applicable, not applicable with evidence, insufficient evidence or unsupported.
Validation: not run, running, passed for disclosed scope, blocked, incomplete or stale.
Approval: requested, rejected, approved for exact snapshot, invalidated or superseded.
Job: queued, running, waiting input, partially failed, retrying, cancellation requested, cancelled, failed or completed.
Artifact: draft/synthetic, approved exact version, superseded, withdrawn or unavailable.
Delivery: prepared, authorized, sending, accepted by provider, failed, expired, revoked or accessed where verifiable. Provider acceptance is not proof of recipient access.
Return: preparation, approval, generation, delivery and filing/completion evidence remain separate states.

### Every control: required implementation contract

`CONTROL_CONTRACT_V1` in the JSON is the common contract. Implementers must bind each specific button/link to a real component and approved operation before enabling it. Symbolic operations and capability names here are proposals; no backend endpoints are asserted.

| Contract part | Required behavior |
|---|---|
| Intent and role | Specific user intent; required capability; tenant/client/company/site/period/resource scope; no role-name-only authorization. |
| Read request | Context, server-authorized filters, sort, page/cursor and requested fields; server returns scope-consistent results/counts and freshness. |
| Mutation request | Context, resource ID, expected version, canonical-field payload, idempotency key for retryable consequential operations; never accept a client assertion of authority. |
| Response | Operation ID, authoritative current resource/version/status, artifacts/results if applicable and audit reference for material actions. |
| Validation | Client feedback plus mandatory server checks; field/row details; no silently discarded failures. |
| Loading/disabled | Immediate acknowledgement; duplicate-click protection; reason for disabled action; no fake progress/success. |
| Success | Render server-confirmed state; invalidate dependent data; focus/announce result; preserve current context. |
| Errors | Safe actionable message, stable code, record/field issues, retryable flag, operation ID and current version on conflict; no sensitive payloads. |
| Recovery | Preserve draft; authenticate then reauthorize; reload on stale version; query uncertain outcome before retry; bounded retries; no duplicate charge/send/artifact. |
| Exit/cancel | Distinguish navigation, local discard and durable job cancellation; explain retained work; stop obsolete poll/stream updates. |
| Audit | Record actor, scope, operation, time, before/after version or change reference, reason/approval where needed; avoid unnecessary sensitive logs. |

Universal conditions: loading, valid empty state, no matching results, unauthenticated, forbidden, unavailable/deleted resource, invalid input, stale version, unsupported scope, rate limited, network loss, partial result, unknown outcome, success and superseded context. Repeated clicks, refresh, Back, Close, client switch and session expiry are acceptance cases for every actionable screen.

## 5. Screen specifications

Each screen below identifies its proposed route, requirements, required read/access capabilities, primary actions and constraints. Mutation permissions appear in the action or contract text; read access never implies edit, approval, payment, export or delivery authority. In the JSON, capability lists are ALL-of for page entry. Public pages have none. Screen-specific states supplement the universal conditions above.


### PUB01 · Records home

- **Proposed route:** `/records`. Requirements: R01, R02. Page access: public.
- **Purpose:** Explain Records and let a visitor choose a supported operating model.
- **Content:** Product story; company/group, consultant, contractor and managed-service entry cards; explicit supported-scope summary; sample-versus-live badge; help and coverage links.
- **Controls:** Explore coverage → PUB03; compare plans → PUB02; sign in → PUB04; view an explicitly labelled synthetic demo.
- **Gates:** Unreleased destinations must say Unavailable with a reason. No compliance guarantee or all-country support implied by country-pack availability.
- **Specific states:** Published content loading, missing approved copy, unavailable demo, offline.
- **Evidence:** Synthetic prototype: `#landing`. Reported source building blocks: `EntryApp.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** Each visible CTA has a destination or an explicit unavailable state; source entry navigation does not imply the proposed landing content exists.

### PUB02 · Pricing and plan comparison

- **Proposed route:** `/records/pricing`. Requirements: R01, R02. Page access: public.
- **Purpose:** Compare configurable commercial offerings against actual verified coverage.
- **Content:** Plan cards and comparison; companies, locations, clients, users and usage; self-service, consultant and managed-service models; advisory option; currency, billing period, taxes, trial, billable-unit rules, cancellation and retained-data access.
- **Controls:** Change plan/billing-period view; inspect usage definition; inspect coverage; select plan → authenticated checkout in ADM03.
- **Gates:** Prices, discounts, terms and currencies come from approved configuration. Missing commercial decisions remain Not configured; no invented prices. Legal coverage is a separate decision from entitlement.
- **Specific states:** No published prices, expired price version, unavailable selected plan, tax estimate pending.
- **Evidence:** Synthetic prototype: `#pricing`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** Changing pricing cannot turn unsupported legal scope into supported; failed-job and corrected-output charging rules are visible before commitment.

### PUB03 · Coverage matrix

- **Proposed route:** `/records/coverage`. Requirements: R01, R03, R09. Page access: public.
- **Purpose:** Let customers inspect country, jurisdiction, instrument, document and period support before use or purchase.
- **Content:** Country/state or territory, instrument/Act, appropriate-government scope, establishment/activity, document, language and effective interval filters; evidence/reviewer summary; separate listed/researching/verified/implemented/tested/published/superseded/withdrawn/blocked badges.
- **Controls:** Filter and inspect coverage details; choose a disclosed supported scope for onboarding; request clarification through help.
- **Gates:** India inventory covers the required Central, 28-state and 8-Union-Territory catalogue as an inventory obligation, not an assertion of completed implementation. No neighboring jurisdiction or generic format substitution.
- **Specific states:** No match, listed but unverified, unsupported historical period, withdrawn format, evidence unavailable.
- **Evidence:** No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A listed format cannot be selected as statutory-ready unless the applicable published and tested version is qualified.

### PUB04 · Sign in and account recovery

- **Proposed route:** `/records/sign-in`. Requirements: R02, R04, R17. Page access: public.
- **Purpose:** Authenticate and resume the intended authorized destination.
- **Content:** Configured identity-provider entry; session/recovery messaging; terms/privacy links where relevant; return destination preserved without accepting scope from URL parameters.
- **Controls:** Sign in; use configured recovery; sign out through authenticated account menu; resume a validated return route.
- **Gates:** The documented source sign-in is explicitly unconfigured. Demo persona switching must be labelled review-only and never represent authentication. SSO/MFA options require actual implementation.
- **Specific states:** Identity unconfigured, invalid/expired session, MFA required, denied membership, safe return-route fallback.
- **Evidence:** Synthetic prototype: `#login`. Reported source building blocks: `EntryApp.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** An unauthenticated deep link cannot access a run; a forged client/site URL never grants access.

### PUB05 · Workspace onboarding

- **Proposed route:** `/records/onboarding`. Requirements: R01, R02, R03, R04. Page access: workspace.create.
- **Purpose:** Create or join the correct operating relationship before data intake.
- **Content:** Operating-model choice; customer/billing owner, employer, controller/data owner, operator and approver roles; group/entity/site basics; invitation or approved membership; entitlement and coverage summary.
- **Controls:** Create authorized workspace; accept a valid invitation; save and resume onboarding; proceed to ORG01 and RUN01.
- **Gates:** Billing ownership is not universal authority. Terms and requested permissions require the relevant approved flow. Do not activate unsupported scope merely to complete a wizard.
- **Specific states:** Duplicate organization candidate, incomplete required facts, expired invitation, pending membership, insufficient coverage.
- **Evidence:** Synthetic prototype: `#onboarding`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A contractor client site is not silently created as the contractor employer; an invited reviewer receives only the intended scope.

### PUB06 · Help and product status

- **Proposed route:** `/records/help`. Requirements: R02, R18. Page access: public.
- **Purpose:** Provide a working escape route when a journey is blocked.
- **Content:** Contextual guidance; verified support destinations; supported formats/limits; service status; demo limitations; accessible troubleshooting.
- **Controls:** Open relevant guidance; copy a safe diagnostic reference; contact a configured support path with explicit user action.
- **Gates:** No automatic disclosure of source payroll, identity data or credentials in diagnostics. Help is not a legal opinion.
- **Specific states:** Support unavailable, status data stale, connection lost.
- **Evidence:** No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** An error screen offers a useful diagnostic ID and recovery route without exposing another client or sensitive payload.

### HOME01 · MySpace Records

- **Proposed route:** `/myspace/records`. Requirements: R04, R15. Page access: workspace.read.
- **Purpose:** Bring personal assignments and authorized shared Records items into MySpace.
- **Content:** Assigned reviews, recently used workspaces, saved views, records requiring action; personal versus shared ownership badges; active organization/client context.
- **Controls:** Open authorized item; resume run; manage own saved view; enter workspace overview.
- **Gates:** The existing handoff is fixed synthetic context. Server identity and membership must replace URL-only trust. MySpace visibility does not imply ownership or permission to share.
- **Specific states:** No assignments, no Records access, stale shortcut, deleted/inaccessible item, synthetic handoff.
- **Evidence:** Synthetic prototype: `#home`. Reported source building blocks: `EntryApp.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** Two users with different site scopes receive different server-filtered MySpace results; revoked access removes data from cached views.

### HOME02 · Workspace overview

- **Proposed route:** `/records/workspace`. Requirements: R03, R04, R15, R18. Page access: workspace.read.
- **Purpose:** Answer what needs attention for the active authorized workspace.
- **Content:** Scope breadcrumb; due obligations only where verified; runs by action-needed state; approvals; missing evidence; latest delivered outputs; coverage and subscription notices kept distinct.
- **Controls:** New register run → RUN01; prepare a return → RET02; open task; filter company/site/period.
- **Gates:** Counts use the current authorized population and state definition. No fixture-based operational metrics in live mode.
- **Specific states:** New workspace, no matching work, partial metric failure, stale refresh, restricted scope.
- **Evidence:** Synthetic prototype: `#home`. Reported source building blocks: `App.vue`, `EntryApp.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** Every summary count opens the same filtered population and the active context remains visible.

### HOME03 · Work queue and history

- **Proposed route:** `/records/workspace/queue`. Requirements: R04, R11, R18. Page access: run.read.
- **Purpose:** Find, resume and recover work without mistaking draft, processing and delivered states.
- **Content:** Runs/cases; assignee; entity/client/site/period; status; age; source completeness; warning/blocker counts; version; durable job reference.
- **Controls:** Filter/sort/search; inspect run; resume allowed step; retry authorized recoverable operation; cancel a cancellable job.
- **Gates:** Per-record authorization and idempotency apply to bulk actions. Selection explicitly says this page or all matching results.
- **Specific states:** Queued, blocked, processing, partial failure, cancellation requested, cancelled, completed, superseded.
- **Evidence:** Synthetic prototype: `#queue`. Reported source building blocks: `App.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** Retrying one failed render does not reprocess already successful artifacts or charge a second time.

### HOME04 · My approvals

- **Proposed route:** `/records/workspace/approvals`. Requirements: R04, R12. Page access: approval.read.
- **Purpose:** Give reviewers and client approvers a narrow, version-specific inbox.
- **Content:** Assigned snapshot; preparer; due date if configured; change summary; blocking issues; requested decision; authority scope.
- **Controls:** Open exact snapshot → RUN12; approve eligible set; reject with reason; return to preparer.
- **Gates:** No self-approval where maker-checker applies. Client approval, internal QA acceptance and legal qualification remain separate records.
- **Specific states:** Unassigned, awaiting evidence, invalidated/superseded, already decided, permission revoked.
- **Evidence:** Reported source building blocks: `FormTSourceOutputReview.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** An approval from an old browser tab is rejected after a material input or template change.

### ORG01 · Companies and group

- **Proposed route:** `/records/workspace/organizations`. Requirements: R03, R04. Page access: organization.read.
- **Purpose:** Manage legal entities and group relationships without merging their legal identities.
- **Content:** Group → company → establishment/site tree; permissions by node; legal and billing identifiers kept distinct; historical memberships.
- **Controls:** Inspect organization; create/edit with organization.write; choose active company; open sites; view scoped access.
- **Gates:** A group filter may aggregate authorized work but cannot merge facts, approvals or statutory outputs across employers.
- **Specific states:** No entities, limited node visibility, duplicate candidate, changed group relationship.
- **Evidence:** Synthetic prototype: `#context`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A group reviewer sees only authorized companies and every output retains its employer identity.

### ORG02 · Company profile and history

- **Proposed route:** `/records/workspace/organizations/:organizationId`. Requirements: R03, R07. Page access: organization.read.
- **Purpose:** Maintain effective-dated employer and activity facts.
- **Content:** Legal name/identifiers; country; addresses; industry/activity; controller/operator responsibilities; effective dates; evidence and change history.
- **Controls:** Edit authorized draft; attach supporting evidence; compare history; request review; view impacted runs.
- **Gates:** Historical approved snapshots remain unchanged. Company edits do not automatically resolve legal applicability.
- **Specific states:** Unverified identity fact, conflicting evidence, future-dated change, version conflict.
- **Evidence:** Synthetic prototype: `#context`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A backdated employer change creates a new fact version and identifies affected periods without overwriting approved outputs.

### ORG03 · Establishments and locations

- **Proposed route:** `/records/workspace/locations`. Requirements: R03, R04, R09. Page access: location.read.
- **Purpose:** Maintain site-level context, languages, activity and workforce facts.
- **Content:** Company/establishment/client-site relationships; country/state/postal geography; address history; establishment type; workforce/activity evidence; allowed locations.
- **Controls:** Add/edit site with location.write; inspect evidence; choose site and period; open applicability decisions.
- **Gates:** PIN/postal code and industry are inputs, not universal legal classifiers. Geography combinations are validated.
- **Specific states:** Invalid geography, missing workforce evidence, inactive site, transfer/history boundary.
- **Evidence:** Synthetic prototype: `#context`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** Two sites under one employer may show different Act-specific government and language requirements.

### ORG04 · People and access

- **Proposed route:** `/records/workspace/access`. Requirements: R04, R17. Page access: access.manage.
- **Purpose:** Assign bounded permissions and review operational relationships.
- **Content:** Users/invitations; role bundles; granular capabilities; client/company/site scope; expiry; reviewer separation; support access reason and audit.
- **Controls:** Invite or change access after authorized confirmation; revoke scope; inspect effective permissions and audit history.
- **Gates:** Server authorization is mandatory; hiding menus is insufficient. Commercial/admin roles do not imply source access, approval or rule publication.
- **Specific states:** Pending/expired invite, last required owner, conflicting approval roles, revoked membership.
- **Evidence:** No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** Negative API and deep-link tests deny access after scope revocation even when a menu is cached.

### RUN01 · Run details and scope

- **Proposed route:** `/records/workspace/runs/:runId/context`. Requirements: R03, R04, R07, R09. Page access: run.read.
- **Purpose:** Create an unmistakable legal entity, site and reporting-period scope.
- **Content:** Run type register/return/client/hybrid; country, company, establishment/site, period, worker population and language; source versus legal qualification status.
- **Controls:** Create/edit with run.write; save draft; change scope with impact preview; continue to applicability.
- **Gates:** Changing entity/client clears incompatible selection and asks about unsaved work. Historical periods must use their own facts and rules.
- **Specific states:** Incomplete scope, unsupported combination, stale run, cross-period source conflict.
- **Evidence:** Synthetic prototype: `#context`. Reported source building blocks: `App.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** Changing September to another month does not keep a September fixture or previous approval under the new label.

### RUN02 · Applicability by Act

- **Proposed route:** `/records/workspace/runs/:runId/applicability`. Requirements: R01, R03, R08, R09. Page access: run.read, applicability.read.
- **Purpose:** Resolve each relevant instrument against jurisdiction, government, facts and period before final output selection.
- **Content:** One decision per Act/instrument and jurisdiction/period segment; appropriate government questions; thresholds/exemptions evidence; applicable/not applicable with evidence/insufficient evidence/unsupported; effective rule and legal source.
- **Controls:** Answer evidence questions with applicability.write; inspect decision trace; escalate unknown classification; re-evaluate after approved facts change.
- **Gates:** No one global government toggle. AI, postal code, purchased pack and company policy cannot independently establish applicability. Unsupported decisions block statutory-ready final generation.
- **Specific states:** Unresolved government, crossing effective intervals, unknown threshold population, withdrawn rule, conflicting evidence.
- **Evidence:** Synthetic prototype: `#context`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A site can have different appropriate governments per Act; one unsupported instrument blocks only the affected output set, with scope disclosed.

### RUN03 · Upload or connect source

- **Proposed route:** `/records/workspace/runs/:runId/sources`. Requirements: R05, R07. Page access: source.read.
- **Purpose:** Collect originals or use an approved template/API without losing evidence.
- **Content:** Three entry choices: upload existing files, download/fill scoped starter template, authorized API import; supported CSV/XLSX/XLS/DOCX/HTML/PDF/image/handwriting capability matrix; limits; file list; checksums; expected period/population.
- **Controls:** Upload with source.write; remove eligible draft input; choose starter version; configure authorized import; resume interrupted upload.
- **Gates:** Actual parser limitations remain visible. No macro/script execution. API connection or permissions are separate from read-only template use.
- **Specific states:** Unsupported format, encrypted file, size/page limit, suspicious upload, duplicate, incomplete upload, unsupported OCR.
- **Evidence:** Synthetic prototype: `#upload`. Reported source building blocks: `App.vue`, `GuidedIntake.vue`, `PackInputs.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** An accepted upload is not marked parsed; mixed supported/unsupported files show individual outcomes and retained originals.

### RUN04 · Source discovery and evidence

- **Proposed route:** `/records/workspace/runs/:runId/source-review`. Requirements: R05, R07, R11. Page access: source.read.
- **Purpose:** Confirm physical boundaries and extraction quality before trusting canonical data.
- **Content:** File/sheet/table/page tree; chosen ranges; repeated headers; original preview; parsed totals; record reconciliation; OCR boxes and confidence; source row/column/page identifiers; quarantine state.
- **Controls:** Confirm ranges with source.review; correct extraction; exclude with reason; drill to source witness; retry failed parse only.
- **Gates:** Low-confidence material values need review. Quarantined retained evidence is not automatically trusted. Range changes invalidate dependent mappings/facts.
- **Specific states:** No table, multiple candidate tables, merged header, partial sheet parse, low-confidence digit, unreadable page, totals mismatch.
- **Evidence:** Synthetic prototype: `#discovery`. Reported source building blocks: `GuidedIntake.vue`, `SourceEvidenceReview.vue`, `FormTCompleteSource.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** Expected and parsed file/table/record counts reconcile, and a source-cell drilldown returns the exact retained evidence.

### RUN05 · Map fields and review overrides

- **Proposed route:** `/records/workspace/runs/:runId/mapping`. Requirements: R06, R07, R08. Page access: mapping.read.
- **Purpose:** Apply approved client conventions first and make every manual or AI-assisted mapping reviewable.
- **Content:** Columns with source examples, canonical target, transform/unit, suggested origin, confidence, scope and status; precedence approved template → prior scoped mapping → approved synonym → AI proposal → manual resolution; explicit unmapped/excluded lists.
- **Controls:** Accept or reject suggestion; manually select field/transform; override with reason; exclude with reason; compare layout change; save scoped mapping draft with mapping.write.
- **Gates:** AI cannot silently commit mapping or infer legal allowance treatment. Manual overrides preserve author, prior value, reason and approval where required. Zero, empty, absent and not applicable stay distinct.
- **Specific states:** Ambiguous synonym, duplicate target, unknown field, changed input layout, conflicting override, unsupported transform, unsaved draft.
- **Evidence:** Synthetic prototype: `#mapping`. Reported source building blocks: `MappingColumnReview.vue`, `MappingSynonymControls.vue`, `MappingTemplateControls.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** A manual override survives draft save, shows its provenance, triggers dependent revalidation, and never leaks into another client.

### RUN06 · Input templates and synonyms

- **Proposed route:** `/records/workspace/input-templates`. Requirements: R06, R16. Page access: mapping.read.
- **Purpose:** Maintain reusable, scoped and effective-dated mappings without cross-client learning by accident.
- **Content:** Client/source family/site/period scope; named template versions; approved/pending synonyms; change diff; impacted uses; owner and reviewer; input-layout fingerprint.
- **Controls:** Create/load template with mapping.write; propose synonym; approve within assigned authority; preview broader scope impact; supersede rather than mutate approved version.
- **Gates:** Expanded reuse needs explicit approval. Labels are not legal classifications. Client-private definitions stay isolated unless separately authorized for shared publication.
- **Specific states:** No match, outdated template, concurrent edit, changed layout, forbidden broader scope, historical version.
- **Evidence:** Synthetic prototype: `#mapping`. Reported source building blocks: `MappingTemplateControls.vue`, `MappingSynonymControls.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** Loading a reused template against a changed workbook surfaces differences instead of silently accepting all mappings.

### RUN07 · Facts and component classification

- **Proposed route:** `/records/workspace/runs/:runId/facts`. Requirements: R07, R08, R09. Page access: fact.read.
- **Purpose:** Review canonical facts and legally relevant classification evidence.
- **Content:** Worker/employment/site histories; attendance/leave/payments; remuneration component purpose and policy; per-computation inclusion/exclusion/unknown; source precedence; effective dates; calculation operands, formula/rate/rounding trace.
- **Controls:** Inspect fact/source; propose correction with fact.write; resolve conflicting sources; attach policy evidence; request classification review.
- **Gates:** No missing-to-zero coercion; no invented payment events. A generic allowance label cannot set all statutory treatments. Approved policy cannot override mandatory law.
- **Specific states:** Absent/empty/zero/not applicable/unavailable/withheld/not verified; contradictory source; unresolved policy classification.
- **Evidence:** Reported source building blocks: `SourceEvidenceReview.vue`, `FormTSourceReadiness.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** An unknown allowance classification remains blocked for the affected calculation even when all arithmetic inputs are numeric.

### RUN08 · Mandatory checks and anomaly report

- **Proposed route:** `/records/workspace/runs/:runId/validation`. Requirements: R09, R10, R11. Page access: validation.read.
- **Purpose:** Expose non-optional readiness checks and actionable row-level failures.
- **Content:** Statutory, technical, logical, arithmetic, data quality, privacy/security and workflow tabs; severity and blocker/warning distinction; affected outputs; expected/actual; source and calculation evidence; owner; version.
- **Controls:** Run/re-run checks with validation.run; filter findings; correct source/mapping/facts through original step; request missing data; export scoped anomaly report; acknowledge only eligible warnings.
- **Gates:** Mandatory checks remain available without advisory purchase. Non-waivable fact, calculation, privacy and legal-coverage blockers cannot be commercially overridden.
- **Specific states:** Not run, running, passed for disclosed scope, blocked, incomplete, stale after edit, check service failed.
- **Evidence:** Synthetic prototype: `#readiness`. Reported source building blocks: `App.vue`, `FormTSourceReadiness.vue`, `FormTCompleteSource.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** A missing attendance fact remains a blocker after warning acknowledgement; corrected evidence reruns affected checks.

### RUN09 · Missing information requests

- **Proposed route:** `/records/workspace/runs/:runId/requests`. Requirements: R04, R11, R14. Page access: collection.read.
- **Purpose:** Turn gaps into precise, permissioned and traceable collection work.
- **Content:** Requested field/document; entity/site/period/population; reason and source gap; verified recipient; due date/time zone; prepared/authorized/sent/answered/validated/resolved lifecycle; secure-response scope.
- **Controls:** Prepare request with collection.write; preview sensitive fields and recipients; authorize/send with collection.send; ingest response; validate; resolve; send only authorized reminders.
- **Gates:** Preparing is not sending. Avoid duplicate requests and unnecessary employee disclosure. Response arrival is not validation or resolution.
- **Specific states:** No verified recipient, send failure, partial response, expired link, overdue, duplicate candidate, invalid response.
- **Evidence:** Synthetic prototype: `#readiness`. Reported source building blocks: `PackInputs.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** One missing-only request includes no unrelated source records, and a failed send stays visible without duplicate retries.

### RUN10 · Optional advisory

- **Proposed route:** `/records/workspace/runs/:runId/advisory`. Requirements: R02, R10. Page access: advisory.read.
- **Purpose:** Offer deeper scoped explanation or expert remediation while preserving core checks.
- **Content:** Sourced advisory findings; scope and assumptions; expert-review status; remediation suggestions; optional service price/entitlement when configured; mandatory issue links.
- **Controls:** Read available advisory; request an authorized review; inspect purchase terms through billing; adopt a proposed remediation only through the governed correction process.
- **Gates:** No advisory purchase converts unsupported scope to qualified or bypasses a blocker. Do not imply legal certification or expert review that has not occurred.
- **Specific states:** Unpurchased, not offered for scope, queued expert review, evidence needed, available, superseded.
- **Evidence:** Synthetic prototype: `#advisory`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A user without advisory can still see and resolve every mandatory calculation and missing-data blocker.

### RUN11 · Choose registers and formats

- **Proposed route:** `/records/workspace/runs/:runId/documents`. Requirements: R01, R09, R13. Page access: output.read.
- **Purpose:** Select a precise and disclosed output set.
- **Content:** Available and blocked documents separated; instrument/jurisdiction/period; statutory/client/hybrid type; language; published template version; reason for required/optional/unsupported status; input completeness.
- **Controls:** Select eligible outputs; inspect template and blockers; choose permitted language; preview client-format difference; continue to exact-set review.
- **Gates:** Legal requirements determine language/format. Client edits cannot silently mutate statutory form. Mixed eligible/blocked selection is explicit, with no silent omission.
- **Specific states:** No qualified format, required translation unavailable, effective-date boundary, missing input, unavailable entitlement.
- **Evidence:** Synthetic prototype: `#forms`. Reported source building blocks: `PackInputs.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** A client-modified statutory layout becomes a clearly labelled client/hybrid variant and never retains a false statutory-ready label.

### RUN12 · Review and exact-version approval

- **Proposed route:** `/records/workspace/runs/:runId/approval`. Requirements: R04, R12. Page access: approval.read.
- **Purpose:** Obtain the required independent and client decisions on one immutable input-and-output snapshot.
- **Content:** Fact/source/mapping/rule/template/language hashes or versions; final output selection; applicability; check evidence; unresolved eligible warnings; change diff; actor authority; comments and approval receipt.
- **Controls:** Request review with approval.request; review/approve/reject using explicitly assigned capabilities; return for correction; inspect previous decisions.
- **Gates:** Approval targets exact scope/version. Material edits invalidate or supersede decisions. Client approval does not authorize filing or establish legal sufficiency. Required maker and checker differ.
- **Specific states:** Awaiting preparer/reviewer/client, blocked, stale snapshot, rejected, approved, invalidated, superseded.
- **Evidence:** Synthetic prototype: `#preview`. Reported source building blocks: `FormTSyntheticPreview.vue`, `FormTSourceOutputReview.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** Changing source, rule, layout or output language after approval forces revalidation and a fresh relevant decision.

### RUN13 · Processing and recovery

- **Proposed route:** `/records/workspace/runs/:runId/processing`. Requirements: R05, R09, R13, R14, R18. Page access: job.read.
- **Purpose:** Show genuine server-confirmed work, partial outcomes and recoverable failure.
- **Content:** Stage timeline extraction/mapping/computation/validation/rendering/package/delivery; job ID; completed/total with unit when measurable; heartbeat; per-artifact result; attempt and last failure; source and snapshot version.
- **Controls:** Observe stream/poll updates; open a completed artifact; retry eligible failed stage with job.retry; request supported cancellation; leave and resume the same durable job.
- **Gates:** Only show numeric percent when numerator and denominator are genuine and stable for the stated stage. Unknown totals use indeterminate status. Stage 100% is not workflow approval, delivery or filing.
- **Specific states:** Queued, starting, running determinate/indeterminate, waiting input, partial failure, retrying, cancellation requested, cancelled, failed, completed.
- **Evidence:** Synthetic prototype: `#processing`. Reported source building blocks: `App.vue`, `FormTSyntheticPreview.vue`, `FormTSourceOutputReview.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** At 37 of 50 rendered documents show 74% for rendering; an unknown parsing total shows no percentage. Polling stops on terminal or obsolete context.

### RUN14 · Exact preview and downloads

- **Proposed route:** `/records/workspace/runs/:runId/preview`. Requirements: R12, R13, R14. Page access: output.read.
- **Purpose:** Inspect the actual final artifact and obtain permitted formats from the same approved snapshot.
- **Content:** Exact generated PDF viewer; page count; statutory/client/hybrid and draft/final badge; scope/version; PDF/Excel suitability; text/language checks; manifest; cell/source/calculation provenance.
- **Controls:** Page/zoom/search PDF; compare source evidence; download PDF; download suitable Excel; select permitted artifacts for ZIP with output.download; return to correction with impact warning.
- **Gates:** Compact table preview is not the printed artifact. Excel is not automatically an official-format substitute. Only coherent snapshot artifacts enter one package; filenames/manifest identify versions.
- **Specific states:** Generating, unavailable artifact, render failure, stale preview, withdrawn template, restricted download, partial package, checksum mismatch.
- **Evidence:** Synthetic prototype: `#preview`, `#checkout`. Reported source building blocks: `FormTSyntheticPreview.vue`, `FormTSourceOutputReview.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** The viewed PDF and downloaded PDF have the same artifact identity/checksum; Excel/ZIP agree on scope, totals and selected versions.

### RUN15 · Secure delivery and receipts

- **Proposed route:** `/records/workspace/runs/:runId/delivery`. Requirements: R04, R14, R15. Page access: delivery.read.
- **Purpose:** Share a verified exact artifact set with approved recipients and track outcome.
- **Content:** Recipient identity/access verification; artifact/manifest version; secure-email/access-link option; expiry; revocation; audience masking; preview of message and disclosure; delivery/access audit.
- **Controls:** Prepare delivery; approve/send with delivery.send; retry unchanged failed delivery idempotently; revoke eligible link with delivery.revoke; inspect receipt.
- **Gates:** Export permission is not permission to email. Email uses approved secure access or encrypted-attachment policy; avoid uncontrolled public bearer links. Recipient or content expansion needs new approval. Delivery is not filing.
- **Specific states:** Prepared, awaiting authorization, recipient invalid, access denied, sending, provider accepted, failed, expired, revoked, accessed where verifiable.
- **Evidence:** Synthetic prototype: `#checkout`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A failed delivery preserves exact recipients/artifacts and does not broaden access, duplicate billing or mark a return filed.

### RET01 · Returns overview

- **Proposed route:** `/records/workspace/returns`. Requirements: R09, R13, R15. Page access: return.read.
- **Purpose:** Keep return preparation directly accessible without requiring a register run.
- **Content:** Authorized obligations by entity/site/Act/jurisdiction/period; qualified form; verified deadline/time zone and evidence; preparation/review/delivery/filing-evidence states.
- **Controls:** New standalone return → RET02; inspect evidence; filter period/site; view configured reminders → RET03.
- **Gates:** Returns may reuse approved facts when appropriate but must not require generating a register first. No guessed deadlines or automatic filed status.
- **Specific states:** No obligations known, unverified deadline, unsupported return, due, draft, ready, delivered, filing evidence awaiting verification.
- **Evidence:** Synthetic prototype: `#returns`, `#directreturn`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A user can start a qualified return directly from the workspace without an existing register run.

### RET02 · Standalone return workbench

- **Proposed route:** `/records/workspace/returns/:returnId`. Requirements: R05, R07, R09, R10, R12, R13, R14. Page access: return.read.
- **Purpose:** Prepare, check, approve and export one return with its own scope and evidence.
- **Content:** Return-specific fields, period and Act applicability; own sources or eligible reusable facts; mandatory checks; exact version and preview; approval and export controls.
- **Controls:** Import sources or reusable facts with return.write; map/review through shared components; validate; request approval; generate and deliver eligible output.
- **Gates:** Reused facts retain provenance/freshness checks. Return-specific mandatory inputs and formats remain independent. Filing requires a separate explicitly supported authorized flow.
- **Specific states:** Incomplete fields, stale reused facts, unsupported format, invalidated approval, generated/delivered with filing status separate.
- **Evidence:** Synthetic prototype: `#directreturn`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A return requiring extra information remains blocked even when a related register is approved.

### RET03 · Obligations, reminders and filing evidence

- **Proposed route:** `/records/workspace/returns/reminders`. Requirements: R09, R11, R14, R15. Page access: obligation.read.
- **Purpose:** Track verified obligations and authorized reminders without overstating completion.
- **Content:** Deadline source and rule version; legal period; time zone; reminder recipients and authorization; due/completed/unknown status; submission receipt or other accepted completion evidence; amendments.
- **Controls:** Configure permitted reminder with obligation.manage; verify completion evidence; pause/supersede affected reminder after a verified change; inspect history.
- **Gates:** Unknown deadlines show Needs verification. Download/email does not prove filing. Reminder sending follows granted recipient/content authorization.
- **Specific states:** Unverified due date, scheduled, overdue, paused pending amendment, completion evidence rejected, completed with evidence.
- **Evidence:** Synthetic prototype: `#returns`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A deadline amendment updates affected reminders with an audit trail and never quietly rewrites past completion evidence.

### REP01 · Documents and evidence repository

- **Proposed route:** `/records/workspace/repository`. Requirements: R04, R14, R15. Page access: repository.read.
- **Purpose:** Retrieve authorized source, approved and superseded artifacts with complete context.
- **Content:** Filters company/client/site/Act/jurisdiction/period/document/status/version/language; originals; fact snapshots; approvals; delivery evidence; retention/hold badges; precise selection count.
- **Controls:** Inspect artifact; download permitted versions; select exact versions for ZIP; build inspection pack → REP02; save view with explicit private/shared ownership.
- **Gates:** Default latest view must disclose hidden superseded versions and allow history. All-results selection is permission-filtered; retention restrictions are visible.
- **Specific states:** Empty repository, no matches, retained but restricted, held, missing artifact, superseded output, expired permission.
- **Evidence:** Synthetic prototype: `#repository`. Reported source building blocks: `App.vue`; integration/authorization/completeness unverified.
- **Acceptance scenario:** A saved group-wide view does not expose a site that the current user cannot access, and ZIP content exactly matches its manifest.

### REP02 · Inspection pack builder

- **Proposed route:** `/records/workspace/inspection-packs/:packId`. Requirements: R04, R12, R14, R15. Page access: inspection.read.
- **Purpose:** Assemble a reviewable scoped evidence package with visible gaps.
- **Content:** Company/site/Act/period audience; exact document versions; sources/approvals permitted for audience; missing documents; unresolved exceptions; manifest and readiness statement; confidentiality/masking.
- **Controls:** Create draft with inspection.write; select versions; preview included/excluded items and gaps; generate pack; download/share through granted delivery flow.
- **Gates:** A pack is not called complete or inspection-ready when required evidence is absent. A masked convenience view cannot masquerade as the unaltered statutory output.
- **Specific states:** Incomplete scope, mixed-period versions, unavailable source, prohibited audience, unresolved exception, ready for disclosed scope.
- **Evidence:** Synthetic prototype: `#repository`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** The manifest discloses one deliberately missing document and the pack cannot silently display Complete.

### CON01 · Consultant client portfolio

- **Proposed route:** `/records/workspace/clients`. Requirements: R04, R06, R15. Page access: client.read.
- **Purpose:** Manage several authorized clients with unmistakable boundaries.
- **Content:** Client cards/table; engagement scope; assigned entities/sites; pending evidence/reviews; client-specific mappings; active-client banner; delegated authority and expiry.
- **Controls:** Select client; resume its run; inspect engagement; create a client engagement with client.manage; clear/resolve unsaved work before switching.
- **Gates:** Switch resets incompatible selections, drafts, filters, cached source previews and in-flight subscriptions. A portfolio total is aggregated only over authorized clients.
- **Specific states:** No clients, invitation pending, engagement expired, access revoked, unsaved change on switch.
- **Evidence:** Synthetic prototype: `#clients`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** Switch A → B cannot show A source rows, search results, template suggestions, downloads or late job updates under B.

### CON02 · Client engagement and handoffs

- **Proposed route:** `/records/workspace/clients/:clientId`. Requirements: R04, R11, R12, R14. Page access: client.read.
- **Purpose:** Define who prepares, reviews, approves and receives this client’s work.
- **Content:** Client and billing relationship; approved sites/periods; preparer/reviewer/client approver; source collection authorizations; templates; service agreement scope; handoff timeline.
- **Controls:** Manage delegated assignments with client.manage; open client workspace; prepare evidence request; request client approval; inspect delivery.
- **Gates:** An engagement never grants permissions beyond explicit delegated scope. Client decisions target exact versions.
- **Specific states:** Unassigned approver, missing delegation, expired engagement, handoff blocked, access narrowed.
- **Evidence:** Synthetic prototype: `#clients`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A consultant can prepare a client run yet cannot approve as the client or change another engagement’s permissions.

### CTR01 · Contractor employers and client sites

- **Proposed route:** `/records/workspace/contracts`. Requirements: R03, R04, R09. Page access: contract.read.
- **Purpose:** Model the contractor employer, contract and client site as separate relationships.
- **Content:** Employer identity; principal/client organization; contract interval; site; work/activity; workforce assignment scope; per-Act appropriate government; recipient authority.
- **Controls:** Create/edit authorized relationship with contract.write; choose site/period; inspect legal evidence; start site-scoped run.
- **Gates:** The earlier prototype only exposes a contractor establishment choice. Dedicated contractor scope and masking remain proposed and unverified.
- **Specific states:** Overlapping contract, missing client-site facts, expired contract, unresolved employer identity or government.
- **Evidence:** Synthetic prototype: `#context`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** Two client sites under one contractor preserve separate assignment populations and Act-specific scope.

### CTR02 · Worker assignments and audience views

- **Proposed route:** `/records/workspace/contracts/:contractId/assignments`. Requirements: R04, R07, R13, R14. Page access: contract.read, assignment.read.
- **Purpose:** Prepare correct site populations and audience-specific views without falsifying statutory outputs.
- **Content:** Worker/employer/site relationship and effective dates; transfers and concurrent assignments; authorized audience; masking policy; exact statutory versus redacted convenience-preview labels.
- **Controls:** Review assignments; correct with assignment.write; preview audience view; compare redaction; approve authorized output/share scope.
- **Gates:** No unnecessary cross-client worker disclosure. Required statutory content cannot be silently redacted in a document presented as exact statutory output.
- **Specific states:** Overlapping assignment, unknown employer, unmatched worker, forbidden audience, mandatory-field redaction conflict.
- **Evidence:** No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A client-site viewer cannot see another site’s workers; a redacted convenience export clearly differs from the statutory master.

### KAR01 · Karma service queue

- **Proposed route:** `/records/workspace/service`. Requirements: R04, R11, R18. Page access: service.read.
- **Purpose:** Coordinate authorized managed-service cases and workload.
- **Content:** Assigned cases by client/site/period; service stage; owner; evidence readiness; internal/client handoffs; approved service targets; aging and escalations.
- **Controls:** Open assigned case; assign/reassign with service.assign; filter workload; escalate blocked evidence; resume preparation.
- **Gates:** Operator access is bounded to engagement and case. No invented service-level promise or production throughput metric.
- **Specific states:** Unassigned, source due, in preparation, internal review, client review, delivery blocked, closed.
- **Evidence:** Synthetic prototype: `#service`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** An operator sees only assigned authorized clients; a reassignment preserves audit and does not grant unrestricted support access.

### KAR02 · Managed-service case and escalation

- **Proposed route:** `/records/workspace/service/:caseId`. Requirements: R04, R08, R11, R12, R14. Page access: service.read.
- **Purpose:** Prepare a case, escalate uncertainty, obtain client approval and retain the service trail.
- **Content:** Engagement authorization; task checklist; source and mapping readiness; unknown classifications; internal checker; client decision; delivery set; service history.
- **Controls:** Prepare permitted run; assign escalation owner; request evidence; return for correction; request review; deliver only within granted authority; close with evidence.
- **Gates:** Karma staff cannot invent missing facts, override mandatory blockers or act as client approver by default. Service billing does not confer rule publication rights.
- **Specific states:** Blocked evidence, policy/legal escalation, client response pending, rejected review, corrected/reapproved, delivery failure.
- **Evidence:** Synthetic prototype: `#service`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** An unresolved allowance treatment escalates and blocks affected output until evidenced resolution, even when a service deadline approaches.

### GOV01 · Simple register and layout builder

- **Proposed route:** `/records/workspace/builder`. Requirements: R13, R16. Page access: layout.read.
- **Purpose:** Let authorized designers compose versioned layouts with safe building blocks.
- **Content:** Document type statutory/client/hybrid; page size/orientation; sections; canonical field palette; approved computed fields; widths/alignment; headers/footers; continuation/totals/signature slots; language/font configuration; version diff.
- **Controls:** Create draft with layout.write; drag or keyboard-order fields; configure approved bindings; validate schema; preview synthetic representative pages; submit for review.
- **Gates:** No arbitrary scripts or unapproved calculations. Legal headings cannot be changed by a cosmetic label edit. A draft statutory layout is never published merely because its preview looks correct.
- **Specific states:** Invalid binding, overflow, unavailable font, unsupported language, missing required heading, version conflict, unpublished draft.
- **Evidence:** Synthetic prototype: `#admin`. Reported source building blocks: `RegisterLayoutBuilder.vue`, `registerLayoutSchema.js`; integration/authorization/completeness unverified.
- **Acceptance scenario:** A nontechnical author can build a client-format draft; a statutory modification remains draft pending sandbox and independent legal/template review.

### GOV02 · Legal sources and effective-dated rules

- **Proposed route:** `/records/workspace/governance/rules`. Requirements: R01, R08, R09, R16. Page access: rule.read.
- **Purpose:** Author sourced applicability and computation rules for explicit legal scope.
- **Content:** Instrument and authoritative evidence; jurisdiction/government; establishment/activity; worker category; effective intervals and publication history; formula/rounding; policy interpretation; affected formats; owner.
- **Controls:** Create/edit draft with rule.write; compare versions; attach evidence; inspect dependency and historical impact; submit to sandbox.
- **Gates:** No AI-only publication or unsourced thresholds/rates. New execution capabilities require engineering review. Preserve bitemporal legal effective and knowledge/publication history.
- **Specific states:** Conflicting source, missing authority, overlapping interval, unsupported computation, withdrawn source.
- **Evidence:** Synthetic prototype: `#admin`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A retrospective amendment records both its effective date and later discovery/publication date, with impacted historical runs visible.

### GOV03 · Sandbox and regression evidence

- **Proposed route:** `/records/workspace/governance/sandbox`. Requirements: R09, R13, R16. Page access: sandbox.read.
- **Purpose:** Prove rule/layout behavior against reviewable positive, negative and boundary cases.
- **Content:** Synthetic test datasets; expected results; arithmetic trace; page/language snapshots; old/new diff; edge-period cases; permission tests; reproducible run identifier and results.
- **Controls:** Run approved tests with sandbox.run; inspect failures; attach results to change; reproduce a run; send to checker when required evidence is complete.
- **Gates:** A green structural schema check does not prove legal correctness. Fixtures never become live customer inputs by default.
- **Specific states:** Tests not run, infrastructure failed, assertion failed, missing required case, passed for stated scope, stale results.
- **Evidence:** Synthetic prototype: `#admin`. Reported source building blocks: `RegisterLayoutBuilder.vue`, `registerLayoutSchema.js`; integration/authorization/completeness unverified.
- **Acceptance scenario:** A changed formula makes previously attached test evidence stale and cannot reuse an old green badge.

### GOV04 · Review, publication and rollback

- **Proposed route:** `/records/workspace/governance/releases`. Requirements: R01, R12, R16. Page access: release.read.
- **Purpose:** Control independent approval and effective-dated release of legal/configuration changes.
- **Content:** Maker/checker identities; source/test evidence; version diff; effective time; impacted tenants/periods; scheduled release; supersession/withdrawal; rollback preview and audit.
- **Controls:** Check with release.check; reject; schedule/publish with release.publish under separation rules; withdraw/supersede; preview and execute authorized safe rollback.
- **Gates:** Maker cannot be own checker where enforced. Rollback creates auditable release history and never rewrites approved historical outputs. CMS/pricing role grants do not permit legal publication.
- **Specific states:** Awaiting checker, self-review denied, incomplete evidence, scheduled, published, deployment failed, superseded, withdrawn.
- **Evidence:** Synthetic prototype: `#admin`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A legal rule author with no publication authority is denied by the server even if calling a publish operation directly.

### GOV05 · Screen and workflow configuration

- **Proposed route:** `/records/workspace/governance/configuration`. Requirements: R04, R16. Page access: configuration.read.
- **Purpose:** Configure safe screens, fields, actions and workflow states with tested bindings.
- **Content:** Versioned schemas; approved component/action registry; canonical field IDs; role-scoped visibility; required-field rules; conditional states; API contracts; preview and impact diff.
- **Controls:** Edit draft with configuration.write; validate bindings; preview each role/device; test denied actions; submit independent review; publish through governed releases.
- **Gates:** No unrestricted scripts, arbitrary endpoints or client-only authorization. Hiding a mandatory check or changing a label cannot change canonical/legal meaning.
- **Specific states:** Unknown action, incompatible API version, unsafe binding, hidden required field, circular condition, version conflict.
- **Evidence:** Synthetic prototype: `#admin`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A schema that hides a mandatory blocker or references an unapproved action fails validation before publication.

### ADM01 · CMS and product labels

- **Proposed route:** `/records/workspace/admin/content`. Requirements: R02, R16. Page access: content.read.
- **Purpose:** Maintain approved public copy and comprehensible labels separately from law.
- **Content:** Pages/sections; locale; draft/published versions; links; product-facing labels; canonical ID mapping; accessibility preview; approval history.
- **Controls:** Edit draft with content.write; preview landing/tablet/mobile; validate destinations; request content approval; publish authorized copy.
- **Gates:** Legal headings and statutory translations are governed templates, not casual CMS labels. Content editor cannot alter rule execution or entitlements.
- **Specific states:** Broken destination, missing translation, unpublished copy, approval required, stale revision.
- **Evidence:** No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** Renaming a customer-facing label leaves canonical keys, statutory PDF headings and legal rule semantics unchanged.

### ADM02 · Pricing and entitlement configuration

- **Proposed route:** `/records/workspace/admin/pricing`. Requirements: R01, R02, R16. Page access: pricing.read.
- **Purpose:** Configure offers and billing behavior with reviewable commercial impact.
- **Content:** Plan/currency/tax/billing period; limits; company/location/client/user units; preview/failure/regeneration/download charging policy; advisory/managed-service items; effective dates; migration and cancellation policy.
- **Controls:** Edit draft with pricing.write; simulate invoice and entitlement effects; review terms; approve and schedule authorized commercial release.
- **Gates:** No legal coverage publication through pricing. No unrequested recurring charge or silent migration. Missing business decisions stay unresolved.
- **Specific states:** Invalid unit, overlapping price versions, grandfathering unresolved, missing tax/refund terms, provider mismatch.
- **Evidence:** Synthetic prototype: `#pricing`, `#admin`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A pricing editor cannot publish an Act rule and a failed renewal preserves documents according to disclosed retention/access terms.

### ADM03 · Billing, checkout and invoices

- **Proposed route:** `/records/workspace/billing`. Requirements: R02, R04. Page access: billing.read.
- **Purpose:** Complete an authorized plan choice and show verified payment/entitlement outcomes.
- **Content:** Current plan; usage definition/counters; pending charge, total/currency/taxes; one-time/recurring commitment; payment method type; terms; invoices; renewal/cancellation consequences.
- **Controls:** Inspect invoices; change eligible plan; confirm purchase with billing.purchase; cancel under authorized terms; reconcile a pending payment.
- **Gates:** Provider-confirmed success only; idempotency and reconciliation prevent duplicate charge. Payment success and entitlement activation are tracked separately. No demo success toast in live mode.
- **Specific states:** Quote expired, pending authorization, processing, declined, provider unknown, paid/entitlement pending, active, renewal failed, cancelled.
- **Evidence:** Synthetic prototype: `#checkout`. No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** Network loss after payment triggers lookup/reconciliation before retry and never assumes payment failed or charges again.

### ADM04 · Audit, privacy, retention and support access

- **Proposed route:** `/records/workspace/admin/security`. Requirements: R04, R15, R17. Page access: audit.read.
- **Purpose:** Review access and apply separately authorized security/privacy controls.
- **Content:** Audit events; actor/scope/reason; source access; support sessions; retention/holds; rights cases; export/deletion scope; authentication/session configuration by dedicated privilege.
- **Controls:** Inspect audit; request scoped support access; propose retention or rights action with privacy.manage; preview held-record exclusions; execute only permitted confirmed actions.
- **Gates:** Platform admin is not automatic payroll access. Held records cannot be silently deleted. Irreversible/security-sensitive operations need their explicit confirmation flow and appropriate policy.
- **Specific states:** Insufficient privilege, legal hold, unsupported rights request, pending approval, session expired, audit service partial.
- **Evidence:** No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A support user cannot open a client file without explicit scoped access, and a retention action preserves held evidence.

### ADM05 · Processing operations

- **Proposed route:** `/records/workspace/admin/operations`. Requirements: R04, R17, R18. Page access: operations.read.
- **Purpose:** Observe durable processing and recover failures using bounded operational authority.
- **Content:** Queue age, throughput, retries, per-stage failures, tenant fairness and resource use; redacted diagnostic references; configured objectives; capacity workload dimensions.
- **Controls:** Inspect job metadata; retry/cancel only with operations.write and scope; inspect incident; compare actual metrics to configured objectives.
- **Gates:** No raw payroll/identity in routine logs. Target 30,000–200,000 registers/month is a planning requirement, not achieved capacity. Operational privilege does not grant unrestricted data access.
- **Specific states:** Telemetry stale, service unavailable, repeated failure, tenant throttled, unknown denominator, recovery pending.
- **Evidence:** No matching complete source screen is established by the supplied inventory.
- **Acceptance scenario:** A stuck renderer is visible as failed/blocked rather than a successful UI shell; retry preserves job and artifact idempotency.

## 6. Real processing percentage specification

Do not copy the prototype’s timed or fixed progress checkpoints. `RUN13` consumes a server-confirmed durable job and its actual work counters.

- A numeric percentage belongs to a named measurable stage. Example: “Rendering: 37 of 50 documents, 74%.” The denominator must represent real known work, with a clear unit. This is an illustrative formula, not measured performance.
- `percent = 100 × completedUnits / totalUnits` is allowed only with valid nonzero total and genuine counters. Display counters and stage text; a rounded 100% does not override server state.
- Unknown work: “Reading source tables…” with an indeterminate indicator, factual heartbeat and any genuine completed count. Never invent a total, ETA or monotonic timer.
- Changing scope/denominator: show the revised count and reason. Do not hide a new file or failed record to protect a rising percentage.
- Do not average unrelated extraction, computation and rendering percentages. Omit overall percent unless the backend supplies a documented fixed-work weighting that remains meaningful for this job.
- “Render completed” is different from “Approved,” “Delivered,” “Filed” or “Legally qualified.” Partial completion lists successful and failed artifacts.
- Retry only eligible work, with stable idempotency and clear attempt history; avoid duplicate payment/delivery. Cancellation remains “requested” until confirmed; completed side effects are disclosed.
- Stop polling/streaming on terminal state, unmount, obsolete scope or revoked permission. Resuming retrieves the same job from the server. Unknown outcome after a disconnect triggers lookup, not an automatic duplicate command.

Suggested job schema: jobId, runId, snapshotVersion, stage, status, completedUnits, totalUnits nullable, unit nullable, lastHeartbeat, attempt, perArtifactResults, retryable, cancellable, safeErrorCode and auditEventId. State-transition and validation rules are server-owned.

## 7. Critical end-to-end acceptance journeys

| ID | Role and path | Required evidence / negative case |
|---|---|---|
| J01 | Company: PUB01 → PUB02/PUB03 → PUB04/PUB05 → ORG01/03 → RUN01–15 → REP01 | Approved familiar template, missing-data loop and exact PDF; failed payment never presents active entitlement without reconciliation. |
| J02 | Group/location: ORG01 → ORG03 → RUN01/02 → review/output | Different site Acts/languages/periods; denied location and cross-employer access; aggregate totals preserve disclosed population. |
| J03 | Consultant: CON01/02 → client run → RUN09/12/15 → REP01 | Switch-client isolation for data, synonyms, caches, late responses and downloads; preparer cannot act as client approver. |
| J04 | Contractor: CTR01/02 → RUN01/02 → RUN11/14/15 | Employer/client/site distinction; worker assignment history; masked convenience export versus unaltered statutory master; no cross-client worker disclosure. |
| J05 | Karma: KAR01/02 → preparation → escalation → client approval → delivery | Unknown classification escalates; operator assignment and engagement verified; exact-version client handoff; service history retained. |
| J06 | Reviewer/client: HOME04 → RUN12 → RUN14 | Stale snapshot approval rejected; maker-checker enforced; unresolved non-waivable blockers remain blocked. |
| J07 | Standalone return: RET01 → RET02 → shared checks/review/render → RET03 | No prerequisite register; extra return inputs enforced; delivery/download never marked filed; deadlines sourced and verified. |
| J08 | Auditor: REP01 → REP02 → exact package | Scope/version manifest, missing-document disclosure, held records, read-only/limited export authority and authorized audience. |
| J09 | Author: GOV01/02 → GOV03 → GOV04 | Sourced legal/effective-date change, negative/boundary tests, independent checker, scheduled publication, regression impact and safe rollback. |
| J10 | Commercial/content: ADM01/02 → governed release → PUB01/PUB02/ADM03 | Labels preserve canonical/legal meaning; prices do not publish coverage; no CMS/pricing actor can publish legal rules. |
| J11 | Processing: RUN13 → partial failure → retry → RUN14 | Real counters or indeterminate state; no duplicate artifact/charge/send; source and preview/PDF/Excel/ZIP reconcile. |
| J12 | Privacy/operations: ADM04/05 | Scoped support access, redacted diagnostics, held-record protection, authenticated recovery and tenant fairness; no blanket source access. |

Validate each journey on desktop, reference iPad/tablet, mobile, keyboard-only and browser zoom. Include long regional-language labels, low bandwidth, orientation change, session expiry, stale version and cancellation. Screenshot resemblance alone is insufficient.

## 8. Actual implementation reconciliation

The supplied inventory reports the following partial building blocks; this task has not independently inspected or executed their code:

- `EntryApp.vue`: the three entry paths and synthetic MySpace handoff; sign-in unconfigured.
- `App.vue`: API-dependent queue/history and the five existing preparation stages; no proof of complete proposed SaaS navigation.
- `GuidedIntake.vue`, `SourceEvidenceReview.vue`: physical source review and quarantined evidence; not universal parser qualification.
- `MappingColumnReview.vue`, `MappingTemplateControls.vue`, `MappingSynonymControls.vue`: manual mapping and scoped template/synonym controls; no automatic proof of tenant isolation or legal classification.
- `PackInputs.vue`: input selection, missing-only collection and synthetic catalogue; preparation does not authorize sending or establish legal coverage.
- `FormTSourceReadiness.vue`, `FormTCompleteSource.vue`: specific synthetic/source readiness paths, not a general all-jurisdiction engine.
- `FormTSyntheticPreview.vue`, `FormTSourceOutputReview.vue`: dedicated synthetic/source-bound Form T generation and exact-version review controls; no statutory approval or general output catalogue implied.
- `RegisterLayoutBuilder.vue`, `registerLayoutSchema.js`: development layout metadata, structural validation, synthetic preview and review request; not legally approved production publishing.

Not established by that inventory: working identity/SSO, production billing, complete coverage matrix, full company/group/location authorization, consultant isolation, dedicated contractor/masking screens, Karma assignments and engagement controls, general standalone returns/reminders, secure email/access links, inspection-pack completeness, production maker-checker publication, CMS/pricing/workflow administration or broad parser/language coverage. Treat these as requirements with an evidence gap, not as proven absent from every possible repository or as implemented merely because a prototype route exists.

## 9. Decisions that must be owned before release

1. Legal/compliance owner: launch jurisdiction/Act/period/form/language coverage; authoritative sources, reviewer authority, non-waivable gates and maker-checker publication policy.
2. Product/operations owner: exact run/review/approval boundaries; permitted warning acknowledgements; contractor audience policy; Karma assignments and service targets.
3. Commercial/finance owner: prices, currency, taxes, trial/overage/cancellation/refund terms, billable unit, failure/regeneration charging, post-cancellation access and payment provider.
4. Security/privacy owner: supported identity, source/AI data use, recipient verification, secure-email/link policy, retention/legal holds, support access and export permissions.
5. Engineering/design owner: approved API operations, source format/size limits, real progress work units, resilient cancellation/retry, reference-device performance budgets and accessibility acceptance.

Suggested starting performance targets from the handover are visible feedback within 100 ms, warm local navigation within 300 ms and a useful initial shell within 2 seconds on an agreed device/network. They are proposals to agree and measure, not achieved results or service guarantees. Separately measure realistic large-table filter/drilldown p95, memory, bundle size, layout stability, worker/render throughput and low-bandwidth iPad performance.

## 10. Clickable review and recording handoff

This specification alone does not satisfy the required clickable walkthrough. Bind and test the destinations, then supply an authorized accessible review environment, route/persona/scenario matrix, verified synthetic files, explicit implemented/simulated/blocked labels and working iPad access. A review-only role selector remains labelled as such. Ask before changing hosting access or visibility.

After that same working build is available, record a playable MP4 with build/date identification, chapter timestamps and captions; voiceover remains deferred until product acceptance. Show success plus mapping conflict, missing-data loop, denied access, processing failure/retry, correction/reapproval, real generated PDF/Excel/ZIP reconciliation, returns, inspection and governance. Fixed screenshots, animated renders or fake progress are not execution evidence. A bounded milestone demo is not the final complete portal walkthrough.

`MENU_CONFIG.json` is intentionally framework-neutral design data. Validate its screen references and capability strings before integration; select approved API bindings and review with product/security/compliance owners. Do not load it as trusted authorization policy.


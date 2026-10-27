# Configuration inventory: settings and decisions (workstream K)

Owner instruction (20 Oct 2026): "hope all is configurable and nothing is hard coded and can change decisions in UAT and
human testing too, logically." Every business or policy decision below is either (a) a typed, versioned setting in the
settings registry (`backend/platform/settings_registry.go`, screen ADM-SET-01 "Settings and decisions"), (b) legal data
changed only through D's governed rule release (GOV02 → GOV04, author ≠ checker ≠ publisher), (c) already versioned on
its own screen, or (d) an engineering constant that stays in code for the stated reason.

**Resolution:** organisation value > environment value (`RECORDS_ENV=uat|prod`) > platform value > built-in default; the
API returns the value and its source. **Change control:** reason required, optional decision note (kept in the setting's
history, never written to DECISIONS.md), optional future `effective_from`, append-only history, rollback as a new change,
explicit audit entry with the diff plus E's audit middleware. **Sensitive keys** wait for a second person with
`settings.approve` (maker ≠ checker; refused as stale if the value moved). **UAT:** a banner on every signed-in screen
lists settings whose UAT value differs from production; promotion is export (UAT layer) → import (production layer,
compare first, then apply with a reason). Organisation values are tenant data and are never exported.

Capabilities: `settings.read` (platform roles, tenant administrators), `settings.propose` (platform_admin,
compliance_author, tenant administrators), `settings.write` (platform_admin, compliance_author), `settings.approve`
(platform_admin, compliance_checker). Tenant administrators change only their own organisation's values, and only for
keys with a tenant capability (e.g. `task.manage`).

## Inventory

Class: **L** legal data via governed release · **B** business setting · **O** per-org preference · **E** engineering
constant (stays in code). Scope: P platform · Env environment · Org organisation.

| Setting | Current value | Where it lives | Class | Who may change | Scope | Configurable |
|---|---|---|---|---|---|---|
| Validation rule → plan tier, severity, on/off (D-020) | catalogue as built | `compliance/rules/catalogue.v1.json`; override `validation.rule_overrides` read in `platform/store_review.go` compFor → `compliance/rule_overrides.go` | B, sensitive | settings.write + settings.approve | P, Env | **Now** (registry) |
| Task due days by severity | critical 2, high 5, medium 10, low 20 | `platform/tasks.go:20` → `tasks.sla_days` | O | settings.write; tenant `task.manage` | P, Env, Org | **Now** |
| Due-soon chaser lead | 1 day | `platform/tasks.go:20` → `tasks.due_soon_days` | O | as above | P, Env, Org | **Now** |
| Escalate to administrators after | 3 days overdue | `platform/tasks.go:20` → `tasks.escalate_after_days` | O | as above | P, Env, Org | **Now** |
| Bundles in progress per org | 3 | `platform/bundles.go:279` (also notices packs) → `bundles.max_active_per_org` | B | settings.write (per org by platform only) | P, Env, Org | **Now** |
| Items per bundle | 2000 | `platform/bundles.go:25` → `bundles.max_items` | B | settings.write | P, Env | **Now** |
| Payroll upload size (D-028) | 50 MB; Karma may set a higher value for one organisation | `platform/datasets.go:16` → `uploads.max_bytes`, read per organisation in every upload path and the frontend pre-check | B, sensitive | settings.write + approve (platform only; tenants read-only, may request) | P, Env, Org (set by Karma) | **Now** |
| Pack sync thresholds (Q) | 3 months, 150 registers, link 168 h | `platform/bundle_packs.go:52` → `packs.sync_max_months`, `packs.sync_max_items`, `packs.link_ttl_hours` (env vars stay the fallback) | B | settings.write | P, Env | **Now** |
| Learned-synonym promotion (S) | 3 orgs; 30-day conflict window | `platform/mapping_learning.go:49` → `mapping.promotion_min_orgs` (sensitive), `mapping.conflict_window_days` | B | settings.write (+ approve) | P, Env | **Now** |
| Document review round limits (DR) | completeness 3, format 3, content 3 rounds; figures tolerance ₹1; classifier confidence 70 % | `platform/docreview_store.go` → `docreview.max_rounds_completeness/format/content`, `docreview.figure_tolerance_inr`, `docreview.classifier_min_confidence` | O | settings.write; tenant `docreview.manage` | P, Env, Org | **Now** |
| Default reminder lead days | 7, 3, 1, 0 | `platform/alerts_rules.go:26` → `reminders.default_lead_days` | B | settings.write | P, Env | **Now** (orgs that saved their own keep theirs) |
| Default quiet hours | 21:00–08:00 | `platform/alerts_rules.go:26` → `reminders.default_quiet_start/end` | B | settings.write | P, Env | **Now** |
| Longest retention an org may choose | 120 months | `platform/admin_privacy.go:38` → `privacy.retention_max_months` | B, sensitive | settings.write + approve | P, Env | **Now** |
| wages.complymgmt.ai address | https://wages.complymgmt.ai | `platform/wages_handoff.go:32` → `integrations.wages_url` (CMS block still wins; replaces `RECORDS_WAGES_URL`) | B | settings.write | P, Env | **Now** |
| UAT banner text | "UAT environment: synthetic test data only…" | `display.uat_banner_text` | B | settings.write | Env | **Now** |
| Labour Codes commencement (old-law cut-over 21-11-2025) | 2025-11-21 | `compliance/params.v1.json:6` | L | GOV02/GOV04 release | P | Yes (governed); the "20-11-2025" texts in `resolve.go` and the ISMW cut-over in `rules_impl_records.go` now derive from it |
| Continuing state Acts (D-017: S&E, PT, LWF) | 1 for se, pt, lwf | was `compliance/resolve.go:122` (now fallback); parameter `labour_codes.continuing_act` in `params.v1.json` | L | GOV02/GOV04 release | P | **Now** (governed parameter) |
| State final Code rules dates | 14 entries | `compliance/params.v1.json:323` (`code_rules.final`) | L | GOV02/GOV04 | P | Yes (governed) |
| EPF ceiling incl. the 17-09-2026 straddle; ESI ceiling | 15000 → 25000 | `compliance/params.v1.json:57` | L | GOV02/GOV04 | P | Yes (governed) |
| Central Code format date question (D-015 open item 3) | Central formats from 21-11-2025 | `compliance/resolve.go` Resolve | L | — | — | **No**: needs an engine change and legal review; not modelled as a parameter |
| Central-sphere Acts table | `compliance/sphere.v1.json` | embedded owner data | L | engineering release | — | No: governed by file review only (gap for D) |
| Headcount thresholds, establishment-type applicability | `platform/scope_library.v1.json`; `compliance/resolve.go:13` knownEstTypes | owner workbook / code | L | engineering release | — | No: each type carries applicability logic |
| Establishment types and industry lists (UI) | `frontend/src/v2/constants.js:21` | code | E | — | — | No: values must match engine logic |
| Score weights and caps | owner defaults | `platform/insights.go:36` | O | tenant `insights.configure` | Org | Already (H, versioned) |
| Anomaly detectors and thresholds | owner defaults | `platform/insights.go:533` | O | tenant `insights.configure` | Org | Already (H, versioned) |
| Org reminder rules, priority weights | per org | `platform/alerts*.go` (schema `/alerts/settings/schema`) | O | tenant `alerts.configure` | Org | Already (N); listed with schema link |
| Internal alerts settings | recipients, lead days | `platform/alerts_internal.go` (schema `/alerts/internal/settings/schema`) | B | `alerts.internal` | P | Already (N); listed |
| Freshness review cycles (V) | upcoming/overdue days, quarter months | `platform/freshness_reviews.go` (`/admin/freshness/settings`) | B | `freshness.review` | P | Already (V); listed |
| Plans, trial allowance (3 downloads), credit packs and consumption | built-in pricing | `platform/admin_pricing.go`, `admin_credits.go:67`, `auth.go:35` | B | pricing_editor | P | Already (E, versioned); seeds still use the constant |
| GST rate and invoice numbering | 18.00 %, TEST-CR | `platform/admin_invoices.go:46` | B | billing_admin | P | Already (E, versioned) |
| Approval before download | off | `platform/gov_config.go:76` + B review settings | O | GOV05 release; tenant admin | P, Org | Already (D/B) |
| CMS copy, screen labels, branding text | built-in copy | `admin_content.go`, `gov_config.go`; product name in `Root.vue` titles | B | cms_editor | P | Already for copy/labels; product name stays (brand) |
| Guided tours: steps, texts, the screen each step opens, the element it points at (`data-tour`), persona note, fallback text, order, on/off, first-sign-in offer | built-in tours (`frontend/src/v2/tour/tours.js`) | `platform/admin_tours.go` (config kind `tours`, `/admin/tours`); screen ADM-TOUR-01 | B | `tours.write` (platform_admin, cms_editor) | P | **Now** (versioned, see "Guided tours" below) |
| Guided-tour progress per user (offered, each tour done or skipped) | none | `platform/user_prefs.go` (`/me/preferences`, the caller's own record) | per user | the user | User | Recorded, not configured |
| Penalty-reference display | always shown with "verify with your adviser" | `platform/alerts_penalties.go:60`, `alerts_calendar.go` | B | — | — | No: no org hook in the calendar builder; deferred |
| Quick-bundle presets | catalogue | `platform/bundle_quick.go:41` | L/B | — | — | Partly: saved presets per org (Q); preset contents follow D-012 (pending SME) |
| Chat lexicon and intents | rule-based | `frontend/src/v2/assistant.js:14` | E | — | — | No: each intent maps to code and a test |
| Currency | INR | `platform/plans.go:33`, `constants.js:105` | E | — | — | No: gateway, tax and pricing are INR-only |
| Date formats, locale | en-IN | `constants.js`, `adminUi.js` | E | — | — | No: Indian conventions; per-org format not required |
| Notice languages | en, hi + state language | `notices/applicability.go:192` | L | — | — | No: statutory display languages |
| Masking (PAN/Aadhaar/bank last 4) | fixed | `platform/entities.go`, standards §3 | E | — | — | No: security baseline |
| Pagination, list caps, chat caps | 100/500 etc. | `location_list.go:34`, `scope_page.go:15`, `approvals.go:766`, `myspace.go:20` | E | — | — | No: performance budgets |
| XLSX parser caps, evidence/import sizes, JSON body | 50,000 rows, 10 MB evidence, 1 MB JSON | `xlsx.go:144`, `evidence.go:32`, `onboarding_import.go:40`, `util.go:80` | E | — | — | No: security (zip-bomb, DoS) |
| Password, lockout, grant and link lifetimes | 10 chars, 15 min, 720 h, 30 days | `auth.go:28-39`, `admin_grants.go:31`, `delivery.go:27` | E | — | — | No: security baseline (ASVS) |
| Preview concurrency, bundle workers | 2; env | `catalogue.go:432`, `RECORDS_BUNDLE_WORKERS` | E | operator | Env | Deployment variable |
| Self-hosted AI: on/off per organisation, rate limits per user and organisation, mapping similarity floor (D-026) | on; 30 and 300 an hour; 55 % | `platform/ai_config.go` → `ai.org_enabled` (tenant `organization.manage`), `ai.rate_per_user_hour`, `ai.rate_per_org_hour`, `ai.mapping_min_similarity` | O / B | settings.write; tenant admin for its own org switch | P, Env (Org for the switch) | **Now**; see `AI.md` |
| External providers: email (SMTP/API), WhatsApp Cloud API, SMS (DLT), OCR, AI models, signing, two-factor, hosting | environment variables | `platform/providers.go` → `providers.<id>`; adapters in `alerts_notifier.go`, `signing/signer.go` (FromLookup) | B, sensitive | settings.write + settings.approve | P, Env (on/off per environment) | **Now**; secrets as references only; see `PROVIDERS.md` |
| Two-factor sign-in policy | required_for_sensitive; unenrolled users prompted, not blocked | `platform/mfa.go` → `security.mfa_policy`, `security.mfa_enforce_unenrolled`; sensitive capabilities `mfaSensitiveCaps` | O, sensitive | settings.write; tenant `access.manage` (a second administrator approves) | P, Env, Org | **Now** |
| Demo seed toggle | `RECORDS_SEED_DEMO` | `backend/v2wiring.go` | E | operator | Env | Deployment variable (synthetic-only) |

**Counts** (rows above): legal data 9 (5 governed and changeable, 1 newly governed, 3 not yet), business 21 (12 made
configurable here, 7 already versioned elsewhere, 2 deferred), per-org preferences 8 (4 made configurable, 4 already),
engineering constants 10.

Remaining hard-coded text: `platform/scope.go:351` ("Old law: wage period ends on or before 20-11-2025") and the
notices field help in `notices/fields.go:78` still print the date literally; they should read the governed
commencement (owners H and the notices engine).

## Guided tours (ADM-TOUR-01)

The in-app guided tours (a dimmed page, a spotlight on one element, a card with step x of y) are configuration, not
code. The tours shipped with the app are the built-in set (`frontend/src/v2/tour/tours.js`): "End-to-end: from data
to signed registers", "Returns desk", "Register builder" and "Admin settings".

- **Screen:** Administration → Platform → **Guided tours** (`/records/workspace/admin/tours`). Pick a tour; edit its
  title, summary, area, on/off and (for the end-to-end tour) whether it is offered on first sign-in; edit each step's
  title, text, screen (an in-app route; `{bundle}` is the latest generated bundle), the element it points at (the value
  of a `data-tour="…"` attribute on the page, never a CSS selector), an optional persona note ("sign in as the
  reviewer…") and an optional fallback ("what to do instead" when the element is not on screen); reorder, add, remove
  or switch off steps; add tours; or paste the whole set as JSON. **Preview** walks the edited tour in your own browser
  only.
- **Versioning:** the same draft → publish → rollback as the CMS copy (`admin_config.go`): Save draft, Publish (every
  user gets it from the next page load), Discard draft, roll back to any earlier version or to the built-in tours. Each
  version is kept with who and when, and appears in the change log (ADM-AUD-01, area "Guided tours"). A published
  version overrides the built-in tours by tour id; built-in tours not in it stay as shipped.
- **Checks (server and screen alike):** plain text only (HTML refused), length limits, unique ids, anchors limited to
  `data-tour` values, routes limited to `/records/…` and `/myspace/…`. At most 30 tours of 40 steps.
- **Who:** reading needs `content.read`; changing needs **`tours.write`**, held by `platform_admin` and `cms_editor` (both
  in the platform organisation). `tours.write` is in `mfaSensitiveCaps`, so under the default policy its holders sign
  in with a second factor. Every signed-in workspace user reads the published tours (`GET /tours`, `workspace.read`).
- **Per-user progress** is not configuration: whether the first-sign-in offer was made and which tours each person took
  or skipped is kept on the server (`GET`/`PUT /me/preferences`, the caller's own record only; `platform/user_prefs.go`,
  a metadata document on the file store and in the documents table on PostgreSQL, under the user's organisation for
  row-level security). Progress only grows (an offer made stays made, a tour done stays done); the browser keeps a copy
  as the offline fallback and sends it up at the next sync.

## Register layouts: every property is editable in the register builder (workstream D)

Owner instruction (20 Oct 2026): everything about a register must be editable in the register builder, so users can
close finishing work and edge cases from the front end, without editing code or JSON. Layouts come from three sources:
library entries (owner catalogue and Karma pack), owner templates (`catalogue.ownertpl`) and researched official
entries. All three have the same `workforce.FormatEntry` shape, and the builder edits it directly.

**Change control** is the same for every row below. The builder saves an autosaved draft with a revision history. The
draft goes into a release with sandbox evidence, which a checker reviews and a publisher publishes from a chosen
effective date (GOV04; author ≠ checker ≠ publisher). Each version is date-effective, so a wage period uses the version
in force on its first day. Nothing reaches tenants unreviewed.

Obligation-level changes are draft changes released the same way (ADM-LIB-02, ADM-TPL-05): links, applicability and
verification.

"Before" means the state on 19 Oct 2026. "Now" means the state after this change.

### Entry metadata (step 2 "Scope")

| Property | JSON | Before | Now |
|---|---|---|---|
| Title | `title` | Editable | Editable |
| Form code | `form_code` | Editable | Editable |
| Act | `act_code` (`act` derived) | Editable | Editable |
| State or Central | `state` | Editable | Editable |
| Rule reference | `rule_ref` | Editable, not checked | Editable; checked as plain text |
| Regime (old law / Labour Codes) | `regime` | Editable | Editable |
| Valid from / to (the form's own validity) | `valid_from`, `valid_to` | Editable, but publication overwrote it with the effective dates | Editable; the published entry keeps the narrower of the form's validity and the version timeline |
| Kind | `kind` | Editable | Editable |
| Frequency | `frequency` | Editable | Editable |
| Establishment types | `establishment_types` | Editable | Editable |
| Inspections | `inspections` | **Not editable** | Checkboxes; validated against the known list |
| Language / bilingual headings | `language`, `local_language`, `local_labels` | Editable (second-language heading per column) | Editable |
| Notes for the checker | draft `notes` | **Not editable** | Text box; shown in the release |
| Document type | draft `doc_type` | Editable | Editable |

### Printed text (steps 2 and 3)

| Property | JSON | Before | Now |
|---|---|---|---|
| Title lines | `title_lines` | Editable | Editable |
| Header fields (label and binding) | `header_fields` | Editable (add, remove, bind) | Editable |
| Footer lines | `footer_lines` | Editable | Editable |

### Columns (steps 3 to 5)

| Property | JSON | Before | Now |
|---|---|---|---|
| Add, remove, reorder | `columns[]` | Editable (blocks, single column, drag and arrows) | Editable |
| Heading | `label` | Editable | Editable, with the issue shown next to the field |
| Group (shared heading) | `group` | Editable | Editable |
| Column number | `number` | Editable (with "number 1, 2, 3…") | Editable |
| Binding to a field | `binding` | Editable (field picker, confirm suggestions, filled by hand) | Editable; bindable from the column row |
| Calculation | `binding` `op.*` | Add only | Add and edit in place |
| Constant text | `binding` `const:<text>` | **Not available** | "Print a constant text" (1–80 characters, plain text, never a formula) |
| Minimum width | `width_mm` | **Not available** | 5–150 mm |
| Wrap | `no_wrap` | **Not available** | "Keep each value on one line" |
| Total row | `total` | **Not available** (money columns only) | Automatic, sum, or none |
| Source cell, header rows, data start row | `cell`, `col`, `header_rows`, `data_start_row` | Read-only | Read-only on purpose: they record where the owner template's text came from (provenance), not how the register prints |

### Page (step 6)

| Property | JSON | Before | Now |
|---|---|---|---|
| Page size, orientation | `page.size`, `page.orientation` | Editable | Editable |
| Margins, watermark zone | `page.margin_*_mm`, `page.watermark_zone` | Editable | Editable |
| Repeat headings | `page.repeat_headers` | Editable (always on for registers) | Editable |
| Print profile | `page.print_profile` | **Not available** | Any of O1's print profiles (A3 or Legal bound register, …); an organisation's own profile wins |
| Wide registers | `page.split_wide` | **Not available**: registers wider than A3 were blocked | Printed in up to four parts, each repeating the serial number and the employee (default), or kept in one part |

### Applicability and the coverage model

| Property | Where | Before | Now |
|---|---|---|---|
| Which organisations | layout scope (global / one organisation) | Editable | Editable |
| Which locations and contractors | draft `applies` (organisation layouts) | **Not available** | Tick the locations and contractors. Elsewhere the engine reports the register "not applicable" with the reason |
| Link a layout to an obligation | `obligation_edit.template_format_id` | Editable (ADM-LIB-02) | Editable |
| Unlink | `obligation_edit.unlink_template` | **Not available** | "Unlink" in the obligation editor; generation is blocked until a new template is chosen |
| Obligation not applicable | `obligation_edit.not_applicable` with reason | **Not available** | "Mark not applicable" with a reason of at least 10 characters; "Make it applicable again" reverses it |
| Verified against the notified form | change `layout_verify` (citation, optional gazette PDF) | **Not available** | ADM-TPL-05. Once its release is published, the layout's origin becomes `verified_official`, and `GET /gov/coverage` counts it as official, not as an owner template |

### Creating registers

| Action | Before | Now |
|---|---|---|
| Start from an existing format | Library search by exact phrase | One picker over the library, owner templates, researched forms and the builder's own layouts, with state, Act, form-code and source filters. The copy always gets its own id and history. The screen says the original does not change, and a test proves the source stays byte-identical after the copy is edited, published and used in a bundle |
| Replace a library format itself | `replace: true` on the copy request | A separate, explicit action ("Fix in builder", with a confirmation dialog and `confirm_replace` set to the format id), still reviewed before it replaces anything |
| Start from scratch | Editable | Editable |
| Copy to other states | **Not available** | "Copy this layout to other states" creates one independent draft per state |

### API added

- `GET /gov/orgs/{id}/locations`
- `POST /gov/layouts/{id}/clone`
- `POST /gov/layouts` with `start: "layout"` and `confirm_replace`
- `POST /gov/rr/assets/gazette` (PDF only, 15 MB)
- `GET /gov/coverage` (live coverage over the published library)
- Change kind `layout_verify`
- `obligation_edit` fields `unlink_template`, `not_applicable`, `not_applicable_reason` and `applicable_again`

### Tests

- Go (`backend/platform/gov_config_test.go`):
  - `TestGovBuilderEditsEveryEntryProperty`
  - `TestGovColumnPrintOptionsRender`
  - `TestGovLayoutApplicabilityByLocation`
  - `TestGovObligationUnlinkAndNotApplicable`
  - `TestGovLayoutVerificationCountsAsOfficial`
  - `TestGovCopyLeavesTheOriginalUnchanged`
- Go (`gov_test.go`): `TestGovOverflowShownBeforeApproval` covers splitting into parts.
- Vitest (`frontend/tests/v2-governance.test.js`): the "everything about a register is editable" group.

## Joining and leaving dates of transferred workers (layout property `joining_dates`)

A worker transferred between sites (Transfers sheet, screen EMP-TR-01) has two possible "date of joining /
leaving" values: joining the establishment (the employer, company) and deployment at the site. Which one a
register prints is a property of its layout, editable in the register builder (Page setup, "Joining/leaving
date printed"): `establishment`, `site`, or blank for the rule default below
(`platform/employee_transfers.go`, `transferJoiningDates`). Workers who were never transferred print their
dates of joining and leaving either way.

Defaults set from the rule text, for every catalogue format with a date of joining or leaving column:

| Act | Forms (states) | Default | Reason |
|---|---|---|---|
| CLRA | Form XIII / IX / 9 Register of workmen employed by contractor (central pattern: 16 states; Odisha, Rajasthan, Goa, Haryana) | site | CLRA Central Rules r.75–78 and the state rules: the contractor keeps the register "in respect of each establishment"; its "date of commencement / termination of employment" is at that establishment. |
| CLRA | Form XV / XI / 11 Service certificate (17 states; Goa, Odisha, Rajasthan, Haryana) | site | r.77: certificate of the work done "in the establishment"; the period of employment is at that site. |
| CLRA | Form XXVI Register of employment of contract labour (Tamil Nadu) | site | Kept per establishment under the state rules. |
| CLRA | Muster-roll and wage registers with a joining column: Form II (Maharashtra), Form T (Karnataka, combined S&E pattern used for contract labour), Form A (Gujarat), statement of deductions (Karnataka) | site | Kept by the contractor for each establishment (r.78); the joining date is the start of work there. |
| BOCW | Form IX Register of building workers employed by the employer (Maharashtra) | site | BOCW Rules: register per building or construction work; the date is of employment on that work. |
| ISMW | all forms (none in the catalogue binds a joining date yet) | site | ISMW Rules: registers per establishment where the migrant workmen are deployed. |
| Shops and Establishments | Form II Muster-roll-cum-wage (Maharashtra), Form T (Karnataka), Form IX Leave with wage (Bihar) | establishment | The register of the establishment records service with the employer; leave and continuity count from joining the employer. |
| Factories | Form 20 Register of leave with wages, Form II Muster roll cum wage register (Maharashtra) | establishment | Leave with wages (s.79) and wage registers count continuous service with the employer; the form does not ask for the date of deployment. |
| Maternity Benefit | Form A / Form 10 Muster roll (36 states) | establishment | Eligibility (80 days in 12 months, s.5) counts work for the employer, so the date of joining the employer is printed. |
| Minimum Wages | Form II Muster roll cum wages register (Maharashtra) | establishment | Wage register of the employer; no site deployment column. |
| Any other register with a date of joining column | — | establishment | Unless the form says otherwise, the date of joining is joining the employer. |

Tests: Go `TestTransferJoiningDatesFollowTheFormatSetting` (both settings and every default),
`TestEmployeeTransfersAreDatedAndRegistersFollowThem` (rendered CLRA registers at two sites); vitest
`v2-governance.test.js` (the builder saves `joining_dates`) and `v2-org-portfolio.test.js` (EMP-TR-01 shows both dates).

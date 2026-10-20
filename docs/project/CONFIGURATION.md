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
| Payroll upload size | 10 MB | `platform/datasets.go:16`, `mapping_v2.go` → `uploads.max_bytes` (frontend pre-check follows) | B, sensitive | settings.write + approve | P, Env | **Now** |
| Pack sync thresholds (Q) | 3 months, 150 registers, link 168 h | `platform/bundle_packs.go:52` → `packs.sync_max_months`, `packs.sync_max_items`, `packs.link_ttl_hours` (env vars stay the fallback) | B | settings.write | P, Env | **Now** |
| Learned-synonym promotion (S) | 3 orgs; 30-day conflict window | `platform/mapping_learning.go:49` → `mapping.promotion_min_orgs` (sensitive), `mapping.conflict_window_days` | B | settings.write (+ approve) | P, Env | **Now** |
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
| Demo seed toggle | `RECORDS_SEED_DEMO` | `backend/v2wiring.go` | E | operator | Env | Deployment variable (synthetic-only) |

**Counts** (rows above): legal data 9 (5 governed and changeable, 1 newly governed, 3 not yet), business 21 (12 made
configurable here, 7 already versioned elsewhere, 2 deferred), per-org preferences 8 (4 made configurable, 4 already),
engineering constants 10.

Remaining hard-coded text: `platform/scope.go:351` ("Old law: wage period ends on or before 20-11-2025") and the
notices field help in `notices/fields.go:78` still print the date literally; they should read the governed
commencement (owners H and the notices engine).

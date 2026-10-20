# Records by Karma: product walkthrough guide

Every step below runs against the real stack: Vue UI → Go API → compliance engine → statutory renderer (pinned Chromium) → ZIP. The data is the synthetic demo company plus a small synthetic upload. Each scenario is automated as a Playwright test in `frontend/e2e/product-journey.spec.js`; the video is recorded from those same tests.

## What is real, what is simulated, what is blocked

| Area | Status |
|---|---|
| Landing, coverage, pricing, sign-up, sign-in, onboarding, locations, datasets, upload with row-level errors, format library, blank previews | **Real**: working API. Library counts are live. |
| Validation: Free (mandatory), Basic, Premium, Platinum; tier gating (402) | **Real**: deterministic, exact decimal arithmetic, effective-dated parameters with provenance |
| Register generation, bundles by location, zone, period range, Act and inspection type; PDF + XLSX + ZIP | **Real**: 432 owner-supplied formats, Karma statutory style, K watermark from the owner's sample |
| Payment | **Simulated (TEST MODE)**: creates a test order, invoice number and entitlement. No payment provider and no money. Prices are illustrative. |
| Identity | Real accounts with argon2id passwords, sessions and CSRF. **No MFA, SSO or password reset yet.** |
| Storage | JSON file store (`DATA_DIR/v2`). The PostgreSQL repository exists and passes native tests but is **not yet the running store**. |
| Minimum wages | Haryana (from 1 Apr 2026) and Maharashtra shops Zone I (Jul–Dec 2026) come from research, corroborated by secondary sources. **Karnataka and Tamil Nadu are a labelled SAMPLE table.** Every other state and period is reported as "not checked". |
| Labour Code register formats | **Blocked**: official column lists were not obtainable. States keep their pre-code formats until their final Code rules are recorded. Output says so on each item. |
| Bilingual English–Kannada Form T | **Blocked**: the supplied Form T files are English-only. Kannada **names** render correctly. |
| Legal qualification of outputs | **Not established**: every output says "not legally certified". |

## Scenario matrix

| ID | Persona | Route(s) | Steps | Expected result |
|---|---|---|---|---|
| PR-01 | Prospect | `/`, `/coverage`, `/pricing` | Read the landing page, browse coverage, compare tiers | Live counts (432 formats, 9 Acts and Codes, 21 states); four tiers, prices labelled illustrative |
| PR-02 | Company admin | `/signup`, `/app/onboarding` | Create account → add "Hyderabad warehouse" (Telangana, shop, zone South) → load demo company | Account and session created; 5 locations in 5 states; demo dataset of 28 employees over 4 wage months |
| PR-03 | Preparer | `/app`, `/app/data`, `/app/library` | Open the dataset; filter the library to Karnataka; open Form T Part II | Employees including a Kannada name; 26 Karnataka formats; columns with their data bindings and the unbound columns |
| PR-04 | Reviewer / finance | `/app/validate`, `/app/billing` | Free checks for Aug 2026 → try Premium → test checkout for Platinum → Platinum for Sep 2026 → restructure | `FREE_GROSS_SUM` for KD013 (24112.90 vs 23612.90); 402 on Premium; TEST-INV order; `PREM_MIN_WAGE` KD020 marked SAMPLE; `BASIC_PF_BASE` straddle warnings for the 17 Sep 2026 ceiling change; `PLAT_WAGE_DEFINITION` KD005 excess 1250.00, employer PF delta 180.00 |
| PR-05 | Preparer | `/app/bundles` | Labour inspection, Bengaluru, Sep 2026 → applicability → generate → download ZIP → open a register; PF pack Oct 2025–Sep 2026 for all locations; zone scope | 12 of 12 Karnataka registers; each explains that the pre-code state format remains operative; ZIP with README, index.csv and PDF/XLSX per register; the PF pack is limited to wage, muster and employee registers |
| PR-06 | Preparer | `/app/data`, `/app/validate`, `/app/bundles` | Upload `hyderabad-2026-09-with-error.xlsx` → fix → upload `hyderabad-2026-09.xlsx` → validate → South zone labour bundle | 422 with Monthly / row 3 / payment_date and nothing saved; the corrected upload is accepted (3 employees); the South zone bundle covers Karnataka, Tamil Nadu and Telangana |
| PR-07 | Another organisation | `/app/bundles/{id}` | Open the first organisation's bundle URL | "Bundle not found." (API 404); no download offered |
| PJ-01/02 | Classic workspace | `/records/workspace` | The earlier pilot (client-format mapping → Form XVII draft) | Still available under `/app/classic` |

## Independent evidence

- `qa/verify_bundle.py` checks a downloaded bundle against the dataset without using any application code. For the Karnataka labour bundle it passes **93/93**: hashes, page counts, embedded fonts, and each employee's code, gross and net in the PDF and the XLSX, plus the total (`docs/evidence/v2/independent-bundle-verification.txt`).
- `qa/verify_pilot_outputs.py` passes 109/109 for the pilot Form XVII.
- Compliance tests use expected values worked out by hand at the boundaries: ceiling by date, ESI at 21000.00 and 21000.01, leap years, blank vs zero, and the 50% rule at and just above 50%.

## Running it yourself

See `RUNBOOK.md` (development) or `deploy/` (one container: `docker compose -f deploy/compose.yaml up --build`, then open http://localhost:8080). For a synthetic demo you can also sign up and click **Load demo company**. Do not load real employee data into this build.

## Demo personas (synthetic-only mode)

With `RECORDS_DEVELOPMENT_MODE=synthetic-only` the API seeds one fixed synthetic organisation,
"Karma Demo Manufacturing Pvt Ltd (SYNTHETIC)", with the demo dataset and one account per phase-1
persona (`RECORDS_SEED_DEMO=off` disables it; it can never be on outside synthetic-only mode).
The password is public: **`demo-password-2026`**. Never put real data in these accounts.

| Email | Role | Workspace menu | Scope |
|---|---|---|---|
| admin.demo@records.example | company_admin (Company administrator) | company | all locations |
| preparer.demo@records.example | preparer | company | all locations; no access, billing or location management |
| reviewer.demo@records.example | reviewer (Independent reviewer) | review | read only + approval.decide |
| auditor.demo@records.example | auditor (Auditor / read only) | audit | read only; cannot spend the trial allowance |
| location.demo@records.example | location_user | company | Bengaluru HQ office only |

Phase 2, managed service (workstream C): a separate kind `karma` org, "Karma Management (synthetic)", is seeded
with the same password. Karma users work client requests in the service queue (KAR01/KAR02) and enter a client
workspace only while that client's administrator has granted support access (read or prepare, time-bound);
every request they make there is listed to the client as "Karma operator X on behalf of client Y".

| Email | Role | Workspace menu | Scope |
|---|---|---|---|
| karma.manager.demo@records.example | karma_manager (Karma service manager) | karma | every case of the Karma team: triage, assign, priority, resolve escalations, internal check before delivery; never in a client workspace |
| karma.operator.demo@records.example | karma_operator (Karma operator) | karma | only cases assigned to them; a client workspace only under that client's active grant |

Phase 2, organisation and portfolios (workstream A): two more synthetic tenants are seeded with the same password.
"Synthetic Advisory LLP" (kind `consultant`) has three client entities: Synthetic Textiles Pvt Ltd (active
engagement, two Tamil Nadu locations, payroll data, profile and policies), Synthetic Retail Ltd (active, reviewer
unassigned) and Synthetic Software Services LLP (engagement expired, no data yet). "Synthetic Facility Services"
(kind `contractor`) has two contracts at principal employers' sites (Chakan and Guindy) with workers assigned for
Aug–Sep 2026. A consultant must choose a client before any scoped work; the header switcher (company or client →
location scope → period) is saved per user.

| Email | Role | Workspace menu | Scope |
|---|---|---|---|
| consultant.demo@records.example | consultant_admin (Consultant administrator) | consultant | every client; manages engagements and assignments |
| consultant.preparer.demo@records.example | consultant_preparer (Consultant preparer) | consultant | only clients whose engagement names them (Synthetic Textiles Pvt Ltd) |
| contractor.demo@records.example | contractor_admin (Contractor administrator) | contractor | the employer, its contracts, sites and assignments |
| contractor.preparer.demo@records.example | contractor_preparer (Contractor preparer) | contractor | contracts read-only; assigns workers |
| pe.demo@records.example | principal_employer (Principal employer, client site) | principal_employer | Chakan client site only: contracts, masked worker list and audience copies of registers (personal data removed, labelled not the statutory register); no datasets or statutory registers |

Phase 2, governance (workstream D): the kind `platform` org "Records platform (synthetic)" (fixed id
`org_706c6174666f726d00000001`, shared with the administration personas) holds the compliance authoring roles,
with the same password. One release needs three different people: the author drafts and runs the sandbox, the
checker approves with the evidence, the publisher publishes or rolls back. The server refuses any other order.

| Email | Role | Workspace menu | Scope |
|---|---|---|---|
| author.demo@records.example | compliance_author (Compliance author) | governance | drafts layouts (GOV01), rule versions (GOV02), configuration (GOV05) and obligation-library changes; runs the sandbox; creates and submits releases |
| checker.demo@records.example | compliance_checker (Compliance checker) | governance | reads everything, runs the sandbox, approves / rejects / requests changes on releases it did not make |
| publisher.demo@records.example | release_publisher (Release publisher) | governance | publishes approved releases it neither made nor checked; previews and executes rollback |

The same platform organisation holds the administration personas (same password). None of them can read a
tenant's payroll data; a support operator opens a client workspace only under that client's support access grant,
and every request is recorded in the client's audit log with the operator's name and the grant.

| Email | Role | Workspace menu | Scope |
|---|---|---|---|
| platform_admin.demo@records.example | platform_admin (Platform administrator) | administration | admin dashboard, processing operations (retry, cancel, pause intake), audit log of every organisation, change log; platform people and access |
| cms_editor.demo@records.example | cms_editor (CMS / labels editor) | administration | public copy blocks: draft, preview, publish, roll back (ADM01) |
| pricing_editor.demo@records.example | pricing_editor (Pricing / entitlements editor) | administration | plans, credits plans, credit packs and consumption rules: draft, publish to new checkouts, roll back (ADM02, ADM-PRC-02/03) |
| billing_admin.demo@records.example | billing_admin (Finance / billing administrator) | administration | invoice configuration (ADM-INV-01), orders of every organisation, records bank-transfer payments |
| privacy_admin.demo@records.example | privacy_admin (Privacy administrator) | administration | retention, legal holds and deletion requests of every organisation; runs the sweep; audit log of every organisation |
| support_operator.demo@records.example | support_operator (Support operator) | administration | client workspaces only under an active grant (read-only or prepare); operations view (read) |

Tenant administrators (admin.demo, consultant.demo, contractor.demo) also see their own audit log, grant and
revoke support access, export their organisation's data, set retention and request deletion (7-day hold) under
Audit, privacy, retention and support access.

Roles and capabilities: docs/project/CONTRACTS_ROLES.md; enforced server-side (backend/platform/roles.go).

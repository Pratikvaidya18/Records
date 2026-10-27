# Records — engineering handover

For the next engineering team or coding assistant taking over repair and enhancement of the Records module.
Prepared 27 October 2026 from branch `records/baseline-and-pilot` (repository `Pratikvaidya18/Records`, private).

Owner: Pratik Vaidya, Karma Management Global Consulting Solutions Pvt Ltd. All product decisions go to the owner.

---

## 1. What the product is

**Records** is the statutory registers, records, returns and notice-display module of ComplyMgmt.ai, for Indian labour law.
An employer, a consultant serving many clients, or a contractor uploads payroll, attendance and workforce data once.
Records then:

1. **Checks the data** — mapping of the client's own column names to a canonical schema, then validation rules
   (statutory, logical, arithmetic) in tiers (Free / Basic / Premium / Platinum).
2. **Works out what applies** — for each location, period and establishment type (shop, factory, contractor site, BOCW
   site, plantation, mine, …), which Acts, registers, returns and notices apply, under which appropriate government, and
   under which regime (old Acts until 20-11-2025; the four Labour Codes once a state's final rules are in force; Central
   fallback otherwise; state Shops & Establishments, PT and LWF continue).
3. **Produces the registers** in the prescribed format (PDF via a pinned Chromium, XLSX via template fill), with a
   bundle per location / Act / period, every value traceable to its source cell.
4. **Prepares the returns** — a returns desk over a universe of 377 returns across Acts and states, with portal upload
   files for the ones that have a machine format (EPF ECR, ESIC, PT, LWF), printed forms where the prescribed layout is
   known, and a generic form otherwise.
5. **Produces notices and abstracts for display** — per location, multilingual (Noto Indic fonts), DOCX and PDF, with
   photo proof that each notice is displayed and a renewal cycle.
6. **Controls and evidences everything** — maker ≠ checker approvals bound to the artefact hash, digital (PAdES) or
   hand signing of every register before lock and delivery, an append-only audit trail, secure delivery links with
   receipts, evidence vault, amendments after lock, year-end consolidation.

Around that core: organisation and location onboarding at scale, consultant portfolios, contractor compliance for
principal employers, Karma's managed-service queue, a register builder for authoring formats, an admin panel for
settings, pricing, credits, CMS, privacy and audit, reusable services (validation, reconciliation, document review, AI)
and a chat-first workspace ("MySpace").

**Nothing produced is legally certified.** The build runs on synthetic data only. Payments, e-mail/SMS/WhatsApp and
production e-signing are built but not connected to live providers.

## 2. Access you need (the owner grants these; no credentials are in this document or the repository)

| What | How the owner grants it |
|---|---|
| Source code | GitHub `Pratikvaidya18/Records` (private): add you as a collaborator, or issue a fine-grained token scoped to this repository |
| Working branch | `records/baseline-and-pilot` (the development branch; `main` is moved to it only after a full test run). The old `claude/records-baseline-and-pilot` branch is historical; do not push to it |
| Staging server | Ubuntu 24.04, Docker, staging at `http://151.185.58.150:8088/` under `/home/karma/records-staging`. SSH access is given by the owner; ask for your own key, not a shared password. See `docs/project/STAGING.md` |
| Demo sign-in on staging/dev | `admin.demo@records.example`, `preparer.demo@…`, `reviewer.demo@…`, `auditor.demo@…`, `location.demo@…`, `platform_admin.demo@…` and others, password `demo-password-2026` (synthetic data only, public by design) |

## 3. Stack and layout

- **Backend:** Go 1.24 (module `interim-registers`), ~650 files / ~217k lines. Standard library HTTP; no framework.
- **Frontend:** Vue 3 + Quasar + Vite, ~300 files / ~32k lines. The current app is `frontend/src/v2`.
- **Store:** PostgreSQL 16 (`RECORDS_STORE=postgres`, row-level security per organisation, migrations at start-up) or a
  JSON file store for development (`RECORDS_STORE=file`, default). Generated files (PDF/XLSX/ZIP/evidence) live in a byte
  store under `DATA_DIR`.
- **Rendering:** pinned Chromium (sha256-checked) for PDFs; LibreOffice headless (pinned) for DOCX → PDF notices;
  Tesseract 5.3.4 (pinned) for OCR of scans.
- **Deploy:** `deploy/Dockerfile`, `deploy/compose.yaml` (records + postgres), `deploy/staging/install.sh` (staging with
  Caddy in front).

| Path | What is there |
|---|---|
| `backend/main.go`, `server.go`, `v2wiring.go` | Process start, environment, routing: `/api/v2/` (current API), `/svc/` (reusable services), `/api/` (legacy API), static SPA |
| `backend/platform/` | The product API (~205 files): auth and 2FA, organisations, locations, members and roles, datasets, mapping, validation runs, bundles, approvals, signing, delivery, returns desk and workbench, notices, evidence, admin, billing, settings registry, tours, document review wiring |
| `backend/compliance/` | Validation rule engine (287 rules), applicability resolver, parameters (`params.v1.json`, effective-dated), returns universe and formats (`returns_formats.v1.json`) |
| `backend/library/`, `backend/statutory/` | Register format library (owner pan-India formats + Karma pack), fonts, print plans |
| `backend/render/`, `pdfdoc/`, `signing/` | PDF/XLSX rendering, PDF handling, in-house PAdES signer |
| `backend/returnsout/`, `returns/`, `statfiles/` | Return upload files (ECR, ESIC, PT, LWF), ECR/ESIC parsers and per-worker reconciliation |
| `backend/notices/` | Display notices and abstracts |
| `backend/svc/`, `cmd/records-svc` | Reusable-service framework (`/svc/<name>/v1`, OpenAPI per service, service accounts, signed entitlements, async jobs, signed webhooks) and the standalone service binary |
| `backend/docreview/`, `aisvc/`, `aiclient/` | Document Review engine; open-source AI layer (self-hosted models; AI only suggests) |
| `backend/storage/`, `migrations/`, `cmd/records-pgmigrate` | PostgreSQL store, migrations, file → PostgreSQL migration tool |
| `backend/workforce/` | Shared types (org, dataset, employee, tiers) |
| `backend/interim-registers/`, `formt_*.go`, `application*.go`, `collection_*.go` | **Legacy** first-pilot API (Form T pilot, guided intake). Still served under `/api/`; candidate for removal |
| `frontend/src/v2/` | The current app: `Root.vue`, `nav.js` (menu), `pages/` (45 pages + sub-folders admin, gov, review, settings, o2, docreview, …), `components/`, `tour/` |
| `frontend/src/*.vue` (top level) | **Legacy** pilot screens (Form T, guided intake) |
| `frontend/tests/` (vitest), `frontend/e2e/` (Playwright journeys, 17 scenario suites) | Tests |
| `formats/` | Register/return/notice templates: `source/` (owner pan-India formats by Act), `karma_registers_v1`, `returns_karma_v0.9`, `notices_karma_v1.0`, brand |
| `docs/project/` | Decisions, gaps, tracker, runbook, configuration, storage, services, UAT guide, release report |
| `docs/research/` | Coverage by state, returns formats, validation rules, header dictionary, freshness of legal parameters |
| `docs/design/Records_UI_UX/` | Owner's UI/UX bundle and `MENU_CONFIG.json` (the menu authority, D-013) |
| `qa/` | Independent verifiers (bundle, notices, ECR) and the synthetic look-alike data packs |

## 4. Module by module — what each does and its state

| Area | What it does | State |
|---|---|---|
| Onboarding | Organisation → legal entities → locations (state, pincode, establishment types, registrations, jurisdiction); bulk upload of 10,000+ locations | Built |
| Data upload and mapping | Upload the client's own workbook (xlsx/xls/xlsb/ods/csv, password-protected named), header-row detection, mapping proposals (template → learned synonym → canonical → owner dictionary → ~21,000-label dictionary → curated → AI suggestion), transforms, saved templates, drift on revised files. Limits 50 MB / 512 columns / 100,000 rows, raised per organisation only by Karma (D-028) | Built |
| Validation | 287 rules (130 owner + 157 statutory/logical/arithmetic) in tiers; exact decimal arithmetic; minimum wage, OT, deductions, PF/ESI base, PT/LWF, Code on Wages 50% (hand-off to wages.complymgmt.ai). Memory bounded (~1.2 GB at 250 columns × 100,000 employees) | Built |
| Applicability | Per location / period / establishment type; appropriate government per Act; company, location and contractor layers; overrides with evidence | Built; sphere table awaits legal review |
| Registers | 701+ formats; generation per location/Act/period; bundles; lock; signing enforced (D-025); registers of record kept | Built. **1,113 registers print from owner templates not yet verified against the notified forms** |
| Register builder | Author, check and publish formats (copy from any template, bindings, calculations, tests, effective dates, maker/checker/publisher) | Built |
| Returns | 377-return universe; calendar; workbench with prefill; portal files for EPF ECR, ESIC, PT (KA, MH), LWF (MH); printed forms | **Only 24 of 377 have a prescribed format**; 353 use a generic form because the notified form text was not obtained (`docs/research/RETURNS_FORMATS.md`) |
| Notices | Abstracts and display notices per location, multilingual, DOCX/PDF; display proof photos, renewal cycle | Built |
| Review and delivery | Maker ≠ checker approvals bound to artefact hash; information requests; signing (PAdES or hand-signed scan); delivery links and e-mailed pack links serve the signed pack with a signatures manifest | Built |
| Amendments, year-end | Amendment after lock linked to the original; year-end consolidation of 12 monthly runs | Built |
| Contractor compliance | Principal-employer view across contractor tenants, document checks, challan reconciliation (ECR/ESIC parsed per worker), RAG per contract/site/month | Built |
| Document Review service | Checklist, format, completeness, cross-document reconciliation (attendance ↔ wages ↔ ECR/ESIC, ghost and left-out employees), figures; 3 rounds then human auditor | Built; AI classifier hook not yet wired |
| Reusable services | Validation, Reconciliation, Document Review, AI at `/svc/<name>/v1` | Built; jobs and idempotency are in memory (single instance) |
| AI | Self-hosted open-source models: chat answers with citations, mapping assist, allowance classification, vision OCR; AI only suggests (D-026) | Partly pushed; latest work is in `patches/` in the archive (§9) |
| Admin | Settings registry (org → environment → platform → default, maker-checker on sensitive keys), providers, upload limits, pricing, credits, invoices, CMS, guided-tour editor, audit log, privacy/retention, support access | Built |
| Billing | Credits, plans, Razorpay adapter | Test mode only (no live account) |
| Messaging | E-mail, WhatsApp, SMS reminders | Outbox only; nothing is sent until providers are approved |
| 2FA | TOTP with recovery codes; prompts, does not block (D-027) | Built |
| Guided tours | Spotlight tours (end-to-end and per area), admin-editable, progress per user | Built |
| Training videos | Narrated video per user journey | In progress; pipeline in `patches/`, videos not yet produced |

## 5. Known problems — where to start repairing

The owner's own assessment: **"a lot of issues in the code and presentation, and overall it looks confusing."** Our
honest view of the causes:

1. **Too many screens and an overloaded menu.** About 45 top-level pages plus sub-areas, built by parallel workstreams.
   Several journeys can be reached in more than one way (classic mapping vs template upload; Bundles vs Inspection pack
   vs Quick bundles; Returns overview vs Returns desk vs Returns workbench). Start with an information-architecture pass:
   one obvious path per job, hide advanced screens behind role and plan, merge duplicates.
2. **Inconsistent presentation.** Different workstreams used different card, table, button and wording patterns.
   A design-system pass (shared components, spacing, typography, one tone of voice) is needed. A tablet/phone layout
   check exists (`frontend/e2e/layout-responsive.spec.js`); keep it green.
3. **Legacy code still served.** The first pilot (Form T, guided intake: `backend/interim-registers`, `backend/formt_*`,
   `application*.go`, `collection_*.go`, top-level `frontend/src/*.vue`) is still routed under `/api/` and `/`. Remove or
   isolate it once confirmed unused by the v2 app.
4. **`backend/platform` is very large** (~205 files in one package). Split by domain (org, data, validation, outputs,
   review, returns, admin) behind interfaces; this will also make tests faster (the package takes ~9 minutes).
5. **Content gaps, not code gaps:** 353 returns without a prescribed format; 1,113 registers not verified against
   notified forms; official state forms missing for J&K, Ladakh and several north-eastern states (GAPS PG-28). These
   need the gazette/rules PDFs from the owner's library and a person to verify each in the editor.
6. **Owner decisions pending:** brand orange contrast (PG-10), conflicts between the owner's sheets and the rules
   (UP Factories Forms 21/22 dates, AP Form-B date, gratuity Form A vs L, ID Act Form P), Maharashtra PT due date,
   Central Code date, legal review of outputs.
7. **Operational limits:** service jobs/idempotency in memory; staging is plain HTTP on port 8088 behind the server's
   existing nginx (needs a domain and TLS); Document Review not in the separate `records-svc` binary.

Full lists: `docs/project/GAPS_AND_BLOCKERS.md`, `docs/project/TRACKER.md`, `docs/project/RELEASE_REPORT.md`.

## 6. Run it

```sh
# API (development, file store)
cd backend && go build -buildvcs=false -o /tmp/records-api .
RECORDS_DEVELOPMENT_MODE=synthetic-only DATA_DIR="$(mktemp -d)" RECORDS_PDF_ENGINE=chromium \
RECORDS_CHROMIUM_PATH=/abs/chrome RECORDS_CHROMIUM_SHA256="$(sha256sum /abs/chrome | cut -d' ' -f1)" \
RECORDS_SOFFICE_PATH=/abs/soffice.bin RECORDS_SOFFICE_SHA256="$(sha256sum /abs/soffice.bin | cut -d' ' -f1)" \
/tmp/records-api                      # 127.0.0.1:8080

# Frontend
cd frontend && npm ci && npm run dev  # 127.0.0.1:5173, proxies /api

# Everything in containers (PostgreSQL): see deploy/compose.yaml; staging: deploy/staging/install.sh
```

Details: `docs/project/RUNBOOK.md`, `docs/project/STAGING.md`, `docs/project/STORAGE.md`, `docs/project/CONFIGURATION.md`.

## 7. Test it

```sh
cd backend && go vet ./... && go test -p 1 -timeout 90m ./... \
  -skip 'TestApplicationRealRendererSyntheticSequence|TestApplicationGoPrivacy'
cd frontend && npx vite build && npx vitest run --maxWorkers=1 --no-file-parallelism
# Browser journeys (API + Vite running):
RECORDS_E2E_CHROMIUM=/abs/chrome RECORDS_E2E_CHROMIUM_ARGS=--disable-dev-shm-usage npx playwright test
# Independent checkers:
python3 -I qa/verify_bundle.py …   python3 -I qa/verify_notices.py …   python3 -I qa/verify_ecr.py …
```

Last known results (27 Oct 2026, separate runs on recent tips, not one final run): Go platform + internal suites pass in
one full run; vitest 806/806; browser golden journey 12/12; walkthrough 12/12; tours and layout checks pass. The full
from-scratch release run on the final tip has **not** been done yet. PostgreSQL tests need
`RECORDS_TEST_PG_DSN_FILE` pointing at a disposable database (run as a non-superuser so row-level security is real).

## 8. Rules the owner has set — keep them

- **Synthetic data only** in this build. Real client files must never be committed or recreated (D-019).
- **Every register and return in its prescribed statutory format**; never present a generic form as prescribed.
- **Everything configurable from the frontend** (settings registry, register builder, returns form editor, tour editor).
- **AI is self-hosted open source, offered as a reusable service, and only suggests** — never decides (D-026).
- **Reusable services** go through `backend/svc` (`/svc/<name>/v1`, OpenAPI, service accounts).
- **Signing is enforced** before lock and delivery (D-025); the signed register is the register of record.
- **No sending** of e-mail/SMS/WhatsApp, no live payments, no government filings, no public deploy, no vendor accounts or
  credentials without the owner's written permission.
- **Integrity pins stay** (Chromium, LibreOffice, Tesseract, fonts checked by sha256); do not weaken them.
- **Do not run the held PyMuPDF renderer** (D-004).
- Commits are authored as the owner's identity with no tool or assistant names in commits, code or documents.
- Decision log: `docs/project/DECISIONS.md` (D-001 … D-028). Add a decision entry for any change of direction.

## 9. What is in the archive

`records-code-<commit>.zip` contains:

| Item | Contents |
|---|---|
| `Records/` | The full repository at the commit named in the file name (code, formats, docs, evidence, tests, deploy). No credentials, no client data, no `node_modules`, no build outputs |
| `Records.bundle` | A git bundle of the full history of `records/baseline-and-pilot` (`git clone Records.bundle Records`) |
| `patches/ai-work-unpushed.patch` | AI layer work not yet pushed (answer grounding, screenshots, AI.md updates) |
| `patches/training-videos-unpushed.patch` | Training-video pipeline in progress (`tools/training_videos/`, scripts per journey); videos not yet rendered |
| `ENGINEERING_HANDOVER.md` | This document |

Apply a patch with `git apply --3way patches/<name>.patch` on a checkout of the same commit.

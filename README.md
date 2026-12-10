# ComplyMgmt.ai Records

Records is the statutory registers, returns and notices module of ComplyMgmt.ai. A company, consultant or
contractor uploads its payroll, attendance and workforce data once; Records checks it, works out which
registers, returns and notices apply to each location, and produces them in the prescribed formats with an
evidence trail.

**Owner:** Pratik Vaidya, Karma Management Global Consulting Solutions Pvt Ltd.
**Stack:** Go API, Vue 3 / Quasar / Vite frontend, PostgreSQL. Staging
(`https://staging.karmamgmt.in/records`) runs the API against PostgreSQL.
A laptop without `RECORDS_STORE=postgres` still starts on the file store.
**Data on a developer machine:** synthetic only. Do not load a real employee
file into a laptop build.

## What the product does

| Journey | What happens | Where in the code |
|---|---|---|
| Onboard | Organisation, then each location with state, establishment type and weekly off (5-day, 6-day or staggered). A client site or remote group can be merged, by hand, into the establishment that keeps the registers. | `backend/workforce/muster.go`, `backend/platform/onboarding*.go` |
| Upload data | The Records workbook, or the client's own columns. Synonyms match first, the user confirms the rest, and the map is saved as that company's template. A leave register paints the muster. | `backend/platform/input.go`, `backend/workforce/muster.go` |
| Validate | Starter, basic, premium and platinum. An identity or blood-group problem is an advisory and does not stop the register. A statutory failure stops it unless the preparer ticks print anyway. | `backend/compliance/rules_*.go`, `backend/compliance/advisory.go` |
| Applicability | Per location, period and establishment type: which Acts and formats apply; old law up to 20-11-2025, Labour Code formats once a state's rules are in force, Central fallback otherwise; S&E, PT and LWF continue | `backend/compliance/resolve*.go` |
| Registers | 701 formats (432 owner pan-India formats + 269 Karma pack formats); PDF via pinned Chromium, XLSX via template fill; Karma K watermark on prints; ZIP bundles by location, zone, Act, inspection type, period range | `backend/library`, `backend/statutory`, `backend/platform/bundles.go` |
| Returns | Returns calendar with sources; ECR (EPF), ESIC, PT and LWF upload files | `backend/compliance/returns_pack.go`, `backend/returnsout` |
| Notices | Abstracts and display notices per location, multilingual (Noto Indic fonts), DOCX + PDF | `backend/notices` |
| Review | Maker ≠ checker approvals bound to the exact artefact hash, missing-information requests, secure delivery links with receipts | `backend/platform/approvals.go`, `info_requests.go`, `delivery.go` |
| MySpace | Chat-first workspace (rule-based NLP); menu and right-rail clicks drive the chat | `frontend/src/v2/assistant.js`, `chat.js` |
| Governance | Register builder (columns, bindings, calculations, scope, test, release), rule sandbox, releases | `backend/platform/gov_*.go`, `frontend/src/v2/pages/gov` |
| Managed service | Karma service queue, time-bound support-access grants, returns workbench | `backend/platform/service*.go`, `workbench.go` |
| Client engagement | Scope of work (1,500 characters, line breaks kept) and an optional scope-page file with commercials masked | `backend/platform/portfolio_scope.go`, `frontend/src/v2/org/ClientEngagement.vue` |
| Daily wages | A client setting turns a daily rate, or amounts paid each day, into the monthly figure without replacing a month already sent | `backend/workforce/wagegrain.go`, `frontend/src/v2/org/WageStructure.vue` |
| Administration | Users and roles, audit log, credits, pricing, invoices, CMS, privacy export/delete | `backend/platform/admin_*.go` |

Roles and capabilities are enforced on the server. The sidebar follows the owner's `MENU_CONFIG`
(`docs/design/Records_UI_UX`).

## Run it

Requirements: Linux, Go ≥ 1.23, Node 22.22.2+ or 24.15+, Python 3 with openpyxl, Chromium (Playwright's build
works), LibreOffice (for notice PDFs), poppler-utils (for the verifiers). Do not install PyMuPDF (held, D-004).

```sh
# API
cd backend
go build -buildvcs=false -o /tmp/records-api .
RECORDS_DEVELOPMENT_MODE=synthetic-only DATA_DIR="$(mktemp -d)" \
RECORDS_PDF_ENGINE=chromium \
RECORDS_CHROMIUM_PATH=/abs/path/chrome RECORDS_CHROMIUM_SHA256="$(sha256sum /abs/path/chrome | cut -d' ' -f1)" \
RECORDS_SOFFICE_PATH=/abs/path/soffice.bin RECORDS_SOFFICE_SHA256="$(sha256sum /abs/path/soffice.bin | cut -d' ' -f1)" \
/tmp/records-api            # listens on 127.0.0.1:8080

# Frontend (second terminal)
cd frontend && npm ci && npm run dev    # http://127.0.0.1:5173
```

Or one container: `docker compose -f deploy/compose.yaml -f deploy/compose.dev.yaml up --build`, then http://localhost:8080 (the dev override allows the session cookie over plain HTTP; `compose.yaml` alone sets it HTTPS-only).

Demo sign-in on a developer machine is still the synthetic company. Staging
sign-in credentials are held privately; ask the owner for them. Each Karma
desk seat has its own password and there is no shared desk password; see
[docs/security/STAFF_PASSWORD_ROTATION.md](docs/security/STAFF_PASSWORD_ROTATION.md).

The seeded demo accounts take their password from the environment:
`RECORDS_DEMO_PASSWORD`. When it is unset, a random password is generated at
start-up and is not logged, so set the variable if you need to sign in to a
seeded demo account. A Karma desk seat that does not exist yet is created with
the one-time `RECORDS_DESK_INITIAL_PASSWORD`, or an unusable random password
when that is unset; an existing seat's password is never changed at start-up.

What is still open is listed in [STATUS.md](STATUS.md).

## Test it

```sh
cd backend && go vet ./... && go test ./...
cd frontend && npm run build && npx vitest run
# Browser journeys (API + Vite running):
RECORDS_E2E_CHROMIUM=/abs/path/chrome npx playwright test
# Independent checkers (no application code):
python3 -I qa/verify_bundle.py ...   python3 -I qa/verify_notices.py ...   python3 -I qa/verify_ecr.py ...
```

Full commands: [RUNBOOK.md](docs/project/RUNBOOK.md).

## Evidence

| Folder | Contents |
|---|---|
| [docs/evidence/product-e21f62c](docs/evidence/product-e21f62c) | Walkthrough video (8:35, 67 chapters), screenshots, Go/vitest/E2E outputs, bundle verifier 109/109, notices verifier PASS |
| [docs/evidence/phase2](docs/evidence/phase2) | Phase-2 screen captures (desktop and mobile) and E2E step captures per workstream |
| [docs/evidence/pilot-491ad49](docs/evidence/pilot-491ad49) | Earlier pilot (Form XVII mapping) video |
| [docs/evidence/v2](docs/evidence/v2) | v2 build evidence and independent bundle verification |

## Project documents

- [docs/project/TRACKER.md](docs/project/TRACKER.md) — delivery tracker: done, in progress, left, needs the owner
- [STATUS.md](STATUS.md) — what is done, what is in progress, what is blocked
- [docs/project/ENGINEERING_STANDARDS.md](docs/project/ENGINEERING_STANDARDS.md) — code, security and latency standards
- [docs/project/DECISIONS.md](docs/project/DECISIONS.md) — decision log
- [docs/project/GAPS_AND_BLOCKERS.md](docs/project/GAPS_AND_BLOCKERS.md) — open gaps and owner actions
- [docs/project/CONTRACTS_PHASE2.md](docs/project/CONTRACTS_PHASE2.md), [SITEMAP_CROSSWALK.md](docs/project/SITEMAP_CROSSWALK.md) — screen-by-screen build plan
- [docs/project/WORKLOG.md](docs/project/WORKLOG.md) — durable work log
- [docs/research/PLACES_AND_PEOPLE.md](docs/research/PLACES_AND_PEOPLE.md) — which place is an establishment, how a user merges a client site or a remote group, and who is left off an employment register

## Limits

Outputs are prepared drafts, not legally certified. Records does not file returns. Payments run in test mode
until the owner connects a live gateway account. Labour Code formats for a state are used only once its
final rules are recorded.

## Source and licensing

Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
Third-party components keep their own licences: [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md),
[DEPENDENCIES.md](DEPENDENCIES.md), [EXCLUSIONS.md](EXCLUSIONS.md), [MANIFEST.json](MANIFEST.json).
No credentials, client records, live databases or compiled executables belong in this repository.

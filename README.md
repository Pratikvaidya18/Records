# ComplyMgmt.ai Records

ComplyMgmt.ai Records prepares Indian statutory labour compliance documents. A company, a consulting
firm or a contractor uploads its payroll, attendance and workforce data once. Records checks the data,
works out which registers, returns, notices and abstracts apply to each location and period, and
produces them in the prescribed formats with a full evidence trail.

Records is owned by Karma Management Global Consulting Solutions Pvt Ltd.

## What Records does

- **Statutory registers.** Employment, wage, attendance, muster and other registers under the Labour
  Codes and the continuing state laws (Shops & Establishments, Professional Tax, Labour Welfare Fund),
  for establishments across all Indian states and union territories. Old-law formats apply up to
  20 November 2025; Labour Code formats apply once a state's rules are in force.
- **Returns.** A returns calendar with sources, and prepared upload files for EPF (ECR), ESIC,
  Professional Tax and Labour Welfare Fund. Records prepares returns; filing is recorded by the user.
- **Notices and abstracts.** Display notices and abstracts for each location, in English and Indian
  regional languages, as DOCX and PDF.
- **Data intake and mapping.** Upload the Records workbook or a client's own spreadsheet. Column
  synonyms are matched automatically, the user confirms the rest, and the mapping is saved as that
  company's template.
- **Validation.** Identity and formatting issues are raised as advisories; statutory failures stop a
  register unless the preparer explicitly chooses to print anyway.
- **Multi-role compliance workspace.** Companies, consultants, contractors, client HR, approvers,
  auditors and Karma operators each see the menus and actions their role allows. Roles and
  capabilities are enforced on the server.
- **Review and delivery.** Maker–checker approvals bound to the exact output, requests for missing
  information, and secure delivery links with receipts.
- **Register Editor.** Build or change a register, return or notice format for one client or for
  everyone. Start from a library format or a blank layout, import an existing Excel (.xlsx),
  Word (.docx), PDF or HTML register, arrange columns on a drag-and-drop canvas, preview the real
  rendered output, and publish through review and approval.
- **SMERA compliance assistant.** A chat-first workspace that guides users through the menus and
  answers questions about their records and compliance tasks.
- **DPDP privacy controls.** Retention settings, data export and deletion, session controls and an
  audit log to support obligations under the Digital Personal Data Protection Act, 2023.

Outputs are prepared drafts. They are not legally certified, and Records does not file returns with
any authority.

## Current status

As of 14 December 2026, `2bcae11` was deployed to staging at 13:47:15 IST on 14 December 2026, by stop-then-start, and the deploy passed its checks. `main` is now `2bef9f2`, which adds only documentation. It is not deployed to staging, and it changes nothing the program runs except the Help text, so deploying it is optional. Since the 12 December documentation, `main` gained:

- the modular structure (domain packages in `backend/internal/` and large files split by responsibility);
- Tamil Nadu IR Form II and OSH&WC Forms XVIII-E and XVIII-F as fixed-row, one-page hand-entry copies (25, 13 and 13 rows);
- a fix for the failed `/api/v2/me` call when a signed-out visitor opens Help;
- sign-in limiter state in Postgres, durable last-seen times and six indexes (Phase 2 step 1);
- a sign-in speed fix: staging median 8.92 s before, 2.41 s after.
- object storage for generated files (`6c86c8c`, `d38b2e2`, `faf1ac7`), which does nothing unless its settings are set, and moves notice-pack state to Postgres;
- the split of the platform document (`a0eef81`, `2bcae11`): sessions, users and several side stores in their own Postgres tables.

Both are live on staging since 13:47 IST on 14 December 2026; the object storage settings are unset, so generated files stay on disk. See [Architecture](docs/ARCHITECTURE.md#shared-state-and-running-more-than-one-server-phase-2).

## Architecture

| Layer | Technology | Responsibility |
|---|---|---|
| API | Go (a modular monolith) | Authentication, roles, intake, mapping, validation, applicability, generation, approvals, administration |
| Web app | Vue 3, Quasar, Vite | Role-based workspace, Register Editor, Help Centre, SMERA assistant |
| Database | PostgreSQL (file store for local development) | Tenant data, the platform document, audit trail, sign-in limiter state |
| PDF pipeline | Pinned Chromium for registers; LibreOffice for notice PDFs; Noto fonts for Indic scripts | Rendering prescribed formats |

```
frontend (Vue 3 / Quasar)  ──HTTP──▶  backend (Go API)  ──▶  PostgreSQL
                                            │
                        ┌───────────────────┼───────────────────┐
                        ▼                   ▼                   ▼
                 format library      compliance rules     Chromium / LibreOffice
              (backend/library)    (backend/compliance)      PDF rendering
```

## Quick start

Requirements: Linux, Go 1.26 or later, Node 22.22.2+ or 24.15+, Python 3 with openpyxl,
Chromium, LibreOffice (for notice PDFs) and poppler-utils.

```sh
# API (listens on 127.0.0.1:8080)
cd backend
go build -buildvcs=false -o /tmp/records-api .
RECORDS_DEVELOPMENT_MODE=synthetic-only DATA_DIR="$(mktemp -d)" \
RECORDS_PDF_ENGINE=chromium \
RECORDS_CHROMIUM_PATH=/abs/path/chrome RECORDS_CHROMIUM_SHA256="$(sha256sum /abs/path/chrome | cut -d' ' -f1)" \
RECORDS_SOFFICE_PATH=/abs/path/soffice.bin RECORDS_SOFFICE_SHA256="$(sha256sum /abs/path/soffice.bin | cut -d' ' -f1)" \
/tmp/records-api

# Web app (second terminal) — http://127.0.0.1:5173
cd frontend && npm ci && npm run dev
```

Or run everything in one container:
`docker compose -f deploy/compose.yaml -f deploy/compose.dev.yaml up --build`, then open
http://localhost:8080.

Use synthetic data only on a developer machine. Configuration, environment variables and the full
command reference are in [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).

## Tests

```sh
cd backend && go build ./... && go vet ./... && go test ./...
cd frontend && npm run build && npx vitest run
```

## Repository layout

| Path | Contents |
|---|---|
| `backend/` | Go API and domain packages (`platform`, `compliance`, `library`, `statutory`, `notices`, `editor`, `workforce`, `returnsout`, `privacy`, `storage`), and `internal/identity` and `internal/dpdp` |
| `frontend/` | Vue 3 / Quasar web application, unit tests and Playwright journeys |
| `formats/` | Statutory format catalogue and templates |
| `deploy/` | Container image and Docker Compose files |
| `tools/` | Catalogue build and maintenance scripts |
| `qa/` | Independent output checkers that do not use application code |
| `docs/` | Developer, architecture, security and research documentation |
| `.github/` | Continuous integration workflow and pull request template |

## Documentation

- [Product overview](docs/PRODUCT_OVERVIEW.md) — capability map and mind map
- [Architecture](docs/ARCHITECTURE.md) — components, data flow and package responsibilities
- [Workflows](docs/WORKFLOWS.md) — monthly statutory cycle and Register Editor workflow diagrams
- [User journeys](docs/USER_JOURNEYS.md) — role-by-role journey diagrams
- [Development guide](docs/DEVELOPMENT.md) — local setup, configuration and testing
- [Contributing](docs/CONTRIBUTING.md) — branches, commits, checks and pull requests
- [User guides](docs/USER_GUIDES.md) — in-app Help Centre and the End-User Manual
- [Database architecture](docs/database-architecture.md) — shared database, billing and coverage model, with the December 2026 update
- [Modular architecture plan](docs/architecture/layer2-modular-plan.md) and [Phase 2 next steps](docs/architecture/phase2-next.md) — module boundaries, scale readiness, object storage and the document split
- [Runbook](docs/project/RUNBOOK.md) — development run, staging deploy and rollback, check rounds
- [Decision log](docs/project/DECISIONS.md) and [delivery tracker](docs/project/TRACKER.md)
- [Security notes](docs/security) — staff password rotation and TOTP secret storage
- [Engineering standards](docs/project/ENGINEERING_STANDARDS.md) — code, security and latency standards
- [BRD/PRD and as-built status](docs/handover/PRODUCT_BRD_PRD.md) — requirements baseline and December 2026 as-built status

## Licence

Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
Third-party components keep their own licences; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)
and [DEPENDENCIES.md](DEPENDENCIES.md). No credentials, client records, live databases or compiled
executables belong in this repository.

# Architecture

ComplyMgmt.ai Records is a multi-tenant web application that prepares Indian statutory labour
compliance documents: registers, returns, notices and abstracts. It has a Go API, a Vue 3 / Quasar
single-page frontend and a PostgreSQL database. Documents are rendered to PDF and PNG by a pinned
headless Chromium build (registers) and LibreOffice (notices and abstracts).

This document describes the high-level system architecture, the technical architecture and how both
align with the product requirements in [the BRD/PRD baseline](handover/PRODUCT_BRD_PRD.md).

## High-level system architecture

```mermaid
flowchart LR
    subgraph Client["Web client"]
        SPA["Vue 3 / Quasar SPA<br/>role-based workspace, Help Centre, SMERA assistant"]
        CANVAS["Register Editor<br/>visual drag-and-drop canvas"]
    end

    subgraph API["Go API server"]
        AUTH["Authentication and sessions"]
        RBAC["Roles, capabilities and<br/>multi-tenant isolation"]
        INTAKE["Intake and column mapping"]
        RULES["Statutory rule engine<br/>applicability and validation"]
        GEN["Register generation"]
        RET["Returns engine"]
        NOT["Notices and abstracts engine<br/>regional languages"]
        EDIT["Register Editor services<br/>import, drafts, preview, publishing"]
        SMERA["SMERA assistant"]
        APPR["Review, download approval gate<br/>and delivery"]
        DPDP["DPDP privacy layer<br/>retention, export, deletion"]
        ADMIN["Administration, billing and audit"]
    end

    subgraph Data["Data and storage"]
        PG[("PostgreSQL<br/>tenant-scoped data, audit trails,<br/>download approvals, versioned templates")]
        VAULT[("Storage and Evidence Vault<br/>source files, generated outputs, receipts")]
    end

    subgraph Render["Rendering pipeline"]
        CHROMIUM["Headless Chromium<br/>register PDF and PNG"]
        LO["LibreOffice<br/>notice and abstract DOCX to PDF"]
        FONTS["Noto Indic fonts"]
    end

    SPA -- "HTTPS / JSON" --> AUTH
    CANVAS -- "HTTPS / JSON" --> EDIT
    AUTH --> RBAC
    RBAC --> INTAKE --> RULES
    RULES --> GEN
    RULES --> RET
    RULES --> NOT
    RBAC --> SMERA
    RBAC --> DPDP
    RBAC --> ADMIN
    GEN --> APPR
    RET --> APPR
    NOT --> APPR
    EDIT --> GEN
    GEN --> CHROMIUM
    EDIT --> CHROMIUM
    NOT --> LO
    CHROMIUM --- FONTS
    LO --- FONTS
    INTAKE --> PG
    APPR --> PG
    ADMIN --> PG
    DPDP --> PG
    INTAKE --> VAULT
    APPR --> VAULT
```

## Components

| Component | Location | Responsibility |
|---|---|---|
| Internal domain modules | `backend/internal/identity`, `backend/internal/dpdp` | Rate windows and limiter interface; DPDP retention and erasure rules. See Module structure below |
| HTTP API and application wiring | `backend/*.go`, `backend/platform` | Routing, sessions, roles and capabilities, organisations, locations, uploads, approvals, delivery, administration |
| Access control | `backend/access` | Roles, granular capabilities and support-access grants |
| Workforce and intake | `backend/workforce` | Workbook intake, column mapping, muster and wage rows, daily-wage calculation |
| Compliance rules | `backend/compliance` | Validation packs, advisories, applicability by state, establishment type and period, returns calendar |
| Format library | `backend/library`, `formats/` | Statutory format catalogue, state formats and the Karma format pack |
| Statutory rendering | `backend/statutory`, `backend/render` | Register layout, fonts and PDF/PNG rendering |
| Notices and abstracts | `backend/notices`, `backend/abstracts` | Multilingual display notices and abstracts (DOCX and PDF) |
| Returns output | `backend/returnsout` | EPF ECR, ESIC, Professional Tax and Labour Welfare Fund files |
| Register Editor | `backend/editor` | Draft formats, imports (.xlsx, .docx, .pdf, .html), canvas layout, preview, review and publishing |
| Privacy | `backend/privacy` | DPDP retention, export and deletion |
| Storage | `backend/storage`, `backend/migrations` | PostgreSQL persistence and schema |
| Web application | `frontend/src` | Role-based workspace, Register Editor, Help Centre, SMERA assistant |
| Deployment | `deploy/` | Container image and Docker Compose files |

## Module structure and architecture decision

Records is a **modular monolith**. One Go program serves the API, and the code inside it is divided into
modules with one-way dependencies. The order of work is:

1. **Modular monolith first.** Split the code into modules the compiler can check. No behaviour change.
2. **Phase 2, scale readiness.** Move state that lives in process memory or in one big document into Postgres,
   so that more than one API server can run safely.
3. **Extract only heavy services.** An example is a PDF render worker. There are no microservices.

| Package | Role |
|---|---|
| `backend/platform` | HTTP handlers, authorisation, the repository port, the file and Postgres stores, and most domain logic. It is the composition layer and is still one large package. |
| `backend/internal/identity` | Standard library only: the sign-in sliding window, the `RECORDS_LOGIN_RATE_LIMIT` parser, device and IP helpers, the HSTS value, and the `LimiterStore` interface. |
| `backend/internal/dpdp` | Standard library and `workforce`: the DPDP retention policy and bounds, subject references, pseudonyms, erasure confirmation, dataset holds and anonymisation. |
| `backend/workforce`, `compliance`, `library`, `statutory`, `notices`, `returnsout`, `editor`, `privacy`, `storage` | Domain packages as listed under Components. |

Rule for every module under `internal/`: it imports only the standard library, `workforce` and lower modules, and
never imports `backend/platform`. The target modules (identity, tenant, ingestion, registers, render), the
Phase 1 file splits and the remaining gaps are in
[layer2-modular-plan.md](architecture/layer2-modular-plan.md).

## Shared state and running more than one server (Phase 2)

What the sign-in fix (`9435345`) put on `main`:

- **Limiter state in Postgres.** The sign-in sliding window, the consecutive-failure lockout and the shared-link
  limiter use `identity.LimiterStore`. The Postgres implementation is `records.rate_limit` (UNLOGGED, global, no
  tenant column, keys stored as SHA-256 digests). Without a database the store is in memory, as before.
- **Durable last seen.** `records.user_session.last_seen_at` is stored, so last-seen times survive a restart.
- **Indexes.** Six secondary indexes for session, group-link, month-fact and employee lookups (`backend/storage/scale.sql`).
- **Cheaper saves.** `projection_sig.go` fingerprints each tenant's core rows and issued-output rows and skips a
  section that has not changed since the process's last committed save. A sign-in rewrites one tenant's core
  rows and no outputs.

Merged on 14 December 2026 and deployed to staging at 13:47 IST the same day (staging runs `2bcae11`; `main` is `2bef9f2`, documentation only):

- **Object storage** (`faf1ac7`): an artefact store on S3, Cloudflare R2, MinIO or a shared directory behind the
  existing `ArtifactStore`, with tenant-prefixed keys and no change unless it is configured. Notice-pack state is
  in `records.notice_state`.
- **Document split** (`a0eef81`, `2bcae11`): writes take a row lock on the document. Sessions are in
  `records.user_session`, work contexts in `records.work_context`, users in `records.app_user`, feedback,
  weekly-off policy, access grants, custom roles and alerts in `records.tenant_doc`, and the admin audit chain in
  `records.admin_audit_event` and `records.admin_audit_head`. A sign-in no longer saves the document.

Both are described in [phase2-next.md](architecture/phase2-next.md). Datasets, bundles and returns and some other
sections are still in the document, and every write still saves the remaining document, serialised behind the row
lock. Before this split, every process held the whole `platform_document` in memory and saved it with an
optimistic revision, so a second server's save failed with a revision conflict.

PDF rendering is unchanged: the API starts Chromium for registers and LibreOffice for notices. A separate render
worker is an example of a heavy service that may be extracted later. It is not built.

## Hand-entry reference copies

Some Gazette forms give no usable column headings, or are filled in by hand. They are marked `hand_entry` in the
format catalogue and print as reference copies: the form's grid, a note that entries are made by hand, and empty
ruled rows. The row count is fixed per form in `backend/statutory/hand_entry_rows.go`: Tamil Nadu IR Form II has
25 rows on A4 portrait, and Tamil Nadu OSH&WC Forms XVIII-E and XVIII-F have 13 each on A4 landscape. Each is one
page. Records does not fill these forms from data and does not guess a heading.

## Multi-tenancy and access control

- Every organisation is a tenant. Consultants work across several client organisations, and the
  active client is always shown as the working context.
- Roles give a starting set of capabilities; administrators can grant or remove individual
  capabilities per person. The server enforces every capability, not only the navigation.
- Location users see only the establishments assigned to them. Contractor access is limited to the
  contracts and sites assigned to the contractor.
- Support access by Karma staff is granted for a limited time and recorded in the audit log.

## Request flow

1. The browser loads the Vue application, which calls the API over HTTPS with a session cookie.
2. The API authenticates the session and checks the role, capability and tenant scope required by each route.
3. Uploaded data is parsed, mapped to canonical fields and validated.
4. For each location and period, the compliance rules decide which formats apply.
5. Registers, returns, notices and abstracts are generated and stored with their content hash.
6. When the download gate is on, outputs are released only after a different person approves that exact version.

## Document pipeline

- Register PDFs and page previews are rendered by headless Chromium (`RECORDS_PDF_ENGINE=chromium`).
  The Chromium and LibreOffice binaries are pinned by path and SHA-256.
- Notice and abstract PDFs are converted from DOCX by LibreOffice.
- Indian regional-language text uses the bundled Noto fonts.

## Data stores

PostgreSQL is the production store (`RECORDS_DATABASE_URL`). It holds tenant-scoped data, audit
trails, download approvals and versioned templates. Generated files and preserved source files form
the evidence record for each period. A local developer run without a database URL uses a file store
under `DATA_DIR`. Developer machines use synthetic data only.

The platform state is held as one JSON document (`records.platform_document`, with a revision), and the
relational rows of schema `records` are projected from it in the same transaction. Sign-in limiter state and
last-seen times are in their own tables. Rendered files are still files under `DATA_DIR`. See
[Database architecture](database-architecture.md) and Shared state below.

## Technical and BRD/PRD capability mapping

| Business capability (BRD/PRD) | Module / package | Multi-tenancy and RBAC enforcement | Output artefacts |
|---|---|---|---|
| Tenant and establishment onboarding (R03) | `backend/platform` onboarding, `backend/workforce` | Organisation administrators; locations scoped to the tenant | Organisation, locations, establishment type, weekly off, appropriate government |
| Roles and operating models (R04) | `backend/access`, `backend/platform` | Server-side role and capability checks, location and client scope, audited support access | Users, roles, capability matrix, audit log |
| Intake and source preservation (R05) | `backend/platform` input, `backend/workforce` | Upload rights per tenant and client | Preserved source files, parsed datasets |
| Template and synonym-first mapping (R06) | `backend/platform`, `backend/workforce` | Saved templates belong to the company | Column map, reusable company template |
| Applicability and computation (R09) | `backend/compliance` | Per location, period and establishment type | Applicable Acts and formats |
| Mandatory validation and advisory (R10) | `backend/compliance` | Preparer rights; print-anyway choice recorded | Validation results, advisory report |
| Review and client approval (R12) | `backend/platform` approvals | Maker cannot approve own output | Approval records bound to the output hash |
| Register and return rendering (R13) | `backend/statutory`, `backend/render`, `backend/returnsout`, `backend/library` | Generation rights; tenant data only | Register PDFs, XLSX on approved request, ECR/ESIC/PT/LWF files |
| Notices and abstracts | `backend/notices`, `backend/abstracts` | Generation rights per location | Multilingual DOCX and PDF notices and abstracts |
| Preview and delivery (R14) | `backend/platform` delivery | Download gate; secure delivery links | Download packs, ZIP bundles, delivery receipts |
| Repository and ongoing use (R15) | `backend/platform` evidence and bundles | Read rights by role; auditors read-only | Evidence repository, inspection packs |
| Configuration and publishing (R16) | `backend/editor`, `backend/platform` governance | Separate author, checker and publisher | Versioned formats, releases, rollback |
| Privacy and platform security (R17) | `backend/privacy`, `backend/platform` sessions | Privacy administrators; DPDP controls | Retention settings, data export and deletion records |
| SMERA assistant | `frontend/src/v2`, `backend/platform` MySpace | Answers limited to what the signed-in user may see | Guided actions and answers |

## Further reading

- [Workflows](WORKFLOWS.md)
- [User journeys](USER_JOURNEYS.md)
- [Database architecture](database-architecture.md)
- [Development guide](DEVELOPMENT.md)
- [Engineering standards](project/ENGINEERING_STANDARDS.md)
- [Decision log](project/DECISIONS.md)
- [Modular architecture plan](architecture/layer2-modular-plan.md)
- [Phase 2: scale readiness](architecture/phase2-next.md)
- [Runbook](project/RUNBOOK.md): staging deploys, rollback and recovery

## Multi-tenant topology

```mermaid
flowchart TB
    subgraph Platform["Platform"]
        PA["System Administrator"]
        VH["Karma Vertical Head"]
        KO["Karma Operator<br/>time-bound support access"]
    end

    subgraph Firm["Consultant firm"]
        CA["Consultant Administrator"]
        CP["Consultant Preparer"]
    end

    subgraph T1["Client organisation A (tenant)"]
        A1["Company administrator and HR"]
        A2["Location users<br/>assigned sites only"]
        A3["Client Approver"]
        A4["Auditor<br/>read-only"]
        AD1[("Tenant A data<br/>locations, datasets, outputs")]
    end

    subgraph T2["Client organisation B (tenant)"]
        B1["Company users"]
        BD1[("Tenant B data")]
    end

    subgraph T3["Contractor organisation (tenant)"]
        C1["Contractor Administrator"]
        C2["Contractor Preparer"]
        CD1[("Contractor data<br/>sites and workers")]
    end

    PA --> T1
    PA --> T2
    PA --> T3
    VH --> Firm
    KO -. "only while granted" .-> T1
    CA --> T1
    CP --> T1
    CA --> T2
    A1 --> AD1
    A2 --> AD1
    A3 --> AD1
    A4 --> AD1
    B1 --> BD1
    C1 --> CD1
    C2 --> CD1
```

Each client organisation is a separate tenant. A consultant or Karma user works in one client at a
time, and the active client is shown as the working context. One run never mixes two clients.

## Request and rendering pipeline

```mermaid
sequenceDiagram
    autonumber
    participant U as Browser (Vue 3 / Quasar)
    participant API as Go API
    participant AC as Auth and RBAC
    participant DB as PostgreSQL
    participant RL as Compliance rules
    participant RD as Chromium / LibreOffice
    participant EV as Evidence storage

    U->>API: Request with session cookie
    API->>AC: Validate session, role, capability, tenant scope
    AC-->>API: Allowed or refused
    API->>DB: Read tenant-scoped data
    API->>RL: Resolve applicability and run validations
    RL-->>API: Applicable formats, errors, advisories
    API->>RD: Render register, notice or abstract
    RD-->>API: PDF / PNG / DOCX
    API->>EV: Store output with content hash
    API->>DB: Record audit event and approval state
    API-->>U: Result, preview or download status
```

## Security and tenant isolation

- **Authentication.** Sessions use HTTP cookies; session flags (Secure, SameSite) are configurable by
  holders of the security right. Users can review and sign out other sessions.
- **Authorisation.** Roles provide a starting set of capabilities. Administrators can change
  individual capabilities per person. Every capability is checked on the server.
- **Tenant isolation.** Data access is scoped to the tenant, and for consultants to the clients
  handed to them. Location users see only their assigned sites. A dataset belonging to another
  client is refused as not found.
- **Separation of duties.** A maker cannot approve their own output or request. Format drafts are
  checked by a different person and published by a different person again.
- **Support access.** Karma service staff see a client's workspace only while the client has granted
  time-bound access.
- **Audit.** Sign-in, access changes, approvals, downloads and administrative actions are recorded in
  the audit log.
- **Privacy.** DPDP retention, export and deletion are available to privacy administrators, subject
  to records that must be kept.
- **Secrets.** Credentials and keys are supplied through the environment only and are never stored in
  the repository.

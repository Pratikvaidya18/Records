# UAT testing guide

Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

**Synthetic data only.** This build is a demonstration on a synthetic company. Never upload real employee, payroll, PAN, Aadhaar or bank data, and never point it at a real client's files. Every output is "prepared from client data, not legally certified"; Records does not file returns.

This guide is for a human tester on a UAT server: starting the service with Docker Compose, the demo logins, a checklist per area with the expected result for each step, and where to report what you find. Results for this build: `docs/project/RELEASE_REPORT.md`. A recorded walkthrough of the same areas: `docs/evidence/release-ee499bf/records-product-walkthrough.mp4`.

## 1. Start the service

Requirements: Docker Engine 24 or later with the Compose plugin, 4 CPU, 8 GB RAM, 10 GB free disk.

```sh
git clone <repository> records && cd records
cd deploy
mkdir -p secrets && umask 077
openssl rand -hex 24 > secrets/postgres_password
printf 'postgres://records:%s@postgres:5432/records?sslmode=disable\n' "$(cat secrets/postgres_password)" > secrets/records_pg_dsn
docker compose up -d --build        # PostgreSQL first (health-checked), then Records; about 2 minutes once the base images are cached
docker compose logs -f records      # wait for "Synthetic development API on http://0.0.0.0:8080"
```

- State (accounts, organisations, datasets, bundles, approvals, audit trail, jobs) is in the `postgres` service
  (volume `records-pg`). Records applies its schema migrations itself at start-up. Generated and uploaded files
  (PDF, XLSX, ZIP, evidence) stay in the `records-data` volume. The DSN reaches Records only as a secret file
  (`RECORDS_PG_DSN_FILE`); never put it in `environment:`.
- Moving an existing file-based UAT server to PostgreSQL: stop Records, run
  `docker compose run --rm --entrypoint /app/records-pgmigrate records -data-dir /data/v2 -report /data/pg-migration-report.json`
  (exit status 0 only when every count and hash matched), then start it again. The files are left untouched.

- The service listens on `127.0.0.1:8080` of the UAT host only. Put a TLS reverse proxy (nginx, Caddy) in front of it for testers, then set `RECORDS_SECURE_COOKIES: "true"` in `deploy/compose.yaml`.
- To mark the server as UAT (a banner on every signed-in screen lists the settings that differ from production), add `RECORDS_ENV: "uat"` under `environment:` in `deploy/compose.yaml` or in a `compose.override.yaml`.
- For the signing checks in 3.7 and 3.9: mount a throwaway test certificate and set `RECORDS_SIGN_PROVIDER: "pem"`, `RECORDS_SIGN_CERT_FILE` and `RECORDS_SIGN_KEY_FILE` (see `docs/project/DECISIONS.md`, signing). Never use a real DSC on UAT. Without it, Employee documents says "Signing is off". Signatures are enforced by default (D-025, `signing.enforcement`), so without a certificate a pack can only be locked or delivered once every register has a hand-signed scan.
- Behind a TLS-intercepting proxy the build needs the proxy build args and `--secret id=extra_ca,src=<ca-bundle>` (see the header of `deploy/Dockerfile`).
- Data lives in the `records-pg` (state) and `records-data` (files) volumes. To start again from a clean demo: `docker compose down -v && docker compose up -d`.
- Health check: `curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/api/v2/plans` returns `200` (there is no separate health endpoint).
- Known limitation of the image: LibreOffice is not installed, so display notices are produced as DOCX only (no PDF of each notice). Registers, returns and employee documents print as PDF with the pinned Chromium.

Open `http(s)://<uat-host>/records` in a current Chrome, Edge or Firefox.

## 2. Demo logins

Password for every demo login: `demo-password-2026`. All persons and companies are invented.

| Role | Email | Use |
|---|---|---|
| Company administrator | `admin.demo@records.example` | The whole company workspace: data, runs, registers, returns, people, settings, billing (test mode) |
| Preparer | `preparer.demo@records.example` | Prepares runs, maps files, raises requests and approvals; cannot approve |
| Independent reviewer | `reviewer.demo@records.example` | Decides approvals (maker ≠ checker) |
| Auditor | `auditor.demo@records.example` | Read-only |
| Location user | `location.demo@records.example` | Sees Bengaluru HQ office only |
| Principal employer | `pe.demo@records.example` | Contractor compliance for its client site (Chakan) |
| Contractor administrator | `contractor.demo@records.example` | Monthly documents per engagement; invites contractor users |
| Contractor preparer | `contractor.preparer.demo@records.example` | Contractor organisation, preparing |
| Contractor user (invited) | created in step 3.8.4 | Portal for one engagement only (role `contractor_user`) |
| Consultant administrator / preparer | `consultant.demo@records.example`, `consultant.preparer.demo@records.example` | Consultant organisation with client companies |
| Compliance author / checker / publisher | `author.demo@records.example`, `checker.demo@records.example`, `publisher.demo@records.example` | Register builder, rules, library releases |
| Karma manager / operator | `karma.manager.demo@records.example`, `karma.operator.demo@records.example` | Managed-service operations |
| Platform administrator | `platform_admin.demo@records.example` | Platform settings, pricing, data freshness |

A new organisation can also be created at `/records/sign-up` (3.1).

## 3. Checklist

Record each step as Pass / Fail / Blocked with a note. "Expected" is what the screen must show; anything else is a finding.

### 3.1 Sign-up and onboarding
| # | Step | Expected |
|---|---|---|
| 1 | `/records` → **Sign up**: name, a work email such as `you+uat@example.test`, password twice, organisation name → **Create account** | Onboarding opens with "Your organisation"; your email is shown |
| 2 | Submit sign-up with mismatched passwords | Each field names its problem; nothing is created |
| 3 | Onboarding: add one location with state and type | It appears with its state |
| 4 | Download the onboarding workbook, fill two companies and four locations, upload | A preview with counts (new, updated, unchanged); **Commit** saves; uploading the same file again reports everything unchanged |
| 5 | Upload a workbook with a bad pincode | Rejected with sheet, row and column; nothing saved |

### 3.2 Upload and mapping (admin.demo)
| # | Step | Expected |
|---|---|---|
| 1 | Data → **complete template** | `records-input-template.xlsx` with Locations, Employees, Monthly, Attendance, Events, Accidents, Maternity, Bonus, Notices and README sheets |
| 2 | New register run → **Map fields**; upload a CSV whose first lines are a title and a month, then the column names | The file opens with the column-name row detected; the **Header row** picker lists the first rows with a preview of each |
| 3 | Choose another header row | Columns are re-read; unsaved decisions are cleared |
| 4 | Map two allowance columns to the same component (e.g. Other allowance) | Both show "Adds into … (sum)"; no duplicate error |
| 5 | Map two columns to employee code | "Duplicate field" |
| 6 | Add an organisation synonym; upload again | The column is proposed from "synonym" |
| 7 | Save as a mapping template; upload a revised file with a renamed and a new column | The template is offered with its % match; a drift notice lists the changes; only those columns need a decision |
| 8 | Convert | A dataset whose figures equal the file |

### 3.3 Validation with grouped findings
| # | Step | Expected |
|---|---|---|
| 1 | Run → **Mandatory checks**: demo dataset, a period, Free → **Run validation** | Results: rules by category and family, Not checked (with reasons), Parameters used |
| 2 | Findings | Grouped by severity, then by check; a group shows "N employees" with an export of its rows |
| 3 | Choose Premium on a Free plan | "Premium checks need an upgrade" with **Run Free checks instead** and **Compare plans** (Billing) |
| 4 | Billing → buy Platinum in **test mode** | "No money was charged."; Premium and Platinum checks now run |

### 3.4 Registers and the builder
| # | Step | Expected |
|---|---|---|
| 1 | Workspace overview → Quick bundles | Cards (this month's registers, inspection packs, contractor pack, annual registers) with the number of registers each will produce |
| 2 | Generate a small pack, or Run → Documents for one location and two formats | Progress, then Done or Partial; each register lists pages and missing facts; **Open PDF** and the XLSX work |
| 3 | A register that cannot be printed (layout without data bindings, or blocked by a validation rule) | Shown as blocked with the reason; never an empty register |
| 4 | author.demo → Register builder → **Start from an existing format**, search "Karnataka wages" | Results show each format's status: verified official form, published builder layout or draft |
| 5 | Copy one and change a printed heading | The heading is flagged as legal text; the layout goes to review (checker.demo) before publication |

### 3.5 Returns desk and the form editor
| # | Step | Expected |
|---|---|---|
| 1 | Returns → **Returns queue** | Returns by urgency; filters for location, Act, authority, mode and status; penalty exposure marked "reference only" |
| 2 | Open a return | The workbench: obligation, source, data needed, filing record |
| 3 | Generate the EPF ECR for a month with data | Ready (or ready with warnings); the ECR text file downloads |
| 4 | Return workbench (`/records/workspace/returns/new`) → choose a return → **Edit this form** | The form editor with fields and sources; save makes a version; submit sends it for review |

### 3.6 Approvals
| # | Step | Expected |
|---|---|---|
| 1 | admin.demo or preparer.demo: request approval of a generated pack from reviewer.demo | "Requested by me" shows it pending |
| 2 | Try to approve your own request | Refused: maker and checker differ |
| 3 | reviewer.demo → My approvals → **Decide** → Approve with a note | Approved with the note; downloads of that exact version are released |
| 4 | Change the data, regenerate, try to approve the old version | Refused as superseded, naming what changed |

### 3.7 Missing information, signing and delivery
| # | Step | Expected |
|---|---|---|
| 1 | From a pack, request a missing field (e.g. bank IFSC) from a member | The request lists the employees; the assignee answers in the app |
| 2 | Validate the answers | A new dataset version (v2); the original is unchanged |
| 3 | Regenerate from v2, then **resolve** the request | Resolved, naming the bundle that uses the answers (before regenerating, resolve is refused) |
| 4 | Before signing, try to lock the approved pack or create a delivery link | Refused: "unsigned registers" (409), naming the registers still unsigned |
| 5 | Run → **Delivery** step → *Signed by hand? Upload the scan of the signed pages*: enter "Signed by (name)" and upload a scan (PDF/PNG/JPEG) for one register | That register shows "hand"; the pack stays blocked while others are unsigned |
| 6 | With a test certificate configured: **Sign N registers** | "Signed N register(s) as version 1" (test certificate); registers that only a contractor can sign still need a hand-signed scan |
| 7 | When no register is unsigned: lock, then deliver the pack by link to an external recipient | Lock succeeds; the link page says the registers are signed; the download (`…-signed.zip`) holds each register as its signed copy (digitally signed PDF, or the uploaded scan) and `SIGNATURES-MANIFEST.json` with each register's signature status and hash and the approved ZIP's hash; its SHA-256 is the one on the link page; a receipt is recorded |
| 8 | Inspection pack (`/records/workspace/inspection-packs/new`) → **Registers of record** | Each signed register with how it was signed (digital or hand), the signatory, the keep-until date and a download; a digital one verifies in **Check a signed PDF** |

### 3.8 Contractor compliance
| # | Step | Expected |
|---|---|---|
| 1 | pe.demo → Contractor compliance | By site and by contract, red/amber/green, trend, licences expiring; Report (PDF) and (XLSX) |
| 2 | Open a contract | Checklist items with reasons, PF/ESI expected from wage records, documents to accept or reject |
| 3 | contractor.demo → Contractor portal | Monthly documents per engagement; upload a PDF for one month |
| 4 | contractor.demo → **Invite an external user for one engagement** (e.g. `contractor.user+uat@example.test`, an initial password) | The user is created with role contractor_user |
| 5 | Sign in as that user | Only that engagement is visible |

### 3.9 Employee documents and signing
| # | Step | Expected |
|---|---|---|
| 1 | admin.demo → Employee documents; choose location and period | The applicable documents with the form and why each applies |
| 2 | **Generate N documents** | One PDF per employee and a combined PDF; Aadhaar, bank and PAN show the last four characters only |
| 3 | With a test certificate configured: **Sign as authorised signatory** | Version 2 "signed … (test certificate)"; version 1 kept |
| 4 | **Verify** version 2 | "N of N PDF(s) carry a valid signature over the whole document" |
| 5 | Edit a signed PDF and upload it to **Check a signed PDF** | Reported as changed after signing |

### 3.10 Year-end
| # | Step | Expected |
|---|---|---|
| 1 | Year-end consolidation | Completeness by location and month for the financial year, year-on-year comparison, annual registers and year-end returns |
| 2 | **Build year-end pack** | A pack of the annual registers; months without data are named |

### 3.11 Settings, people and access
| # | Step | Expected |
|---|---|---|
| 1 | admin.demo → Settings and decisions | Groups (tasks and SLA, bundles and uploads, notices, insights, reminders) each with Change and History |
| 2 | Change a sensitive setting | Waits for a second administrator; History shows who, when and why; rollback works |
| 3 | People and access → add a location user without locations | Refused: a location user needs at least one location |
| 4 | Demote or remove the last administrator | Refused |
| 5 | location.demo → Data, Returns, Bundles | Only Bengaluru HQ office; other locations' links answer "not found" |
| 6 | auditor.demo | Read-only: no generate, upload or decide buttons |

### 3.12 MySpace assistant
| # | Step | Expected |
|---|---|---|
| 1 | Ask "returns due this month" and "pf challan kab hai" | A due-dates card |
| 2 | Ask "file pf challan" | The challans module prompt |
| 3 | Ask "registers for blr in sept 2026" | Applicability for Bengaluru, Sep 2026, with a confirm step |

### 3.13 Guided tour
The in-app tours dim the page, put a spotlight on the element each step is about and open the right screen by themselves. Esc closes a tour, the left and right arrow keys move, Tab stays inside the tour card. On a tablet or phone the card moves beside or below the spotlight (a sheet at the bottom or top on a phone).

| # | Step | Expected |
|---|---|---|
| 1 | First sign-in as admin.demo (or a new browser) → MySpace | A "New here? Take the guided tour" card; "Not now" hides it for good for this user, on any device (kept on the server) |
| 2 | Take the tour (from the card, the "Take the tour" button on MySpace, or Help → Guided tours) | "End-to-end: from data to signed registers", 16 steps: welcome, company and group, locations, run periods and locations, applicability, data (demo dataset or upload), classic mapping for other layouts, source review, mapping, validation, generate, review and approval, sign, lock as final, deliver, returns desk. Each step shows "Step x of 16" and opens its own screen |
| 3 | At "Review and approve" | Says approval needs a second person and which demo persona to switch to (reviewer.demo@records.example) |
| 4 | Sign and Deliver with no bundle generated yet | The step says what to do instead (generate one in Documents) and Next still works |
| 5 | Type "start tour", "show me how" or "tour of the returns desk" in the MySpace chat | The matching tour starts |
| 6 | Help → Guided tours → Returns desk / Register builder / Admin settings | Short tours of those areas; the builder tour tells a company administrator to sign in as author.demo |
| 7 | iPad (1024–1366 px) and phone (390 px) | Nothing spills out of the screen; the card is fully visible; with reduced motion turned on, nothing animates |
| 8 | platform_admin.demo (or cms_editor.demo) → Guided tours | Every tour's steps, texts, screen, anchor (data-tour), order and on/off; Preview walks the edited tour in this browser only; Publish changes it for everyone; Restore built-in tours rolls back |

## 4. Reporting issues

Open a GitHub issue in the project repository with the label `uat` (or email the project owner if you have no access), giving:
- the checklist number (e.g. 3.4.2), the login and the time;
- what you did, what you expected and what you saw, with a screenshot;
- for outputs, the bundle, return or request id shown on screen.

Never attach real data. Known gaps are in `docs/project/GAPS_AND_BLOCKERS.md`; check there first.

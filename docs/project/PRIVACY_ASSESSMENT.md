# Privacy assessment — Records (ComplyMgmt.ai)

**Status: DRAFT for the owner's review (2026-10-20). This is an engineering assessment of the system as built. It
is not a compliance certification, a legal opinion or a Data Protection Impact Assessment signed off by counsel.**
It answers BRD R17.01 and feeds R17.02. Every statement about behaviour points to what the code does today; anything
not yet built is listed under open items.

## 1. Scope and operating models

Records prepares statutory registers, returns files and display notices from payroll, attendance and workforce
data that a customer supplies. The organisations that use it:

| Operating model | Who uploads data | Whose employees |
|---|---|---|
| Company / group | the employer's own users | the employer's |
| Consultant | a consultant firm, for each client (entity) | the client employer's |
| Contractor | a contractor, for its contracts at principal employers' sites | the contractor's workers |
| Karma managed service | the client, or Karma operators under a time-bound support grant | the client's |
| Platform | Records staff (CMS, pricing, billing, privacy, operations, support) | none — no payroll access |

All data in the running builds is synthetic (`RECORDS_DEVELOPMENT_MODE=synthetic-only`). The one approved
exception is the owner's live-data regression (DECISIONS D-019): real files processed only inside a private session
container on a separate instance, nothing derived committed, aggregates only, working copies deleted afterwards.

## 2. Data-flow map

```
 Customer users ──(1) intake──▶ API ──(2) storage──▶ DATA_DIR (JSON store, artefacts, audit JSONL)
      ▲                         │
      │                         ├─(3) rendering──▶ pinned Chromium / LibreOffice (local, no network) ──▶ PDF/XLSX/DOCX
      │                         ├─(4) delivery───▶ ZIP download · secure delivery link (expiring, revocable)
      │                         ├─(5) support access ◀── Platform support / Karma operators (grant, read or prepare)
      │                         ├─(6) notifications ─▶ in-app only (email/WhatsApp outbox not sent)
      │                         ├─(7) payments ──────▶ Razorpay (only when keys are configured; order metadata only)
      └──────(8) backups ───────┘  (not built: see open items)
```

1. **Intake.** Uploads of the Records input template (XLSX/CSV, size and cell caps, macros and active content
   rejected), client-format files mapped field by field, the synthetic sample, and onboarding workbooks (companies,
   locations). Identifiers are checked at input: Aadhaar and bank account numbers must arrive masked (e.g.
   `XXXX XXXX 1234`); unmasked values are rejected (Go `TestUnmaskedIdentifiersRejected`).
2. **Storage.** One file store per deployment under `DATA_DIR`: organisation, people, locations and datasets in
   `platform.json`; rendered artefacts under `bundles/` and `returns/`; notices in `notices.json`; alerts in
   `alerts.json`; the audit log as JSONL per organisation per month under `audit/`. Every record carries its
   `org_id`; every read is scoped to the caller's org and, for location users, their locations. No encryption at
   rest is applied by the application (see open items).
3. **Rendering.** Registers, notices and invoices are printed by pinned binaries (sha256 checked) on the same host.
   No data leaves the host for rendering.
4. **Delivery.** The customer downloads ZIPs and files through authenticated, org-scoped endpoints. Secure delivery
   links (workstream B) expire, can be revoked and record receipts. Contractor audience views redact UAN and ESI
   numbers to the last 4 characters and hide date of birth, relatives, address, bank details and wages.
5. **Support access.** Platform support and Karma operators can open a client workspace only under a support grant
   the client administrator creates: scope read or prepare, 1 hour to 30 days, revocable, with the client's own
   auditor or preparer capabilities at most and never administration. Every request made under a grant is written
   to the client's audit log with the person and the grant.
6. **Notifications.** In-app notifications only. The alerts layer prepares an email/WhatsApp outbox, but nothing is
   sent: sending needs the owner's permission and a provider.
7. **Payments.** TEST MODE by default. When Razorpay keys are configured, the gateway receives an order (amount in
   paise, currency, internal receipt id, the org id and intent id as notes) and the payer's email and name as
   checkout prefill. Card, UPI and bank details are entered on Razorpay's checkout, never on Records. Bank-transfer
   invoices are recorded by the platform billing administrator with the bank reference.
8. **Backups.** Not built. A deployment's `DATA_DIR` is the only copy.

## 3. Personal data and minimisation

| Category | Fields (input template and onboarding) | Minimisation applied |
|---|---|---|
| Employee identity | code, name, surname, father/spouse name, gender, date of birth, place of birth, nationality, education, identification marks, blood group | Only fields some statutory register prints; every field optional unless a selected register needs it; blank stays "not supplied" (never defaulted) |
| Employment | date of joining/leaving, termination reason, designation, department, skill category, nature of work, contractor, location | Needed for register applicability and printing |
| Statutory numbers | UAN, PF number, ESI number | Shown in full only where a register prints them; last 4 in contractor audience views |
| Government ID | Aadhaar | Accepted **masked only**; unmasked input rejected |
| Financial | wages, deductions, attendance, leave, overtime; bank name, IFSC, account number | Bank account **masked only**; wages are the substance of the registers |
| Contact | address, permanent address | Printed only where a register requires it |
| Users of Records | name, email, role, last sign-in, password (argon2id hash) | No phone numbers stored for users unless they opt into alert channels |
| Billing | legal name, GSTIN, billing address, billing contacts' names and emails, PO and cost centre | Business data; contacts are not emailed |
| Audit | actor id/email/role, org, route, subject id, status, time, request id | **No request or response bodies**; no payroll values |
| Assistant transcript | each user's MySpace conversation | Per user, per org; cleared with the org's data deletion |

Sensitive personal data in the DPDP sense is not separately defined; Aadhaar and bank details are treated as
high-risk and stored masked. Health data (blood group) is printed only where the register form asks for it.

## 4. DPDP Act 2023 roles and basis for processing

| Operating model | Data Fiduciary (decides purpose and means) | Data Processor |
|---|---|---|
| Company / group | the employer | Karma Management (operating Records) |
| Consultant | the client employer (the consultant is a processor or a co-fiduciary depending on its engagement terms — **owner to confirm per contract**) | Karma Management (sub-processor of the consultant) |
| Contractor | the contractor (employer of its workers); the principal employer for its own statutory duties | Karma Management |
| Karma managed service | the client employer | Karma Management, for both the software and the managed service |
| Platform users and billing contacts | Karma Management | its processors (hosting, payment gateway) |

**Basis.** Employers process employee data to meet obligations under labour laws (registers, returns and notices
that the law requires them to maintain). This fits the DPDP Act's legitimate uses for compliance with law and
employment purposes (s.7) rather than consent; the employer, as fiduciary, gives the notice to its employees.
Records' own users and billing contacts are processed to provide the contracted service. **Counsel to confirm the
s.7 mapping and the notice wording.**

## 5. Retention and deletion as implemented

- **Retention settings per organisation** (ADM04): keep register packs N months and datasets N months (0 = keep).
  A daily sweeper deletes what is older; a dry run lists exactly what the next sweep would delete. Go
  `TestRetentionDryRunHoldAndSweep`.
- **Legal hold**: a platform privacy administrator can place a hold with a reason; held records are listed as
  excluded and never deleted by retention or deletion requests.
- **Organisation data deletion**: requested by the org's administrator with a typed confirmation phrase, executed
  only after a 7-day hold, never under a legal hold or while jobs run. It deletes datasets, packs and their files,
  generated return files, notice data and packs, and chat transcripts. It keeps the account, members, locations,
  orders and invoices (financial records) and the audit log. Go `TestPrivacyDeleteHoldAndLegalHold`.
- **Audit log**: append-only, hash-chained; retained without a period today (open item).
- **Sessions**: 12-hour expiry; expired sessions pruned.
- **Statutory retention**: registers usually must be kept for years by the employer; Records does not decide this
  for the customer, and the default is to keep.

## 6. Rights handling

- **Access and portability**: the organisation's administrator exports a ZIP of all its datasets, pack metadata,
  members (no passwords), locations, retention settings, support grants and audit log, with a SHA-256 manifest.
- **Correction**: data is corrected by uploading a corrected dataset; earlier outputs are never rewritten.
- **Erasure**: organisation-level deletion above. **Not built**: erasure or correction of one employee across
  datasets on request, and a channel for data principals (employees) to raise requests — today requests go to
  their employer, the fiduciary, who acts through the product.
- **Grievance**: no grievance officer contact is published in the product (open item).

## 7. Processors and sub-processors

| Processor | Purpose | Data | Status |
|---|---|---|---|
| Hosting provider | runs the API, storage and renderers | everything in `DATA_DIR` | not selected; current builds run on development containers |
| Razorpay | online payment for credits | order amount, receipt id, org id, payer name and email; card/UPI data stays with Razorpay | adapter built and tested against a fake; no account (GAPS PG-13) |
| Email / WhatsApp provider | reminders and alerts | recipient address or number, reminder text | not selected; nothing is sent |
| SMS/OTP provider | sign-in OTP / MFA | phone number | not selected (G28) |

Each needs a written processing agreement before use.

## 8. Cross-border transfers

None today: no third-party service receives data. Razorpay processes in India. A hosting region outside India, or
an email/WhatsApp provider that stores data abroad, would be a transfer to check against any country restricted
under s.16 of the DPDP Act and against customer contracts.

## 9. AI provider use

None. The MySpace assistant is rule-based and answers from the same API calls as the menus; no customer or
employee data is sent to any AI or model provider. Any future use needs this assessment updated first.

## 10. Security measures relevant to privacy (summary)

argon2id passwords and sign-in lockout; HttpOnly SameSite session cookies and CSRF tokens; every route declares a
capability (test-enforced); tenant isolation and location scoping on the server; masked Aadhaar and bank numbers;
formula neutralisation in CSV exports; pinned renderers without network; tamper-evident audit log with integrity
verification; support access only under time-bound grants. Details: `ENGINEERING_STANDARDS.md`.

## 11. Open items

1. Encryption at rest (PostgreSQL / volume) and in transit behind TLS for every deployment (phase 3).
2. Backups and tested restore, with their own retention and deletion.
3. Audit log retention period and its interaction with deletion requests.
4. Per-employee correction and erasure across datasets; a request channel for data principals via the fiduciary.
5. Privacy notice (product and website), grievance officer details, and breach-notification procedure (Data
   Protection Board and affected principals) with an internal runbook.
6. Processing agreements with the hosting provider, Razorpay and any messaging provider; sub-processor list for
   customers.
7. Hosting region decision and cross-border review.
8. Counsel review of the fiduciary/processor mapping per operating model (especially consultants and Karma
   managed service) and of the basis for processing.
9. Consent-manager or children's data handling: not expected (employees are adults; minors employed under
   labour law exceptions need a review).
10. Real-data operation: today only the D-019 regression under its safeguards; production use needs owner
    approval after items 1–8.

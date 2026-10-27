# Document Review service (workstream DR)

A reusable service that reviews a set of documents uploaded against a checklist by a vendor, contractor or
auditee. Any module (the audit tool, contractor compliance, notices, onboarding and others) calls it through an
API; its user experience is one generic card in MySpace, which also works for an external user invited to a
single submission. Records' own contractor-compliance flow uses it through the same API.

Code: engine `backend/docreview/` (pure, no I/O); service on Z's framework `backend/svc/docreview/` (operations and
OpenAPI document `openapi.json`, served at `GET /svc/docreview/v1/openapi.json`); Records' side
`backend/platform/docreview*.go`; MySpace card `frontend/src/v2/components/docreview/ChatDocReview.vue` and
`frontend/src/v2/docreview.js`.

## 1. Pipeline of one review pass

| Step | What is checked | How | AI? |
|---|---|---|---|
| 1. Completeness | Which required checklist items have a document | The uploader's label places a document. An unlabelled one is placed by the classifier's suggestion only when its confidence reaches `docreview.classifier_min_confidence` (70 %). When the classifier disagrees with a label at ≥ 80 % it is noted, but the label wins. | Suggests only |
| 2. Format conformance | Form number and required columns of the prescribed format | Headings are compared with the format from the register and returns library (D's `s.lib`); every column with a field binding is required except serial numbers and other calculated columns, signatures, photos and remarks: same heading, same significant words (Jaccard ≥ 0.75), or the same Records field through B's curated aliases, the owner synonym dictionary and S's header dictionary (`drResolve`). Daily columns 1–31 (or "1 In" / "1 Out") count as one requirement. The form number must appear as whole words in the title rows, sheet name or file name ("Form XVII" does not match "Form XVIII"). ECR and ESIC files must parse with Y's parsers (`ccParseECR`, `ccParseESIC`). | No |
| 3. Content completeness | Blank values in the columns every row must fill (identity, father's or spouse's name, gender, dates of birth and joining, designation, category, days, rate, basic, gross, net, date of payment — `drValueFields`; other required columns such as advances or fines may be blank for an employee), rows with no daily attendance, incomplete rows, roster employees missing, low-confidence OCR values, required particulars of a proof (reference, date paid, valid to, …) | Cell by cell on the conforming document | No |
| 4. Reconciliation | Attendance ↔ wage register (employees, days, category); wage register ↔ ECR and ↔ ESIC (members); headcount across documents; ghost employees (paid but not in attendance or the employee register / roster, or in a contribution file but not paid); left-out employees (in attendance or the register but not paid) | Z's **reconciliation service** (`/svc/reconciliation/v1/reconcile`, through Records' `svc.Client`) with the wage register, the attendance summary and the uploaded ECR and ESIC files; its comparisons are added to the built-in checks (`docreview.Reconciler`, `docreview.builtin/1`: by code, then UAN, ESI number, name), which also compare against the employee register and the caller's roster | No |
| 5. Figures | PF deductions on the wage register against the ECR employee share; ESI deductions against the ESIC file (shares at the governed ESI rates) — in total and per employee | Exact paise; tolerance `docreview.figure_tolerance_inr` (₹1) | No |
| 6. Validation | F's validation engine over the wage register (days from the attendance register when the wage register has none) | Z's **validation service** (`/svc/validation/v1/validate`) at the verified tier of the calling module, capped at the organisation's plan; the remarks say when the tier was capped and which rules were not run. Without the services configured, F's engine is called directly and the result says so | No |

Tables are read from XLSX and CSV directly, and from DOCX, HTML and PDF through U's intake converters
(`intakeNormalise`). Scans go through U's OCR (`intakeOCR`) when it is configured; cells read below the confidence
floor are reported as content to confirm. Proof documents (receipts, licences, policies) are not read as tables.

## 2. The resubmission loop

Every review pass is a round; the card shows "Round n of 3".

| Step | Rounds (setting) | After the last round |
|---|---|---|
| Completeness | `docreview.max_rounds_completeness` (3) | The document is recorded as missing (`missing_final`); the submission is non-compliant. |
| Format | `docreview.max_rounds_format` (3) | The item goes to a human auditor (`with_auditor`): an H task (type audit fix, severity high, due by K's task SLA) for the named auditor, else the organisation's first user with `docreview.audit`, plus a MySpace card for them. The auditor accepts or rejects (a rejection needs a note); the task closes. |
| Content | `docreview.max_rounds_content` (3) | Accepted as submitted and marked non-compliant where required content is missing (`accepted_incomplete`). |

A round counts each pass; an item counts a round against a step only when it fails that step in the pass.
Reconciliation, figures and validation are reported every round and do not ask for another round: they make a
finished submission non-compliant. When nothing waits for the submitter, uploads and further rounds are refused (409).
The settings are in K's registry (area "Document review"); tenant administrators set their own organisation's
value with `docreview.manage`.

Statuses per item: `ok`, `missing`, `missing_final`, `optional_not_given`, `rejected_format`, `with_auditor`,
`incomplete`, `accepted_incomplete`, `auditor_accepted`, `auditor_rejected`. Submission state: `draft`,
`awaiting_resubmission`, `with_auditor`, `completed`; compliance: `pending`, `compliant`, `non_compliant`,
`with_auditor`.

**Audit trail.** Every upload, placement (with the classifier's type and confidence), round, decision and reason is
an entry of the submission's trail; each entry holds the sha256 of the previous one, and
`GET …/trail` reports `intact` and the first broken entry. Key events also go to E's audit log
(`docreview.round`, `docreview.auditor.accept|reject`, `docreview.submission.open`, `docreview.account.*`).

## 3. How a module calls it

The service runs on Z's framework (`docs/project/SERVICES.md` §1): service accounts, tenant binding, signed plan
entitlements, rate limits, idempotency, jobs with signed callbacks and the call audit are the framework's.

1. The operator adds the module's account to `RECORDS_SVC_ACCOUNTS_FILE` (`svc.NewKey`): scope `docreview:*` (or
   single operations such as `docreview:open`), the Records organisations it may act for as `tenants`, and a
   `webhook_secret` (base64, ≥ 32 bytes) when it wants callbacks.
2. The module calls `POST /svc/docreview/v1/<operation>` with `Authorization: Bearer <account>.<secret>`,
   `X-Tenant-ID: <Records organisation id>` and, from billing, `X-Entitlement` (the verified tier is the validation
   tier; without it the free tier applies). Every lookup is inside the tenant; a tenant that is not a Records
   organisation answers 404.

| Operation | Input | Answer |
|---|---|---|
| `open` | `{external_ref, title, period, state, checklist[], roster[], participants[], auditor_user_id, callback_url}` | the submission |
| `upload` | `{submission_id, file_name, content_base64, label?, fields?}` (`fields`: reference, amount, paid_on, valid_from, valid_to, headcount, licence_no) | the document |
| `invite` | `{submission_id, user_id}` or `{submission_id, email, name, initial_password}` | the participant |
| `review` | `{submission_id}`; synchronous, or `POST /svc/docreview/v1/jobs {operation: "review", input, callback_url}` | the submission after the pass |
| `status`, `remarks`, `trail`, `deliveries` | `{submission_id}` | status; remarks lines and text; the chained trail; event deliveries |
| `sample` | `{submission_id, key, format: xlsx \| pdf}` | `{file_name, content_type, content_base64}`: the blank prescribed format |

```
POST /svc/docreview/v1/open
{ "external_ref": "AUDIT-2026-09-17", "title": "Vendor audit, September 2026", "period": "2026-09", "state": "Karnataka",
  "callback_url": "https://audit.example.com/hooks/docreview",
  "checklist": [
    {"key": "wage_register", "label": "Register of wages", "doc_type": "wage_register", "format_id": "<library id>"},
    {"key": "pf_ecr", "label": "PF ECR file", "doc_type": "ecr"},
    {"key": "clra_licence", "label": "CLRA licence", "doc_type": "licence", "required_fields": ["valid_to"]} ],
  "roster": [{"code": "E01", "name": "…", "uan": "…"}],
  "participants": [{"email": "vendor@example.com", "name": "Vendor accountant", "initial_password": "…"}],
  "auditor_user_id": "usr_…" }
```

Checklist item kinds: `table` (needs a library `format_id`; `required_columns` narrows the required headings;
`require_form_code` defaults to true), `ecr`, `esic`, `proof` (`required_fields`). `doc_type` is one of the
classifier's types (wage register, attendance register, muster roll, employee register, ECR, ESIC contribution, PF/ESI
challan, overtime, deduction, fines, advance, leave, bonus registers, licence, insurance policy, registration, wage slip,
other).

The status (`status` in the submission and in every event):

```
{ "state": "with_auditor", "compliance": "with_auditor", "round": 3, "max_rounds": 3,
  "required": 10, "submitted": 9, "format_ok": 7, "content_complete": 6,
  "remaining": [{"key": "clra_licence", "label": "CLRA licence", "reasons": ["not submitted after 3 round(s); recorded as missing"]}],
  "rejected": [], "incomplete": [...], "with_auditor": [...], "items": [...per item: status, rounds per step, reasons, task_id...],
  "reconciliation": {"service": "svc/reconciliation/v1 + docreview.builtin/1", "status": "mismatch", "ghost_employees": ["E05 …"], "left_out_employees": ["E04 …"], "headcount": {...}, "checks": [...]},
  "figures": {"status": "mismatch", "checks": [{"id": "pf_ecr", "register_total": "5800.00", "file_total": "4700.00", "employees": ["E01 …: register 1800.00, ECR 1700.00"]}]},
  "validation": {"service": "svc/validation/v1", "tier": "free", "requested_tier": "premium", "ran": true, "findings": 0, "blocking": 0, "not_on_plan": "…"},
  "non_compliance_reasons": [...] }
```

**Callbacks.** A `review` job's result is POSTed to the job's `callback_url` by the framework. In addition, the
submission's `callback_url` receives an event after every pass (from any source, MySpace included) and every auditor
decision: `{id, event, occurred_at, submission_id, external_ref, module, status, remarks}` with `X-Records-Event`
(`docreview.round_completed` | `docreview.escalated` | `docreview.completed`), `X-Records-Delivery` (idempotency key)
and the framework's `X-Svc-Signature` (checked with `svc.VerifyWebhook` and the account's webhook secret). Failed
events are retried after 2, 10 and 30 seconds; `deliveries` lists the attempts. Targets must be https and resolve to a
public address, checked when connecting (no redirects, no proxy); `RECORDS_SVC_ALLOW_INSECURE_CALLBACKS=1` lifts this
for development and tests only. The secret is kept with the submission to sign its events and never returned.

**Hosting.** The submissions, files, MySpace cards and escalations live in Records, so the service is hosted in
process with Records (`svc_wiring.go`, under `/svc/`); it is not part of the separate `records-svc` binary. Records'
own account has scope `docreview:*`.

## 4. MySpace

A submission's participants (and its auditor on escalation) get an assistant message with a `doc_review` card in their
MySpace conversation when it opens and after every round. The card (`ChatDocReview.vue`) reads the live submission and
shows the round counter, the outcome, the counts, what is still to submit, the documents rejected with their reasons, a
download of the prescribed format (from the library) and a re-upload button for each, incomplete documents with the
gaps, cross-check findings (ghost and left-out employees, figure mismatches), the validation summary and the final
outcome. "Send for review (round n of 3)" starts the next pass. A user with `docreview.audit` accepts or rejects an
escalated document from the same card. Typing "my document reviews" (or "resubmit", "prescribed format") opens the
latest open review.

**Opening a review by hand (screen DR-01, Work → Document reviews).** A company or group administrator, a preparer, or a
Karma operator working in the client under a prepare support grant (capability `docreview.open`) opens a review for the
organisation or one of its contracts (`GET /api/v2/docreview/templates?state=`, `POST /api/v2/docreview/submissions
{template_id, items?, title?, period, state?, contract_id?, participants, auditor_user_id?}`). Templates: contractor's
monthly documents (CLRA Forms XVII, XVI and XIII, ECR, ESIC file, challans, licence, wage proof, insurance), Labour Code
registers (Code on Wages Forms I, IX and IV, ECR, ESIC file, challans) and vendor onboarding (registrations, licence,
insurance). Each table item's format is taken from the library (the state's form, else the Central one); when the
library has none the item is checked as a proof and the screen says so. A contract's review takes the contract's
workers as roster and the site's state. The screen lists the organisation's reviews and opens each one's card; the
review is then answered in MySpace like any other.

**External users.** A participant given by email is created as `docreview_guest` (workspace "Document review") in the
submission's organisation, with an initial password the calling module hands over (Records sends no email). The role
has `docreview.respond` and `myspace.use` only: it sees MySpace and the submissions it was invited to, nothing else of
the workspace. Contractor compliance's invited `contractor_user` also has `myspace.use` now.

Capabilities: `docreview.respond` (open the card of a submission one takes part in; every role), `docreview.read`
(every submission of the organisation), `docreview.audit` (decide on escalated documents; administrators, reviewers,
client approvers, principal employers), `docreview.manage` (service accounts, settings; administrators). The MySpace
transcript routes now need `myspace.use`, which every role with `workspace.read` also holds
(`platform/zzz_myspace_caps.go`).

## 5. Reuse and seams

| Need | Reused from | Seam |
|---|---|---|
| Statutory formats | D's register and returns library (`s.lib`), blank format as XLSX; PDF through the register renderer (`s.rend`) | `drFormat` |
| Header synonyms | B's curated aliases, owner synonyms, S's header dictionary | `drResolve` |
| Reading files | U's intake converters and OCR; H's evidence store and file checks (`hDetectKind`, sha256 on read) | `drExtract` |
| ECR / ESIC | Y's parsers and the governed ESI rates | `drMembers` |
| Validation | Z's validation service through Records' client (F's engine); F's engine directly when the services are not configured | `drValidate` |
| Human escalation | H's WorkTasks and SLA (`kTaskSLA`) | `drEscalate` |
| Settings | K's registry | `drSettingDefs` |
| AI classification | The AI workstream's model | `Server.SetDocReviewClassifier(DRClassifier)`: called only when the rules are below 0.9; an answer without a confidence in (0, 1] and reasons is discarded; it never overrides the uploader's label |
| Reconciliation | Z's reconciliation service through Records' client, plus the built-in checks (employee register, roster) | `drReconcileService`, `docreview.Reconciler` |
| Service framework | Z's `backend/svc`: accounts, tenant, entitlement, rate limit, idempotency, jobs and job callbacks, audit | `svc/docreview` (operations, spec) over `Server.DocReview` (the backend); submission events use the framework's signature |

## 6. Contractor compliance (dogfooding)

`POST /api/v2/cc/contracts/{id}/document-review {period}` (`cc.portal`) opens, or reuses, the month's submission
(`external_ref` `cc:<contract>:<period>`) through `/svc/docreview/v1` with `svc.Client`, Records' own service account,
the organisation as tenant and an entitlement signed for its plan (as `services_client.go` calls validation and
reconciliation), uploads the month's documents (and standing licences and policies) it does not hold yet, and runs a
pass. Without the services configured it answers 503. The checklist follows the
contract's own checklist (K's `cc.checklist_enabled`): the registers item becomes the library wage register for the
site's state (else the Central one); the PF and ESI challans become two items each, the statutory file (ECR, ESIC)
and the receipt; licences and policies are proofs with their validity. The roster is the contract's assigned
workers. Participants are the caller and the contract's invited users; the auditor is the tenant's principal-employer
user when there is one. The callback is `internal:contractor_compliance`, delivered in process, which records the
outcome in the organisation's audit log. `GET …/document-review?period=` returns the review. The principal
employer's own accept/reject (`cc.review`) is unchanged.

## 7. Tests

- Go engine `backend/docreview/docreview_test.go`: format conformance (synonym through the resolver, Form XVIII ≠
  Form XVII, missing column named), content gaps and roster, the round rules (missing → missing_final, format →
  with_auditor with an escalation event, content → accepted_incomplete, auditor decision), figures tolerance, the
  classifier suggesting while the label wins and a low-confidence suggestion placing nothing.
- Go service `backend/platform/docreview_test.go`:
  - `TestDocReviewEndToEnd`: 10 required documents; 8 uploaded ("8 of 10 documents submitted; 2 remaining"), an
    unlabelled ECR placed by the classifier with its confidence, 3 not in the prescribed format with reasons and the
    sample XLSX/PDF; the invited vendor finds the card in MySpace, re-uploads there and starts round 2; after round 3
    two documents go to the auditor as H tasks, the incomplete employee register is accepted non-compliant, the
    licence is recorded missing; the ghost (E05) and left-out (E04) employees and the PF mismatch (₹5,800 against
    ₹4,700; E01 ₹1,800 against ₹1,700) are caught; validation ran at the plan's tier; the auditor's accept and
    reject complete it non-compliant; the trail is intact and lists every round and decision; the fake external
    module, with its own account on the framework and a billing-signed premium entitlement, runs round 1 as a job
    with a signed job callback and round 3 synchronously, receives five signed events ending with
    `docreview.completed`, and sees the reconciliation and validation services' results.
  - `TestDocReviewTenantIsolation`: a module acting for another tenant gets 403 and another tenant's submissions are 404;
    an unknown tenant 404; a guest sees only its own submission and no workspace data; a wrong key 401; a module without
    the scope 403; `http` callbacks refused; private addresses blocked; the spec matches the served routes.
  - `TestDocReviewResponsesConformToSpec`: every operation's answer, 404 and strict-input 400, against the OpenAPI document.
  - `TestDocReviewOpenedByHand`, `TestDocReviewOpenRolesAndGrant`: DR-01 from a template, formats resolved in the
    library, the vendor invited, a preparer and a Karma operator under a prepare grant may open one, an auditor may not,
    a contract's review.
  - `TestDocReviewContractorComplianceDogfood`: contractor compliance opens and reruns the month's review through the
    service client, the in-process event reaches its audit log, the invited contractor user opens the card in MySpace,
    and without the services the route answers 503.
- Go `backend/svc/docreview/service_test.go`: spec equals the served routes; the operations receive the verified caller.
- Vitest `frontend/tests/v2-docreview.test.js`: DR-01 opening a review (template, chosen documents, vendor) and the
  reader's view; the vendor's card (counts, remaining, rejected with reasons, cross-checks,
  sample download), re-upload and the next round, the auditor's decision and final outcome, the not-a-participant
  state and the intent.
- Screens: `docs/evidence/phase2/screens/DR/` (synthetic data on the real library formats — Code on Wages Forms IV, IX
  and I, CLRA Forms XXIII and XX; metadata stripped): `dr01` the invited vendor's MySpace after round 1, `dr02` the card
  with rejected documents and reasons, `dr03` after re-uploading on the card (round 2), `dr04` the vendor on a phone
  after round 3, `dr05` the auditor's card with the escalated documents, `dr06` the escalation tasks, `dr07` the final
  non-compliant outcome, `dr08` DR-01 opening a review from a template and inviting the vendor, `dr09` the review
  opened, in the list with its card. The validation on the real engine there reports findings such as missing PAN, because the
  synthetic employee register leaves those columns blank.

## 8. Not done / open

- The service is hosted only in process with Records (not in `records-svc`), because it keeps its state in Records.
- The framework's jobs and idempotency entries are in memory (SERVICES.md §4); the review's own state is persisted (§9).
- The AI classifier and extraction are not wired: the AI service's classifier was not merged. Classification is by
  rules (statutory file parse, headings against each format, file-name words) until `SetDocReviewClassifier` is
  called. Extraction of values from proof PDFs (reference, amount, validity) is not done; the uploader states them.
- Proof documents are checked for type and stated particulars only; their content is not read.
- Reconciliation does not yet use the bands of minimum-wage categories beyond comparing the category text.

## 9. Storage

The review state (submissions with their rounds and trail, document versions, MySpace jobs, event deliveries) is a
section of the platform state, `fileState.DR` (`docreview_store.go`, `drPlatformStore`):

- on files it is in `platform.json` under `docreview`;
- on PostgreSQL (`RECORDS_STORE=postgres`, the staging store) it is one row of `records_platform.entities` per
  submission, document, job and delivery (sections `docreview.submissions`, `.documents`, `.jobs`, `.deliveries`), each
  with its `org_id`, under the platform store's forced row-level security: a connection naming one tenant sees only that
  tenant's rows. No new migration is needed: the entity table and its policies come from the platform's start-up
  migrations. A mutation writes only the changed rows, in one transaction.
- File bytes stay in the evidence byte store with their sha256 checked on every read.
- A `docreview.json` left by the first release is imported once at start-up and removed.

Tests: `TestDocReviewStoreBothStores` runs on files and on PostgreSQL (with `RECORDS_TEST_PG_DSN_FILE`): tenant rows
under row-level security, and the state, round and intact trail after a restart; `TestDocReviewImportsLegacyFile`.

**Contractor compliance keeps the statutory files.** A PF or ESI challan uploaded with its ECR or ESIC file now keeps the
original file in the evidence store (`CCDocument.StatutoryFileID`; its sha256 is the parsed file's), so the
contractor's document review receives the ECR and ESIC file as `pf_ecr` and `esi_file` without a second upload
(`TestDocReviewContractorComplianceDogfood` checks it).

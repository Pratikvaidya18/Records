# Open gaps, blockers and required decisions

Status as of 18 October 2026, branch `claude/records-baseline-and-pilot`. The gap IDs `G01`–`G35` refer to `docs/handover/CODE_GAP_MATRIX.csv`. The `PG-` items are new findings from this session.

## Blockers needing the owner or an external party

| ID | Blocker | Consequence | Who must act |
|---|---|---|---|
| B-01 | **Approved Karnataka Form T specimen** (combined muster-and-wage, English–Kannada) is not in the bundle. Four earlier variants were English-only, and the recreated draft was rejected. | Form T cannot be built or accepted. The pilot uses the CLRA Form XVII draft template that is already in the source, labelled unqualified. | Owner: supply the exact approved specimen and its source |
| B-02 | **Form T worker bundles** (`run_worker.py`, `author_workbooks.mjs`, … plus `DEPENDENCY_PINS.json`/`WORKER_PINS.json`) are absent. The source-output pin is `PENDING_SOURCE_WORKER_FREEZE`. | Native Form T preview/source output stays disabled (fail-closed, unchanged). | Owner: supply the bundle or authorise replacing it with a reviewed renderer |
| B-03 | **PyMuPDF** hold (version, security, AGPL/commercial licence). | The legacy PDF path is not run. The pilot uses the Chromium engine (D-007). | Owner/legal: approve or reject. Chromium also needs dependency approval before production. |
| B-04 | **Font and wordmark reuse rights** for DM Sans, Manrope and the ComplyMgmt wordmark in `docs/visual-reference`. The provenance notes say no licence notices were present. | Updated 2026-10-18: the owner's UI/UX bundle specifies these fonts. The product uses the upstream @fontsource/manrope and @fontsource/dm-sans 5.3.0 packages (SIL OFL 1.1), not the binaries copied in the bundle. The ComplyMgmt wordmark reuse is still unconfirmed. | Owner: confirm the wordmark |
| B-05 | **Original BRD/PRD** (Complymgmt.ai repo branch `docs/complymgmt-1.8-rc1-readiness`), the template archives, the 1,519/134/2,170 catalogue sources and the client sample files are not accessible in this session. | They are not reviewed. The consolidated handover documents are the working requirement source. | Owner: grant repository access or supply the files |
| B-06 | **Push to GitHub** has not been authorised in this session. | Resolved: pushes to `claude/records-baseline-and-pilot` were requested by the session's commit-and-push instruction; no PR opened. | — |
| B-07 | **Legal and SME qualification** of any rule, form, threshold or applicability decision. | No output may be described as statutory-ready. | Authorised legal/compliance reviewer |
| B-08 | **Hosting for the review walkthrough** (iPad access). | The walkthrough is available as a local build, a video and screenshots. A shared review URL needs a hosting decision. | Owner: choose host and access policy |

## Product gaps found in this session

| ID | Gap | Evidence | Proposed fix |
|---|---|---|---|
| PG-01 | ~~Output-specific required facts were only checked at preparation~~ | E2E PJ-02 | **Fixed**: read-only `GET …/output-readiness` and a panel on the checks screen (tests in `output_readiness_test.go`, PJ-02). |
| PG-02 | The header-mode 422 response from the backend is generic. It does not name the failed rule. | Header-mode worker live check | Return a rule-specific code from `discovery.go` validation. |
| PG-03 | The storage immutability test would pass on missing UPDATE privilege alone. It does not prove the trigger fires. | Storage audit | Add a native test that attempts UPDATE as the owner role and expects the trigger exception. |
| PG-04 | On load, the workspace logs a 503 (source-evidence bridge disabled) and a 404 in the browser console. | Playwright console capture | Make optional services answer capability probes with 200/`enabled:false`, and find the 404 source. |
| PG-05 | Review and approval use a self-entered actor label. | Existing design (G28) | Wave C: trusted identity plus the protected handler's maker/checker rules. |
| PG-06 | Fixed (phase 2 A): the header context switcher chooses the company or client, location scope and period, saved per user (`/api/v2/me/context`); every list, including queue and history, is filtered to that client on the server, and a consultant preparer sees only the clients their engagement names. | E2E PJ-01, PR-13 | Closed. |
| PG-07 | The Chromium integration test only logs when `pdftotext` is missing. | Review #8 | Make it fail, or skip explicitly with a reason. |
| PG-08 | v2 registration answers 409 `email_taken` for an existing email, which reveals that an account exists. A generic response would break the sign-in that registration performs, and doing it properly needs email verification, which we may not send without permission. Registration is also not rate-limited. | v2 review #10 / #2 | Add email verification, return the same response for new and existing emails, and rate-limit registration per IP. |
| PG-09 | ~~`tests/flow.test.js` saved-profile test failing~~ | Final verification 2026-10-18 | **Resolved**: it fails only on a long-lived API whose legacy intake cap is reached ("Development intake capacity reached"); on fresh data it passes (run 259b0f1). Run live suites on a fresh `DATA_DIR`. `source-evidence-live` remains the known G14 failure. |
| PG-10 | Owner accent #D95616 with white button text is about 3.9:1 (below WCAG 2.2 AA 4.5:1 for normal text). | Frontend IA report | Owner decision: darken the button accent (e.g. #B8470F) or use large/bold text only. |
| PG-11 | Landing page keeps the existing copy, not the specified hero ("Your data. The right records. One guided workflow.") and its section order. | Frontend IA report | Apply the DESIGN_SYSTEM landing copy once the owner approves the text. |
| PG-12 | Screens specified but not built (shown as Unavailable with a reason): approvals (HOME04, RUN12), facts and classification (RUN07), missing-information requests (RUN09), advisory (RUN10), secure delivery (RUN15), standalone return workbench (RET02), companies and group (ORG01), consultant portfolio (CON01–02), contractor sites (CTR01–02), Karma service (KAR01–02), builder and governance (GOV01–05), administration (ADM01–02, ADM04–05). Validation history is not stored server-side. | MENU_CONFIG phase 1 | Phase 2 in the order the owner prioritises. |
| PG-13 | Online payment (Razorpay) is built and tested only against a fake gateway; no account, keys or webhook exist. Go-live needs the owner to: (1) open the Razorpay account and complete KYC; (2) generate live `key_id`/`key_secret` and a webhook secret in the dashboard; (3) set `RECORDS_RAZORPAY_KEY_ID`, `RECORDS_RAZORPAY_KEY_SECRET` and `RECORDS_RAZORPAY_WEBHOOK_SECRET` in the deployment environment (never in the repo); (4) register the webhook URL `https://<host>/api/v2/billing/payments/razorpay/webhook` for `payment.captured`, `payment.failed`, `refund.created` and `refund.processed`; (5) confirm the GST registration and the SAC code on the invoice configuration screen (ADM-INV-01); (6) run one live test payment and a refund and check the invoice, receipt and credits. Until then the Pay button reads "Online payment not configured" and bank-transfer invoices are recorded by the billing administrator. | Phase 2 E | Owner decision and account set-up. |
| PG-14 | `GET /locations` returns every location unpaged (ORG03 and the run screens read it). With 10,000+ locations the response is large; the company locations list, imports and jurisdictions are paged. CLRA registers render one set per contractor site, not per contractor, until employees carry the contractor that engages them (the applicability preview already lists one row per contractor). | ONBOARDING_SCALE.md | Page `/locations` with the phase 3 PostgreSQL storage; add the engaging contractor to employee records. |

## Not started (scope beyond the first slice)

These items are listed so nothing is silently dropped:

- PostgreSQL in the running executable (G25), private object storage (G27), trusted identity and MFA (G28), privacy lease (G29).
- Protected dataset acceptance UI (G30/G31), commercial checkout and entitlements (G33), returns (G24), the rule sandbox UI (G22).
- CMS and pricing administration, persona dashboards, consultant/contractor/managed-service journeys, returns calendar, integrations (G11/G12), OCR/DOCX/PDF intake, AI mapping.
- Jurisdiction coverage research and the supported-scope matrix. Capacity testing at 30k–200k registers per month.

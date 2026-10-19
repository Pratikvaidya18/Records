# Owner sitemap (104 screens) → workstream crosswalk (2026-10-19)

Source: owner's "register and returns sitemap.docx", "Register and returns screen by screen.docx" and
"Register and Returns Workflow.docx" (text in `docs/design/owner-rr/`), plus "Registers Returns Engine Complete
Repository.xlsx" (REGISTER_MASTER 1519, RETURNS_MASTER 134, APPLICABILITY_MATRIX, INPUT_SCHEMA 131,
SYNONYM_DICTIONARY 150, REGISTER_FIELD_MAP, PROCESSING_PIPELINE, STATE_ACT_COVERAGE, RETURNS_LOGIC,
RECOGNITION_SCHEMA, TEMPLATE_INVENTORY 2170). Owner instruction: every pending screen is built. The sitemap and the
earlier MENU_CONFIG are reconciled here; a screen counts once. "existing" = already live; letters = phase-2 workstream.

| Sitemap ids | Screen(s) | Owner |
|---|---|---|
| CL-AUTH-01 | Login (OTP needs SMS/email → blocked on owner permission; password + lockout live) | existing |
| CL-TEN-01/02 | Tenant/group switcher, create group | A |
| CL-USR-01 | Users and roles (company + location access) | existing (ORG04) + A (company scope) |
| CL-NTF-01 | Notifications centre (in-app only) | E |
| CL-ACT-01 | Activity log | E (audit) |
| CL-COMP-01..03 | Companies list, add/edit (KYC, statutory IDs), company settings (AG overrides, evidence, approvals) | A |
| CL-LOC-01..05 | Locations list, bulk upload, detail (scenario tags), jurisdiction mapping, location mapping resolver | A |
| CL-PROF-01/02, CL-POL-01/02 | Compliance profile, thresholds/applicability inputs, policies (weekly off, leave, overrides), wage structure notes | A (+F reads policy masters) |
| CL-SCOPE-01..05, DRW-WHY-01, DRW-REQ-01 | Scope builder, scope matrix (location→Act→registers/returns/records), obligation detail, why-applicable and data-required drawers, overrides, change requests | H |
| CL-RUN-00..03 | Instructions, control panel home, run setup, applicability config | existing (run stepper) + H (applicability config) |
| CL-RUN-04, ADM-TPL-02, OPS-TPL-01 | Template resolver (NOT_FOUND/LOW/REVIEW), matching config, resolver queue | D |
| CL-RUN-05..07 | Upload intake, synonyms dictionary, mapping manager | B (RUN05/RUN06) |
| CL-RUN-08..12 | Middle layer views (employee, earnings, attendance/leave, accident), derive state/location | B (RUN07 facts) |
| CL-RUN-13..15, CL-DQ-01 | Rule library run overrides, run validations, audit report, data quality and reconciliation report | F |
| CL-RUN-16..19 | Register preview, preview detail, generate pack (credit-gated), generation log | existing (+E credits) |
| CL-EVD-01, CL-REC-01..03 | Evidence vault (lineage), records workspace (maintain-only obligations), upload/replace evidence, records binder | H |
| CL-REP-01..04 | Repository (lock as final), register viewer (binder tree), pack review and approval, binder export centre | existing + B (approval) + H (binder tree, lock, export) |
| CL-RET-01..04 | Returns calendar, return workspace, returns evidence vault, returns summary dashboard | existing + C |
| CL-INS-01..04 | Compliance score dashboard, anomaly/variance report, recommendations (fix plan + tasks), trends and benchmarking | H (uses F results) |
| CL-TASK-01..03 | Tasks home, task detail with comments/attachments, SLA and escalations (in-app chasers) | H |
| CL-BILL-01..07 | Plan and subscription, credits wallet, usage report, checkout, invoices and GST, payment status, billing settings | E (TEST MODE only) |
| ADM-DASH-01, ADM-AUD-01 | Admin dashboard, change log with rollback | E (+D release history) |
| ADM-REL-01, ADM-LIB-01/02, ADM-VAR-01, ADM-SCOPE-01, ADM-TPL-01/03/04/05 | Release manager, master obligation library (seed from REGISTER_MASTER/RETURNS_MASTER), obligation editor, variant builder, scope rule config, template asset library, mapping studio, test bench, versioning/retirement | D |
| ADM-RULE-01/02, ADM-SCORE-01, ADM-ANOM-01 | Rules master library (owner 130 rules), rule pack assignment, compliance score config, anomaly categories | F (rules) + H (score/anomaly config) |
| ADM-PRC-01..03, ADM-INV-01 | Plans config, credit SKUs, credit consumption rules, invoice config (GST, numbering) | E |
| OPS-CC-01, OPS-ONB-01, OPS-SCOPE-01, OPS-MAP-01, OPS-DATA-01, OPS-VAL-01, OPS-RISK-01, OPS-RET-01, OPS-BILL-01, OPS-CLIENT-01, OPS-QA-01 | Karma ops control centre and queues | C |

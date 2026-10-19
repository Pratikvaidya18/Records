# Phase 2 screen evidence (19 October 2026)

Screen captures from the running application (real Go API, synthetic data), taken by each workstream while
building its screens. `*-desktop.png` is 1440×900, `*-mobile.png` is 390×844; `e2e_*` are steps captured by the
Playwright journeys.

| Folder | Workstream | Screens |
|---|---|---|
| `screens/B` | Approvals and run steps | HOME04, RUN05 mapping, RUN06 templates/synonyms/manager, RUN07 facts and s.2(y) classification, RUN09 requests, RUN10 advisory, RUN12 approval, RUN15 delivery, CL-RUN-08/12, CL-REP-03; journeys PR-14, PR-15 |
| `screens/C` | Managed service | Client request, support grant, Karma queue and case, acting in the client workspace, bundle, delivery, revoke, returns workbench |
| `screens/D` | Governance and obligation library | GOV01 register builder (list, scope, columns, bindings, calculations, page setup, tests and validation, submit), GOV02 rules, GOV03 sandbox, GOV04 releases, GOV05 configuration; ADM-LIB-01/02 obligation library and editor, ADM-VAR-01 variants, ADM-SCOPE-01 scope rules, ADM-TPL-01 template assets, ADM-TPL-02 matching, ADM-TPL-05 versions, ADM-REL-01 release manager, OPS-TPL-01 resolver queue, CL-RUN-04 tenant template resolver (1440×900 and 390×844, viewport); journey PR-17 (preview, submitted, published, bundle) |
| `screens/E` | Administration and billing | ADM01 CMS and product labels (editor and live preview), ADM02 pricing (ADM-PRC-01), ADM-PRC-02 credit packs and credits plans, ADM-PRC-03 consumption rules, ADM-INV-01 invoice configuration, ADM04 audit log (platform and client), support access (client grant and support operator), privacy and retention (client) and all-organisations privacy with legal holds, ADM05 processing operations, ADM-DASH-01 admin dashboard, ADM-AUD-01 change log; CL-NTF-01 notifications, CL-ACT-01 activity log, CL-BILL-01..07 credits plan, wallet, usage, checkout (online payment disabled when the gateway is not configured, bank transfer, TEST MODE), invoices and GST, payments and receipts, billing settings, CL-RUN-18 credit estimate before generating (1440×900 full page and 390×844 viewport); journey PR-18 (audit log, support grant, acting read-only, attributed audit, CMS publish and rollback, pricing version, operations cancel and retry) |

Workstreams A, F, G and H add their captures when they finish. The full walkthrough video for phase 2 is
recorded after the from-scratch pipeline run.

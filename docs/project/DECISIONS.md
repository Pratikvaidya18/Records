# Records — decision log

Each decision records the date, context, choice, alternatives and who owns any open question. Decisions marked **Pending owner** need a named business, legal or security approver; engineering defaults are recorded but are not approvals.

| ID | Date | Decision | Reason / evidence | Status |
|---|---|---|---|---|
| D-001 | 2026-10-18 | The handover `source/` tree is the code baseline. It is imported unmodified into the repository root (commit `fab4b21`), with handover requirements in `docs/handover/` and the visual prototype in `docs/visual-reference/`. | `git ls-remote` showed only `main` at the initial README commit `824ab4d`; nothing to merge or preserve beyond that README. All 340 manifest entries hash-verified (`MANIFEST.json` SHA-256 `3503fb71…`). | Engineering, done |
| D-002 | 2026-10-18 | Work happens on branch `claude/records-baseline-and-pilot`. Nothing is pushed until the owner explicitly authorises a push. | Handover forbids unverified publication; system policy requires branch work. | Awaiting owner authorisation to push |
| D-003 | 2026-10-18 | Keep the stack (Go API, Vue 3/Quasar/Vite, PostgreSQL). No rewrite. | Baseline builds and its suites run in this container (see `BASELINE_EVIDENCE.md`). No evidence that reuse is unsound. | Engineering, done |
| D-004 | 2026-10-18 | The PyMuPDF-based legacy renderer (`backend/render`) is **not** provisioned or run. PyMuPDF is not installed in this container. Tests that invoke it stay excluded. | Dependency hold in `DEPENDENCIES.md` (version, security and licence review outstanding). | Pending owner: dependency approval |
| D-005 | 2026-10-18 | Form T source-output and preview workers remain disabled; no pin is relaxed or invented. | `PENDING_SOURCE_WORKER_FREEZE`; worker bundles absent from handover. | Blocked on external bundle |
| D-006 | 2026-10-18 | Native PostgreSQL verification uses a disposable local PostgreSQL 16.15 cluster on loopback (`127.0.0.1:55432`) with a development-only password. Not a deployment and holds no client data. | Needed to turn "native tests skipped" into executed evidence. | Engineering |
| D-007 | 2026-10-18 | Add a second PDF engine, `RECORDS_PDF_ENGINE=chromium`, alongside the held PyMuPDF path. openpyxl (not held) still fills the Gazette workbook. Go reads that workbook and writes controlled, escaped HTML that reproduces the `direct_pdf.py` page plan, with pinned fonts embedded as `data:` URIs and a strict CSP. Headless Chromium prints it to PDF. The PDF fails closed unless page count, page sizes and embedded font names match. If the variable is unset, behaviour is unchanged. | PyMuPDF is held (AGPL/commercial licence, security review). Chromium is BSD-licensed, already present, and shapes Kannada with HarfBuzz so text stays searchable. No pin was relaxed. Known differences are listed in `backend/render/README.md`. | **Pending owner**: production dependency approval for Chromium, and the PyMuPDF decision (B-03) |
| D-008 | 2026-10-18 | Output rows print quantity fields without the exact-scale zero padding: `26.000000` → `26`, and `750.500000` → `750.50`, with rates keeping at least 2 decimals. Canonical facts keep scale 6. This never rounds. | The independent verifier found that the register printed `26.000000` days and `1000.000000` rates. Those values are numerically exact but not faithful to the source or readable. | Engineering default. **Pending** form reviewer confirmation of the printed number format |
| D-009 | 2026-10-18 | The first vertical slice targets the existing **CLRA Form XVII draft** template (labelled unqualified), not Karnataka Form T. | The approved bilingual Form T specimen and the worker bundles are absent (B-01, B-02). Form XVII is the only register template already in the source. | Engineering. Form T stays the first qualification target once B-01/B-02 are resolved |
| D-010 | 2026-10-18 | The container runs Chromium without its internal sandbox only under an explicit operator acknowledgement (`RECORDS_CHROMIUM_NO_SANDBOX=acknowledged-controlled-html`), which the demo compose file sets. Without it, rendering fails closed. | Docker's default seccomp profile blocks the user namespaces the sandbox needs for a non-root user. This was verified: "No usable sandbox", with every item failed closed. The alternatives (`--cap-add SYS_ADMIN`, `seccomp=unconfined`) loosen the whole container. Chromium only prints Go-generated, escaped, script-free HTML under a strict CSP with networking disabled. The container is non-root, read-only and has no-new-privileges. Manifests record `chromium_sandbox: false`. | **Pending security review.** For production, prefer a custom seccomp profile that permits the sandbox. |
| D-011 | 2026-10-18 | Register formats follow each state's final Labour Code rules date. Calculations follow the Codes from 21 Nov 2025. | Research (MoLE FAQ): existing rules and forms continue, to the extent consistent with the Codes, until a state's final rules. For the four demo states only drafts were found. | Engineering, based on research. **Pending legal review.** |
| D-012 | 2026-10-18 | The PF/ESI inspection packs contain wage registers, muster-cum-wage rolls and employee registers, plus PF/ESI statements and the accident book (ESI). They do not include fines, advances, deductions, overtime or leave registers. | Output review showed the earlier preset pulled in every Payment of Wages register. | Engineering. **Pending SME confirmation.** |

## D-013 Owner UI/UX menus bundle is the navigation authority (2026-10-18)
The owner supplied `Records_UI_UX_Menus_Bundle_2026-10-18.zip` after reporting the sidebar was wrong.
It is stored at docs/design/Records_UI_UX/ and supersedes docs/visual-reference for menus, routes,
tokens and typography. Phase 1 implements the public, MySpace, company/consultant/contractor, review
and audit menus with server-enforced roles and capabilities (docs/project/CONTRACTS_ROLES.md). The
50 specified screens are either wired to a real API or render the spec's Unavailable state with a
reason; no screen shows invented data. Karma operations, governance/builder and platform
administration roles are phase 2. No member invitation email is sent (needs permission).

## D-014 MySpace is chat-first with a rule-based NLP assistant (2026-10-19)
The owner asked for MySpace to be "majorly chat based and bit of menu based work happening in middle" and
confirmed "yes rule based NLP". The assistant parses intents and entities (period, location, zone, inspection
type) with deterministic rules, and answers only with cards built from the workspace API. Actions that change
data or spend entitlements (generating a bundle) require an explicit click. Conversations are stored per user
and org on the server. No AI service is connected: that would send client data to a third party and needs
separate permission. The UI says so under the composer.

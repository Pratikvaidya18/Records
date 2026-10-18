# Records Visual Reference

This folder preserves the standalone, synthetic Records journey prototype from the previously shared review. It is a design reference for the takeover, not the production application. Read `../common/SCREENS_AND_JOURNEYS.md` for the current source component inventory and the distinction between proposed screens and implementation.

## Open the reference

Serve this folder with any existing local static server and open its root `index.html`. For example, if Python is already installed, run `python3 -m http.server 8123 --bind 127.0.0.1` from this folder and open `http://127.0.0.1:8123/#landing`.

No package installation or backend is required for the prototype. A local HTTP server is preferable to opening a file directly because selected-ZIP composition fetches same-origin bundled assets; browsers may block those fetches on `file://` URLs. This handover did not start a server, run a browser or create new screenshots/renders.

Start at `#landing`, review `#pricing`, `#onboarding` and `#login`, then continue to `#home`. The company flow is context, upload, discovery, mapping, readiness, optional advisory, form selection, preview, demo checkout and repository. Role switching demonstrates company/group, consultant, Karma operator and compliance-author journeys. All are simulated.

## Important route limits

The original prototype's evidence screen still contains links to `/records`, `/myspace/records` and `/records/workspace`. Those are implementation routes, not hash routes in this copied prototype. The old compiled frontend and its route wrappers have deliberately been excluded, so these three links are unavailable when serving this folder alone. Do not interpret a missing route as evidence about the source application.

The real implementation source belongs in `../source/frontend`. Its entry routes are defined by `src/EntryApp.vue` and its workspace by `src/App.vue`. Run it separately using the source project's documented workflow and its required API/configuration. Copying the prototype does not deploy, configure or connect that application.

The prototype's `#evidence` text and its references to an older two-output application are historical review content, preserved unchanged. Consult `../common/TECHNICAL_BASELINE.md`, `../common/CODE_GAP_MATRIX.csv` and `../common/SCREENS_AND_JOURNEYS.md` for the handover assessment; do not treat that older screen as a complete inventory of the later source snapshot.

## Data and behavior limits

- Every supplied entity, identifier, amount and record is synthetic. Do not enter real payroll, employee, login or payment data.
- The specimens are fixed to Demo Entity A, Bengaluru Demo Site 01, September 2026. They do not dynamically regenerate from context changes.
- No backend, identity, tenant isolation, payment, legal qualification, real AI service, external communication, reminders, signing or government filing is provided by this folder.
- Pricing values and date examples are illustrative and do not establish approved commercial terms or statutory deadlines.
- Statutory output remains unqualified/blocked. Downloaded PDFs, Excel and ZIP files are not for filing.
- Role guards and state reset are visual review behavior, not security or authorization controls.

## Included and excluded content

`index.html`, `app.js`, `style.css` and the original `assets/` files are copied byte-for-byte. The copied-source manifest records checksums. `implementation-matrix.md` is a handover route guide replacing the older matrix download, so that the existing relative download link stays useful. This README and the manifest are handover documentation; there are no functional source edits.

Excluded: `.git`, `.openai`, hosting configuration, duplicate `dist/`, compiled original frontend under `existing/`, implementation-route wrappers, and deployment credentials. The standalone HTML, CSS, JS, fonts, logo and synthetic download references keep their relative layout.

## Asset provenance and licensing

`family-style-provenance.md` preserves the earlier public visual-reference provenance for the ComplyMgmt wordmark and the self-hosted DM Sans and Manrope font files. These are existing review assets, not newly created brand assets. No Karma logo is supplied.

No adjacent font-license notices were present in the inspected review folder. Embedded font licensing metadata was not verified for this handover. Confirm applicable font notices and brand reuse rights before redistributing or shipping a production build; the files' presence is not a licensing opinion. The historical specimen limitations refer to the synthetic output package, while the site separately contains the existing family wordmark.

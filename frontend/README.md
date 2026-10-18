# Records workspace

Vue 3, Quasar and Vite workspace for the local synthetic-data API.

```sh
npm ci
npm run dev
npm run build
```

Start the Go API on 127.0.0.1:8080. Vite proxies `/api`; the development UI opens at http://127.0.0.1:5173. Entry paths are `/records`, `/myspace/records` and `/records/workspace`. They are local product previews, not authenticated production handoffs.

The workspace includes source boundary review, positional mapping, reusable mapping templates, source readiness, explicit missing-input responses, review and history. Synthetic sample buttons create labelled inputs; API errors do not manufacture successful results.

`npm test` includes DOM and real-API tests. Live tests need a disposable synthetic backend; optional evidence and Form T output tests also require external workers described in [DEPENDENCIES.md](../DEPENDENCIES.md). See [VERIFICATION.md](../VERIFICATION.md) for checks actually run.

No real client data, public deployment, SSO, production access control, legal qualification or exact bilingual Form T completion is asserted. See [STATUS.md](../STATUS.md).

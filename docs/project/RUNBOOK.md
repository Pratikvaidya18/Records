# Development runbook (synthetic data only)

This runbook covers a private development environment. It is not a deployment guide. Never load real employee or client data into this build, and never expose these services publicly.

## Prerequisites

- Linux. Go ≥ 1.23 (tested 1.24.7). Node 22.22.2+ or 24.15+ per the lockfile (22.22.0 works with an engine warning). Python 3 with openpyxl 3.1.5. Chromium (any recent build; Playwright's bundled build works). poppler-utils for the output verifier.
- **Do not install PyMuPDF.** It is held pending approval (D-004).

## Start the API

```sh
cd backend
go build -buildvcs=false -o /path/to/records-api .
RECORDS_DEVELOPMENT_MODE=synthetic-only \
DATA_DIR="$(mktemp -d)" \
RECORDS_PDF_ENGINE=chromium \
RECORDS_CHROMIUM_PATH=/absolute/path/to/chrome \
RECORDS_CHROMIUM_SHA256="$(sha256sum /absolute/path/to/chrome | cut -d' ' -f1)" \
/path/to/records-api
```

`RECORDS_PDF_ENGINE=chromium` selects the PDF engine that does not need PyMuPDF (D-007). If you leave it unset, the original PyMuPDF path is used and output generation fails while that dependency is absent. `RECORDS_CHROMIUM_SHA256` is required and pins the browser binary (`sha256sum /absolute/path/to/chrome`).

## Start the frontend

```sh
cd frontend
npm ci
npm run dev          # http://127.0.0.1:5173, proxies /api to 127.0.0.1:8080
```

Routes: `/records` (landing preview), `/myspace/records` (handoff preview, not authenticated), `/records/workspace` (API-backed workspace).

## Verification commands

```sh
# Go (held renderer tests excluded)
cd backend && go test -buildvcs=false -skip 'TestApplicationRealRendererSyntheticSequence|TestApplicationGoPrivacy' ./...
# As root, one permissions test skips. To execute it, drop the DAC override:
setpriv --bounding-set=-dac_override,-dac_read_search --inh-caps=-dac_override,-dac_read_search -- go test -buildvcs=false -skip '...' ./...

# Frontend
cd frontend && npm run build
npm exec -- vitest run --maxWorkers=1 --no-file-parallelism --exclude '**/*live*' --exclude '**/flow.test.js'
# Live API suites (API running): tests/flow.test.js tests/*live*.test.js

# Browser journeys (API with chromium engine + Vite running)
RECORDS_E2E_CHROMIUM=/absolute/path/to/chrome npx playwright test
# Video + slower pacing for walkthrough recording:
RECORDS_E2E_VIDEO=1 RECORDS_E2E_SLOWMO=250 RECORDS_E2E_BUILD=<commit> npx playwright test

# Independent output check on the files PJ-01 downloads
python3 qa/verify_pilot_outputs.py frontend/e2e/fixtures/pilot-clra-2026-09.csv \
  frontend/e2e/fixtures/expected-pilot-clra-2026-09.json <pdf> <xlsx> <zip>
```

## Native PostgreSQL test (storage module)

Use a disposable cluster only. Apply the schema as an owner role and run the tests as a constrained runtime role:

```sh
createdb -O records_owner records_storage_test
psql -U records_owner -d records_storage_test -1 -f backend/storage/schema.sql
psql -U records_owner -d records_storage_test <<'SQL'
GRANT USAGE ON SCHEMA records TO records_runtime;
GRANT SELECT, INSERT ON records.batches, records.versions, records.documents, records.artifacts TO records_runtime;
GRANT UPDATE (revision) ON records.batches TO records_runtime;
SQL
cd backend/storage && RECORDS_TEST_DSN='postgres://records_runtime:…@127.0.0.1:55432/records_storage_test?sslmode=disable' go test -race -count=1 ./...
```

The test IDs are fixed, so drop and recreate the database before each run. Never commit a DSN.

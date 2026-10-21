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
# The held tests pass with the Chromium PDF engine (they default to the held PyMuPDF engine):
RECORDS_PDF_ENGINE=chromium RECORDS_CHROMIUM_PATH=$CHROME RECORDS_CHROMIUM_SHA256=$(sha256sum $CHROME | cut -d' ' -f1) go test -buildvcs=false ./...
# As root, one permissions test skips. To execute it, drop the DAC override:
setpriv --bounding-set=-dac_override,-dac_read_search --inh-caps=-dac_override,-dac_read_search -- go test -buildvcs=false -skip '...' ./...

# Frontend
cd frontend && npm run build
npm exec -- vitest run --maxWorkers=1 --no-file-parallelism --exclude '**/*live*' --exclude '**/flow.test.js'
# Live API suites (API running): tests/flow.test.js tests/*live*.test.js
# The three Form T suites are opt-in: start a second API with RECORDS_FORM_T_SOURCE_READINESS=enabled
# RECORDS_FORM_T_COMPLETE_SOURCE=enabled RECORDS_FORM_T_SOURCE_OUTPUT=enabled (e.g. on 8081) and set
# FORM_T_SOURCE_QA_BASE_URL, FORM_T_COMPLETE_SOURCE_QA_BASE_URL, FORM_T_SOURCE_OUTPUT_QA_BASE_URL to it.
# source-evidence-live needs the external evidence bridge (G14) and form-t-source-output-live-api the
# frozen external source-output worker (RECORDS_FORM_T_SOURCE_OUTPUT_WORKER_ROOT): neither is in the repository.
# Release walkthrough video (RW-01..RW-11; API started with a throwaway UAT signing certificate):
#   RECORDS_E2E_VIDEO=1 RECORDS_E2E_SLOWMO=200 RECORDS_E2E_CAPTION_MS=2600 RECORDS_E2E_BUILD=<commit> \
#   RECORDS_E2E_ARTIFACTS=<dir>/artifacts npx playwright test e2e/release-walkthrough.spec.js --output <dir>/results
#   python3 -I qa/make_product_video.py <dir> <commit>

# Browser journeys (API with chromium engine + Vite running)
RECORDS_E2E_CHROMIUM=/absolute/path/to/chrome npx playwright test
# Video + slower pacing for walkthrough recording:
RECORDS_E2E_VIDEO=1 RECORDS_E2E_SLOWMO=250 RECORDS_E2E_BUILD=<commit> npx playwright test

# Independent output check on the files PJ-01 downloads
python3 qa/verify_pilot_outputs.py frontend/e2e/fixtures/pilot-clra-2026-09.csv \
  frontend/e2e/fixtures/expected-pilot-clra-2026-09.json <pdf> <xlsx> <zip>
```

## Platform state on PostgreSQL

The v2 platform state can run on files (default, development) or PostgreSQL (production). See
`docs/project/STORAGE.md` for what is stored where.

```sh
# a disposable local cluster (loopback TCP only), once
initdb -D /dev/shm/pg -U postgres --pwfile=<(echo dev-only) -A scram-sha-256
pg_ctl -D /dev/shm/pg -o "-c listen_addresses=127.0.0.1 -p 55433 -c unix_socket_directories=''" start
psql -h 127.0.0.1 -p 55433 -U postgres -c "CREATE ROLE records_app LOGIN PASSWORD 'dev-only-app'" -c "CREATE DATABASE records_test OWNER records_app"
umask 077; echo 'postgres://records_app:dev-only-app@127.0.0.1:55433/records_test?sslmode=disable' > /dev/shm/pg-dsn

# run the API on PostgreSQL: migrations run at start-up under an advisory lock
RECORDS_STORE=postgres RECORDS_PG_DSN_FILE=/dev/shm/pg-dsn RECORDS_PG_NAMESPACE=records ... /path/to/records-api

# the platform suite on each store (one namespace per test server on PostgreSQL)
cd backend
go test -p 1 ./platform                                   # files
RECORDS_STORE=postgres RECORDS_PG_DSN_FILE=/dev/shm/pg-dsn RECORDS_PG_NAMESPACE_FROM_DATA_DIR=1 go test -p 1 ./platform
# the PostgreSQL-only tests (migration round trip, row-level security, single writer) run in either
# mode when RECORDS_TEST_PG_DSN_FILE is set, and are skipped (with that message) when it is not

# one-way migration of a file DATA_DIR (the directory holding platform.json) into an empty namespace
RECORDS_PG_DSN_FILE=/dev/shm/pg-dsn RECORDS_PG_NAMESPACE=records go run ./cmd/records-pgmigrate -data-dir <DATA_DIR>/v2 -report report.json
```

Settings: `RECORDS_STORE=file|postgres`; `RECORDS_PG_DSN_FILE` is the path of a secret file holding the DSN (the
DSN itself is never an environment value and is never logged); `RECORDS_PG_NAMESPACE` (default `records`) separates
installations sharing one database. One server owns a namespace at a time: a second one fails to start.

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

## Release pipeline: golden journey first

The first item of every release run is the golden journey, alone on one private stack (no other suite running against it). It is one continuous synthetic flow with assertions at every step:

| Step | What it proves |
|---|---|
| GJ-01 | Sign-up; bulk onboarding of 2 companies, 4 locations (factory under the state, S&E office, a contractor site with 2 contractors, a central-sphere site), contractors and registrations; re-upload changes nothing |
| GJ-02 | Tailored input template; a client-format file mapped with organisation synonyms (an ambiguous header is refused as a synonym) and saved as a template |
| GJ-03 | A revised file: template matched, drift (renamed, dropped, added columns) shown, only new columns undecided |
| GJ-04 | Conversion reconciles every figure; validation at Free, Basic, Premium and Platinum, each lower tier listing the deeper checks as not run; no finding contradicted by the data |
| GJ-05 | Applicability per location, Central CLRA formats for the central-sphere site, the why view |
| GJ-06 | Quick bundles: the month previewed for every location and the contractor pack for every contractor; one contractor's pack rendered, its TN CLRA Form XXVII listing only its workers and reconciling row by row and in total (the API twin renders the whole month, about 130 registers) |
| GJ-07 | ECR, ESIC and PT files reconcile; LWF answers "not generated"; `qa/verify_ecr.py` passes |
| GJ-08 | Notices for every location |
| GJ-09 | The advisory report in each version (payroll, compliance, management): cited paragraphs with recommendations, penalties with sources, next steps with owners, no employee data for management, each PDF |
| GJ-10 | A missing-information request answered by another member creates a new dataset version |
| GJ-11 | Maker-checker approval by a different user, delivery by link, receipt with the artefact hash |
| GJ-12 | A preparer cannot lock; the approver locks as final; binder with every register and return (hashes checked); audit chain verifies |

```sh
# private stack as below (API on 8097 with a fresh DATA_DIR, Vite on 5197), then:
cd frontend && RECORDS_E2E_BASE_URL=http://127.0.0.1:5197 RECORDS_E2E_CHROMIUM=$CHROME npm run test:golden
cd ../backend && go test ./platform/ -run TestGoldenFlow -count=1   # API twin, real library and engine, fake renderer
```

A failure stops the release; run the other suites only after it passes. It takes about 2 minutes, most of it rendering one contractor pack and the advisory PDFs; the API twin takes about 10 seconds.

## QA scenario suites (frontend/e2e/scenarios)

1,413 Playwright tests (scenario matrix: `docs/project/SCENARIO_MATRIX.md`). Each suite registers its own synthetic organisations; the seeded demo personas are only read. Run them against a private stack, never the shared 8080/5173 servers:

```sh
cd backend && go build -buildvcs=false -o /tmp/records-api .
DATA=$(mktemp -d)
RECORDS_DEVELOPMENT_MODE=synthetic-only DATA_DIR=$DATA RECORDS_LISTEN=127.0.0.1:8097 \
RECORDS_PDF_ENGINE=chromium RECORDS_CHROMIUM_PATH=$CHROME RECORDS_CHROMIUM_SHA256=$(sha256sum $CHROME | cut -d' ' -f1) \
RECORDS_SOFFICE_PATH=/usr/lib/libreoffice/program/soffice.bin RECORDS_SOFFICE_SHA256=$(sha256sum /usr/lib/libreoffice/program/soffice.bin | cut -d' ' -f1) \
RECORDS_FORMATS_DIR=$PWD/../formats/source /tmp/records-api &
cd ../frontend && RECORDS_API_PROXY=http://127.0.0.1:8097 npx vite --host 127.0.0.1 --port 5197 --strictPort &
# open /records and /myspace/records once so Vite finishes dependency optimisation before the run
RECORDS_E2E_BASE_URL=http://127.0.0.1:5197 RECORDS_E2E_CHROMIUM=$CHROME RECORDS_E2E_API_BIN=/tmp/records-api npm run test:scenarios
```

- `RECORDS_API_PROXY` overrides the Vite proxy target (default unchanged, `http://localhost:8080`).
- `RECORDS_E2E_API_BIN` lets the notices (no-PDF engine), onboarding-at-scale and payments suites start their own private APIs on free ports (fresh DATA_DIR, fake Razorpay gateway); without it those suites skip with that reason.
- Use a fresh API per run: failed sign-ins in the lockout scenario count towards the per-IP limit (20 per hour).
- `matrix.spec.js` (1,241 data-driven tests) needs only the API and takes about 1.5 minutes.
- Three tests are `test.fail` records of open gaps (SC-083b PG-17, SC-176 PG-19, SC-204 PG-20); they pass while the gap exists and flag when it is fixed.

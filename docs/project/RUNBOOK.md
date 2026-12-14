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

## Staging deploy, health and rollback

The sections above are for a private development run. This section is for the staging site
(https://staging.karmamgmt.in/records). It uses synthetic data only.

**Rules.**
- Staging is deployed by hand. Nothing deploys automatically from a push or a merge.
- Merge to `main` first (fast-forward only, after three consecutive clean check rounds and the owner's explicit
  go, see [CONTRIBUTING.md](../../CONTRIBUTING.md)). Then deploy `main` to staging, and then test the feature on
  staging as a user would. Report what you find.
- The owner approves each deploy before it runs.
- Never put a password, token or database connection string in a command line that is logged, in a document or
  in a ticket. The staging compose override and its secret mounts are kept on the server, not in git
  (see the header of `deploy/compose.staging.yaml`).

**Before the deploy.**
1. Note the commit that is running (the server checkout) and the running image id and start time.
2. Tag the running image as a rollback point named after the commit it holds:
   `records-demo:pre-main-<short sha>-<YYYYMMDD>`. If a tag already exists for that commit and date, do not reuse it.
3. Check free disk space. Staging was at 86 to 88 % used on 14 December 2026 (12 to 14 GB free).
4. Before any step of the document split (see below), take the backup listed there.

**Deploy.** Build the image `records-demo:local` from the commit being deployed and recreate the `records` service
with `deploy/compose.yaml` and the server's staging override. The container is `records-staging-records-1`. The exact commands
are the operator's. They are not scripted in this repository.

**After the deploy, check all of these.**
- The container start time is new and it has 0 restarts.
- `GET /api/health` answers 200 with `"status":"ok"`, `"store":"postgres"` and `"mode":"synthetic-development"`.
- The server checkout is the commit you meant to deploy.
- Then run the user-level checks: sign in, open Help signed in and signed out, produce a Maharashtra, Karnataka
  and Tamil Nadu register bundle, check the download approval gate, and count the Tamil Nadu hand-entry rows.

**Rollback.** Point `records-demo:local` at the rollback tag's image and recreate the container. Check health as
above. Since `2bcae11` was deployed, a rollback to `9435345` or an older build also needs the extra steps below:
stop every server and run `backend/storage/docsplit_rollback_users.sql` once before starting the older build.

**Rollback tags, 14 December 2026.** A tag is named after the commit whose build it holds. Tag names and image ids
are copied from the deploy records of that day. They were not re-read from the server when this page was written.

| Tag | Image |
|---|---|
| `records-demo:pre-main-48bcf7a-20261214` | `c1e6ee2f473f` |
| `records-demo:pre-main-e2be3a0-20261214` | `0b0c43074720` |
| `records-demo:pre-main-3396521-20261214` | `80889aeaf070` |
| `records-demo:pre-main-4559c14-20261214` | `1489dc607270` (the build that ran until `9435345` was deployed at 10:34 IST) |
| `records-demo:pre-main-9435345-20261214` | `90589d33719b` (the build that ran until `2bcae11` was deployed at 13:47:15 IST) |

**Two URLs that look like faults and are not.** `/records/api/*` returns the web app's HTML page, because the
web app calls `/api/v2` at the site root. Health checks use `/api/health`.

### Object storage (merged on main as `faf1ac7`, 14 December 2026)

Merged on `main` and deployed to staging with `2bcae11` at 13:47:15 IST on 14 December 2026. No `RECORDS_OBJECT_*` or
`RECORDS_S3_*` setting is set there, so generated files stay on disk. These settings do nothing unless they are set. Names only, with no values. If
`RECORDS_OBJECT_STORE` is unset the program behaves exactly as before.

| Variable | Meaning |
|---|---|
| `RECORDS_OBJECT_STORE` | Unset, `fs` or `s3` |
| `RECORDS_OBJECT_STORE_DIR` | Directory for the `fs` store |
| `RECORDS_S3_ENDPOINT`, `RECORDS_S3_BUCKET`, `RECORDS_S3_REGION` | S3-compatible target (`auto` for Cloudflare R2) |
| `RECORDS_S3_ACCESS_KEY_ID_FILE` or `RECORDS_S3_ACCESS_KEY_ID`; `RECORDS_S3_SECRET_ACCESS_KEY_FILE` or `RECORDS_S3_SECRET_ACCESS_KEY` | Credentials. Prefer the `_FILE` form so the secret is a mounted file |
| `RECORDS_S3_PATH_STYLE`, `RECORDS_S3_SSE`, `RECORDS_S3_PREFIX` | Addressing style, server-side encryption and key prefix |
| `RECORDS_OBJECT_DUAL_WRITE` | On by default. `off` stops writing to disk |
| `RECORDS_OBJECT_DISK_FALLBACK` | On by default. Set `off` only after a clean backfill |
| `RECORDS_OBJECT_BACKFILL` | `on` copies existing files into the store at start-up and writes a report |

**Notice-pack state.** This branch also moves notice-pack state from `notices.json` into `records.notice_state` when
Postgres is configured. This happens even when `RECORDS_OBJECT_STORE` is unset. On first start:

- A populated `notices.json` is imported once into `records.notice_state`.
- A server that has no `notices.json`, or an empty one, seeds the row with the empty state, marked as not imported.
- If a populated `notices.json` is found later, it replaces that empty seed under a row lock and the row is marked imported.
- Once imported, nothing is imported again, so a second server or a restart never re-imports or overwrites the state.
- An empty state never overwrites a populated `notices.json`. The file stays as a cache and rollback copy.

Back up `DataDir/notices.json` before the first deploy of this code. After the deploy, check that the notice packs
that existed before are still listed.

Rollout order, and rollback (unset `RECORDS_OBJECT_STORE` and restart), are in [phase2-next.md](../architecture/phase2-next.md).

### Document split (merged on main as `a0eef81` and `2bcae11`, 14 December 2026)

Merged on `main` and deployed to staging with `2bcae11` at 13:47:15 IST on 14 December 2026, by stop-then-start, with a database
backup taken first (`records-pre-2bcae11-20261214-1346.dump`, 4.7 MB). Every deploy of this code follows these rules:

- **Stop, then start.** Stop the running server completely, then start the new one. Never run an old and a new
  server at the same time: the old one's projection deletes the new one's session rows.
- **Back up first:** `pg_dump` of `records.platform_document`, `records.user_session`, `records.app_user` and
  `records.membership`, plus a copy of `DataDir` (`platform.json` and the side-store JSON files).
- **Rolling back signs everyone out.** An older build rewrites `user_session` from a document that has no
  sessions. No data is lost, but tell users first.
- **Roll back users with the script.** An older build reads users only from the document. With every server
  stopped, run `backend/storage/docsplit_rollback_users.sql` once, then start the older build. The script
  locks the document row and puts every table-held user back into the document. It is idempotent and is never
  applied automatically.

## Check rounds before a merge

A round is one full pass of these steps on the exact commit that would be merged:

1. `go build ./...`, `go vet ./...` and `gofmt -l` (empty) in `backend/`.
2. The full Go tests, `go test -count=1 -timeout 40m ./...`, against a fresh local Postgres database
   (`RECORDS_TEST_DATABASE_URL`). Drop the database afterwards.
3. `npm run build` and `npx vitest run` in `frontend/`.
4. The secret scan over the lines the branch adds.
5. The push-lock check: `git remote -v` shows `origin` with the push URL `no-push-disabled`.
6. For a docs change, a link check of the changed Markdown files.

Three consecutive clean rounds are needed. If a round fails, fix the cause and restart the count. After a push,
restore the disabled push URL: `git remote set-url --push origin no-push-disabled`.

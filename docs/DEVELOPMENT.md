# Development guide

This guide explains how to run, configure and test Records on a developer machine. Use synthetic data
only; never load real employee or client files into a local build.

## Prerequisites

| Tool | Version / notes |
|---|---|
| Linux | Development and CI platform |
| Go | 1.26 or later (`backend/go.mod`) |
| Node.js | 22.22.2+ or 24.15+ |
| Python 3 | With `openpyxl`, used by intake and the independent checkers |
| Chromium | Renders register PDFs; Playwright's bundled build works |
| LibreOffice | Converts notice and abstract DOCX files to PDF |
| poppler-utils | `pdftotext` / `pdftoppm`, used by verifiers and previews |
| PostgreSQL | Optional locally; without it the API uses a file store |

## Run the API

```sh
cd backend
go build -buildvcs=false -o /tmp/records-api .
RECORDS_DEVELOPMENT_MODE=synthetic-only DATA_DIR="$(mktemp -d)" \
RECORDS_PDF_ENGINE=chromium \
RECORDS_CHROMIUM_PATH=/abs/path/chrome RECORDS_CHROMIUM_SHA256="$(sha256sum /abs/path/chrome | cut -d' ' -f1)" \
RECORDS_SOFFICE_PATH=/abs/path/soffice.bin RECORDS_SOFFICE_SHA256="$(sha256sum /abs/path/soffice.bin | cut -d' ' -f1)" \
/tmp/records-api
```

The API listens on `127.0.0.1:8080` by default.

## Run the web application

```sh
cd frontend
npm ci
npm run dev        # http://127.0.0.1:5173, proxies API calls to 127.0.0.1:8080
```

## Run with Docker Compose

```sh
docker compose -f deploy/compose.yaml -f deploy/compose.dev.yaml up --build
# http://localhost:8080
```

The development override allows the session cookie over plain HTTP. `compose.yaml` alone sets the
cookie to HTTPS-only.

## Configuration

All configuration comes from environment variables. Secrets belong only in the environment or a
private secret store, never in the repository.

| Variable | Purpose |
|---|---|
| `RECORDS_DEVELOPMENT_MODE` | Set to `synthetic-only` for local development |
| `DATA_DIR` | Directory for the local file store |
| `RECORDS_DATABASE_URL` | PostgreSQL connection string; unset uses the file store |
| `RECORDS_LISTEN` | Listen address (`host:port`); loopback by default |
| `RECORDS_PDF_ENGINE` | `chromium` for register PDFs |
| `RECORDS_CHROMIUM_PATH`, `RECORDS_CHROMIUM_SHA256` | Pinned Chromium binary and its checksum |
| `RECORDS_SOFFICE_PATH`, `RECORDS_SOFFICE_SHA256` | Pinned LibreOffice binary and its checksum |
| `RECORDS_STATIC_DIR` | Built frontend files served by the API |
| `RECORDS_PUBLIC_BASE_URL` | Public base URL used in links |
| `RECORDS_SECURE_COOKIES` | `false` only for local plain-HTTP development |
| `RECORDS_DEMO_PASSWORD` | Password for seeded demo accounts; random when unset |
| `RECORDS_SMTP_HOST`, `RECORDS_SMTP_PORT`, `RECORDS_SMTP_USERNAME`, `RECORDS_SMTP_PASSWORD`, `RECORDS_SMTP_FROM` | Outgoing mail |
| `RECORDS_LLM_API_URL`, `RECORDS_LLM_API_KEY`, `RECORDS_LLM_MODEL` | Optional AI provider for the SMERA assistant's hybrid mode |
| `RECORDS_LOGIN_RATE_LIMIT` | Sign-in attempts allowed per window, as `attempts/window` such as `100/5m`. The default is `100/5m` (also used for an empty or malformed value); `off`, `0`, `false` or `none` turns the limit off. The count is shared through Postgres when a database is configured |
| `RECORDS_TEST_DATABASE_URL` | Throwaway PostgreSQL database for backend tests |
| `RECORDS_LOGIN_PROFILE=1` | Opt-in Postgres sign-in latency test in `backend/platform` (also `RECORDS_LOGIN_PROFILE_BUNDLES` and `RECORDS_LOGIN_PROFILE_MAX_MS`); it needs `RECORDS_TEST_DATABASE_URL` |

## Testing

```sh
# Backend
cd backend && go build ./... && go vet ./... && go test ./...

# Frontend
cd frontend && npm run build && npx vitest run

# Browser journeys (API and Vite running)
cd frontend && RECORDS_E2E_CHROMIUM=/abs/path/chrome npx playwright test

# Independent output checkers (no application code)
python3 -I qa/verify_bundle.py ...
python3 -I qa/verify_notices.py ...
python3 -I qa/verify_ecr.py ...
```

More operational detail is in the [runbook](project/RUNBOOK.md).

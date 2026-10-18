# Records

Records is the development workspace for reviewing workforce inputs and preparing traceable registers and returns within Complymgmt.ai.

The product objective is straightforward: preserve the supplied source, ask for missing facts explicitly, make every material mapping and review decision visible, and retain the evidence behind an output. A file that looks complete is not enough. The source, values, applicable format and review must support it.

**Product direction:** Pratik Vaidya, Karma Management Global Consulting Solutions.

## Current position

This is a **synthetic-data development handoff**, not a production release. The Go API and Vue workspace implement intake, mapping, validation, review and bounded preparation workflows. PostgreSQL repository code and schema are present, but PostgreSQL is **not integrated into the running application**. Source-driven Form T PDF generation is **blocked**. The exact bilingual Form T layout remains **unresolved and unqualified**.

Read [STATUS.md](STATUS.md) before evaluating readiness. Historical implementation notes are retained for engineering context; their old test counts do not establish a release.

## What is included

- Go API with CSV/XLSX intake, source-boundary review, positional mappings, exact-decimal validation and retained source lineage
- Vue 3, Quasar and Vite workspace with guided intake, reusable mapping templates, missing-input collection, review and history
- Synthetic Form T source-readiness and complete-source workflows; the separately pinned generation workers are not bundled
- Access, privacy, collection-planning, commercial, returns and storage packages with bounded test coverage
- Experimental Form XVII/data-quality renderer source, required template and licensed fonts; this is a separate path from Form T
- Synthetic tests, blank starters and labelled sample fixtures

The catalogue is design metadata. It does not establish legal applicability, nationwide coverage or a qualified form library. Supplied specimen sheets contain illustrative rules and sample records only.

## Run locally

Use a Linux development environment. The process adapters use Unix process groups; the Python renderer also uses Unix modules. Windows and macOS execution have not been qualified.

Requirements:
- Official Go 1.23 or newer
- Node.js 22.22.2+ within the 22.x line or 24.15.0+ within the 24.x line, as required by the lockfile; Node 24.19.0 was used for this handoff check
- npm
- The separate experimental renderer imports Python 3, openpyxl and PyMuPDF. Its dependency version/security approval is outstanding; do not provision or run that path until reviewed.

Start the API with a fresh directory containing synthetic data only:

```sh
cd backend
go mod download
RECORDS_DEVELOPMENT_MODE=synthetic-only DATA_DIR="$(mktemp -d)" go run -buildvcs=false .
```

In a second terminal:

```sh
cd frontend
npm ci
npm run dev
```

Open http://127.0.0.1:5173. The API listens on 127.0.0.1:8080. Keep both services private and local. Client IDs partition development data; they do not authenticate users. Do not upload employee or client data into this build.

## Build and test

```sh
cd backend
go build ./...
go test -skip 'TestApplicationRealRendererSyntheticSequence|TestApplicationGoPrivacy' ./...
cd storage
go test ./...
```

```sh
cd frontend
npm ci
npm run build
npm exec -- vitest run --maxWorkers=1 --no-file-parallelism --exclude '**/*live*' --exclude '**/flow.test.js'
```

The Go command above excludes tests that invoke the unqualified renderer. Leave native renderer/Form T integration flags unset. Broader native tests require the dependency approvals described below.

Frontend tests also include real-API cases and optional external-service cases. Start a disposable synthetic API for live tests. The default complete test command does not provision the missing evidence bridge or Form T workers. See [DEPENDENCIES.md](DEPENDENCIES.md) for exact boundaries and [VERIFICATION.md](VERIFICATION.md) for checks actually performed on this handoff.

## Engineering priorities

1. Complete and independently verify the source-driven Form T output path against the exact approved bilingual specimen.
2. Wire the PostgreSQL repository and prove isolation, concurrency, recovery and restart behaviour against a real database.
3. Integrate trusted identity, establishment scope, privacy controls and durable artifact storage.
4. Qualify applicability, legal sources, form layouts and language behaviour before any statutory or production claim.

## Source and licensing

This snapshot consolidates an existing development implementation under the product direction above. Existing dependency identities, licence notices, source hashes and provenance remain intact. No new open-source licence is introduced by this handoff.

See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md), [EXCLUSIONS.md](EXCLUSIONS.md) and [MANIFEST.json](MANIFEST.json). No credentials, live databases, client records, operational logs, installed dependencies or compiled executables belong in this repository.

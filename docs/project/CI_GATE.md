# CI gate

Status: prepared on branch `ci-gate-rotation-prep-20261214` (14 Dec 2026).
The workflow change is in the repository, but **branch protection is not
changed**. Turning the gate on is a repository-owner setting (see below).

## What runs

`.github/workflows/ci.yml` runs on every pull request, every push to `main`,
and manually (`workflow_dispatch`). It mirrors the local check-round scripts
(build, vet, gofmt, full Go tests against Postgres, frontend build, vitest,
secret scan, markdown link check):

| Job (check name) | Steps | Blocking |
| --- | --- | --- |
| `core-gate` | `go build ./...`, `go vet ./...`, gofmt check, fast core package tests with no quarantine | yes |
| `backend` | `go build ./...`, `go vet ./...`, gofmt check, `go test -count=1 ./...` against a `postgres:16` service container (`RECORDS_TEST_DATABASE_URL`), quarantine check (`.github/ci/quarantine-go.txt`, currently empty) | yes |
| `frontend` | `npm ci`, `npx vite build`, `npx vitest run`, quarantine check (`.github/ci/quarantine-vitest.txt`, currently empty) | yes |
| `security` | secret-pattern scan of every tracked file (`.github/ci/secret_scan.py`), `govulncheck@v1.11.0`, `npm audit` (high and above, best effort) | yes, except npm audit |
| `markdown-links` | relative links and anchors in every tracked Markdown file (`.github/ci/linkcheck.py`) | yes |

Changes in this preparation:

- gofmt check added to `core-gate` and `backend` (fails if `gofmt -l .` lists a file).
- The backend test database moved from `postgres:17` to `postgres:16`.
- New `markdown-links` job. The repository had no committed link checker; the
  script is the check used by the local docs rounds, applied to all tracked
  Markdown files (51 relative links in 103 files, 0 broken on this branch).
- Every action is pinned to a full commit SHA:
  - `actions/checkout@11d5960a326750d5838078e36cf38b85af677262` (v4.2.2)
  - `actions/setup-go@40f1582b2485089dde7abd97c1529aa768e1baff` (v5.5.0)
  - `actions/setup-node@49933ea5288caeca8642d1e84afbd3f7d6820020` (v4.4.0)
- Workflow permissions stay read-only (`contents: read`).

The workflow was checked with actionlint 1.7.12 (no findings).

## Settings the owner must turn on (not done by this change)

In GitHub: repository **Settings → Branches → Add branch ruleset** (or
**Add rule**) for `main`:

1. Target: branch `main` (include default branch). Enforcement: Active.
2. **Require a pull request before merging**: on. Required approvals can stay
   0 if the owner merges their own PRs; otherwise 1.
3. **Require status checks to pass**: on, and **Require branches to be up to
   date before merging**: on. Required checks (exact names):
   - `core-gate`
   - `backend`
   - `frontend`
   - `security`
   - `markdown-links`
4. **Require linear history**: on.
5. **Block force pushes** (do not allow force pushes): on.
6. **Restrict deletions** (do not allow deletions): on.
7. Recommended: do not allow bypassing the rules, so the gate applies to
   administrators too.

The checks appear in the list only after the workflow has run once on a pull
request or on `main`.

Merges to `main` still follow the project rules: fast-forward only, 3
consecutive clean local check rounds, and the owner's explicit go.

## Local equivalent

    cd backend && go build ./... && go vet ./... && test -z "$(gofmt -l .)"
    RECORDS_TEST_DATABASE_URL=postgres://... go test -count=1 ./...
    cd frontend && npm run build && npx vitest run
    python3 .github/ci/secret_scan.py
    python3 .github/ci/linkcheck.py

# CI gate

Status: the workflow runs on GitHub (repository public since 14 Dec 2026).
The ruleset on `main` is described below and is applied once the five checks
are green on main.

## What runs

`.github/workflows/ci.yml` runs on every pull request, every push to any branch,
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

## Branch ruleset on `main` (to apply once the checks are green on main)

The owner approved ("Go", 14 Dec 2026) a ruleset on `main`. While the
repository was private on the GitHub Free plan the rulesets and
branch-protection APIs answered HTTP 403 ("Upgrade to GitHub Pro or make this
repository public to enable this feature"). The owner made the repository
public on 14 Dec 2026 (17:11 IST), which enables rulesets and also makes
Actions minutes free.

The ruleset is created only after all five checks are green on the current
head of `main`; with the checks required, GitHub rejects a push to `main`
whose SHA has not passed them.

Why no pull-request requirement: the owner's flow is fast-forward-only pushes
of SHAs that already passed 3 local check rounds (CONTRIBUTING.md). GitHub's
"rebase and merge" would rewrite those SHAs, so a PR requirement would break
the "merge exactly the tested SHA" rule.

How a change should reach `main` once the ruleset exists: push the branch (CI
runs on every branch push and on every pull request), wait for the five checks
to be green on that SHA, then fast-forward `main` to the same SHA. GitHub
rejects a push to `main` whose SHA does not already have the required checks
passing.

Settings:

1. Target: the default branch (`main`). Enforcement: **Active**. No bypass actors.
2. **Require status checks to pass**, with **Require branches to be up to
   date before merging** (strict) on. Required checks (exact names):
   - `core-gate`
   - `backend`
   - `frontend`
   - `security`
   - `markdown-links`
3. **Require linear history**: on.
4. **Block force pushes** (`non_fast_forward`): on.
5. **Restrict deletions**: on.
6. **Require a pull request**: off (see above).

## First GitHub runs (14 Dec 2026)

- Until 14 Dec 2026 17:11 IST every run failed in about 2 seconds with zero
  steps and the annotation "The job was not started because recent account
  payments have failed or your spending limit needs to be increased." Making
  the repository public removed that block.
- The first real run exposed one environment gap: the XLSX renderers run
  `python3 -I` and need `openpyxl`, which the runner lacks, so 36 Go tests
  failed with "python3 with openpyxl is required". The `core-gate` and
  `backend` jobs now install `openpyxl==3.1.5` (the version pinned in
  `deploy/Dockerfile`) into the system site-packages.
- With openpyxl alone, `TestGoldenRegisters` still differed from the committed
  digests: openpyxl writes XML differently without `lxml`, and silently omits
  embedded images (the logo on the CLRA forms, `xl/media/image1.jpeg`) without
  Pillow. The two jobs therefore also install `lxml==6.2.1` and
  `pillow==13.0.0`, the packages the baselines were taken with.
  Note for deployment: `deploy/Dockerfile` installs only openpyxl, so the
  production image writes XLSX registers without those embedded images. Decide
  whether to add Pillow there.
- Secret scanning and push protection are off by default on a public
  repository: turn them on under Settings → Code security.

Merges to `main` still follow the project rules: fast-forward only, 3
consecutive clean local check rounds, and the owner's explicit go.

## Local equivalent

    cd backend && go build ./... && go vet ./... && test -z "$(gofmt -l .)"
    RECORDS_TEST_DATABASE_URL=postgres://... go test -count=1 ./...
    cd frontend && npm run build && npx vitest run
    python3 .github/ci/secret_scan.py
    python3 .github/ci/linkcheck.py

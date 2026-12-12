# Contributing to Records

The repository-level guide is [CONTRIBUTING.md](../CONTRIBUTING.md). It covers branches, commit style, checks and the pull request checklist.

## Branches
- Never commit to `main` or push to it directly; staging is deployed by hand (not automatically).
- Name a branch `area-short-description[-YYYYMMDD]`, for example `quality-cleanup-20261209` or `records-team-gaps`. Keep one theme per branch.
- Keep branches off the current `main`. Delete a branch after its PR is merged.

## Commits
- Subject: `area: summary` in the imperative, 72 characters or fewer. For example `platform: keep a location's zone on a profile save`.
- Put the detail in the body (what changed, why, how it was checked), not the subject.
- No names, times or "WIP" in commits that go to a PR; squash those first.
- One theme per commit, and say in the body when a change is behaviour-preserving.

## Checks
- Locally: `cd backend && go build ./... && go vet ./... && go test ./...`, then `cd frontend && npx vite build && npx vitest run`. Backend tests that need Postgres read `RECORDS_TEST_DATABASE_URL`; use a throwaway database, never production.
- CI (`.github/workflows/ci.yml`) runs the same on every PR and on `main`. It fails only on a failure that is not in `.github/ci/quarantine-go.txt` or `.github/ci/quarantine-vitest.txt`. Do not add a new test to a quarantine list; fix it. Remove a line when its test starts passing.
- **Run 3 full check rounds (build, vet, test, vite build, vitest) before anything is merged to `main` or staging.** Compare each round with the base commit and report 0 new failures.
- Merge to `main` only when the owner asks for it. Staging is redeployed by hand; nothing deploys automatically.

## Rules
- No force push, and no history rewrite, unless the owner asks for it.
- Secrets live only in the environment (or a private secret store), never in the repo, docs, tests or logs. Seeded demo passwords come from `RECORDS_DEMO_PASSWORD` and new Karma desk seats from the one-time `RECORDS_DESK_INITIAL_PASSWORD`; see README.md.
- Keep new media (videos, large screenshots) out of git. Link to it instead.
- Do not merge conflicting work: check `git merge-tree --write-tree <your-branch> <other-open-branch>` against open PRs before you push.
- Do not edit catalogue content JSON in a code-quality change.

## Pull request checklist
The template in `.github/pull_request_template.md` carries the same list.

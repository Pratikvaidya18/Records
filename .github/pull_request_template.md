## What and why

## Checklist
- [ ] Branch is off the current `main` (fast-forward merge possible), one theme, no force push
- [ ] Commit subjects follow `area: summary` (72 characters or fewer); no WIP commits
- [ ] 3 consecutive clean check rounds run on this commit (build, vet, gofmt, go test, vite build, vitest, secret scan) with 0 new failures against the base commit
- [ ] CI is green; no new entry added to a quarantine list
- [ ] `git merge-tree` is clean against the other open PRs
- [ ] No secrets, passwords or personal sign-in details in code, docs, tests or logs
- [ ] No large media added to git
- [ ] Behaviour changes are listed here; a "no behaviour change" claim is backed by tests

## Checks run

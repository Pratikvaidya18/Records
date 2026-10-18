> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Synthetic Go privacy gate QA

2026-10-17. Local application integration only. No deployment, credentials, settings changes or real-data policy adoption.

## Successful evidence

- Python-generated executable parity: 111 vectors, 15 allow and 96 deny. Every Go decision, policy SHA256 and valid phase metadata output matches the Python reference. Reproduction matches under Python hash seeds 1 and 917.
- Golden fixture SHA256: `ea975737e955fe6466e35d5a34cf0600b02bac2f80d446198bdab93e74cde69d`.
- Includes read/write, policy start/end/review, approval/revocation/supersession, current grant/evidence, purpose/controller/processor/partition, categories/extra fields/minimization, minor/unknown age, clinical compartments, unknown/expired vendor/support/backup/AI flows, retention/hold-not-an-access-grant, historical dependencies, special-category/consent evidence, malformed schema/facts, Unicode canonicalization, and timestamp representation/boundary cases.
- `go test ./...` passes the application root and all its packages, preserving renderer/history tests. `storage` nested-module tests pass separately. Full root results are in `PRIVACY_TEST_RESULTS.txt`.
- Independent final `go test -race . ./privacy` passes (root 15.564s, privacy 1.877s), including reviewer-authored regression tests.
- Python privacy owner suite: 30 pass; existing independent privacy suite: 28 pass; unchanged scope owner suite: 33 pass.
- Actual HTTP integration uses real `render.Generate`, private repository/object fixtures, prepare, exact PDF preview and different-reviewer acceptance. Current policy/approval/evidence/flow/fields/historical source denials block preview. Revocation during rendering blocks the later commit check with no new metadata/object write.

## Independent review and corrections

A separate reviewer inspected the evaluator and fence and added `privacy/independent_test.go` plus `privacy_fence_independent_test.go`. Findings corrected before final tests:

1. Custom resolver returned well-formed but wrong-owner/ref or expired policy: evaluator now independently binds identity and time.
2. Typed Go phase slices passed schema normalization but bypassed evidence iteration: evaluator now canonicalizes an immutable copy before inspection.
3. Standard JSON normalization collapsed float version `1.0` into integer: evaluator now uses Python-compatible canonical copying.
4. Policy parser accepted timezone-bearing ISO variants that runtime checks rejected: all use the same parser.
5. Snapshot lacked explicit pinned source root: source exact revision/digest and root membership are now mandatory; digest encoding is checked. Cycles, duplicates, missing/unreachable versions and resource identity mismatches deny.

Initial run failures were corrected test-fixture issues (`render.Generate` pointer return and review's actual 201 status) plus `/tmp` capacity exhaustion. Workspace-backed test caches resolved capacity without deleting existing files. No golden mismatches remain.

## Blocking gates

The fixture lock is not coordinated with the separate registry/evidence mutations. Rechecks and interface contracts do not prove final-check-to-effect or distributed revocation safety. Production `PrivacyLeaseAuthority`, durable policy/approval/evidence/session/grant fencing with deadline bounds, actual source/derivative/egress classification, and source admission remain unimplemented/unconfigured. The registry is synthetic in-memory; no current real approval evidence or legal qualification is supplied.

No native PostgreSQL/pgx pooled/RLS/restart/restore result is claimed. Dedicated candidate/acceptance tables, entitlement/publication transaction, full statutory qualification, deletion/restore and rights/incident operations, and full V1 remain blocked. The existing executable is unchanged. Passing this report never authorizes real employee data or statutory release.

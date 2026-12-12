# Handoff verification

Date: 18 October 2026. Scope: this packaged development snapshot, using synthetic fixtures only.

## Build and source checks

- Go executable build passed with Go 1.27.2 and `-buildvcs=false`.
- Frontend production build passed with Node 24.19.0, Vite 7.3.7 and the supplied lockfile. Vite reported a JavaScript chunk larger than 500 kB; this remains a performance warning.
- The offline `npm ci` attempt could not complete because one package tarball was absent from cache. Verification therefore reused installed dependencies from a snapshot with a byte-identical package-lock, in a separate disposable directory. This is not a clean network-install verification.
- Go verification used the supplied vendored dependency sources in the disposable verification directory. The handoff retains manifests, sums and licence notices rather than vendor copies. A fresh network-based Go dependency installation was not tested.

## Go tests

- The first full Go suite passed the root application and all packages except one preview lifecycle case: `TestReviewRequiredNoReadOrDownloadAutoAccepts` returned `SYNTHETIC_RENDER_FAILED`.
- The preview package then passed three consecutive runs, and the complete Go suite passed on rerun. The initial intermittent failure is retained here; its root cause was not established and no functional patch was made to suppress it.
- Nested storage module unit tests passed. Native PostgreSQL integration skipped because no test database was configured. This does not verify PostgreSQL deployment, RLS, pooled concurrency or production integration.
- The broad Go runs did invoke existing synthetic legacy-renderer tests. That execution is recorded as it occurred; it does not approve the unqualified PyMuPDF dependency or remove its security/licensing hold. No further legacy-renderer execution was performed after that hold was clarified. The root README excludes those tests from the suggested core test command.
- Native Form T worker execution, original-blank-template opt-in tests and external privacy-vector regeneration were not established by these checks.

## Frontend tests

- The first parallel DOM run was killed with exit 137; no complete result was available.
- The first serial run recorded 360 passed and 104 failed across 22 files, with Vue context warnings. The reused dependency copy contained generated Vite caches from its earlier location. Those verification-only caches were removed without changing application source. The previously failing two-test entry-route file then passed.
- Final cache-clean serial DOM suite: **464 tests passed across 22 files**. The command was `vitest run --maxWorkers=1 --no-file-parallelism --exclude '**/*live*' --exclude '**/flow.test.js'`. No application source changed between the failed cached run and the passing cache-clean run.
- Real-API frontend suites, external evidence bridge integration, native Form T outputs and rendered-browser visual QA were not run for this handoff.

## Packaging and privacy

- First-party source text was scanned for credentials, machine-specific workspace paths and unnecessary tool-generation references. No release-blocking finding remained.
- Required embedded binaries, font notices and retained Go licence/patent notices were compared byte-for-byte with the supplied versions.
- Blank starters, labelled specimen/sample workbooks and synthetic fixtures were inspected. The source-output fixture's embedded original bytes were also checked and contain synthetic data.
- Source-driven Form T PDF remains blocked, exact bilingual Form T remains unresolved, and PostgreSQL remains unwired. See STATUS.md and DEPENDENCIES.md.

No clean-install, production, client-data, accessibility, security-certification or statutory-readiness conclusion is implied by these results. Historical raw operational logs are intentionally excluded from the package.

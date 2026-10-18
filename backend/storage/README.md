> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Durable storage adapter (integration candidate)

This nested Go module is intentionally **not wired into main.go**. The current API remains a synthetic-data JSON development application. Do not describe this as a production deployment.

## Implemented

- pgx/v5 PostgreSQL repository; every operation obtains tenant, client, actor, and operation-specific site grants from a required authentication adapter.
- Atomic revision compare-and-swap plus append-only snapshot, mapping/findings documents, review event, and artifact metadata in one transaction.
- Historical versions remain readable; immutable database triggers reject updates/deletes to history and artifact records.
- Composite tenant/client/batch foreign keys constrain corrections to the same batch; forced RLS guards every table. Canonical site sets are immutable per batch; full records/artifacts require access to every represented site. Empty or unknown scope requires server-verified organization-wide authority.
- Explicit transactions set tenant/client context with transaction-local set_config, avoiding pooled-session scope leakage.
- Private binary object storage is an interface only. Metadata is immutable, unique object keys cannot be repointed, corrections append a new artifact linked to an existing same-scope predecessor.
- Production constructor requires DSN and authentication adapter and rejects superuser/BYPASSRLS, privileged role flags, table owners/members, schema CREATE, TRUNCATE/DELETE, historical UPDATE, and UPDATE of batch columns other than revision. It also requires forced RLS and the site-aware schema. It never falls back to JSON.
- Read-only legacy fixture planning preserves original snapshots and reports their SHA256. No application data was modified.

## Integration and operational gates

1. Deploy an actual authenticated session/membership adapter. Authenticate must derive scope from trusted identity and authorize the selected client and current operation. Map storage Client to access.Organization. OrganizationWide and AllowedSites must come from current server-directory grants capable of the requested action (billing-only grants confer no record access). A caller-controlled tenant/site header or query filter is not authentication. Pass one required ResourceSiteResolver to Open; it must validate the complete candidate (snapshot, documents and artifact scope) against trusted persisted domain sources, not accept site labels from Change.Snapshot. Creating a batch requires canonical validated intake records first. Missing resolver fails closed. Access.Service action/assurance checks still precede repository calls; payment never grants site authority.
2. Apply embedded schema.sql with an authorized migration identity. Use a separate runtime role with schema USAGE, SELECT/INSERT on all four tables, and UPDATE(revision) only on batches. No ownership, CREATE, DELETE, TRUNCATE, superuser, or BYPASSRLS privileges. The schema namespace is `records`, separate from the old outline. Apply the migration in one transaction. Startup privilege checks are defense in depth, not proof of policy/trigger integrity: deployment must verify the exact reviewed policies/triggers and absence of additional permissive policies, then pass the real PostgreSQL isolation/rollback suite before wiring.
3. Configure TLS to remote PostgreSQL, private networking, backups/restore verification, retention, monitoring, bounded DB query timeouts, and secrets delivery. DSNs must never be logged.
4. Implement PrivateObjects with private bucket/prefix authorization, immutable conditional writes, server-side content length/hash verification and authenticated downloads. Upload blobs before DB commit; reclaim verified unreferenced orphans after a grace period. PostgreSQL and object storage cannot be committed atomically together.
5. The service must validate domain transitions, findings/mapping schema and legal-review authority before Commit. Generic JSON snapshots intentionally preserve the existing domain model; this adapter does not declare a record legally correct.
6. Switch the application routes through this repository and disable synthetic JSON routes in production. Do not add a silent JSON fallback.

## Existing development fixtures

Leave data/store.json untouched. First take an explicitly authorized private backup and inventory it using PlanLegacy. Review each client's tenant assignment; client IDs alone do not establish membership. Keep the original bytes and returned SHA256. Import into a separate development database first. Preserve whole batch snapshots (including historical previews, reports, outputs, and source revisions), append mapping/report rows as appropriate, upload and verify original XLSX/PDF bytes privately, then commit immutable metadata with original correction relationships. Record the verified importer identity and migration origin in review metadata. Legacy batches with unknown site membership remain organization-wide-only; do not infer grants from old client IDs. Batch site membership cannot be narrowed or widened by a normal commit; use a new batch for a genuinely changed site set. Storage revisions start at 1; original application revisions remain in the snapshot. Compare counts, hashes, corrections and downloads before cutover. Automatic production migration is deliberately absent because fixtures are synthetic and have no verified tenant identity.

## Tests

From this directory:

    GOPATH=<operator-local-path> GOCACHE=<operator-local-path> go test -race -v ./...

For integration tests, use a **fresh disposable database** with schema.sql applied and an unprivileged runtime role, then set RECORDS_TEST_DSN. Tests cover repository reconnect persistence, different tenant/client isolation, all-or-nothing rollback, a concurrent optimistic conflict, immutable artifact SQL mutation denial, correction links, missing-predecessor rollback, mixed-site full-containment, unknown-site denial, filtered counts and direct child SQL metadata exclusion. Database triggers and RLS are present but not execution-verified. Integration test fixed IDs mean the database must be reset before another run.

Real PostgreSQL execution is currently **unverified**: official Debian 17.11 packages were signature-verified through apt and extracted locally; initdb succeeded, but the sandbox denied Unix-socket creation. The sandbox escalation route failed before launch (`bwrap` read-only-path initialization error). No listener started. No production database, account, credentials, or application fixture was touched.

Sources: https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool ; https://www.postgresql.org/docs/current/ddl-rowsecurity.html ; https://www.postgresql.org/docs/current/transaction-iso.html

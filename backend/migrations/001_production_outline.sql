-- DESIGN OUTLINE ONLY. Not wired to the local development API, not deployed.
-- Authenticated tenant/client membership and transaction-local tenant context
-- must be implemented before enabling production database access.
CREATE TABLE tenants (id uuid PRIMARY KEY, name text NOT NULL);
CREATE TABLE clients (id uuid PRIMARY KEY, tenant_id uuid NOT NULL REFERENCES tenants(id), name text NOT NULL, UNIQUE(tenant_id,id));
CREATE TABLE batches (id uuid PRIMARY KEY, tenant_id uuid NOT NULL, client_id uuid NOT NULL, reporting_period date NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), revision integer NOT NULL, FOREIGN KEY(tenant_id,client_id) REFERENCES clients(tenant_id,id), UNIQUE(tenant_id,client_id,id));
CREATE TABLE source_files (id uuid PRIMARY KEY, tenant_id uuid NOT NULL, client_id uuid NOT NULL, batch_id uuid NOT NULL, sha256 text NOT NULL, object_key text NOT NULL, original_name text NOT NULL, parser_version text NOT NULL, FOREIGN KEY(tenant_id,client_id,batch_id) REFERENCES batches(tenant_id,client_id,id));
CREATE TABLE mapping_profiles (id uuid PRIMARY KEY, tenant_id uuid NOT NULL, client_id uuid NOT NULL, version integer NOT NULL, schema_hash text NOT NULL, reviewed_definition jsonb NOT NULL, approved_by uuid NOT NULL, approved_at timestamptz NOT NULL, FOREIGN KEY(tenant_id,client_id) REFERENCES clients(tenant_id,id));
CREATE TABLE validation_reports (id uuid PRIMARY KEY, tenant_id uuid NOT NULL, client_id uuid NOT NULL, batch_id uuid NOT NULL, version integer NOT NULL, manifest jsonb NOT NULL, findings jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), FOREIGN KEY(tenant_id,client_id,batch_id) REFERENCES batches(tenant_id,client_id,id));
CREATE TABLE artifacts (id uuid PRIMARY KEY, tenant_id uuid NOT NULL, client_id uuid NOT NULL, batch_id uuid NOT NULL, version integer NOT NULL, manifest_hash text NOT NULL, content_hash text NOT NULL, object_key text NOT NULL, artifact_kind text NOT NULL, supersedes uuid REFERENCES artifacts(id), FOREIGN KEY(tenant_id,client_id,batch_id) REFERENCES batches(tenant_id,client_id,id), UNIQUE(batch_id,manifest_hash,artifact_kind));
-- REQUIRED BEFORE USE: authenticated membership FK, row-level security policies,
-- FORCE ROW LEVEL SECURITY, immutable audit log, constrained JSON schemas,
-- exact-decimal money columns, key management, backups and deletion policies.

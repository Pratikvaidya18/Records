-- Tenant boundary for one shared database.
-- A person can belong to many tenants. A tenant can be hosted in many
-- environments (shared cloud, a subdomain, or on-prem). A consultant tenant
-- can serve many client tenants. A contractor tenant can hold many site
-- contracts. Every tenant-owned row carries tenant_id and forced row security.
-- records.platform_document is not this boundary.

CREATE TABLE IF NOT EXISTS records.environment (
 id text PRIMARY KEY,
 kind text NOT NULL CHECK (kind IN ('shared', 'subdomain', 'on_prem')),
 host text NOT NULL,
 UNIQUE (host)
);

CREATE TABLE IF NOT EXISTS records.tenant (
 id text PRIMARY KEY,
 name text NOT NULL,
 kind text NOT NULL CHECK (kind IN ('company', 'consultant', 'contractor', 'managed_service')),
 country_code text NOT NULL DEFAULT 'IN',
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS records.tenant_environment (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 environment_id text NOT NULL REFERENCES records.environment (id),
 subdomain text,
 PRIMARY KEY (tenant_id, environment_id)
);

CREATE TABLE IF NOT EXISTS records.app_user (
 id text PRIMARY KEY,
 email text NOT NULL UNIQUE,
 name text NOT NULL,
 password_hash text NOT NULL,
 home_tenant_id text REFERENCES records.tenant (id),
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS records.membership (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 user_id text NOT NULL REFERENCES records.app_user (id),
 role text NOT NULL,
 location_ids text[] NOT NULL DEFAULT ARRAY[]::text[],
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, user_id)
);

CREATE TABLE IF NOT EXISTS records.entity (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 kind text NOT NULL CHECK (kind IN ('company', 'client', 'employer')),
 name text NOT NULL,
 code text,
 country_code text NOT NULL DEFAULT 'IN',
 status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
 is_default boolean NOT NULL DEFAULT false,
 parent_entity_id text,
 version int NOT NULL DEFAULT 1 CHECK (version > 0),
 PRIMARY KEY (tenant_id, id),
 UNIQUE (tenant_id, code)
);

ALTER TABLE records.entity DROP CONSTRAINT IF EXISTS entity_parent_fk;
ALTER TABLE records.entity ADD CONSTRAINT entity_parent_fk
 FOREIGN KEY (tenant_id, parent_entity_id) REFERENCES records.entity (tenant_id, id);

CREATE TABLE IF NOT EXISTS records.location (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 entity_id text,
 name text NOT NULL,
 state text NOT NULL,
 city text NOT NULL,
 pin text,
 address text,
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, entity_id) REFERENCES records.entity (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.location_establishment (
 tenant_id text NOT NULL,
 location_id text NOT NULL,
 establishment_type text NOT NULL CHECK (establishment_type IN ('shop', 'commercial', 'factory', 'contractor_site', 'bocw_site')),
 PRIMARY KEY (tenant_id, location_id, establishment_type),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.engagement (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 client_tenant_id text NOT NULL REFERENCES records.tenant (id),
 entity_id text,
 scope text,
 start_date date,
 end_date date,
 PRIMARY KEY (tenant_id, id),
 UNIQUE (tenant_id, client_tenant_id, entity_id),
 FOREIGN KEY (tenant_id, entity_id) REFERENCES records.entity (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.contract (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 location_id text NOT NULL,
 principal_name text NOT NULL,
 work_order text NOT NULL,
 start_date date NOT NULL,
 end_date date NOT NULL,
 headcount_cap int CHECK (headcount_cap IS NULL OR headcount_cap >= 0),
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.assignment (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 contract_id text NOT NULL,
 location_id text NOT NULL,
 employee_code text NOT NULL,
 period_from text NOT NULL,
 period_to text NOT NULL,
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, contract_id) REFERENCES records.contract (tenant_id, id),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.signatory (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 name text NOT NULL,
 designation text NOT NULL,
 email text,
 PRIMARY KEY (tenant_id, id),
 UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS records.file_signature (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 file_sha256 text NOT NULL CHECK (file_sha256 ~ '^[a-f0-9]{64}$'),
 signatory_id text,
 name text NOT NULL,
 designation text NOT NULL,
 reference text NOT NULL,
 signed_at timestamptz NOT NULL,
 electronic boolean NOT NULL DEFAULT true,
 file_bound boolean NOT NULL DEFAULT true,
 dsc boolean NOT NULL DEFAULT false CHECK (dsc = false),
 aadhaar_esign boolean NOT NULL DEFAULT false CHECK (aadhaar_esign = false),
 PRIMARY KEY (tenant_id, file_sha256),
 FOREIGN KEY (tenant_id, signatory_id) REFERENCES records.signatory (tenant_id, id)
);

ALTER TABLE records.location ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
-- Location names are unique per client (entity_key = the location's entity
-- id, '' for none), case-insensitive, not per tenant. Databases created with
-- UNIQUE (tenant_id, name) drop it; existing rows are kept. If old rows repeat
-- a name within a client the index is skipped with a warning, not an error.
ALTER TABLE records.location ADD COLUMN IF NOT EXISTS entity_key text NOT NULL DEFAULT '';
ALTER TABLE records.location DROP CONSTRAINT IF EXISTS location_tenant_id_name_key;
DO $$ BEGIN
 CREATE UNIQUE INDEX IF NOT EXISTS location_tenant_entity_name_key ON records.location (tenant_id, entity_key, lower(name));
EXCEPTION WHEN unique_violation THEN
 RAISE WARNING 'records.location: names repeat within a client; location_tenant_entity_name_key not created';
END $$;
ALTER TABLE records.app_user ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE records.tenant ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;

-- Login knows the email before it knows the tenant. The function returns one
-- account. It does not check the password.
CREATE OR REPLACE FUNCTION records.lookup_user(em text)
RETURNS TABLE (
 id text, email text, name text, password_hash text, home_tenant_id text,
 detail jsonb, role text, location_ids text[]
) LANGUAGE sql STABLE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
 SELECT u.id, u.email, u.name, u.password_hash, COALESCE(u.home_tenant_id, ''),
        COALESCE(u.detail, '{}'::jsonb), COALESCE(m.role, ''), COALESCE(m.location_ids, ARRAY[]::text[])
 FROM records.app_user u
 LEFT JOIN records.membership m ON m.user_id = u.id AND m.tenant_id = u.home_tenant_id
 WHERE lower(u.email) = lower(em)
 LIMIT 1;
$$;

CREATE OR REPLACE FUNCTION records.user_in_tenant(uid text, tid text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET row_security = off AS $$
 SELECT EXISTS (SELECT 1 FROM records.membership m WHERE m.user_id = uid AND m.tenant_id = tid);
$$;

CREATE OR REPLACE FUNCTION records.environment_visible(eid text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET row_security = off AS $$
 SELECT EXISTS (
  SELECT 1 FROM records.tenant_environment te
  WHERE te.environment_id = eid AND te.tenant_id = current_setting('records.tenant', true)
 );
$$;

DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY[
  'tenant','tenant_environment','app_user','membership','entity','location',
  'location_establishment','engagement','contract','assignment','signatory','file_signature','environment'
 ] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS tenant_scope ON records.%I', t);
 END LOOP;
END $$;

CREATE POLICY tenant_scope ON records.tenant
 USING (id = current_setting('records.tenant', true))
 WITH CHECK (id = current_setting('records.tenant', true));

CREATE POLICY tenant_scope ON records.environment
 USING (records.environment_visible(id))
 WITH CHECK (records.environment_visible(id));

CREATE POLICY tenant_scope ON records.tenant_environment
 USING (tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

CREATE POLICY tenant_scope ON records.app_user
 USING (id = current_setting('records.actor', true) OR records.user_in_tenant(id, current_setting('records.tenant', true)))
 WITH CHECK (id = current_setting('records.actor', true) OR records.user_in_tenant(id, current_setting('records.tenant', true)));

CREATE POLICY tenant_scope ON records.membership
 USING (tenant_id = current_setting('records.tenant', true) OR user_id = current_setting('records.actor', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY[
  'entity','location','location_establishment','engagement','contract','assignment','signatory','file_signature'
 ] LOOP
  EXECUTE format('CREATE POLICY tenant_scope ON records.%I USING (tenant_id = current_setting(''records.tenant'', true)) WITH CHECK (tenant_id = current_setting(''records.tenant'', true))', t);
 END LOOP;
END $$;

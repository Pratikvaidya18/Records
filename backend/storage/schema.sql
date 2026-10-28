CREATE SCHEMA IF NOT EXISTS records;
CREATE TABLE IF NOT EXISTS records.batches (
 tenant text NOT NULL, client text NOT NULL, id text NOT NULL, revision bigint NOT NULL CHECK(revision>0),
 site_ids text[] NOT NULL DEFAULT ARRAY[]::text[],
 PRIMARY KEY(tenant,client,id));
CREATE TABLE IF NOT EXISTS records.versions (
 tenant text NOT NULL, client text NOT NULL, batch text NOT NULL, revision bigint NOT NULL,
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'), created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(tenant,client,batch,revision), FOREIGN KEY(tenant,client,batch) REFERENCES records.batches(tenant,client,id));
CREATE TABLE IF NOT EXISTS records.documents (
 tenant text NOT NULL, client text NOT NULL, batch text NOT NULL, revision bigint NOT NULL,
 kind text NOT NULL CHECK(kind IN ('mapping','findings','review')), id text NOT NULL,
 payload jsonb NOT NULL, PRIMARY KEY(tenant,client,batch,revision,kind,id),
 FOREIGN KEY(tenant,client,batch,revision) REFERENCES records.versions(tenant,client,batch,revision));
CREATE TABLE IF NOT EXISTS records.artifacts (
 tenant text NOT NULL, client text NOT NULL, batch text NOT NULL, revision bigint NOT NULL, id text NOT NULL,
 kind text NOT NULL, sha256 text NOT NULL CHECK(sha256 ~ '^[a-f0-9]{64}$'), object_key text NOT NULL,
 size_bytes bigint NOT NULL CHECK(size_bytes>=0), supersedes text, metadata jsonb NOT NULL,
 PRIMARY KEY(tenant,client,batch,id), UNIQUE(object_key), CHECK(supersedes IS NULL OR supersedes<>id),
 FOREIGN KEY(tenant,client,batch,revision) REFERENCES records.versions(tenant,client,batch,revision),
 FOREIGN KEY(tenant,client,batch,supersedes) REFERENCES records.artifacts(tenant,client,batch,id));
CREATE OR REPLACE FUNCTION records.reject_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'records history is immutable' USING ERRCODE='23000'; END $$;
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['versions','documents','artifacts'] LOOP
  IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='immutable_'||t AND tgrelid=('records.'||t)::regclass) THEN
   EXECUTE format('CREATE TRIGGER immutable_%I BEFORE UPDATE OR DELETE ON records.%I FOR EACH ROW EXECUTE FUNCTION records.reject_mutation()',t,t);
  END IF;
 END LOOP;
END $$;
-- Additive migration of earlier candidate: empty/unknown site arrays are visible
-- only to organization-wide principals until an explicitly reviewed migration.
ALTER TABLE records.batches ADD COLUMN IF NOT EXISTS site_ids text[] NOT NULL DEFAULT ARRAY[]::text[];
CREATE OR REPLACE FUNCTION records.freeze_batch_scope() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.tenant,NEW.client,NEW.id,NEW.site_ids) IS DISTINCT FROM (OLD.tenant,OLD.client,OLD.id,OLD.site_ids) THEN
  RAISE EXCEPTION 'batch ownership and site set are immutable' USING ERRCODE='23000';
 END IF; RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS immutable_batch_scope ON records.batches;
CREATE TRIGGER immutable_batch_scope BEFORE UPDATE ON records.batches FOR EACH ROW EXECUTE FUNCTION records.freeze_batch_scope();
CREATE OR REPLACE FUNCTION records.sites_allowed(resource_sites text[]) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT COALESCE(current_setting('records.organization_wide',true)='true',false)
 OR (cardinality(resource_sites)>0 AND resource_sites <@ ARRAY(
  SELECT jsonb_array_elements_text(COALESCE(NULLIF(current_setting('records.allowed_sites',true),''),'[]')::jsonb)))
$$;
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['batches','versions','documents','artifacts'] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY',t);
  -- Replace legacy tenant-only policies, never retain them as permissive ORs.
  EXECUTE format('DROP POLICY IF EXISTS scope ON records.%I',t);
  IF t='batches' THEN
   EXECUTE 'CREATE POLICY scope ON records.batches USING (tenant=current_setting(''records.tenant'',true) AND client=current_setting(''records.client'',true) AND records.sites_allowed(site_ids)) WITH CHECK (tenant=current_setting(''records.tenant'',true) AND client=current_setting(''records.client'',true) AND records.sites_allowed(site_ids))';
  ELSE
   EXECUTE format('CREATE POLICY scope ON records.%1$I USING (tenant=current_setting(''records.tenant'',true) AND client=current_setting(''records.client'',true) AND EXISTS(SELECT 1 FROM records.batches b WHERE b.tenant=%1$I.tenant AND b.client=%1$I.client AND b.id=%1$I.batch)) WITH CHECK (tenant=current_setting(''records.tenant'',true) AND client=current_setting(''records.client'',true) AND EXISTS(SELECT 1 FROM records.batches b WHERE b.tenant=%1$I.tenant AND b.client=%1$I.client AND b.id=%1$I.batch))',t);
  END IF;
 END LOOP;
END $$;
-- Runtime cache of one process document. Not the tenant boundary.
-- Organisations, memberships, places and environments are in tenant.sql.
CREATE TABLE IF NOT EXISTS records.platform_document (
 id text PRIMARY KEY,
 body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
 revision bigint NOT NULL CHECK (revision > 0),
 updated_at timestamptz NOT NULL DEFAULT now()
);

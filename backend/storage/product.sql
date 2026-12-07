-- Product store. Applied after tenant.sql.
--
-- What is a table: anything the screen filters, charges, or must not mix
-- across tenants. What stays a document: format columns, a mapping's header
-- dictionary, a month's wage components, and a validation finding's detail.
-- Those are jsonb on the row whose keys are indexed. Payroll cells are not
-- one row per cell. A rendered PDF is an object key plus a hash, not a blob.
--
-- Statutory formats, validation packs, and approved synonyms are global.
-- A tenant's saved mapping, custom format, upload, register, return, and
-- notice are tenant rows. An issued register hash cannot be rewritten.
-- Generating a return does not mark it filed. Filing is a separate row.

CREATE TABLE IF NOT EXISTS records.format (
 id text PRIMARY KEY,
 act_code text NOT NULL,
 state text NOT NULL,
 form_code text NOT NULL,
 kind text NOT NULL CHECK (kind IN ('register', 'return', 'notice', 'abstract', 'card', 'slip', 'statement', 'licence', 'consent', 'certificate')),
 title text NOT NULL
);

CREATE TABLE IF NOT EXISTS records.format_version (
 format_id text NOT NULL REFERENCES records.format (id),
 version int NOT NULL CHECK (version > 0),
 regime text NOT NULL CHECK (regime IN ('pre_code', 'transition', 'labour_code')),
 language text NOT NULL,
 valid_from date,
 valid_to date,
 body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
 source_sha256 text NOT NULL CHECK (source_sha256 ~ '^[a-f0-9]{64}$'),
 PRIMARY KEY (format_id, version)
);

CREATE TABLE IF NOT EXISTS records.validation_pack (
 id text PRIMARY KEY CHECK (id IN ('starter', 'basic', 'premium', 'labour_codes')),
 body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object')
);

CREATE TABLE IF NOT EXISTS records.synonym (
 label text NOT NULL,
 target text NOT NULL,
 PRIMARY KEY (label, target)
);

CREATE TABLE IF NOT EXISTS records.tenant_format (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 based_on_format text NOT NULL,
 based_on_version int NOT NULL,
 scope text NOT NULL CHECK (scope IN ('tenant', 'location')),
 location_id text,
 language text NOT NULL,
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (based_on_format, based_on_version) REFERENCES records.format_version (format_id, version),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.mapping_template (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 name text NOT NULL,
 fingerprint text NOT NULL,
 current_version int NOT NULL DEFAULT 1 CHECK (current_version > 0),
 PRIMARY KEY (tenant_id, id)
);
CREATE INDEX IF NOT EXISTS mapping_template_fingerprint ON records.mapping_template (tenant_id, fingerprint);

CREATE TABLE IF NOT EXISTS records.mapping_template_version (
 tenant_id text NOT NULL,
 template_id text NOT NULL,
 version int NOT NULL CHECK (version > 0),
 mappings jsonb NOT NULL CHECK (jsonb_typeof(mappings) = 'object'),
 saved_by text NOT NULL,
 saved_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, template_id, version),
 FOREIGN KEY (tenant_id, template_id) REFERENCES records.mapping_template (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.synonym_proposal (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 label text NOT NULL,
 target text NOT NULL,
 status text NOT NULL CHECK (status IN ('private', 'submitted', 'adopted', 'rejected')),
 PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.dataset (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 origin text NOT NULL CHECK (origin IN ('sample', 'upload', 'api')),
 source_sha256 text CHECK (source_sha256 IS NULL OR source_sha256 ~ '^[a-f0-9]{64}$'),
 object_key text,
 parent_id text,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, parent_id) REFERENCES records.dataset (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.employee (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 code text NOT NULL,
 location_id text,
 name text NOT NULL,
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.month_fact (
 tenant_id text NOT NULL,
 location_id text NOT NULL,
 employee_id text NOT NULL,
 period text NOT NULL CHECK (period ~ '^[0-9]{4}-[0-9]{2}$'),
 facts jsonb NOT NULL CHECK (jsonb_typeof(facts) = 'object'),
 dataset_id text NOT NULL,
 PRIMARY KEY (tenant_id, location_id, employee_id, period),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id),
 FOREIGN KEY (tenant_id, employee_id) REFERENCES records.employee (tenant_id, id),
 FOREIGN KEY (tenant_id, dataset_id) REFERENCES records.dataset (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.validation_run (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 dataset_id text NOT NULL,
 pack_id text NOT NULL REFERENCES records.validation_pack (id),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, dataset_id) REFERENCES records.dataset (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.validation_finding (
 tenant_id text NOT NULL,
 run_id text NOT NULL,
 id text NOT NULL,
 code text NOT NULL,
 severity text NOT NULL CHECK (severity IN ('info', 'warning', 'blocking')),
 employee_code text,
 field text,
 PRIMARY KEY (tenant_id, run_id, id),
 FOREIGN KEY (tenant_id, run_id) REFERENCES records.validation_run (tenant_id, id)
);
CREATE INDEX IF NOT EXISTS validation_finding_code ON records.validation_finding (tenant_id, code);

CREATE TABLE IF NOT EXISTS records.register_run (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 period_from text NOT NULL CHECK (period_from ~ '^[0-9]{4}-[0-9]{2}$'),
 period_to text NOT NULL CHECK (period_to ~ '^[0-9]{4}-[0-9]{2}$'),
 pack_id text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.register_output (
 tenant_id text NOT NULL,
 id text NOT NULL,
 run_id text NOT NULL,
 location_id text NOT NULL,
 period text NOT NULL CHECK (period ~ '^[0-9]{4}-[0-9]{2}$'),
 format_id text NOT NULL,
 format_version int NOT NULL,
 status text NOT NULL CHECK (status IN ('draft', 'issued')),
 file_sha256 text NOT NULL CHECK (file_sha256 ~ '^[a-f0-9]{64}$'),
 object_key text NOT NULL,
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, run_id) REFERENCES records.register_run (tenant_id, id),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id),
 FOREIGN KEY (format_id, format_version) REFERENCES records.format_version (format_id, version)
);
CREATE INDEX IF NOT EXISTS register_output_lookup ON records.register_output (tenant_id, period, location_id, format_id);

CREATE TABLE IF NOT EXISTS records.download_job (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 period_from text NOT NULL,
 period_to text NOT NULL,
 purpose text NOT NULL CHECK (purpose IN ('copy', 'client_submission', 'audit_submission', 'inspection')),
 file_sha256 text CHECK (file_sha256 IS NULL OR file_sha256 ~ '^[a-f0-9]{64}$'),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.return_obligation (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 location_id text NOT NULL,
 period text NOT NULL CHECK (period ~ '^[0-9]{4}-[0-9]{2}$'),
 act_code text NOT NULL,
 channel text NOT NULL CHECK (channel IN ('online', 'offline', 'portal')),
 due_date date,
 PRIMARY KEY (tenant_id, id),
 UNIQUE (tenant_id, location_id, period, act_code),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.return_filing (
 tenant_id text NOT NULL,
 obligation_id text NOT NULL,
 reference text NOT NULL,
 filed_at timestamptz NOT NULL,
 channel text NOT NULL CHECK (channel IN ('online', 'offline', 'portal')),
 PRIMARY KEY (tenant_id, obligation_id),
 FOREIGN KEY (tenant_id, obligation_id) REFERENCES records.return_obligation (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.notice_display (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 location_id text NOT NULL,
 format_id text NOT NULL,
 period text NOT NULL,
 object_key text,
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.inspector_notice (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 location_id text NOT NULL,
 received_on date NOT NULL,
 status text NOT NULL CHECK (status IN ('open', 'replied', 'closed')),
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.subscription (
 tenant_id text PRIMARY KEY REFERENCES records.tenant (id),
 plan text NOT NULL,
 bundle_limit int CHECK (bundle_limit IS NULL OR bundle_limit >= 0),
 bundles_used int NOT NULL DEFAULT 0 CHECK (bundles_used >= 0)
);

ALTER TABLE records.dataset ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE records.employee ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;
-- Employee codes are unique per client and dataset, not per tenant: the row id
-- is dataset/entity/code (platform/rows.go employeeRowID). Databases created
-- with UNIQUE (tenant_id, code) drop it; existing rows are kept.
ALTER TABLE records.employee DROP CONSTRAINT IF EXISTS employee_tenant_id_code_key;
ALTER TABLE records.subscription ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;

CREATE TABLE IF NOT EXISTS records.audit_event (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 actor text NOT NULL,
 action text NOT NULL,
 subject text,
 at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS audit_event_tenant_time ON records.audit_event (tenant_id, at);

CREATE OR REPLACE FUNCTION records.reject_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'records history is immutable' USING ERRCODE = '23000'; END $$;

DROP TRIGGER IF EXISTS immutable_format_version ON records.format_version;
CREATE TRIGGER immutable_format_version BEFORE UPDATE OR DELETE ON records.format_version
 FOR EACH ROW EXECUTE FUNCTION records.reject_mutation();

DROP TRIGGER IF EXISTS immutable_mapping_version ON records.mapping_template_version;
CREATE TRIGGER immutable_mapping_version BEFORE UPDATE OR DELETE ON records.mapping_template_version
 FOR EACH ROW EXECUTE FUNCTION records.reject_mutation();

DROP TRIGGER IF EXISTS immutable_audit_event ON records.audit_event;
CREATE TRIGGER immutable_audit_event BEFORE UPDATE OR DELETE ON records.audit_event
 FOR EACH ROW EXECUTE FUNCTION records.reject_mutation();

CREATE OR REPLACE FUNCTION records.reject_issued_rewrite() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status = 'issued' AND (NEW.file_sha256 IS DISTINCT FROM OLD.file_sha256 OR NEW.object_key IS DISTINCT FROM OLD.object_key OR NEW.status IS DISTINCT FROM OLD.status) THEN
  RAISE EXCEPTION 'an issued file is not rewritten' USING ERRCODE = '23000';
 END IF;
 RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS keep_issued_output ON records.register_output;
CREATE TRIGGER keep_issued_output BEFORE UPDATE ON records.register_output
 FOR EACH ROW EXECUTE FUNCTION records.reject_issued_rewrite();

DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY[
  'tenant_format','mapping_template','mapping_template_version','synonym_proposal','dataset','employee',
  'month_fact','validation_run','validation_finding','register_run','register_output','download_job',
  'return_obligation','return_filing','notice_display','inspector_notice','subscription'
 ] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS tenant_scope ON records.%I', t);
  IF t = 'subscription' THEN
   EXECUTE 'CREATE POLICY tenant_scope ON records.subscription USING (tenant_id = current_setting(''records.tenant'', true)) WITH CHECK (tenant_id = current_setting(''records.tenant'', true))';
  ELSE
   EXECUTE format('CREATE POLICY tenant_scope ON records.%I USING (tenant_id = current_setting(''records.tenant'', true)) WITH CHECK (tenant_id = current_setting(''records.tenant'', true))', t);
  END IF;
 END LOOP;
END $$;

ALTER TABLE records.audit_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.audit_event FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_scope ON records.audit_event;
CREATE POLICY tenant_scope ON records.audit_event
 USING (tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['format','format_version','validation_pack','synonym'] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS catalogue_read ON records.%I', t);
  EXECUTE format('CREATE POLICY catalogue_read ON records.%I USING (true) WITH CHECK (current_setting(''records.catalogue_write'', true) = ''true'')', t);
 END LOOP;
END $$;

-- A domain is labour or something else (tax, corporate, environment, quality).
-- A ruleset is that domain in one country or region. India labour is one
-- ruleset. No other country and no other domain is loaded yet.
CREATE TABLE IF NOT EXISTS records.domain (
 id text PRIMARY KEY,
 name text NOT NULL
);

CREATE TABLE IF NOT EXISTS records.jurisdiction (
 country_code text NOT NULL,
 region_code text NOT NULL DEFAULT '',
 name text NOT NULL,
 PRIMARY KEY (country_code, region_code)
);

CREATE TABLE IF NOT EXISTS records.ruleset (
 id text PRIMARY KEY,
 domain_id text NOT NULL REFERENCES records.domain (id),
 country_code text NOT NULL,
 region_code text NOT NULL DEFAULT '',
 name text NOT NULL,
 FOREIGN KEY (country_code, region_code) REFERENCES records.jurisdiction (country_code, region_code)
);

CREATE TABLE IF NOT EXISTS records.tenant_domain (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 domain_id text NOT NULL REFERENCES records.domain (id),
 PRIMARY KEY (tenant_id, domain_id)
);

CREATE TABLE IF NOT EXISTS records.establishment_class (
 domain_id text NOT NULL REFERENCES records.domain (id),
 country_code text NOT NULL,
 code text NOT NULL,
 name text NOT NULL,
 PRIMARY KEY (domain_id, country_code, code)
);

ALTER TABLE records.location ADD COLUMN IF NOT EXISTS country_code text NOT NULL DEFAULT 'IN';
ALTER TABLE records.format ADD COLUMN IF NOT EXISTS domain_id text REFERENCES records.domain (id);
ALTER TABLE records.format_version ADD COLUMN IF NOT EXISTS ruleset_id text REFERENCES records.ruleset (id);
ALTER TABLE records.validation_pack DROP CONSTRAINT IF EXISTS validation_pack_id_check;
ALTER TABLE records.validation_pack ADD COLUMN IF NOT EXISTS domain_id text REFERENCES records.domain (id);
ALTER TABLE records.location_establishment DROP CONSTRAINT IF EXISTS location_establishment_establishment_type_check;

ALTER TABLE records.tenant_domain ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.tenant_domain FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_scope ON records.tenant_domain;
CREATE POLICY tenant_scope ON records.tenant_domain
 USING (tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['domain','jurisdiction','ruleset','establishment_class'] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS catalogue_read ON records.%I', t);
  EXECUTE format('CREATE POLICY catalogue_read ON records.%I USING (true) WITH CHECK (current_setting(''records.catalogue_write'', true) = ''true'')', t);
 END LOOP;
END $$;

-- A ruleset may exist before any form is loaded. The status says so.
-- partial: the duty is known and no prescribed form pack is loaded.
-- forms_not_in_this_database: forms live in the format catalogue, not in this seed.
-- not_loaded: the country or domain was named and not researched.
CREATE TABLE IF NOT EXISTS records.coverage_statement (
 ruleset_id text PRIMARY KEY REFERENCES records.ruleset (id),
 status text NOT NULL CHECK (status IN ('not_loaded', 'partial', 'forms_not_in_this_database')),
 summary text NOT NULL,
 source_note text NOT NULL,
 reviewed_on date NOT NULL
);

ALTER TABLE records.coverage_statement ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.coverage_statement FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS catalogue_read ON records.coverage_statement;
CREATE POLICY catalogue_read ON records.coverage_statement
 USING (true)
 WITH CHECK (current_setting('records.catalogue_write', true) = 'true');


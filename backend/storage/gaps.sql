-- Closes the rows that were still missing after the 73-table load.
-- Safe to run again. It does not drop records_platform.

ALTER TABLE records.register_output ADD COLUMN IF NOT EXISTS dataset_id text;
ALTER TABLE records.register_output DROP CONSTRAINT IF EXISTS register_output_dataset_fkey;
ALTER TABLE records.register_output
 ADD CONSTRAINT register_output_dataset_fkey
 FOREIGN KEY (tenant_id, dataset_id) REFERENCES records.dataset (tenant_id, id);
ALTER TABLE records.register_output DROP CONSTRAINT IF EXISTS register_output_issued_dataset;
ALTER TABLE records.register_output
 ADD CONSTRAINT register_output_issued_dataset
 CHECK (status <> 'issued' OR dataset_id IS NOT NULL);

ALTER TABLE records.return_obligation ADD COLUMN IF NOT EXISTS form_code text NOT NULL DEFAULT '';
DO $$
DECLARE c text;
BEGIN
 SELECT con.conname INTO c
 FROM pg_constraint con
 JOIN pg_class rel ON rel.oid = con.conrelid
 JOIN pg_namespace n ON n.oid = rel.relnamespace
 WHERE n.nspname = 'records' AND rel.relname = 'return_obligation' AND con.contype = 'u';
 IF c IS NOT NULL THEN
  EXECUTE format('ALTER TABLE records.return_obligation DROP CONSTRAINT %I', c);
 END IF;
END $$;
CREATE UNIQUE INDEX IF NOT EXISTS return_obligation_form
 ON records.return_obligation (tenant_id, location_id, period, act_code, form_code);

ALTER TABLE records.notice_display ADD COLUMN IF NOT EXISTS displayed_by text;
ALTER TABLE records.notice_display ADD COLUMN IF NOT EXISTS displayed_at timestamptz;

CREATE OR REPLACE FUNCTION records.membership_places_exist() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS (
  SELECT 1 FROM unnest(NEW.location_ids) AS loc(id)
  WHERE loc.id IS NOT NULL AND loc.id <> ''
    AND NOT EXISTS (
     SELECT 1 FROM records.location l
     WHERE l.tenant_id = NEW.tenant_id AND l.id = loc.id
    )
 ) THEN
  RAISE EXCEPTION 'a membership lists a place that does not exist' USING ERRCODE = '23503';
 END IF;
 RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS membership_places ON records.membership;
CREATE TRIGGER membership_places BEFORE INSERT OR UPDATE ON records.membership
 FOR EACH ROW EXECUTE FUNCTION records.membership_places_exist();

CREATE TABLE IF NOT EXISTS records.user_session (
 id text PRIMARY KEY,
 user_id text NOT NULL REFERENCES records.app_user (id),
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz
);

ALTER TABLE records.user_session ADD COLUMN IF NOT EXISTS detail jsonb NOT NULL DEFAULT '{}'::jsonb;

-- A request presents the session hash before the tenant is known.
CREATE OR REPLACE FUNCTION records.lookup_session(hid text)
RETURNS TABLE (
 id text, user_id text, tenant_id text, expires_at timestamptz, revoked_at timestamptz, detail jsonb
) LANGUAGE sql STABLE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
 SELECT s.id, s.user_id, s.tenant_id, s.expires_at, s.revoked_at, COALESCE(s.detail, '{}'::jsonb)
 FROM records.user_session s
 WHERE s.id = hid
 LIMIT 1;
$$;

CREATE TABLE IF NOT EXISTS records.consent (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 user_id text NOT NULL REFERENCES records.app_user (id),
 purpose text NOT NULL,
 law text NOT NULL CHECK (law IN ('dpdp', 'gdpr')),
 granted_at timestamptz NOT NULL,
 withdrawn_at timestamptz,
 PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.payroll_connection (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 vendor text NOT NULL,
 status text NOT NULL CHECK (status IN ('draft', 'active', 'disabled')),
 secret_ref text NOT NULL,
 PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.wage_handoff (
 tenant_id text NOT NULL,
 id text NOT NULL,
 run_id text NOT NULL,
 status text NOT NULL CHECK (status IN ('sent', 'returned', 'failed')),
 sent_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, run_id) REFERENCES records.validation_run (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.advisory_letter (
 tenant_id text NOT NULL,
 id text NOT NULL,
 run_id text NOT NULL,
 object_key text NOT NULL,
 file_sha256 text NOT NULL CHECK (file_sha256 ~ '^[a-f0-9]{64}$'),
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, run_id) REFERENCES records.validation_run (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.excel_request (
 tenant_id text NOT NULL,
 id text NOT NULL,
 output_id text NOT NULL,
 status text NOT NULL CHECK (status IN ('requested', 'approved', 'refused')),
 requested_by text NOT NULL,
 decided_by text,
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, output_id) REFERENCES records.register_output (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.payment_attempt (
 id text PRIMARY KEY,
 payment_id text REFERENCES records.payment (id),
 provider text NOT NULL CHECK (provider IN ('razorpay')),
 provider_order_id text NOT NULL,
 amount_paise bigint NOT NULL CHECK (amount_paise >= 0),
 status text NOT NULL CHECK (status IN ('created', 'paid', 'failed')),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (provider, provider_order_id)
);

CREATE TABLE IF NOT EXISTS records.mail_outbox (
 id text PRIMARY KEY,
 to_email text NOT NULL,
 subject text NOT NULL,
 body text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 sent_at timestamptz
);

DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY[
  'user_session','consent','payroll_connection','wage_handoff','advisory_letter','excel_request'
 ] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS tenant_scope ON records.%I', t);
  EXECUTE format('CREATE POLICY tenant_scope ON records.%I USING (tenant_id = current_setting(''records.tenant'', true)) WITH CHECK (tenant_id = current_setting(''records.tenant'', true))', t);
 END LOOP;
END $$;

ALTER TABLE records.payment_attempt ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.payment_attempt FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS payment_attempt_admin ON records.payment_attempt;
CREATE POLICY payment_attempt_admin ON records.payment_attempt
 USING (current_setting('records.billing_admin', true) = 'true')
 WITH CHECK (current_setting('records.billing_admin', true) = 'true');

ALTER TABLE records.mail_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.mail_outbox FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS mail_admin ON records.mail_outbox;
CREATE POLICY mail_admin ON records.mail_outbox
 USING (current_setting('records.billing_admin', true) = 'true')
 WITH CHECK (current_setting('records.billing_admin', true) = 'true');

DO $$
BEGIN
 IF EXISTS (
  SELECT 1 FROM pg_roles
  WHERE rolname = 'records_app' AND (rolsuper OR rolbypassrls)
 ) THEN
  RAISE EXCEPTION 'records_app must not bypass row security';
 END IF;
END $$;

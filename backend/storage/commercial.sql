-- Commercial and expansion store. Applied after product.sql.
--
-- The payer is not the record owner (FR-ENT-004). An invoice never holds
-- employee facts, so a group can pay without seeing the records.
-- A successful issued output is billed once (FR-COM-015). A retry of the
-- same output cannot insert a second usage event. Corrections are new
-- adjustment rows, never edits of a settled event (FR-COM-009, FR-COM-016).
-- Card numbers are not a column.
--
-- A closed period cannot take a new fact row (PBR-RRR-019). A return
-- acknowledgement is not the submission attempt (PBR-RRR-023 to 026).

CREATE TABLE IF NOT EXISTS records.corporate_group (
 id text PRIMARY KEY,
 name text NOT NULL
);

CREATE TABLE IF NOT EXISTS records.group_link (
 group_id text NOT NULL REFERENCES records.corporate_group (id),
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 entity_id text,
 relationship text NOT NULL CHECK (relationship IN ('subsidiary', 'joint_venture', 'parent')),
 valid_from date NOT NULL,
 valid_to date,
 PRIMARY KEY (group_id, tenant_id, relationship, valid_from)
);

CREATE TABLE IF NOT EXISTS records.mandate (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 grantor_user_id text NOT NULL,
 delegate_tenant_id text NOT NULL REFERENCES records.tenant (id),
 purpose text NOT NULL,
 valid_from date NOT NULL,
 valid_to date,
 status text NOT NULL CHECK (status IN ('requested', 'active', 'revoked', 'expired')),
 PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.commercial_account (
 id text PRIMARY KEY,
 owner_tenant_id text NOT NULL REFERENCES records.tenant (id),
 bill_to_name text NOT NULL,
 currency text NOT NULL,
 tax_registration text
);

CREATE TABLE IF NOT EXISTS records.account_beneficiary (
 account_id text NOT NULL REFERENCES records.commercial_account (id),
 beneficiary_tenant_id text NOT NULL REFERENCES records.tenant (id),
 PRIMARY KEY (account_id, beneficiary_tenant_id)
);

CREATE TABLE IF NOT EXISTS records.offer (
 id text PRIMARY KEY,
 product text NOT NULL,
 pricing_mode text NOT NULL CHECK (pricing_mode IN ('quote', 'fixed', 'usage'))
);

CREATE TABLE IF NOT EXISTS records.offer_version (
 offer_id text NOT NULL REFERENCES records.offer (id),
 version int NOT NULL CHECK (version > 0),
 currency text NOT NULL,
 unit text NOT NULL,
 amount numeric(18, 2) NOT NULL CHECK (amount >= 0),
 valid_from date NOT NULL,
 valid_to date,
 terms jsonb NOT NULL CHECK (jsonb_typeof(terms) = 'object'),
 PRIMARY KEY (offer_id, version)
);

CREATE TABLE IF NOT EXISTS records.quote (
 id text PRIMARY KEY,
 account_id text NOT NULL REFERENCES records.commercial_account (id),
 status text NOT NULL CHECK (status IN ('draft', 'offered', 'accepted', 'expired', 'withdrawn')),
 accepted_at timestamptz
);

CREATE TABLE IF NOT EXISTS records.quote_line (
 quote_id text NOT NULL REFERENCES records.quote (id),
 line_no int NOT NULL CHECK (line_no > 0),
 offer_id text NOT NULL,
 offer_version int NOT NULL,
 quantity numeric(18, 4) NOT NULL CHECK (quantity >= 0),
 kind text NOT NULL CHECK (kind IN ('professional', 'platform', 'tax', 'discount', 'government', 'priority')),
 PRIMARY KEY (quote_id, line_no),
 FOREIGN KEY (offer_id, offer_version) REFERENCES records.offer_version (offer_id, version)
);

CREATE TABLE IF NOT EXISTS records.customer_order (
 id text PRIMARY KEY,
 account_id text NOT NULL REFERENCES records.commercial_account (id),
 quote_id text REFERENCES records.quote (id),
 beneficiary_tenant_id text NOT NULL REFERENCES records.tenant (id),
 accepted_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS records.order_line (
 order_id text NOT NULL REFERENCES records.customer_order (id),
 line_no int NOT NULL CHECK (line_no > 0),
 offer_id text NOT NULL,
 offer_version int NOT NULL,
 quantity numeric(18, 4) NOT NULL CHECK (quantity >= 0),
 PRIMARY KEY (order_id, line_no),
 FOREIGN KEY (offer_id, offer_version) REFERENCES records.offer_version (offer_id, version)
);

CREATE TABLE IF NOT EXISTS records.invoice (
 id text PRIMARY KEY,
 account_id text NOT NULL REFERENCES records.commercial_account (id),
 beneficiary_tenant_id text NOT NULL REFERENCES records.tenant (id),
 order_id text REFERENCES records.customer_order (id),
 currency text NOT NULL,
 issued_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS records.invoice_line (
 invoice_id text NOT NULL REFERENCES records.invoice (id),
 line_no int NOT NULL CHECK (line_no > 0),
 kind text NOT NULL CHECK (kind IN ('professional', 'platform', 'tax', 'discount', 'government', 'priority')),
 description text NOT NULL,
 amount numeric(18, 2) NOT NULL,
 PRIMARY KEY (invoice_id, line_no)
);

CREATE TABLE IF NOT EXISTS records.credit_note (
 id text PRIMARY KEY,
 invoice_id text NOT NULL REFERENCES records.invoice (id),
 amount numeric(18, 2) NOT NULL CHECK (amount >= 0),
 reason text NOT NULL,
 issued_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS records.payment (
 id text PRIMARY KEY,
 invoice_id text REFERENCES records.invoice (id),
 account_id text NOT NULL REFERENCES records.commercial_account (id),
 amount numeric(18, 2) NOT NULL CHECK (amount >= 0),
 currency text NOT NULL,
 provider_ref text,
 status text NOT NULL CHECK (status IN ('pending', 'confirmed', 'failed', 'uncertain')),
 confirmed_at timestamptz
);

CREATE TABLE IF NOT EXISTS records.entitlement (
 id text PRIMARY KEY,
 beneficiary_tenant_id text NOT NULL REFERENCES records.tenant (id),
 order_id text REFERENCES records.customer_order (id),
 product text NOT NULL,
 valid_from date NOT NULL,
 valid_to date,
 quantity int CHECK (quantity IS NULL OR quantity >= 0),
 status text NOT NULL CHECK (status IN ('trial', 'active', 'grace', 'suspended', 'cancelled', 'expired'))
);

CREATE TABLE IF NOT EXISTS records.usage_definition (
 id text PRIMARY KEY,
 product text NOT NULL,
 unit text NOT NULL,
 version int NOT NULL CHECK (version > 0),
 qualifies text NOT NULL,
 UNIQUE (product, version)
);

CREATE TABLE IF NOT EXISTS records.usage_reservation (
 id text PRIMARY KEY,
 beneficiary_tenant_id text NOT NULL REFERENCES records.tenant (id),
 definition_id text NOT NULL REFERENCES records.usage_definition (id),
 idempotency_key text NOT NULL,
 quantity numeric(18, 4) NOT NULL CHECK (quantity >= 0),
 status text NOT NULL CHECK (status IN ('reserved', 'consumed', 'released', 'expired')),
 UNIQUE (beneficiary_tenant_id, idempotency_key)
);

CREATE TABLE IF NOT EXISTS records.usage_event (
 beneficiary_tenant_id text NOT NULL REFERENCES records.tenant (id),
 subject_kind text NOT NULL,
 subject_id text NOT NULL,
 definition_id text NOT NULL REFERENCES records.usage_definition (id),
 quantity numeric(18, 4) NOT NULL CHECK (quantity > 0),
 reservation_id text REFERENCES records.usage_reservation (id),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (beneficiary_tenant_id, subject_kind, subject_id)
);

CREATE TABLE IF NOT EXISTS records.usage_adjustment (
 id text PRIMARY KEY,
 beneficiary_tenant_id text NOT NULL REFERENCES records.tenant (id),
 subject_kind text NOT NULL,
 subject_id text NOT NULL,
 quantity numeric(18, 4) NOT NULL,
 reason text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY (beneficiary_tenant_id, subject_kind, subject_id) REFERENCES records.usage_event (beneficiary_tenant_id, subject_kind, subject_id)
);

CREATE TABLE IF NOT EXISTS records.usage_dispute (
 id text PRIMARY KEY,
 beneficiary_tenant_id text NOT NULL REFERENCES records.tenant (id),
 subject_kind text NOT NULL,
 subject_id text NOT NULL,
 status text NOT NULL CHECK (status IN ('open', 'upheld', 'rejected')),
 reason text NOT NULL,
 FOREIGN KEY (beneficiary_tenant_id, subject_kind, subject_id) REFERENCES records.usage_event (beneficiary_tenant_id, subject_kind, subject_id)
);

CREATE TABLE IF NOT EXISTS records.period_close (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 location_id text NOT NULL,
 period text NOT NULL CHECK (period ~ '^[0-9]{4}-[0-9]{2}$'),
 closed_by text NOT NULL,
 closed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, location_id, period),
 FOREIGN KEY (tenant_id, location_id) REFERENCES records.location (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.format_discussion (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 format_id text,
 comment text NOT NULL,
 status text NOT NULL CHECK (status IN ('open', 'adopted_globally', 'adopted_for_tenant', 'declined')),
 PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.return_submission (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 obligation_id text NOT NULL,
 status text NOT NULL CHECK (status IN ('prepared', 'submitted', 'uncertain', 'acknowledged', 'rejected')),
 channel text NOT NULL CHECK (channel IN ('online', 'offline', 'portal')),
 reference text,
 PRIMARY KEY (tenant_id, id),
 FOREIGN KEY (tenant_id, obligation_id) REFERENCES records.return_obligation (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS records.deployment_profile (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 environment_id text NOT NULL REFERENCES records.environment (id),
 residency_region text NOT NULL,
 PRIMARY KEY (tenant_id, environment_id)
);

ALTER TABLE records.register_run ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'running';
ALTER TABLE records.register_run DROP CONSTRAINT IF EXISTS register_run_status_check;
ALTER TABLE records.register_run ADD CONSTRAINT register_run_status_check CHECK (status IN ('running', 'paused', 'cancelled', 'completed'));

CREATE OR REPLACE FUNCTION records.reject_closed_period() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS (
  SELECT 1 FROM records.period_close pc
  WHERE pc.tenant_id = NEW.tenant_id AND pc.location_id = NEW.location_id AND pc.period = NEW.period
 ) THEN
  RAISE EXCEPTION 'period is closed' USING ERRCODE = '23000';
 END IF;
 RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS closed_period_on_month_fact ON records.month_fact;
CREATE TRIGGER closed_period_on_month_fact BEFORE INSERT OR UPDATE ON records.month_fact
 FOR EACH ROW EXECUTE FUNCTION records.reject_closed_period();

DROP TRIGGER IF EXISTS immutable_offer_version ON records.offer_version;
CREATE TRIGGER immutable_offer_version BEFORE UPDATE OR DELETE ON records.offer_version
 FOR EACH ROW EXECUTE FUNCTION records.reject_mutation();

DROP TRIGGER IF EXISTS immutable_invoice ON records.invoice;
CREATE TRIGGER immutable_invoice BEFORE UPDATE OR DELETE ON records.invoice
 FOR EACH ROW EXECUTE FUNCTION records.reject_mutation();

DROP TRIGGER IF EXISTS immutable_usage_event ON records.usage_event;
CREATE TRIGGER immutable_usage_event BEFORE UPDATE OR DELETE ON records.usage_event
 FOR EACH ROW EXECUTE FUNCTION records.reject_mutation();

CREATE OR REPLACE FUNCTION records.account_owned(aid text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET row_security = off AS $$
 SELECT EXISTS (
  SELECT 1 FROM records.commercial_account a
  WHERE a.id = aid AND a.owner_tenant_id = current_setting('records.tenant', true)
 );
$$;

DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY[
  'mandate','period_close','format_discussion','return_submission','deployment_profile','entitlement'
 ] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS tenant_scope ON records.%I', t);
 END LOOP;
END $$;

CREATE POLICY tenant_scope ON records.mandate
 USING (tenant_id = current_setting('records.tenant', true) OR delegate_tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

CREATE POLICY tenant_scope ON records.period_close
 USING (tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

CREATE POLICY tenant_scope ON records.format_discussion
 USING (tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

CREATE POLICY tenant_scope ON records.return_submission
 USING (tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

CREATE POLICY tenant_scope ON records.deployment_profile
 USING (tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

CREATE POLICY tenant_scope ON records.entitlement
 USING (beneficiary_tenant_id = current_setting('records.tenant', true))
 WITH CHECK (beneficiary_tenant_id = current_setting('records.tenant', true));

DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['usage_reservation','usage_event','usage_adjustment','usage_dispute'] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS tenant_scope ON records.%I', t);
  EXECUTE format('CREATE POLICY tenant_scope ON records.%I USING (beneficiary_tenant_id = current_setting(''records.tenant'', true)) WITH CHECK (beneficiary_tenant_id = current_setting(''records.tenant'', true))', t);
 END LOOP;
END $$;

ALTER TABLE records.commercial_account ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.commercial_account FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS payer_scope ON records.commercial_account;
CREATE POLICY payer_scope ON records.commercial_account
 USING (owner_tenant_id = current_setting('records.tenant', true))
 WITH CHECK (owner_tenant_id = current_setting('records.tenant', true));

ALTER TABLE records.invoice ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.invoice FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS invoice_scope ON records.invoice;
CREATE POLICY invoice_scope ON records.invoice
 USING (beneficiary_tenant_id = current_setting('records.tenant', true) OR records.account_owned(account_id))
 WITH CHECK (records.account_owned(account_id));

ALTER TABLE records.customer_order ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.customer_order FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS order_scope ON records.customer_order;
CREATE POLICY order_scope ON records.customer_order
 USING (beneficiary_tenant_id = current_setting('records.tenant', true) OR records.account_owned(account_id))
 WITH CHECK (records.account_owned(account_id));

CREATE OR REPLACE FUNCTION records.invoice_visible(iid text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET row_security = off AS $$
 SELECT EXISTS (
  SELECT 1 FROM records.invoice i
  WHERE i.id = iid AND (
   i.beneficiary_tenant_id = current_setting('records.tenant', true)
   OR i.account_id IN (SELECT a.id FROM records.commercial_account a WHERE a.owner_tenant_id = current_setting('records.tenant', true))
  )
 );
$$;

CREATE OR REPLACE FUNCTION records.quote_visible(qid text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET row_security = off AS $$
 SELECT EXISTS (
  SELECT 1 FROM records.quote q
  JOIN records.commercial_account a ON a.id = q.account_id
  WHERE q.id = qid AND a.owner_tenant_id = current_setting('records.tenant', true)
 );
$$;

ALTER TABLE records.quote ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.quote FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS quote_scope ON records.quote;
CREATE POLICY quote_scope ON records.quote
 USING (records.account_owned(account_id))
 WITH CHECK (records.account_owned(account_id));

ALTER TABLE records.quote_line ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.quote_line FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS quote_line_scope ON records.quote_line;
CREATE POLICY quote_line_scope ON records.quote_line
 USING (records.quote_visible(quote_id))
 WITH CHECK (records.quote_visible(quote_id));

ALTER TABLE records.order_line ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.order_line FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS order_line_scope ON records.order_line;
CREATE POLICY order_line_scope ON records.order_line
 USING (EXISTS (
  SELECT 1 FROM records.customer_order o
  WHERE o.id = order_id AND (o.beneficiary_tenant_id = current_setting('records.tenant', true) OR records.account_owned(o.account_id))
 ))
 WITH CHECK (EXISTS (
  SELECT 1 FROM records.customer_order o
  WHERE o.id = order_id AND records.account_owned(o.account_id)
 ));

ALTER TABLE records.invoice_line ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.invoice_line FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS invoice_line_scope ON records.invoice_line;
CREATE POLICY invoice_line_scope ON records.invoice_line
 USING (records.invoice_visible(invoice_id))
 WITH CHECK (records.invoice_visible(invoice_id));

ALTER TABLE records.credit_note ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.credit_note FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS credit_note_scope ON records.credit_note;
CREATE POLICY credit_note_scope ON records.credit_note
 USING (records.invoice_visible(invoice_id))
 WITH CHECK (records.invoice_visible(invoice_id));

ALTER TABLE records.payment ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.payment FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS payment_scope ON records.payment;
CREATE POLICY payment_scope ON records.payment
 USING (records.account_owned(account_id) OR (invoice_id IS NOT NULL AND records.invoice_visible(invoice_id)))
 WITH CHECK (records.account_owned(account_id));

ALTER TABLE records.account_beneficiary ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.account_beneficiary FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS beneficiary_scope ON records.account_beneficiary;
CREATE POLICY beneficiary_scope ON records.account_beneficiary
 USING (beneficiary_tenant_id = current_setting('records.tenant', true) OR records.account_owned(account_id))
 WITH CHECK (records.account_owned(account_id));

ALTER TABLE records.group_link ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.group_link FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS group_link_scope ON records.group_link;
CREATE POLICY group_link_scope ON records.group_link
 USING (tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['offer','offer_version','usage_definition','corporate_group'] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS catalogue_read ON records.%I', t);
  EXECUTE format('CREATE POLICY catalogue_read ON records.%I USING (true) WITH CHECK (current_setting(''records.catalogue_write'', true) = ''true'')', t);
 END LOOP;
END $$;

-- Karma's collection account. A system administrator configures it.
-- Customers can read it so they can pay. They cannot change it.
-- A cheque or RTGS stays advised until the approver accepts it.
CREATE TABLE IF NOT EXISTS records.collection_account (
 id text PRIMARY KEY,
 beneficiary_name text NOT NULL,
 bank_name text NOT NULL,
 account_no text NOT NULL CHECK (account_no ~ '^[0-9]{9,18}$'),
 ifsc text NOT NULL CHECK (ifsc ~ '^[A-Z]{4}0[A-Z0-9]{6}$'),
 branch text,
 approver_email text NOT NULL,
 updated_by text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS records.remittance (
 id text PRIMARY KEY,
 beneficiary_tenant_id text NOT NULL REFERENCES records.tenant (id),
 invoice_id text NOT NULL,
 method text NOT NULL CHECK (method IN ('cheque', 'rtgs', 'neft')),
 reference text NOT NULL,
 amount numeric(18, 2) NOT NULL CHECK (amount > 0),
 status text NOT NULL CHECK (status IN ('advised', 'approved', 'rejected')),
 approver_email text NOT NULL,
 advised_at timestamptz NOT NULL DEFAULT now(),
 approved_by text,
 approved_at timestamptz
);

ALTER TABLE records.collection_account ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.collection_account FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS collection_read ON records.collection_account;
CREATE POLICY collection_read ON records.collection_account
 USING (true)
 WITH CHECK (current_setting('records.billing_admin', true) = 'true');

ALTER TABLE records.remittance ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.remittance FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS remittance_scope ON records.remittance;
CREATE POLICY remittance_scope ON records.remittance
 USING (beneficiary_tenant_id = current_setting('records.tenant', true) OR current_setting('records.billing_admin', true) = 'true')
 WITH CHECK (beneficiary_tenant_id = current_setting('records.tenant', true) OR current_setting('records.billing_admin', true) = 'true');



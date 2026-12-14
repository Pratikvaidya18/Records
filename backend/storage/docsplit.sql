-- Phase 2 step 2 (docs/architecture/phase2-next.md (e)): sections moved out
-- of records.platform_document into their own tenant-scoped tables.
-- Idempotent: every statement may run again. platform/docsplit_sessions.go
-- (docsplitDDL) carries the same statements and applies them on open.

-- (e)1 sessions: records.user_session (gaps.sql) is now authoritative.
-- (e)1 work contexts: one row per user|org[|session] key.
CREATE TABLE IF NOT EXISTS records.work_context (
 tenant_id text NOT NULL,
 key text NOT NULL,
 user_id text NOT NULL,
 session_id text NOT NULL DEFAULT '',
 detail jsonb NOT NULL CHECK (jsonb_typeof(detail) = 'object'),
 updated_at timestamptz NOT NULL,
 PRIMARY KEY (tenant_id, key)
);
CREATE INDEX IF NOT EXISTS work_context_session_idx ON records.work_context (session_id) WHERE session_id <> '';
ALTER TABLE records.work_context ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.work_context FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_scope ON records.work_context;
CREATE POLICY tenant_scope ON records.work_context USING (tenant_id = current_setting('records.tenant', true)) WITH CHECK (tenant_id = current_setting('records.tenant', true));

-- A user's sessions span tenants (acting in another group), and revocation
-- happens before a tenant is chosen: these run like lookup_session.
CREATE OR REPLACE FUNCTION records.sessions_of_user(uid text)
RETURNS TABLE (id text, user_id text, tenant_id text, expires_at timestamptz, revoked_at timestamptz, detail jsonb)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
 SELECT s.id, s.user_id, s.tenant_id, s.expires_at, s.revoked_at, COALESCE(s.detail, '{}'::jsonb)
 FROM records.user_session s WHERE s.user_id = uid;
$$;
CREATE OR REPLACE FUNCTION records.drop_sessions(hids text[])
RETURNS integer LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
DECLARE n integer;
BEGIN
 DELETE FROM records.work_context WHERE session_id <> '' AND session_id = ANY (hids);
 DELETE FROM records.user_session WHERE id = ANY (hids);
 GET DIAGNOSTICS n = ROW_COUNT;
 RETURN n;
END $$;
-- (e)2 last sign-in: written straight to app_user.detail; the document
-- projection keeps the stored value (rows.go).
CREATE OR REPLACE FUNCTION records.touch_last_login(uid text, at timestamptz)
RETURNS void LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
 UPDATE records.app_user SET detail = jsonb_set(COALESCE(detail, '{}'::jsonb), '{last_login_at}', to_jsonb(at)) WHERE id = uid;
$$;
CREATE OR REPLACE FUNCTION records.prune_sessions(cutoff timestamptz)
RETURNS integer LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
DECLARE n integer;
BEGIN
 DELETE FROM records.work_context WHERE session_id <> '' AND session_id IN (SELECT id FROM records.user_session WHERE expires_at <= cutoff);
 DELETE FROM records.user_session WHERE expires_at <= cutoff;
 GET DIAGNOSTICS n = ROW_COUNT;
 RETURN n;
END $$;

-- (e) side stores: per-tenant JSON records that used to be files under
-- DataDir (feedback, weekly-off policy, access grants, custom roles).
-- kind names the store, key the record within the tenant.
CREATE TABLE IF NOT EXISTS records.tenant_doc (
 tenant_id text NOT NULL,
 kind text NOT NULL,
 key text NOT NULL,
 body jsonb NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, kind, key)
);
ALTER TABLE records.tenant_doc ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.tenant_doc FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_scope ON records.tenant_doc;
CREATE POLICY tenant_scope ON records.tenant_doc USING (tenant_id = current_setting('records.tenant', true)) WITH CHECK (tenant_id = current_setting('records.tenant', true));

-- (e) side stores: platform-wide JSON aggregates (one row per kind) that
-- used to be single files under DataDir. Today: alerts (settings, prefs,
-- sent log, outbox, ICS tokens, runs, letter templates for every org). It is
-- not tenant-scoped and has no row security; it is now only the import
-- source of the per-tenant alerts rows (alert_token below) for one release.
CREATE TABLE IF NOT EXISTS records.global_doc (
 kind text PRIMARY KEY,
 body jsonb NOT NULL CHECK (jsonb_typeof(body) = 'object'),
 revision bigint NOT NULL DEFAULT 1,
 updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE records.global_doc IS 'Global (not tenant-scoped, no RLS): platform-wide side-store aggregates moved from DataDir JSON files (alerts).';

-- (e) admin audit: the per-org, per-month hash chain (admin_audit.go) as an
-- append-only events table plus a row-locked chain head, so every replica
-- appends to one verifiable chain. line keeps the exact JSON bytes the chain
-- hashes. Legacy DataDir/audit files are imported once, byte for byte.
CREATE TABLE IF NOT EXISTS records.admin_audit_event (
 tenant_id text NOT NULL,
 month text NOT NULL,
 seq bigint NOT NULL,
 line text NOT NULL,
 PRIMARY KEY (tenant_id, month, seq)
);
CREATE TABLE IF NOT EXISTS records.admin_audit_head (
 tenant_id text NOT NULL,
 month text NOT NULL,
 seq bigint NOT NULL,
 last text NOT NULL,
 PRIMARY KEY (tenant_id, month)
);
DO $$
DECLARE t text;
BEGIN
 FOREACH t IN ARRAY ARRAY['admin_audit_event','admin_audit_head'] LOOP
  EXECUTE format('ALTER TABLE records.%I ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE records.%I FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS tenant_scope ON records.%I', t);
  EXECUTE format('CREATE POLICY tenant_scope ON records.%I USING (tenant_id = current_setting(''records.tenant'', true)) WITH CHECK (tenant_id = current_setting(''records.tenant'', true))', t);
 END LOOP;
END $$;
CREATE OR REPLACE FUNCTION records.admin_audit_event_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'records.admin_audit_event is append-only';
END $$;
DROP TRIGGER IF EXISTS admin_audit_event_immutable ON records.admin_audit_event;
CREATE TRIGGER admin_audit_event_immutable BEFORE UPDATE ON records.admin_audit_event FOR EACH ROW EXECUTE FUNCTION records.admin_audit_event_immutable();
-- the platform audit screens walk every org's chain
CREATE OR REPLACE FUNCTION records.admin_audit_orgs() RETURNS SETOF text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
 SELECT DISTINCT tenant_id FROM records.admin_audit_head ORDER BY 1;
$$;

-- (e) alerts per tenant: the state is a records.tenant_doc row (kind
-- 'alerts'). The ICS feed presents a token before the tenant is known, so
-- token hashes are indexed here and resolved like lookup_session.
CREATE TABLE IF NOT EXISTS records.alert_token (
 hash text PRIMARY KEY,
 tenant_id text NOT NULL
);
ALTER TABLE records.alert_token ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.alert_token FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_scope ON records.alert_token;
CREATE POLICY tenant_scope ON records.alert_token USING (tenant_id = current_setting('records.tenant', true)) WITH CHECK (tenant_id = current_setting('records.tenant', true));
CREATE OR REPLACE FUNCTION records.alert_token_tenant(h text) RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
 SELECT tenant_id FROM records.alert_token WHERE hash = h LIMIT 1;
$$;

-- (e) users: records.app_user holds each user whole in detail (doc_id,
-- doc_rev, name, role, raw location ids, MFA state, ...). The document loads
-- them through this function (membership is tenant-scoped; loading spans
-- tenants, like lookup_user). Only rows a release with the split wrote
-- (doc_rev present) are returned.
CREATE OR REPLACE FUNCTION records.doc_users()
RETURNS TABLE (id text, email text, password_hash text, home_tenant_id text, detail jsonb)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = records, pg_temp SET row_security = off AS $$
 SELECT u.id, u.email, u.password_hash, COALESCE(u.home_tenant_id, ''), u.detail
 FROM records.app_user u
 JOIN records.membership m ON m.user_id = u.id AND m.tenant_id = u.home_tenant_id
 WHERE u.detail ? 'doc_rev';
$$;
-- Sign-in looks emails up case-insensitively: one row per lower(email).
DO $$ BEGIN
 CREATE UNIQUE INDEX IF NOT EXISTS app_user_email_lower_key ON records.app_user (lower(email));
EXCEPTION WHEN unique_violation THEN
 RAISE WARNING 'records.app_user: emails repeat when lower-cased; app_user_email_lower_key not created';
END $$;

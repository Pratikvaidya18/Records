package platform

// Phase 2 step 2 (docs/architecture/phase2-next.md (e)1): sessions and work
// contexts live in their own tables when the store has Postgres.
// records.user_session is authoritative for sessions and records.work_context
// for work contexts; neither is written to platform_document any more, so a
// sign-in no longer rewrites the document. Without Postgres (tests, dev) the
// in-memory document keeps both sections as before.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const docsplitDDL = `-- Phase 2 step 2 (docs/architecture/phase2-next.md (e)): sections moved out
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
-- source of the per-tenant alerts rows (see alert_token below), kept for
-- one release.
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
`

func applyDocsplitDDL(ctx context.Context, pool *pgxpool.Pool) {
	if _, err := pool.Exec(ctx, docsplitDDL); err != nil {
		log.Printf("platform: docsplit schema skipped (load storage/docsplit.sql as an administrator): %v", err)
	}
}

func sessionRowDetail(s Session) ([]byte, error) {
	return json.Marshal(sessionDetail{CSRF: s.CSRF, PwGen: s.PwGen, CreatedAt: s.CreatedAt, Device: s.Device, IPPrefix: s.IPPrefix})
}

func insertSession(ctx context.Context, tx pgx.Tx, s Session, upsert bool) error {
	sb, err := sessionRowDetail(s)
	if err != nil {
		return err
	}
	if err := setTenant(ctx, tx, s.OrgID); err != nil {
		return err
	}
	created := s.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	q := `INSERT INTO records.user_session (id, user_id, tenant_id, created_at, expires_at, detail) VALUES ($1, $2, $3, $4, $5, $6::jsonb) ON CONFLICT (id) DO NOTHING`
	if upsert {
		q = `INSERT INTO records.user_session (id, user_id, tenant_id, created_at, expires_at, detail) VALUES ($1, $2, $3, $4, $5, $6::jsonb)
		 ON CONFLICT (id) DO UPDATE SET user_id = EXCLUDED.user_id, tenant_id = EXCLUDED.tenant_id, expires_at = EXCLUDED.expires_at, revoked_at = NULL, detail = EXCLUDED.detail`
	}
	_, err = tx.Exec(ctx, q, s.Hash, s.UserID, s.OrgID, created, s.ExpiresAt, sb)
	return err
}

// putSession writes the session row and prunes expired sessions (with their
// work contexts), as the document version pruned on every sign-in.
func (d *pgDocs) putSession(ctx context.Context, s Session, now time.Time) error {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := insertSession(ctx, tx, s, true); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT records.prune_sessions($1)`, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (d *pgDocs) sessionsOfUser(ctx context.Context, userID string) ([]Session, error) {
	rows, err := d.pool.Query(ctx, `SELECT id, user_id, tenant_id, expires_at, revoked_at, detail FROM records.sessions_of_user($1)`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var s Session
		var revoked *time.Time
		var detail []byte
		if err := rows.Scan(&s.Hash, &s.UserID, &s.OrgID, &s.ExpiresAt, &revoked, &detail); err != nil {
			return nil, err
		}
		if revoked != nil {
			continue
		}
		var extra sessionDetail
		if len(detail) > 0 {
			_ = json.Unmarshal(detail, &extra)
		}
		s.CSRF, s.PwGen, s.CreatedAt, s.Device, s.IPPrefix = extra.CSRF, extra.PwGen, extra.CreatedAt, extra.Device, extra.IPPrefix
		out = append(out, s)
	}
	return out, rows.Err()
}

func (d *pgDocs) dropSessions(ctx context.Context, hashes []string) (int, error) {
	if len(hashes) == 0 {
		return 0, nil
	}
	var n int
	err := d.pool.QueryRow(ctx, `SELECT records.drop_sessions($1::text[])`, hashes).Scan(&n)
	return n, err
}

func (d *pgDocs) workContext(ctx context.Context, orgID, key string) (WorkContext, bool, error) {
	var c WorkContext
	found := false
	err := d.tenantRead(ctx, orgID, func(tx pgx.Tx) error {
		var body []byte
		err := tx.QueryRow(ctx, `SELECT detail FROM records.work_context WHERE tenant_id = $1 AND key = $2`, orgID, key).Scan(&body)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		return json.Unmarshal(body, &c)
	})
	return c, found, err
}

func insertWorkContext(ctx context.Context, tx pgx.Tx, key string, c WorkContext, upsert bool) error {
	body, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := setTenant(ctx, tx, c.OrgID); err != nil {
		return err
	}
	q := `INSERT INTO records.work_context (tenant_id, key, user_id, session_id, detail, updated_at) VALUES ($1, $2, $3, $4, $5::jsonb, $6) ON CONFLICT (tenant_id, key) DO NOTHING`
	if upsert {
		q = `INSERT INTO records.work_context (tenant_id, key, user_id, session_id, detail, updated_at) VALUES ($1, $2, $3, $4, $5::jsonb, $6)
		 ON CONFLICT (tenant_id, key) DO UPDATE SET user_id = EXCLUDED.user_id, session_id = EXCLUDED.session_id, detail = EXCLUDED.detail, updated_at = EXCLUDED.updated_at`
	}
	_, err = tx.Exec(ctx, q, c.OrgID, key, c.UserID, c.Session, body, c.UpdatedAt)
	return err
}

// putWorkContext upserts the context and drops this tenant's session
// contexts older than sessionContextMaxAge (the document version pruned
// them on every session context write).
func (d *pgDocs) putWorkContext(ctx context.Context, c WorkContext) error {
	key := workContextKey(c.UserID, c.OrgID, c.Session)
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := insertWorkContext(ctx, tx, key, c, true); err != nil {
		return err
	}
	if c.Session != "" {
		if _, err := tx.Exec(ctx, `DELETE FROM records.work_context WHERE tenant_id = $1 AND session_id <> '' AND key <> $2 AND updated_at < $3`,
			c.OrgID, key, c.UpdatedAt.Add(-sessionContextMaxAge)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// backfillSessionSections copies the sessions and work contexts an older
// document still carries into their tables (idempotent: keyed by id, an
// existing row is kept) and then removes both sections from the document.
// Expired sessions are not copied. A row that cannot be stored (its user or
// tenant is gone) is skipped and logged; the backup taken before the deploy
// keeps the document as it was.
func (f *FileStore) backfillSessionSections(pg *pgDocs) error {
	f.mu.RLock()
	sessions := make([]Session, 0, len(f.st.Sessions))
	for _, s := range f.st.Sessions {
		sessions = append(sessions, s)
	}
	contexts := map[string]WorkContext{}
	for k, c := range f.st.Org2.Contexts {
		contexts[k] = c
	}
	f.mu.RUnlock()
	if len(sessions) == 0 && len(contexts) == 0 {
		return nil
	}
	ctx := context.Background()
	now := f.clock().UTC()
	tx, err := pg.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	copied, skipped := 0, 0
	try := func(fn func(pgx.Tx) error) error {
		sp, err := tx.Begin(ctx) // savepoint: one bad row does not abort the rest
		if err != nil {
			return err
		}
		if err := fn(sp); err != nil {
			_ = sp.Rollback(ctx)
			skipped++
			return nil
		}
		copied++
		return sp.Commit(ctx)
	}
	for _, s := range sessions {
		if s.Hash == "" || s.UserID == "" || s.OrgID == "" || !s.ExpiresAt.After(now) {
			continue
		}
		if err := try(func(t pgx.Tx) error { return insertSession(ctx, t, s, false) }); err != nil {
			return err
		}
	}
	for k, c := range contexts {
		if c.OrgID == "" || c.UserID == "" {
			continue
		}
		if err := try(func(t pgx.Tx) error { return insertWorkContext(ctx, t, k, c, false) }); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if skipped > 0 {
		log.Printf("platform: docsplit backfill: %d session/context rows copied, %d skipped (user or tenant missing)", copied, skipped)
	}
	return f.mutate(func(st *fileState) (func(), error) {
		st.Sessions = map[string]Session{}
		st.Org2.Contexts = map[string]WorkContext{}
		return nil, nil
	})
}

func sortSessions(out []Session) {
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].Hash < out[j].Hash
	})
}

// dropOrgContexts deletes the work_context rows of orgs that left the
// document, in the caller's transaction.
func dropOrgContexts(ctx context.Context, tx pgx.Tx, orgs []string) error {
	for _, id := range orgs {
		if err := setTenant(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM records.work_context WHERE tenant_id = $1", id); err != nil {
			return err
		}
	}
	return nil
}

func (d *pgDocs) touchLastLogin(ctx context.Context, userID string, at time.Time) error {
	_, err := d.pool.Exec(ctx, "SELECT records.touch_last_login($1, $2)", userID, at.UTC())
	return err
}

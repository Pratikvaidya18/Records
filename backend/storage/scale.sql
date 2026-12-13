-- Phase 2 step 1 (docs/architecture/layer2-modular-plan.md section 4):
-- shared limiter state, durable session last-seen and the missing indexes.
-- Idempotent: every statement may run again. platform/pgdoc.go scaleDDL
-- carries the same statements and applies them on open when it can.

-- records.rate_limit is GLOBAL, not tenant-scoped: sign-in and public-link
-- limits are keyed by client IP / email before any tenant is known, so the
-- table has no tenant_id and no row security. Keys are stored as SHA-256
-- digests, never as raw IPs or emails. UNLOGGED: the state is a short-lived
-- counter; losing it in a crash only resets the limits, as a restart did.
CREATE UNLOGGED TABLE IF NOT EXISTS records.rate_limit (
 kind text NOT NULL,
 key text NOT NULL,
 hits timestamptz[] NOT NULL DEFAULT '{}',
 win_start timestamptz,
 n integer NOT NULL DEFAULT 0,
 fails integer NOT NULL DEFAULT 0,
 locked_until timestamptz,
 last_at timestamptz,
 PRIMARY KEY (kind, key)
);
CREATE INDEX IF NOT EXISTS rate_limit_last_at_idx ON records.rate_limit (last_at);
COMMENT ON TABLE records.rate_limit IS 'Global (not tenant-scoped, no RLS): shared sign-in, lockout and public-link limiter state keyed by SHA-256 of (kind, key).';

ALTER TABLE records.user_session ADD COLUMN IF NOT EXISTS last_seen_at timestamptz;

CREATE INDEX IF NOT EXISTS user_session_tenant_user_live_idx ON records.user_session (tenant_id, user_id) WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS user_session_expires_at_idx ON records.user_session (expires_at);
CREATE INDEX IF NOT EXISTS group_link_tenant_group_idx ON records.group_link (tenant_id, group_id);
CREATE INDEX IF NOT EXISTS month_fact_tenant_dataset_idx ON records.month_fact (tenant_id, dataset_id);
CREATE INDEX IF NOT EXISTS month_fact_tenant_period_idx ON records.month_fact (tenant_id, period);
CREATE INDEX IF NOT EXISTS employee_tenant_code_idx ON records.employee (tenant_id, code);

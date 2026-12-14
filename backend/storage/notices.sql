-- Phase 2 step 2 (d): notice-pack state shared by every replica
-- (platform/notices_pg.go). One row holds the notices state document; every
-- change is a SELECT .. FOR UPDATE read-modify-write, so replicas serialise
-- on the row lock and none can overwrite another's change. Idempotent; the
-- server applies it on start and logs a statement the runtime role cannot run.
CREATE TABLE IF NOT EXISTS records.notice_state (
 id smallint PRIMARY KEY CHECK (id = 1),
 version bigint NOT NULL,
 doc jsonb NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(),
 imported boolean NOT NULL DEFAULT false
);
ALTER TABLE records.notice_state ADD COLUMN IF NOT EXISTS imported boolean NOT NULL DEFAULT false;

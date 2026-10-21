-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
-- Records platform state. Forward-only: never edit an applied migration; add a new file.
-- ns separates independent Records installations sharing one database (one per
-- deployment; the test suite uses one per test server).

CREATE SCHEMA IF NOT EXISTS records_platform;

-- One row per entity of the platform state (users, orgs, sessions, locations,
-- datasets, bundles, orders, and every workstream's maps): section is the
-- state path ("users", "service.cases"), key the entity id.
CREATE TABLE records_platform.entities (
  ns         text        NOT NULL,
  section    text        NOT NULL,
  key        text        NOT NULL,
  org_id     text        NOT NULL DEFAULT '',
  -- json (not jsonb) keeps the exact text the server wrote: embedded raw
  -- JSON (entity documents, approval payloads) is hashed byte for byte.
  body       json        NOT NULL,
  sha256     text        NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (ns, section, key)
);
CREATE INDEX entities_org ON records_platform.entities (ns, org_id, section);

-- Whole metadata documents (alerts, connectors, notices, ledgers, job records).
CREATE TABLE records_platform.documents (
  ns         text        NOT NULL,
  name       text        NOT NULL CHECK (name <> '' AND name NOT LIKE '/%' AND name NOT LIKE '%..%'),
  org_id     text        NOT NULL DEFAULT '',
  body       bytea       NOT NULL,
  sha256     text        NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (ns, name)
);
CREATE INDEX documents_org ON records_platform.documents (ns, org_id);

-- Append-only line logs (the hash-chained audit months).
CREATE TABLE records_platform.document_lines (
  ns     text   NOT NULL,
  name   text   NOT NULL,
  seq    bigint NOT NULL CHECK (seq > 0),
  org_id text   NOT NULL DEFAULT '',
  body   bytea  NOT NULL,
  PRIMARY KEY (ns, name, seq)
);

CREATE OR REPLACE FUNCTION records_platform.reject_line_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'audit lines are append-only' USING ERRCODE = '23000'; END $$;
CREATE TRIGGER document_lines_append_only BEFORE UPDATE OR DELETE ON records_platform.document_lines
  FOR EACH ROW EXECUTE FUNCTION records_platform.reject_line_change();

-- Tenant isolation as a second line of defence. Every connection must say
-- which tenant it reads (records.org_id); the platform service, which serves
-- every tenant from one process, sets '*'. A connection that sets nothing
-- sees and writes nothing. FORCE applies the policy to the table owner too.
DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['entities','documents','document_lines'] LOOP
    EXECUTE format('ALTER TABLE records_platform.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE records_platform.%I FORCE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant ON records_platform.%I USING (current_setting(''records.org_id'', true) = ''*'' OR (org_id <> '''' AND org_id = current_setting(''records.org_id'', true))) WITH CHECK (current_setting(''records.org_id'', true) = ''*'')', t);
  END LOOP;
END $$;

-- Holiday calendar entries an organisation configures (Settings → Holiday
-- calendar). The packaged per-year calendars in the notices pack are seed
-- data only: they are read while an organisation has configured nothing for
-- a year, and can be imported once as source 'seed'. Safe to run again.
--
-- scope_level layers the calendar of one location, most specific last:
--   global        every location of the tenant
--   state         every location in state (the Records state name)
--   client        every location of the client (legal entity) client_id
--   establishment the one location location_id
-- For one date the most specific layer wins.

CREATE TABLE IF NOT EXISTS records.holiday_calendar_entry (
 tenant_id text NOT NULL REFERENCES records.tenant (id),
 id text NOT NULL,
 scope_level text NOT NULL CHECK (scope_level IN ('global', 'state', 'client', 'establishment')),
 state text,
 client_id text,
 location_id text,
 holiday_date date NOT NULL,
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 160),
 holiday_type text NOT NULL CHECK (holiday_type IN ('national', 'state', 'festival', 'local', 'restricted')),
 source text NOT NULL CHECK (source IN ('manual', 'xlsx', 'ics', 'seed')),
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, id),
 CHECK ((scope_level = 'state') = (state IS NOT NULL AND state <> '')),
 CHECK ((scope_level = 'client') = (client_id IS NOT NULL AND client_id <> '')),
 CHECK ((scope_level = 'establishment') = (location_id IS NOT NULL AND location_id <> ''))
);

CREATE UNIQUE INDEX IF NOT EXISTS holiday_calendar_entry_scope_date_name
 ON records.holiday_calendar_entry (tenant_id, scope_level, coalesce(state, ''), coalesce(client_id, ''), coalesce(location_id, ''), holiday_date, lower(name));
CREATE INDEX IF NOT EXISTS holiday_calendar_entry_year
 ON records.holiday_calendar_entry (tenant_id, holiday_date);

ALTER TABLE records.holiday_calendar_entry ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.holiday_calendar_entry FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_scope ON records.holiday_calendar_entry;
CREATE POLICY tenant_scope ON records.holiday_calendar_entry
 USING (tenant_id = current_setting('records.tenant', true))
 WITH CHECK (tenant_id = current_setting('records.tenant', true));

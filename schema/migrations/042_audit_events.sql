-- +goose Up
-- +goose StatementBegin

-- NOTE: no foreign key to orgs, so an org's history outlives the org row it describes.
CREATE TABLE {{.Schema}}.{{.TablePrefix}}audit_events (
  id           UUID PRIMARY KEY,
  public_id    TEXT NOT NULL UNIQUE,
  org_id       UUID NOT NULL,
  project_id   UUID,
  actor_kind   TEXT NOT NULL CHECK (actor_kind IN ('user','staff','api_key','system')),
  actor_id     UUID,
  actor_email  TEXT NOT NULL DEFAULT '',
  action       TEXT NOT NULL,
  target_kind  TEXT NOT NULL DEFAULT '',
  target_id    TEXT NOT NULL DEFAULT '',
  reason       TEXT NOT NULL DEFAULT '',
  request_id   TEXT NOT NULL DEFAULT '',
  detail       JSONB NOT NULL DEFAULT '{}',
  occurred_at  TIMESTAMPTZ NOT NULL
);

CREATE INDEX {{.TablePrefix}}audit_events_org_time_idx
  ON {{.Schema}}.{{.TablePrefix}}audit_events (org_id, occurred_at DESC, public_id);

-- SECURITY: refuses UPDATE, DELETE and TRUNCATE for every role, including one that bypasses row level security.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}audit_events_append_only()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $fn$
BEGIN
  RAISE EXCEPTION 'audit_events is append-only';
END;
$fn$;

CREATE TRIGGER {{.TablePrefix}}audit_events_append_only
  BEFORE UPDATE OR DELETE ON {{.Schema}}.{{.TablePrefix}}audit_events
  FOR EACH ROW EXECUTE FUNCTION {{.Schema}}.{{.TablePrefix}}audit_events_append_only();

CREATE TRIGGER {{.TablePrefix}}audit_events_no_truncate
  BEFORE TRUNCATE ON {{.Schema}}.{{.TablePrefix}}audit_events
  FOR EACH STATEMENT EXECUTE FUNCTION {{.Schema}}.{{.TablePrefix}}audit_events_append_only();

ALTER TABLE {{.Schema}}.{{.TablePrefix}}audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}audit_events FORCE ROW LEVEL SECURITY;
-- SECURITY: only read and insert policies exist, so the service role never changes or removes a row.
CREATE POLICY {{.TablePrefix}}audit_events_read ON {{.Schema}}.{{.TablePrefix}}audit_events
  FOR SELECT
  USING (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id());
CREATE POLICY {{.TablePrefix}}audit_events_insert ON {{.Schema}}.{{.TablePrefix}}audit_events
  FOR INSERT
  WITH CHECK (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id());

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}audit_events;
DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}audit_events_append_only();

-- +goose StatementEnd

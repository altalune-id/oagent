-- +goose Up
-- +goose StatementBegin

SET LOCAL lock_timeout = '5s';

CREATE TABLE {{.Schema}}.{{.TablePrefix}}widgets (
  id              UUID PRIMARY KEY,
  public_id       TEXT NOT NULL UNIQUE,
  org_id          UUID NOT NULL,
  project_id      UUID NOT NULL,
  agent_id        UUID NOT NULL,
  name            TEXT NOT NULL,
  enabled         BOOLEAN NOT NULL,
  allow_anonymous BOOLEAN NOT NULL,
  allow_signed    BOOLEAN NOT NULL,
  direct_link     BOOLEAN NOT NULL,
  allowed_origins TEXT[] NOT NULL,
  daily_run_cap   INT,
  config          JSONB NOT NULL,
  token_epoch     INT NOT NULL DEFAULT 0,
  created_at      TIMESTAMPTZ NOT NULL,
  updated_at      TIMESTAMPTZ NOT NULL,
  CONSTRAINT {{.TablePrefix}}widgets_agent_key UNIQUE (agent_id),
  CONSTRAINT {{.TablePrefix}}widgets_org_project_id_key UNIQUE (org_id, project_id, id),
  CONSTRAINT {{.TablePrefix}}widgets_agent_fkey FOREIGN KEY (org_id, project_id, agent_id)
    REFERENCES {{.Schema}}.{{.TablePrefix}}agents (org_id, project_id, id) ON DELETE CASCADE,
  CONSTRAINT {{.TablePrefix}}widgets_daily_run_cap_check CHECK (daily_run_cap > 0),
  CONSTRAINT {{.TablePrefix}}widgets_anonymous_cap_check CHECK (NOT allow_anonymous OR daily_run_cap IS NOT NULL)
);

CREATE INDEX {{.TablePrefix}}widgets_project_idx ON {{.Schema}}.{{.TablePrefix}}widgets (project_id);

ALTER TABLE {{.Schema}}.{{.TablePrefix}}widgets ENABLE ROW LEVEL SECURITY;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}widgets FORCE ROW LEVEL SECURITY;
CREATE POLICY {{.TablePrefix}}widgets_tenant ON {{.Schema}}.{{.TablePrefix}}widgets
  FOR ALL
  USING (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id())
  WITH CHECK (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id());

CREATE TABLE {{.Schema}}.{{.TablePrefix}}widget_daily_runs (
  org_id     UUID NOT NULL,
  project_id UUID NOT NULL,
  widget_id  UUID NOT NULL,
  day        DATE NOT NULL,
  runs       INT NOT NULL,
  CONSTRAINT {{.TablePrefix}}widget_daily_runs_pkey PRIMARY KEY (widget_id, day),
  CONSTRAINT {{.TablePrefix}}widget_daily_runs_widget_fkey FOREIGN KEY (org_id, project_id, widget_id)
    REFERENCES {{.Schema}}.{{.TablePrefix}}widgets (org_id, project_id, id) ON DELETE CASCADE
);

ALTER TABLE {{.Schema}}.{{.TablePrefix}}widget_daily_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}widget_daily_runs FORCE ROW LEVEL SECURITY;
CREATE POLICY {{.TablePrefix}}widget_daily_runs_tenant ON {{.Schema}}.{{.TablePrefix}}widget_daily_runs
  FOR ALL
  USING (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id())
  WITH CHECK (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id());

-- SECURITY: visitor_hash is the hash that starts an anonymous identity value, never a visitor secret.
CREATE TABLE {{.Schema}}.{{.TablePrefix}}widget_revoked_visitors (
  org_id       UUID NOT NULL,
  project_id   UUID NOT NULL,
  widget_id    UUID NOT NULL,
  visitor_hash TEXT NOT NULL,
  revoked_at   TIMESTAMPTZ NOT NULL,
  CONSTRAINT {{.TablePrefix}}widget_revoked_visitors_pkey PRIMARY KEY (widget_id, visitor_hash),
  CONSTRAINT {{.TablePrefix}}widget_revoked_visitors_widget_fkey FOREIGN KEY (org_id, project_id, widget_id)
    REFERENCES {{.Schema}}.{{.TablePrefix}}widgets (org_id, project_id, id) ON DELETE CASCADE,
  CONSTRAINT {{.TablePrefix}}widget_revoked_visitors_hash_length CHECK (length(visitor_hash) = 64)
);

ALTER TABLE {{.Schema}}.{{.TablePrefix}}widget_revoked_visitors ENABLE ROW LEVEL SECURITY;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}widget_revoked_visitors FORCE ROW LEVEL SECURITY;
CREATE POLICY {{.TablePrefix}}widget_revoked_visitors_tenant ON {{.Schema}}.{{.TablePrefix}}widget_revoked_visitors
  FOR ALL
  USING (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id())
  WITH CHECK (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id());

-- SECURITY: resolves a widget for a visitor before any tenant is bound; it returns only the ids, the switch and the epoch.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_widget_by_public_id(p_public_id text)
RETURNS TABLE (id uuid, org_id uuid, project_id uuid, agent_id uuid, enabled boolean, token_epoch int)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT w.id, w.org_id, w.project_id, w.agent_id, w.enabled, w.token_epoch
  FROM {{.Schema}}.{{.TablePrefix}}widgets w
  WHERE w.public_id = p_public_id
  LIMIT 1;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_widget_by_public_id(text) FROM PUBLIC;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

SET LOCAL lock_timeout = '5s';

DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}resolve_widget_by_public_id(text);
DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}widget_revoked_visitors;
DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}widget_daily_runs;
DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}widgets;

-- +goose StatementEnd
